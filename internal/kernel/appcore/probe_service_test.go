package appcore

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/sources"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/task"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

func probeSampleForTest() utils.PingDelaySet {
	return utils.PingDelaySet{{PingData: &utils.PingData{
		Delay: 10 * time.Millisecond, IP: &net.IPAddr{IP: net.ParseIP("1.1.1.1")}, Received: 4, Sended: 4,
	}}}
}

func probePayloadForCoreTest(taskID string, exportDir string) contracts.ProbePayload {
	config := map[string]any{"probe": map[string]any{"print_num": 10, "strategy": "fast", "tcp_port": 443}}
	if exportDir != "" {
		config["export"] = map[string]any{
			"file_name": "result.csv", "overwrite": "replace_on_start", "target_dir": exportDir,
		}
	}
	return contracts.ProbePayload{
		AndroidExportURI: "content://exports/result.csv",
		Config:           config,
		Sources: []contracts.Source{{
			Content: "1.1.1.1", Enabled: true, ID: "inline", IPMode: "traverse", Kind: "inline", Name: "inline",
		}},
		TaskID: taskID,
	}
}

func probeEventForTest(t *testing.T, events []ProbeEvent, name string) ProbeEvent {
	t.Helper()
	for _, event := range events {
		if event.Event == name {
			return event
		}
	}
	t.Fatalf("event %q not found in %#v", name, events)
	return ProbeEvent{}
}

func TestRunProbeCompletedEventKeepsPrivatePathUntilAndroidExportFinishes(t *testing.T) {
	events := make([]ProbeEvent, 0, 8)
	service := NewService(ServiceOptions{
		EventSink: EventSinkFunc(func(_ context.Context, event ProbeEvent) { events = append(events, event) }),
		ProbeHooks: ProbeExecutionHooks{
			RunTCP:   func(*task.Engine) (utils.PingDelaySet, error) { return probeSampleForTest(), nil },
			RunTrace: func(_ *task.Engine, input utils.PingDelaySet) utils.PingDelaySet { return input },
		},
		Storage: StorageLayout{Root: t.TempDir()},
	})
	exportDir := filepath.Join(t.TempDir(), "private")
	result, err := service.RunProbe(probePayloadForCoreTest("task-export-uri", exportDir))
	if err != nil {
		t.Fatal(err)
	}
	event := probeEventForTest(t, events, "probe.completed")
	if got := event.Payload["target_path"]; got != result.OutputFile || got != filepath.Join(exportDir, "result.csv") {
		t.Fatalf("target_path = %#v, result = %#v", got, result)
	}
	if got := event.Payload["android_export_uri"]; got != "content://exports/result.csv" {
		t.Fatalf("android_export_uri = %#v", got)
	}
	if pending, ok := event.Payload["android_export_pending"].(bool); !ok || !pending {
		t.Fatalf("android_export_pending = %#v, want true", event.Payload["android_export_pending"])
	}
}

func TestRunProbeCompletedEventIncludesTraceDiagnostics(t *testing.T) {
	events := make([]ProbeEvent, 0, 8)
	service := NewService(ServiceOptions{
		EventSink: EventSinkFunc(func(_ context.Context, event ProbeEvent) { events = append(events, event) }),
		ProbeHooks: ProbeExecutionHooks{
			RunTCP: func(*task.Engine) (utils.PingDelaySet, error) { return probeSampleForTest(), nil },
			RunTrace: func(engine *task.Engine, _ utils.PingDelaySet) utils.PingDelaySet {
				engine.EmitTraceDiagnostic(task.TraceDiagnostic{IP: "1.1.1.1", Reason: "rate_limited", StatusCode: 429})
				return nil
			},
		},
		Storage: StorageLayout{Root: t.TempDir()},
	})
	payload := probePayloadForCoreTest("task-trace-diagnostics", "")
	payload.AndroidExportURI = ""
	result, err := service.RunProbe(payload)
	if err != nil {
		t.Fatal(err)
	}
	if result.FailureStage != "stage2_trace" {
		t.Fatalf("failure stage = %q", result.FailureStage)
	}
	event := probeEventForTest(t, events, "probe.completed")
	diagnostics, ok := event.Payload["trace_diagnostics"].(map[string]any)
	if !ok {
		t.Fatalf("trace_diagnostics = %#v", event.Payload["trace_diagnostics"])
	}
	reasons, ok := diagnostics["reason_counts"].(map[string]int)
	if !ok || reasons["rate_limited"] != 1 {
		t.Fatalf("reason_counts = %#v", diagnostics["reason_counts"])
	}
}

// 每个阶段结束都要有一条汇总：看板靠它把「处理了多少、过了多少、为什么被淘汰」一次说清。
func TestRunProbePublishesStageSummaryPerStage(t *testing.T) {
	events := make([]ProbeEvent, 0, 16)
	service := NewService(ServiceOptions{
		EventSink: EventSinkFunc(func(_ context.Context, event ProbeEvent) { events = append(events, event) }),
		ProbeHooks: ProbeExecutionHooks{
			RunTCP:   func(*task.Engine) (utils.PingDelaySet, error) { return probeSampleForTest(), nil },
			RunTrace: func(_ *task.Engine, input utils.PingDelaySet) utils.PingDelaySet { return input },
		},
		Storage: StorageLayout{Root: t.TempDir()},
	})
	if _, err := service.RunProbe(probePayloadForCoreTest("task-stage-summary", t.TempDir())); err != nil {
		t.Fatal(err)
	}
	stages := make(map[string]map[string]any)
	for _, event := range events {
		if event.Event != "probe.stage_summary" {
			continue
		}
		stage, _ := event.Payload["stage"].(string)
		stages[stage] = event.Payload
	}
	tcpSummary, ok := stages["stage1_tcp"]
	if !ok {
		t.Fatalf("stage summaries = %#v, want stage1_tcp", stages)
	}
	counts, ok := tcpSummary["counts"].(map[string]any)
	if !ok || counts["input"] != 1 || counts["total"] != 1 || counts["passed"] != 1 || counts["failed"] != 0 {
		t.Fatalf("stage1 counts = %#v", tcpSummary["counts"])
	}
	if _, ok := tcpSummary["duration_ms"]; !ok {
		t.Fatalf("stage1 summary has no duration_ms: %#v", tcpSummary)
	}
	if _, ok := stages["stage2_trace"]; !ok {
		t.Fatalf("stage summaries = %#v, want stage2_trace", stages)
	}
}

func TestStageRejectReasonEntriesSortsByCountAndLabelsReasons(t *testing.T) {
	entries := stageRejectReasonEntries(map[string]int{"colo_filter": 12, "rate_limited": 3, "tcp_no_response": 900, "mystery_reason": 1})
	want := []string{"TCP 无响应", "地区码不匹配", "服务端限流", "mystery_reason"}
	if len(entries) != len(want) {
		t.Fatalf("entries = %#v, want %d rows", entries, len(want))
	}
	for index, label := range want {
		if got := entries[index]["label"]; got != label {
			t.Fatalf("entries[%d][label] = %v, want %q (all: %#v)", index, got, label, entries)
		}
	}
	if stageRejectReasonEntries(nil) != nil {
		t.Fatal("empty counts must produce no rows")
	}
}

func TestProbeSpeedEventIncludesMeasurementMetadata(t *testing.T) {
	events := make([]ProbeEvent, 0, 1)
	service := NewService(ServiceOptions{
		Storage:   StorageLayout{Root: t.TempDir()},
		EventSink: EventSinkFunc(func(_ context.Context, event ProbeEvent) { events = append(events, event) }),
	})
	service.emitProbeSpeed("speed-task", task.DownloadSpeedSample{
		AverageReady: true, BodyRead: true, BytesRead: 4096, CurrentReady: true, ElapsedMS: 250, IP: "1.1.1.1", Stage: "stage3_get",
	})
	payload := probeEventForTest(t, events, "probe.speed").Payload
	if payload["measured_bytes"] != int64(0) || payload["measured_elapsed_ms"] != int64(0) {
		t.Fatalf("measurement metadata = %#v", payload)
	}
	if payload["average_ready"] != true || payload["current_ready"] != true || payload["body_read"] != true || payload["transfer_complete"] != false {
		t.Fatalf("speed readiness metadata = %#v", payload)
	}
}

func TestProbeProgressThrottlesSameStage(t *testing.T) {
	events := make([]ProbeEvent, 0, 4)
	service := NewService(ServiceOptions{
		Storage:   StorageLayout{Root: t.TempDir()},
		EventSink: EventSinkFunc(func(_ context.Context, event ProbeEvent) { events = append(events, event) }),
	})
	service.runtime.ConfigureProgressThrottle(time.Hour)
	service.emitProbeProgress("progress-task", "stage1_tcp", 0, 0, 0, 10, 0)
	service.emitProbeProgress("progress-task", "stage1_tcp", 2, 1, 1, 10, 0)
	service.emitProbeProgress("progress-task", "stage1_tcp", 3, 2, 1, 10, 0)
	service.emitProbeProgress("progress-task", "stage2_trace", 2, 1, 1, 10, 0)
	service.emitProbeProgress("progress-task", "stage2_trace", 3, 2, 1, 10, 0)
	service.emitProbeProgress("progress-task", "stage2_trace", 10, 8, 2, 10, 0)
	if len(events) != 3 || events[0].Payload["stage"] != "stage1_tcp" || events[1].Payload["stage"] != "stage2_trace" || events[2].Payload["processed"] != 10 {
		t.Fatalf("progress events = %#v", events)
	}
}

// 文件测速设了成功 IP 上限时，进度事件必须带上配额：候选总数会提前收工，界面只有配额能算进度。
func TestProbeProgressCarriesQualifiedTarget(t *testing.T) {
	events := make([]ProbeEvent, 0, 2)
	service := NewService(ServiceOptions{
		Storage:   StorageLayout{Root: t.TempDir()},
		EventSink: EventSinkFunc(func(_ context.Context, event ProbeEvent) { events = append(events, event) }),
	})
	service.emitProbeProgress("quota-task", "stage3_get", 3, 1, 2, 2000, 5)
	service.emitProbeProgress("quota-task", "stage1_tcp", 3, 1, 2, 2000, 0)
	if len(events) != 2 || events[0].Payload["qualified_target"] != 5 || events[1].Payload["qualified_target"] != nil {
		t.Fatalf("progress events = %#v", events)
	}
}

// 事件节流设置必须在运行前下发给 runtime，否则界面调了也恒为 100ms。
func TestExecuteProbeAppliesConfiguredEventThrottle(t *testing.T) {
	service := NewService(ServiceOptions{Storage: StorageLayout{Root: t.TempDir()}})
	cfg := probecore.DefaultProbeConfig()
	cfg.EventThrottleMS = 2500
	_, _ = service.executeProbe(context.Background(), contracts.ProbePayload{}, cfg, nil, "throttle-task")

	now := time.Now()
	if !service.runtime.ShouldEmitProgress("stage1_tcp", 2, 10, now) {
		t.Fatal("首个进度事件应放行")
	}
	if service.runtime.ShouldEmitProgress("stage1_tcp", 3, 10, now.Add(500*time.Millisecond)) {
		t.Fatal("500ms 内不应再次发送，说明配置的 2500ms 节流没有生效")
	}
}

func TestRunTCPWithMCISReusesMetricsWithoutTCPProbe(t *testing.T) {
	service := &Service{}
	config := task.DefaultConfig()
	config.IPText = ""
	config.InputMaxLossRate = utils.DefaultMaxLossRate
	engine := task.NewEngine(config, task.Hooks{})
	candidates := map[string]probecore.MCISCandidate{
		"2001:db8::1": {
			IP: "2001:db8::1", Prefix: "2001:db8::/64", Colo: "HKG",
			ConnectMS: 10, TLSMS: 20, TTFBMS: 30, TotalMS: 40,
			ProbeRounds:   5,
			PrefixSamples: 10, PrefixOK: 4, PrefixFail: 6,
		},
	}

	result, err := service.runTCPWithMCIS(engine, candidates, []string{"2001:db8::1"}, true)
	if err != nil {
		t.Fatalf("runTCPWithMCIS() error = %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("result count = %d, want 1 reused candidate (noisy prefix must not fail loss filter)", len(result))
	}
	item := result[0]
	if item.Delay != 40*time.Millisecond || item.Colo != "HKG" || item.Sended != 5 || item.Received != 5 {
		t.Fatalf("reused measurement = %#v", item)
	}
	if item.MCISConnectMS != 10 || item.MCISTLSMS != 20 || item.MCISTTFBMS != 30 || item.MCISTotalMS != 40 || item.MCISPrefix != "2001:db8::/64" || item.MCISPrefixSamples != 10 || item.MCISPrefixOK != 4 || item.MCISPrefixFail != 6 {
		t.Fatalf("MICS metrics = %#v", item)
	}
}

func TestRunTCPWithMCISSortsBeforeDelayFiltering(t *testing.T) {
	service := &Service{}
	config := task.DefaultConfig()
	config.IPText = ""
	config.InputMaxDelay = 100 * time.Millisecond
	engine := task.NewEngine(config, task.Hooks{})
	candidates := map[string]probecore.MCISCandidate{
		"198.51.100.1": {IP: "198.51.100.1", Prefix: "198.51.100.0/24", TotalMS: 180, ProbeRounds: 4},
		"198.51.101.1": {IP: "198.51.101.1", Prefix: "198.51.101.0/24", TotalMS: 45, ProbeRounds: 4},
	}

	result, err := service.runTCPWithMCIS(engine, candidates, []string{"198.51.100.1", "198.51.101.1"}, true)
	if err != nil {
		t.Fatalf("runTCPWithMCIS() error = %v", err)
	}
	if len(result) != 1 || result[0].IP.String() != "198.51.101.1" {
		t.Fatalf("filtered result = %#v, want 198.51.101.1 preserved after sorting", result)
	}
}

func TestPersistSourceStatusesKeepsUnknownSourceFields(t *testing.T) {
	now := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	service := NewService(ServiceOptions{
		Clock:   func() time.Time { return now },
		Storage: StorageLayout{Root: t.TempDir(), ConfigFileName: "config.json", DraftFileName: "draft.json", SourceProfilesFile: "source-profiles.json"},
		ConfigPolicy: ConfigPolicy{
			DefaultSnapshot:  func() map[string]any { return map[string]any{} },
			SanitizeSnapshot: func(snapshot map[string]any) map[string]any { return snapshot },
		},
	})
	snapshot := map[string]any{"sources": []any{
		map[string]any{"id": "source-1", "name": "kept", "enabled": true, "url": "https://example.com/a.txt", "future_field": "keep-me"},
	}}
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	if err := sources.SaveSourceProfileStoreAt(service.StorageLayout().SourceProfilesPath(), contracts.SourceProfileStore{
		ActiveProfileID: "p1",
		Items: []contracts.SourceProfileItem{{
			ID:      "p1",
			Name:    "active",
			Sources: []contracts.Source{{ID: "source-1", Name: "kept", Kind: "url", URL: "https://example.com/a.txt", Enabled: true}},
		}},
	}, sources.DefaultSourceProfilesSchemaVersion, now); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	if _, err := service.SaveDraft(snapshot); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	if err := service.PersistSourceStatuses([]contracts.SourceStatus{
		{ID: "source-1", LastFetchedAt: "2026-03-01T10:00:00Z", LastFetchedCount: 7, StatusText: "最近抓取成功"},
	}); err != nil {
		t.Fatalf("PersistSourceStatuses() error = %v", err)
	}

	if draftStatus := service.DraftStatus(); !draftStatus.IsNewerThanSaved {
		t.Fatalf("PersistSourceStatuses must not advance saved_at past draft: %#v", draftStatus)
	}

	loaded, err := service.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	items := sourceSnapshotItems(loaded.Snapshot["sources"])
	if len(items) != 1 {
		t.Fatalf("sources = %#v, want one entry", loaded.Snapshot["sources"])
	}
	item := items[0]
	if item["future_field"] != "keep-me" {
		t.Fatalf("unknown field was dropped: %#v", item)
	}
	if got := stringValue(item["last_fetched_at"], ""); got != "2026-03-01T10:00:00Z" {
		t.Fatalf("last_fetched_at = %q, want persisted status", got)
	}
	if got := intValue(item["last_fetched_count"], 0); got != 7 {
		t.Fatalf("last_fetched_count = %d, want 7", got)
	}
	if got := stringValue(item["status_text"], ""); got != "最近抓取成功" {
		t.Fatalf("status_text = %q, want persisted status text", got)
	}
	if got := stringValue(item["url"], ""); got != "https://example.com/a.txt" {
		t.Fatalf("url = %q, want untouched source field", got)
	}
	store, err := sources.LoadSourceProfileStore(service.StorageLayout().SourceProfilesPath(), sources.DefaultSourceProfilesSchemaVersion)
	if err != nil {
		t.Fatalf("LoadSourceProfileStore() error = %v", err)
	}
	if len(store.Items) != 1 || len(store.Items[0].Sources) != 1 {
		t.Fatalf("source profile store = %#v, want 1 profile with 1 source", store)
	}
	synced := store.Items[0].Sources[0]
	if synced.LastFetchedAt != "2026-03-01T10:00:00Z" || synced.LastFetchedCount != 7 || synced.StatusText != "最近抓取成功" {
		t.Fatalf("synced profile source status = %#v", synced)
	}
}

// worker panic 明细只进调试日志，关掉 debug 时用户只能看到“某个 IP 没有结果”。
// 这条走完整探测管线：追踪 worker 里的诊断回调 panic 被 recover 兜住并计数，
// 计数必须变成结果 warnings 里用户能看到的一条说明。
func TestRunProbeWarnsWhenWorkerPanics(t *testing.T) {
	traceServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("colo=SJC\n"))
	}))
	defer traceServer.Close()

	service := NewService(ServiceOptions{
		EventSink: EventSinkFunc(func(context.Context, ProbeEvent) {}),
		ProbeHooks: ProbeExecutionHooks{
			RunTCP: func(*task.Engine) (utils.PingDelaySet, error) { return probeSampleForTest(), nil },
			RunTrace: func(engine *task.Engine, input utils.PingDelaySet) utils.PingDelaySet {
				// 诊断回调在追踪 worker goroutine 里被调用；panic 由 worker 的 recover 兜住并计数。
				engine.SetHooks(task.Hooks{TraceDiagnostic: func(task.TraceDiagnostic) { panic("trace diagnostic boom") }})
				return engine.TestTraceAvailability(input)
			},
		},
		Storage: StorageLayout{Root: t.TempDir()},
	})

	payload := probePayloadForCoreTest("task-worker-panic", t.TempDir())
	payload.AndroidExportURI = ""
	probeConfig := payload.Config["probe"].(map[string]any)
	probeConfig["trace_url"] = traceServer.URL + "/cdn-cgi/trace"
	probeConfig["trace_colo_mode"] = "trace_url"
	probeConfig["trace_cf_colo"] = "AMS" // 服务端给 SJC，触发诊断回调

	result, err := service.RunProbe(payload)
	if err != nil {
		t.Fatal(err)
	}
	warning := ""
	for _, entry := range result.Warnings {
		if strings.Contains(entry, "探测 worker 异常退出") {
			warning = entry
		}
	}
	if !strings.Contains(warning, "1 个") {
		t.Fatalf("warnings = %#v, want one worker panic warning", result.Warnings)
	}
}

func TestRunProbeCancelledInStage3PersistsPartialResultsAndPublishesEvent(t *testing.T) {
	events := make([]ProbeEvent, 0, 16)
	var service *Service
	service = NewService(ServiceOptions{
		EventSink: EventSinkFunc(func(_ context.Context, event ProbeEvent) { events = append(events, event) }),
		ProbeHooks: ProbeExecutionHooks{
			RunTCP:   func(*task.Engine) (utils.PingDelaySet, error) { return probeSampleForTest(), nil },
			RunTrace: func(_ *task.Engine, input utils.PingDelaySet) utils.PingDelaySet { return input },
			RunDownload: func(_ *task.Engine, input utils.PingDelaySet) utils.DownloadSpeedSet {
				service.runtime.Cancel("task-cancel-stage3")
				item := input[0]
				item.DownloadSpeed = 12 * 1024 * 1024
				item.MaxDownloadSpeed = 14 * 1024 * 1024
				item.Colo = "HKG"
				return utils.DownloadSpeedSet{item}
			},
		},
		Storage: StorageLayout{Root: t.TempDir()},
	})

	exportDir := filepath.Join(t.TempDir(), "exports")
	payload := probePayloadForCoreTest("task-cancel-stage3", exportDir)
	probeConfig := payload.Config["probe"].(map[string]any)
	probeConfig["strategy"] = "full"
	probeConfig["disable_download"] = false

	result, err := service.RunProbe(payload)
	if !errors.Is(err, probecore.ErrProbeCanceled) {
		t.Fatalf("err = %v, want ErrProbeCanceled", err)
	}
	if len(result.Results) != 1 || result.FailureStage != probecore.StageDownload {
		t.Fatalf("result = %#v, want 1 partial result in stage3_get", result)
	}
	if _, statErr := os.Stat(result.OutputFile); statErr != nil {
		t.Fatalf("expected partial CSV exported at %q: %v", result.OutputFile, statErr)
	}

	cancelEvent := probeEventForTest(t, events, "probe.cancelled")
	if cancelEvent.Payload["has_partial_results"] != true || cancelEvent.Payload["result_count"] != 1 {
		t.Fatalf("probe.cancelled payload = %#v", cancelEvent.Payload)
	}
	if cancelEvent.Payload["target_path"] != result.OutputFile || cancelEvent.Payload["android_export_uri"] != "content://exports/result.csv" {
		t.Fatalf("probe.cancelled export metadata = %#v", cancelEvent.Payload)
	}

	snapshot, ok, snapErr := service.taskStoreSnapshot("task-cancel-stage3")
	if snapErr != nil || !ok || snapshot.ExportRecord == nil || snapshot.ExportRecord.WrittenCount != 1 || filepath.Join(snapshot.ExportRecord.TargetDir, snapshot.ExportRecord.FileName) != result.OutputFile {
		t.Fatalf("snapshot = %#v, ok=%v, err=%v", snapshot, ok, snapErr)
	}
	page, queryErr := service.QueryTaskResults(contracts.TaskResultsRequest{TaskID: "task-cancel-stage3"})
	if queryErr != nil || page.TotalCount != 1 {
		t.Fatalf("QueryTaskResults = %#v, err=%v", page, queryErr)
	}

	// 验证未落盘 CSV 时 PersistCancelledProbe 不会写入虚构 ExportRecord
	noExportResult := result
	noExportResult.OutputFile = ""
	if err := service.PersistCancelledProbe("task-cancel-no-export", noExportResult); err != nil {
		t.Fatalf("PersistCancelledProbe no-export failed: %v", err)
	}
	if snap, ok, _ := service.taskStoreSnapshot("task-cancel-no-export"); !ok || snap.ExportRecord != nil {
		t.Fatalf("no-export cancelled snapshot should not have ExportRecord: ok=%v, snap=%#v", ok, snap)
	}
}

func TestRunProbeCancelledBeforeStage3DoesNotPersistPartialResults(t *testing.T) {
	events := make([]ProbeEvent, 0, 8)
	var service *Service
	service = NewService(ServiceOptions{
		EventSink: EventSinkFunc(func(_ context.Context, event ProbeEvent) { events = append(events, event) }),
		ProbeHooks: ProbeExecutionHooks{
			RunTCP: func(*task.Engine) (utils.PingDelaySet, error) {
				service.runtime.Cancel("task-cancel-stage1")
				return probeSampleForTest(), nil
			},
			RunTrace: func(_ *task.Engine, _ utils.PingDelaySet) utils.PingDelaySet {
				t.Fatal("RunTrace should not execute after stage1 cancel")
				return nil
			},
		},
		Storage: StorageLayout{Root: t.TempDir()},
	})

	payload := probePayloadForCoreTest("task-cancel-stage1", filepath.Join(t.TempDir(), "exports"))
	payload.AndroidExportURI = ""
	_, err := service.RunProbe(payload)
	if !errors.Is(err, probecore.ErrProbeCanceled) {
		t.Fatalf("err = %v, want ErrProbeCanceled", err)
	}
	cancelEvent := probeEventForTest(t, events, "probe.cancelled")
	if _, exists := cancelEvent.Payload["has_partial_results"]; exists {
		t.Fatalf("stage1 cancel should not include has_partial_results: %#v", cancelEvent.Payload)
	}
	if snap, ok, _ := service.taskStoreSnapshot("task-cancel-stage1"); ok && snap.ExportRecord != nil {
		t.Fatalf("stage1 cancel should not persist export record: %#v", snap.ExportRecord)
	}
	if page, err := service.QueryTaskResults(contracts.TaskResultsRequest{TaskID: "task-cancel-stage1"}); err != nil || page.TotalCount != 0 {
		t.Fatalf("stage1 cancel QueryTaskResults = %#v, err=%v, want 0 rows", page, err)
	}
}

func TestEmitProbeSpeedPayloadIncludesPortAndTestPort(t *testing.T) {
	events := make([]ProbeEvent, 0, 1)
	service := NewService(ServiceOptions{
		Storage:   StorageLayout{Root: t.TempDir()},
		EventSink: EventSinkFunc(func(_ context.Context, event ProbeEvent) { events = append(events, event) }),
	})
	service.emitProbeSpeed("speed-task", task.DownloadSpeedSample{
		IP:              "1.1.1.1",
		Port:            8443,
		Colo:            "NRT",
		CurrentReady:    true,
		CurrentSpeedMBs: 12.5,
		Stage:           "stage3_get",
	})
	event := probeEventForTest(t, events, "probe.speed")
	if event.Payload["port"] != 8443 || event.Payload["test_port"] != 8443 {
		t.Fatalf("speed payload = %#v, want port=8443 test_port=8443", event.Payload)
	}
}
