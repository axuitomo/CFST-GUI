package webui

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/adapters/host"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/archivecore"
)

// TestWebUISPAHandlerServesAssets 回归测试：fs.FS 使用 "/" 分隔路径，
// handler 不得使用 filepath.Clean（Windows 下会产生 "\"）导致所有静态资源
// fallback 到 index.html。详见 webUISPAHandler 内注释。
func TestWebUISPAHandlerServesAssets(t *testing.T) {
	staticFS := fstest.MapFS{
		"index.html":                {Data: []byte("index-page")},
		"favicon.png":               {Data: []byte("png-data")},
		"assets/index-RiAyM-Vd.js":  {Data: []byte("js-data")},
		"assets/index-ChSV6Hvv.css": {Data: []byte("css-data")},
	}
	handler := webUISPAHandler(staticFS)

	cases := []struct {
		name       string
		path       string
		wantBody   string
		wantStatus int
	}{
		{name: "root", path: "/", wantBody: "index-page", wantStatus: http.StatusOK},
		{name: "single segment", path: "/favicon.png", wantBody: "png-data", wantStatus: http.StatusOK},
		{name: "nested asset js", path: "/assets/index-RiAyM-Vd.js", wantBody: "js-data", wantStatus: http.StatusOK},
		{name: "nested asset css", path: "/assets/index-ChSV6Hvv.css", wantBody: "css-data", wantStatus: http.StatusOK},
		{name: "unknown path falls back", path: "/nope.js", wantBody: "index-page", wantStatus: http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			body, err := io.ReadAll(rec.Result().Body)
			if err != nil {
				t.Fatalf("read body: %v", err)
			}
			if string(body) != tc.wantBody {
				t.Fatalf("body = %q, want %q (asset fell back to index.html?)", string(body), tc.wantBody)
			}
		})
	}
}

// 真实 SPA handler + 缓存/gzip 中间件的联调：主 bundle 走手机/局域网 WebUI 时必须是
// 压缩过的，而且要保留 immutable 缓存头。
func TestWebUISPAHandlerServesGzipForAssets(t *testing.T) {
	body := strings.Repeat("console.log(1);", 500)
	staticFS := fstest.MapFS{
		"index.html":               {Data: []byte("<html></html>")},
		"assets/index-RiAyM-Vd.js": {Data: []byte(body)},
	}
	handler := host.WithFrontendCacheHeaders(host.WithFrontendCompression(webUISPAHandler(staticFS)))

	req := httptest.NewRequest(http.MethodGet, "/assets/index-RiAyM-Vd.js", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("Cache-Control = %q, want immutable policy", got)
	}
	reader, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	decoded, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("gunzip: %v", err)
	}
	if string(decoded) != body {
		t.Fatalf("解压后长度 = %d, want %d", len(decoded), len(body))
	}

	// 入口必须保持不压缩、no-cache：桌面 WebView2 升级后要能立刻拿到新 index.html。
	entryReq := httptest.NewRequest(http.MethodGet, "/", nil)
	entryReq.Header.Set("Accept-Encoding", "gzip")
	entryRec := httptest.NewRecorder()
	handler.ServeHTTP(entryRec, entryReq)
	if got := entryRec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("入口 Cache-Control = %q, want no-cache", got)
	}
}

// TestWebUIHostIsLoopback 保证“无令牌时必须拒绝非回环绑定”的判断不会把
// 0.0.0.0、空主机名或 IPv6 通配地址误判成本机。
func TestWebUIHostIsLoopback(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1:34115":    true,
		"127.0.0.1":          true,
		"localhost:34115":    true,
		"[::1]:34115":        true,
		"0.0.0.0:34115":      false,
		":34115":             false,
		"[::]:34115":         false,
		"192.168.1.10:34115": false,
	}
	for addr, want := range cases {
		if got := webUIHostIsLoopback(addr); got != want {
			t.Errorf("webUIHostIsLoopback(%q) = %v, want %v", addr, got, want)
		}
	}
}

// TestWebUIAuthRequiresTokenWhenConfigured 覆盖 webUIAuth：未配置令牌时放行，配置令牌后
// POST 命令必须携带 Bearer 头（禁止 URL query token），仅浏览器 GET 事件流/下载路由允许 query token。
func TestWebUIAuthRequiresTokenWhenConfigured(t *testing.T) {
	handler := NewApp().webUIAuth(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	cases := []struct {
		name   string
		method string
		path   string
		token  string
		header string
		query  string
		want   int
	}{
		{name: "no token configured", method: http.MethodPost, path: "/api/command/runtime.status", want: http.StatusOK},
		{name: "missing credentials", method: http.MethodPost, path: "/api/command/runtime.status", token: "secret", want: http.StatusUnauthorized},
		{name: "wrong bearer token", method: http.MethodPost, path: "/api/command/runtime.status", token: "secret", header: "Bearer nope", want: http.StatusUnauthorized},
		{name: "raw token without bearer scheme", method: http.MethodPost, path: "/api/command/runtime.status", token: "secret", header: "secret", want: http.StatusUnauthorized},
		{name: "bearer token", method: http.MethodPost, path: "/api/command/runtime.status", token: "secret", header: "Bearer secret", want: http.StatusOK},
		{name: "lowercase bearer token", method: http.MethodPost, path: "/api/command/runtime.status", token: "secret", header: "bearer secret", want: http.StatusOK},
		{name: "query token rejected on post command", method: http.MethodPost, path: "/api/command/runtime.status", token: "secret", query: "?token=secret", want: http.StatusUnauthorized},
		{name: "query token allowed on sse", method: http.MethodGet, path: "/api/events/probe", token: "secret", query: "?token=secret", want: http.StatusOK},
		{name: "query token allowed on download", method: http.MethodGet, path: "/api/files/download", token: "secret", query: "?token=secret", want: http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CFST_WEBUI_TOKEN", tc.token)
			req := httptest.NewRequest(tc.method, tc.path+tc.query, strings.NewReader(`{}`))
			req.Host = "localhost:34115"
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

// TestWebUIInvokeRoutesSharedCommand 回归测试：WebUI 的 /api/command 路由必须复用共享 Invoke 调度。
func TestWebUIInvokeRoutesSharedCommand(t *testing.T) {
	setConfigHomeForTest(t, t.TempDir())
	t.Setenv("CFST_GUI_PORTABLE_ROOT", "")
	app := NewApp()
	if err := app.host.Core.WriteTaskSnapshot(appcore.TaskSnapshot{Status: "completed", TaskID: "webui-history-task"}); err != nil {
		t.Fatal(err)
	}

	result := decodeWebUICommandForTest(t, app.Invoke("task.list", `{"limit":1}`))
	if !result.OK || result.Code != "TASK_SNAPSHOT_LIST" {
		t.Fatalf("task.list = %#v", result)
	}
}

// TestWebUIRuntimeStatusRejectsRemoteByDefault 回归测试：runtime.status 默认只允许本机访问。
func TestWebUIRuntimeStatusRejectsRemoteByDefault(t *testing.T) {
	t.Setenv("CFST_RUNTIME_DIAGNOSTICS", "1")
	t.Setenv("CFST_RUNTIME_DIAGNOSTICS_REMOTE", "")
	t.Setenv("CFST_WEBUI_TOKEN", "")
	app := NewApp()
	for _, command := range []string{"runtime.status", "RUNTIME.STATUS", " runtime.status "} {
		t.Run(command, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/api/command/"+url.PathEscape(command), strings.NewReader(`{}`))
			request.Header.Set("Content-Type", "application/json")
			request.RemoteAddr = "203.0.113.10:12345"
			recorder := httptest.NewRecorder()
			app.handleWebUICommand(recorder, request)
			if recorder.Code != http.StatusForbidden {
				t.Fatalf("runtime.status status = %d, want 403", recorder.Code)
			}
			result := decodeWebUICommandForTest(t, recorder.Body.String())
			if result.OK || result.Code != "RUNTIME_DIAGNOSTICS_LOCAL_ONLY" {
				t.Fatalf("runtime.status = %#v, want local-only rejection", result)
			}
			data, _ := result.Data.(map[string]any)
			if data["token_required"] != false {
				t.Fatalf("token_required = %#v, want false when CFST_WEBUI_TOKEN is unset", data["token_required"])
			}
		})
	}
}

// TestWebUIRuntimeStatusAllowsAuthenticatedRemoteDiagnostics 覆盖显式开启远程诊断后的放行路径。
func TestWebUIRuntimeStatusAllowsAuthenticatedRemoteDiagnostics(t *testing.T) {
	t.Setenv("CFST_RUNTIME_DIAGNOSTICS", "1")
	t.Setenv("CFST_RUNTIME_DIAGNOSTICS_REMOTE", "1")
	t.Setenv("CFST_WEBUI_TOKEN", "test-token")
	app := NewApp()
	request := httptest.NewRequest(http.MethodPost, "/api/command/runtime.status", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	request.RemoteAddr = "203.0.113.10:12345"
	recorder := httptest.NewRecorder()
	app.handleWebUICommand(recorder, request)
	result := decodeWebUICommandForTest(t, recorder.Body.String())
	if !result.OK || result.Code != "RUNTIME_STATUS_READY" {
		t.Fatalf("runtime.status = %#v", result)
	}
}

func decodeWebUICommandForTest(t *testing.T, raw string) appcore.CommandResult {
	t.Helper()
	var result appcore.CommandResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		t.Fatalf("decode command result: %v", err)
	}
	return result
}

// TestWebUIHealthSelfReportsService 固定 /api/health 的服务自述契约：前端只有看到
// service=cfst-webui 才认定「这是 CFST WebUI 服务」并据此决定是否提示访问令牌，字段改名
// 或位置变化会让带令牌的部署在浏览器里只能拿到 401。
func TestWebUIHealthSelfReportsService(t *testing.T) {
	app := NewApp()
	cases := []struct {
		name     string
		token    string
		wantAuth bool
	}{
		{name: "no token", wantAuth: false},
		{name: "token configured", token: "secret", wantAuth: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CFST_WEBUI_TOKEN", tc.token)
			recorder := httptest.NewRecorder()
			app.handleWebUIHealth(recorder, httptest.NewRequest(http.MethodGet, "/api/health", nil))
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
			}
			var payload struct {
				Service      string `json:"service"`
				AuthRequired bool   `json:"auth_required"`
			}
			if err := json.NewDecoder(recorder.Body).Decode(&payload); err != nil {
				t.Fatalf("decode health payload: %v", err)
			}
			if payload.Service != "cfst-webui" {
				t.Fatalf("health service = %q, want cfst-webui", payload.Service)
			}
			if payload.AuthRequired != tc.wantAuth {
				t.Fatalf("auth_required = %v, want %v", payload.AuthRequired, tc.wantAuth)
			}
		})
	}
}

func TestWebUICommandPathSandbox(t *testing.T) {
	storageRoot := t.TempDir()
	outsideDir := t.TempDir()
	t.Setenv("CFST_GUI_PORTABLE_ROOT", storageRoot)
	t.Setenv("CFST_WEBUI_ALLOWED_ROOTS", "")

	app := NewApp()
	outsideLog := filepath.Join(outsideDir, "stolen-log.txt")
	outsideCSVDir := filepath.Join(outsideDir, "csv-out")
	outsideArchive := filepath.Join(outsideDir, "config.zip")
	outsideSecret := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(outsideSecret, []byte("1.1.1.1"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Prepare a debug log so allowed browser-download export succeeds end-to-end.
	logDir := app.Host().Core.StorageLayout().LogsRoot()
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(app.Host().Core.StorageLayout().DebugLogPath(), []byte("debug line\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	rejectedCases := []struct {
		name     string
		endpoint string
		body     string
	}{
		{
			name:     "debug.export temp_file_path outside roots",
			endpoint: "/api/command/debug.export",
			body:     `{"temp_file_path":` + jsonString(outsideLog) + `}`,
		},
		{
			name:     "diagnostics.export target_path outside roots",
			endpoint: "/api/command/diagnostics.export",
			body:     `{"target_path":` + jsonString(outsideArchive) + `}`,
		},
		{
			name:     "results.export_csv target_dir outside roots",
			endpoint: "/api/command/results.export_csv",
			body:     `{"target_dir":` + jsonString(outsideCSVDir) + `,"results":[{"ip":"1.1.1.1"}]}`,
		},
		{
			name:     "archive.export path outside roots",
			endpoint: "/api/command/archive.export",
			body:     `{"path":` + jsonString(outsideArchive) + `}`,
		},
		{
			name:     "source.preview file source outside roots",
			endpoint: "/api/command/source.preview",
			body:     `{"source":{"type":"file","path":` + jsonString(outsideSecret) + `}}`,
		},
		{
			name:     "config.save embedded outside source path and export target_dir",
			endpoint: "/api/command/config.save",
			body:     `{"config":{"sources":[{"type":"file","path":` + jsonString(outsideSecret) + `}],"export":{"target_dir":` + jsonString(outsideCSVDir) + `}}}`,
		},
		{
			name:     "platform DownloadAndInstallUpdate download_dir outside roots",
			endpoint: "/api/platform/DownloadAndInstallUpdate",
			body:     `{"download_dir":` + jsonString(outsideDir) + `}`,
		},
		{
			name:     "debug.export relative traversal outside roots",
			endpoint: "/api/command/debug.export",
			body:     `{"temp_file_path":"../../outside-escape.txt"}`,
		},
		{
			name:     "source_profiles.save_store items file source outside roots",
			endpoint: "/api/command/source_profiles.save_store",
			body:     `{"source_profiles":{"active_profile_id":"p1","items":[{"id":"p1","name":"Outside","sources":[{"type":"file","path":` + jsonString(outsideSecret) + `}]}]}}`,
		},
		{
			name:     "archive.import base64 zip with outside source path in profile items",
			endpoint: "/api/command/archive.import",
			body: func() string {
				archiveRaw, err := archivecore.ZipSingleFile(archivecore.ConfigArchiveEntryName, []byte(`{"config_snapshot":{"sources":[]},"source_profiles":{"active_profile_id":"p1","items":[{"id":"p1","name":"Outside","sources":[{"type":"file","path":`+jsonString(outsideSecret)+`}]}]}}`))
				if err != nil {
					t.Fatal(err)
				}
				return `{"content_base64":` + jsonString(base64.StdEncoding.EncodeToString(archiveRaw)) + `}`
			}(),
		},
		{
			name:     "archive.import json with outside source path in config_snapshot",
			endpoint: "/api/command/archive.import",
			body:     `{"content":` + jsonString(`{"config_snapshot":{"sources":[{"type":"file","path":`+jsonString(outsideSecret)+`}]}}`) + `}`,
		},
	}

	for _, tc := range rejectedCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tc.endpoint, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			if strings.HasPrefix(tc.endpoint, "/api/platform/") {
				app.handleWebUIPlatformCommand(rec, req)
			} else {
				app.handleWebUICommand(rec, req)
			}
			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want %d (body=%s)", rec.Code, http.StatusForbidden, rec.Body.String())
			}
			var res appcore.CommandResult
			if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if res.OK || res.Code != "WEBUI_PATH_FORBIDDEN" {
				t.Fatalf("unexpected result: %#v", res)
			}
		})
	}

	if _, err := os.Stat(outsideLog); !os.IsNotExist(err) {
		t.Fatalf("outside log file should not be created, stat err = %v", err)
	}
	if _, err := os.Stat(outsideArchive); !os.IsNotExist(err) {
		t.Fatalf("outside archive should not be created, stat err = %v", err)
	}

	t.Run("allows browser-download exports without writing outside roots", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/command/debug.export", strings.NewReader(`{"target_uri":"browser-download:cfip-log.txt"}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		app.handleWebUICommand(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
		}
		var res appcore.CommandResult
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if !res.OK {
			t.Fatalf("expected OK result for browser-download debug.export: %#v", res)
		}
	})

	t.Run("allows explicit export path inside storageRoot", func(t *testing.T) {
		allowedExport := filepath.Join(app.Host().Core.StorageLayout().Root, "exports", "out.csv")
		req := httptest.NewRequest(http.MethodPost, "/api/command/results.export_csv", strings.NewReader(`{"target_path":`+jsonString(allowedExport)+`,"results":[{"ip":"1.1.1.1"}]}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		app.handleWebUICommand(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("archive.import allows discarded foreign export target_dir with allowed sources", func(t *testing.T) {
		allowedSource := filepath.Join(app.Host().Core.StorageLayout().Root, "imports", "allowed.txt")
		if err := os.MkdirAll(filepath.Dir(allowedSource), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(allowedSource, []byte("1.1.1.1"), 0o600); err != nil {
			t.Fatal(err)
		}
		archiveBody := `{"config_snapshot":{"export":{"target_dir":` + jsonString(outsideCSVDir) + `},"sources":[{"type":"file","path":` + jsonString(allowedSource) + `}]}}`
		req := httptest.NewRequest(http.MethodPost, "/api/command/archive.import", strings.NewReader(`{"content":`+jsonString(archiveBody)+`}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		app.handleWebUICommand(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
		}
		var res appcore.CommandResult
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if !res.OK || res.Code != "CONFIG_ARCHIVE_IMPORT_OK" {
			t.Fatalf("unexpected import result: %#v", res)
		}
	})
}

func TestWebUICommandGzipCompressionAndByteRecording(t *testing.T) {
	setConfigHomeForTest(t, t.TempDir())
	t.Setenv("CFST_GUI_PORTABLE_ROOT", "")
	app := NewApp()
	handler := host.WithJSONCompression(http.HandlerFunc(app.handleWebUICommand))

	req := httptest.NewRequest(http.MethodPost, "/api/command/config.load", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Encoding", "gzip")
	rawRec := httptest.NewRecorder()
	rec := &webUIStatusRecorder{ResponseWriter: rawRec, status: http.StatusOK}
	handler.ServeHTTP(rec, req)

	if rec.status != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.status)
	}
	if got := rawRec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	if rec.bytes != int64(rawRec.Body.Len()) || rec.bytes == 0 {
		t.Fatalf("recorded bytes = %d, body len = %d", rec.bytes, rawRec.Body.Len())
	}
	reader, err := gzip.NewReader(rawRec.Body)
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	decoded, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("gunzip: %v", err)
	}
	res := decodeWebUICommandForTest(t, string(decoded))
	if !res.OK {
		t.Fatalf("config.load result = %#v, want ok=true", res)
	}
}

func TestWebUICommandRejectsOversizedBody(t *testing.T) {
	setConfigHomeForTest(t, t.TempDir())
	t.Setenv("CFST_GUI_PORTABLE_ROOT", "")
	app := NewApp()
	oversized := strings.Repeat("a", (34<<20)+1)
	req := httptest.NewRequest(http.MethodPost, "/api/command/config.load", strings.NewReader(oversized))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	app.handleWebUICommand(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413 (body=%s)", rec.Code, rec.Body.String())
	}
}

func TestWebUIPlatformCommandRejectsOversizedBodyWith413(t *testing.T) {
	setConfigHomeForTest(t, t.TempDir())
	t.Setenv("CFST_GUI_PORTABLE_ROOT", "")
	app := NewApp()
	oversized := strings.Repeat("a", int(webUIPlatformBodyLimit)+1)
	req := httptest.NewRequest(http.MethodPost, "/api/platform/CheckForUpdates", strings.NewReader(oversized))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	app.handleWebUIPlatformCommand(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413 (body=%s)", rec.Code, rec.Body.String())
	}
}

func TestServeHTTPWithContextShutsDownGracefully(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	streamStarted := make(chan struct{})
	server := &http.Server{
		BaseContext: func(net.Listener) context.Context { return ctx },
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			close(streamStarted)
			<-r.Context().Done()
		}),
	}
	done := make(chan error, 1)
	go func() { done <- serveHTTPWithContext(ctx, server, ln) }()

	respCh := make(chan *http.Response, 1)
	go func() {
		resp, reqErr := http.Get("http://" + ln.Addr().String() + "/stream")
		if reqErr == nil {
			respCh <- resp
		}
	}()
	select {
	case <-streamStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for streaming request")
	}
	cancel()
	select {
	case serveErr := <-done:
		if serveErr != nil {
			t.Fatalf("serveHTTPWithContext returned error: %v", serveErr)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("serveHTTPWithContext did not shut down promptly on context cancel")
	}
	select {
	case resp := <-respCh:
		_ = resp.Body.Close()
	case <-time.After(1 * time.Second):
	}
}

func TestWebUIProbeEventsOmitsIDForEmptyTaskID(t *testing.T) {
	app := NewApp()
	ctx := t.Context()

	srv := httptest.NewServer(http.HandlerFunc(app.handleWebUIProbeEvents))
	defer srv.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	reader := bufio.NewReader(resp.Body)
	readFrame := func() string {
		var sb strings.Builder
		for {
			line, readErr := reader.ReadString('\n')
			if readErr != nil {
				t.Fatalf("read SSE frame: %v", readErr)
			}
			sb.WriteString(line)
			if line == "\n" {
				return sb.String()
			}
		}
	}
	// Consume initial ": connected" comment frame.
	_ = readFrame()

	taskEvent := appcore.ProbeEvent{Event: "probe.progress", TaskID: "task-1", Seq: 5}
	app.eventHub.publish(taskEvent)
	taskFrame := readFrame()
	wantIDLine := "id: " + encodeWebUIEventID(taskEvent) + "\n"
	if !strings.Contains(taskFrame, wantIDLine) {
		t.Fatalf("task frame = %q, want %q", taskFrame, wantIDLine)
	}

	app.eventHub.publish(appcore.ProbeEvent{Event: "config.updated"})
	configFrame := readFrame()
	if strings.Contains(configFrame, "id:") {
		t.Fatalf("config.updated frame must omit id line so EventSource keeps lastEventId, got %q", configFrame)
	}
	if !strings.Contains(configFrame, `"event":"config.updated"`) {
		t.Fatalf("config.updated frame = %q, missing event payload", configFrame)
	}
}

func TestWebUIRuntimeStatusRejectsProxyHeadersOnLoopback(t *testing.T) {
	t.Setenv("CFST_RUNTIME_DIAGNOSTICS", "1")
	t.Setenv("CFST_RUNTIME_DIAGNOSTICS_REMOTE", "")
	t.Setenv("CFST_WEBUI_TOKEN", "")
	app := NewApp()
	for _, tc := range []struct {
		header string
		value  string
	}{
		{header: "Forwarded", value: "for=203.0.113.10"},
		{header: "X-Forwarded-For", value: "203.0.113.10"},
		{header: "X-Real-IP", value: "203.0.113.10"},
	} {
		t.Run(tc.header, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/command/runtime.status", strings.NewReader(`{}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set(tc.header, tc.value)
			req.RemoteAddr = "127.0.0.1:12345"
			rec := httptest.NewRecorder()
			app.handleWebUICommand(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("status with %s = %d, want 403", tc.header, rec.Code)
			}
		})
	}
}

func TestWebUISecurityHeaders(t *testing.T) {
	handler := withWebUISecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", got)
	}
	if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("X-Frame-Options = %q", got)
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("unexpected CSP = %q", csp)
	}
}

func TestWebUIFileDownloadBlocksSensitiveConfigsAndBackups(t *testing.T) {
	portableRoot := t.TempDir()
	t.Setenv("CFST_GUI_PORTABLE_ROOT", portableRoot)
	t.Setenv("CFST_WEBUI_ALLOWED_ROOTS", "")
	app := NewApp()
	storageRoot := app.Host().Core.StorageLayout().Root

	blocked := []string{
		"desktop-config.json",
		"mobile-config.json",
		"config.json",
		"desktop-draft.json",
		"config-draft.json",
		"source-profiles.json",
		"storage.json",
		"portable.json",
		filepath.Join("config", "desktop-config.json"),
		filepath.Join("backups", "config-backup.zip"),
	}
	for _, rel := range blocked {
		full := filepath.Join(storageRoot, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("secret"), 0o600); err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		app.handleWebUIFileDownload(rec, httptest.NewRequest(http.MethodGet, "/api/files/download?path="+url.QueryEscape(full), nil))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("download %s status = %d, want 403 (body=%s)", rel, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "禁止直接下载敏感配置或备份文件") {
			t.Fatalf("download %s was not blocked by sensitive file check: %s", rel, rec.Body.String())
		}
	}

	allowed := []string{
		filepath.Join("exports", "result.csv"),
		filepath.Join("logs", "cfip-log.txt"),
	}
	for _, rel := range allowed {
		full := filepath.Join(storageRoot, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("ok-content"), 0o600); err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		app.handleWebUIFileDownload(rec, httptest.NewRequest(http.MethodGet, "/api/files/download?path="+url.QueryEscape(full), nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "ok-content" {
			t.Fatalf("download %s = %d %q, want 200 ok-content", rel, rec.Code, rec.Body.String())
		}
	}
}

func TestWebUIConcurrencyAndSSECap(t *testing.T) {
	app := NewApp()
	app.eventHub.maxSubscribers = 1
	_, _, unsub, ok := app.eventHub.trySubscribeAfter("")
	if !ok {
		t.Fatal("first SSE subscription should succeed")
	}
	defer unsub()
	sseRec := httptest.NewRecorder()
	app.handleWebUIProbeEvents(sseRec, httptest.NewRequest(http.MethodGet, "/api/events/probe", nil))
	if sseRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("saturated SSE status = %d, want 503", sseRec.Code)
	}

	app.requestSem = make(chan struct{}, 1)
	app.requestSem <- struct{}{}
	cmdReq := httptest.NewRequest(http.MethodPost, "/api/command/task.list", strings.NewReader(`{}`))
	cmdReq.Header.Set("Content-Type", "application/json")
	cmdRec := httptest.NewRecorder()
	app.handleWebUICommand(cmdRec, cmdReq)
	if cmdRec.Code != http.StatusTooManyRequests {
		t.Fatalf("saturated command status = %d, want 429", cmdRec.Code)
	}
}

func jsonString(value string) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}
