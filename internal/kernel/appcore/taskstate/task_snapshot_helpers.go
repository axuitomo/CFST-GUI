package taskstate

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
)

func splitTaskExportPath(targetPath string) (string, string) {
	normalized := strings.ReplaceAll(targetPath, "\\", "/")
	fileName := filepath.Base(normalized)
	if fileName == "." || fileName == "/" {
		fileName = ""
	}
	targetDir := strings.TrimSuffix(normalized, "/"+fileName)
	if strings.Contains(targetPath, "\\") {
		targetDir = strings.ReplaceAll(targetDir, "/", "\\")
	}
	return fileName, targetDir
}

func isTerminalTaskSnapshotStatus(status string) bool {
	switch strings.TrimSpace(status) {
	case "cancelled", "completed", "failed", "no_results":
		return true
	default:
		return false
	}
}

func taskSnapshotFirst(values ...any) any {
	for _, value := range values {
		if value != nil {
			return value
		}
	}
	return nil
}

func taskSnapshotString(value any) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return strings.TrimSpace(strings.Trim(string(mustTaskSnapshotJSON(value)), `"`))
}

func mustTaskSnapshotJSON(value any) []byte {
	raw, _ := json.Marshal(value)
	return raw
}

func taskSnapshotInt(value any, fallback int) int {
	switch typed := value.(type) {
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	case json.Number:
		parsed, err := strconv.Atoi(typed.String())
		if err == nil {
			return parsed
		}
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(typed))
		if err == nil {
			return parsed
		}
	}
	return fallback
}

func taskSnapshotBool(value any, fallback bool) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		parsed, err := strconv.ParseBool(strings.TrimSpace(typed))
		if err == nil {
			return parsed
		}
	}
	return fallback
}
