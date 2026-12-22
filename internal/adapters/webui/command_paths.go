package webui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/adapters/host"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

var webUITopLevelPathKeys = []string{
	"path",
	"target_path",
	"targetPath",
	"target_dir",
	"targetDir",
	"temp_file_path",
	"tempFilePath",
	"source_path",
	"sourcePath",
	"export_path",
	"exportPath",
	"download_dir",
	"downloadDir",
}

func validateWebUICommandPayloadPaths(raw []byte) error {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(trimmed), &payload); err != nil || payload == nil {
		return nil
	}
	return validateWebUIMapPaths(payload)
}

func validateWebUIMapPaths(payload map[string]any) error {
	if len(payload) == 0 {
		return nil
	}
	roots := webUIAllowedRoots()
	for _, key := range webUITopLevelPathKeys {
		if value, ok := payload[key].(string); ok {
			if err := validateWebUIAllowedPath(value, roots); err != nil {
				return err
			}
		}
	}
	if err := validateWebUISource(payload["source"], roots); err != nil {
		return err
	}
	if err := validateWebUISourceList(payload["sources"], roots); err != nil {
		return err
	}
	for _, key := range []string{"profile", "source_profile", "sourceProfile"} {
		if m, ok := payload[key].(map[string]any); ok {
			if err := validateWebUISourceList(m["sources"], roots); err != nil {
				return err
			}
		}
	}
	for _, key := range []string{"source_profiles", "sourceProfiles", "store", "profiles"} {
		if err := validateWebUIProfileCollection(payload[key], roots); err != nil {
			return err
		}
	}
	if err := validateWebUIConfigSnapshot(payload, roots); err != nil {
		return err
	}
	for _, key := range []string{"config", "config_snapshot", "configSnapshot", "snapshot", "draft", "current_config_snapshot", "currentConfigSnapshot", "backup_config_snapshot", "backupConfigSnapshot"} {
		if snapshot, ok := payload[key].(map[string]any); ok {
			if err := validateWebUIConfigSnapshot(snapshot, roots); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateWebUIConfigSnapshot(snapshot map[string]any, roots []string) error {
	if len(snapshot) == 0 {
		return nil
	}
	if exportCfg, ok := snapshot["export"].(map[string]any); ok {
		for _, key := range []string{"target_dir", "targetDir", "target_path", "targetPath", "path"} {
			if value, ok := exportCfg[key].(string); ok {
				if err := validateWebUIAllowedPath(value, roots); err != nil {
					return err
				}
			}
		}
	}
	if probeCfg, ok := snapshot["probe"].(map[string]any); ok {
		for _, key := range []string{"output_file", "outputFile"} {
			if value, ok := probeCfg[key].(string); ok {
				trimmed := strings.TrimSpace(value)
				if trimmed == "" {
					continue
				}
				candidate := trimmed
				if !filepath.IsAbs(candidate) && filepath.VolumeName(candidate) == "" && !strings.ContainsAny(candidate, "/\\") {
					if trimmed == "." || trimmed == ".." {
						return errors.New(i18n.Textf("路径不在 WebUI 允许访问范围内: %s", "Path is outside WebUI allowed directories: %s", value))
					}
					// Resolve legacy bare output filenames under the allowed export root.
					candidate = filepath.Join(host.StorageRoot(), "exports", trimmed)
				}
				if err := validateWebUIAllowedPath(candidate, roots); err != nil {
					return err
				}
			}
		}
	}
	return validateWebUISourceList(snapshot["sources"], roots)
}

func validateWebUIArchiveImport(snapshot map[string]any, profiles contracts.SourceProfileStore) error {
	roots := webUIAllowedRoots()
	if err := validateWebUIConfigSnapshot(snapshot, roots); err != nil {
		return err
	}
	for _, item := range profiles.Items {
		for _, source := range item.Sources {
			if err := validateWebUIAllowedPath(source.Path, roots); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateWebUIProfileCollection(value any, roots []string) error {
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			if m, ok := item.(map[string]any); ok {
				if err := validateWebUISourceList(m["sources"], roots); err != nil {
					return err
				}
			}
		}
	case []map[string]any:
		for _, item := range typed {
			if err := validateWebUISourceList(item["sources"], roots); err != nil {
				return err
			}
		}
	case map[string]any:
		if err := validateWebUISourceList(typed["sources"], roots); err != nil {
			return err
		}
		for _, key := range []string{"items", "profiles"} {
			if err := validateWebUIProfileCollection(typed[key], roots); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateWebUISourceList(value any, roots []string) error {
	switch items := value.(type) {
	case []any:
		for _, item := range items {
			if err := validateWebUISource(item, roots); err != nil {
				return err
			}
		}
	case []map[string]any:
		for _, item := range items {
			if err := validateWebUISource(item, roots); err != nil {
				return err
			}
		}
	case []contracts.Source:
		for _, item := range items {
			if err := validateWebUIAllowedPath(item.Path, roots); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateWebUISource(value any, roots []string) error {
	switch source := value.(type) {
	case map[string]any:
		kind := webUISourceKind(source)
		if kind != "" && kind != "file" {
			return nil
		}
		if sourcePath, ok := source["path"].(string); ok {
			return validateWebUIAllowedPath(sourcePath, roots)
		}
	case contracts.Source:
		kind := strings.ToLower(strings.TrimSpace(source.Kind))
		if kind != "" && kind != "file" {
			return nil
		}
		return validateWebUIAllowedPath(source.Path, roots)
	}
	return nil
}

func webUISourceKind(source map[string]any) string {
	if raw, ok := source["kind"].(string); ok && strings.TrimSpace(raw) != "" {
		return strings.ToLower(strings.TrimSpace(raw))
	}
	if raw, ok := source["type"].(string); ok && strings.TrimSpace(raw) != "" {
		return strings.ToLower(strings.TrimSpace(raw))
	}
	return ""
}

func validateWebUIAllowedPath(rawPath string, roots []string) error {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "content://") {
		return errors.New(i18n.Textf("路径不在 WebUI 允许访问范围内: %s", "Path is outside WebUI allowed directories: %s", rawPath))
	}
	if len(roots) == 0 {
		return errors.New(i18n.Text("未配置 WebUI 可访问目录", "No WebUI accessible directories configured"))
	}
	absTarget, err := filepath.Abs(filepath.Clean(trimmed))
	if err != nil {
		return err
	}
	resolvedTarget, err := resolvePathThroughExistingAncestor(absTarget)
	if err != nil {
		return err
	}
	for _, root := range roots {
		resolvedRoot, rootErr := resolvePathThroughExistingAncestor(root)
		if rootErr != nil {
			continue
		}
		if isWithinWebUIRoot(resolvedRoot, resolvedTarget) {
			return nil
		}
	}
	return errors.New(i18n.Textf("路径不在 WebUI 允许访问范围内: %s", "Path is outside WebUI allowed directories: %s", rawPath))
}

func isWithinWebUIRoot(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel == "." || filepath.IsLocal(rel)
}

func resolvePathThroughExistingAncestor(target string) (string, error) {
	clean := filepath.Clean(target)
	var suffix []string
	curr := clean
	for {
		_, err := os.Lstat(curr)
		if err == nil {
			resolved, evalErr := filepath.EvalSymlinks(curr)
			if evalErr != nil {
				return "", evalErr
			}
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			return resolved, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(curr)
		if parent == curr {
			return clean, nil
		}
		suffix = append(suffix, filepath.Base(curr))
		curr = parent
	}
}
