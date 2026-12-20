//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

type server struct {
	wailsApp  *application.App
	opts      Options
	payload   []byte
	self      string
	legalFS   fs.FS
	webviewOK bool
	cancelled atomic.Bool
	running   atomic.Bool
	quit      func()
	// startDrag 由窗口创建后注入：提权窗口的 WebView2 无法可靠转发
	// wails:drag 消息，所以标题栏按下时由 Go 端直接触发原生拖动。
	startDrag func()
}

const installerAutoCloseDelay = 1200 * time.Millisecond

func runGUI(opts Options) {
	payload, err := payloadBytes(payloadFS)
	if err != nil {
		fail(err)
	}
	srv := &server{opts: opts, payload: payload, self: selfPath(), legalFS: payloadFS, webviewOK: true}

	mux := newInstallerMux(srv)

	app := application.New(application.Options{
		Name:        it("CFST-GUI 安装程序", "CFST-GUI Installer"),
		Description: it("CFST-GUI 安装程序", "CFST-GUI Installer"),
		Assets: application.AssetOptions{
			Handler: mux,
		},
	})
	srv.wailsApp = app
	srv.quit = func() { app.Quit() }

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "installer",
		Title:     appName + it(" 安装程序", " Installer"),
		Frameless: true,
		Width:     560,
		Height:    380,
		URL:       "/",
	})
	srv.startDrag = func() { window.HandleMessage("wails:drag") }

	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if srv.running.Load() {
			srv.cancelled.Store(true)
			event.Cancel()
		}
	})

	if err := app.Run(); err != nil {
		fail(err)
	}
}

// newInstallerMux 组装安装器的全部 HTTP 路由：页面、拆分后的静态资源与 /api/*。
func newInstallerMux(srv *server) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/", srv.handleIndex)
	mux.HandleFunc("/installer.css", handleUIAsset("installer.css", "text/css; charset=utf-8"))
	mux.HandleFunc("/installer.js", handleUIAsset("installer.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("/api/browse", srv.handleBrowse)
	mux.HandleFunc("/api/install", srv.handleInstall)
	mux.HandleFunc("/api/cancel", srv.handleCancel)
	mux.HandleFunc("/api/close", srv.handleClose)
	mux.HandleFunc("/api/legal", srv.handleLegal)
	mux.HandleFunc("/api/running", srv.handleRunning)
	mux.HandleFunc("/api/close-app", srv.handleCloseApp)
	mux.HandleFunc("/api/drag", srv.handleDrag)
	return mux
}

func (s *server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = fmt.Fprint(w, renderUI(s.opts, s.webviewOK))
}

func (s *server) scheduleQuit(delay time.Duration) *time.Timer {
	if s.quit == nil {
		return nil
	}
	return time.AfterFunc(delay, s.quit)
}

func (s *server) handleCancel(w http.ResponseWriter, r *http.Request) {
	s.cancelled.Store(true)
	writeJSON(w, map[string]bool{"cancelled": true})
}

func (s *server) handleClose(w http.ResponseWriter, r *http.Request) {
	if s.running.Load() {
		s.cancelled.Store(true)
		writeJSON(w, map[string]bool{"closing": false, "cancelled": true})
		return
	}
	writeJSON(w, map[string]bool{"closing": true})
	go s.wailsApp.Quit()
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func queryBool(r *http.Request, key string, fallback bool) bool {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return parsed
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
