package webui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/adapters/host"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/runtimecleanup"
)

func (a *App) handleWebUICommand(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !webUIWriteRequestAllowed(w, r) {
		return
	}
	command := strings.ToLower(strings.TrimSpace(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/command/"), "/")))
	if command == "" {
		writeWebUIError(w, http.StatusBadRequest, errors.New("missing command"))
		return
	}
	if command == "runtime.status" && !webUIRuntimeDiagnosticsAllowed(r) {
		result := appcore.NewCommandResult("RUNTIME_DIAGNOSTICS_LOCAL_ONLY", map[string]any{
			"diagnostics_enabled": runtimecleanup.DiagnosticsEnabled(),
			"remote_enabled":      runtimecleanup.DiagnosticsRemoteEnabled(),
			"token_required":      strings.TrimSpace(os.Getenv("CFST_WEBUI_TOKEN")) == "",
		}, i18n.Text("运行时诊断默认只允许本机访问。", "Runtime diagnostics are restricted to localhost by default."), false, nil, nil)
		writeWebUIJSON(w, http.StatusOK, result)
		return
	}
	defer r.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
	if err != nil {
		writeWebUIError(w, http.StatusBadRequest, err)
		return
	}
	if err := validateWebUICommandPayloadPaths(raw); err != nil {
		writeWebUIJSON(w, http.StatusForbidden, appcore.NewCommandResult("WEBUI_PATH_FORBIDDEN", nil, err.Error(), false, nil, nil))
		return
	}
	result := a.Invoke(command, string(raw))
	status := http.StatusOK
	var envelope struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal([]byte(result), &envelope); err == nil && envelope.Code == "WEBUI_PATH_FORBIDDEN" {
		status = http.StatusForbidden
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, result)
}
func (a *App) handleWebUIPlatformCommand(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !webUIWriteRequestAllowed(w, r) {
		return
	}
	command := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/platform/"), "/")
	payload, _, err := readWebUIPayload(r)
	if err != nil {
		writeWebUIError(w, http.StatusBadRequest, err)
		return
	}
	var result any
	switch command {
	case "GetAppInfo":
		result = a.GetAppInfo()
	case "CheckForUpdates":
		result = a.CheckForUpdates(payload)
	case "DownloadAndInstallUpdate":
		if err := validateWebUIMapPaths(payload); err != nil {
			writeWebUIJSON(w, http.StatusForbidden, appcore.NewCommandResult("WEBUI_PATH_FORBIDDEN", nil, err.Error(), false, nil, nil))
			return
		}
		result = a.DownloadAndInstallUpdate(payload)
	case "OpenReleasePage":
		result = appcore.NewCommandResult("RELEASE_OPENED", map[string]any{"release_url": host.ReleasePageURL}, i18n.Text("已准备打开发行页。", "Ready to open release page."), true, nil, nil)
	case "OpenLogDirectory":
		result = a.OpenLogDirectory(payload)
	default:
		writeWebUIJSON(w, http.StatusNotFound, appcore.NewCommandResult("PLATFORM_COMMAND_UNKNOWN", nil, fmt.Sprintf("unknown platform command: %s", command), false, nil, nil))
		return
	}
	writeWebUIJSON(w, http.StatusOK, result)
}

func readWebUIPayload(r *http.Request) (map[string]any, []byte, error) {
	defer r.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
	if err != nil {
		return nil, nil, err
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return map[string]any{}, raw, nil
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, raw, err
	}
	return payload, raw, nil
}

func (a *App) handleWebUIProbeEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	lastEventID := strings.TrimSpace(r.Header.Get("Last-Event-ID"))
	if lastEventID == "" {
		lastEventID = strings.TrimSpace(r.URL.Query().Get("last_event_id"))
	}
	ch, replay, unsubscribe := a.eventHub.subscribeAfter(lastEventID)
	defer unsubscribe()
	if _, err := fmt.Fprint(w, ": connected\n\n"); err != nil {
		return
	}
	flusher.Flush()
	writeEvent := func(event appcore.ProbeEvent) bool {
		raw, err := json.Marshal(event)
		if err != nil {
			return true
		}
		if _, err := fmt.Fprintf(w, "id: %s\ndata: %s\n\n", encodeWebUIEventID(event), raw); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	for _, event := range replay {
		if !writeEvent(event) {
			return
		}
	}

	for {
		select {
		case event, ok := <-ch:
			if !ok {
				return
			}
			if !writeEvent(event) {
				return
			}
		case <-r.Context().Done():
			return
		}
	}
}

func (a *App) handleWebUIFileList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	directory, target, err := openWebUIAllowedPath(r.URL.Query().Get("path"))
	if err != nil {
		writeWebUIError(w, http.StatusBadRequest, err)
		return
	}
	defer directory.Close()
	entries, err := directory.ReadDir(-1)
	if err != nil {
		writeWebUIError(w, http.StatusBadRequest, err)
		return
	}
	files := make([]webUIFileEntry, 0, len(entries))
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, webUIFileEntry{
			IsDir:   entry.IsDir(),
			ModTime: info.ModTime().Format(time.RFC3339),
			Name:    entry.Name(),
			Path:    filepath.Join(target, entry.Name()),
			Size:    info.Size(),
		})
	}
	slices.SortFunc(files, func(a, b webUIFileEntry) int {
		if a.IsDir != b.IsDir {
			if a.IsDir {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	writeWebUIJSON(w, http.StatusOK, map[string]any{
		"entries": files,
		"path":    target,
		"roots":   webUIAllowedRoots(),
	})
}

func (a *App) handleWebUIFileDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	file, target, err := openWebUIAllowedPath(r.URL.Query().Get("path"))
	if err != nil {
		writeWebUIError(w, http.StatusBadRequest, err)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		writeWebUIError(w, http.StatusBadRequest, err)
		return
	}
	if info.IsDir() {
		writeWebUIError(w, http.StatusBadRequest, errors.New(i18n.Text("不能下载目录", "Cannot download a directory")))
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(target)))
	http.ServeContent(w, r, filepath.Base(target), info.ModTime(), file)
}

func openWebUIAllowedPath(rawPath string) (*os.File, string, error) {
	roots := webUIAllowedRoots()
	if len(roots) == 0 {
		return nil, "", errors.New(i18n.Text("未配置 WebUI 可访问目录", "No WebUI accessible directories configured"))
	}
	if strings.TrimSpace(rawPath) == "" {
		rawPath = roots[0]
	}
	target, err := filepath.Abs(filepath.Clean(rawPath))
	if err != nil {
		return nil, "", err
	}
	var openErr error
	for _, root := range roots {
		rel, err := filepath.Rel(root, target)
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		// Open through the root so symlinks and concurrent renames cannot escape it.
		file, err := os.OpenInRoot(root, rel)
		if err == nil {
			return file, target, nil
		}
		openErr = err
	}
	if openErr != nil {
		return nil, "", openErr
	}
	return nil, "", errors.New(i18n.Textf("路径不在 WebUI 允许访问范围内: %s", "Path is outside WebUI allowed directories: %s", rawPath))
}

func webUIAllowedRoots() []string {
	values := []string{"/data", host.StorageRoot()}
	values = append(values, strings.FieldsFunc(os.Getenv("CFST_WEBUI_ALLOWED_ROOTS"), func(r rune) bool {
		return r == ',' || r == os.PathListSeparator
	})...)
	seen := make(map[string]struct{})
	roots := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		abs, err := filepath.Abs(filepath.Clean(value))
		if err != nil {
			continue
		}
		if _, ok := seen[abs]; ok {
			continue
		}
		seen[abs] = struct{}{}
		roots = append(roots, abs)
	}
	return roots
}
