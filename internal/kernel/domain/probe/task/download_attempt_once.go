package task

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpclient"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func (e *Engine) downloadHandlerAttemptForURLOnce(ip *net.IPAddr, attempt int, targetURL string) (downloadResult, error) {
	config := e.config
	if targetURL == "" {
		targetURL = e.CurrentDownloadURL()
	}
	profile := e.downloadRequestProfileForURL(targetURL)
	parentCtx := e.context()
	connectBudget := downloadConnectBudget(config)
	attemptCtx, cancelAttempt := context.WithTimeout(parentCtx, connectBudget+config.Timeout)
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
			return invalidDownloadResult("download_interrupted", true), nil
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
	if reason, ignored := measurement.rejectedOutcome(); reason != "" {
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
