package appcore

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/scheduler"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/cloudflarecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/task"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

type fakeCloudflareZoneServer struct {
	mu      sync.Mutex
	records []cloudflarecore.Record
	deleted []string
	created []cloudflarecore.Record
	server  *httptest.Server
}

func newFakeCloudflareZoneServer(t *testing.T, initial []cloudflarecore.Record) *fakeCloudflareZoneServer {
	t.Helper()
	fake := &fakeCloudflareZoneServer{
		records: append([]cloudflarecore.Record(nil), initial...),
	}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fake.mu.Lock()
		defer fake.mu.Unlock()

		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/dns_records"):
			nameFilter := strings.TrimSpace(r.URL.Query().Get("name"))
			typeFilter := strings.TrimSpace(r.URL.Query().Get("type"))
			out := make([]cloudflarecore.Record, 0, len(fake.records))
			for _, rec := range fake.records {
				if nameFilter != "" && !strings.EqualFold(rec.Name, nameFilter) {
					continue
				}
				if typeFilter != "" && !strings.EqualFold(rec.Type, typeFilter) {
					continue
				}
				out = append(out, rec)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success":     true,
				"result":      out,
				"result_info": map[string]any{"page": 1, "total_pages": 1},
			})
		case r.Method == http.MethodDelete:
			parts := strings.Split(strings.TrimSuffix(r.URL.Path, "/"), "/")
			recID := parts[len(parts)-1]
			fake.deleted = append(fake.deleted, recID)
			next := fake.records[:0]
			for _, rec := range fake.records {
				if rec.ID != recID {
					next = append(next, rec)
				}
			}
			fake.records = next
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"id": recID}})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/dns_records"):
			var req cloudflarecore.Record
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			req.ID = "created-" + req.Content
			fake.created = append(fake.created, req)
			fake.records = append(fake.records, req)
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": req})
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func canaryTestSnapshot(providerID string, allowCNAME bool) map[string]any {
	snapshot := probecore.DefaultConfigSnapshot(probecore.DesktopConfigSnapshotOptions())
	snapshot["dns_providers"] = []map[string]any{
		{
			"id":              providerID,
			"name":            "主域名 CF",
			"provider":        "cloudflare",
			"enabled":         true,
			"api_token":       "cf-test-token",
			"zone_id":         "zone-1",
			"record_name":     "edge.example.com",
			"record_type":     "ALL",
			"allow_cname":     allowCNAME,
			"top_n":           2,
			"ttl":             300,
			"routing_enabled": true,
			"routing_rules": []map[string]any{
				{
					"enabled":       true,
					"name":          "JP",
					"record_name":   "jp.example.com",
					"record_type":   "A",
					"filter_mode":   "allow",
					"filter_tokens": "NRT",
					"top_n":         1,
				},
			},
		},
	}
	snapshot["canary_ops"] = map[string]any{
		"enabled":                  true,
		"provider_ids":             []string{providerID},
		"level1_interval_minutes":  5,
		"level1_fail_threshold":    3,
		"level2_interval_minutes":  60,
		"level2_min_download_mb_s": 5.0,
		"level3_interval_minutes":  0,
		"min_keep_ips":             2,
		"cooldown_minutes":         30,
		"auto_dns_push":            true,
		"auto_github_export":       false,
		"skip_if_active":           true,
	}
	snapshot["sources"] = []map[string]any{
		{"content": "198.51.100.10\n198.51.100.20", "enabled": true, "ip_limit": 10, "ip_mode": "traverse", "kind": "inline", "name": "src"},
	}
	return snapshot
}

func TestCanaryLevel1DebounceAndPruneWithoutWakeup(t *testing.T) {
	fakeCF := newFakeCloudflareZoneServer(t, []cloudflarecore.Record{
		{ID: "r1", Name: "edge.example.com", Type: "A", Content: "1.1.1.1", TTL: 300},
		{ID: "r2", Name: "edge.example.com", Type: "A", Content: "1.1.1.2", TTL: 300},
		{ID: "r3", Name: "edge.example.com", Type: "AAAA", Content: "2001:db8::1", TTL: 300},
	})

	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	rejectedIPs := map[string]bool{"1.1.1.1": true}
	level3Called := false

	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: fakeCF.server.URL,
		Clock:                func() time.Time { return now },
		Storage:              StorageLayout{Root: t.TempDir()},
		CanaryHooks: CanaryOpsHooks{
			RunLevel1Trace: func(context.Context, map[string]any, []string) (map[string]bool, error) {
				return rejectedIPs, nil
			},
		},
		ProbeHooks: ProbeExecutionHooks{
			RunTCP: func(*task.Engine) (utils.PingDelaySet, error) {
				level3Called = true
				return nil, nil
			},
		},
	})
	snapshot := canaryTestSnapshot("cf-1", false)
	// 本用例只测主域名的防抖与剔除，关闭分流规则避免空分流目标触发补货。
	snapshot["dns_providers"].([]map[string]any)[0]["routing_enabled"] = false
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}

	// 第 1 次和第 2 次失败：仅累计防抖计数，不剔除记录。
	for attempt := 1; attempt <= 2; attempt++ {
		now = now.Add(5 * time.Minute)
		res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel1})
		if !res.OK {
			t.Fatalf("attempt %d failed: %#v", attempt, res)
		}
		st := res.Data.(SchedulerStatus)
		if st.LastPrunedCount != 0 || st.Level1FailCounts["1.1.1.1"] != attempt {
			t.Fatalf("attempt %d status = %#v", attempt, st)
		}
	}

	// 中间出现一次健康：防抖计数归零。
	rejectedIPs = map[string]bool{}
	now = now.Add(5 * time.Minute)
	res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel1})
	st := res.Data.(SchedulerStatus)
	if st.Level1FailCounts["1.1.1.1"] != 0 || len(fakeCF.deleted) != 0 {
		t.Fatalf("expected reset after healthy check, got %#v deleted=%v", st, fakeCF.deleted)
	}

	// 重新连续 3 次 403/1034：第 3 次触发剔除；剩余 2 条 >= min_keep_ips(2)，不唤醒 3 级。
	rejectedIPs = map[string]bool{"1.1.1.1": true}
	for attempt := 1; attempt <= 3; attempt++ {
		now = now.Add(5 * time.Minute)
		res = service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel1})
		st = res.Data.(SchedulerStatus)
	}
	if st.LastPrunedCount != 1 || len(fakeCF.deleted) != 1 || fakeCF.deleted[0] != "r1" {
		t.Fatalf("expected r1 deleted on 3rd failure, status=%#v deleted=%v", st, fakeCF.deleted)
	}
	if st.LastWakeupTriggered || level3Called {
		t.Fatalf("should not wake level 3 when remaining IPs (2) >= min_keep_ips (2)")
	}
}

func TestCanaryLevel2PrunesSlowIPWakesLevel3AndRespectsCooldown(t *testing.T) {
	fakeCF := newFakeCloudflareZoneServer(t, []cloudflarecore.Record{
		{ID: "r1", Name: "edge.example.com", Type: "A", Content: "1.1.1.1", TTL: 300},
		{ID: "r2", Name: "edge.example.com", Type: "A", Content: "1.1.1.2", TTL: 300},
	})

	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	level3Calls := 0
	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: fakeCF.server.URL,
		Clock:                func() time.Time { return now },
		Storage:              StorageLayout{Root: t.TempDir()},
		CanaryHooks: CanaryOpsHooks{
			RunLevel2Probe: func(_ context.Context, _ map[string]any, _ []string, minSpeed float64) (map[string]bool, map[string]bool, error) {
				if minSpeed != 5.0 {
					t.Fatalf("minSpeed = %v, want 5.0", minSpeed)
				}
				// 仅 1.1.1.1 达标，1.1.1.2 被淘汰 -> 剩余 1 < min_keep_ips(2)
				return map[string]bool{"1.1.1.1": true}, map[string]bool{}, nil
			},
		},
		ProbeHooks: ProbeExecutionHooks{
			RunTCP: func(*task.Engine) (utils.PingDelaySet, error) {
				level3Calls++
				return append(schedulerPing("198.51.100.10", 20*1024*1024), schedulerPing("198.51.100.20", 15*1024*1024)...), nil
			},
			RunTrace: func(_ *task.Engine, input utils.PingDelaySet) utils.PingDelaySet {
				for i := range input {
					input[i].Colo = "NRT"
				}
				return input
			},
			RunDownload: func(_ *task.Engine, input utils.PingDelaySet) utils.DownloadSpeedSet {
				return utils.DownloadSpeedSet(input)
			},
		},
	})
	snapshot := canaryTestSnapshot("cf-1", false)
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}

	// 2 级测速剔除 r2 后剩余 1 条 < 2，自动唤醒 3 级补货并进入 30 分钟冷却期。
	res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel2})
	if !res.OK {
		t.Fatalf("level2 failed: %#v", res)
	}
	st := res.Data.(SchedulerStatus)
	if !st.LastWakeupTriggered || level3Calls != 1 || st.CooldownUntil == "" {
		t.Fatalf("expected level3 wakeup and cooldown, status=%#v calls=%d", st, level3Calls)
	}
	if len(fakeCF.created) == 0 {
		t.Fatalf("expected level3 DNS replenishment writes")
	}

	// 冷却期内再次触发 2 级且仍低于阈值：应跳过自动唤醒 3 级。
	now = now.Add(10 * time.Minute)
	fakeCF.mu.Lock()
	fakeCF.records = []cloudflarecore.Record{{ID: "r-only", Name: "edge.example.com", Type: "A", Content: "1.1.1.1", TTL: 300}}
	fakeCF.mu.Unlock()
	res2 := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel2})
	st2 := res2.Data.(SchedulerStatus)
	if st2.LastWakeupTriggered || level3Calls != 1 {
		t.Fatalf("cooldown should prevent level3 wakeup: status=%#v calls=%d", st2, level3Calls)
	}
	if !strings.Contains(st2.LastMessage, "冷却期") {
		t.Fatalf("message = %q, want cooldown notice", st2.LastMessage)
	}
}

func TestCanaryAllowCNAMEBoundaryProtection(t *testing.T) {
	initial := []cloudflarecore.Record{
		{ID: "cname-1", Name: "edge.example.com", Type: "CNAME", Content: "origin.example.net", TTL: 300},
	}

	t.Run("skips CNAME when allow_cname is false", func(t *testing.T) {
		fakeCF := newFakeCloudflareZoneServer(t, initial)
		level3Called := false
		service := NewService(ServiceOptions{
			CloudflareAPIBaseURL: fakeCF.server.URL,
			Storage:              StorageLayout{Root: t.TempDir()},
			ProbeHooks: ProbeExecutionHooks{
				RunTCP: func(*task.Engine) (utils.PingDelaySet, error) {
					level3Called = true
					return nil, nil
				},
			},
		})
		snapshot := canaryTestSnapshot("cf-1", false)
		snapshot["dns_providers"].([]map[string]any)[0]["routing_enabled"] = false
		if _, err := service.SaveConfig(snapshot); err != nil {
			t.Fatal(err)
		}
		res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel1})
		st := res.Data.(SchedulerStatus)
		if st.LastWakeupTriggered || level3Called || len(fakeCF.deleted) != 0 {
			t.Fatalf("CNAME must not be touched when allow_cname=false: status=%#v deleted=%v", st, fakeCF.deleted)
		}
	})

	t.Run("treats CNAME as 0 A/AAAA and triggers level3 replacement when allow_cname is true", func(t *testing.T) {
		fakeCF := newFakeCloudflareZoneServer(t, initial)
		level3Called := false
		service := NewService(ServiceOptions{
			CloudflareAPIBaseURL: fakeCF.server.URL,
			Storage:              StorageLayout{Root: t.TempDir()},
			ProbeHooks: ProbeExecutionHooks{
				RunTCP: func(*task.Engine) (utils.PingDelaySet, error) {
					level3Called = true
					return schedulerPing("198.51.100.10", 20*1024*1024), nil
				},
				RunTrace: func(_ *task.Engine, input utils.PingDelaySet) utils.PingDelaySet {
					input[0].Colo = "NRT"
					return input
				},
				RunDownload: func(_ *task.Engine, input utils.PingDelaySet) utils.DownloadSpeedSet {
					return utils.DownloadSpeedSet(input)
				},
			},
		})
		snapshot := canaryTestSnapshot("cf-1", true)
		if _, err := service.SaveConfig(snapshot); err != nil {
			t.Fatal(err)
		}
		res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel1})
		st := res.Data.(SchedulerStatus)
		if !st.LastWakeupTriggered || !level3Called {
			t.Fatalf("expected allow_cname=true to trigger level3 wakeup: status=%#v", st)
		}
		if len(fakeCF.deleted) != 1 || fakeCF.deleted[0] != "cname-1" || len(fakeCF.created) == 0 {
			t.Fatalf("expected CNAME deleted and replaced: deleted=%v created=%v", fakeCF.deleted, fakeCF.created)
		}
	})
}

func TestCanaryLevel3NoQualifiedResultsForcesCooldownAndSendsAlert(t *testing.T) {
	fakeCF := newFakeCloudflareZoneServer(t, nil)
	var alertPayloads []map[string]any
	webhookServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		alertPayloads = append(alertPayloads, body)
		w.WriteHeader(http.StatusOK)
	}))
	defer webhookServer.Close()

	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: fakeCF.server.URL,
		Clock:                func() time.Time { return now },
		HTTPClient:           webhookServer.Client(),
		Storage:              StorageLayout{Root: t.TempDir()},
		ProbeHooks: ProbeExecutionHooks{
			RunTCP: func(*task.Engine) (utils.PingDelaySet, error) {
				return utils.PingDelaySet{}, nil
			},
		},
	})
	snapshot := canaryTestSnapshot("cf-1", false)
	mapValue(snapshot["canary_ops"])["cooldown_minutes"] = 0 // 即使配置为 0 也应强制冷却
	mapValue(mapValue(snapshot["notifications"])["webhook"])["enabled"] = true
	mapValue(mapValue(snapshot["notifications"])["webhook"])["urls"] = []string{webhookServer.URL}
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}

	res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel1})
	st := res.Data.(SchedulerStatus)
	if st.CooldownUntil == "" || st.LastAlertAt == "" || !strings.Contains(st.LastAlertMessage, "强制进入") {
		t.Fatalf("expected forced cooldown and alert state, got %#v", st)
	}
	foundFailureAlert := false
	for _, payload := range alertPayloads {
		if payload["event"] == "task_failure" {
			foundFailureAlert = true
		}
	}
	if !foundFailureAlert {
		t.Fatalf("expected task_failure webhook alert, got %#v", alertPayloads)
	}
}
