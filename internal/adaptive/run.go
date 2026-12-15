// Package adaptive owns the bounded, transient AD01 measurement sequence.
// It does not resolve targets, schedule runs, persist data or authorize IO.
package adaptive

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/netip"
	"strconv"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/probe"
)

const (
	Cycles          = 10
	PassiveSamples  = 2
	MaxReads        = 2*PassiveSamples + 2*Cycles
	Budget          = 120 * time.Second
	ReadBudget      = 5 * time.Second
	MinEchoInterval = time.Second
)

type Observation struct {
	Scope   discovery.ClientSelection
	Address netip.Addr
	Row     discovery.ClientRow
	At      time.Time
}

// Read must revalidate the selected own-device identity and address against
// freshly acquired authenticated master evidence, and honor the context.
type Read func(context.Context) (Observation, error)

// ReadFailure is a fixed safe vocabulary for the adapter; raw errors are
// never copied into the evidence. A failed identity is not a timeout.
type ReadFailure string

const (
	MeshReadFailed         ReadFailure = "mesh_read_failed"
	MeshUnqualified        ReadFailure = "mesh_unqualified"
	MasterIdentityChanged  ReadFailure = "master_identity_changed"
	ClientSelectionChanged ReadFailure = "client_selection_changed_or_unqualified"
	ClientAddressBlocked   ReadFailure = "client_address_unqualified"
)

func (e ReadFailure) Error() string { return string(e) }

func readReason(err error) string {
	switch err {
	case MeshReadFailed, MeshUnqualified, MasterIdentityChanged, ClientSelectionChanged, ClientAddressBlocked:
		return err.Error()
	default:
		return string(MeshReadFailed)
	}
}

type Metrics struct {
	APToClientKbps *int64 `json:"ap_to_client_kbit_s,omitempty"`
	ClientToAPKbps *int64 `json:"client_to_ap_kbit_s,omitempty"`
	APToClientRCPI *int64 `json:"ap_to_client_rcpi_dbm,omitempty"`
	ClientToAPRCPI *int64 `json:"client_to_ap_rcpi_dbm,omitempty"`
	APToClientRSNI *int64 `json:"ap_to_client_rsni_db,omitempty"`
	ClientToAPRSNI *int64 `json:"client_to_ap_rsni_db,omitempty"`
}

type Sample struct {
	StartedAt  time.Time `json:"read_started_at"`
	AcquiredAt time.Time `json:"acquired_at"`
	EndedAt    time.Time `json:"read_ended_at"`
	ElapsedUS  int64     `json:"read_elapsed_us"`
	Metrics    Metrics   `json:"metrics"`
}

type Pair struct {
	Sequence      int               `json:"sequence"`
	Before        *Sample           `json:"before,omitempty"`
	EchoStartedAt *time.Time        `json:"echo_started_at,omitempty"`
	EchoEndedAt   *time.Time        `json:"echo_ended_at,omitempty"`
	Echo          *probe.AD01Result `json:"echo,omitempty"`
	After         *Sample           `json:"after,omitempty"`
}

type Result struct {
	RunID     string                    `json:"run_id"`
	Scope     discovery.ClientSelection `json:"scope"`
	State     string                    `json:"state"`
	Reason    string                    `json:"reason,omitempty"`
	StartedAt time.Time                 `json:"started_at"`
	EndedAt   time.Time                 `json:"ended_at"`
	ElapsedUS int64                     `json:"elapsed_us"`
	Reads     int                       `json:"mesh_reads"`
	EchoCalls int                       `json:"echo_calls"`
	Completed int                       `json:"completed_pairs"`
	Pre       []Sample                  `json:"pre"`
	Pairs     []Pair                    `json:"pairs"`
	Post      []Sample                  `json:"post"`
	Freshness string                    `json:"manufacturer_measurement_freshness"`
}

// Run requires explicit confirmation. The first authenticated observation
// binds the only permitted local address; every later observation must agree.
// The caller must own the global idle/revision gate throughout Run.
func Run(ctx context.Context, confirmed bool, scope discovery.ClientSelection, read Read, echo probe.AD01Echo, progress func(int)) Result {
	return run(ctx, confirmed, scope, read, echo, progress, wait)
}

func wait(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return ctx.Err() == nil
	}
}

func run(parent context.Context, confirmed bool, scope discovery.ClientSelection, read Read, echo probe.AD01Echo, progress func(int), pause func(context.Context, time.Duration) bool) (out Result) {
	started := time.Now()
	out = Result{State: "blocked", StartedAt: started.UTC(), Freshness: "unknown", Pre: []Sample{}, Pairs: []Pair{}, Post: []Sample{}}
	defer func() {
		out.EndedAt = time.Now().UTC()
		out.ElapsedUS = time.Since(started).Microseconds()
	}()
	if !confirmed || !scope.Valid() || read == nil || echo == nil {
		out.Reason = "scope_not_approved"
		return
	}
	out.Scope = scope
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		out.Reason = "run_id_unavailable"
		return
	}
	out.RunID = hex.EncodeToString(nonce[:])
	ctx, cancel := context.WithTimeout(parent, Budget)
	defer cancel()
	out.State = "partial"
	stop := func(reason string) {
		out.Reason = reason
		if parent.Err() == context.Canceled {
			out.State, out.Reason = "cancelled", "cancelled"
		} else if ctx.Err() != nil {
			out.Reason = "time_budget"
		}
	}
	var address netip.Addr
	sample := func() *Sample {
		if ctx.Err() != nil || out.Reads >= MaxReads {
			stop("read_budget")
			return nil
		}
		start := time.Now()
		child, done := context.WithTimeout(ctx, ReadBudget)
		out.Reads++
		v, err := read(child)
		finished := time.Now()
		expired := child.Err() != nil
		done()
		if err != nil || expired {
			stop(readReason(err))
			return nil
		}
		if v.Scope != scope || !v.Address.Is4() || !v.Address.IsPrivate() || (address.IsValid() && v.Address != address) || !v.Row.QueryReady || v.Row.Medium != "WLAN" ||
			v.Row.ID != scope.ID || v.Row.APID != scope.APID || v.Row.Band != scope.Band || v.Row.AssociationID != scope.AssociationID {
			stop("association_or_address_changed")
			return nil
		}
		if !address.IsValid() {
			address = v.Address
		}
		if v.At.IsZero() || v.At.Before(start) || v.At.After(finished) {
			stop("acquisition_time_unqualified")
			return nil
		}
		return &Sample{StartedAt: start.UTC(), AcquiredAt: v.At.UTC(), EndedAt: finished.UTC(), ElapsedUS: finished.Sub(start).Microseconds(), Metrics: project(v.Row.Fields)}
	}
	if progress != nil {
		progress(0)
	}
	for i := 0; i < PassiveSamples; i++ {
		v := sample()
		if v == nil {
			return
		}
		out.Pre = append(out.Pre, *v)
	}
	var lastEcho time.Time
	for i := 1; i <= Cycles; i++ {
		if !lastEcho.IsZero() && !pause(ctx, MinEchoInterval-time.Since(lastEcho)) {
			stop("echo_wait_cancelled")
			return
		}
		out.Pairs = append(out.Pairs, Pair{Sequence: i})
		p := &out.Pairs[len(out.Pairs)-1]
		p.Before = sample()
		if p.Before == nil || ctx.Err() != nil {
			if p.Before != nil {
				stop("time_budget")
			}
			return
		}
		lastEcho = time.Now()
		at := lastEcho.UTC()
		p.EchoStartedAt = &at
		out.EchoCalls++
		v := echo(ctx, address)
		ended := time.Now().UTC()
		p.EchoEndedAt = &ended
		v = validateEcho(v)
		p.Echo = &v
		if ctx.Err() != nil || v.Outcome == probe.AD01Cancelled || v.Outcome == probe.AD01Unavailable || v.Outcome == probe.AD01TechnicalError {
			stop("echo_not_qualified")
			return
		}
		p.After = sample()
		if p.After == nil {
			return
		}
		out.Completed++
		if progress != nil {
			progress(out.Completed)
		}
	}
	for i := 0; i < PassiveSamples; i++ {
		v := sample()
		if v == nil {
			return
		}
		out.Post = append(out.Post, *v)
	}
	if ctx.Err() != nil {
		stop("time_budget")
		return
	}
	out.State = "complete"
	return
}

func validateEcho(v probe.AD01Result) probe.AD01Result {
	switch v.Outcome {
	case probe.AD01Reply:
		if v.RTTMillis != nil && *v.RTTMillis <= uint32(probe.AD01Timeout.Milliseconds()) && v.Status == 0 {
			return v
		}
	case probe.AD01TimeoutOutcome, probe.AD01ICMPError, probe.AD01TechnicalError, probe.AD01Unavailable, probe.AD01Cancelled:
		v.RTTMillis = nil
		return v
	}
	return probe.AD01Result{Outcome: probe.AD01TechnicalError}
}

func project(fields []discovery.ClientField) Metrics {
	var m Metrics
	// Unknown, conflicting and reported_unqualified values remain absent.
	// Duplicate field/direction pairs are not resolved by input order.
	value := func(name, direction, unit string, min, max int64) *int64 {
		var n *int64
		count := 0
		for _, f := range fields {
			if f.Field != name || f.Direction != direction {
				continue
			}
			count++
			if f.State != "reported" || f.Source != "mesh_json" || f.Unit != unit {
				continue
			}
			v, err := strconv.ParseInt(f.Value, 10, 64)
			if err == nil && v >= min && v <= max {
				n = &v
			}
		}
		if count != 1 {
			return nil
		}
		return n
	}
	// The manufacturer field name depends on link orientation. Exactly one
	// TX/RX field with the qualified direction must exist.
	directed := func(tx, rx, direction, unit string, min, max int64) *int64 {
		count := 0
		var field string
		for _, f := range fields {
			if f.Direction == direction && (f.Field == tx || f.Field == rx) {
				count++
				field = f.Field
			}
		}
		if count != 1 {
			return nil
		}
		return value(field, direction, unit, min, max)
	}
	m.APToClientKbps = directed("cur_data_rate_tx", "cur_data_rate_rx", "ap_to_client", "kbit/s", 0, 1000000000)
	m.ClientToAPKbps = directed("cur_data_rate_tx", "cur_data_rate_rx", "client_to_ap", "kbit/s", 0, 1000000000)
	m.APToClientRCPI = directed("tx_rcpi", "rx_rcpi", "ap_to_client", "dBm", -150, 0)
	m.ClientToAPRCPI = directed("tx_rcpi", "rx_rcpi", "client_to_ap", "dBm", -150, 0)
	m.APToClientRSNI = directed("tx_rsni", "rx_rsni", "ap_to_client", "dB", 0, 254)
	m.ClientToAPRSNI = directed("tx_rsni", "rx_rsni", "client_to_ap", "dB", 0, 254)
	return m
}
