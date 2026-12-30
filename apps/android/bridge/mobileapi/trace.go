package mobileapi

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore"
	configvalue "github.com/axuitomo/CFST-GUI/internal/kernel/domain/config"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

// bridgeTraceMaxFileSize / bridgeTraceMaxArchives bound disk usage of the trace
// file. The file rotates at MaxFileSize and at most MaxArchives rotated archives
// are kept alongside the active file.
const (
	bridgeTraceMaxFileSize = 2 * 1024 * 1024
	bridgeTraceMaxArchives = 3
)

// bridgeTraceMu serializes append + rotation across all Service instances in the
// process. bridgeTraceCompressMu serializes gzip compression and archive pruning
// outside bridgeTraceMu so trace writers never block on compression I/O.
var (
	bridgeTraceMu         sync.Mutex
	bridgeTraceCompressMu sync.Mutex
)

// trace records one JSONL bridge-trace entry to <runtimeDir>/logs/bridge-debug.log.
//
// The trace is deliberately gated on Init having set a real baseDir:
//   - On Android, CfstRuntime.ensureInitialized always calls Init, so traces land
//     under the app private runtime directory and are exportable via debug.export.
//   - Unit/contract tests that invoke the Service without Init produce no files,
//     keeping test runs free of side effects on the developer machine.
//
// trace is a best-effort, weak-failure path: any write error is swallowed and must
// never break the main command or event flow.
func (s *Service) trace(event string, fields map[string]any) {
	s.stateMu.Lock()
	baseDir := s.baseDir
	s.stateMu.Unlock()
	if strings.TrimSpace(baseDir) == "" {
		return
	}
	path := filepath.Join(baseDir, "logs", "bridge-debug.log")
	if event = traceIdentifier(event); event == "" {
		event = "bridge.trace"
	}
	entry := map[string]any{
		"event": event,
		"level": "trace",
		"ts":    time.Now().Format(time.RFC3339Nano),
	}
	// Only bounded identifiers and outcome counters may cross into diagnostics.
	for key, value := range fields {
		switch key {
		case "source", "command", "code", "task_id", "source_event", "action", "error_type":
			if text, ok := value.(string); ok && traceIdentifier(text) != "" {
				entry[key] = text
			}
		case "ok":
			if flag, ok := value.(bool); ok {
				entry[key] = flag
			}
		case "seq", "duration_ms":
			switch value.(type) {
			case int, int64, float64:
				entry[key] = value
			}
		}
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return
	}
	line := utils.RedactSensitiveText(string(raw))

	var archiveToCompress string
	bridgeTraceMu.Lock()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		bridgeTraceMu.Unlock()
		return
	}
	if info, statErr := os.Stat(path); statErr == nil && info.Size() >= bridgeTraceMaxFileSize {
		archive := fmt.Sprintf("%s.%s-%d.log", strings.TrimSuffix(path, filepath.Ext(path)), time.Now().Format("20060102-150405"), time.Now().UnixNano())
		if os.Rename(path, archive) == nil {
			archiveToCompress = archive
		}
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err == nil {
		_, _ = file.Write(append([]byte(line), '\n'))
		_ = file.Close()
	}
	bridgeTraceMu.Unlock()

	if archiveToCompress != "" {
		bridgeTraceCompressMu.Lock()
		utils.CompressRotatedLog(archiveToCompress)
		cleanupBridgeTraceArchives(filepath.Dir(path), "bridge-debug")
		bridgeTraceCompressMu.Unlock()
	}
}

// recordBridgeTrace is the "bridge.trace" command handler. It lets the Kotlin
// plugin and the frontend funnel their own layer observations into the single
// Go-owned trace sink, so all three producers write one file with one rotation
// and one redaction policy.
func (s *Service) recordBridgeTrace(payload map[string]any) string {
	event := strings.TrimSpace(configvalue.String(payload["event"], ""))
	if event == "" {
		event = "bridge.trace"
	}
	fields := make(map[string]any, len(payload))
	for key, value := range payload {
		if key == "event" {
			continue
		}
		fields[key] = value
	}
	s.trace(event, fields)
	return encodeCommand(appcore.NewCommandResult("BRIDGE_TRACE_OK", map[string]any{"event": event}, i18n.Text("桥接追踪已记录。", "Bridge trace recorded."), true, nil, nil))
}

func traceIdentifier(value string) string {
	if len(value) == 0 || len(value) > 128 {
		return ""
	}
	for _, c := range value {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && !strings.ContainsRune("_.:-()", c) {
			return ""
		}
	}
	return value
}

func cleanupBridgeTraceArchives(dir, base string) {
	plain, _ := filepath.Glob(filepath.Join(dir, base+".*.log"))
	compressed, _ := filepath.Glob(filepath.Join(dir, base+".*.log.gz"))
	matches := append(plain, compressed...)
	sort.Strings(matches)
	if len(matches) <= bridgeTraceMaxArchives {
		return
	}
	for i := 0; i < len(matches)-bridgeTraceMaxArchives; i++ {
		_ = os.Remove(matches[i])
	}
}
