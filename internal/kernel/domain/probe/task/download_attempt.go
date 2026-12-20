package task

import (
	"errors"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

// 统一的请求报错调试输出
func (e *Engine) printDownloadDebugInfo(ip *net.IPAddr, err error, statusCode int, url, lastRedirectURL string, response *http.Response) {
	finalURL := url // 默认的最终 URL，这样当 response 为空时也能输出
	if lastRedirectURL != "" {
		finalURL = lastRedirectURL // 如果 lastRedirectURL 不是空，说明重定向过，优先输出最后一次要重定向至的目标
	} else if response != nil && response.Request != nil && response.Request.URL != nil {
		finalURL = response.Request.URL.String() // 如果 response 不为 nil，且 Request 和 URL 都不为 nil，则获取最后一次成功的响应地址
	}
	if url != finalURL { // 如果 URL 和最终地址不一致，说明有重定向，是该重定向后的地址引起的错误
		if statusCode > 0 { // 如果状态码大于 0，说明是后续 HTTP 状态码引起的错误
			e.debugRejectLogOnly(downloadDebugFields(ip, nil, statusCode, url, finalURL, "status_mismatch", i18n.Text("文件测速状态码不匹配，淘汰该 IP。", "File speed test status code mismatch; IP eliminated.")))
		} else {
			e.debugRejectLogOnly(downloadDebugFields(ip, err, statusCode, url, finalURL, "get_error", i18n.Text("文件测速请求失败，淘汰该 IP。", "File speed test request failed; IP eliminated.")))
		}
	} else { // 如果 URL 和最终地址一致，说明没有重定向
		if statusCode > 0 { // 如果状态码大于 0，说明是后续 HTTP 状态码引起的错误
			e.debugRejectLogOnly(downloadDebugFields(ip, nil, statusCode, url, "", "status_mismatch", i18n.Text("文件测速状态码不匹配，淘汰该 IP。", "File speed test status code mismatch; IP eliminated.")))
		} else {
			e.debugRejectLogOnly(downloadDebugFields(ip, err, statusCode, url, "", "get_error", i18n.Text("文件测速请求失败，淘汰该 IP。", "File speed test request failed; IP eliminated.")))
		}
	}
}

func downloadDebugFields(ip *net.IPAddr, err error, statusCode int, url, finalURL, reason, message string) map[string]any {
	fields := map[string]any{
		"get": map[string]any{
			"final_url":   finalURL,
			"status_code": statusCode,
			"url":         url,
		},
		"ip":      ip.String(),
		"message": message,
		"reason":  reason,
		"stage":   "stage3_get",
	}
	if err != nil {
		fields["error"] = err.Error()
	}
	return fields
}

// newEdgeRejection 把边缘拒绝原因翻译成共用事实。reason 不属于 403 / 1034 时返回 false，
// 调用方不要为普通状态码不匹配发拒绝事件。
func newEdgeRejection(stage, ip, reason string, ignored bool) (EdgeRejection, bool) {
	note := edgeNoteForReason(reason)
	if note == "" {
		return EdgeRejection{}, false
	}
	return EdgeRejection{Stage: stage, IP: ip, Note: note, Reason: reason, Ignored: ignored}, true
}

// edgeRejectMessage 给界面日志流用的说明。
func edgeRejectMessage(reason EdgeRejection) string {
	scope := i18n.Text("文件测速", "File speed test")
	switch reason.Stage {
	case "stage1_tcp":
		scope = i18n.Text("HTTPing 探测", "HTTPing probe")
	case "stage2_trace":
		scope = i18n.Text("追踪探测", "Trace probe")
	}
	if reason.Reason == downloadReasonEdgeRestricted {
		return i18n.Textf(
			"%s被 Cloudflare 边缘 IP 限制拒绝（403 error code 1034），直接淘汰：不重试、不计入连续失败冷却。",
			"%s rejected by Cloudflare edge IP restriction (403 error code 1034); eliminated directly without retry or failure cooldown.",
			scope,
		)
	}
	return i18n.Textf(
		"%s被 HTTP 403 拒绝，直接淘汰：不重试、不计入连续失败冷却。",
		"%s rejected with HTTP 403; eliminated directly without retry or failure cooldown.",
		scope,
	)
}

// edgeRejectFields 是调试日志的 stage.reject 字段。
func edgeRejectFields(url string, rejection EdgeRejection) map[string]any {
	ip := net.ParseIP(rejection.IP)
	fields := downloadDebugFields(&net.IPAddr{IP: ip}, nil, http.StatusForbidden, url, "", rejection.Reason, edgeRejectMessage(rejection))
	fields["ignored"] = rejection.Ignored
	fields["note"] = rejection.Note
	return fields
}

// edgeNoteForReason 把边缘拒绝原因翻译成日志里的短标识，其他原因返回空串。
func edgeNoteForReason(reason string) string {
	switch reason {
	case downloadReasonEdgeRestricted:
		return EdgeNote1034
	case downloadReasonForbidden:
		return EdgeNote403
	}
	return ""
}

func (e *Engine) downloadHandlerAttempt(ip *net.IPAddr) downloadResult {
	return e.downloadHandlerAttemptForURL(ip, e.CurrentDownloadURL())
}

func (e *Engine) downloadHandlerAttemptForURL(ip *net.IPAddr, targetURL string) downloadResult {
	attempt := 1
	stage := "stage3_get"
	ipText := ip.String()
	for {
		result, err := e.downloadHandlerAttemptForURLOnce(ip, attempt, targetURL)
		if !errors.Is(err, errDownloadInterrupted) {
			return result
		}
		if e.isCanceled(stage, ipText) {
			return result
		}
		e.checkPause(stage, ipText)
		if e.isCanceled(stage, ipText) {
			return result
		}
		attempt++
	}
}

// downloadRedirectRecorder 记录最后一次重定向目标，只用于调试输出。
// range worker 共享同一个 client，CheckRedirect 会被多个 goroutine 并发调用，
// 直接写字符串是数据竞争，可能让日志里的重定向目标对不上。
type downloadRedirectRecorder struct {
	mu  sync.Mutex
	url string
}

func (r *downloadRedirectRecorder) set(value string) {
	r.mu.Lock()
	r.url = value
	r.mu.Unlock()
}

func (r *downloadRedirectRecorder) get() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.url
}

func downloadConnectBudget(config Config) time.Duration {
	if config.Timeout > 0 && config.Timeout < time.Second {
		return config.Timeout
	}
	budget := tlsHandshakeTimeout(config.TCPConnectTimeout)
	if budget < 2*time.Second {
		budget = 2 * time.Second
	}
	return budget
}

func downloadTransportReadBufferSize(workerBufferBytes int) int {
	if workerBufferBytes <= 0 {
		return 0
	}
	const minTransportReadBuffer = 64 * 1024
	const maxTransportReadBuffer = 256 * 1024
	if workerBufferBytes < minTransportReadBuffer {
		return minTransportReadBuffer
	}
	if workerBufferBytes > maxTransportReadBuffer {
		return maxTransportReadBuffer
	}
	return workerBufferBytes
}

func (e *Engine) downloadHandlerAttemptOnce(ip *net.IPAddr, attempt int) (downloadResult, error) {
	return e.downloadHandlerAttemptForURLOnce(ip, attempt, e.CurrentDownloadURL())
}

type downloadStatusError struct {
	statusCode int
	retryAfter time.Duration
}

type downloadContentError struct {
	reason     string
	statusCode int
}

func (e downloadContentError) Error() string {
	return "unexpected download response content: " + e.reason
}

func (e downloadStatusError) Error() string {
	return "download status mismatch: " + strconv.Itoa(e.statusCode)
}

type downloadRequestCreateError struct {
	err error
}

func (e downloadRequestCreateError) Error() string {
	return e.err.Error()
}

func (e downloadRequestCreateError) Unwrap() error {
	return e.err
}
