package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"strings"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/history"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/platform"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/webui"
)

var version = "dev"
var commit = "unknown"
var checkpoint = "0"

func main() {
	versionFlag := flag.Bool("version", false, "Print version and source commit")
	noBrowser := flag.Bool("no-browser", false, "Do not open browser")
	dataDir := flag.String("data-dir", "", "Absolute data directory (default: user config/FMHC)")
	openwrtCredentials := flag.Bool("openwrt-credentials", false, "Use /etc/fmhc key and separate external data directory (Linux root only)")
	serviceMount := flag.String("openwrt-service-mount", "", "OpenWrt service: verified external mount root")
	serviceDevice := flag.String("openwrt-service-device", "", "OpenWrt service: verified block device")
	updateHelper := flag.String("openwrt-update-helper", "", "Internal independent OpenWrt update helper")
	updateUUID := flag.String("openwrt-update-uuid", "", "Internal OpenWrt update USB identity")
	serviceCheck := flag.Bool("openwrt-service-check", false, "Validate verified mount and configuration without starting or writing data")
	selfTest := flag.Bool("self-test", false, "Run non-destructive loopback smoke test")
	initLAN := flag.Bool("init-lan", false, "Offline: initialize administrator password")
	resetPassword := flag.Bool("reset-password", false, "Offline: replace administrator password")
	password := flag.String("password", "", "Administrator password (prefer interactive input)")
	backup := flag.String("history-backup", "", "Offline: save history to a new absolute directory")
	restore := flag.String("history-restore", "", "Offline: restore from a verified history backup")
	restoreTo := flag.String("history-restore-to", "", "New absolute directory for isolated restored history")
	flag.Parse()
	if *updateHelper != "" {
		valid := flag.NArg() == 0
		flag.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "openwrt-update-helper", "openwrt-update-uuid", "openwrt-service-mount", "openwrt-service-device":
			default:
				valid = false
			}
		})
		if !valid || *serviceMount == "" || *serviceDevice == "" || *updateUUID == "" {
			fmt.Fprintln(os.Stderr, "update_helper_flags_invalid")
			os.Exit(1)
		}
		if err := webui.RunOpenWrtUpdateHelper(*updateHelper, *serviceMount, *serviceDevice, *updateUUID); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if *updateUUID != "" {
		fmt.Fprintln(os.Stderr, "update_helper_flags_invalid")
		os.Exit(1)
	}
	maintenance := false
	passwordGiven := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "password" {
			passwordGiven = true
		}
		if f.Name == "history-backup" || f.Name == "history-restore" || f.Name == "history-restore-to" {
			maintenance = true
		}
	})
	if (*serviceMount != "" || *serviceDevice != "" || *serviceCheck) && (!*openwrtCredentials || *serviceMount == "" || *serviceDevice == "" || !*noBrowser) {
		fmt.Fprintln(os.Stderr, "openwrt_service_requires_mount_device_credentials_and_no_browser")
		os.Exit(1)
	}
	if *openwrtCredentials && (*dataDir == "" || maintenance || *versionFlag || *selfTest || *initLAN || *resetPassword || passwordGiven || flag.NArg() != 0) {
		fmt.Fprintln(os.Stderr, "openwrt_credentials_require_explicit_data_dir_and_server_start")
		os.Exit(1)
	}
	if maintenance {
		if *versionFlag || *selfTest || *initLAN || *resetPassword || passwordGiven || flag.NArg() != 0 {
			fmt.Fprintln(os.Stderr, "history_maintenance_invalid_flags")
			os.Exit(1)
		}
		if err := historyMaintenance(*dataDir, *backup, *restore, *restoreTo); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if *initLAN || *resetPassword {
		if *versionFlag || *selfTest || (*initLAN && *resetPassword) || flag.NArg() != 0 {
			fmt.Fprintln(os.Stderr, "password operation flags invalid")
			os.Exit(1)
		}
		if err := configurePassword(*dataDir, *password, passwordGiven, *resetPassword); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("Administratorpasswort gespeichert. FMHC kann jetzt gestartet werden.")
		return
	}
	if passwordGiven || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "password parameter requires --init-lan or --reset-password")
		os.Exit(1)
	}
	if *versionFlag {
		fmt.Printf("FMHC %s %s\n", version, commit)
		return
	}
	if *selfTest {
		if e := smoke(); e != nil {
			fmt.Fprintln(os.Stderr, "SMOKE FAIL:", e)
			os.Exit(1)
		}
		if e := historyBackupSmoke(); e != nil {
			fmt.Fprintln(os.Stderr, "HISTORY SMOKE FAIL:", e)
			os.Exit(1)
		}
		if tested, err := webui.OpenWrtCredentialSelfTest(); err != nil {
			fmt.Fprintln(os.Stderr, "CREDENTIAL SMOKE FAIL:", err)
			os.Exit(1)
		} else if tested {
			fmt.Println("FMHC_NATIVE_CREDENTIAL_SMOKE=PASS")
		}
		fmt.Println("FMHC_NATIVE_HISTORY_BACKUP_SMOKE=PASS")
		fmt.Println("FMHC_NATIVE_SMOKE=PASS")
		return
	}
	if e := serve(*noBrowser, *dataDir, *openwrtCredentials, *serviceMount, *serviceDevice, *serviceCheck); e != nil {
		fmt.Fprintln(os.Stderr, "FMHC:", e)
		os.Exit(1)
	}
}

func configurePassword(override, password string, provided, reset bool) error {
	dir, err := platform.DataDirectory(override)
	if err != nil {
		return err
	}
	lock, err := platform.LockServer(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	if _, err := platform.LoadOrCreateServerConfig(executable); err != nil {
		return err
	}
	if !provided {
		password, err = platform.ReadPassword()
		if err != nil {
			return err
		}
	}
	if !webui.ValidNewPassword(password) {
		return fmt.Errorf("Neues Passwort: nicht leer, gültiges UTF-8")
	}
	return webui.ConfigureAuth(dir, password, reset)
}

func serve(noBrowser bool, override string, openwrtCredentials bool, serviceMount, serviceDevice string, serviceCheck bool) (retErr error) {
	ctx, stop := platform.Lifecycle(context.Background())
	defer stop()
	defer func() {
		if ctx.Err() != nil && retErr == nil {
			fmt.Println("FMHC_SHUTDOWN=PASS")
		}
	}()
	executable, e := os.Executable()
	if e != nil {
		return e
	}
	dir, e := platform.DataDirectory(override)
	if e != nil {
		return e
	}
	var cfg platform.ServerConfig
	var guard *webui.ServiceData
	if serviceMount != "" {
		fmt.Println("FMHC_STARTUP=mount_validation")
		guard, e = webui.OpenServiceData(dir, serviceMount, serviceDevice)
		if e != nil {
			return e
		}
		defer guard.Close()
		f, err := guard.OpenReleaseConfig(executable)
		if err != nil {
			return err
		}
		cfg, e = platform.ParseServerConfig(f)
		f.Close()
		if e != nil {
			return e
		}
		if _, e = cfg.ListenAddress(); e != nil {
			return e
		}
		fmt.Println("FMHC_MOUNT_GUARD=PASS")
		if serviceCheck {
			return nil
		}
		dir = guard.Path()
	} else {
		cfg, e = platform.LoadOrCreateServerConfig(executable)
		if e != nil {
			return e
		}
		if openwrtCredentials {
			if e = webui.ValidateOpenWrtDataDir(dir); e != nil {
				return e
			}
		}
	}
	bind, e := cfg.ListenAddress()
	if e != nil {
		return e
	}
	if ctx.Err() != nil {
		return nil
	}
	lock, e := platform.LockServer(dir)
	if e != nil {
		return e
	}
	defer lock.Close()
	access, e := webui.LoadAuth(dir)
	if e != nil {
		return e
	}
	var protector webui.CredentialProtector
	if openwrtCredentials {
		if guard != nil {
			protector, e = guard.Protector()
		} else {
			protector, e = webui.NewOpenWrtCredentialProtector(dir)
		}
		if e != nil {
			return e
		}
	}
	if ctx.Err() != nil {
		return nil
	}
	key, e := app.LoadIdentityKey(dir)
	if e != nil {
		return e
	}
	l, e := net.Listen("tcp4", bind)
	if e != nil {
		return fmt.Errorf("server listener %s unavailable: %w", bind, e)
	}
	defer l.Close()
	host := net.JoinHostPort("127.0.0.1", fmt.Sprint(cfg.Port))
	engine := app.NewEngine(key, version, commit)
	ui, e := webui.NewAuthenticated(host, engine.Run, stop, access, cfg.LocalhostOnly)
	if e != nil {
		return e
	}
	ui.SetLifecycle(ctx)
	ui.SetBuildIdentity(version, commit)
	ui.SetBuildCheckpoint(checkpoint)
	if guard != nil && os.Getppid() == 1 {
		if comm, err := os.ReadFile("/proc/1/comm"); err == nil && string(comm) == "procd\n" {
			ui.EnableServiceRestart()
			ui.EnableUpdateVerification(guard)
		}
	}
	if protector != nil {
		ui.SetDataDirectoryWithProtector(dir, protector)
	} else {
		ui.SetDataDirectory(dir)
	}
	defer ui.Stop()
	if guard != nil {
		if e = guard.Check(); e != nil {
			return e
		}
		guardDone := make(chan struct{})
		defer func() { stop(); <-guardDone }()
		go func() {
			defer close(guardDone)
			ticker := time.NewTicker(5 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if err := guard.Check(); err != nil {
						fmt.Fprintln(os.Stderr, "FMHC storage guard:", err)
						stop()
						return
					}
				}
			}
		}()
	}
	if ctx.Err() != nil {
		return nil
	}
	ui.SetHistoryStartupPhase("history_v3_validation")
	srv := &http.Server{Handler: ui, BaseContext: func(net.Listener) context.Context { return ctx }, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	fail := make(chan error, 1)
	go func() {
		err := srv.Serve(l)
		fail <- err
		if err != http.ErrServerClosed {
			stop()
		}
	}()
	defer srv.Close()
	fmt.Println("FMHC_STARTUP=http_ready")
	fmt.Println("FMHC_STARTUP=history_v3_validation")
	var budget *history.StorageBudget
	if openwrtCredentials {
		budget = history.NewStorageBudget(ctx, dir)
	}
	var cacheKey []byte
	if provider, ok := protector.(interface{ HistoryValidationKey() []byte }); ok {
		cacheKey = provider.HistoryValidationKey()
	}
	defer clear(cacheKey)
	historyStore := history.BeginUnifiedContext(ctx, dir, openwrtCredentials, budget, cacheKey)
	defer func() { _ = srv.Shutdown(context.Background()); ui.Stop(); historyStore.Close() }()
	if ctx.Err() != nil {
		return nil
	}
	ui.SetHistory(historyStore)
	ui.SetExtendedHistory(historyStore)
	ui.StartMonitoringOnStartup()
	fmt.Println("FMHC_STARTUP=monitor_initialized")
	historyStore.ValidateStartup(ctx)
	if ctx.Err() != nil {
		return nil
	}
	status := historyStore.Status()
	fmt.Printf("FMHC_HISTORY_V3=%s records=%d reason=%s validation_ms=%d cache_hits=%d full_checks=%d source=%s legacy_v1=%s\n", status.State, status.Records, status.Error, status.StartupDurationMS, status.StartupCacheHits, status.StartupFullChecks, status.CanonicalSource, status.LegacyV1Policy)
	if ctx.Err() != nil {
		return nil
	}
	clear(cacheKey)
	ui.FinishHistoryStartup()
	address := "http://" + host + "/"
	fmt.Println("FMHC", version, "· Read-only Mesh Health Center")
	fmt.Println("Bind:", bind, "LocalhostOnly:", cfg.LocalhostOnly)
	fmt.Println("Local UI:", address)
	if !cfg.LocalhostOnly {
		fmt.Println("LAN: HTTP unverschluesselt; nur vertrauenswuerdiges privates Netz. Firewall manuell (nicht verifiziert).")
		for _, url := range webui.LANURLs(fmt.Sprint(cfg.Port)) {
			fmt.Println("LAN UI:", url)
		}
	}
	fmt.Println("Zum Beenden die Schaltfläche in der Oberfläche oder Ctrl+C verwenden.")
	if !noBrowser {
		if e := platform.OpenBrowser(address); e != nil {
			fmt.Println("Browser bitte manuell über die lokale Adresse öffnen.")
		}
	}
	fmt.Println("FMHC_STARTUP=ready")
	if ctx.Err() == nil {
		if err := ui.PublishUpdateReadiness(); err != nil {
			fmt.Fprintln(os.Stderr, "FMHC_UPDATE_READINESS=unconfirmed:", err)
		}
	}
	select {
	case <-ctx.Done():
	case e := <-fail:
		if e != http.ErrServerClosed {
			retErr = fmt.Errorf("server stopped unexpectedly: %w", e)
		}
	}
	stop() // all HTTP and worker contexts are cancelled before waiting for locks.
	fmt.Println("FMHC_SHUTDOWN=draining_http")
	if err := srv.Shutdown(context.Background()); err != nil && retErr == nil {
		retErr = err
	}
	fmt.Println("FMHC_SHUTDOWN=draining_workers")
	ui.Stop()
	fmt.Println("FMHC_SHUTDOWN=closing_stores")
	return retErr
}

// Native smoke uses an actual loopback listener but no FRITZ! device or network target.
func smoke() error {
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return e
	}
	defer l.Close()
	host := l.Addr().String()
	dir, e := os.MkdirTemp("", "fmhc-auth-smoke-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	const fixturePassword = "synthetic-smoke-password"
	if e = webui.ConfigureAuth(dir, fixturePassword, false); e != nil {
		return e
	}
	access, e := webui.LoadAuth(dir)
	if e != nil {
		return e
	}
	ui, e := webui.NewAuthenticated(host, func(context.Context, app.Config, func(app.Progress)) app.Result {
		return app.Result{Report: model.Report{CompletionStatus: "complete"}}
	}, nil, access, true)
	if e != nil {
		return e
	}
	ui.SetDataDirectory(dir)
	srv := &http.Server{Handler: ui, ReadHeaderTimeout: 3 * time.Second}
	go srv.Serve(l)
	defer srv.Close()
	defer ui.Stop()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{Proxy: nil}, Jar: jar}
	base := "http://" + host
	login, e := client.Post(base+"/api/login", "application/json", strings.NewReader(`{"password":"`+fixturePassword+`"}`))
	if e != nil {
		return e
	}
	login.Body.Close()
	if login.StatusCode != 200 {
		return fmt.Errorf("login smoke failed")
	}
	res, e := client.Get(base + "/")
	if e != nil {
		return e
	}
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(body), "FRITZ!Mesh Health Center · Dashboard") ||
		!strings.Contains(string(body), `id="dashboard-series"`) || !strings.Contains(string(body), `id="dashboard-topology"`) {
		return fmt.Errorf("M07 UI asset smoke failed")
	}
	res, e = client.Get(base + "/api/session")
	if e != nil {
		return e
	}
	var session struct {
		Token string `json:"token"`
	}
	e = json.NewDecoder(res.Body).Decode(&session)
	res.Body.Close()
	if e != nil || len(session.Token) != 64 {
		return fmt.Errorf("session smoke failed")
	}
	res, e = client.Get(base + "/api/status")
	if e != nil {
		return e
	}
	res.Body.Close()
	if res.StatusCode != 403 {
		return fmt.Errorf("token boundary failed")
	}
	r, e := http.NewRequest("GET", base+"/api/status", nil)
	if e != nil {
		return e
	}
	r.Header.Set("X-FMHC-Token", session.Token)
	res, e = client.Do(r)
	if e != nil {
		return e
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("authorized status failed")
	}
	res, e = client.Get(base + "/api/dashboard")
	if e != nil {
		return e
	}
	res.Body.Close()
	if res.StatusCode != 403 {
		return fmt.Errorf("dashboard token boundary failed")
	}
	r, e = http.NewRequest("GET", base+"/api/dashboard", nil)
	if e != nil {
		return e
	}
	r.Header.Set("X-FMHC-Token", session.Token)
	res, e = client.Do(r)
	if e != nil {
		return e
	}
	var dashboard struct {
		SchemaVersion int    `json:"schema_version"`
		State         string `json:"state"`
	}
	e = json.NewDecoder(res.Body).Decode(&dashboard)
	res.Body.Close()
	if e != nil || res.StatusCode != 200 || dashboard.SchemaVersion != 1 || dashboard.State != "unavailable" {
		return fmt.Errorf("authorized empty dashboard failed")
	}
	r, e = http.NewRequest("POST", base+"/api/start", strings.NewReader(`{"confirmed":true,"targets":[{"endpoint":"https://10.0.0.1:49443"}]}`))
	if e != nil {
		return e
	}
	r.Header.Set("X-FMHC-Token", session.Token)
	r.Header.Set("Origin", base)
	r.Header.Set("Content-Type", "application/json")
	res, e = client.Do(r)
	if e != nil {
		return e
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("synthetic run failed")
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		r, _ = http.NewRequest("GET", base+"/api/status", nil)
		r.Header.Set("X-FMHC-Token", session.Token)
		res, e = client.Do(r)
		if e != nil {
			return e
		}
		body, _ = io.ReadAll(io.LimitReader(res.Body, 1<<20))
		res.Body.Close()
		if strings.Contains(string(body), "\"completion_status\":\"complete\"") {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return fmt.Errorf("synthetic completion missing")
}
