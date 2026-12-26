package appcore

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/notify"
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

func TestCanaryLevel3FilteredEmptyResultsForcesCooldownAndSendsAlert(t *testing.T) {
	fakeCF := newFakeCloudflareZoneServer(t, nil)
	var alertMu sync.Mutex
	var alertPayloads []map[string]any
	webhookServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		alertMu.Lock()
		alertPayloads = append(alertPayloads, body)
		alertMu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer webhookServer.Close()

	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: fakeCF.server.URL,
		Clock:                func() time.Time { return now },
		HTTPClient:           webhookServer.Client(),
		Storage:              StorageLayout{Root: t.TempDir()},
		ProbeHooks: ProbeExecutionHooks{
			RunTCP: func(*task.Engine) (utils.PingDelaySet, error) {
				return schedulerPing("198.51.100.10", 20*1024*1024), nil
			},
			RunTrace: func(_ *task.Engine, input utils.PingDelaySet) utils.PingDelaySet {
				input[0].Colo = "LAX"
				return input
			},
			RunDownload: func(_ *task.Engine, input utils.PingDelaySet) utils.DownloadSpeedSet {
				return utils.DownloadSpeedSet(input)
			},
		},
	})
	snapshot := canaryTestSnapshot("cf-1", false)
	mapValue(snapshot["canary_ops"])["cooldown_minutes"] = 0
	providers := snapshot["dns_providers"].([]map[string]any)
	// 主域名只允许 IPv6（AAAA），分流规则仅匹配 NRT，而本次探测只产出 LAX 的 IPv4 结果，从而过滤后无可用 IP。
	providers[0]["record_type"] = "AAAA"
	mapValue(mapValue(snapshot["notifications"])["webhook"])["enabled"] = true
	mapValue(mapValue(snapshot["notifications"])["webhook"])["urls"] = []string{webhookServer.URL}
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}

	res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel1})
	st := res.Data.(SchedulerStatus)
	if st.CooldownUntil == "" || st.LastAlertAt == "" || !strings.Contains(st.LastAlertMessage, "过滤后无可用 IP") {
		t.Fatalf("expected forced cooldown and filtered-empty alert, got %#v", st)
	}
	foundFailureAlert := false
	alertMu.Lock()
	for _, payload := range alertPayloads {
		if payload["event"] == "task_failure" {
			foundFailureAlert = true
		}
	}
	alertMu.Unlock()
	if !foundFailureAlert {
		t.Fatalf("expected task_failure webhook alert, got %#v", alertPayloads)
	}
}

func TestCanaryPeakHoursDisableLevel3ReplenishmentAndScheduledMode(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 6, 20, 0, 0, 0, loc)
	fakeCF := newFakeCloudflareZoneServer(t, nil)
	level3Calls := 0

	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: fakeCF.server.URL,
		Clock:                func() time.Time { return now },
		Storage:              StorageLayout{Root: t.TempDir()},
		ProbeHooks: ProbeExecutionHooks{
			RunTCP: func(*task.Engine) (utils.PingDelaySet, error) {
				level3Calls++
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
	snapshot := canaryTestSnapshot("cf-1", false)
	mapValue(snapshot["canary_ops"])["disable_level3_during_peak_hours"] = true
	mapValue(snapshot["canary_ops"])["level3_interval_minutes"] = 15
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}

	cfg := service.CanaryOpsConfig(snapshot)
	if !scheduler.IsCanaryPeakHours(time.Date(2026, 12, 6, 19, 30, 0, 0, loc)) {
		t.Fatal("expected 19:30 to be inside peak window")
	}
	if !scheduler.IsCanaryPeakHours(time.Date(2026, 12, 7, 0, 59, 0, 0, loc)) {
		t.Fatal("expected 00:59 to be inside peak window")
	}
	if scheduler.IsCanaryPeakHours(time.Date(2026, 12, 6, 19, 29, 0, 0, loc)) {
		t.Fatal("expected 19:29 to be outside peak window")
	}
	if scheduler.IsCanaryPeakHours(time.Date(2026, 12, 7, 1, 0, 0, 0, loc)) {
		t.Fatal("expected 01:00 to be outside peak window")
	}

	plan := scheduler.ComputeCanarySchedule(now, SchedulerStatus{}, cfg)
	wantPeakEnd := time.Date(2026, 12, 7, 1, 0, 0, 0, loc)
	if !plan.Level3NextRunAt.Equal(wantPeakEnd) {
		t.Fatalf("Level3NextRunAt = %v, want %v", plan.Level3NextRunAt, wantPeakEnd)
	}

	// 高峰期内：1 级巡检发现有效 IP 不足但跳过 3 级补货。
	l1Res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel1})
	l1Status := l1Res.Data.(SchedulerStatus)
	if l1Status.LastWakeupTriggered || level3Calls != 0 || !strings.Contains(l1Status.LastMessage, "高峰期") {
		t.Fatalf("expected level1 wakeup skipped in peak hours, calls=%d status=%#v", level3Calls, l1Status)
	}

	// 高峰期内：3 级定时模式（Level="" 且已到期）应跳过，手动点击（Level="level3"）应立即执行。
	if _, err := service.UpdateSchedulerStatus(func(st *SchedulerStatus) error {
		st.Level3NextRunAt = now.Format(time.RFC3339)
		st.NextRunAt = now.Format(time.RFC3339)
		st.NextRunLevel = scheduler.CanaryLevel3
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	l3Res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{})
	if l3Res.Code != "SCHEDULER_RUN_SKIPPED" || level3Calls != 0 {
		t.Fatalf("expected scheduled level3 skipped in peak hours, calls=%d res=%#v", level3Calls, l3Res)
	}
	l3Manual := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel3})
	manualStatus := l3Manual.Data.(SchedulerStatus)
	if !l3Manual.OK || l3Manual.Code != "SCHEDULER_RUN_COMPLETED" || level3Calls != 1 || manualStatus.LastDNSStatus != "half_success" {
		t.Fatalf("expected manual level3 to bypass peak hours, calls=%d res=%#v", level3Calls, l3Manual)
	}

	// 过了次日 01:00 后定时 3 级恢复执行，且 1 条 IP < min_keep_ips(2) 仍正常推送并标记 half_success。
	now = wantPeakEnd
	l3After := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{})
	afterStatus := l3After.Data.(SchedulerStatus)
	if level3Calls != 2 || afterStatus.LastDNSStatus != "half_success" {
		t.Fatalf("expected scheduled level3 to execute at 01:00 with half_success, calls=%d status=%#v", level3Calls, afterStatus)
	}
}

func TestCanaryInspectionConcurrencyLockWithPausedAndManualProbe(t *testing.T) {
	fakeCF := newFakeCloudflareZoneServer(t, []cloudflarecore.Record{
		{ID: "r1", Name: "edge.example.com", Type: "A", Content: "1.1.1.1", TTL: 300},
		{ID: "r2", Name: "edge.example.com", Type: "A", Content: "1.1.1.2", TTL: 300},
	})

	inLevel1 := make(chan struct{})
	releaseLevel1 := make(chan struct{})
	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: fakeCF.server.URL,
		Storage:              StorageLayout{Root: t.TempDir()},
		CanaryHooks: CanaryOpsHooks{
			RunLevel1Trace: func(context.Context, map[string]any, []string) (map[string]bool, error) {
				close(inLevel1)
				<-releaseLevel1
				return map[string]bool{}, nil
			},
		},
	})
	snapshot := canaryTestSnapshot("cf-1", false)
	snapshot["dns_providers"].([]map[string]any)[0]["routing_enabled"] = false
	mapValue(snapshot["canary_ops"])["skip_if_active"] = false
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}

	// 场景 1：1 级巡检持锁期间，StartProbe 立即拒绝并返回 PROBE_ALREADY_RUNNING，runtimeCleanupBusy 为 true。
	done := make(chan CommandResult, 1)
	go func() {
		done <- service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel1, TaskID: "canary-lock-test"})
	}()
	select {
	case <-inLevel1:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for level1 trace hook")
	}
	if !service.hasActiveProbeRuntime() || !service.runtimeCleanupBusy() {
		close(releaseLevel1)
		t.Fatal("expected hasActiveProbeRuntime and runtimeCleanupBusy to be true during canary inspection")
	}
	manualRes := service.StartProbe(contracts.ProbePayload{})
	if manualRes.OK || manualRes.Code != "PROBE_ALREADY_RUNNING" {
		close(releaseLevel1)
		t.Fatalf("expected PROBE_ALREADY_RUNNING while canary inspection holds lock, got %#v", manualRes)
	}
	close(releaseLevel1)
	if res := <-done; !res.OK {
		t.Fatalf("level1 run failed: %#v", res)
	}

	// 场景 2：手动任务暂停且持有 probeMu 时，即便 skip_if_active=false，1 级也应立即跳过而非死锁等待。
	if _, ok, _ := service.runtime.Start("manual-paused"); !ok {
		t.Fatal("failed to start manual runtime task")
	}
	defer service.runtime.Clear("manual-paused")
	if tr := service.runtime.Pause("manual-paused"); tr.Unavailable || tr.Terminal {
		t.Fatalf("failed to pause manual runtime task: %#v", tr)
	}
	service.probeMu.Lock()
	defer service.probeMu.Unlock()

	start := time.Now()
	skipRes := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel1, TaskID: "canary-paused-skip"})
	if time.Since(start) > 2*time.Second {
		t.Fatalf("canary level1 blocked too long (%v) on paused manual probe", time.Since(start))
	}
	if !skipRes.OK || skipRes.Code != "SCHEDULER_RUN_SKIPPED" {
		t.Fatalf("expected SCHEDULER_RUN_SKIPPED when manual probe is paused, got %#v", skipRes)
	}
}

func TestCanaryLevel2TimeoutAndDeleteIndependentContext(t *testing.T) {
	fakeCF := newFakeCloudflareZoneServer(t, []cloudflarecore.Record{
		{ID: "r1", Name: "edge.example.com", Type: "A", Content: "1.1.1.1", TTL: 300},
		{ID: "r2", Name: "edge.example.com", Type: "A", Content: "1.1.1.2", TTL: 300},
	})
	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: fakeCF.server.URL,
		Storage:              StorageLayout{Root: t.TempDir()},
		CanaryHooks: CanaryOpsHooks{
			RunLevel2Probe: func(probeCtx context.Context, _ map[string]any, _ []string, _ float64) (map[string]bool, map[string]bool, error) {
				deadline, ok := probeCtx.Deadline()
				if !ok || time.Until(deadline) < 2*time.Minute+30*time.Second {
					return nil, nil, errors.New("unexpected short level2 deadline")
				}
				return map[string]bool{"1.1.1.1": true}, map[string]bool{}, nil
			},
		},
	})
	snapshot := canaryTestSnapshot("cf-1", false)
	snapshot["dns_providers"].([]map[string]any)[0]["routing_enabled"] = false
	mapValue(snapshot["canary_ops"])["min_keep_ips"] = 1
	mapValue(mapValue(snapshot["probe"])["concurrency"])["stage3"] = 1
	mapValue(snapshot["probe"])["download_time_seconds"] = 20
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}

	if got := service.canaryLevel2Timeout(snapshot, 1); got != 3*time.Minute {
		t.Fatalf("canaryLevel2Timeout(1) = %v, want 3m", got)
	}
	if got := service.canaryLevel2Timeout(snapshot, 20); got <= 3*time.Minute {
		t.Fatalf("canaryLevel2Timeout(20) = %v, want > 3m", got)
	}
	if got := service.canaryLevel2Timeout(snapshot, 500); got != 15*time.Minute {
		t.Fatalf("canaryLevel2Timeout(500) = %v, want 15m", got)
	}

	res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel2})
	if !res.OK {
		t.Fatalf("level2 failed: %#v", res)
	}
	if len(fakeCF.deleted) != 1 || fakeCF.deleted[0] != "r2" {
		t.Fatalf("expected r2 deleted, got %v", fakeCF.deleted)
	}
}

func TestCanaryIncompleteDoesNotOverwriteLowerTierLastRunAt(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	initialL1 := time.Date(2026, 12, 6, 18, 0, 0, 0, loc)
	initialL2 := time.Date(2026, 12, 6, 18, 10, 0, 0, loc)
	now := time.Date(2026, 12, 6, 20, 0, 0, 0, loc)
	fakeCF := newFakeCloudflareZoneServer(t, []cloudflarecore.Record{
		{ID: "r1", Name: "edge.example.com", Type: "A", Content: "1.1.1.1", TTL: 300},
	})
	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: fakeCF.server.URL,
		Clock:                func() time.Time { return now },
		Storage:              StorageLayout{Root: t.TempDir()},
		CanaryHooks: CanaryOpsHooks{
			RunLevel2Probe: func(context.Context, map[string]any, []string, float64) (map[string]bool, map[string]bool, error) {
				return nil, nil, errors.New("synthetic level2 failure")
			},
		},
		ProbeHooks: ProbeExecutionHooks{
			RunTCP: func(*task.Engine) (utils.PingDelaySet, error) {
				return nil, errors.New("synthetic level3 failure")
			},
		},
	})
	snapshot := canaryTestSnapshot("cf-1", false)
	snapshot["dns_providers"].([]map[string]any)[0]["routing_enabled"] = false
	mapValue(snapshot["canary_ops"])["disable_level3_during_peak_hours"] = true
	mapValue(snapshot["canary_ops"])["level3_interval_minutes"] = 30
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	if err := service.SaveSchedulerStatus(SchedulerStatus{
		Enabled:         true,
		Level1LastRunAt: initialL1.Format(time.RFC3339),
		Level2LastRunAt: initialL2.Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}

	// 3 级高峰期跳过：不得覆盖 1·2 级 LastRunAt。
	l3Skip := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel3})
	st := l3Skip.Data.(SchedulerStatus)
	if st.Level1LastRunAt != initialL1.Format(time.RFC3339) || st.Level2LastRunAt != initialL2.Format(time.RFC3339) {
		t.Fatalf("peak skip overwrote lower-tier LastRunAt: %#v", st)
	}

	// 3 级探测失败：不得覆盖 1·2 级 LastRunAt。
	now = time.Date(2026, 12, 7, 2, 0, 0, 0, loc)
	l3Fail := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel3})
	st = l3Fail.Data.(SchedulerStatus)
	if st.Level1LastRunAt != initialL1.Format(time.RFC3339) || st.Level2LastRunAt != initialL2.Format(time.RFC3339) {
		t.Fatalf("level3 failure overwrote lower-tier LastRunAt: %#v", st)
	}

	// 2 级测速失败：不得覆盖 1 级 LastRunAt，仅刷新 2 级自身。
	now = now.Add(5 * time.Minute)
	l2Fail := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel2})
	st = l2Fail.Data.(SchedulerStatus)
	if st.Level1LastRunAt != initialL1.Format(time.RFC3339) || st.Level2LastRunAt != now.Format(time.RFC3339) {
		t.Fatalf("level2 failure touched wrong LastRunAt: %#v", st)
	}
}

func TestCanaryLevel3NoUsableIPsReasonMatrix(t *testing.T) {
	selWithRows := notify.UploadSelectionResult{
		FilteredRows: []probecore.ProbeRow{{}},
		GitHubRows:   []probecore.ProbeRow{{}},
	}
	// 有 DNS 目标且被跳过，即使 GitHub 成功也必须强制冷却告警。
	reason := canaryLevel3NoUsableIPsReason(3, selWithRows, SchedulerStatus{
		LastDNSStatus:    "skipped",
		LastGitHubStatus: "completed",
		DNSProviders:     []contracts.UploadProviderResult{{ID: "cf-1"}},
	}, true, true, true, 30)
	if reason == "" || !strings.Contains(reason, "按平台过滤后无可用 IP") {
		t.Fatalf("expected cooldown reason when DNS skipped despite GitHub completed, got %q", reason)
	}
	// 有 DNS 目标且推送失败，即使 GitHub 成功也必须强制冷却告警。
	reason = canaryLevel3NoUsableIPsReason(3, selWithRows, SchedulerStatus{
		LastDNSStatus:    "failed",
		LastGitHubStatus: "completed",
		DNSProviders:     []contracts.UploadProviderResult{{ID: "cf-1"}},
	}, true, true, true, 30)
	if reason == "" || !strings.Contains(reason, "DNS 推送失败") {
		t.Fatalf("expected cooldown reason when DNS failed, got %q", reason)
	}
	// 无 DNS 目标且 auto_github_export=true 但 GitHub 未配置（githubEnabled=false），不应误判为无可用 IP。
	reason = canaryLevel3NoUsableIPsReason(3, notify.UploadSelectionResult{
		FilteredRows: []probecore.ProbeRow{{}},
	}, SchedulerStatus{
		LastDNSStatus:    "skipped",
		LastGitHubStatus: "skipped",
	}, false, true, false, 30)
	if reason != "" {
		t.Fatalf("unexpected cooldown reason when GitHub provider is disabled: %q", reason)
	}
}

func TestCanaryInspectionDNSReadFailureReported(t *testing.T) {
	failingCF := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"success":false,"errors":[{"message":"boom"}]}`))
	}))
	defer failingCF.Close()

	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: failingCF.URL,
		Storage:              StorageLayout{Root: t.TempDir()},
	})
	snapshot := canaryTestSnapshot("cf-1", false)
	snapshot["dns_providers"].([]map[string]any)[0]["routing_enabled"] = false
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}

	res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel1})
	if res.OK || res.Code != "SCHEDULER_RUN_FAILED" {
		t.Fatalf("expected SCHEDULER_RUN_FAILED when all DNS reads fail, got %#v", res)
	}
	st := res.Data.(SchedulerStatus)
	if st.LastProbeStatus != "failed" || st.WorkflowStage != "dns_read_failed" || !strings.Contains(st.LastMessage, "读取记录失败") {
		t.Fatalf("unexpected status on DNS read failure: %#v", st)
	}
}

func TestCanaryCommitStatusMergesConcurrentConfigSaveAndChecksPostRunStage(t *testing.T) {
	if !scheduler.SchedulerStageActive("post_run_source_profiles") {
		t.Fatal("expected post_run_source_profiles to be active stage")
	}

	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	fakeCF := newFakeCloudflareZoneServer(t, nil)
	inRun := make(chan struct{})
	releaseRun := make(chan struct{})
	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: fakeCF.server.URL,
		Clock:                func() time.Time { return now },
		Storage:              StorageLayout{Root: t.TempDir()},
		ProbeHooks: ProbeExecutionHooks{
			RunTCP: func(*task.Engine) (utils.PingDelaySet, error) {
				close(inRun)
				<-releaseRun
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
	snapshot := canaryTestSnapshot("cf-1", false)
	mapValue(snapshot["canary_ops"])["level3_interval_minutes"] = 30
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}

	done := make(chan CommandResult, 1)
	go func() {
		done <- service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel3})
	}()
	select {
	case <-inRun:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for level3 run")
	}

	// 运行期间用户保存配置关闭金丝雀运维并刷新状态：运行结束后不能被旧 snapshot 重新启用。
	updatedSnapshot := canaryTestSnapshot("cf-1", false)
	mapValue(updatedSnapshot["canary_ops"])["enabled"] = false
	if _, err := service.SaveConfig(updatedSnapshot); err != nil {
		t.Fatal(err)
	}
	if _, err := service.RefreshSchedulerStatus(updatedSnapshot); err != nil {
		t.Fatal(err)
	}
	close(releaseRun)

	res := <-done
	st := res.Data.(SchedulerStatus)
	if st.Enabled || st.NextRunAt != "" {
		t.Fatalf("stale run re-enabled disabled scheduler: %#v", st)
	}
}

func TestCanaryLevel3DNSWriteFollowsSelectedProviders(t *testing.T) {
	fakeCF := newFakeCloudflareZoneServer(t, nil)
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: fakeCF.server.URL,
		Clock:                func() time.Time { return now },
		Storage:              StorageLayout{Root: t.TempDir()},
		ProbeHooks: ProbeExecutionHooks{
			RunTCP: func(*task.Engine) (utils.PingDelaySet, error) {
				return schedulerPing("198.51.100.10", 20*1024*1024), nil
			},
			RunTrace: func(_ *task.Engine, input utils.PingDelaySet) utils.PingDelaySet {
				input[0].Colo = "LAX"
				return input
			},
			RunDownload: func(_ *task.Engine, input utils.PingDelaySet) utils.DownloadSpeedSet {
				return utils.DownloadSpeedSet(input)
			},
		},
	})
	snapshot := canaryTestSnapshot("cf-1", false)
	providers := snapshot["dns_providers"].([]map[string]any)
	providers[0]["routing_enabled"] = false
	unselected := cloneAnyMap(providers[0])
	unselected["id"] = "cf-2"
	unselected["record_name"] = "other.example.com"
	snapshot["dns_providers"] = []map[string]any{providers[0], unselected}
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}

	res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel3})
	if !res.OK {
		t.Fatalf("level3 failed: %#v", res)
	}
	fakeCF.mu.Lock()
	created := append([]cloudflarecore.Record(nil), fakeCF.created...)
	fakeCF.mu.Unlock()
	if len(created) == 0 {
		t.Fatalf("expected level3 to write DNS records for the selected provider")
	}
	for _, rec := range created {
		if rec.Name != "edge.example.com" {
			t.Fatalf("level3 wrote to unselected provider target %q", rec.Name)
		}
	}
}

func TestCanaryLevel3SkipsDNSWriteWhenNoProviderSelected(t *testing.T) {
	fakeCF := newFakeCloudflareZoneServer(t, nil)
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: fakeCF.server.URL,
		Clock:                func() time.Time { return now },
		Storage:              StorageLayout{Root: t.TempDir()},
		ProbeHooks: ProbeExecutionHooks{
			RunTCP: func(*task.Engine) (utils.PingDelaySet, error) {
				return schedulerPing("198.51.100.10", 20*1024*1024), nil
			},
			RunTrace: func(_ *task.Engine, input utils.PingDelaySet) utils.PingDelaySet {
				input[0].Colo = "LAX"
				return input
			},
			RunDownload: func(_ *task.Engine, input utils.PingDelaySet) utils.DownloadSpeedSet {
				return utils.DownloadSpeedSet(input)
			},
		},
	})
	snapshot := canaryTestSnapshot("cf-1", false)
	mapValue(snapshot["canary_ops"])["provider_ids"] = []string{}
	snapshot["dns_providers"].([]map[string]any)[0]["routing_enabled"] = false
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}

	res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel3})
	st := res.Data.(SchedulerStatus)
	if len(fakeCF.created) != 0 || st.LastDNSStatus != "skipped" {
		t.Fatalf("expected no DNS write without selected providers, status=%#v created=%v", st, fakeCF.created)
	}
}

func TestCanaryLevel2AllFailCircuitBreakerSkipsPrune(t *testing.T) {
	fakeCF := newFakeCloudflareZoneServer(t, []cloudflarecore.Record{
		{ID: "r1", Name: "edge.example.com", Type: "A", Content: "1.1.1.1", TTL: 300},
		{ID: "r2", Name: "edge.example.com", Type: "A", Content: "1.1.1.2", TTL: 300},
	})
	level3Called := false
	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: fakeCF.server.URL,
		Storage:              StorageLayout{Root: t.TempDir()},
		CanaryHooks: CanaryOpsHooks{
			RunLevel2Probe: func(context.Context, map[string]any, []string, float64) (map[string]bool, map[string]bool, error) {
				return map[string]bool{}, map[string]bool{}, nil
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
	snapshot["dns_providers"].([]map[string]any)[0]["routing_enabled"] = false
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel2})
	st := res.Data.(SchedulerStatus)
	if !res.OK || res.Code != "SCHEDULER_RUN_SKIPPED" || len(fakeCF.deleted) != 0 || level3Called {
		t.Fatalf("expected circuit breaker skip without deletions/wakeup, res=%#v status=%#v deleted=%v l3=%v", res, st, fakeCF.deleted, level3Called)
	}
}

func TestCanaryLevel1UnreachableAndCircuitBreaker(t *testing.T) {
	service := NewService(ServiceOptions{
		Storage: StorageLayout{Root: t.TempDir()},
		ProbeHooks: ProbeExecutionHooks{
			RunTrace: func(_ *task.Engine, input utils.PingDelaySet) utils.PingDelaySet {
				return input[:1]
			},
		},
	})
	snapshot := canaryTestSnapshot("cf-1", false)
	failed, err := service.executeCanaryLevel1Trace(context.Background(), "t1", snapshot, []string{"1.1.1.1", "1.1.1.2"})
	if err != nil || failed["1.1.1.1"] || !failed["1.1.1.2"] {
		t.Fatalf("expected only unreachable 1.1.1.2 flagged, failed=%#v err=%v", failed, err)
	}

	serviceAllDown := NewService(ServiceOptions{
		Storage: StorageLayout{Root: t.TempDir()},
		ProbeHooks: ProbeExecutionHooks{
			RunTrace: func(*task.Engine, utils.PingDelaySet) utils.PingDelaySet {
				return nil
			},
		},
	})
	_, err = serviceAllDown.executeCanaryLevel1Trace(context.Background(), "t2", snapshot, []string{"1.1.1.1", "1.1.1.2"})
	if !errors.Is(err, errCanaryLocalNetworkSuspected) {
		t.Fatalf("expected errCanaryLocalNetworkSuspected when all IPs unreachable, got %v", err)
	}
}

func TestCanaryCooldownProtectsMinKeepIPsFromDeletion(t *testing.T) {
	fakeCF := newFakeCloudflareZoneServer(t, []cloudflarecore.Record{
		{ID: "r1", Name: "edge.example.com", Type: "A", Content: "1.1.1.1", TTL: 300},
		{ID: "r2", Name: "edge.example.com", Type: "A", Content: "1.1.1.2", TTL: 300},
	})
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: fakeCF.server.URL,
		Clock:                func() time.Time { return now },
		Storage:              StorageLayout{Root: t.TempDir()},
		CanaryHooks: CanaryOpsHooks{
			RunLevel2Probe: func(context.Context, map[string]any, []string, float64) (map[string]bool, map[string]bool, error) {
				return map[string]bool{"1.1.1.1": true}, map[string]bool{}, nil
			},
		},
	})
	snapshot := canaryTestSnapshot("cf-1", false)
	snapshot["dns_providers"].([]map[string]any)[0]["routing_enabled"] = false
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	if _, err := service.UpdateSchedulerStatus(func(st *SchedulerStatus) error {
		st.CooldownUntil = now.Add(20 * time.Minute).Format(time.RFC3339)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel2})
	st := res.Data.(SchedulerStatus)
	if len(fakeCF.deleted) != 0 || st.LastPrunedCount != 0 || st.LastWakeupTriggered {
		t.Fatalf("expected min_keep_ips preserved during cooldown, status=%#v deleted=%v", st, fakeCF.deleted)
	}
}

func TestCanaryLevel1PreservesFailCountWhenProtectedByCooldown(t *testing.T) {
	fakeCF := newFakeCloudflareZoneServer(t, []cloudflarecore.Record{
		{ID: "r1", Name: "edge.example.com", Type: "A", Content: "1.1.1.1", TTL: 300},
		{ID: "r2", Name: "edge.example.com", Type: "A", Content: "1.1.1.2", TTL: 300},
	})
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: fakeCF.server.URL,
		Clock:                func() time.Time { return now },
		Storage:              StorageLayout{Root: t.TempDir()},
		CanaryHooks: CanaryOpsHooks{
			RunLevel1Trace: func(context.Context, map[string]any, []string) (map[string]bool, error) {
				return map[string]bool{"1.1.1.1": true}, nil
			},
		},
	})
	snapshot := canaryTestSnapshot("cf-1", false)
	snapshot["dns_providers"].([]map[string]any)[0]["routing_enabled"] = false
	mapValue(snapshot["canary_ops"])["level1_fail_threshold"] = 1
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	if _, err := service.UpdateSchedulerStatus(func(st *SchedulerStatus) error {
		st.CooldownUntil = now.Add(20 * time.Minute).Format(time.RFC3339)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel1})
	st := res.Data.(SchedulerStatus)
	if len(fakeCF.deleted) != 0 || st.Level1FailCounts["1.1.1.1"] < 1 {
		t.Fatalf("expected protected IP to keep fail count >= threshold, status=%#v deleted=%v", st, fakeCF.deleted)
	}
}

func TestCanaryLevel3WarnsWhenSelectedProvidersInvalid(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	service := NewService(ServiceOptions{
		Clock:   func() time.Time { return now },
		Storage: StorageLayout{Root: t.TempDir()},
		ProbeHooks: ProbeExecutionHooks{
			RunTCP: func(*task.Engine) (utils.PingDelaySet, error) {
				return schedulerPing("198.51.100.10", 20*1024*1024), nil
			},
			RunTrace: func(_ *task.Engine, input utils.PingDelaySet) utils.PingDelaySet {
				input[0].Colo = "LAX"
				return input
			},
			RunDownload: func(_ *task.Engine, input utils.PingDelaySet) utils.DownloadSpeedSet {
				return utils.DownloadSpeedSet(input)
			},
		},
	})
	snapshot := canaryTestSnapshot("cf-1", false)
	mapValue(snapshot["canary_ops"])["provider_ids"] = []string{"deleted-provider"}
	snapshot["dns_providers"].([]map[string]any)[0]["routing_enabled"] = false
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel3})
	joined := strings.Join(res.Warnings, " ")
	if !strings.Contains(joined, "停用") && !strings.Contains(joined, "disabled") {
		t.Fatalf("expected warning for deleted/disabled provider IDs, got warnings=%v", res.Warnings)
	}
}

func TestCanaryLevel2QueuesDeferredReplenishDuringCooldownAndRunsAtExpiry(t *testing.T) {
	fakeCF := newFakeCloudflareZoneServer(t, []cloudflarecore.Record{
		{ID: "r1", Name: "edge.example.com", Type: "A", Content: "1.1.1.1", TTL: 300},
		{ID: "r2", Name: "edge.example.com", Type: "A", Content: "1.1.1.2", TTL: 300},
	})
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	cooldownEnd := now.Add(20 * time.Minute)
	level3Calls := 0
	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: fakeCF.server.URL,
		Clock:                func() time.Time { return now },
		Storage:              StorageLayout{Root: t.TempDir()},
		CanaryHooks: CanaryOpsHooks{
			RunLevel2Probe: func(context.Context, map[string]any, []string, float64) (map[string]bool, map[string]bool, error) {
				return map[string]bool{"1.1.1.1": true}, map[string]bool{}, nil
			},
		},
		ProbeHooks: ProbeExecutionHooks{
			RunTCP: func(*task.Engine) (utils.PingDelaySet, error) {
				level3Calls++
				return schedulerPing("198.51.100.10", 20*1024*1024), nil
			},
			RunTrace: func(_ *task.Engine, input utils.PingDelaySet) utils.PingDelaySet {
				return input
			},
			RunDownload: func(_ *task.Engine, input utils.PingDelaySet) utils.DownloadSpeedSet {
				return utils.DownloadSpeedSet(input)
			},
		},
	})
	snapshot := canaryTestSnapshot("cf-1", false)
	snapshot["dns_providers"].([]map[string]any)[0]["routing_enabled"] = false
	mapValue(snapshot["canary_ops"])["auto_dns_push"] = false // deferred wakeup must still push DNS
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	if _, err := service.UpdateSchedulerStatus(func(st *SchedulerStatus) error {
		st.CooldownUntil = cooldownEnd.Format(time.RFC3339)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel2})
	st := res.Data.(SchedulerStatus)
	if !st.Level3WakeupPending || st.Level3NextRunAt != cooldownEnd.Format(time.RFC3339) {
		t.Fatalf("expected queued level3 at cooldown end %s, got %#v", cooldownEnd.Format(time.RFC3339), st)
	}
	if level3Calls != 0 {
		t.Fatalf("level3 must wait until cooldown ends, calls=%d", level3Calls)
	}

	// 冷却结束时刻到达后自动触发 3 级补货，强制写 DNS 并清除待补货标记。
	now = cooldownEnd
	resRun := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{})
	stAfter := resRun.Data.(SchedulerStatus)
	if level3Calls != 1 || stAfter.Level3WakeupPending || !stAfter.LastWakeupTriggered {
		t.Fatalf("expected deferred wakeup executed cleanly, calls=%d status=%#v", level3Calls, stAfter)
	}
	if len(fakeCF.created) == 0 {
		t.Fatalf("expected deferred wakeup to push DNS even when auto_dns_push=false")
	}
}

func TestCanaryLevel2AppliesFallbackWithoutEarlyStopAndKeepsAllPrimary(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	service := NewService(ServiceOptions{
		Clock:   func() time.Time { return now },
		Storage: StorageLayout{Root: t.TempDir()},
		ProbeHooks: ProbeExecutionHooks{
			RunTCP: func(e *task.Engine) (utils.PingDelaySet, error) {
				if e.Config().DownloadSuccessLimit != 0 {
					t.Fatalf("level2 must not early-stop live IPs, got DownloadSuccessLimit=%d", e.Config().DownloadSuccessLimit)
				}
				return append(
					append(schedulerPing("1.1.1.1", 20*1024*1024), schedulerPing("1.1.1.2", 10*1024*1024)...),
					append(schedulerPing("1.1.1.3", 6*1024*1024), schedulerPing("1.1.1.4", 2*1024*1024)...)...,
				), nil
			},
			RunTrace: func(_ *task.Engine, input utils.PingDelaySet) utils.PingDelaySet {
				return input
			},
			RunDownload: func(_ *task.Engine, input utils.PingDelaySet) utils.DownloadSpeedSet {
				return utils.DownloadSpeedSet(input)
			},
		},
	})
	snapshot := canaryTestSnapshot("cf-1", false)
	probe := mapValue(snapshot["probe"])
	probe["strategy"] = "full"
	probe["download_success_limit"] = 2
	thresholds := mapValue(probe["thresholds"])
	thresholds["min_download_mb_s"] = 15.0
	thresholds["fallback_min_download_mb_s"] = 5.0
	mapValue(snapshot["canary_ops"])["level2_min_download_mb_s"] = 0.0

	passed, _, _, err := service.executeCanaryLevel2Probe(context.Background(), "l2-fallback", snapshot, []string{"1.1.1.1", "1.1.1.2", "1.1.1.3", "1.1.1.4"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !passed["1.1.1.1"] || !passed["1.1.1.2"] || passed["1.1.1.3"] || passed["1.1.1.4"] {
		t.Fatalf("expected 1.1.1.1 (primary) + 1.1.1.2 (top fallback), got %#v", passed)
	}

	// All live IPs meeting primary threshold must be kept even when exceeding download_success_limit.
	serviceAllPrimary := NewService(ServiceOptions{
		Clock:   func() time.Time { return now },
		Storage: StorageLayout{Root: t.TempDir()},
		ProbeHooks: ProbeExecutionHooks{
			RunTCP: func(*task.Engine) (utils.PingDelaySet, error) {
				return append(schedulerPing("1.1.1.1", 20*1024*1024), append(schedulerPing("1.1.1.2", 18*1024*1024), schedulerPing("1.1.1.3", 16*1024*1024)...)...), nil
			},
			RunTrace: func(_ *task.Engine, input utils.PingDelaySet) utils.PingDelaySet { return input },
			RunDownload: func(_ *task.Engine, input utils.PingDelaySet) utils.DownloadSpeedSet {
				return utils.DownloadSpeedSet(input)
			},
		},
	})
	passedAll, _, _, err := serviceAllPrimary.executeCanaryLevel2Probe(context.Background(), "l2-all-primary", snapshot, []string{"1.1.1.1", "1.1.1.2", "1.1.1.3"}, 0)
	if err != nil || len(passedAll) != 3 {
		t.Fatalf("expected all 3 primary live IPs preserved, got %#v err=%v", passedAll, err)
	}
}

func TestCanaryLevel2ClearsTraceIgnoredAfterSuccessfulTrace(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	service := NewService(ServiceOptions{
		Clock:   func() time.Time { return now },
		Storage: StorageLayout{Root: t.TempDir()},
		ProbeHooks: ProbeExecutionHooks{
			RunTCP: func(*task.Engine) (utils.PingDelaySet, error) {
				return schedulerPing("1.1.1.1", 1*1024*1024), nil
			},
			RunTrace: func(e *task.Engine, input utils.PingDelaySet) utils.PingDelaySet {
				// Simulate transient 429 during trace followed by retry success for 1.1.1.1,
				// while 1.1.1.2 stays rate-limited and never enters traceData.
				e.EmitTraceDiagnostic(task.TraceDiagnostic{IP: "1.1.1.1", StatusCode: http.StatusTooManyRequests, Reason: "rate_limited"})
				e.EmitTraceDiagnostic(task.TraceDiagnostic{IP: "1.1.1.2", StatusCode: http.StatusTooManyRequests, Reason: "rate_limited"})
				return input
			},
			RunDownload: func(_ *task.Engine, input utils.PingDelaySet) utils.DownloadSpeedSet {
				return utils.DownloadSpeedSet(input)
			},
		},
	})
	snapshot := canaryTestSnapshot("cf-1", false)
	mapValue(snapshot["probe"])["strategy"] = "full"
	mapValue(mapValue(snapshot["probe"])["thresholds"])["min_download_mb_s"] = 10.0

	passed, _, ignored, err := service.executeCanaryLevel2Probe(context.Background(), "l2-trace-ignored", snapshot, []string{"1.1.1.1", "1.1.1.2"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if passed["1.1.1.1"] || ignored["1.1.1.1"] {
		t.Fatalf("expected 1.1.1.1 cleared from traceIgnored after successful trace so slow speed is pruned, passed=%#v ignored=%#v", passed, ignored)
	}
	if !ignored["1.1.1.2"] {
		t.Fatalf("expected 1.1.1.2 kept in traceIgnored, ignored=%#v", ignored)
	}
}

func TestCanaryDeferredWakeupRaceSkipsNotificationAndKeepsPending(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	var events []ProbeEvent
	service := NewService(ServiceOptions{
		Clock:   func() time.Time { return now },
		Storage: StorageLayout{Root: t.TempDir()},
		ProbeHooks: ProbeExecutionHooks{
			RunTCP: func(*task.Engine) (utils.PingDelaySet, error) {
				t.Fatal("probe should not execute on active race")
				return nil, nil
			},
		},
	})
	service.SetEventSink(EventSinkFunc(func(_ context.Context, event ProbeEvent) { events = append(events, event) }))
	snapshot := canaryTestSnapshot("cf-1", false)
	mapValue(snapshot["canary_ops"])["auto_dns_push"] = false
	mapValue(snapshot["canary_ops"])["auto_github_export"] = false
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	if err := service.SaveSchedulerStatus(SchedulerStatus{
		Enabled:             true,
		Level3WakeupPending: true,
		Level3NextRunAt:     now.Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := service.runtime.Start("manual-race"); !ok {
		t.Fatal("failed to start competing task")
	}
	defer service.runtime.Clear("manual-race")

	res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{})
	if !res.OK || res.Code != "SCHEDULER_RUN_SKIPPED" {
		t.Fatalf("res = %#v, want SCHEDULER_RUN_SKIPPED", res)
	}
	st := res.Data.(SchedulerStatus)
	wantRetry := now.Add(time.Minute).Format(time.RFC3339)
	if !st.Level3WakeupPending || st.LastWakeupTriggered || st.LastProbeStatus != "skipped" || st.Level3NextRunAt != wantRetry {
		t.Fatalf("expected pending preserved with 1m retry %s without wakeup trigger, got %#v", wantRetry, st)
	}
	for _, ev := range events {
		if ev.Event == UploadNotificationEvent {
			t.Fatalf("unexpected upload notification on skipped race: %#v", ev)
		}
	}
}

func TestCanaryManualLevel3KeepsPendingWhenAutoDNSPushDisabled(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	fakeCF := newFakeCloudflareZoneServer(t, nil)
	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: fakeCF.server.URL,
		Clock:                func() time.Time { return now },
		Storage:              StorageLayout{Root: t.TempDir()},
		ProbeHooks: ProbeExecutionHooks{
			RunTCP: func(*task.Engine) (utils.PingDelaySet, error) {
				return schedulerPing("198.51.100.10", 20*1024*1024), nil
			},
			RunTrace: func(_ *task.Engine, input utils.PingDelaySet) utils.PingDelaySet { return input },
			RunDownload: func(_ *task.Engine, input utils.PingDelaySet) utils.DownloadSpeedSet {
				return utils.DownloadSpeedSet(input)
			},
		},
	})
	snapshot := canaryTestSnapshot("cf-1", false)
	mapValue(snapshot["canary_ops"])["auto_dns_push"] = false
	mapValue(snapshot["canary_ops"])["cooldown_minutes"] = 10
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	if err := service.SaveSchedulerStatus(SchedulerStatus{
		Enabled:             true,
		Level3WakeupPending: true,
		Level3NextRunAt:     now.Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}

	res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel3})
	st := res.Data.(SchedulerStatus)
	if !res.OK || !st.Level3WakeupPending || len(fakeCF.created) != 0 {
		t.Fatalf("expected manual run with auto_dns_push=false to keep pending and skip DNS push, created=%d status=%#v", len(fakeCF.created), st)
	}
}

func TestCanaryLevel1ReevaluatesPeakHoursAtFinish(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 6, 19, 29, 50, 0, loc)
	fakeCF := newFakeCloudflareZoneServer(t, nil)
	level3Calls := 0
	service := NewService(ServiceOptions{
		CloudflareAPIBaseURL: fakeCF.server.URL,
		Clock: func() time.Time {
			current := now
			return current
		},
		Storage: StorageLayout{Root: t.TempDir()},
		CanaryHooks: CanaryOpsHooks{
			RunLevel1Trace: func(context.Context, map[string]any, []string) (map[string]bool, error) {
				return map[string]bool{}, nil
			},
		},
		ProbeHooks: ProbeExecutionHooks{
			RunTCP: func(*task.Engine) (utils.PingDelaySet, error) {
				level3Calls++
				return schedulerPing("198.51.100.10", 20*1024*1024), nil
			},
			RunTrace: func(_ *task.Engine, input utils.PingDelaySet) utils.PingDelaySet { return input },
			RunDownload: func(_ *task.Engine, input utils.PingDelaySet) utils.DownloadSpeedSet {
				return utils.DownloadSpeedSet(input)
			},
		},
	})
	snapshot := canaryTestSnapshot("cf-1", false)
	snapshot["dns_providers"].([]map[string]any)[0]["routing_enabled"] = false
	mapValue(snapshot["canary_ops"])["disable_level3_during_peak_hours"] = true
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	// Advance clock across 19:30 right after saving config, before finishNow runs.
	service.mu.Lock()
	calls := 0
	service.options.Clock = func() time.Time {
		calls++
		if calls >= 3 {
			return time.Date(2026, 12, 6, 19, 30, 10, 0, loc)
		}
		return now
	}
	service.mu.Unlock()

	res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: scheduler.CanaryLevel1})
	st := res.Data.(SchedulerStatus)
	if level3Calls != 0 || !st.Level3WakeupPending {
		t.Fatalf("expected wakeup queued when finish time crosses into peak hours, calls=%d status=%#v", level3Calls, st)
	}
}
