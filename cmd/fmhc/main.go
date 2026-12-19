package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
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

func main() {
	versionFlag := flag.Bool("version", false, "Print version and source commit")
	noBrowser := flag.Bool("no-browser", false, "Do not open browser")
	dataDir := flag.String("data-dir", "", "Absolute data directory (default: user config/FMHC)")
	selfTest := flag.Bool("self-test", false, "Run non-destructive loopback smoke test")
	initLAN := flag.Bool("init-lan", false, "Offline: initialize dedicated LAN HTTPS CA and administrator password")
	backup := flag.String("history-backup", "", "Offline: save history to a new absolute directory")
	restore := flag.String("history-restore", "", "Offline: restore from a verified history backup")
	restoreTo := flag.String("history-restore-to", "", "New absolute directory for isolated restored history")
	flag.Parse()
	maintenance := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "history-backup" || f.Name == "history-restore" || f.Name == "history-restore-to" {
			maintenance = true
		}
	})
	if maintenance {
		if *versionFlag || *selfTest || *initLAN || flag.NArg() != 0 {
			fmt.Fprintln(os.Stderr, "history_maintenance_invalid_flags")
			os.Exit(1)
		}
		if err := historyMaintenance(*dataDir, *backup, *restore, *restoreTo); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if *initLAN {
		if *versionFlag || *selfTest || flag.NArg() != 0 {
			fmt.Fprintln(os.Stderr, "LAN initialization flags invalid")
			os.Exit(1)
		}
		executable, err := os.Executable()
		if err == nil {
			_, err = platform.LoadOrCreateServerConfig(executable)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		dir, err := platform.DataDirectory(*dataDir)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		password, cert, err := webui.InitLAN(dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("FMHC LAN administrator: admin")
		fmt.Println("Einmaliges Passwort (sicher verwahren, nicht weitergeben):", password)
		fmt.Println("Oeffentliches CA-Zertifikat zur Vertrauensinstallation:", cert)
		if public, err := os.ReadFile(cert); err == nil {
			fmt.Printf("CA-Datei SHA-256: %x\n", sha256.Sum256(public))
		}
		fmt.Println("fmhc.ini: LocalhostOnly=false setzen, danach FMHC neu starten.")
		return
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
		fmt.Println("FMHC_NATIVE_HISTORY_BACKUP_SMOKE=PASS")
		fmt.Println("FMHC_NATIVE_SMOKE=PASS")
		return
	}
	if e := serve(*noBrowser, *dataDir); e != nil {
		fmt.Fprintln(os.Stderr, "FMHC:", e)
		os.Exit(1)
	}
}

func serve(noBrowser bool, override string) error {
	executable, e := os.Executable()
	if e != nil {
		return e
	}
	cfg, e := platform.LoadOrCreateServerConfig(executable)
	if e != nil {
		return e
	}
	bind, e := cfg.ListenAddress()
	if e != nil {
		return e
	}
	dir, e := platform.DataDirectory(override)
	if e != nil {
		return e
	}
	var lan *webui.LANAccess
	if !cfg.LocalhostOnly {
		lan, e = webui.LoadLAN(dir)
		if e != nil {
			return e
		}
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
	ctx, stop := platform.Lifecycle(context.Background())
	defer stop()
	engine := app.NewEngine(key, version, commit)
	var ui *webui.Server
	if cfg.LocalhostOnly {
		ui, e = webui.New(host, engine.Run, stop)
	} else {
		ui, e = webui.NewLAN(cfg.Port, engine.Run, stop, lan)
	}
	if e != nil {
		return e
	}
	historyStore := history.Open(filepath.Join(dir, "history-v1"))
	defer historyStore.Close()
	ui.SetBuildIdentity(version, commit)
	ui.SetDataDirectory(dir)
	ui.SetHistory(historyStore)
	extendedStore := history.OpenExtended(filepath.Join(dir, "history-v2"))
	defer extendedStore.Close()
	ui.SetExtendedHistory(extendedStore)
	srv := &http.Server{Handler: ui, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	fail := make(chan error, 1)
	scheme := "http"
	if lan != nil {
		scheme = "https"
		srv.TLSConfig = lan.TLSConfig()
		go func() { fail <- srv.ServeTLS(l, "", "") }()
	} else {
		go func() { fail <- srv.Serve(l) }()
	}
	address := scheme + "://" + host + "/"
	fmt.Println("FMHC", version, "· Read-only Mesh Health Center")
	fmt.Println("Bind:", bind, "LocalhostOnly:", cfg.LocalhostOnly)
	fmt.Println("Local UI:", address)
	if lan != nil {
		fmt.Println("LAN: HTTPS + Administratorpasswort; Firewall manuell zu konfigurieren (nicht verifiziert).")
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
	select {
	case <-ctx.Done():
	case e := <-fail:
		if e != http.ErrServerClosed {
			return fmt.Errorf("server stopped unexpectedly: %w", e)
		}
	}
	ui.Stop()
	shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

// Native smoke uses an actual loopback listener but no FRITZ! device or network target.
func smoke() error {
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return e
	}
	defer l.Close()
	host := l.Addr().String()
	ui, e := webui.New(host, func(context.Context, app.Config, func(app.Progress)) app.Result {
		return app.Result{Report: model.Report{CompletionStatus: "complete"}}
	}, nil)
	if e != nil {
		return e
	}
	srv := &http.Server{Handler: ui, ReadHeaderTimeout: 3 * time.Second}
	go srv.Serve(l)
	defer srv.Close()
	defer ui.Stop()
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: nil}}
	base := "http://" + host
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
