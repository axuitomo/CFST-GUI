package webui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/adapters/host"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

var errWebUIPathForbidden = errors.New("path is outside WebUI allowed directories")

type webUIPathForbiddenError struct {
	message string
}

func (e webUIPathForbiddenError) Error() string { return e.message }
func (e webUIPathForbiddenError) Unwrap() error { return errWebUIPathForbidden }

func newWebUIPathForbiddenError(message string) error {
	return webUIPathForbiddenError{message: message}
}

type webUIResolvedRoot struct {
	abs      string
	resolved string
}

func resolveWebUIAllowedRoots(roots []string) []webUIResolvedRoot {
	out := make([]webUIResolvedRoot, 0, len(roots))
	for _, root := range roots {
		absRoot, err := filepath.Abs(filepath.Clean(root))
		if err != nil {
			continue
		}
		resolvedRoot, err := resolvePathThroughExistingAncestor(absRoot)
		if err != nil {
			continue
		}
		out = append(out, webUIResolvedRoot{abs: absRoot, resolved: resolvedRoot})
	}
	return out
}

func matchesAnyWebUIRoot(absTarget string, roots []webUIResolvedRoot) bool {
	for _, root := range roots {
		if isWithinWebUIRoot(root.abs, absTarget) || isWithinWebUIRoot(root.resolved, absTarget) {
			return true
		}
	}
	return false
}

func matchWebUIKey(key string, names ...string) bool {
	for _, name := range names {
		if strings.EqualFold(key, name) {
			return true
		}
	}
	return false
}

var webUITopLevelPathKeys = []string{
	"path",
	"target_path",
	"targetpath",
	"target_dir",
	"targetdir",
	"temp_file_path",
	"tempfilepath",
	"source_path",
	"sourcepath",
	"export_path",
	"exportpath",
	"download_dir",
	"downloaddir",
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
	// Match keys with EqualFold so Unicode simple-folding keys (e.g. \u017f, \u212a)
	// cannot bypass validation before encoding/json decodes into Go structs.
	for key, val := range payload {
		if matchWebUIKey(key, webUITopLevelPathKeys...) {
			if value, ok := val.(string); ok {
				if err := validateWebUIAllowedPath(value, roots); err != nil {
					return err
				}
			}
		}
		switch {
		case matchWebUIKey(key, "source"):
			if err := validateWebUISource(val, roots); err != nil {
				return err
			}
		case matchWebUIKey(key, "profile", "source_profile", "sourceprofile"):
			if m, ok := val.(map[string]any); ok {
				if err := validateWebUIProfileObject(m, roots); err != nil {
					return err
				}
			}
		case matchWebUIKey(key, "source_profiles", "sourceprofiles", "store", "profiles"):
			if err := validateWebUIProfileCollection(val, roots); err != nil {
				return err
			}
		case matchWebUIKey(key, "config", "config_snapshot", "configsnapshot", "snapshot", "draft", "current_config_snapshot", "currentconfigsnapshot", "backup_config_snapshot", "backupconfigsnapshot"):
			if snapshot, ok := val.(map[string]any); ok {
				if err := validateWebUIConfigSnapshot(snapshot, roots); err != nil {
					return err
				}
			}
		}
	}
	return validateWebUIConfigSnapshot(payload, roots)
}

func validateWebUIConfigSnapshot(snapshot map[string]any, roots []string) error {
	if len(snapshot) == 0 {
		return nil
	}
	for key, val := range snapshot {
		switch {
		case matchWebUIKey(key, "export"):
			if exportCfg, ok := val.(map[string]any); ok {
				for eKey, eVal := range exportCfg {
					if matchWebUIKey(eKey, "target_dir", "targetdir", "target_path", "targetpath", "path") {
						if value, ok := eVal.(string); ok {
							if err := validateWebUIAllowedPath(value, roots); err != nil {
								return err
							}
						}
					}
				}
			}
		case matchWebUIKey(key, "probe"):
			if probeCfg, ok := val.(map[string]any); ok {
				for pKey, pVal := range probeCfg {
					if matchWebUIKey(pKey, "output_file", "outputfile") {
						if value, ok := pVal.(string); ok {
							trimmed := strings.TrimSpace(value)
							if trimmed == "" {
								continue
							}
							candidate := trimmed
							if !filepath.IsAbs(candidate) && filepath.VolumeName(candidate) == "" && !strings.ContainsAny(candidate, "/\\") {
								if trimmed == "." || trimmed == ".." {
									return newWebUIPathForbiddenError(i18n.Textf("路径不在 WebUI 允许访问范围内: %s", "Path is outside WebUI allowed directories: %s", value))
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
			}
		case matchWebUIKey(key, "sources"):
			if err := validateWebUISourceList(val, roots); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateWebUIProfileObject(profile map[string]any, roots []string) error {
	for key, val := range profile {
		if matchWebUIKey(key, "sources") {
			if err := validateWebUISourceList(val, roots); err != nil {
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
				if err := validateWebUIProfileObject(m, roots); err != nil {
					return err
				}
			}
		}
	case []map[string]any:
		for _, item := range typed {
			if err := validateWebUIProfileObject(item, roots); err != nil {
				return err
			}
		}
	case map[string]any:
		for key, val := range typed {
			switch {
			case matchWebUIKey(key, "sources"):
				if err := validateWebUISourceList(val, roots); err != nil {
					return err
				}
			case matchWebUIKey(key, "items", "profiles"):
				if err := validateWebUIProfileCollection(val, roots); err != nil {
					return err
				}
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

func validateWebUISource(value any, roots []string) error {
	switch source := value.(type) {
	case map[string]any:
		hasKind := false
		mustValidatePath := false
		for key, val := range source {
			if matchWebUIKey(key, "kind", "type") {
				if raw, ok := val.(string); ok {
					trimmed := strings.ToLower(strings.TrimSpace(raw))
					if trimmed != "" {
						hasKind = true
						if trimmed == "file" {
							mustValidatePath = true
						}
					}
				}
			}
		}
		if hasKind && !mustValidatePath {
			return nil
		}
		for key, val := range source {
			if matchWebUIKey(key, "path") {
				if sourcePath, ok := val.(string); ok {
					if err := validateWebUIAllowedPath(sourcePath, roots); err != nil {
						return err
					}
				}
			}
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

func validateWebUIAllowedPath(rawPath string, roots []string) error {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "content://") {
		return newWebUIPathForbiddenError(i18n.Textf("路径不在 WebUI 允许访问范围内: %s", "Path is outside WebUI allowed directories: %s", rawPath))
	}
	if len(roots) == 0 {
		return newWebUIPathForbiddenError(i18n.Text("未配置 WebUI 可访问目录", "No WebUI accessible directories configured"))
	}
	absTarget, err := filepath.Abs(filepath.Clean(trimmed))
	if err != nil {
		return err
	}
	resolvedRoots := resolveWebUIAllowedRoots(roots)
	if !matchesAnyWebUIRoot(absTarget, resolvedRoots) {
		return newWebUIPathForbiddenError(i18n.Textf("路径不在 WebUI 允许访问范围内: %s", "Path is outside WebUI allowed directories: %s", rawPath))
	}
	resolvedTarget, err := resolvePathThroughExistingAncestor(absTarget)
	if err != nil {
		return err
	}
	for _, root := range resolvedRoots {
		if isWithinWebUIRoot(root.resolved, resolvedTarget) {
			return nil
		}
	}
	return newWebUIPathForbiddenError(i18n.Textf("路径不在 WebUI 允许访问范围内: %s", "Path is outside WebUI allowed directories: %s", rawPath))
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
			for _, s := range slices.Backward(suffix) {
				resolved = filepath.Join(resolved, s)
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
