package appcore

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/notify"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
)

func TestPushDNSProvidersWritesEveryEnabledPlatform(t *testing.T) {
	var mu sync.Mutex
	cloudflareCreated := 0
	cloudflareServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			fmt.Fprint(w, `{"success":true,"result":[],"result_info":{"page":1,"total_pages":1}}`)
		case http.MethodPost:
			mu.Lock()
			cloudflareCreated++
			mu.Unlock()
			fmt.Fprint(w, `{"success":true,"result":{"id":"cf-new","type":"A","name":"edge.example.com","content":"1.1.1.1","ttl":300}}`)
		default:
			t.Errorf("unexpected cloudflare method %s", r.Method)
		}
	}))
	defer cloudflareServer.Close()

	dnsheCreated := 0
	dnsheServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("endpoint") + "." + r.URL.Query().Get("action") {
		case "subdomains.list":
			fmt.Fprint(w, `{"success":true,"subdomains":[{"id":9,"full_domain":"api.example.com"}]}`)
		case "dns_records.list":
			fmt.Fprint(w, `{"success":true,"records":[]}`)
		case "dns_records.create":
			mu.Lock()
			dnsheCreated++
			mu.Unlock()
			fmt.Fprint(w, `{"success":true,"id":40}`)
		default:
			t.Errorf("unexpected dnshe request %s", r.URL.RawQuery)
		}
	}))
	defer dnsheServer.Close()

	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: cloudflareServer.URL,
		DNSHEAPIBaseURL:      dnsheServer.URL,
		Storage:              StorageLayout{Root: t.TempDir()},
	})
	snapshot := map[string]any{
		"dns_providers": []any{
			map[string]any{"enabled": true, "id": "cf", "name": "主站", "provider": "cloudflare", "api_token": "token-1", "zone_id": "zone-1", "record_name": "edge.example.com", "record_type": "A", "ttl": 300, "top_n": 1},
			map[string]any{"enabled": true, "id": "he", "name": "备用", "provider": "dnshe", "api_key": "key-1", "api_secret": "secret-1", "record_name": "api.example.com", "record_type": "A", "ttl": 600, "top_n": 1},
		},
	}
	result := service.PushDNSProviders(context.Background(), map[string]any{
		"config":  snapshot,
		"results": []probecore.ProbeRow{{IP: "1.1.1.1", Colo: "LAX", DownloadSpeedMB: 10}},
	})
	if !result.OK || result.Code != "DNS_PUSH_COMPLETED" {
		t.Fatalf("result = %+v, want completed push", result)
	}
	if cloudflareCreated != 1 || dnsheCreated != 1 {
		t.Fatalf("created = cloudflare %d dnshe %d, want 1 and 1", cloudflareCreated, dnsheCreated)
	}
	providers := configItemMaps(mapValue(result.Data)["providers"])
	if len(providers) != 2 {
		t.Fatalf("providers = %#v, want 2 entries", providers)
	}
	for _, provider := range providers {
		if provider["status"] != notify.UploadNotificationStatusCompleted || provider["upload_count"] != 1 {
			t.Fatalf("provider report = %#v", provider)
		}
	}
	reports := DNSProviderReportsFromCommandData(result.Data)
	if len(reports) != 2 || reports[1].Provider != DNSProviderDNSHE || reports[1].Label != "备用" {
		t.Fatalf("notification reports = %#v", reports)
	}
}

func TestPushDNSProvidersKeepsGoingWhenOnePlatformIsMisconfigured(t *testing.T) {
	cloudflareServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			fmt.Fprint(w, `{"success":true,"result":[],"result_info":{"page":1,"total_pages":1}}`)
			return
		}
		fmt.Fprint(w, `{"success":true,"result":{"id":"cf-new","type":"A","name":"edge.example.com","content":"1.1.1.1","ttl":300}}`)
	}))
	defer cloudflareServer.Close()

	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: cloudflareServer.URL,
		DNSHEAPIBaseURL:      "http://127.0.0.1:1",
		Storage:              StorageLayout{Root: t.TempDir()},
	})
	snapshot := map[string]any{
		"dns_providers": []any{
			map[string]any{"enabled": true, "id": "cf", "provider": "cloudflare", "api_token": "token-1", "zone_id": "zone-1", "record_name": "edge.example.com", "record_type": "A", "ttl": 300, "top_n": 1},
			map[string]any{"enabled": true, "id": "he", "provider": "dnshe", "api_key": "key-1", "record_name": "api.example.com"},
		},
	}
	result := service.PushDNSProviders(context.Background(), map[string]any{
		"config":  snapshot,
		"results": []probecore.ProbeRow{{IP: "1.1.1.1"}},
	})
	if !result.OK || result.Code != "DNS_PUSH_PARTIAL" {
		t.Fatalf("result = %+v, want partial push", result)
	}
	providers := configItemMaps(mapValue(result.Data)["providers"])
	if len(providers) != 2 {
		t.Fatalf("providers = %#v, want 2 entries", providers)
	}
	if providers[1]["status"] != notify.UploadNotificationStatusFailed {
		t.Fatalf("misconfigured dnshe report = %#v", providers[1])
	}
}

func TestPushDNSProvidersRespectsProviderSelection(t *testing.T) {
	cloudflareServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			fmt.Fprint(w, `{"success":true,"result":[],"result_info":{"page":1,"total_pages":1}}`)
			return
		}
		fmt.Fprint(w, `{"success":true,"result":{"id":"cf-new","type":"A","name":"edge.example.com","content":"1.1.1.1","ttl":300}}`)
	}))
	defer cloudflareServer.Close()

	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: cloudflareServer.URL,
		DNSHEAPIBaseURL:      "http://127.0.0.1:1",
		Storage:              StorageLayout{Root: t.TempDir()},
	})
	snapshot := map[string]any{
		"dns_providers": []any{
			map[string]any{"enabled": true, "id": "cf", "provider": "cloudflare", "api_token": "token-1", "zone_id": "zone-1", "record_name": "edge.example.com", "record_type": "A", "ttl": 300, "top_n": 1},
			map[string]any{"enabled": true, "id": "he", "provider": "dnshe", "api_key": "key-1", "api_secret": "secret-1", "record_name": "api.example.com", "record_type": "A", "ttl": 600},
		},
	}
	result := service.PushDNSProviders(context.Background(), map[string]any{
		"config":      snapshot,
		"provider_id": "cf",
		"results":     []probecore.ProbeRow{{IP: "1.1.1.1"}},
	})
	if !result.OK || result.Code != "DNS_PUSH_COMPLETED" {
		t.Fatalf("result = %+v, want completed push", result)
	}
	providers := configItemMaps(mapValue(result.Data)["providers"])
	if len(providers) != 1 || providers[0]["id"] != "cf" {
		t.Fatalf("providers = %#v, want only the selected platform", providers)
	}

	// provider_id 指向已停用平台时，不应让所有已启用平台都被跳过。
	snapshot["dns_providers"] = []any{
		map[string]any{"enabled": true, "id": "cf", "provider": "cloudflare", "api_token": "token-1", "zone_id": "zone-1", "record_name": "edge.example.com", "record_type": "A", "ttl": 300, "top_n": 1},
		map[string]any{"enabled": false, "id": "he-off", "provider": "dnshe", "api_key": "key-1", "api_secret": "secret-1", "record_name": "api.example.com", "record_type": "A", "ttl": 600},
	}
	fallbackResult := service.PushDNSProviders(context.Background(), map[string]any{
		"config":      snapshot,
		"provider_id": "he-off",
		"results":     []probecore.ProbeRow{{IP: "1.1.1.1"}},
	})
	if !fallbackResult.OK || fallbackResult.Code != "DNS_PUSH_COMPLETED" {
		t.Fatalf("fallbackResult = %+v, want completed push", fallbackResult)
	}
	fallbackProviders := configItemMaps(mapValue(fallbackResult.Data)["providers"])
	if len(fallbackProviders) != 1 || fallbackProviders[0]["id"] != "cf" {
		t.Fatalf("fallbackProviders = %#v, want enabled platform cf", fallbackProviders)
	}
}

func TestDNSProvidersFromSnapshotFallsBackToLegacyCloudflareBlock(t *testing.T) {
	snapshot := map[string]any{
		"cloudflare": map[string]any{"api_token": "token-1", "enabled": true, "record_name": "edge.example.com", "record_type": "AAAA", "ttl": 60, "zone_id": "zone-1"},
		"upload":     map[string]any{"cloudflare": map[string]any{"top_n": 3}},
	}
	providers := DNSProvidersFromSnapshot(snapshot)
	if len(providers) != 1 {
		t.Fatalf("providers = %#v, want one legacy provider", providers)
	}
	provider := providers[0]
	if provider.Provider != DNSProviderCloudflare || !provider.Enabled || provider.RecordType != "AAAA" || provider.TTL != 60 || provider.TopN != 3 {
		t.Fatalf("legacy provider = %#v", provider)
	}
}

func TestPushDNSProvidersHalfSuccessWhenCountBelowTarget(t *testing.T) {
	var mu sync.Mutex
	cloudflareCreated := 0
	cloudflareServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			fmt.Fprint(w, `{"success":true,"result":[],"result_info":{"page":1,"total_pages":1}}`)
			return
		}
		mu.Lock()
		cloudflareCreated++
		mu.Unlock()
		fmt.Fprint(w, `{"success":true,"result":{"id":"cf-new","type":"A","name":"edge.example.com","content":"1.1.1.1","ttl":300}}`)
	}))
	defer cloudflareServer.Close()

	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: cloudflareServer.URL,
		Storage:              StorageLayout{Root: t.TempDir()},
	})
	snapshot := map[string]any{
		"probe": map[string]any{"download_success_limit": 2},
		"dns_providers": []any{
			map[string]any{
				"enabled": true, "id": "cf", "name": "主站", "provider": "cloudflare",
				"api_token": "token-1", "zone_id": "zone-1", "record_name": "edge.example.com",
				"record_type": "A", "ttl": 300, "top_n": 5,
			},
		},
	}
	result := service.PushDNSProviders(context.Background(), map[string]any{
		"config":  snapshot,
		"results": []probecore.ProbeRow{{IP: "1.1.1.1", Colo: "LAX", DownloadSpeedMB: 10}, {IP: "2.2.2.2", Colo: "NRT", DownloadSpeedMB: 12}},
	})
	if !result.OK || result.Code != "DNS_PUSH_HALF_SUCCESS" {
		t.Fatalf("result = %+v, want DNS_PUSH_HALF_SUCCESS", result)
	}
	if cloudflareCreated != 2 {
		t.Fatalf("cloudflareCreated = %d, want 2", cloudflareCreated)
	}
	data := mapValue(result.Data)
	if data["half_success"] != true {
		t.Fatalf("half_success = %#v, want true", data["half_success"])
	}
	providers := configItemMaps(data["providers"])
	if len(providers) != 1 || providers[0]["status"] != notify.UploadNotificationStatusHalfSuccess || providers[0]["upload_count"] != 2 {
		t.Fatalf("providers = %#v, want half_success with 2 uploads", providers)
	}
}

func TestPushDNSProvidersConcurrentPlatformsAndSameTargetLock(t *testing.T) {
	// 验证不同平台并发执行（两侧在 list 阶段互等对方到达后再放行），以及同目标并发推送被靶向锁串行化。
	var arrived atomic.Int32
	ready := make(chan struct{})
	signalAndWaitPeer := func() {
		if arrived.Add(1) == 2 {
			close(ready)
		}
		select {
		case <-ready:
		case <-time.After(2 * time.Second):
			t.Errorf("timed out waiting for peer platform to run concurrently")
		}
	}

	var activeSameTarget atomic.Int32
	var maxSameTarget atomic.Int32
	recordActive := func(delta int32) {
		current := activeSameTarget.Add(delta)
		for {
			prev := maxSameTarget.Load()
			if current <= prev || maxSameTarget.CompareAndSwap(prev, current) {
				break
			}
		}
	}

	cloudflareServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			if r.URL.Query().Get("name") == "edge.example.com" {
				// 来自同目标竞态检查或并发平台测试。
				signalAndWaitPeer()
			}
			recordActive(1)
			defer recordActive(-1)
			time.Sleep(15 * time.Millisecond)
			fmt.Fprint(w, `{"success":true,"result":[],"result_info":{"page":1,"total_pages":1}}`)
		case http.MethodPost:
			fmt.Fprint(w, `{"success":true,"result":{"id":"cf-new","type":"A","name":"edge.example.com","content":"1.1.1.1","ttl":300}}`)
		default:
			t.Errorf("unexpected cloudflare method %s", r.Method)
		}
	}))
	defer cloudflareServer.Close()

	dnsheServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("endpoint") + "." + r.URL.Query().Get("action") {
		case "subdomains.list":
			signalAndWaitPeer()
			fmt.Fprint(w, `{"success":true,"subdomains":[{"id":9,"full_domain":"api.example.com"}]}`)
		case "dns_records.list":
			fmt.Fprint(w, `{"success":true,"records":[]}`)
		case "dns_records.create":
			fmt.Fprint(w, `{"success":true,"id":40}`)
		default:
			t.Errorf("unexpected dnshe request %s", r.URL.RawQuery)
		}
	}))
	defer dnsheServer.Close()

	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: cloudflareServer.URL,
		DNSHEAPIBaseURL:      dnsheServer.URL,
		Storage:              StorageLayout{Root: t.TempDir()},
	})
	snapshot := map[string]any{
		"dns_providers": []any{
			map[string]any{"enabled": true, "id": "cf", "provider": "cloudflare", "api_token": "token-1", "zone_id": "zone-1", "record_name": "edge.example.com", "record_type": "A", "ttl": 300, "top_n": 1},
			map[string]any{"enabled": true, "id": "he", "provider": "dnshe", "api_key": "key-1", "api_secret": "secret-1", "record_name": "api.example.com", "record_type": "A", "ttl": 600, "top_n": 1},
		},
	}
	res := service.PushDNSProviders(context.Background(), map[string]any{
		"config":  snapshot,
		"results": []probecore.ProbeRow{{IP: "1.1.1.1", Colo: "LAX", DownloadSpeedMB: 10}},
	})
	if !res.OK || res.Code != "DNS_PUSH_COMPLETED" {
		t.Fatalf("concurrent platform result = %+v", res)
	}

	// 同目标互斥锁测试：并发调用两次同目标 Cloudflare 推送，服务端最大并发必须为 1。
	sameTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		recordActive(1)
		defer recordActive(-1)
		time.Sleep(15 * time.Millisecond)
		if r.Method == http.MethodGet {
			fmt.Fprint(w, `{"success":true,"result":[],"result_info":{"page":1,"total_pages":1}}`)
			return
		}
		fmt.Fprint(w, `{"success":true,"result":{"id":"cf-new","type":"A","name":"lock.example.com","content":"1.1.1.1","ttl":300}}`)
	}))
	defer sameTarget.Close()

	lockService := NewService(ServiceOptions{
		CloudflareAPIBaseURL: sameTarget.URL,
		Storage:              StorageLayout{Root: t.TempDir()},
	})
	maxSameTarget.Store(0)
	lockSnapshot := map[string]any{
		"dns_providers": []any{
			map[string]any{"enabled": true, "id": "cf", "provider": "cloudflare", "api_token": "token-1", "zone_id": "zone-1", "record_name": "lock.example.com", "record_type": "A", "ttl": 300, "top_n": 1},
		},
	}
	var wg sync.WaitGroup
	wg.Add(2)
	for range 2 {
		go func() {
			defer wg.Done()
			r := lockService.PushDNSProviders(context.Background(), map[string]any{
				"config":  lockSnapshot,
				"results": []probecore.ProbeRow{{IP: "1.1.1.1", DownloadSpeedMB: 10}},
			})
			if !r.OK {
				t.Errorf("locked push failed: %+v", r)
			}
		}()
	}
	wg.Wait()
	if got := maxSameTarget.Load(); got != 1 {
		t.Fatalf("max concurrent same-target requests = %d, want 1", got)
	}
}

func TestPushDNSProvidersRoutesDNSHETargetAcrossSubdomains(t *testing.T) {
	var mu sync.Mutex
	createdSubdomains := make(map[float64]bool)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("endpoint") + "." + r.URL.Query().Get("action") {
		case "subdomains.list":
			fmt.Fprint(w, `{"success":true,"subdomains":[{"id":9,"full_domain":"api.example.com"},{"id":10,"full_domain":"hk.example.com"}]}`)
		case "dns_records.list":
			fmt.Fprint(w, `{"success":true,"records":[]}`)
		case "dns_records.create":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode create body: %v", err)
			}
			id, _ := body["subdomain_id"].(float64)
			mu.Lock()
			createdSubdomains[id] = true
			mu.Unlock()
			fmt.Fprint(w, `{"success":true,"id":40}`)
		default:
			t.Errorf("unexpected dnshe request %s", r.URL.RawQuery)
		}
	}))
	defer server.Close()

	service := NewService(ServiceOptions{
		DNSHEAPIBaseURL: server.URL,
		Storage:         StorageLayout{Root: t.TempDir()},
	})
	snapshot := map[string]any{
		"dns_providers": []any{
			map[string]any{
				"enabled": true, "id": "he", "provider": "dnshe", "api_key": "key-1", "api_secret": "secret-1",
				"subdomain": "api.example.com", "record_type": "A", "ttl": 600, "top_n": 1,
				"routing_enabled": true,
				"routing_rules": []any{
					map[string]any{"enabled": true, "name": "hk", "record_name": "hk.example.com", "record_type": "A", "top_n": 1},
				},
			},
		},
	}
	result := service.PushDNSProviders(context.Background(), map[string]any{
		"config":  snapshot,
		"results": []probecore.ProbeRow{{IP: "1.1.1.1", Colo: "HKG", DownloadSpeedMB: 10}},
	})
	if !result.OK || result.Code != "DNS_PUSH_COMPLETED" {
		t.Fatalf("routing push result = %+v", result)
	}
	mu.Lock()
	created := createdSubdomains[10]
	mu.Unlock()
	if !created {
		t.Fatalf("created subdomain ids = %v, want routing target subdomain 10", createdSubdomains)
	}
}
