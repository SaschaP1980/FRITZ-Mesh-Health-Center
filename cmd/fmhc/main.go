package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/history"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/webui"
)

var version = "dev"
var commit = "unknown"

func main() {
	versionFlag := flag.Bool("version", false, "Print version and source commit")
	noBrowser := flag.Bool("no-browser", false, "Do not open browser")
	selfTest := flag.Bool("self-test", false, "Run non-destructive loopback smoke test")
	flag.Parse()
	if *versionFlag {
		fmt.Printf("FMHC %s %s\n", version, commit)
		return
	}
	if *selfTest {
		if e := smoke(); e != nil {
			fmt.Fprintln(os.Stderr, "SMOKE FAIL:", e)
			os.Exit(1)
		}
		fmt.Println("FMHC_NATIVE_SMOKE=PASS")
		return
	}
	if e := serve(*noBrowser); e != nil {
		fmt.Fprintln(os.Stderr, "FMHC:", e)
		os.Exit(1)
	}
}

func serve(noBrowser bool) error {
	dir, e := os.UserConfigDir()
	if e != nil {
		return fmt.Errorf("local user config unavailable")
	}
	key, e := app.LoadIdentityKey(filepath.Join(dir, "FMHC"))
	if e != nil {
		return e
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return fmt.Errorf("loopback listener unavailable")
	}
	defer l.Close()
	host := l.Addr().String()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	engine := app.NewEngine(key, version, commit)
	ui, e := webui.New(host, engine.Run, stop)
	if e != nil {
		return e
	}
	historyStore := history.Open(filepath.Join(dir, "FMHC", "history-v1"))
	defer historyStore.Close()
	ui.SetHistory(historyStore)
	srv := &http.Server{Handler: ui, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	fail := make(chan error, 1)
	go func() { fail <- srv.Serve(l) }()
	address := "http://" + host + "/"
	fmt.Println("FMHC", version, "· Read-only Capability Explorer")
	fmt.Println("Local UI:", address)
	fmt.Println("Zum Beenden die Schaltfläche in der Oberfläche oder Ctrl+C verwenden.")
	if !noBrowser {
		if e := openBrowser(address); e != nil {
			fmt.Println("Browser bitte manuell über die lokale Adresse öffnen.")
		}
	}
	select {
	case <-ctx.Done():
	case e := <-fail:
		if e != http.ErrServerClosed {
			return fmt.Errorf("local server stopped unexpectedly")
		}
	}
	ui.Stop()
	shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}
func openBrowser(address string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", address)
	case "darwin":
		c = exec.Command("open", address)
	default:
		c = exec.Command("xdg-open", address)
	}
	if e := c.Start(); e != nil {
		return e
	}
	go c.Wait()
	return nil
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
	if res.StatusCode != 200 || !strings.Contains(string(body), "Capability Explorer") {
		return fmt.Errorf("UI asset smoke failed")
	}
	res, e = client.Get(base + "/api/session")
	if e != nil {
		return e
	}
	var session map[string]string
	e = json.NewDecoder(res.Body).Decode(&session)
	res.Body.Close()
	if e != nil || len(session["token"]) != 64 {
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
	r.Header.Set("X-FMHC-Token", session["token"])
	res, e = client.Do(r)
	if e != nil {
		return e
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("authorized status failed")
	}
	r, e = http.NewRequest("POST", base+"/api/start", strings.NewReader(`{"confirmed":true,"targets":[{"endpoint":"https://10.0.0.1:49443"}]}`))
	if e != nil {
		return e
	}
	r.Header.Set("X-FMHC-Token", session["token"])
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
		r.Header.Set("X-FMHC-Token", session["token"])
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
