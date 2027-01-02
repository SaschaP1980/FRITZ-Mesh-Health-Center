package webui

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

const securityCapacity = 256

type securityEvent struct {
	Time      time.Time `json:"time"`
	RequestID string    `json:"request_id"`
	Method    string    `json:"method"`
	Endpoint  string    `json:"endpoint"`
	SourceIP  string    `json:"source_ip"`
	Browser   string    `json:"browser"`
	OS        string    `json:"os"`
	Status    int       `json:"status"`
	Reason    string    `json:"reason"`
	Origin    string    `json:"origin_category"`
	FetchSite string    `json:"fetch_site_category"`
}

type securityRing struct {
	mu     sync.Mutex
	events [securityCapacity]securityEvent
	next   int
	count  int
}

func (b *securityRing) add(e securityEvent) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.events[b.next] = e
	b.next = (b.next + 1) % securityCapacity
	if b.count < securityCapacity {
		b.count++
	}
}

func (b *securityRing) snapshot() []securityEvent {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]securityEvent, 0, b.count)
	for i := 0; i < b.count; i++ {
		out = append(out, b.events[(b.next-b.count+i+securityCapacity)%securityCapacity])
	}
	return out
}

func safeEndpoint(path string) string {
	switch path {
	case "/":
		return path
	case "/api/admin/password":
		return path
	case "/api/aliases/edit":
		return path
	case "/api/cancel":
		return path
	case "/api/clients/reconnect":
		return path
	case "/api/clients/reconnect/dismiss":
		return path
	case "/api/clients/snapshot":
		return path
	case "/api/clients/test":
		return path
	case "/api/clients/test-cancel":
		return path
	case "/api/clients/test-status":
		return path
	case "/api/clients/watch":
		return path
	case "/api/dashboard":
		return path
	case "/api/export/diagnostic-history":
		return path
	case "/api/export/diagnostics":
		return path
	case "/api/export/collector":
		return path
	case "/api/export/extended":
		return path
	case "/api/export/history":
		return path
	case "/api/export/json":
		return path
	case "/api/export/local":
		return path
	case "/api/export/markdown":
		return path
	case "/api/export/peer-qualification":
		return path
	case "/api/export/security":
		return path
	case "/api/export/telemetry":
		return path
	case "/api/history/archive":
		return path
	case "/api/history/policy":
		return path
	case "/api/history/range":
		return path
	case "/api/inspect-certificate":
		return path
	case "/api/login", "/login":
		return path
	case "/api/logout":
		return path
	case "/api/managed":
		return path
	case "/api/managed/edit":
		return path
	case "/api/managed/enable":
		return path
	case "/api/managed/forget":
		return path
	case "/api/managed/start":
		return path
	case "/api/managed/trust-policy":
		return path
	case "/api/manual-targets/edit":
		return path
	case "/api/monitor/preferences":
		return path
	case "/api/monitor/start":
		return path
	case "/api/monitor/stop":
		return path
	case "/api/observe-certificate":
		return path
	case "/api/profile/delete":
		return path
	case "/api/profile/load":
		return path
	case "/api/profile/save":
		return path
	case "/api/session":
		return path
	case "/api/shutdown":
		return path
	case "/api/start":
		return path
	case "/api/status":
		return path
	case "/api/throughput":
		return path
	case "/app.js":
		return path
	case "/dashboard2.js":
		return path
	case "/login.js":
		return path
	case "/managed.js":
		return path
	case "/style.css":
		return path
	default:
		return "unknown"
	}
}

func clientFamily(ua string) (string, string) {
	browser, os := "unknown", "unknown"
	switch {
	case strings.Contains(ua, "Edg"):
		browser = "Edge"
	case strings.Contains(ua, "CriOS") || strings.Contains(ua, "Chrome"):
		browser = "Chrome"
	case strings.Contains(ua, "FxiOS") || strings.Contains(ua, "Firefox"):
		browser = "Firefox"
	case strings.Contains(ua, "Safari"):
		browser = "Safari"
	}
	switch {
	case strings.Contains(ua, "iPhone") || strings.Contains(ua, "iPad"):
		os = "iOS"
	case strings.Contains(ua, "Android"):
		os = "Android"
	case strings.Contains(ua, "Windows"):
		os = "Windows"
	case strings.Contains(ua, "Mac OS"):
		os = "macOS"
	case strings.Contains(ua, "Linux"):
		os = "Linux"
	}
	return browser, os
}

// Never include raw header values in the export: a foreign Origin or
// Fetch-Site header can contain arbitrary attacker-controlled text.
func originCategory(r *http.Request) string {
	switch r.Header.Get("Origin") {
	case "":
		return "missing"
	case "null":
		return "null"
	case requestOrigin("http", r.Host):
		return "matching"
	default:
		return "other"
	}
}

func fetchSiteCategory(r *http.Request) string {
	switch site := r.Header.Get("Sec-Fetch-Site"); site {
	case "":
		return "missing"
	case "same-origin", "same-site", "cross-site", "none":
		return site
	default:
		return "other"
	}
}

func (s *Server) securityDenialHeaders(w http.ResponseWriter, r *http.Request, status int, reason string) {
	id, _ := randomToken()
	browser, os := clientFamily(r.UserAgent())
	method := r.Method
	if method != "GET" && method != "POST" && method != "HEAD" && method != "OPTIONS" {
		method = "other"
	}
	s.security.add(securityEvent{Time: time.Now().UTC(), RequestID: id, Method: method, Endpoint: safeEndpoint(r.URL.Path), SourceIP: sourceIP(r), Browser: browser, OS: os, Status: status, Reason: reason, Origin: originCategory(r), FetchSite: fetchSiteCategory(r)})
	w.Header().Set("X-FMHC-Request-ID", id)
	w.Header().Set("X-FMHC-Reason", reason)
}

func (s *Server) securityDeny(w http.ResponseWriter, r *http.Request, status int, reason string) {
	s.securityDenialHeaders(w, r, status, reason)
	http.Error(w, reason, status)
}
