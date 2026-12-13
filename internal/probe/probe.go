package probe

import (
	"context"
	"net/netip"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

const (
	MaxCount            = 10
	MinInterval         = time.Second
	TimeoutMilliseconds = 2000
	PayloadBytes        = 16
)

type Outcome int

const (
	Reply Outcome = iota
	Timeout
	ProbeError
	Unavailable
)

type Echo func(context.Context, netip.Addr) (float64, Outcome)

// ICMPProvider supplies one bounded echo operation. Measurement aggregation
// continues to accept the injected method as an Echo function.
type ICMPProvider interface {
	Echo(context.Context, netip.Addr) (float64, Outcome)
}

type nativeProvider struct{}

func NativeProvider() ICMPProvider { return nativeProvider{} }
func (nativeProvider) Echo(ctx context.Context, ip netip.Addr) (float64, Outcome) {
	return NativeEcho(ctx, ip)
}

func Measure(ctx context.Context, id string, ip netip.Addr, echo Echo, count int, interval time.Duration) model.Measurement {
	m := model.Measurement{DeviceID: id, Metric: "icmp_rtt", Unit: "ms", Status: model.NotTested, StartedAt: time.Now().UTC()}
	if count < 1 || count > MaxCount || interval < MinInterval || !ip.IsPrivate() || !ip.Is4() {
		m.EndedAt = time.Now().UTC()
		return m
	}
	var prev *float64
	var sum, variation float64
	adjacent := 0
	for i := 0; i < count; i++ {
		if ctx.Err() != nil {
			break
		}
		if i > 0 {
			timer := time.NewTimer(interval)
			select {
			case <-ctx.Done():
				timer.Stop()
				m.EndedAt = time.Now().UTC()
				return finish(m, sum, variation, adjacent)
			case <-timer.C:
			}
		}
		if ctx.Err() != nil {
			break
		}
		rtt, result := echo(ctx, ip)
		if result == Unavailable {
			m.Status = model.Inaccessible
			break
		}
		m.Attempted++
		switch result {
		case Reply:
			m.Sent++
			m.Received++
			m.Samples = append(m.Samples, rtt)
			sum += rtt
			if prev != nil {
				v := rtt - *prev
				if v < 0 {
					v = -v
				}
				variation += v
				adjacent++
			}
			v := rtt
			prev = &v
		case Timeout:
			m.Sent++
			m.Timeouts++
			prev = nil
		default:
			m.Errors++
			prev = nil
		}
	}
	m.EndedAt = time.Now().UTC()
	return finish(m, sum, variation, adjacent)
}
func finish(m model.Measurement, sum, variation float64, n int) model.Measurement {
	if m.Sent > 0 {
		m.Status = model.VerifiedRead
		v := 100 * float64(m.Timeouts) / float64(m.Sent)
		if m.Errors == 0 {
			m.LossPercent = &v
		}
	}
	if m.Received > 0 {
		v := sum / float64(m.Received)
		m.MeanRTT = &v
	}
	if n > 0 {
		v := variation / float64(n)
		m.MeanAdjacentVariation = &v
	}
	if m.Sent == 0 && m.Errors > 0 {
		m.Status = model.Error
	}
	return m
}
