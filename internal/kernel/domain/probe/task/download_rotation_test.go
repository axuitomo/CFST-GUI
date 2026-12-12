package task

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDownloadURLRotationOn429WithoutExtraRetries(t *testing.T) {
	var primaryHits atomic.Int32
	var backupHits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/primary") {
			primaryHits.Add(1)
			w.Header().Set("Retry-After", "10")
			http.Error(w, "rate limited", http.StatusTooManyRequests)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/backup") {
			backupHits.Add(1)
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte(strings.Repeat("cfst", 4096)))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	_, port, primaryURL := probeServerEndpoint(t, server.URL, "/primary")
	_, _, backupURL := probeServerEndpoint(t, server.URL, "/backup")

	config := downloadTestConfig(primaryURL, port)
	config.URLs = []string{primaryURL, backupURL}
	config.DownloadURLRotationOn429 = true
	config.RetryMaxAttempts = 0
	config.DownloadWarmupDuration = 0
	config.Timeout = 40 * time.Millisecond

	var mu sync.Mutex
	rotations := make([]DownloadURLRotation, 0)
	sampleURLs := make([]string, 0)

	engine := NewEngine(config, Hooks{
		DownloadURLRotated: func(rotation DownloadURLRotation) {
			mu.Lock()
			rotations = append(rotations, rotation)
			mu.Unlock()
		},
		DownloadSpeedSample: func(sample DownloadSpeedSample) {
			if sample.URL != "" {
				mu.Lock()
				sampleURLs = append(sampleURLs, sample.URL)
				mu.Unlock()
			}
		},
	})

	results := engine.TestDownloadSpeed(makeProbeSetWithIPs("127.0.0.1", "127.0.0.1"))
	if len(results) != 2 {
		t.Fatalf("results = %d, want 2 qualified results after rotating on 429", len(results))
	}
	if got := primaryHits.Load(); got != 1 {
		t.Fatalf("primaryHits = %d, want 1 (subsequent IP should use rotated URL)", got)
	}
	if got := backupHits.Load(); got < 2 {
		t.Fatalf("backupHits = %d, want at least 2", got)
	}
	if got := engine.CurrentDownloadURL(); got != backupURL {
		t.Fatalf("CurrentDownloadURL = %q, want %q", got, backupURL)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(rotations) != 1 || rotations[0].FromURL != primaryURL || rotations[0].ToURL != backupURL {
		t.Fatalf("rotations = %#v, want single %s -> %s", rotations, primaryURL, backupURL)
	}
	if len(sampleURLs) == 0 || sampleURLs[len(sampleURLs)-1] != backupURL {
		t.Fatalf("sampleURLs = %#v, want backupURL %q", sampleURLs, backupURL)
	}
}

func TestDownloadURLRotationStopsWhenAllURLsRateLimited(t *testing.T) {
	var firstHits atomic.Int32
	var secondHits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/one") {
			firstHits.Add(1)
		} else if strings.HasPrefix(r.URL.Path, "/two") {
			secondHits.Add(1)
		}
		http.Error(w, "rate limited", http.StatusTooManyRequests)
	}))
	defer server.Close()

	ip, port, urlOne := probeServerEndpoint(t, server.URL, "/one")
	_, _, urlTwo := probeServerEndpoint(t, server.URL, "/two")

	config := downloadTestConfig(urlOne, port)
	config.URLs = []string{urlOne, urlTwo}
	config.DownloadURLRotationOn429 = true
	config.RetryMaxAttempts = 0
	config.Timeout = 40 * time.Millisecond

	engine := NewEngine(config, Hooks{})
	res := engine.runDownloadHandlerWithRetry(ip)
	if res.validMeasurement || res.reason != "rate_limited" {
		t.Fatalf("result = %#v, want rate_limited failure after trying all URLs", res)
	}
	if firstHits.Load() != 1 || secondHits.Load() != 1 {
		t.Fatalf("hits = (%d, %d), want (1, 1)", firstHits.Load(), secondHits.Load())
	}
}

func TestDownloadURLRotationDisabledKeepsPrimaryURL(t *testing.T) {
	var primaryHits atomic.Int32
	var backupHits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/primary") {
			primaryHits.Add(1)
			http.Error(w, "rate limited", http.StatusTooManyRequests)
			return
		}
		backupHits.Add(1)
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	ip, port, primaryURL := probeServerEndpoint(t, server.URL, "/primary")
	_, _, backupURL := probeServerEndpoint(t, server.URL, "/backup")

	config := downloadTestConfig(primaryURL, port)
	config.URLs = []string{primaryURL, backupURL}
	config.DownloadURLRotationOn429 = false
	config.RetryMaxAttempts = 0

	engine := NewEngine(config, Hooks{})
	res := engine.runDownloadHandlerWithRetry(ip)
	if res.reason != "rate_limited" {
		t.Fatalf("result = %#v, want rate_limited", res)
	}
	if primaryHits.Load() != 1 || backupHits.Load() != 0 {
		t.Fatalf("hits = (%d, %d), want (1, 0) when rotation disabled", primaryHits.Load(), backupHits.Load())
	}
}

func TestDownloadURLRotationConcurrentWorkersRaceFree(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/primary") {
			http.Error(w, "rate limited", http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write([]byte(strings.Repeat("data", 2048)))
	}))
	defer server.Close()

	_, port, primaryURL := probeServerEndpoint(t, server.URL, "/primary")
	_, _, backupURL := probeServerEndpoint(t, server.URL, "/backup")

	config := downloadTestConfig(primaryURL, port)
	config.URLs = []string{primaryURL, backupURL}
	config.DownloadURLRotationOn429 = true
	config.DownloadRoutines = 2
	config.DownloadWarmupDuration = 0
	config.Timeout = 40 * time.Millisecond

	engine := NewEngine(config, Hooks{})
	results := engine.TestDownloadSpeed(makeProbeSetWithIPs("127.0.0.1", "127.0.0.1", "127.0.0.1"))
	if len(results) != 3 {
		t.Fatalf("results = %d, want 3", len(results))
	}
	if engine.CurrentDownloadURL() != backupURL {
		t.Fatalf("CurrentDownloadURL = %q, want %q", engine.CurrentDownloadURL(), backupURL)
	}
}

func TestDownloadURLRotationPromotesPrimaryURLToHead(t *testing.T) {
	var orderMu sync.Mutex
	requestOrder := make([]string, 0, 3)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		orderMu.Lock()
		requestOrder = append(requestOrder, r.URL.Path)
		orderMu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/three") {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte(strings.Repeat("cfst", 4096)))
			return
		}
		http.Error(w, "rate limited", http.StatusTooManyRequests)
	}))
	defer server.Close()

	_, port, urlOne := probeServerEndpoint(t, server.URL, "/one")
	_, _, urlTwo := probeServerEndpoint(t, server.URL, "/two")
	_, _, urlThree := probeServerEndpoint(t, server.URL, "/three")

	config := downloadTestConfig(urlTwo, port)
	config.URLs = []string{urlOne, urlTwo, urlThree}
	config.DownloadURLRotationOn429 = true
	config.RetryMaxAttempts = 0
	config.DownloadWarmupDuration = 0
	config.Timeout = 40 * time.Millisecond

	var mu sync.Mutex
	rotations := make([]DownloadURLRotation, 0, 2)
	engine := NewEngine(config, Hooks{
		DownloadURLRotated: func(rotation DownloadURLRotation) {
			mu.Lock()
			rotations = append(rotations, rotation)
			mu.Unlock()
		},
	})

	if got := engine.CurrentDownloadURL(); got != urlTwo {
		t.Fatalf("initial CurrentDownloadURL = %q, want promoted primary %q", got, urlTwo)
	}

	results := engine.TestDownloadSpeed(makeProbeSetWithIPs("127.0.0.1"))
	if len(results) != 1 {
		t.Fatalf("results = %d, want 1", len(results))
	}
	if got := engine.CurrentDownloadURL(); got != urlThree {
		t.Fatalf("final CurrentDownloadURL = %q, want %q", got, urlThree)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(rotations) != 2 || rotations[0].FromURL != urlTwo || rotations[0].ToURL != urlOne || rotations[1].FromURL != urlOne || rotations[1].ToURL != urlThree {
		t.Fatalf("rotations = %#v, want %s -> %s -> %s", rotations, urlTwo, urlOne, urlThree)
	}
	orderMu.Lock()
	defer orderMu.Unlock()
	if len(requestOrder) < 3 || requestOrder[0] != "/two" || requestOrder[1] != "/one" || requestOrder[2] != "/three" {
		t.Fatalf("requestOrder = %#v, want prefix [/two /one /three]", requestOrder)
	}
}

func TestDownloadURLRotationDoesNotRevisitTriedURLAcrossConcurrentWorkers(t *testing.T) {
	var hitsMu sync.Mutex
	urlOneHits := 0
	urlTwoHits := 0
	urlThreeHits := 0
	urlOneStarted := make(chan struct{})
	var urlOneOnce sync.Once
	releaseURLOne := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/one"):
			hitsMu.Lock()
			urlOneHits++
			hitsMu.Unlock()
			urlOneOnce.Do(func() { close(urlOneStarted) })
			<-releaseURLOne
			http.Error(w, "rate limited", http.StatusTooManyRequests)
		case strings.HasPrefix(r.URL.Path, "/two"):
			hitsMu.Lock()
			urlTwoHits++
			hitsMu.Unlock()
			http.Error(w, "rate limited", http.StatusTooManyRequests)
		case strings.HasPrefix(r.URL.Path, "/three"):
			hitsMu.Lock()
			urlThreeHits++
			hitsMu.Unlock()
			http.Error(w, "rate limited", http.StatusTooManyRequests)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	ip, port, urlOne := probeServerEndpoint(t, server.URL, "/one")
	_, _, urlTwo := probeServerEndpoint(t, server.URL, "/two")
	_, _, urlThree := probeServerEndpoint(t, server.URL, "/three")

	config := downloadTestConfig(urlOne, port)
	config.URLs = []string{urlOne, urlTwo, urlThree}
	config.DownloadURLRotationOn429 = true
	config.RetryMaxAttempts = 0
	config.Timeout = 200 * time.Millisecond

	engine := NewEngine(config, Hooks{})

	// Run one worker that gets stuck on /one while a second worker rotates /one -> /two -> /three -> /one (if another worker resets index).
	worker1Done := make(chan downloadResult, 1)
	go func() {
		worker1Done <- engine.runDownloadHandlerWithRetry(ip)
	}()

	<-urlOneStarted
	// Rotate index all the way through /two and /three and wrap back to /one via another concurrent worker's perspective.
	_, _, _ = engine.rotateDownloadURLOn429(urlOne, map[string]struct{}{urlOne: {}})
	_, _, _ = engine.rotateDownloadURLOn429(urlTwo, map[string]struct{}{urlOne: {}, urlTwo: {}})
	// Simulate index wrapping back to urlOne while worker 1 hasn't finished its first request yet.
	_, _, _ = engine.rotateDownloadURLOn429(urlThree, map[string]struct{}{urlTwo: {}, urlThree: {}})
	close(releaseURLOne)

	res := <-worker1Done
	if res.validMeasurement || res.reason != "rate_limited" {
		t.Fatalf("result = %#v, want rate_limited", res)
	}
	hitsMu.Lock()
	defer hitsMu.Unlock()
	if urlOneHits != 1 {
		t.Fatalf("urlOneHits = %d, want 1 (must not re-hit already-tried urlOne when index wrapped concurrently)", urlOneHits)
	}
}
