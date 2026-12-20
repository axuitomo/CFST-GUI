package webui

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/adapters/host"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/runtimecleanup"
)

const defaultWebUIAddr = "127.0.0.1:34115"

type webUIFileEntry struct {
	IsDir   bool   `json:"is_dir"`
	ModTime string `json:"mod_time"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
}

func runWebUI() error {
	app := NewApp()
	ctx := context.Background()
	app.startup(ctx)
	defer app.shutdown()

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

	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", app.handleWebUIHealth)
	mux.Handle("/api/platform/", app.webUIAuth(http.HandlerFunc(app.handleWebUIPlatformCommand)))
	mux.Handle("/api/command/", app.webUIAuth(http.HandlerFunc(app.handleWebUICommand)))
	mux.Handle("/api/events/probe", app.webUIAuth(http.HandlerFunc(app.handleWebUIProbeEvents)))
	mux.Handle("/api/files/list", app.webUIAuth(http.HandlerFunc(app.handleWebUIFileList)))
	mux.Handle("/api/files/download", app.webUIAuth(http.HandlerFunc(app.handleWebUIFileDownload)))
	// 静态资源补缓存策略：index.html no-cache、内容哈希的 /assets/* immutable，
	// 避免升级/换镜像后浏览器仍读旧入口而显示旧前端；文本类资源再叠一层 gzip，
	// 手机/局域网 WebUI 的主 bundle 从 789KB 降到约 216KB。
	mux.Handle("/", host.WithFrontendCacheHeaders(host.WithFrontendCompression(webUISPAHandler(staticFS))))

	server := &http.Server{
		Addr:              addr,
		Handler:           webUIRequestLog(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("CFST WebUI listening on http://%s", addr)
	return server.ListenAndServe()
}

// webUIRequestLog 记录每个 WebUI 请求的方法、路径与响应状态，用于诊断客户端
// 调用错误（如 method not allowed 405）与服务问题。只记录方法、路径与状态码，
// 不读取请求体或查询串，避免把令牌等敏感配置写进日志。
func webUIRequestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &webUIStatusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if rec.status >= 400 || r.URL.Path == "/" {
			log.Printf("webui %s %s -> %d", r.Method, r.URL.Path, rec.status)
		}
	})
}

type webUIStatusRecorder struct {
	http.ResponseWriter
	status int
}

func (w *webUIStatusRecorder) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

// Flush 透传 http.Flusher，保证 /api/events/probe 的 SSE 流式响应不受影响。
func (w *webUIStatusRecorder) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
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
		provided := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if provided == "" {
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
