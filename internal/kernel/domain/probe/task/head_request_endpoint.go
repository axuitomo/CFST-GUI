package task

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpcfg"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func (e *Engine) requestTraceEndpoint(ctx context.Context, client *http.Client, profile httpcfg.Profile, ip *net.IPAddr, endpoint traceEndpoint) traceEndpointResult {
	request, err := http.NewRequest(http.MethodGet, endpoint.url, nil)
	if err != nil {
		return traceEndpointResult{
			errorText: err.Error(),
			reason:    traceFailureRequestCreate,
			url:       endpoint.url,
			rejectPayload: map[string]any{
				"error":   err.Error(),
				"ip":      ip.String(),
				"message": i18n.Text("追踪请求创建失败，淘汰该 IP。", "Failed to create trace request; IP eliminated."),
				"reason":  "request_create_failed",
				"stage":   "stage2_trace",
				"trace": map[string]any{
					"url": endpoint.url,
				},
			},
			diagnostic: &TraceDiagnostic{
				Error:  err.Error(),
				IP:     ip.String(),
				Reason: string(traceFailureRequestCreate),
				URL:    endpoint.url,
			},
		}
	}
	request = request.WithContext(ctx)
	profile.Apply(request)
	request.Header.Set("Connection", "close")
	request.Close = true

	startTime := time.Now()
	response, err := client.Do(request)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return traceEndpointResult{
				errorText: ctx.Err().Error(),
				reason:    traceFailureInterrupted,
				url:       endpoint.url,
			}
		}
		return traceEndpointResult{
			errorText: err.Error(),
			reason:    traceFailureRequest,
			url:       endpoint.url,
			rejectPayload: map[string]any{
				"error":   err.Error(),
				"ip":      ip.String(),
				"message": i18n.Text("追踪请求失败，淘汰该 IP。", "Trace request failed; IP eliminated."),
				"reason":  "trace_error",
				"stage":   "stage2_trace",
				"trace": map[string]any{
					"url": endpoint.url,
				},
			},
			diagnostic: &TraceDiagnostic{
				Error:  err.Error(),
				IP:     ip.String(),
				Reason: string(traceFailureRequest),
				URL:    endpoint.url,
			},
		}
	}
	defer response.Body.Close()

	body, readErr := io.ReadAll(io.LimitReader(response.Body, maxTraceBodyBytes))
	duration := time.Since(startTime)
	if duration <= 0 {
		duration = time.Nanosecond
	}
	if readErr != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return traceEndpointResult{
				errorText:  ctx.Err().Error(),
				reason:     traceFailureInterrupted,
				statusCode: response.StatusCode,
				url:        endpoint.url,
			}
		}
		return traceEndpointResult{
			errorText:  readErr.Error(),
			reason:     traceFailureRead,
			statusCode: response.StatusCode,
			url:        endpoint.url,
			rejectPayload: map[string]any{
				"error":   readErr.Error(),
				"ip":      ip.String(),
				"message": i18n.Text("追踪响应读取失败，淘汰该 IP。", "Failed to read trace response; IP eliminated."),
				"reason":  "trace_read_error",
				"stage":   "stage2_trace",
				"trace": map[string]any{
					"status_code": response.StatusCode,
					"url":         endpoint.url,
				},
			},
			diagnostic: &TraceDiagnostic{
				Error:      readErr.Error(),
				IP:         ip.String(),
				Reason:     string(traceFailureRead),
				StatusCode: response.StatusCode,
				URL:        endpoint.url,
			},
		}
	}
	// 追踪阶段就认出 1034：CF 边缘 IP 受限是 403 + 正文标记（纯文本 "error code: 1034"，
	// 或品牌错误页的 "Edge IP Restricted" / "errorCode: 1034"），与普通 403 只差正文，
	// 正文已经读在这里，判定完直接淘汰，不用等文件测速再发现。
	if response.StatusCode == http.StatusForbidden && isEdgeRestrictedBody(body) {
		rejection := EdgeRejection{
			Stage:   "stage2_trace",
			IP:      ip.String(),
			Note:    EdgeNote1034,
			Reason:  downloadReasonEdgeRestricted,
			Ignored: true,
		}
		e.debugRejectLogOnly(edgeRejectFields(endpoint.url, rejection))
		e.noteEdgeRejected(rejection)
		e.emitTraceDiagnostic(TraceDiagnostic{
			IP:         ip.String(),
			Reason:     string(traceFailureEdgeRestricted),
			StatusCode: response.StatusCode,
			URL:        endpoint.url,
		})
		return traceEndpointResult{
			reason:     traceFailureEdgeRestricted,
			ignored:    rejection.Ignored,
			statusCode: response.StatusCode,
			url:        endpoint.url,
		}
	}
	if response.StatusCode == http.StatusTooManyRequests {
		retryAfter := retryAfterDelay(response.Header.Get("Retry-After"), time.Now())
		return traceEndpointResult{
			reason:     traceFailureRateLimited,
			retryAfter: retryAfter,
			statusCode: response.StatusCode,
			url:        endpoint.url,
			rejectPayload: map[string]any{
				"ip":      ip.String(),
				"message": i18n.Text("追踪请求触发服务端限流，淘汰该 IP。", "Trace request hit server rate limit; IP eliminated."),
				"reason":  "rate_limited",
				"stage":   "stage2_trace",
				"trace": map[string]any{
					"retry_after_ms": retryAfter.Milliseconds(),
					"status_code":    response.StatusCode,
					"url":            endpoint.url,
				},
			},
			diagnostic: &TraceDiagnostic{
				IP:           ip.String(),
				Reason:       string(traceFailureRateLimited),
				RetryAfterMS: retryAfter.Milliseconds(),
				StatusCode:   response.StatusCode,
				URL:          endpoint.url,
			},
		}
	}

	bodyColo := ExtractColoFromTraceBody(body)
	rayColo := ""
	if endpoint.allowCFRay {
		rayColo = ExtractColoFromCFRay(response.Header.Get("cf-ray"))
	}
	if response.StatusCode == http.StatusForbidden && rayColo != "" {
		return traceEndpointResult{delay: duration, colo: rayColo, ok: true, statusCode: response.StatusCode, url: endpoint.url}
	}
	if !e.isAcceptedTraceStatusCode(response.StatusCode) {
		return traceEndpointResult{
			reason:     traceFailureStatus,
			statusCode: response.StatusCode,
			url:        endpoint.url,
			rejectPayload: map[string]any{
				"ip":      ip.String(),
				"message": i18n.Text("追踪状态码不匹配，淘汰该 IP。", "Trace status code mismatch; IP eliminated."),
				"reason":  "status_mismatch",
				"stage":   "stage2_trace",
				"trace": map[string]any{
					"accepted_status_code": e.config.TraceStatusCode,
					"status_code":          response.StatusCode,
					"url":                  endpoint.url,
				},
			},
			diagnostic: &TraceDiagnostic{
				IP:         ip.String(),
				Reason:     string(traceFailureStatus),
				StatusCode: response.StatusCode,
				URL:        endpoint.url,
			},
		}
	}
	if bodyColo != "" {
		return traceEndpointResult{delay: duration, colo: bodyColo, ok: true, statusCode: response.StatusCode, url: endpoint.url}
	}
	return traceEndpointResult{delay: duration, colo: rayColo, ok: true, statusCode: response.StatusCode, url: endpoint.url}
}

func (e *Engine) traceResultForColo(ip *net.IPAddr, delay time.Duration, colo string, statusCode int, rawURL string) traceProbeResult {
	colo = normalizeColoCode(colo)
	if colo == "" {
		return traceProbeResult{delay: delay, ok: true, statusCode: statusCode, url: rawURL}
	}
	if !e.sourceAllowsColo(ip, colo) {
		e.emitTraceDiagnostic(TraceDiagnostic{
			Colo:       colo,
			IP:         ip.String(),
			Reason:     string(traceFailureSourceColoFilter),
			StatusCode: statusCode,
			URL:        rawURL,
		})
		return traceProbeResult{
			delay:      delay,
			colo:       colo,
			reason:     traceFailureSourceColoFilter,
			statusCode: statusCode,
			url:        rawURL,
			rejectPayload: map[string]any{
				"colo":    colo,
				"ip":      ip.String(),
				"message": i18n.Text("追踪地区码不匹配输入源 COLO 白名单，淘汰该 IP。", "Trace region code did not match source COLO whitelist; IP eliminated."),
				"reason":  "source_colo_filter",
				"stage":   "stage2_trace",
			},
		}
	}
	filteredColo, allowed := e.configuredColoAllowed(colo)
	if !allowed {
		e.emitTraceDiagnostic(TraceDiagnostic{
			Colo:       colo,
			IP:         ip.String(),
			Reason:     string(traceFailureColoFilter),
			StatusCode: statusCode,
			URL:        rawURL,
		})
		return traceProbeResult{
			delay:      delay,
			colo:       colo,
			reason:     traceFailureColoFilter,
			statusCode: statusCode,
			url:        rawURL,
			rejectPayload: map[string]any{
				"colo":    colo,
				"ip":      ip.String(),
				"message": i18n.Text("追踪地区码不匹配，淘汰该 IP。", "Trace region code mismatch; IP eliminated."),
				"reason":  "colo_filter",
				"stage":   "stage2_trace",
				"trace": map[string]any{
					"expected_colo": e.config.TraceCFColo,
				},
			},
		}
	}
	return traceProbeResult{delay: delay, colo: filteredColo, ok: true, statusCode: statusCode, url: rawURL}
}
