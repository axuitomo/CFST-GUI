package httpclient

import (
	"sync/atomic"
	"time"
)

const defaultH3FailureTTL = 2 * time.Minute

// A blocked UDP path affects every origin, so one failed QUIC attempt parks H3
// for the whole process for a short while. Probes build a fresh client per IP,
// so a per-client, per-origin cache could never suppress the next attempt.
//
// Only the TTL lifts the park. A success cannot clear it, because any probe that
// was already in flight when the failure landed would otherwise reopen H3 for
// every new client while the UDP path is still broken.
const defaultH3UnhealthyTTL = 30 * time.Second

var h3UnhealthyUntil atomic.Int64

func h3Unhealthy(now time.Time) bool {
	until := h3UnhealthyUntil.Load()
	return until != 0 && now.UnixNano() < until
}

func markH3Unhealthy(now time.Time) {
	h3UnhealthyUntil.Store(now.Add(defaultH3UnhealthyTTL).UnixNano())
}
