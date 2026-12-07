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
