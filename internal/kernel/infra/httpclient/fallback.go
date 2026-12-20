package httpclient

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
)

type h3FailureCache struct {
	ts    sync.Mutex
	until map[string]time.Time
}

type fallbackRoundTripper struct {
	h3    http.RoundTripper
	tcp   http.RoundTripper
	cache h3FailureCache
}

func (t *fallbackRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	now := time.Now()
	if !canTryH3(req) || t.isH3OriginCached(req) || h3Unhealthy(now) {
		return t.tcp.RoundTrip(req)
	}
	res, err := t.h3.RoundTrip(req)
	if err == nil {
		// Deliberately does not lift the process-wide park: see defaultH3UnhealthyTTL.
		return res, nil
	}
	now = time.Now()
	t.rememberH3Failure(req, now)
	markH3Unhealthy(now)
	return t.tcp.RoundTrip(cloneRequestForRetry(req))
}

func (t *fallbackRoundTripper) CloseIdleConnections() {
	if closer, ok := t.h3.(closeIdleRoundTripper); ok {
		closer.CloseIdleConnections()
	}
	if closer, ok := t.tcp.(closeIdleRoundTripper); ok {
		closer.CloseIdleConnections()
	}
}

func (t *fallbackRoundTripper) Close() error {
	var errs []error
	if closer, ok := t.h3.(closeRoundTripper); ok {
		errs = append(errs, closer.Close())
	}
	if closer, ok := t.tcp.(closeRoundTripper); ok {
		errs = append(errs, closer.Close())
	}
	return errors.Join(errs...)
}

func canTryH3(req *http.Request) bool {
	if req == nil || req.URL == nil || !strings.EqualFold(req.URL.Scheme, "https") {
		return false
	}
	if req.Body != nil && req.GetBody == nil {
		return false
	}
	switch req.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	default:
		return false
	}
}

func cloneRequestForRetry(req *http.Request) *http.Request {
	cloned := req.Clone(req.Context())
	cloned.Host = req.Host
	if req.GetBody != nil {
		body, err := req.GetBody()
		if err == nil {
			cloned.Body = body
		}
	}
	return cloned
}

func h3Origin(req *http.Request) string {
	if req == nil || req.URL == nil {
		return ""
	}
	return strings.ToLower(req.URL.Scheme + "://" + req.URL.Host)
}

func (t *fallbackRoundTripper) isH3OriginCached(req *http.Request) bool {
	origin := h3Origin(req)
	if origin == "" {
		return false
	}
	now := time.Now()
	t.cache.ts.Lock()
	defer t.cache.ts.Unlock()
	until, ok := t.cache.until[origin]
	if !ok {
		return false
	}
	if now.After(until) {
		delete(t.cache.until, origin)
		return false
	}
	return true
}

func (t *fallbackRoundTripper) rememberH3Failure(req *http.Request, now time.Time) {
	origin := h3Origin(req)
	if origin == "" {
		return
	}
	t.cache.ts.Lock()
	if t.cache.until == nil {
		t.cache.until = make(map[string]time.Time)
	}
	t.cache.until[origin] = now.Add(defaultH3FailureTTL)
	t.cache.ts.Unlock()
}

func (t *fallbackRoundTripper) cleanupExpiredH3FailureCache(now time.Time) int {
	t.cache.ts.Lock()
	defer t.cache.ts.Unlock()
	removed := 0
	for origin, until := range t.cache.until {
		if now.After(until) {
			delete(t.cache.until, origin)
			removed++
		}
	}
	return removed
}
