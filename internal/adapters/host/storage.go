package host

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/fileio"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

const (
	storageBootstrapFileName = "storage.json"
	storageSchemaVersion     = "cfst-gui-storage-v1"
	desktopDraftFileName     = "desktop-draft.json"
	sourceProfilesFileName   = "source-profiles.json"
)

type storageBootstrap struct {
	DisplayName                     string `json:"display_name,omitempty"`
	LegacyStorageDir                string `json:"legacy_storage_dir,omitempty"`
	LegacyStorageMigrationAttempted bool   `json:"legacy_storage_migration_attempted,omitempty"`
	LegacyStorageMigrationCompleted bool   `json:"legacy_storage_migration_completed,omitempty"`
	LegacyStorageMigrationError     string `json:"legacy_storage_migration_error,omitempty"`
	PortableMode                    bool   `json:"portable_mode"`
	SchemaVersion                   string `json:"schema_version"`
	SetupCompleted                  bool   `json:"setup_completed"`
	StorageDir                      string `json:"storage_dir,omitempty"`
	StorageURI                      string `json:"storage_uri,omitempty"`
	UpdatedAt                       string `json:"updated_at"`
}

type storageHealth struct {
	CheckedAt                 string            `json:"checked_at"`
	EstimatedReclaimableBytes int64             `json:"estimated_reclaimable_bytes,omitempty"`
	Exists                    bool              `json:"exists"`
	FreeBytes                 int64             `json:"free_bytes"`
	IsDir                     bool              `json:"is_dir"`
	Message                   string            `json:"message"`
	MigrationErrors           map[string]string `json:"migration_errors,omitempty"`
	Path                      string            `json:"path"`
	PortableMode              bool              `json:"portable_mode"`
	Tiers                     []map[string]any  `json:"tiers,omitempty"`
	TotalUsedBytes            int64             `json:"total_used_bytes,omitempty"`
	Writable                  bool              `json:"writable"`
}

func applyStorageUsageReport(health *storageHealth, report map[string]any) {
	if health == nil || len(report) == 0 {
		return
	}
	parsed := appcore.ParseStorageUsageReport(report)
	health.TotalUsedBytes = parsed.TotalUsedBytes
	health.EstimatedReclaimableBytes = parsed.EstimatedReclaimableBytes
	health.Tiers = parsed.Tiers
	health.MigrationErrors = parsed.MigrationErrors
}

type storageStatus struct {
	BootstrapPath                   string        `json:"bootstrap_path"`
	CurrentDir                      string        `json:"current_dir"`
	DefaultDir                      string        `json:"default_dir"`
	DisplayName                     string        `json:"display_name,omitempty"`
	Health                          storageHealth `json:"health"`
	LegacyStorageDir                string        `json:"legacy_storage_dir,omitempty"`
	LegacyStorageMigrationAttempted bool          `json:"legacy_storage_migration_attempted,omitempty"`
	LegacyStorageMigrationCompleted bool          `json:"legacy_storage_migration_completed,omitempty"`
	LegacyStorageMigrationError     string        `json:"legacy_storage_migration_error,omitempty"`
	PortableMode                    bool          `json:"portable_mode"`
	SetupCompleted                  bool          `json:"setup_completed"`
	SetupRequired                   bool          `json:"setup_required"`
	StorageURI                      string        `json:"storage_uri,omitempty"`
	Writable                        bool          `json:"writable"`
}

type storageMigrationSummary struct {
	Copied  []string `json:"copied"`
	Skipped []string `json:"skipped"`
	Failed  []string `json:"failed"`
}

// DefaultStorageDir returns the default platform application storage directory.
func DefaultStorageDir() string {
	return defaultStorageDir()
}

// StorageRoot returns the active storage root configured by storage bootstrap or defaults.
func StorageRoot() string {
	return storageRoot()
}

// ApplyTestConfigHome redirects platform config/cache environment variables into root for tests.
func ApplyTestConfigHome(setenv func(key, value string), root string) {
	setenv("XDG_CONFIG_HOME", root)
	setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	if runtime.GOOS == "windows" {
		setenv("APPDATA", root)
		setenv("LOCALAPPDATA", filepath.Join(root, "cache"))
	}
}

func defaultStorageDir() string {
	dir, err := os.UserConfigDir()
	// 与 webviewUserDataPath 同一套兜底思路：APPDATA 缺失（受限启动器/计划任务/CI/
	// agent shell 会剥掉它）时 UserConfigDir 直接报错；APPData 是未展开的
	// %USERPROFILE%\AppData\Roaming 字面量时它又会原样返回——这两种都不能用。
	// 回退时锚定稳定的用户主目录，而不是进程当前目录，否则从源码根 `wails3 dev` 启动
	// 会把 storage.json、logs 等写进仓库，双击 exe 又落到 exe 目录，计划任务里是 system32。
	if err != nil || strings.TrimSpace(dir) == "" || strings.Contains(dir, "%") {
		dir = fallbackStorageRoot()
	}
	return filepath.Join(dir, "CFST-GUI")
}

// fallbackStorageRoot 在系统配置目录不可用时挑一个稳定、可写的绝对根目录。
// 顺序：用户主目录（APPDATA 缺失时通常仍可用）→ 系统临时目录 → 当前目录的绝对路径。
// 最后一档仍落到当前目录，但已转成绝对路径，且只在主目录/临时目录都不可用时才发生。
func fallbackStorageRoot() string {
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return filepath.Join(home, ".cfst-gui")
	}
	if tmp := strings.TrimSpace(os.TempDir()); tmp != "" {
		return filepath.Join(tmp, "cfst-gui")
	}
	if abs, err := filepath.Abs("."); err == nil {
		return filepath.Join(abs, "cfst-gui")
	}
	return "."
}

func defaultExportDir() string {
	if portableDir, ok := portableDataDir(); ok {
		return filepath.Join(portableDir, "exports")
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return filepath.Join(home, "Downloads", "CFST-GUI")
	}
	return filepath.Join(defaultStorageDir(), "exports")
}

func storageBootstrapPath() string {
	return filepath.Join(defaultStorageDir(), storageBootstrapFileName)
}

var storageStateMu sync.Mutex

func storageRoot() string {
	return resolveStorageStateWithProbe(false).CurrentDir
}

func resolveStorageState() storageStatus {
	return resolveStorageStateWithProbe(true)
}

func resolveStorageStateWithProbe(probeWrite bool) storageStatus {
	storageStateMu.Lock()
	defer storageStateMu.Unlock()
	defaultDir := defaultStorageDir()
	bootstrapPath := storageBootstrapPath()
	if portableDir, ok := portableDataDir(); ok {
		health := checkStorageHealthForPathWithProbe(portableDir, true, probeWrite)
		if health.Writable {
			return storageStatus{
				BootstrapPath:  bootstrapPath,
				CurrentDir:     portableDir,
				DefaultDir:     defaultDir,
				Health:         health,
				PortableMode:   true,
				SetupCompleted: true,
				SetupRequired:  false,
				Writable:       true,
			}
		}
	}

	bootstrap, err := readStorageBootstrap()
	setupCompleted := true
	currentDir := defaultDir
	displayName := ""
	legacyStorageDir := ""
	legacyMigrationAttempted := false
	legacyMigrationCompleted := false
	legacyMigrationError := ""
	if err == nil {
		bootstrap = migrateLegacyStorageBootstrap(bootstrap, defaultDir)
		displayName = strings.TrimSpace(bootstrap.DisplayName)
		legacyStorageDir = strings.TrimSpace(bootstrap.LegacyStorageDir)
		legacyMigrationAttempted = bootstrap.LegacyStorageMigrationAttempted
		legacyMigrationCompleted = bootstrap.LegacyStorageMigrationCompleted
		legacyMigrationError = strings.TrimSpace(bootstrap.LegacyStorageMigrationError)
		setupCompleted = bootstrap.SetupCompleted
	}
	health := checkStorageHealthForPathWithProbe(currentDir, false, probeWrite)
	if legacyMigrationError != "" {
		health.Message = i18n.Text("旧储存目录迁移失败：", "Legacy storage migration failed: ") + legacyMigrationError
	}
	return storageStatus{
		BootstrapPath:                   bootstrapPath,
		CurrentDir:                      currentDir,
		DefaultDir:                      defaultDir,
		DisplayName:                     displayName,
		Health:                          health,
		LegacyStorageDir:                legacyStorageDir,
		LegacyStorageMigrationAttempted: legacyMigrationAttempted,
		LegacyStorageMigrationCompleted: legacyMigrationCompleted,
		LegacyStorageMigrationError:     legacyMigrationError,
		PortableMode:                    false,
		SetupCompleted:                  setupCompleted,
		SetupRequired:                   !setupCompleted,
		Writable:                        health.Writable,
	}
}

func readStorageBootstrap() (storageBootstrap, error) {
	raw, err := os.ReadFile(storageBootstrapPath())
	if err != nil {
		return storageBootstrap{}, err
	}
	var bootstrap storageBootstrap
	if err := json.Unmarshal(raw, &bootstrap); err != nil {
		return storageBootstrap{}, err
	}
	return bootstrap, nil
}

func writeStorageBootstrap(bootstrap storageBootstrap) error {
	if strings.TrimSpace(bootstrap.SchemaVersion) == "" {
		bootstrap.SchemaVersion = storageSchemaVersion
	}
	bootstrap.UpdatedAt = time.Now().Format(time.RFC3339)
	if err := os.MkdirAll(filepath.Dir(storageBootstrapPath()), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(bootstrap)
	if err != nil {
		return err
	}
	return fileio.WriteFileAtomic(storageBootstrapPath(), raw, 0o600)
}

func migrateLegacyStorageBootstrap(bootstrap storageBootstrap, fixedRoot string) storageBootstrap {
	fixedRoot = strings.TrimSpace(fixedRoot)
	legacyRoot := strings.TrimSpace(bootstrap.StorageDir)
	if legacyRoot == "" || samePath(legacyRoot, fixedRoot) {
		shouldWrite := !bootstrap.SetupCompleted || strings.TrimSpace(bootstrap.StorageDir) != fixedRoot || strings.TrimSpace(bootstrap.StorageURI) != ""
		bootstrap.StorageDir = fixedRoot
		bootstrap.StorageURI = ""
		bootstrap.SetupCompleted = true
		if shouldWrite {
			_ = writeStorageBootstrap(bootstrap)
		}
		return bootstrap
	}

	previousLegacy := strings.TrimSpace(bootstrap.LegacyStorageDir)
	alreadyAttemptedForRoot := previousLegacy != "" && samePath(previousLegacy, legacyRoot) && bootstrap.LegacyStorageMigrationAttempted
	if !alreadyAttemptedForRoot {
		summary := migrateStorageFiles(legacyRoot, fixedRoot)
		bootstrap.LegacyStorageDir = legacyRoot
		bootstrap.LegacyStorageMigrationAttempted = true
		bootstrap.LegacyStorageMigrationCompleted = len(summary.Failed) == 0
		bootstrap.LegacyStorageMigrationError = strings.Join(summary.Failed, "；")
	}
	bootstrap.DisplayName = ""
	bootstrap.SetupCompleted = true
	bootstrap.StorageDir = fixedRoot
	bootstrap.StorageURI = ""
	if err := writeStorageBootstrap(bootstrap); err != nil {
		bootstrap.LegacyStorageMigrationError = FirstNonEmpty(bootstrap.LegacyStorageMigrationError, err.Error())
	}
	return bootstrap
}

func portableDataDir() (string, bool) {
	root := strings.TrimSpace(os.Getenv("CFST_GUI_PORTABLE_ROOT"))
	if root != "" {
		return filepath.Join(root, "data"), true
	}
	exe, err := os.Executable()
	if err != nil || strings.TrimSpace(exe) == "" {
		return "", false
	}
	dir := filepath.Dir(exe)
	if _, err := os.Stat(filepath.Join(dir, "portable.json")); err != nil {
		return "", false
	}
	return filepath.Join(dir, "data"), true
}

func checkStorageHealthForPath(path string, portable bool) storageHealth {
	return checkStorageHealthForPathWithProbe(path, portable, true)
}

func checkStorageHealthForPathWithProbe(path string, portable, probeWrite bool) storageHealth {
	path = strings.TrimSpace(path)
	health := storageHealth{
		CheckedAt:    time.Now().Format(time.RFC3339),
		FreeBytes:    -1,
		Path:         path,
		PortableMode: portable,
	}
	if path == "" {
		health.Message = i18n.Text("应用数据目录为空。", "Application data directory is empty.")
		return health
	}
	info, statErr := os.Stat(path)
	if statErr == nil {
		health.Exists = true
		health.IsDir = info.IsDir()
	} else if errors.Is(statErr, os.ErrNotExist) {
		health.Exists = false
		health.IsDir = true
	} else {
		health.Message = statErr.Error()
		return health
	}
	if !health.IsDir {
		health.Message = i18n.Text("目标路径不是目录。", "Target path is not a directory.")
		return health
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		health.Message = err.Error()
		return health
	}
	if probeWrite {
		probeFile, err := os.CreateTemp(path, ".cfst-gui-write-test-*")
		if err != nil {
			health.Message = err.Error()
			return health
		}
		probePath := probeFile.Name()
		_, writeErr := probeFile.WriteString("ok")
		closeErr := probeFile.Close()
		_ = os.Remove(probePath)
		if writeErr != nil {
			health.Message = writeErr.Error()
			return health
		}
		if closeErr != nil {
			health.Message = closeErr.Error()
			return health
		}
	}
	health.Exists = true
	health.Writable = true
	health.Message = i18n.Text("应用数据目录可用。", "Application data directory is ready.")
	if free, ok := storageFreeBytes(path); ok {
		health.FreeBytes = free
	}
	return health
}

func setStorageDirectory(payload map[string]any) (storageStatus, storageMigrationSummary, error) {
	summary := storageMigrationSummary{}
	bootstrap, err := readStorageBootstrap()
	if err != nil {
		bootstrap = storageBootstrap{}
	}
	bootstrap.DisplayName = ""
	bootstrap.PortableMode = false
	bootstrap.SchemaVersion = storageSchemaVersion
	bootstrap.SetupCompleted = true
	bootstrap.StorageDir = defaultStorageDir()
	bootstrap.StorageURI = ""
	if err := writeStorageBootstrap(bootstrap); err != nil {
		return resolveStorageState(), summary, err
	}
	return resolveStorageState(), summary, nil
}

func migrateStorageFiles(oldRoot, newRoot string) storageMigrationSummary {
	summary := storageMigrationSummary{}
	oldRoot = strings.TrimSpace(oldRoot)
	newRoot = strings.TrimSpace(newRoot)
	if oldRoot == "" || newRoot == "" || samePath(oldRoot, newRoot) {
		return summary
	}
	entries := []string{
		"desktop-config.json",
		desktopDraftFileName,
		"config.json",
		"cfip-log.txt",
		"local-ip-ranges.csv",
		"cloudflare-colos.csv",
		"cloudflare-colos-ipv4.csv",
		"cloudflare-colos-ipv6.csv",
		"cloudflare-colo-locations.json",
		"cloudflare-countries.json",
		"result.csv",
		sourceProfilesFileName,
		"exports",
		"imports",
		"backups",
	}
	for _, name := range entries {
		src := filepath.Join(oldRoot, name)
		dst := filepath.Join(newRoot, name)
		if _, err := os.Stat(src); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			summary.Failed = append(summary.Failed, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		if _, err := os.Stat(dst); err == nil {
			summary.Skipped = append(summary.Skipped, name)
			continue
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			summary.Failed = append(summary.Failed, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		if err := copyPath(src, dst); err != nil {
			summary.Failed = append(summary.Failed, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		summary.Copied = append(summary.Copied, name)
	}
	return summary
}

func copyPath(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return filepath.WalkDir(src, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			rel, err := filepath.Rel(src, path)
			if err != nil {
				return err
			}
			target := filepath.Join(dst, rel)
			if entry.IsDir() {
				return os.MkdirAll(target, 0o755)
			}
			if _, err := os.Stat(target); err == nil {
				return nil
			}
			return copyFile(path, target)
		})
	}
	return copyFile(src, dst)
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	input, err := os.Open(src)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	if copyErr != nil {
		_ = os.Remove(dst)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dst)
		return closeErr
	}
	return nil
}

func samePath(left, right string) bool {
	leftAbs, leftErr := filepath.Abs(left)
	rightAbs, rightErr := filepath.Abs(right)
	if leftErr == nil {
		left = leftAbs
	}
	if rightErr == nil {
		right = rightAbs
	}
	return strings.EqualFold(filepath.Clean(left), filepath.Clean(right))
}
