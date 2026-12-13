package probe

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	linuxRTT     = regexp.MustCompile(`\btime=([0-9]+(?:\.[0-9]+)?)\s*ms\b`)
	linuxReply   = regexp.MustCompile(`(?m)^1 packets transmitted, 1 (?:packets )?received(?:,|\s|$)`)
	linuxNoReply = regexp.MustCompile(`(?m)^1 packets transmitted, 0 (?:packets )?received(?:,|\s|$)`)
)

// NativeEcho uses the host's ping utility (iputils or BusyBox), with fixed
// arguments, no shell, a private numeric IPv4 target and bounded output/time.
// It never requests elevation or alters network configuration.
func NativeEcho(ctx context.Context, ip netip.Addr) (float64, Outcome) {
	if ctx.Err() != nil || !ip.Is4() || !ip.IsPrivate() || ip.IsLoopback() {
		return 0, Unavailable
	}
	path, err := exec.LookPath("ping")
	if err != nil {
		return 0, Unavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-c", "1", "-W", "2", "-s", strconv.Itoa(PayloadBytes), ip.String())
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.WaitDelay = 100 * time.Millisecond
	out := &boundedPingOutput{}
	cmd.Stdout, cmd.Stderr = out, out
	err = cmd.Run()
	if ctx.Err() != nil || out.overflow {
		return 0, ProbeError
	}
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return 0, Unavailable
		}
		code = exit.ExitCode()
	}
	return classifyLinuxPing(out.buf.String(), code)
}

type boundedPingOutput struct {
	buf      bytes.Buffer
	overflow bool
}

func (b *boundedPingOutput) Write(p []byte) (int, error) {
	if len(p) > 8192-b.buf.Len() {
		b.overflow = true
		return 0, errors.New("ping_output_limit")
	}
	return b.buf.Write(p)
}

func classifyLinuxPing(output string, code int) (float64, Outcome) {
	lower := strings.ToLower(output)
	for _, reason := range []string{"operation not permitted", "permission denied", "not found", "invalid option", "unrecognized option", "usage:"} {
		if strings.Contains(lower, reason) {
			return 0, Unavailable
		}
	}
	for _, reason := range []string{"unreachable", "network is down", "sendto:", "socket:", " +"} {
		if strings.Contains(lower, reason) {
			return 0, ProbeError
		}
	}
	if code == 0 && linuxReply.MatchString(output) {
		m := linuxRTT.FindStringSubmatch(output)
		if len(m) == 2 {
			value, err := strconv.ParseFloat(m[1], 64)
			if err == nil && value >= 0 && value <= 3000 {
				return value, Reply
			}
		}
	}
	if code == 1 && linuxNoReply.MatchString(output) {
		return 0, Timeout
	}
	return 0, ProbeError
}
