package task

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpcfg"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpclient"
)

type traceEndpointResult struct {
	delay         time.Duration
	errorText     string
	colo          string
	ok            bool
	reason        traceFailureReason
	retryAfter    time.Duration
	statusCode    int
	url           string
	ignored       bool
	rejectPayload map[string]any
	diagnostic    *TraceDiagnostic
}

type traceEndpoint struct {
	url        string
	allowCFRay bool
}

func (e *Engine) traceProbeIP(ip *net.IPAddr) traceProbeResult {
	probeCtx, cancelProbe := context.WithCancel(e.context())
	defer cancelProbe()

	var clearTraceInterrupt func()
	if e.hooks.TraceInterrupt != nil {
		clearTraceInterrupt = e.hooks.TraceInterrupt("stage2_trace", ip.String(), cancelProbe)
	}
	if clearTraceInterrupt != nil {
		defer clearTraceInterrupt()
	}

	profile := e.currentRequestProfile()
	client := httpclient.NewClient(httpclient.Options{
		// 追踪是小文本请求：QUIC 握手失败（UDP 443 被封或被代理截走）会吃满
		// HeadTimeout，TCP 回退拿到的 context 已经过期，整批 IP 按超时淘汰。
		// 与来源抓取一致，固定走 TCP，不让 auto 的 H3 抢预算。
		Protocol:              httpclient.ProtocolTCP,
		Profile:               profile,
		DialContext:           httpclient.DirectDialContext(ip, e.config.TCPPort, profile),
		DialAddress:           profile.DialAddress(ip, e.config.TCPPort),
		DisableProxy:          true,
		Timeout:               e.config.HeadTimeout,
		ResponseHeaderTimeout: e.config.HeadTimeout,
		TLSHandshakeTimeout:   tlsHandshakeTimeout(e.config.TCPConnectTimeout),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	})
	defer httpclient.Close(client)

	endpoints := e.traceEndpointsForIP(ip)
	var firstOK traceEndpointResult
	var hasFirstOK bool
	var last traceEndpointResult
	for _, endpoint := range endpoints {
		result := e.requestTraceEndpointWithTimeout(probeCtx, client, profile, ip, endpoint)
		last = result
		if result.reason == traceFailureInterrupted {
			return traceProbeResult{
				errorText: result.errorText,
				reason:    result.reason,
				url:       result.url,
			}
		}
		if result.reason == traceFailureRateLimited {
			if result.diagnostic != nil {
				e.emitTraceDiagnostic(*result.diagnostic)
			}
			return traceProbeResult{
				errorText:     result.errorText,
				reason:        result.reason,
				retryAfter:    result.retryAfter,
				statusCode:    result.statusCode,
				url:           result.url,
				rejectPayload: result.rejectPayload,
			}
		}
		if result.reason == traceFailureEdgeRestricted {
			// 1034 是这个 IP 在边缘被限制，换端点还是同一个边缘，直接收口省掉剩余预算。
			return traceProbeResult{
				reason:     result.reason,
				ignored:    result.ignored,
				statusCode: result.statusCode,
				url:        result.url,
			}
		}
		if !result.ok {
			continue
		}
		if result.colo != "" {
			return e.traceResultForColo(ip, result.delay, result.colo, result.statusCode, result.url)
		}
		if !hasFirstOK {
			firstOK = result
			hasFirstOK = true
		}
	}

	if colo := e.lookupColoFromDictionary(ip); colo != "" {
		delay := time.Duration(0)
		statusCode := 0
		if hasFirstOK {
			delay = firstOK.delay
			statusCode = firstOK.statusCode
		}
		return e.traceResultForColo(ip, delay, colo, statusCode, firstOK.url)
	}
	if hasFirstOK {
		if e.sourceRequiresColo(ip) {
			e.emitTraceDiagnostic(TraceDiagnostic{
				IP:         ip.String(),
				Reason:     string(traceFailureSourceColoFilter),
				StatusCode: firstOK.statusCode,
				URL:        firstOK.url,
			})
			return traceProbeResult{reason: traceFailureSourceColoFilter, statusCode: firstOK.statusCode, url: firstOK.url}
		}
		if e.config.TraceCFColo != "" {
			if _, allowed := e.configuredColoAllowed(""); allowed {
				return traceProbeResult{delay: firstOK.delay, ok: true, statusCode: firstOK.statusCode, url: firstOK.url}
			}
			e.emitTraceDiagnostic(TraceDiagnostic{
				IP:         ip.String(),
				Reason:     string(traceFailureColoFilter),
				StatusCode: firstOK.statusCode,
				URL:        firstOK.url,
			})
			return traceProbeResult{reason: traceFailureColoFilter, statusCode: firstOK.statusCode, url: firstOK.url}
		}
		return traceProbeResult{delay: firstOK.delay, ok: true, statusCode: firstOK.statusCode, url: firstOK.url}
	}
	if last.reason != "" {
		if last.diagnostic != nil {
			e.emitTraceDiagnostic(*last.diagnostic)
		}
		return traceProbeResult{
			errorText:     last.errorText,
			reason:        last.reason,
			retryAfter:    last.retryAfter,
			statusCode:    last.statusCode,
			url:           last.url,
			rejectPayload: last.rejectPayload,
		}
	}
	return traceProbeResult{reason: traceFailureRequest}
}

func (e *Engine) requestTraceEndpointWithTimeout(parentCtx context.Context, client *http.Client, profile httpcfg.Profile, ip *net.IPAddr, endpoint traceEndpoint) traceEndpointResult {
	reqCtx, cancel := context.WithTimeout(parentCtx, e.config.HeadTimeout)
	defer cancel()
	return e.requestTraceEndpoint(reqCtx, client, profile, ip, endpoint)
}

func (e *Engine) traceEndpointsForIP(ip *net.IPAddr) []traceEndpoint {
	if e.config.TraceColoMode == TraceColoModeTraceURL {
		return []traceEndpoint{{url: e.config.TraceURL, allowCFRay: true}}
	}
	endpoints := []traceEndpoint{{url: e.traceIPLiteralURL(ip), allowCFRay: true}}
	if strings.TrimSpace(e.config.TraceURL) != "" && e.config.TraceURL != endpoints[0].url {
		endpoints = append(endpoints, traceEndpoint{url: e.config.TraceURL})
	}
	return endpoints
}

func (e *Engine) traceIPLiteralURL(ip *net.IPAddr) string {
	scheme := "https"
	if parsed, err := url.Parse(strings.TrimSpace(e.config.TraceURL)); err == nil && strings.EqualFold(parsed.Scheme, "http") {
		scheme = "http"
	}
	host := ip.String()
	if addr, err := netip.ParseAddr(ip.String()); err == nil && addr.Is6() {
		host = "[" + addr.String() + "]"
	}
	return (&url.URL{Scheme: scheme, Host: host, Path: "/cdn-cgi/trace"}).String()
}
