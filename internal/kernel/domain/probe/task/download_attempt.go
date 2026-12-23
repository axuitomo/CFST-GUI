package task

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpclient"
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

func (e *Engine) downloadHandlerAttemptForURLOnce(ip *net.IPAddr, attempt int, targetURL string) (downloadResult, error) {
	config := e.config
	if targetURL == "" {
		targetURL = e.CurrentDownloadURL()
	}
	profile := e.downloadRequestProfileForURL(targetURL)
	parentCtx := e.context()
	connectBudget := downloadConnectBudget(config)
	attemptCtx, cancelAttempt := context.WithTimeout(parentCtx, 2*connectBudget+config.Timeout)
	defer cancelAttempt()
	var interrupted atomic.Bool
	interrupt := func() {
		interrupted.Store(true)
		cancelAttempt()
	}

	var clearDownloadInterrupt func()
	if e.hooks.DownloadInterrupt != nil {
		clearDownloadInterrupt = e.hooks.DownloadInterrupt("stage3_get", ip.String(), interrupt)
	}
	if clearDownloadInterrupt != nil {
		defer clearDownloadInterrupt()
	}

	var lastRedirectURL downloadRedirectRecorder // 用于记录最后一次重定向目标，以便在访问错误时输出
	client := httpclient.NewClient(httpclient.Options{
		Protocol:              httpclient.NormalizeProtocol(config.DownloadHTTPProtocol, httpclient.ProtocolAuto),
		Profile:               profile,
		DialContext:           httpclient.DirectDialContext(ip, config.TCPPort, profile),
		DialAddress:           profile.DialAddress(ip, config.TCPPort),
		DisableProxy:          true,
		ResponseHeaderTimeout: config.Timeout,
		TLSHandshakeTimeout:   tlsHandshakeTimeout(config.TCPConnectTimeout),
		ReadBufferSize:        downloadTransportReadBufferSize(e.downloadBufferSize()),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			lastRedirectURL.set(req.URL.String()) // 记录每次重定向的目标，以便在访问错误时输出
			if !sameRequestOrigin(targetURL, req.URL.String()) {
				return http.ErrUseLastResponse
			}
			profile.Apply(req)
			httpclient.ApplyNoCache(req)
			if len(via) > 10 { // 限制最多重定向 10 次
				e.debugRejectLogOnly(downloadDebugFields(ip, nil, 0, targetURL, req.URL.String(), "too_many_redirects", i18n.Text("文件测速重定向次数过多，淘汰该 IP。", "File speed test exceeded redirect limit; IP eliminated.")))
				return http.ErrUseLastResponse
			}
			if req.Header.Get("Referer") == defaultURL { // 当使用默认下载测速地址时，重定向不携带 Referer
				req.Header.Del("Referer")
			}
			return nil
		},
	})
	defer httpclient.Close(client)

	measurement := e.newDownloadMeasurementForURL(ip, attempt, targetURL)
	measurement.emitSample(0, true)
	defer measurement.stopSampler()

	probeCtx, cancelProbe := context.WithTimeout(attemptCtx, connectBudget)
	defer cancelProbe()
	rangeProbe, probeErr := e.probeDownloadRange(probeCtx, client, profile, targetURL)
	if probeErr != nil {
		if errors.Is(probeErr, errDownloadInterrupted) {
			if interrupted.Load() {
				return invalidDownloadResult("download_interrupted", true), errDownloadInterrupted
			}
			if parentCtx.Err() != nil {
				return invalidDownloadResult("download_interrupted", false), nil
			}
			// probeCtx 独立超时属于连接/探测超时，不是外部中断。
			res := invalidDownloadResult("get_error", true)
			res.url = targetURL
			return res, nil
		}
		if statusErr := (downloadStatusError{}); errors.As(probeErr, &statusErr) {
			if config.Debug {
				e.printDownloadDebugInfo(ip, nil, statusErr.statusCode, targetURL, lastRedirectURL.get(), nil)
			}
			if statusErr.statusCode == http.StatusTooManyRequests {
				res := invalidDownloadResultWithRetryAfter("rate_limited", true, statusErr.retryAfter)
				res.url = targetURL
				return res, nil
			}
			res := invalidDownloadResult("status_mismatch", true)
			res.url = targetURL
			return res, nil
		}
		if contentErr := (downloadContentError{}); errors.As(probeErr, &contentErr) {
			e.debugRejectLogOnly(downloadDebugFields(ip, nil, contentErr.statusCode, targetURL, lastRedirectURL.get(), contentErr.reason, i18n.Text("文件测速响应内容异常，淘汰该 IP。", "Unexpected file speed test response content; IP eliminated.")))
			res := invalidDownloadResult(contentErr.reason, true)
			res.url = targetURL
			return res, nil
		}
		if requestErr := (downloadRequestCreateError{}); errors.As(probeErr, &requestErr) {
			e.debugRejectLogOnly(downloadDebugFields(ip, requestErr.err, 0, targetURL, "", "request_create_failed", i18n.Text("文件测速请求创建失败，淘汰该 IP。", "Failed to create file speed test request; IP eliminated.")))
			res := invalidDownloadResult("request_create_failed", false)
			res.url = targetURL
			return res, nil
		}
		if attemptCtx.Err() != nil {
			if interrupted.Load() {
				return invalidDownloadResult("download_interrupted", true), errDownloadInterrupted
			}
			if parentCtx.Err() != nil {
				return invalidDownloadResult("download_interrupted", false), nil
			}
			return invalidDownloadResult("download_interrupted", true), nil
		}
		if config.Debug {
			e.printDownloadDebugInfo(ip, probeErr, 0, targetURL, lastRedirectURL.get(), nil)
		}
		res := invalidDownloadResult("get_error", true)
		res.url = targetURL
		return res, nil
	}

	measureCtx, cancelMeasure := context.WithCancel(attemptCtx)
	defer cancelMeasure()
	measurement.giveUp = cancelMeasure

	var timerMu sync.Mutex
	var measureStarted bool
	var measureTimer *time.Timer
	connectTimer := time.AfterFunc(connectBudget, cancelMeasure)
	stopTimers := func() {
		timerMu.Lock()
		connectTimer.Stop()
		if measureTimer != nil {
			measureTimer.Stop()
		}
		timerMu.Unlock()
	}
	defer stopTimers()

	onTransferStart := func() {
		timerMu.Lock()
		defer timerMu.Unlock()
		if measureStarted || attemptCtx.Err() != nil {
			return
		}
		if !connectTimer.Stop() && measureCtx.Err() != nil {
			return
		}
		measureStarted = true
		measureTimer = time.AfterFunc(config.Timeout, cancelMeasure)
	}

	if rangeProbe.supported {
		e.runDownloadRangeWorkers(measureCtx, client, profile, targetURL, ip, measurement, rangeProbe, onTransferStart)
	} else {
		e.runDownloadFullWorker(measureCtx, client, profile, targetURL, ip, measurement, onTransferStart)
	}
	stopTimers()
	if interrupted.Load() && attemptCtx.Err() != nil {
		return invalidDownloadResult("download_interrupted", true), errDownloadInterrupted
	}
	if parentCtx.Err() != nil {
		return invalidDownloadResult("download_interrupted", false), nil
	}

	measurement.stopSampler()
	if reason, ignored := measurement.rejectedOutcome(); reason != "" && !measurement.hasValidMeasurement() {
		// 调试日志记详细字段，界面事件流同时收到一条不受 debug 开关约束的拒绝事件；
		// 阶段汇总计数由 noteEdgeRejected 统一记账，避免 debugEvent 与 noteEdgeRejected 重复计数。
		rejectCounted := false
		if rejection, isEdge := newEdgeRejection("stage3_get", ip.String(), reason, ignored); isEdge {
			e.debugRejectLogOnly(edgeRejectFields(targetURL, rejection))
			e.noteEdgeRejected(rejection)
			rejectCounted = true
		}
		if ignored {
			res := ignoredDownloadResult(reason)
			res.url = targetURL
			return res, nil
		}
		// 未屏蔽的 403/1034 按普通失败处理：可重试，并计入连续失败冷却。
		res := invalidDownloadResult(reason, true)
		res.rejectCounted = rejectCounted
		res.url = targetURL
		return res, nil
	}
	if retryAfter, rateLimited := measurement.rateLimitRetryAfter(); rateLimited && !measurement.hasValidMeasurement() {
		res := invalidDownloadResultWithRetryAfter("rate_limited", true, retryAfter)
		res.url = targetURL
		return res, nil
	}
	if reason := measurement.integrityFailureReason(); reason != "" {
		res := invalidDownloadResult(reason, reason != "download_worker_panic")
		res.url = targetURL
		return res, nil
	}
	elapsed := measurement.elapsed()
	averageBytes, averageElapsed := measurement.measuredBytes(elapsed)
	speed := averageDownloadSpeed(averageBytes, averageElapsed)
	measurement.emitSample(elapsed, true)
	maxSpeed := measurement.maxSampleSpeedSnapshot()
	if averageBytes <= 0 || averageElapsed <= 0 {
		if measurement.bytesReadSnapshot() <= 0 {
			res := invalidDownloadResult("download_no_body_read", true)
			res.url = targetURL
			return res, nil
		}
		res := invalidDownloadResult("download_no_valid_measurement", true)
		res.url = targetURL
		return res, nil
	}
	res := validDownloadResult(speed, maxSpeed, measurement.coloValue(), measurement.bytesReadSnapshot(), averageBytes, averageElapsed)
	res.url = targetURL
	return res, nil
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
