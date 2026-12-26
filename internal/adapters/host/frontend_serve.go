package host

import (
	"compress/gzip"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
)

// embeddedDistRoot 是前端包 //go:embed all:dist 在 embed.FS 内的根目录。
const embeddedDistRoot = "dist"

// EmbeddedDistRoot is the embedded filesystem root prefix holding built frontend assets.
const EmbeddedDistRoot = embeddedDistRoot

// frontendCachePolicy 返回前端静态资源的 Cache-Control 指令，返回空串表示不覆盖默认行为。
//
// Vite 给 /assets/* 使用内容哈希命名：内容一变文件名必变，因此可以 immutable 长缓存；
// 但入口 index.html（请求路径 "/" 或 *.html）绝不能被 WebView2/浏览器缓存，否则在线覆盖
// 安装新版本后仍会读到旧的 index.html，再去拉旧哈希的 JS/CSS——表现就是「升级之后还是旧前端」。
// embed.FS 的 ModTime 为零，Wails/net/http 默认不会为 index.html 下发任何缓存协商头，
// 因此这里显式补齐策略。/wails/* 运行时与 /api/* 等其它路径一律透传、不加干预。
func frontendCachePolicy(urlPath string) string {
	switch {
	case urlPath == "/" || strings.HasSuffix(urlPath, ".html"):
		return "no-cache"
	case strings.HasPrefix(urlPath, "/assets/"):
		return "public, max-age=31536000, immutable"
	case urlPath != "/api" && !strings.HasPrefix(urlPath, "/api/") && urlPath != "/wails" && !strings.HasPrefix(urlPath, "/wails/") && path.Ext(urlPath) == "":
		return "no-cache"
	default:
		return ""
	}
}

// withFrontendCacheHeaders 在交给下一个 handler 之前，为前端静态资源响应补上缓存策略。
func withFrontendCacheHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if policy := frontendCachePolicy(r.URL.Path); policy != "" {
			w.Header().Set("Cache-Control", policy)
		}
		next.ServeHTTP(w, r)
	})
}

// frontendCompressible 判断该路径的响应是否值得 gzip。
// 只挑文本类：图片、woff2 本身已经是压缩格式，再压一遍只会白烧 CPU。
func frontendCompressible(urlPath string) bool {
	switch strings.ToLower(path.Ext(urlPath)) {
	case ".js", ".css", ".html", ".svg", ".json", ".webmanifest", ".txt":
		return true
	default:
		return false
	}
}

// acceptsGzip 只关心 gzip 这个编码本身：浏览器都发 gzip，
// `gzip;q=0` 是明确的拒绝，其余参数（含 `*`）不影响判断。
func acceptsGzip(header string) bool {
	for part := range strings.SplitSeq(header, ",") {
		fields := strings.Split(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(fields[0]), "gzip") {
			continue
		}
		for _, param := range fields[1:] {
			name, value, ok := strings.Cut(strings.TrimSpace(param), "=")
			if ok && strings.EqualFold(strings.TrimSpace(name), "q") {
				if q, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil {
					return q > 0
				}
			}
		}
		return true
	}
	return false
}

// minJSONGzipBytes avoids wasting CPU and inflating tiny JSON responses.
const minJSONGzipBytes = 1024

// gzipWriterPool reuses compressors for static assets (default level 6).
var gzipWriterPool = sync.Pool{New: func() any { return gzip.NewWriter(nil) }}

// jsonGzipWriterPool uses BestSpeed (level 1) for dynamic API JSON responses.
var jsonGzipWriterPool = sync.Pool{New: func() any {
	zw, _ := gzip.NewWriterLevel(nil, gzip.BestSpeed)
	return zw
}}

// gzipResponseWriter 把响应改成 gzip 编码。
// 内容压缩后长度未知，必须在 WriteHeader 时删掉 Content-Length，
// 否则浏览器会按原长度读完就断开，页面表现为「加载到一半卡住」。
type gzipResponseWriter struct {
	http.ResponseWriter
	zw          *gzip.Writer
	pool        *sync.Pool
	wroteHeader bool
	decided     bool
	compressing bool
	jsonOnly    bool
	status      int
	buf         []byte
}

func (w *gzipResponseWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	w.status = status
	if !w.jsonOnly {
		w.decided = true
		if status == http.StatusOK {
			w.enableCompression()
		}
		w.ResponseWriter.WriteHeader(status)
		return
	}
	if status != http.StatusOK || !isJSONContentType(w.Header().Get("Content-Type")) {
		w.decided = true
		w.ResponseWriter.WriteHeader(status)
	}
}

func (w *gzipResponseWriter) enableCompression() {
	if w.compressing {
		return
	}
	zw := w.pool.Get().(*gzip.Writer)
	zw.Reset(w.ResponseWriter)
	w.zw = zw
	w.compressing = true
	w.Header().Del("Content-Length")
	w.Header().Set("Content-Encoding", "gzip")
}

func isJSONContentType(contentType string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(contentType)), "application/json")
}

func serveWithGzip(w http.ResponseWriter, r *http.Request, next http.Handler, jsonOnly bool) {
	pool := &gzipWriterPool
	if jsonOnly {
		pool = &jsonGzipWriterPool
	}
	gw := &gzipResponseWriter{ResponseWriter: w, pool: pool, jsonOnly: jsonOnly, status: http.StatusOK}
	defer gw.finish()
	next.ServeHTTP(gw, r)
}

func (w *gzipResponseWriter) finish() {
	if w.compressing {
		_ = w.zw.Close()
		w.pool.Put(w.zw)
		w.zw = nil
		return
	}
	if w.jsonOnly && !w.decided && (w.wroteHeader || len(w.buf) > 0) {
		w.decided = true
		w.ResponseWriter.WriteHeader(w.status)
		if len(w.buf) > 0 {
			_, _ = w.ResponseWriter.Write(w.buf)
			w.buf = nil
		}
	}
}

func (w *gzipResponseWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if w.compressing {
		return w.zw.Write(p)
	}
	if !w.jsonOnly || w.decided {
		return w.ResponseWriter.Write(p)
	}
	w.buf = append(w.buf, p...)
	if len(w.buf) >= minJSONGzipBytes {
		w.decided = true
		w.enableCompression()
		w.ResponseWriter.WriteHeader(w.status)
		if _, err := w.zw.Write(w.buf); err != nil {
			w.buf = nil
			return 0, err
		}
		w.buf = nil
	}
	return len(p), nil
}

func (w *gzipResponseWriter) Flush() {
	if w.jsonOnly && !w.decided {
		w.decided = true
		w.ResponseWriter.WriteHeader(w.status)
		if len(w.buf) > 0 {
			_, _ = w.ResponseWriter.Write(w.buf)
			w.buf = nil
		}
	}
	if w.compressing && w.zw != nil {
		_ = w.zw.Flush()
	}
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap lets http.NewResponseController reach the underlying ResponseWriter for read/write deadlines.
func (w *gzipResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// withFrontendCompression 给文本类前端资源加 gzip。
// 主 bundle 实测 789KB，gzip 后 216KB，压缩的正是手机与局域网 WebUI 走的这条路径。
// Range 请求不压缩：压缩会破坏 206 的字节语义。桌面端不受影响，那条路径由 Wails 自己的资源服务提供。
func withFrontendCompression(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !frontendCompressible(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		// 同一 URL 的响应体随 Accept-Encoding 变化，经共享缓存时必须声明。
		w.Header().Add("Vary", "Accept-Encoding")
		if r.Method != http.MethodGet || r.Header.Get("Range") != "" || !acceptsGzip(r.Header.Get("Accept-Encoding")) {
			next.ServeHTTP(w, r)
			return
		}
		serveWithGzip(w, r, next, false)
	})
}

// withJSONCompression compresses 200 application/json responses for API endpoints
// (such as config.load and task.results) when the client accepts gzip.
func withJSONCompression(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Accept-Encoding")
		if r.Method == http.MethodHead || r.Header.Get("Range") != "" || !acceptsGzip(r.Header.Get("Accept-Encoding")) {
			next.ServeHTTP(w, r)
			return
		}
		serveWithGzip(w, r, next, true)
	})
}

// verifyEmbeddedFrontend 确认内嵌的 frontend/dist 含入口 index.html。
//
// 全新克隆若只编译 Go 而没先 `pnpm build`，dist 里只有占位用的 .gitkeep。这里给出明确、
// 可操作的修复指引，而不是让 Wails 抛一个含义不清的 “no index.html” 或让窗口停在旧页面。
func verifyEmbeddedFrontend(assets fs.FS) error {
	if assets == nil {
		return fmt.Errorf("frontend assets are not configured; run `pnpm --dir packages/frontend install && pnpm --dir packages/frontend build` then rebuild")
	}
	if _, err := fs.Stat(assets, embeddedDistRoot+"/index.html"); err != nil {
		return fmt.Errorf("embedded dist is missing index.html; run `pnpm --dir packages/frontend build` and rebuild the Go binary: %w", err)
	}
	return nil
}

// frontendUsesDevServer 判断当前进程是否由 wails3 dev 拉起（存在 FRONTEND_DEVSERVER_URL）。
func frontendUsesDevServer() bool {
	return strings.TrimSpace(os.Getenv("FRONTEND_DEVSERVER_URL")) != ""
}

// logFrontendSource 标注本次进程实际使用的前端来源，避免把「内嵌回退」误当成 Vite 实时源码：
// wails3 dev 注入 FRONTEND_DEVSERVER_URL 时反代 Vite，否则使用二进制内嵌的 frontend/dist 快照。
func logFrontendSource() {
	if devURL := strings.TrimSpace(os.Getenv("FRONTEND_DEVSERVER_URL")); devURL != "" {
		fmt.Printf("[frontend] proxying live Vite dev server at %s (HMR, latest source)\n", devURL)
		return
	}
	fmt.Println("[frontend] serving embedded frontend/dist snapshot (not live Vite); rebuild the frontend if you expected the latest UI")
}

var (
	WithFrontendCacheHeaders = withFrontendCacheHeaders
	WithFrontendCompression  = withFrontendCompression
	WithJSONCompression      = withJSONCompression
	VerifyEmbeddedFrontend   = verifyEmbeddedFrontend
	FrontendUsesDevServer    = frontendUsesDevServer
	LogFrontendSource        = logFrontendSource
)
