package app

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"strconv"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/report"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

const (
	speedService  = "urn:dslforum-org:service:X_AVM-DE_Speedtest:1"
	deviceService = "urn:dslforum-org:service:DeviceInfo:1"
	speedPort     = 4711
	speedMaxBytes = 16 << 20
	speedMaxTime  = 5 * time.Second
)

var errSpeedTimeLimit = errors.New("speed_time_limit")

func speedEndpoint(v map[string]string) string {
	switch v["NewEnableTcp"] {
	case "0", "false":
		return "endpoint_disabled"
	case "1", "true":
	default:
		return "endpoint_unsafe"
	}
	off := func(s string) bool { return s == "0" || s == "false" }
	if v["NewPortTcp"] != strconv.Itoa(speedPort) || !off(v["NewWANEnableTcp"]) || !off(v["NewWANEnableUdp"]) {
		return "endpoint_unsafe"
	}
	return ""
}

func counter(v map[string]string) (uint64, error) {
	return strconv.ParseUint(v["NewByteCount"], 10, 32)
}

func (e *Engine) runThroughput(parent context.Context, t Target, r Result, progress func(Progress)) (out Result) {
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	out = r
	x := &model.ThroughputResult{Outcome: "preflight_failed", Port: speedPort, MaxBytes: speedMaxBytes, MaxSeconds: 5, ReceiverEvidence: "not_tested"}
	out.Report.Throughput = x
	d := model.Device{ID: discovery.Pseudonym(e.Key, "unverified_target", t.Endpoint), Model: "unknown", Firmware: "unknown", Role: "manual", Reachability: model.Unknown, Uplink: "unknown", ParentEvidence: "unknown"}
	inv := LocalInventory{DeviceID: d.ID}
	defer func() {
		if parent.Err() != nil {
			x.Outcome = "cancelled"
			out.Report.CompletionStatus = "cancelled"
		} else if (x.Outcome == "complete" || x.Outcome == "time_limited") && x.ReceiverEvidence == "aggregate_counter_increased" {
			out.Report.CompletionStatus = "complete"
		} else {
			out.Report.CompletionStatus = "partial"
		}
		out.Report.Devices = []model.Device{d}
		out.Local.Inventory = []LocalInventory{inv}
		out.Report.TargetAttempts = []model.TargetAttempt{{Index: 1, DeviceID: d.ID, IdentityEvidence: "unverified", TR064Status: d.Reachability, ProbeStatus: model.NotTested}}
		out.Report.EndedAt = time.Now().UTC()
		out.Report = report.Sanitize(out.Report)
		progress(Progress{1, 1, "throughput_complete"})
	}()
	out.Report.TargetScope.Attempted = 1
	progress(Progress{0, 1, "throughput_test"})
	c, err := e.connect(ctx, t)
	if err != nil {
		d.Reachability = errorStatus(err)
		d.Capabilities = append(d.Capabilities, capability("TR064", "inventory", "auth_transport", d.Reachability, errClass(err)))
		return
	}
	defer c.Close()
	addr := c.Address()
	if !privateTCPAddress(addr) || (c.TrustMode() != "https_pki" && c.TrustMode() != "https_pinned") {
		x.Outcome = "endpoint_unsafe"
		return
	}
	inv.Address = addr.String()
	desc, _, err := c.Describe(ctx)
	if err != nil {
		d.Reachability = errorStatus(err)
		return
	}
	d.Reachability = model.VerifiedRead
	d.Model = discovery.Product(desc.Model)
	if d.Model == "unknown" || desc.UDN == "" {
		x.Outcome = "endpoint_unsafe"
		return
	}
	d.ID = discovery.Pseudonym(e.Key, "udn", desc.UDN)
	inv.DeviceID = d.ID
	services := desc.AllServices()
	find := func(kind string) (tr064.Service, bool) {
		var s tr064.Service
		n := 0
		for _, v := range services {
			if v.Type == kind {
				s = v
				n++
			}
		}
		return s, n == 1
	}
	prepare := func(s tr064.Service, name string) (tr064.Service, string, error) {
		a, _, er := c.DescribeService(ctx, s)
		if er != nil {
			return s, "", er
		}
		s.Actions = a
		instance := discovery.Pseudonym(e.Key, "throughput_service", d.ID+"|"+s.Type)
		local := LocalService{Type: s.Type, Status: model.VerifiedRead, Instance: instance}
		for _, action := range a {
			local.Actions = append(local.Actions, action.Name)
		}
		inv.Services = append(inv.Services, local)
		q := capability(name, "inventory", "service_description", model.VerifiedRead, "")
		q.Instance = instance
		d.Capabilities = append(d.Capabilities, q)
		return s, instance, nil
	}
	read := func(s tr064.Service, name, action, instance string) (map[string]string, error) {
		advertised := false
		for _, a := range s.Actions {
			if a.Name == action {
				advertised = true
			}
		}
		if !advertised || !tr064.ReadAllowed(s.Type, action) {
			return nil, tr064.ErrDenied
		}
		v, _, er := c.Read(ctx, s, action)
		q := capability(name, action, "", model.VerifiedRead, "")
		q.Instance = instance
		q.Source = "tr064_soap"
		q.Authentication = lastAuthentication(c, er)
		if er != nil {
			q.Status = errorStatus(er)
			q.ErrorClass = errClass(er)
		}
		d.Capabilities = append(d.Capabilities, q)
		return v, er
	}
	device, ok := find(deviceService)
	if !ok {
		return
	}
	device, instance, err := prepare(device, "DeviceInfo")
	if err != nil {
		return
	}
	v, err := read(device, "DeviceInfo", "GetInfo", instance)
	d.AuthPreflight = lastAuthentication(c, err)
	if err != nil || d.AuthPreflight.Outcome != "digest_read_verified" {
		x.Outcome = "authentication_unverified"
		return
	}
	e.extract(&d, "DeviceInfo", "GetInfo", instance, v)
	speed, ok := find(speedService)
	if !ok {
		x.Outcome = "endpoint_not_advertised"
		return
	}
	speed, instance, err = prepare(speed, "X_AVM-DE_Speedtest")
	if err != nil {
		return
	}
	v, err = read(speed, "X_AVM-DE_Speedtest", "GetInfo", instance)
	if err != nil {
		return
	}
	e.extract(&d, "X_AVM-DE_Speedtest", "GetInfo", instance, v)
	if reason := speedEndpoint(v); reason != "" {
		x.Outcome = reason
		return
	}
	beforeTime := time.Now()
	v, err = read(speed, "X_AVM-DE_Speedtest", "GetStatistics", instance)
	if err != nil {
		x.Outcome = "counter_unavailable"
		return
	}
	before, err := counter(v)
	if err != nil || e.ThroughputSend == nil || ctx.Err() != nil {
		x.Outcome = "counter_unavailable"
		return
	}
	n, elapsed, err := e.ThroughputSend(ctx, addr)
	x.BytesWritten = n
	x.WriteSeconds = elapsed.Seconds()
	if ctx.Err() != nil || n <= 24 || n > speedMaxBytes || elapsed <= 0 {
		x.Outcome = "transfer_incomplete"
		return
	}
	switch {
	case err == nil && n == speedMaxBytes:
		x.Outcome = "complete"
	case errors.Is(err, errSpeedTimeLimit):
		x.Outcome = "time_limited"
	default:
		x.Outcome = "transfer_incomplete"
		return
	}
	x.ReceiverEvidence = "counter_unavailable"
	v, err = read(speed, "X_AVM-DE_Speedtest", "GetStatistics", instance)
	window := time.Since(beforeTime)
	if err != nil {
		return
	}
	after, err := counter(v)
	if err != nil {
		return
	}
	if window <= 0 {
		return
	}
	if after <= before {
		x.ReceiverEvidence = "counter_unchanged_or_reset"
		return
	}
	delta := after - before
	x.ReceiverEvidence = "aggregate_counter_increased"
	x.ReceiverDeltaBytes = &delta
	x.ReceiverWindowSeconds = window.Seconds()
	return
}

func privateTCPAddress(ip netip.Addr) bool {
	return ip.Is4() && ip.IsPrivate() && !ip.IsLoopback() && ip.Zone() == ""
}

// One fixed destination, no discovery, reverse test or redial. The time budget
// covers the TCP dial and writes, not the separate authenticated SOAP preflight.
func sendBoundedTCP(parent context.Context, ip netip.Addr) (uint64, time.Duration, error) {
	if !privateTCPAddress(ip) {
		return 0, 0, tr064.ErrTarget
	}
	ctx, cancel := context.WithTimeout(parent, speedMaxTime)
	defer cancel()
	dialer := net.Dialer{Timeout: 2 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp4", net.JoinHostPort(ip.String(), strconv.Itoa(speedPort)))
	if err != nil {
		return 0, 0, err
	}
	defer conn.Close()
	n, elapsed, err := writeBoundedTCP(ctx, conn, speedMaxBytes)
	if parent.Err() != nil {
		return n, elapsed, parent.Err()
	}
	// A fixed time budget may end a valid slow transfer. No retry.
	if ctx.Err() == context.DeadlineExceeded && n > 24 {
		return n, elapsed, errSpeedTimeLimit
	}
	return n, elapsed, err
}

// Encode the legacy six-word iPerf2 header independently; no reverse flags.
// The byte cap includes the header. Actual device compatibility is unverified.
func legacyHeader(amount uint32) [24]byte {
	var h [24]byte
	binary.BigEndian.PutUint32(h[4:8], 1)
	binary.BigEndian.PutUint32(h[8:12], speedPort)
	binary.BigEndian.PutUint32(h[12:16], 32<<10)
	binary.BigEndian.PutUint32(h[20:24], amount)
	return h
}

func writeBoundedTCP(ctx context.Context, conn net.Conn, budget uint64) (uint64, time.Duration, error) {
	if budget < 24 || budget > speedMaxBytes || ctx.Err() != nil {
		return 0, 0, errors.New("invalid_transfer_budget")
	}
	deadline := time.Now().Add(speedMaxTime)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := conn.SetWriteDeadline(deadline); err != nil {
		return 0, 0, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	start := time.Now()
	header := legacyHeader(uint32(budget))
	n, err := conn.Write(header[:])
	total := uint64(n)
	if err != nil {
		return total, time.Since(start), err
	}
	if n != len(header) {
		return total, time.Since(start), io.ErrShortWrite
	}
	buf := make([]byte, 32<<10)
	for i := range buf {
		buf[i] = byte('0' + i%10)
	}
	for total < budget {
		if ctx.Err() != nil {
			return total, time.Since(start), ctx.Err()
		}
		if !time.Now().Before(deadline) {
			return total, time.Since(start), errSpeedTimeLimit
		}
		chunk := min(uint64(len(buf)), budget-total)
		n, err = conn.Write(buf[:chunk])
		total += uint64(n)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				return total, time.Since(start), errSpeedTimeLimit
			}
			return total, time.Since(start), err
		}
		if uint64(n) != chunk {
			return total, time.Since(start), io.ErrShortWrite
		}
	}
	return total, time.Since(start), nil
}
