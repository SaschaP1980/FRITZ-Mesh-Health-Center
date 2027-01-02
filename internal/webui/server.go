// Package webui serves the loopback UI or an explicitly secured LAN UI.
package webui

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/health"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/history"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/report"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

//go:embed assets/*
var assets embed.FS

type RunFunc func(context.Context, app.Config, func(app.Progress)) app.Result

type state struct {
	RunID           string             `json:"run_id"`
	Running         bool               `json:"running"`
	Progress        app.Progress       `json:"progress"`
	Result          *app.Result        `json:"result,omitempty"`
	InventoryUpdate string             `json:"inventory_update,omitempty"`
	ManagedView     *managedView       `json:"managed_view,omitempty"`
	History         *history.Status    `json:"history,omitempty"`
	HistoryExtended *history.Status    `json:"history_extended,omitempty"`
	Health          *health.Report     `json:"health,omitempty"`
	Monitor         *monitorStatus     `json:"monitor,omitempty"`
	Diagnostics     []targetDiagnostic `json:"target_diagnostics,omitempty"`
	Aliases         *aliasView         `json:"aliases,omitempty"`
	ManualTargets   *manualView        `json:"manual_targets,omitempty"`

	NetworkDevices     *networkView       `json:"network_devices,omitempty"`
	ClientWatch        *watchView         `json:"client_watch,omitempty"`
	MonitorPreferences *monitorPreference `json:"monitor_preferences,omitempty"`

	normalized *telemetry.Batch
}

type Server struct {
	host               string
	auth               *AuthAccess
	security           securityRing
	lanPort            string
	token              string
	run                RunFunc
	exit               func()
	lifecycle          context.Context
	cancelLifecycle    context.CancelFunc
	mu                 sync.Mutex
	state              state
	cancel             context.CancelFunc
	stopping           bool
	serviceRestart     bool
	restartInProgress  bool
	mutationGate       sync.RWMutex
	updateCheckMu      sync.Mutex
	updateHistoryMu    sync.Mutex
	updateProgressMu   sync.Mutex
	updateProgress     updateProgress
	updateStorage      *ServiceData
	done               chan struct{}
	profile            *profileStore
	observing          bool
	ad01               clientAD01View
	observeCertificate certificateObserver

	previousTelemetry         *telemetry.Snapshot
	previousTelemetryRevision string
	history                   *history.Store
	historyExtended           *history.Store
	historyStartupPhase       string
	historyPageBusy           bool
	healthReport              health.Report
	dashboard                 dashboardView
	monitor                   monitorSession
	aliasBook                 aliasBook
	aliasState                string
	aliasObservation          aliasObservation
	aliasCache                aliasCache
	topologyPreview           *topologyPreview

	watchBook               watchBook
	watchState              string
	networkLatest           *discovery.ClientSnapshot
	networkRunID            string
	networkTarget           string
	networkRevision         string
	networkFollowup         *networkFollowup
	networkAPs              map[string]string
	lastNetworkAssociations diagnosticAssociationCache
	watchEnrollment         watchEnrollment
	watchLatest             *discovery.WatchSnapshot
	watchTargetID           string
	watchLatestRunID        string
	watchHistory            watchHistoryBook
	watchHistoryState       string
	watchObservations       watchObservationBook
	watchObservationState   string

	monitorPreference       monitorPreference
	monitorStartupAttempted bool

	reconnectBook       reconnectBook
	reconnectBlocked    bool
	reconnectAuditError string
	reconnectPending    *reconnectJob
	reconnectActive     *reconnectJob
	reconnectLast       reconnectView
	reconnectDismissals reconnectDismissalBook

	manualBook      manualBook
	manualState     string
	buildVersion    string
	buildCommit     string
	buildCheckpoint string
}

// newServer allocates shared engine state. Production uses NewAuthenticated.
func newServer(host string, run RunFunc, exit func()) (*Server, error) {
	h, p, err := net.SplitHostPort(host)
	if err != nil || h != "127.0.0.1" || p == "" || p == "0" || run == nil {
		return nil, errors.New("loopback_required")
	}
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return nil, errors.New("session_random_unavailable")
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Server{host: host, token: hex.EncodeToString(b), run: run, exit: exit, profile: defaultProfileStore(), lifecycle: ctx, cancelLifecycle: cancel}, nil
}

// NewAuthenticated is the only production web-server constructor.
func NewAuthenticated(host string, run RunFunc, exit func(), access *AuthAccess, localhostOnly bool) (*Server, error) {
	if access == nil {
		return nil, errors.New("SETUP_REQUIRED")
	}
	s, err := newServer(host, run, exit)
	if err != nil {
		return nil, err
	}
	s.auth = access
	if !localhostOnly {
		_, s.lanPort, _ = net.SplitHostPort(host)
	}
	return s, nil
}

// SetLifecycle binds all workers to the process signal context before startup.
func (s *Server) SetLifecycle(parent context.Context) {
	if s.cancelLifecycle != nil {
		s.cancelLifecycle()
	}
	s.lifecycle, s.cancelLifecycle = context.WithCancel(parent)
}
func (s *Server) lifecycleContext() context.Context {
	if s.lifecycle == nil {
		return context.Background()
	}
	return s.lifecycle
}

// SetDataDirectory resolves V1 and V2 through the same provider and root.
// Call only during startup, before serving HTTP.
func (s *Server) SetDataDirectory(dir string) {
	s.SetDataDirectoryWithProtector(dir, nativeCredentialProtector())
}

// SetDataDirectoryWithProtector installs the explicitly selected provider before serving.
func (s *Server) SetDataDirectoryWithProtector(dir string, protector CredentialProtector) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.profile = profileStoreAt(dir, 1, protector)
}

// SetHistoryStartupPhase publishes validation state without exposing partial stores.
func (s *Server) SetHistoryStartupPhase(phase string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.historyStartupPhase = phase
}

// SetHistory installs the local store, including a validating startup store.
func (s *Server) SetHistory(store *history.Store) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history = store
	s.initTopologyPreviewLocked()
	s.refreshHealthLocked(0, "")
	s.initAliasesLocked()
	s.initManualLocked()
	s.initWatchLocked()
	s.initWatchHistoryLocked()
	s.initReconnectLocked()
	s.initReconnectDismissalsLocked()
	s.initMonitorPreferenceLocked()
}

// FinishHistoryStartup enables historical consumers without resetting a live session.
func (s *Server) FinishHistoryStartup() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initAliasesLocked()
	s.initWatchHistoryLocked()
	if !s.state.Running {
		s.refreshHealthLocked(s.monitor.status.IntervalSeconds, "")
	}
	s.historyStartupPhase = ""
}

// SetBuildIdentity is called before the server starts serving.
func (s *Server) SetBuildIdentity(version, commit string) {
	s.buildVersion, s.buildCommit = version, commit
}

// SetBuildCheckpoint is called before the server starts serving.
func (s *Server) SetBuildCheckpoint(checkpoint string) { s.buildCheckpoint = checkpoint }

// A browser may serialize the origin as null under a privacy policy.
// Only allow that on POSTs with a non-safelisted header (and no CORS
// permission); protected API handlers still require a valid session/token.
func allowedBrowserOrigin(r *http.Request, origin string) bool {
	if origin == "" || origin == requestOrigin("http", r.Host) {
		return true
	}
	if origin != "null" || r.Method != "POST" {
		return false
	}
	if r.URL.Path == "/login" {
		return r.Header.Get("Sec-Fetch-Site") == "same-origin"
	}
	if r.URL.Path == "/api/login" {
		return r.Header.Get("X-FMHC-Login") == "1" && r.Header.Get("Content-Type") == "application/json"
	}
	return r.Header.Get("X-FMHC-Token") != ""
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	// no-referrer can force Origin: null on same-origin POSTs in browsers.
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	csrf := s.token
	if s.auth != nil {
		_, port, _ := net.SplitHostPort(s.host)
		if reason := requestBoundary(r, port, s.lanPort == ""); reason != "" {
			s.securityDeny(w, r, 403, reason)
			return
		}
		if r.URL.RawQuery != "" {
			s.securityDeny(w, r, 403, "HOST_NOT_ALLOWED")
			return
		}
		site, origin := r.Header.Get("Sec-Fetch-Site"), r.Header.Get("Origin")
		if (site != "" && site != "same-origin" && site != "none") || !allowedBrowserOrigin(r, origin) {
			s.securityDeny(w, r, 403, "ORIGIN_NOT_ALLOWED")
			return
		}
		if r.Method == "GET" && r.URL.Path == "/fmhc-logo.svg" {
			s.asset(w, "fmhc-logo.svg", "image/svg+xml")
			return
		}
		if r.Method == "POST" && r.URL.Path == "/login" {
			s.loginFormRequest(w, r)
			return
		}
		if r.Method == "POST" && r.URL.Path == "/api/login" {
			s.loginRequest(w, r)
			return
		}
		if r.Method == "GET" {
			switch r.URL.Path {
			case "/login.js":
				s.asset(w, "login.js", "text/javascript; charset=utf-8")
				return
			case "/style.css":
				s.asset(w, "style.css", "text/css; charset=utf-8")
				return
			}
		}
		id, sessionCSRF, reason := s.auth.session(r)
		if reason != "" {
			if r.Method == "GET" && r.URL.Path == "/" {
				s.loginPage(w, r, 200, "", 0)
				return
			}
			s.securityDeny(w, r, 401, reason)
			return
		}
		csrf = sessionCSRF
		if r.Method == "POST" && r.URL.Path == "/api/logout" {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-FMHC-Token")), []byte(csrf)) != 1 {
				s.securityDeny(w, r, 403, "CSRF_TOKEN_INVALID")
				return
			}
			s.auth.mu.Lock()
			delete(s.auth.sessions, id)
			s.auth.mu.Unlock()
			setSessionCookie(w, "")
			writeJSON(w, map[string]bool{"logged_out": true})
			return
		}
		// In LAN mode preserve the existing router credential boundary even
		// for a browser running on the server itself.
		if s.lanPort != "" && r.URL.Path == "/api/profile/load" {
			s.securityDeny(w, r, 403, "NETWORK_NOT_ALLOWED")
			return
		}
	} else {
		// Existing unit tests exercise the mesh handlers with an isolated token.
		host, _, e := net.SplitHostPort(r.RemoteAddr)
		if e != nil || host != "127.0.0.1" || (r.Host != s.host && !(s.host == "127.0.0.1:80" && r.Host == "127.0.0.1")) || r.URL.RawQuery != "" {
			http.Error(w, "Forbidden", 403)
			return
		}
		if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
			http.Error(w, "Forbidden", 403)
			return
		}
		if r.Method == "POST" && r.Header.Get("Origin") != requestOrigin("http", r.Host) {
			http.Error(w, "Forbidden", 403)
			return
		}
	}
	if r.Method == "GET" {
		switch r.URL.Path {
		case "/":
			s.asset(w, "index.html", "text/html; charset=utf-8")
			return
		case "/app.js":
			s.asset(w, "app.js", "text/javascript; charset=utf-8")
			return
		case "/history-worker.js":
			s.asset(w, "history-worker.js", "text/javascript; charset=utf-8")
			return
		case "/dashboard2.js":
			s.asset(w, "dashboard2.js", "text/javascript; charset=utf-8")
			return
		case "/managed.js":
			s.asset(w, "managed.js", "text/javascript; charset=utf-8")
			return
		case "/style.css":
			s.asset(w, "style.css", "text/css; charset=utf-8")
			return
		case "/api/session":
			s.mu.Lock()
			info := CredentialInfo{Provider: "unavailable"}
			if s.profile != nil && s.profile.protector != nil {
				info = s.profile.protector.Info()
			}
			s.mu.Unlock()
			bind := s.host
			firewall := "not_needed"
			var lanURLs []string
			if s.lanPort != "" {
				bind = "0.0.0.0:" + s.lanPort
				firewall = "manual_not_verified"
				lanURLs = LANURLs(s.lanPort)
			}
			writeJSON(w, map[string]any{"token": csrf, "credential_provider": info, "build_version": s.buildVersion, "build_checkpoint": s.buildCheckpoint, "source_commit": s.buildCommit, "server_mode": map[string]any{"localhost_only": s.lanPort == "", "bind": bind, "url": "http://" + r.Host + "/", "firewall": firewall, "https": false, "lan_urls": lanURLs, "service_restart": s.serviceRestart, "update_supported": s.updateSupported()}})
			return
		}
	}
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		http.NotFound(w, r)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-FMHC-Token")), []byte(csrf)) != 1 {
		s.securityDeny(w, r, 403, "CSRF_TOKEN_INVALID")
		return
	}
	// Restart excludes all other authenticated API mutations until the
	// shutdown flag is visible. Shared locks preserve existing concurrency
	// between normal requests.
	if r.Method == "POST" {
		if r.URL.Path == "/api/service/restart" || r.URL.Path == "/api/update/execute" || r.URL.Path == "/api/update/verify" || r.URL.Path == "/api/update/install" || r.URL.Path == "/api/update/archive" {
			if !s.mutationGate.TryLock() {
				http.Error(w, "restart_busy", 409)
				return
			}
			defer s.mutationGate.Unlock()
			s.mu.Lock()
			restarting := s.restartInProgress
			s.mu.Unlock()
			if restarting {
				http.Error(w, "service_stopping", 409)
				return
			}
		} else {
			s.mutationGate.RLock()
			defer s.mutationGate.RUnlock()
			s.mu.Lock()
			restarting := s.restartInProgress
			s.mu.Unlock()
			if restarting {
				http.Error(w, "service_stopping", 409)
				return
			}
		}
	}
	// During startup allow authenticated reads and shutdown, but never let
	// state-changing operations race with initialization of protected stores.
	s.mu.Lock()
	loading := s.historyStartupPhase != ""
	monitorInitialized := s.history != nil && s.historyExtended != nil
	s.mu.Unlock()
	if loading && r.Method == "POST" && r.URL.Path != "/api/shutdown" && !(monitorInitialized && (r.URL.Path == "/api/monitor/start" || r.URL.Path == "/api/monitor/stop")) {
		http.Error(w, "history_startup_validating", http.StatusConflict)
		return
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /api/export/diagnostics":
		s.diagnosticSnapshotRequest(w)
	case "POST /api/export/diagnostic-history":
		s.diagnosticHistoryRequest(w, r)
	case "GET /api/export/security":
		b, _ := json.Marshal(s.security.snapshot())
		download(w, "fmhc-api-security.json", "application/json", b)
	case "POST /api/admin/password":
		s.adminPasswordRequest(w, r)
	case "GET /api/managed", "POST /api/managed/enable", "POST /api/managed/edit", "POST /api/managed/start", "POST /api/managed/forget", "POST /api/managed/trust-policy":
		s.managedRequest(w, r)
	case "POST /api/monitor/preferences":
		s.monitorPreferenceRequest(w, r)
	case "POST /api/monitor/start", "POST /api/monitor/stop":
		s.monitorRequest(w, r)
	case "POST /api/history/page":
		s.historicalPageRequest(w, r)
	case "POST /api/history/watch":
		s.historicalWatchRequest(w, r)
	case "POST /api/history/reconnect":
		s.historicalReconnectRequest(w, r)
	case "POST /api/history/range":
		s.historyRangeRequest(w, r)
	case "POST /api/history/archive":
		s.historyArchiveRequest(w, r)
	case "GET /api/history/policy", "POST /api/history/policy":
		s.historyPolicyRequest(w, r)
	case "GET /api/dashboard":
		s.dashboardRequest(w)
	case "POST /api/clients/reconnect":
		s.reconnectRequest(w, r)
	case "POST /api/clients/reconnect/dismiss":
		s.reconnectDismissRequest(w, r)
	case "POST /api/clients/watch":
		s.watchRequest(w, r)
	case "POST /api/clients/snapshot":
		s.clientRequest(w, r)
	case "POST /api/clients/test":
		s.startAD01(w, r)
	case "GET /api/clients/test-status", "POST /api/clients/test-cancel":
		s.ad01Request(w, r)
	case "POST /api/manual-targets/edit":
		s.manualRequest(w, r)
	case "POST /api/aliases/edit":
		s.aliasRequest(w, r)
	case "GET /api/status":
		if !s.mu.TryLock() {
			http.Error(w, "status_temporarily_busy", http.StatusServiceUnavailable)
			return
		}
		v := s.state
		if s.lanPort != "" && v.ManagedView != nil {
			view := s.managedViewForClient(*v.ManagedView)
			v.ManagedView = &view
		}
		monitor := s.monitorViewLocked()
		v.Monitor = &monitor
		if s.history != nil {
			status, ok := s.history.TryUIStatus()
			if !ok {
				s.mu.Unlock()
				http.Error(w, "status_temporarily_busy", http.StatusServiceUnavailable)
				return
			}
			v.History = &status
		}
		if s.historyExtended != nil {
			if s.historyExtended == s.history && v.History != nil {
				v.HistoryExtended = v.History
			} else {
				status, ok := s.historyExtended.TryUIStatus()
				if !ok {
					s.mu.Unlock()
					http.Error(w, "status_temporarily_busy", http.StatusServiceUnavailable)
					return
				}
				v.HistoryExtended = &status
			}
		}
		if s.historyStartupPhase != "" {
			if v.History == nil {
				v.History = &history.Status{State: "validating", Error: s.historyStartupPhase}
			}
			if v.HistoryExtended == nil {
				v.HistoryExtended = &history.Status{State: "validating", Error: s.historyStartupPhase}
			}
		}
		healthView := s.healthViewLocked(time.Now(), monitor, v.History)
		v.Health = &healthView
		aliases := s.aliasViewLocked()
		v.Aliases = &aliases
		manual := s.manualViewLocked()
		v.ManualTargets = &manual
		watch := s.watchViewLocked()
		v.ClientWatch = &watch
		network := s.networkViewLocked()
		v.NetworkDevices = &network
		prefs := s.monitorPreference
		v.MonitorPreferences = &prefs
		s.mu.Unlock()
		writeJSON(w, v)
	case "POST /api/observe-certificate":
		var req struct {
			Endpoint  string `json:"endpoint"`
			Confirmed bool   `json:"confirmed"`
		}
		if decode(w, r, &req) != nil || !req.Confirmed || len(req.Endpoint) > 256 {
			http.Error(w, "Lokales Ziel bestätigen", 400)
			return
		}
		s.mu.Lock()
		if s.state.Running || s.stopping || s.observing || s.monitor.status.Active {
			s.mu.Unlock()
			http.Error(w, "Anwendung beschäftigt", 409)
			return
		}
		s.observing = true
		s.mu.Unlock()
		defer func() { s.mu.Lock(); s.observing = false; s.mu.Unlock() }()
		info, err := tr064.ObserveCertificate(r.Context(), req.Endpoint)
		if err != nil {
			writeJSON(w, map[string]string{"error_class": tr064.Code(err)})
			return
		}
		writeJSON(w, info)
	case "POST /api/profile/save", "POST /api/profile/load", "POST /api/profile/delete":
		s.profileRequest(w, r)
	case "POST /api/inspect-certificate":
		var req struct {
			Data []byte `json:"data"`
		}
		if decode(w, r, &req) != nil {
			http.Error(w, "Ungültige Zertifikatsdatei", 400)
			return
		}
		info, err := inspectCertificate(req.Data, time.Now())
		if err != nil {
			http.Error(w, "Zertifikat ungültig, mehrdeutig oder außerhalb der Gültigkeit", 400)
			return
		}
		writeJSON(w, info)
	case "POST /api/start", "POST /api/throughput":
		var cfg app.Config
		if decode(w, r, &cfg) != nil {
			http.Error(w, "target_input_invalid", 400)
			return
		}
		if cfg.MeshOnly {
			http.Error(w, "mesh_telemetry_requires_managed_master", 400)
			return
		}
		if cfg.ThroughputOnly != (r.URL.Path == "/api/throughput") {
			http.Error(w, "throughput_requires_confirmed_https_target", 400)
			return
		}
		if err := app.ValidateConfig(cfg); err != nil {
			http.Error(w, startErrorCode(err), 400)
			return
		}
		for _, t := range cfg.Targets {
			if err := tr064.ValidateEndpoint(t.Endpoint, tr064.Credentials{Username: t.Username, Password: t.Password}, t.Fingerprint); err != nil {
				http.Error(w, "target_input_invalid", 400)
				return
			}
		}
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			http.Error(w, "run_id_unavailable", 500)
			return
		}
		id := hex.EncodeToString(b)
		if !s.start(cfg, id) {
			http.Error(w, "run_busy", 409)
			return
		}
		writeJSON(w, struct {
			Started bool   `json:"started"`
			RunID   string `json:"run_id"`
		}{true, id})
	case "POST /api/cancel":
		s.mu.Lock()
		if s.cancel == nil || !s.state.Running || r.Header.Get("X-FMHC-Run-ID") != s.state.RunID {
			s.mu.Unlock()
			http.Error(w, "run_not_current", 409)
			return
		}
		s.cancel()
		s.mu.Unlock()
		writeJSON(w, map[string]bool{"cancel_requested": true})
	case "GET /api/update/branches":
		s.updateBranchesRequest(w, r)
	case "POST /api/update/execute":
		s.updateExecuteRequest(w, r)
	case "GET /api/update/check", "POST /api/update/check":
		s.updateCheckRequest(w, r)
	case "GET /api/update/progress":
		s.updateProgressRequest(w)
	case "GET /api/update/history":
		s.updateHistoryRequest(w)
	case "GET /api/update/status":
		s.updateStatusRequest(w)
	case "POST /api/update/archive":
		s.updateArchiveRequest(w, r)
	case "POST /api/update/install":
		s.updateInstallRequest(w, r)
	case "POST /api/update/verify":
		s.updateVerifyRequest(w, r)
	case "POST /api/service/restart":
		s.serviceRestartRequest(w, r)
	case "POST /api/shutdown":
		s.mu.Lock()
		s.stopping = true
		s.monitorStopLocked("shutdown")
		if s.cancel != nil {
			s.cancel()
		}
		s.mu.Unlock()
		writeJSON(w, map[string]bool{"shutdown": true})
		if s.exit != nil {
			go s.exit()
		}
	case "GET /api/export/history":
		s.mu.Lock()
		store, running := s.history, s.state.Running
		s.mu.Unlock()
		if store == nil || running {
			http.Error(w, "Historie nicht verfügbar oder Lauf aktiv", 409)
			return
		}
		b, err := store.ExportRecent()
		if err != nil {
			http.Error(w, "Historienexport nicht verfügbar", 409)
			return
		}
		download(w, "fmhc-history.json", "application/json", b)
	case "GET /api/export/telemetry":
		s.mu.Lock()
		var batch *telemetry.Batch
		if id := r.Header.Get("X-FMHC-Run-ID"); id != "" && id == s.state.RunID && !s.state.Running {
			batch = s.state.normalized
		}
		s.mu.Unlock()
		if batch == nil {
			http.Error(w, "Keine normalisierte Telemetrie vorhanden", 409)
			return
		}
		b, e := json.Marshal(batch)
		if e != nil {
			http.Error(w, "Export fehlgeschlagen", 500)
			return
		}
		download(w, "fmhc-telemetry.json", "application/json", b)
	case "GET /api/export/peer-qualification":
		res := s.result(r.Header.Get("X-FMHC-Run-ID"))
		if res == nil || res.PeerQualification == nil || res.Report.RunKind != "peer_qualification" || res.PeerQualification.RunID != res.Report.RunID {
			http.Error(w, "Keine aktuelle Q7-Quellendiagnose vorhanden", 409)
			return
		}
		b, e := json.Marshal(res.PeerQualification)
		if e != nil {
			http.Error(w, "Export fehlgeschlagen", 500)
			return
		}
		download(w, "fmhc-peer-qualification.json", "application/json", b)
	case "GET /api/export/collector":
		res := s.result(r.Header.Get("X-FMHC-Run-ID"))
		if res == nil || res.Collector == nil || res.Report.RunKind != "mesh_telemetry" || res.Collector.RunID != res.Report.RunID {
			http.Error(w, "Keine aktuelle Collector-Telemetrie vorhanden", 409)
			return
		}
		b, e := json.Marshal(res.Collector)
		if e != nil {
			http.Error(w, "Export fehlgeschlagen", 500)
			return
		}
		download(w, "fmhc-collector.json", "application/json", b)
	case "GET /api/export/extended":
		res := s.result(r.Header.Get("X-FMHC-Run-ID"))
		if res == nil || res.Extended == nil || res.Report.RunKind != "extended_discovery" {
			http.Error(w, "Keine Extended Discovery vorhanden", 409)
			return
		}
		b, e := json.Marshal(res.Extended)
		if e != nil {
			http.Error(w, "Export fehlgeschlagen", 500)
			return
		}
		download(w, "fmhc-extended-discovery.json", "application/json", b)
	case "GET /api/export/json", "GET /api/export/markdown":
		res := s.result(r.Header.Get("X-FMHC-Run-ID"))
		if res == nil {
			http.Error(w, "Kein Bericht vorhanden", 409)
			return
		}
		if r.URL.Path == "/api/export/json" {
			b, e := report.JSON(res.Report)
			if e != nil {
				http.Error(w, "Export fehlgeschlagen", 500)
				return
			}
			download(w, "fmhc-report.json", "application/json", b)
		} else {
			download(w, "fmhc-report.md", "text/markdown; charset=utf-8", report.Markdown(res.Report))
		}
	case "POST /api/export/local":
		var req struct {
			Confirmed bool `json:"confirmed"`
		}
		if decode(w, r, &req) != nil || !req.Confirmed {
			http.Error(w, "Lokale Rohdaten müssen ausdrücklich bestätigt werden", 400)
			return
		}
		res := s.result(r.Header.Get("X-FMHC-Run-ID"))
		if res == nil {
			http.Error(w, "Kein Bericht vorhanden", 409)
			return
		}
		b, e := json.MarshalIndent(res.Local, "", "  ")
		if e != nil {
			http.Error(w, "Export fehlgeschlagen", 500)
			return
		}
		download(w, "fmhc-local-private.json", "application/json", b)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) asset(w http.ResponseWriter, name, ct string) {
	b, e := assets.ReadFile("assets/" + name)
	if e != nil {
		http.Error(w, "Asset fehlt", 500)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Write(b)
}
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}
func download(w http.ResponseWriter, name, ct string, b []byte) {
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", "attachment; filename="+name)
	w.Write(b)
}
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	if r.Header.Get("Content-Type") != "application/json" {
		return errors.New("json_required")
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return e
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("trailing_data")
	}
	return nil
}
func startErrorCode(err error) string {
	switch err.Error() {
	case "confirm_own_network_and_targets", "latency_requires_one_target_without_credentials", "mesh_telemetry_requires_one_https_master", "throughput_requires_confirmed_https_target", "auth_test_requires_one_https_target", "measurement_context_invalid", "target_input_invalid", "provide_both_username_and_password_or_neither":
		return err.Error()
	default:
		return "target_input_invalid"
	}
}

func (s *Server) start(cfg app.Config, id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.startLocked(cfg, id)
}

func (s *Server) startLocked(cfg app.Config, id string) bool {
	return s.startManagedLocked(cfg, id, "")
}

func (s *Server) startManagedLocked(cfg app.Config, id, revision string) bool {
	if s.state.Running || s.stopping || s.observing || s.monitor.status.Active {
		return false
	}
	before := revision
	done := make(chan struct{})
	if revision != "" {
		p, err := loadManaged(s.managedStore())
		if err != nil || p.Revision != revision {
			return false
		}
		if cfg.PeerQualification {
			s.attachPeerQualificationTrust(&cfg, p, &revision, id, done)
			if app.ValidateConfig(cfg) != nil {
				return false
			}
		} else {
			s.attachManagedTrust(&cfg, p, &revision)
		}
	}
	ctx, cancel := context.WithCancel(s.lifecycleContext())
	s.cancel = cancel
	s.done = done
	s.state = state{RunID: id, Running: true, Progress: app.Progress{Total: len(cfg.Targets), Phase: "starting"}}
	go func() {
		defer cancel()
		r := s.run(ctx, cfg, func(p app.Progress) { s.mu.Lock(); s.state.Progress = p; s.mu.Unlock() })
		r.Report.RunID = id
		if r.Collector != nil {
			r.Collector.RunID = id
		}
		if r.PeerQualification != nil {
			r.PeerQualification.RunID = id
		}
		if r.PeerServiceAudit != nil {
			r.PeerServiceAudit.RunID = id
		}
		r.Report.TargetScope.Authorization = "explicit_start_request"
		s.mu.Lock()
		if s.lifecycleContext().Err() != nil {
			s.state.Running = false
			s.cancel = nil
			close(s.done)
			s.mu.Unlock()
			return
		}
		if cfg.MeshOnly && !cfg.PeerQualification {
			s.recordTelemetry(revision, r.Report)
			s.observeAliasesLocked(revision, r)
			s.recordExtendedLocked(revision, r, nil, "")
			if s.history != nil && s.history.Unified() && revision != "" {
				s.refreshHealthLocked(s.monitor.status.IntervalSeconds, id)
			}
		}
		if revision != "" && r.Report.RunKind == "discovery" {
			s.state.ManagedView, s.state.InventoryUpdate = s.persistObservation(revision, r.Report)
		}
		s.publishTrustView(before, revision)
		if !cfg.PeerQualification {
			s.publishDiagnostics(revision, cfg, r.Report)
		}
		s.state.Running = false
		s.state.Result = &r
		s.cancel = nil
		close(s.done)
		s.mu.Unlock()
	}()
	return true
}
func (s *Server) result(id string) *app.Result {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" || id != s.state.RunID || s.state.Running {
		return nil
	}
	return s.state.Result
}
func (s *Server) Stop() {
	// Cancellation must not wait for the state mutex (history IO may hold it).
	if s.cancelLifecycle != nil {
		s.cancelLifecycle()
	}
	s.mu.Lock()
	s.stopping = true
	done := s.done
	if s.monitor.status.Active {
		done = s.monitor.done
		s.monitorStopLocked("shutdown")
	}
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()
	if done != nil {
		<-done // do not release store locks while a worker can still write
	}
}

func (s *Server) profileRequest(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Running || s.stopping || s.observing || s.monitor.status.Active {
		http.Error(w, "Anwendung beschäftigt", 409)
		return
	}
	var req struct {
		Confirmed       bool       `json:"confirmed"`
		KeepCredentials bool       `json:"keep_credentials"`
		Config          app.Config `json:"config"`
	}
	if decode(w, r, &req) != nil || !req.Confirmed {
		http.Error(w, "Lokale Speicherung oder Laden ausdrücklich bestätigen", 400)
		return
	}
	if _, err := loadManaged(s.managedStore()); !errors.Is(err, os.ErrNotExist) {
		http.Error(w, "managed_profile_active_or_unreadable", 409)
		return
	}
	switch r.URL.Path {
	case "/api/profile/save":
		if s.profile.save(req.Config, req.KeepCredentials) != nil {
			http.Error(w, "Geschützte lokale Speicherung fehlgeschlagen", 400)
			return
		}
		writeJSON(w, map[string]bool{"saved": true})
	case "/api/profile/load":
		cfg, err := s.profile.load()
		if err != nil {
			http.Error(w, "Kein lesbares geschütztes Profil vorhanden", 409)
			return
		}
		writeJSON(w, cfg)
	case "/api/profile/delete":
		if s.profile.remove() != nil {
			http.Error(w, "Lokales Profil konnte nicht gelöscht werden", 400)
			return
		}
		writeJSON(w, map[string]bool{"deleted": true})
	}
}
