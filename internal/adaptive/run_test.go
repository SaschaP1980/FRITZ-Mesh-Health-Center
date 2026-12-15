package adaptive

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/probe"
)

func fixture() (discovery.ClientSelection, netip.Addr, Observation) {
	id := func(c string) string { return "dev-" + strings.Repeat(c, 24) }
	q := discovery.ClientSelection{ID: id("a"), MasterID: id("b"), APID: id("c"), AssociationID: id("d"), Band: "5 GHz"}
	ip := netip.MustParseAddr("10.123.0.2")
	row := discovery.ClientRow{ID: q.ID, APID: q.APID, AssociationID: q.AssociationID, Band: q.Band, Medium: "WLAN", QueryReady: true, Name: "PRIVATE_FIXTURE", Fields: []discovery.ClientField{
		{Field: "cur_data_rate_rx", Direction: "ap_to_client", Source: "mesh_json", Unit: "kbit/s", State: "reported", Value: "6000"},
		{Field: "cur_data_rate_tx", Direction: "client_to_ap", Source: "mesh_json", Unit: "kbit/s", State: "reported_unqualified", Value: "0"},
	}}
	return q, ip, Observation{Scope: q, Address: ip, Row: row}
}

func TestAD01SequenceAndPrivacy(t *testing.T) {
	q, ip, obs := fixture()
	order := ""
	reads, echoes, waits := 0, 0, 0
	progress := []int{}
	r := run(context.Background(), true, q, func(ctx context.Context) (Observation, error) {
		reads++
		order += "R"
		if d, ok := ctx.Deadline(); !ok || time.Until(d) > ReadBudget {
			t.Fatal("missing read budget")
		}
		obs.At = time.Now()
		return obs, nil
	}, func(ctx context.Context, target netip.Addr) probe.AD01Result {
		echoes++
		order += "E"
		if target != ip {
			t.Fatal("wrong echo target")
		}
		if echoes == 1 {
			return probe.AD01Result{Outcome: probe.AD01TimeoutOutcome}
		}
		if echoes == 2 {
			return probe.AD01Result{Outcome: probe.AD01ICMPError, Status: 11003}
		}
		rtt := uint32(3)
		return probe.AD01Result{Outcome: probe.AD01Reply, RTTMillis: &rtt}
	}, func(n int) { progress = append(progress, n) }, func(_ context.Context, d time.Duration) bool {
		waits++
		if d > MinEchoInterval {
			t.Fatal("bad interval")
		}
		return true
	})
	if r.State != "complete" || reads != MaxReads || echoes != Cycles || waits != Cycles-1 || r.Completed != Cycles || len(r.Pre) != 2 || len(r.Post) != 2 || len(progress) != 11 || order != "RR"+strings.Repeat("RER", 10)+"RR" {
		t.Fatalf("bad sequence: %s %+v", order, r)
	}
	for _, p := range r.Pairs {
		if p.Before == nil || p.After == nil || p.Echo == nil || p.Before.Metrics.APToClientKbps == nil || *p.Before.Metrics.APToClientKbps != 6000 || p.Before.Metrics.ClientToAPKbps != nil {
			t.Fatal("bad direction or unqualified zero")
		}
		if p.Before.AcquiredAt.After(*p.EchoStartedAt) || p.After.StartedAt.Before(*p.EchoEndedAt) {
			t.Fatal("incorrect phase order")
		}
	}
	b, err := json.Marshal(r)
	if err != nil || strings.Contains(string(b), ip.String()) || strings.Contains(string(b), obs.Row.Name) || r.Freshness != "unknown" {
		t.Fatal("private or fabricated evidence")
	}
}

func TestAD01FailClosedAndPartial(t *testing.T) {
	for _, name := range []string{"not_confirmed", "public_ip", "changed_before", "changed_after", "read_error", "cancelled", "technical"} {
		t.Run(name, func(t *testing.T) {
			q, _, obs := fixture()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			reads, echoes := 0, 0
			if name == "public_ip" {
				obs.Address = netip.MustParseAddr("192.0.2.1")
			}
			r := run(ctx, name != "not_confirmed", q, func(context.Context) (Observation, error) {
				reads++
				v := obs
				if name == "changed_before" && reads == 3 || name == "changed_after" && reads == 4 {
					v.Address = netip.MustParseAddr("10.123.0.3")
				}
				if name == "read_error" {
					return Observation{}, errors.New("PRIVATE_ERROR")
				}
				v.At = time.Now()
				return v, nil
			}, func(context.Context, netip.Addr) probe.AD01Result {
				echoes++
				if name == "cancelled" {
					cancel()
				}
				if name == "technical" {
					return probe.AD01Result{Outcome: probe.AD01TechnicalError}
				}
				return probe.AD01Result{Outcome: probe.AD01TimeoutOutcome}
			}, nil, func(context.Context, time.Duration) bool { return true })
			expected := 0
			if name == "changed_after" || name == "cancelled" || name == "technical" {
				expected = 1
			}
			if r.State == "complete" || echoes != expected || r.Completed != 0 || r.Reason == "" {
				t.Fatalf("unsafe continuation: %+v, echoes %d", r, echoes)
			}
			if name == "cancelled" && r.State != "cancelled" {
				t.Fatal("cancellation lost")
			}
			if name == "changed_after" && (len(r.Pairs) != 1 || r.Pairs[0].Before == nil || r.Pairs[0].Echo == nil || r.Pairs[0].After != nil) {
				t.Fatal("partial pair lost")
			}
		})
	}
}

func TestAD01DeadlineAndSafeReadReason(t *testing.T) {
	q, _, obs := fixture()
	echo := func(context.Context, netip.Addr) probe.AD01Result {
		t.Fatal("echo on invalid scope or deadline")
		return probe.AD01Result{}
	}
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	r := Run(ctx, true, q, func(context.Context) (Observation, error) {
		t.Fatal("read after budget")
		return obs, nil
	}, echo, nil)
	if r.State != "partial" || r.Reason != "time_budget" || r.Reads != 0 {
		t.Fatalf("deadline mislabeled: %+v", r)
	}
	for _, tc := range []struct {
		err  error
		want string
	}{
		{ClientSelectionChanged, "client_selection_changed_or_unqualified"},
		{ClientAddressBlocked, "client_address_unqualified"},
		{MasterIdentityChanged, "master_identity_changed"},
		{errors.New("PRIVATE_ERROR"), "mesh_read_failed"},
	} {
		r := Run(context.Background(), true, q, func(context.Context) (Observation, error) {
			return Observation{}, tc.err
		}, echo, nil)
		if r.Reason != tc.want || r.EchoCalls != 0 {
			t.Fatalf("unsafe read failure: %+v", r)
		}
	}
}
