package hub

import (
	"context"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	pingProbeInterval = 2 * time.Second
	pingProbeTimeout  = 1200 * time.Millisecond
	pingLossWindow    = 30
)

// pingReading holds the latest latency measurement and rolling packet-loss %.
type pingReading struct {
	Target   string
	Ms       *float64
	LossPct  *float64
	Disabled bool
}

// pingProber performs lightweight, unprivileged TCP handshake RTT probes strictly
// while the Hub collector is active (zero goroutines / zero CPU when idle).
type pingProber struct {
	mu      sync.Mutex
	target  string
	lastAt  time.Time
	running bool
	lastMs  *float64
	lossPct *float64
	window  [pingLossWindow]bool
	count   int
	cursor  int
}

func newPingProber(target string) *pingProber {
	return &pingProber{target: normalizePingTarget(target)}
}

func (p *pingProber) SetTarget(target string) {
	norm := normalizePingTarget(target)
	p.mu.Lock()
	if p.target != norm {
		p.target = norm
		p.resetLocked()
	}
	p.mu.Unlock()
}

func (p *pingProber) Reset() {
	p.mu.Lock()
	p.resetLocked()
	p.mu.Unlock()
}

func (p *pingProber) resetLocked() {
	p.lastAt = time.Time{}
	p.lastMs = nil
	p.lossPct = nil
	p.count = 0
	p.cursor = 0
}

// Sample returns the latest cached ping reading and kicks off an asynchronous
// probe if at least pingProbeInterval has elapsed (never blocking telemetry ticks).
func (p *pingProber) Sample(ctx context.Context) pingReading {
	p.mu.Lock()
	target := p.target
	if target == "" {
		p.mu.Unlock()
		return pingReading{Disabled: true}
	}

	now := time.Now()
	shouldProbe := !p.running && (p.lastAt.IsZero() || now.Sub(p.lastAt) >= pingProbeInterval)
	if shouldProbe {
		p.running = true
		p.lastAt = now
		go p.probeOnce(ctx, target)
	}

	var out pingReading
	out.Target = displayPingHost(target)
	if p.lastMs != nil {
		v := *p.lastMs
		out.Ms = &v
	}
	if p.lossPct != nil {
		v := *p.lossPct
		out.LossPct = &v
	}
	p.mu.Unlock()
	return out
}

func (p *pingProber) probeOnce(ctx context.Context, target string) {
	dialCtx, cancel := context.WithTimeout(ctx, pingProbeTimeout)
	start := time.Now()
	var d net.Dialer
	conn, err := d.DialContext(dialCtx, "tcp", target)
	elapsedMs := float64(time.Since(start).Microseconds()) / 1000.0
	cancel()
	if conn != nil {
		_ = conn.Close()
	}

	p.mu.Lock()
	p.running = false
	if p.target != target || ctx.Err() != nil {
		p.mu.Unlock()
		return
	}
	ok := err == nil
	p.window[p.cursor] = ok
	p.cursor = (p.cursor + 1) % pingLossWindow
	if p.count < pingLossWindow {
		p.count++
	}
	if ok {
		v := elapsedMs
		p.lastMs = &v
	}
	failures := 0
	for i := range p.count {
		if !p.window[i] {
			failures++
		}
	}
	loss := float64(failures) * 100.0 / float64(p.count)
	p.lossPct = &loss
	p.mu.Unlock()
}

func normalizePingTarget(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "off") || strings.EqualFold(s, "disabled") {
		return ""
	}
	if _, _, err := net.SplitHostPort(s); err == nil {
		return s
	}
	// Bare host or IP -> default to TCP port 53 (DNS) or 443 for domain names.
	if net.ParseIP(s) != nil {
		return net.JoinHostPort(s, "53")
	}
	return net.JoinHostPort(s, "443")
}

func displayPingHost(target string) string {
	if host, _, err := net.SplitHostPort(target); err == nil && host != "" {
		return host
	}
	return target
}
