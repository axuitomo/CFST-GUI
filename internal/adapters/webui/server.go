package webui

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/adapters/host"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/runtimecleanup"
)

// defaultWebUIAddr 默认只绑定回环地址：WebUI 未设置 CFST_WEBUI_TOKEN 时不做鉴权，
// 因此绝不能在未鉴权的情况下默认对外暴露。需要局域网/容器访问时显式设置
// CFST_WEBUI_ADDR（例如 0.0.0.0:34115），此时必须同时提供令牌。
const defaultWebUIAddr = "127.0.0.1:34115"

type webUIFileEntry struct {
	IsDir   bool   `json:"is_dir"`
	ModTime string `json:"mod_time"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
}

func runWebUI() error {
	addr := strings.TrimSpace(os.Getenv("CFST_WEBUI_ADDR"))
	if addr == "" {
		addr = defaultWebUIAddr
	}

	// 非回环地址上不接受“无令牌”运行：空令牌等同于关闭鉴权，一旦绑定 0.0.0.0
	// 就等于把配置接口、文件接口和诊断接口全部开放给网络，因此直接拒绝启动。
	if strings.TrimSpace(os.Getenv("CFST_WEBUI_TOKEN")) == "" && !webUIHostIsLoopback(addr) {
		return errors.New(i18n.Textf("CFST_WEBUI_ADDR=%s 绑定非回环地址时必须设置 CFST_WEBUI_TOKEN（可用 openssl rand -hex 24 生成）", "CFST_WEBUI_TOKEN must be set when CFST_WEBUI_ADDR=%s binds to a non-loopback address (generate one with openssl rand -hex 24)", addr))
	}

	resources := host.RuntimeResources()
	// 内嵌 dist 必须含入口 index.html；缺失（例如漏跑 pnpm build）时直接返回可操作错误，
	// 而不是让 http.FileServer 对所有路由回退并返回含义不清的错误。
	if err := host.VerifyEmbeddedFrontend(resources.FrontendAssets); err != nil {
		return err
	}

	staticFS, err := fs.Sub(resources.FrontendAssets, host.EmbeddedDistRoot)
	if err != nil {
		return fmt.Errorf("frontend assets not found: %w", err)
	}

	app := NewApp()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", app.handleWebUIHealth)
	mux.Handle("/api/platform/", app.webUIAuth(http.HandlerFunc(app.handleWebUIPlatformCommand)))
	mux.Handle("/api/command/", app.webUIAuth(host.WithJSONCompression(http.HandlerFunc(app.handleWebUICommand))))
	mux.Handle("/api/events/probe", app.webUIAuth(http.HandlerFunc(app.handleWebUIProbeEvents)))
	mux.Handle("/api/files/list", app.webUIAuth(http.HandlerFunc(app.handleWebUIFileList)))
	mux.Handle("/api/files/download", app.webUIAuth(http.HandlerFunc(app.handleWebUIFileDownload)))
	mux.Handle("/api/files/upload", app.webUIAuth(http.HandlerFunc(app.handleWebUIFileUpload)))
	// 静态资源补缓存策略：index.html no-cache、内容哈希的 /assets/* immutable，
	// 避免升级/换镜像后浏览器仍读旧入口而显示旧前端；文本类资源再叠一层 gzip，
	// 手机/局域网 WebUI 的主 bundle 从 789KB 降到约 216KB。
	mux.Handle("/", host.WithFrontendCacheHeaders(host.WithFrontendCompression(webUISPAHandler(staticFS))))

	server := &http.Server{
		Addr:              addr,
		BaseContext:       func(net.Listener) context.Context { return ctx },
		Handler:           webUIRequestLog(withWebUISecurityHeaders(mux)),
		IdleTimeout:       60 * time.Second,
		ReadHeaderTimeout: 10 * time.Second,
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	app.startup(ctx)
	defer app.shutdown()
	log.Printf("CFST WebUI listening on http://%s", addr)
	return serveHTTPWithContext(ctx, server, listener)
}

func serveHTTPWithContext(ctx context.Context, server *http.Server, listener net.Listener) error {
	errCh := make(chan error, 1)
	go func() {
		errCh <- server.Serve(listener)
	}()
	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := server.Shutdown(shutdownCtx)
		if serveErr := <-errCh; serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) && err == nil {
			err = serveErr
		}
		return err
	}
}

const webUISlowRequestThreshold = 200 * time.Millisecond

// webUIRequestLog 记录每个 WebUI 请求的方法、路径与响应状态，用于诊断客户端
// 调用错误（如 method not allowed 405）、慢请求与服务问题。只记录方法、路径、
// 状态码、耗时与响应字节数，不读取请求体或查询串，避免把令牌等敏感配置写进日志。
func webUIRequestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		rec := &webUIStatusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		duration := time.Since(started)
		if rec.status >= 400 || r.URL.Path == "/" || duration >= webUISlowRequestThreshold {
			log.Printf("webui %s %s -> %d (%dms, %dB)", r.Method, r.URL.Path, rec.status, duration.Milliseconds(), rec.bytes)
		}
	})
}

type webUIStatusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (w *webUIStatusRecorder) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *webUIStatusRecorder) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	w.bytes += int64(n)
	return n, err
}

// Flush 透传 http.Flusher，保证 /api/events/probe 的 SSE 流式响应不受影响。
func (w *webUIStatusRecorder) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap lets http.NewResponseController reach the underlying ResponseWriter for read/write deadlines.
func (w *webUIStatusRecorder) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

const (
	webUICommandReadTimeout = 60 * time.Second
	webUIArchiveReadTimeout = 120 * time.Second
	webUIUploadReadTimeout  = 120 * time.Second
	webUISSEWriteTimeout    = 10 * time.Second
)

func setWebUIReadDeadline(w http.ResponseWriter, timeout time.Duration) {
	if timeout <= 0 {
		return
	}
	rc := http.NewResponseController(w)
	if err := rc.SetReadDeadline(time.Now().Add(timeout)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		_ = err
	}
}

func clearWebUIReadDeadline(w http.ResponseWriter) {
	rc := http.NewResponseController(w)
	if err := rc.SetReadDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		_ = err
	}
}

func setWebUIWriteDeadline(w http.ResponseWriter, timeout time.Duration) {
	if timeout <= 0 {
		return
	}
	rc := http.NewResponseController(w)
	if err := rc.SetWriteDeadline(time.Now().Add(timeout)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		_ = err
	}
}

func clearWebUIWriteDeadline(w http.ResponseWriter) {
	rc := http.NewResponseController(w)
	if err := rc.SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		_ = err
	}
}

var webUIOrigins http.CrossOriginProtection

func webUIWriteRequestAllowed(w http.ResponseWriter, r *http.Request) bool {
	if err := webUIOrigins.Check(r); err != nil {
		http.Error(w, "cross-origin writes are not allowed", http.StatusForbidden)
		return false
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		http.Error(w, "Content-Type must be application/json", http.StatusUnsupportedMediaType)
		return false
	}
	return true
}

const webUIContentSecurityPolicy = "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'; object-src 'none'"

func withWebUISecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers := w.Header()
		headers.Set("X-Content-Type-Options", "nosniff")
		headers.Set("X-Frame-Options", "DENY")
		headers.Set("Content-Security-Policy", webUIContentSecurityPolicy)
		next.ServeHTTP(w, r)
	})
}

func (a *App) acquireWebUIRequestSlot(w http.ResponseWriter) (func(), bool) {
	if a.requestSem == nil {
		return func() {}, true
	}
	select {
	case a.requestSem <- struct{}{}:
		return func() { <-a.requestSem }, true
	default:
		w.Header().Set("Retry-After", "1")
		writeWebUIJSON(w, http.StatusTooManyRequests, map[string]any{
			"ok":      false,
			"code":    "WEBUI_BUSY",
			"message": i18n.Text("WebUI 当前并发请求过多，请稍后重试。", "Too many concurrent WebUI requests; please retry shortly."),
		})
		return nil, false
	}
}

func (a *App) handleWebUICommand(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !webUIWriteRequestAllowed(w, r) {
		return
	}
	release, ok := a.acquireWebUIRequestSlot(w)
	if !ok {
		return
	}
	defer release()
	command := strings.ToLower(strings.TrimSpace(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/command/"), "/")))
	if command == "" {
		writeWebUIError(w, http.StatusBadRequest, errors.New("missing command"))
		return
	}
	if command == "runtime.status" && !webUIRuntimeDiagnosticsAllowed(r) {
		result := appcore.NewCommandResult("RUNTIME_DIAGNOSTICS_LOCAL_ONLY", map[string]any{
			"diagnostics_enabled": runtimecleanup.DiagnosticsEnabled(),
			"remote_enabled":      runtimecleanup.DiagnosticsRemoteEnabled(),
			"token_required":      strings.TrimSpace(os.Getenv("CFST_WEBUI_TOKEN")) != "",
		}, i18n.Text("运行时诊断默认只允许本机访问。", "Runtime diagnostics are restricted to localhost by default."), false, nil, nil)
		writeWebUIJSON(w, http.StatusForbidden, result)
		return
	}
	defer r.Body.Close()
	bodyLimit := int64(34 << 20)
	readTimeout := webUICommandReadTimeout
	if command == "archive.import" {
		// 32 MiB raw zip encodes to ~42.7 MiB base64 plus JSON envelope and snapshot.
		bodyLimit = 52 << 20
		readTimeout = webUIArchiveReadTimeout
	}
	setWebUIReadDeadline(w, readTimeout)
	raw, err := io.ReadAll(io.LimitReader(r.Body, bodyLimit+1))
	if err != nil {
		writeWebUIError(w, http.StatusBadRequest, err)
		return
	}
	clearWebUIReadDeadline(w)
	if int64(len(raw)) > bodyLimit {
		writeWebUIError(w, http.StatusRequestEntityTooLarge, fmt.Errorf("request body exceeds %d bytes", bodyLimit))
		return
	}
	if err := validateWebUICommandPayloadPaths(raw); err != nil {
		writeWebUIJSON(w, http.StatusForbidden, appcore.NewCommandResult("WEBUI_PATH_FORBIDDEN", nil, err.Error(), false, nil, nil))
		return
	}
	result := a.Invoke(command, string(raw))
	status := http.StatusOK
	var envelope struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal([]byte(result), &envelope); err == nil && envelope.Code == "WEBUI_PATH_FORBIDDEN" {
		status = http.StatusForbidden
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, result)
}

func webUISPAHandler(staticFS fs.FS) http.Handler {
	files := http.FileServer(http.FS(staticFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		// path.Clean（而非 filepath.Clean）：fs.FS 始终使用 "/" 分隔，
		// Windows 下 filepath.Clean 会产生 "\" 导致静态资源全部 fallback 到 index.html。
		cleanPath := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if cleanPath == "." || cleanPath == "" {
			cleanPath = "index.html"
		}
		if _, err := fs.Stat(staticFS, cleanPath); err != nil {
			w.Header().Set("Cache-Control", "no-cache")
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}
		files.ServeHTTP(w, r)
	})
}

func (a *App) handleWebUIHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeWebUIJSON(w, http.StatusOK, map[string]any{
		"auth_required": strings.TrimSpace(os.Getenv("CFST_WEBUI_TOKEN")) != "",
		"ok":            true,
		"service":       "cfst-webui",
		"version":       host.AppVersion(),
	})
}

func (a *App) webUIAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimSpace(os.Getenv("CFST_WEBUI_TOKEN"))
		if token == "" {
			if !webUIHostIsLoopback(r.Host) {
				http.Error(w, "an access token is required for this Host", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		provided := ""
		if authHeader := strings.TrimSpace(r.Header.Get("Authorization")); len(authHeader) >= 7 && strings.EqualFold(authHeader[:7], "Bearer ") {
			provided = strings.TrimSpace(authHeader[7:])
		}
		if provided == "" && r.Method == http.MethodGet && (r.URL.Path == "/api/events/probe" || r.URL.Path == "/api/files/download") {
			provided = strings.TrimSpace(r.URL.Query().Get("token"))
		}
		if subtle.ConstantTimeCompare([]byte(provided), []byte(token)) != 1 {
			writeWebUIJSON(w, http.StatusUnauthorized, map[string]any{
				"message": i18n.Text("WebUI 访问令牌无效或缺失。", "Invalid or missing WebUI access token."),
				"ok":      false,
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// webUIHostIsLoopback 判断监听地址是否只面向本机。空主机名（如 ":34115"）等价于
// 绑定全部网卡，按非回环处理。
func webUIHostIsLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	host = strings.Trim(strings.TrimSpace(host), "[]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func webUIRequestFromLoopback(r *http.Request) bool {
	if r == nil {
		return false
	}
	for _, header := range []string{"Forwarded", "X-Forwarded-For", "X-Real-IP"} {
		if len(r.Header.Values(header)) > 0 {
			return false
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(strings.TrimSpace(host))
	return ip != nil && ip.IsLoopback()
}

func webUIRuntimeDiagnosticsAllowed(r *http.Request) bool {
	if webUIRequestFromLoopback(r) {
		return true
	}
	return runtimecleanup.DiagnosticsRemoteEnabled() && strings.TrimSpace(os.Getenv("CFST_WEBUI_TOKEN")) != ""
}

func (a *App) handleWebUIPlatformCommand(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !webUIWriteRequestAllowed(w, r) {
		return
	}
	release, ok := a.acquireWebUIRequestSlot(w)
	if !ok {
		return
	}
	defer release()
	command := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/platform/"), "/")
	payload, _, err := readWebUIPayload(w, r)
	if err != nil {
		if errors.Is(err, errWebUIPayloadTooLarge) {
			writeWebUIError(w, http.StatusRequestEntityTooLarge, err)
			return
		}
		writeWebUIError(w, http.StatusBadRequest, err)
		return
	}
	var result any
	switch strings.ToLower(command) {
	case "getappinfo":
		result = a.GetAppInfo()
	case "checkforupdates":
		result = a.CheckForUpdates(payload)
	case "downloadandinstallupdate":
		if err := validateWebUIMapPaths(payload); err != nil {
			writeWebUIJSON(w, http.StatusForbidden, appcore.NewCommandResult("WEBUI_PATH_FORBIDDEN", nil, err.Error(), false, nil, nil))
			return
		}
		result = a.DownloadAndInstallUpdate(payload)
	case "openreleasepage":
		result = a.OpenReleasePage()
	case "openlogdirectory":
		result = a.OpenLogDirectory(payload)
	default:
		writeWebUIJSON(w, http.StatusNotFound, appcore.NewCommandResult("PLATFORM_COMMAND_UNKNOWN", nil, fmt.Sprintf("unknown platform command: %s", command), false, nil, nil))
		return
	}
	writeWebUIJSON(w, http.StatusOK, result)
}

const webUIPlatformBodyLimit = int64(20 << 20)

var errWebUIPayloadTooLarge = errors.New("request body too large")

func readWebUIPayload(w http.ResponseWriter, r *http.Request) (map[string]any, []byte, error) {
	defer r.Body.Close()
	setWebUIReadDeadline(w, webUICommandReadTimeout)
	defer clearWebUIReadDeadline(w)
	raw, err := io.ReadAll(io.LimitReader(r.Body, webUIPlatformBodyLimit+1))
	if err != nil {
		return nil, nil, err
	}
	if int64(len(raw)) > webUIPlatformBodyLimit {
		return nil, nil, fmt.Errorf("%w: exceeds %d bytes", errWebUIPayloadTooLarge, webUIPlatformBodyLimit)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return map[string]any{}, raw, nil
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, raw, err
	}
	return payload, raw, nil
}

func (a *App) handleWebUIProbeEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	lastEventID := strings.TrimSpace(r.Header.Get("Last-Event-ID"))
	if lastEventID == "" {
		lastEventID = strings.TrimSpace(r.URL.Query().Get("last_event_id"))
	}
	ch, replay, unsubscribe, subscribed := a.eventHub.trySubscribeAfter(lastEventID)
	if !subscribed {
		http.Error(w, "too many event subscribers", http.StatusServiceUnavailable)
		return
	}
	defer unsubscribe()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	if _, err := fmt.Fprint(w, ": connected\n\n"); err != nil {
		return
	}
	flusher.Flush()
	writeEvent := func(event appcore.ProbeEvent) bool {
		raw, err := json.Marshal(event)
		if err != nil {
			return true
		}
		var frame string
		if strings.TrimSpace(event.TaskID) != "" {
			frame = fmt.Sprintf("id: %s\ndata: %s\n\n", encodeWebUIEventID(event), raw)
		} else {
			frame = fmt.Sprintf("data: %s\n\n", raw)
		}
		setWebUIWriteDeadline(w, webUISSEWriteTimeout)
		if _, err := io.WriteString(w, frame); err != nil {
			return false
		}
		flusher.Flush()
		clearWebUIWriteDeadline(w)
		return true
	}
	for _, event := range replay {
		if !writeEvent(event) {
			return
		}
	}

	for {
		select {
		case event, ok := <-ch:
			if !ok {
				return
			}
			if !writeEvent(event) {
				return
			}
		case <-r.Context().Done():
			return
		}
	}
}

func (a *App) handleWebUIFileList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	directory, target, err := openWebUIAllowedPath(r.URL.Query().Get("path"))
	if err != nil {
		writeWebUIError(w, webUIPathErrorStatus(err), err)
		return
	}
	defer directory.Close()
	entries, err := directory.ReadDir(-1)
	if err != nil {
		writeWebUIError(w, http.StatusBadRequest, err)
		return
	}
	files := make([]webUIFileEntry, 0, len(entries))
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, webUIFileEntry{
			IsDir:   entry.IsDir(),
			ModTime: info.ModTime().Format(time.RFC3339),
			Name:    entry.Name(),
			Path:    filepath.Join(target, entry.Name()),
			Size:    info.Size(),
		})
	}
	slices.SortFunc(files, func(a, b webUIFileEntry) int {
		if a.IsDir != b.IsDir {
			if a.IsDir {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	writeWebUIJSON(w, http.StatusOK, map[string]any{
		"entries": files,
		"path":    target,
		"roots":   webUIAllowedRoots(),
	})
}

var sensitiveWebUIConfigFiles = map[string]struct{}{
	"desktop-config.json":  {},
	"mobile-config.json":   {},
	"config.json":          {},
	"desktop-draft.json":   {},
	"config-draft.json":    {},
	"source-profiles.json": {},
	"storage.json":         {},
	"portable.json":        {},
}

func isSensitiveWebUIDownload(target string) bool {
	storageRoot := strings.TrimSpace(host.StorageRoot())
	if storageRoot == "" {
		return false
	}
	absRoot, err := filepath.Abs(filepath.Clean(storageRoot))
	if err != nil {
		return false
	}
	resolvedRoot, err := resolvePathThroughExistingAncestor(absRoot)
	if err != nil {
		resolvedRoot = absRoot
	}
	absTarget, err := filepath.Abs(filepath.Clean(target))
	if err != nil {
		return false
	}
	resolvedTarget, err := resolvePathThroughExistingAncestor(absTarget)
	if err != nil {
		resolvedTarget = absTarget
	}
	for _, pair := range [][2]string{{resolvedRoot, resolvedTarget}, {absRoot, absTarget}} {
		rel, relErr := filepath.Rel(pair[0], pair[1])
		if relErr != nil || !filepath.IsLocal(rel) {
			continue
		}
		lowerRel := strings.ToLower(filepath.ToSlash(rel))
		if lowerRel == "backups" || strings.HasPrefix(lowerRel, "backups/") {
			return true
		}
		dir, base := path.Split(lowerRel)
		if dir == "" || dir == "config/" {
			if _, blocked := sensitiveWebUIConfigFiles[base]; blocked {
				return true
			}
		}
	}
	return false
}

func (a *App) handleWebUIFileDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	file, target, err := openWebUIAllowedPath(r.URL.Query().Get("path"))
	if err != nil {
		writeWebUIError(w, webUIPathErrorStatus(err), err)
		return
	}
	defer file.Close()
	if isSensitiveWebUIDownload(target) {
		writeWebUIError(w, http.StatusForbidden, newWebUIPathForbiddenError(i18n.Text("禁止直接下载敏感配置或备份文件", "Direct download of sensitive configuration or backup files is forbidden")))
		return
	}
	info, err := file.Stat()
	if err != nil {
		writeWebUIError(w, http.StatusBadRequest, err)
		return
	}
	if info.IsDir() {
		writeWebUIError(w, http.StatusBadRequest, errors.New(i18n.Text("不能下载目录", "Cannot download a directory")))
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(target)))
	http.ServeContent(w, r, filepath.Base(target), info.ModTime(), file)
}

func webUIPathErrorStatus(err error) int {
	switch {
	case errors.Is(err, errWebUIPathForbidden):
		return http.StatusForbidden
	case errors.Is(err, os.ErrNotExist):
		return http.StatusNotFound
	default:
		return http.StatusBadRequest
	}
}

func openWebUIAllowedPath(rawPath string) (*os.File, string, error) {
	roots := webUIAllowedRoots()
	if len(roots) == 0 {
		return nil, "", newWebUIPathForbiddenError(i18n.Text("未配置 WebUI 可访问目录", "No WebUI accessible directories configured"))
	}
	if strings.TrimSpace(rawPath) == "" {
		rawPath = roots[0]
	}
	absTarget, err := filepath.Abs(filepath.Clean(rawPath))
	if err != nil {
		return nil, "", err
	}
	resolvedRoots := resolveWebUIAllowedRoots(roots)
	if !matchesAnyWebUIRoot(absTarget, resolvedRoots) {
		return nil, "", newWebUIPathForbiddenError(i18n.Textf("路径不在 WebUI 允许访问范围内: %s", "Path is outside WebUI allowed directories: %s", rawPath))
	}
	resolvedTarget, err := resolvePathThroughExistingAncestor(absTarget)
	if err != nil {
		return nil, "", err
	}
	var openErr error
	for _, root := range resolvedRoots {
		if !isWithinWebUIRoot(root.resolved, resolvedTarget) {
			continue
		}
		rel, err := filepath.Rel(root.resolved, resolvedTarget)
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		// Open through the resolved root so symlinks and concurrent renames cannot escape it.
		file, err := os.OpenInRoot(root.resolved, rel)
		if err == nil {
			return file, absTarget, nil
		}
		openErr = err
	}
	if openErr != nil {
		return nil, "", openErr
	}
	return nil, "", newWebUIPathForbiddenError(i18n.Textf("路径不在 WebUI 允许访问范围内: %s", "Path is outside WebUI allowed directories: %s", rawPath))
}

func webUIAllowedRoots() []string {
	values := []string{host.StorageRoot()}
	if runtime.GOOS != "windows" {
		values = append([]string{"/data"}, values...)
	}
	values = append(values, strings.FieldsFunc(os.Getenv("CFST_WEBUI_ALLOWED_ROOTS"), func(r rune) bool {
		return r == ',' || r == os.PathListSeparator
	})...)
	seen := make(map[string]struct{})
	roots := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		abs, err := filepath.Abs(filepath.Clean(value))
		if err != nil {
			continue
		}
		if _, ok := seen[abs]; ok {
			continue
		}
		seen[abs] = struct{}{}
		roots = append(roots, abs)
	}
	return roots
}

func writeWebUIError(w http.ResponseWriter, status int, err error) {
	writeWebUIJSON(w, status, map[string]any{
		"message": err.Error(),
		"ok":      false,
	})
}

func writeWebUIJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
