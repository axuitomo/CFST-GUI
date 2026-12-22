package utils

import (
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type failingDebugLogWriter struct{}

func (failingDebugLogWriter) Write(_ []byte) (int, error) {
	return 0, errors.New("stdout is unavailable")
}

func TestDebugLoggersKeepFilesAndTaskContextsIsolated(t *testing.T) {
	paths := []string{
		filepath.Join(t.TempDir(), "first.log"),
		filepath.Join(t.TempDir(), "second.log"),
	}
	loggers := []*DebugLogger{NewDebugLogger(), NewDebugLogger()}
	for index, logger := range loggers {
		logger.console = io.Discard
		if _, err := logger.Configure(true, paths[index]); err != nil {
			t.Fatal(err)
		}
		logger.SetContext([]string{"task-first", "task-second"}[index])
	}

	var wg sync.WaitGroup
	for index, logger := range loggers {
		index, logger := index, logger
		wg.Add(1)
		go func() {
			defer wg.Done()
			for sequence := range 25 {
				logger.Event("probe.progress", map[string]any{"sequence": sequence})
			}
			if err := logger.Close(); err != nil {
				t.Errorf("close logger %d: %v", index, err)
			}
		}()
	}
	wg.Wait()

	for index, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		ownTask := []string{"task-first", "task-second"}[index]
		otherTask := []string{"task-second", "task-first"}[index]
		if strings.Count(string(raw), ownTask) != 25 || strings.Contains(string(raw), otherTask) {
			t.Fatalf("logger %d output mixed task contexts: %s", index, raw)
		}
	}
}

func TestAppendErrorLogRotatesWithSharedRotator(t *testing.T) {
	path := filepath.Join(t.TempDir(), "error-log.txt")
	config := LogRotationConfig{MaxFileSize: 1, MaxFileCount: 2}
	if err := AppendErrorLogWithRotation(path, "first", nil, config); err != nil {
		t.Fatal(err)
	}
	if err := AppendErrorLogWithRotation(path, "second", nil, config); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	rotated := 0
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "error-log.") && entry.Name() != "error-log.txt" {
			rotated++
		}
	}
	if rotated != 1 {
		t.Fatalf("rotated error logs = %d, want 1", rotated)
	}
}

func TestDebugLoggerRotatesSynchronouslyOnEvent(t *testing.T) {
	logger := NewDebugLogger()
	logger.console = io.Discard
	logger.SetRotationConfig(LogRotationConfig{MaxFileSize: 1, MaxFileCount: 5})
	path := filepath.Join(t.TempDir(), "cfip-log.txt")
	if _, err := logger.Configure(true, path); err != nil {
		t.Fatal(err)
	}
	logger.Event("probe.start", map[string]any{"message": "rotate now"})
	archives, err := filepath.Glob(filepath.Join(filepath.Dir(path), "cfip-log.*.txt.gz"))
	if err != nil {
		t.Fatal(err)
	}
	if len(archives) != 1 {
		t.Fatalf("archives immediately after Event = %v, want 1", archives)
	}
	info, err := os.Stat(archives[0])
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Fatal("rotated archive is empty")
	}
	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestDefaultLogRotationConfigAndStartRotationThreshold(t *testing.T) {
	defaults := defaultLogRotationConfig()
	if defaults.MaxFileSize != 5*1024*1024 || defaults.MaxFileCount != 2 {
		t.Fatalf("defaultLogRotationConfig = %+v, want 5 MiB and 2 archives (3 total incl. active)", defaults)
	}
	now := time.Date(2026, time.December, 22, 10, 0, 0, 0, time.Local)
	dir := t.TempDir()
	path := filepath.Join(dir, "cfip-log.txt")
	if err := os.WriteFile(path, []byte("small\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(path, now, now)
	logger := NewDebugLogger()
	logger.console = io.Discard
	logger.clock = func() time.Time { return now }
	if _, err := logger.Configure(true, path); err != nil {
		t.Fatal(err)
	}
	_ = logger.Close()
	if archives, _ := filepath.Glob(filepath.Join(dir, "cfip-log.*.txt*")); len(archives) != 0 {
		t.Fatalf("small same-day log should not rotate on start: %v", archives)
	}
	// Yesterday's log should rotate on start and compress to .gz.
	yesterday := now.Add(-24 * time.Hour)
	_ = os.Chtimes(path, yesterday, yesterday)
	if _, err := logger.Configure(true, path); err != nil {
		t.Fatal(err)
	}
	_ = logger.Close()
	if archives, _ := filepath.Glob(filepath.Join(dir, "cfip-log.*.txt.gz")); len(archives) != 1 {
		t.Fatalf("expected 1 compressed archive after day change, got %v", archives)
	}
}

func TestDebugEventWritesJSONLAndRedactsSensitiveFields(t *testing.T) {
	logger := NewDebugLogger()
	logger.console = io.Discard
	logPath := filepath.Join(t.TempDir(), "cfip-log.txt")
	if _, err := logger.Configure(true, logPath); err != nil {
		t.Fatalf("ConfigureDebugLog returned error: %v", err)
	}
	logger.SetContext("task-redaction")

	logger.Event("probe.start", map[string]any{
		"config": map[string]any{
			"api_token": "secret-token",
			"url":       "https://example.com/file?token=query-secret&ok=1",
		},
		"headers": map[string]string{
			"Authorization": "Bearer header-secret",
			"Host":          "example.com",
		},
		"message": "Authorization Bearer inline-secret-token",
	})
	if err := logger.Close(); err != nil {
		t.Fatalf("CloseDebugLog returned error: %v", err)
	}

	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("ReadFile returned error: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 1 {
		t.Fatalf("log line count = %d, want 1: %q", len(lines), string(raw))
	}

	var entry map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &entry); err != nil {
		t.Fatalf("log line is not JSON: %v\n%s", err, lines[0])
	}
	if entry["event"] != "probe.start" {
		t.Fatalf("event = %v, want probe.start", entry["event"])
	}
	if entry["task_id"] != "task-redaction" {
		t.Fatalf("task_id = %v, want task-redaction", entry["task_id"])
	}
	if strings.Contains(lines[0], "secret-token") || strings.Contains(lines[0], "header-secret") || strings.Contains(lines[0], "inline-secret-token") || strings.Contains(lines[0], "query-secret") {
		t.Fatalf("log line leaked a sensitive value: %s", lines[0])
	}

	config, ok := entry["config"].(map[string]any)
	if !ok {
		t.Fatalf("config field has type %T, want object", entry["config"])
	}
	if config["api_token"] != redactedValue {
		t.Fatalf("api_token = %v, want %s", config["api_token"], redactedValue)
	}
	redactedURL, err := url.Parse(config["url"].(string))
	if err != nil {
		t.Fatalf("redacted URL did not parse: %v", err)
	}
	if redactedURL.Query().Get("token") != redactedValue {
		t.Fatalf("token query = %q, want %q", redactedURL.Query().Get("token"), redactedValue)
	}
}

func TestDebugEventWritesFileWhenConsoleWriterFails(t *testing.T) {
	logger := NewDebugLogger()
	logger.console = failingDebugLogWriter{}
	logPath := filepath.Join(t.TempDir(), "cfip-log.txt")
	if _, err := logger.Configure(true, logPath); err != nil {
		t.Fatalf("ConfigureDebugLog returned error: %v", err)
	}

	logger.Event("probe.start", map[string]any{
		"message": "file write should not depend on stdout",
	})
	if err := logger.Close(); err != nil {
		t.Fatalf("CloseDebugLog returned error: %v", err)
	}

	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("ReadFile returned error: %v", err)
	}
	if !strings.Contains(string(raw), `"event":"probe.start"`) {
		t.Fatalf("log file was not written after console failure: %q", string(raw))
	}
}

func TestDebugEventWritesFreeformAndRedactsSensitiveFields(t *testing.T) {
	logger := NewDebugLogger()
	logger.console = io.Discard
	logPath := filepath.Join(t.TempDir(), "cfip-log.txt")
	if _, err := logger.Configure(true, logPath, DebugLogModeFreeform, "{ts} {event} task={task_id} stage={stage} missing={missing} config={config} {message}"); err != nil {
		t.Fatalf("ConfigureDebugLog returned error: %v", err)
	}
	logger.SetContext("task-freeform")

	logger.Event("probe.start", map[string]any{
		"config": map[string]any{
			"api_token": "secret-token",
			"url":       "https://example.com/file?token=query-secret&ok=1",
		},
		"message": "Authorization Bearer inline-secret-token",
		"stage":   "stage0_pool",
	})
	if err := logger.Close(); err != nil {
		t.Fatalf("CloseDebugLog returned error: %v", err)
	}

	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("ReadFile returned error: %v", err)
	}
	line := strings.TrimSpace(string(raw))
	if !strings.Contains(line, "probe.start task=task-freeform stage=stage0_pool missing= ") {
		t.Fatalf("freeform line = %q, want event, task_id, stage and empty missing field", line)
	}
	if !strings.Contains(line, "api_token") || !strings.Contains(line, redactedValue) || !strings.Contains(line, "%3Credacted%3E") {
		t.Fatalf("freeform line did not include redacted config JSON: %s", line)
	}
	if strings.Contains(line, "secret-token") || strings.Contains(line, "inline-secret-token") || strings.Contains(line, "query-secret") {
		t.Fatalf("freeform line leaked a sensitive value: %s", line)
	}
}

func TestDebugEventSimpleVerbosityFiltersDetailedEvents(t *testing.T) {
	logger := NewDebugLogger()
	logger.console = io.Discard
	logPath := filepath.Join(t.TempDir(), "cfip-log.txt")
	if _, err := logger.Configure(true, logPath, DebugLogModeStructured, "", DebugLogVerbositySimple); err != nil {
		t.Fatalf("ConfigureDebugLog returned error: %v", err)
	}

	logger.Event("probe.start", map[string]any{"message": "start"})
	logger.Event("stage.start", map[string]any{"stage": "stage1_tcp"})
	logger.Event("stage.detail", map[string]any{"stage": "stage1_tcp", "message": "detail"})
	logger.Event("stage.complete", map[string]any{"stage": "stage1_tcp"})
	logger.Event("probe.export", map[string]any{"message": "export"})
	logger.Event("probe.complete", map[string]any{"message": "complete"})
	logger.Event("probe.failed", map[string]any{"message": "failed"})
	if err := logger.Close(); err != nil {
		t.Fatalf("CloseDebugLog returned error: %v", err)
	}

	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("ReadFile returned error: %v", err)
	}
	text := string(raw)
	for _, event := range []string{"probe.start", "stage.complete", "probe.export", "probe.complete", "probe.failed"} {
		if !strings.Contains(text, `"event":"`+event+`"`) {
			t.Fatalf("simple log missing %s: %s", event, text)
		}
	}
	for _, event := range []string{"stage.start", "stage.detail"} {
		if strings.Contains(text, `"event":"`+event+`"`) {
			t.Fatalf("simple log included %s: %s", event, text)
		}
	}
}

func TestAppendErrorLogCreatesJSONLAndRedactsSensitiveFields(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "logs", "error-log.txt")
	telegramToken := "123456789:" + "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghi"

	if err := AppendErrorLog(logPath, "probe.failed", map[string]any{
		"api_token": "secret-token",
		"headers": map[string]string{
			"Authorization": "Bearer header-secret",
			"Host":          "example.com",
		},
		"message":        "failed with Bearer inline-secret-token at https://api.telegram.org/bot" + telegramToken + "/sendMessage",
		"stage":          "stage1_tcp",
		"task_id":        "task-error-log",
		"debug_log_path": filepath.Join("logs", "cfip-log.txt"),
	}); err != nil {
		t.Fatalf("AppendErrorLog returned error: %v", err)
	}
	if err := AppendErrorLog(logPath, "desktop.snapshot.persist_failed", map[string]any{
		"message":      "snapshot failed",
		"source_event": "probe.completed",
		"task_id":      "task-error-log",
	}); err != nil {
		t.Fatalf("second AppendErrorLog returned error: %v", err)
	}

	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("ReadFile returned error: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("line count = %d, want 2: %q", len(lines), string(raw))
	}
	if strings.Contains(string(raw), "secret-token") || strings.Contains(string(raw), "header-secret") || strings.Contains(string(raw), "inline-secret-token") || strings.Contains(string(raw), telegramToken) {
		t.Fatalf("error log leaked a sensitive value: %s", string(raw))
	}

	var first map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatalf("first line is not JSON: %v", err)
	}
	if first["event"] != "probe.failed" || first["level"] != "error" {
		t.Fatalf("first entry = %#v, want probe.failed error", first)
	}
	if first["api_token"] != redactedValue {
		t.Fatalf("api_token = %v, want %s", first["api_token"], redactedValue)
	}
	if first["debug_log_path"] != filepath.Join("logs", "cfip-log.txt") {
		t.Fatalf("debug_log_path = %v", first["debug_log_path"])
	}
}

func TestRedactSensitiveTextConsumesTelegramTokenEndingInHyphen(t *testing.T) {
	telegramToken := "123456789:" + "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefgh-"
	value := "https://api.telegram.org/bot" + telegramToken + "/sendMessage"
	redacted := RedactSensitiveText(value)
	if strings.Contains(redacted, telegramToken) || strings.Contains(redacted, "<redacted>-") {
		t.Fatalf("redacted text retained Telegram token suffix: %q", redacted)
	}
	if redacted != "https://api.telegram.org/bot<redacted>/sendMessage" {
		t.Fatalf("redacted text = %q", redacted)
	}
}

func TestRedactSensitiveTextCoversEmbeddedQueriesJSONAndBasicAuth(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		secret string
	}{
		{"query_api_key", "GET https://example.com/api?api_key=secret-query&x=1", "secret-query"},
		{"query_access_token", "https://example.com/hook?access_token=secret-access", "secret-access"},
		{"json_camel_case", `{"apiToken":"secret-json","name":"ok"}`, "secret-json"},
		{"basic_auth_header", "Authorization: Basic dXNlcjpwYXNzd29yZA==", "dXNlcjpwYXNzd29yZA=="},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			redacted := RedactSensitiveText(tc.input)
			if strings.Contains(redacted, tc.secret) {
				t.Fatalf("redacted text leaked secret: %q", redacted)
			}
			if !strings.Contains(strings.ToLower(redacted), "redacted") {
				t.Fatalf("redacted text missing marker: %q", redacted)
			}
		})
	}
}

func TestDebugEventRedactsCamelCaseSecretKeys(t *testing.T) {
	logger := NewDebugLogger()
	logger.console = io.Discard
	logPath := filepath.Join(t.TempDir(), "cfip-log.txt")
	if _, err := logger.Configure(true, logPath); err != nil {
		t.Fatal(err)
	}
	logger.Event("probe.start", map[string]any{
		"apiToken":  "secret-camel-token",
		"apiKey":    "secret-camel-key",
		"apiSecret": "secret-camel-secret",
	})
	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"secret-camel-token", "secret-camel-key", "secret-camel-secret"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("debug log leaked %q: %s", secret, raw)
		}
	}
}
