package host

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	configvalue "github.com/axuitomo/CFST-GUI/internal/kernel/domain/config"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

const (
	defaultSchedulerConfigSource        = "saved"
	defaultSchedulerSourceProfileAction = appcore.SchedulerSourceProfileActionUpdate
)

type Host struct {
	Core           *appcore.Service
	DroppedSources DroppedSourcesState

	runMu                sync.Mutex
	schedulerMu          sync.Mutex
	schedulerCfg         appcore.CanaryOpsConfig
	schedulerHasNext     bool
	schedulerGen         uint64
	schedulerRunning     bool
	schedulerWakeCh      chan struct{}
	schedulerStopCh      chan struct{}
	schedulerDoneCh      chan struct{}
	schedulerRunCancel   context.CancelFunc
	scheduledProbeRunner func(context.Context) appcore.CommandResult
	options              Options
}

type Options struct {
	DefaultExportDir      string
	InstallMode           func() string
	OnConfigSaved         func(map[string]any)
	OnEmitEvent           func(appcore.ProbeEvent)
	OnQuitAfterUpdate     func()
	StartupSources        []string
	ValidateArchiveImport func(snapshot map[string]any, profiles contracts.SourceProfileStore) error
}

type HealthResult struct {
	ConfigPath     string `json:"configPath"`
	Online         bool   `json:"online"`
	SchemaVersion  string `json:"schemaVersion"`
	Service        string `json:"service"`
	Version        string `json:"version"`
	WailsTransport string `json:"wailsTransport"`
}

func NewHost(opts Options) *Host {
	probeOptions := probecore.DesktopConfigSnapshotOptions()
	exportDir := strings.TrimSpace(opts.DefaultExportDir)
	if exportDir == "" {
		exportDir = defaultExportDir()
	}
	var host *Host
	host = &Host{
		Core: appcore.NewService(appcore.ServiceOptions{
			AppVersion:                 version,
			ArchiveStorageState:        func() any { return resolveStorageState() },
			ArchiveStorageStateNoProbe: func() any { return resolveStorageStateWithProbe(false) },
			SchedulerDefaults: appcore.SchedulerConfig{
				AutoDNSPush:                true,
				AutoGitHubExport:           true,
				SkipIfActive:               true,
				ConfigSource:               defaultSchedulerConfigSource,
				PostRunSourceProfileAction: defaultSchedulerSourceProfileAction,
			},
			ColoPaths:        desktopColoDictionaryPaths(),
			DefaultExportDir: exportDir,
			Storage: appcore.StorageLayout{
				Root:               storageRoot(),
				ConfigFileName:     "desktop-config.json",
				DraftFileName:      "desktop-draft.json",
				SchedulerFileName:  "scheduler-status.json",
				SourceProfilesFile: sourceProfilesFileName,
			},
			StorageCommands: appcore.StorageCommandHooks{
				Set: func(payload map[string]any) (appcore.StorageSetResult, error) {
					status, migration, err := setStorageDirectory(payload)
					return appcore.StorageSetResult{Migration: migration, Storage: status}, err
				},
				Health: func(payload map[string]any) (appcore.StorageHealthResult, error) {
					path := storageRoot()
					report := host.Core.StorageHealthReport(payload)
					health := checkStorageHealthForPath(path, false)
					applyStorageUsageReport(&health, report)
					status := resolveStorageStateWithProbe(false)
					status.Health = health
					return appcore.StorageHealthResult{
						Health:  health,
						Storage: status,
					}, nil
				},
			},
			ConfigPolicy:          appcore.NewConfigPolicy(probeOptions),
			ProbeConfigOptions:    probeOptions,
			ValidateArchiveImport: opts.ValidateArchiveImport,
		}),
		options: opts,
	}
	host.Core.SetRuntimeCleanupHooks(func() bool {
		return appcore.SchedulerStageActive(host.CurrentSchedulerStatus().WorkflowStage)
	}, func() {
		closeUpdateIdleConnections()
		cleanupStaleUpdateFiles(filepath.Join(storageRoot(), "updates"), time.Now())
	})
	host.Core.SetConfigSavedHook(func(snapshot map[string]any) {
		i18n.ApplySnapshotLanguage(snapshot)
		host.ReloadSchedulerFromSnapshot(snapshot)
		if opts.OnConfigSaved != nil {
			opts.OnConfigSaved(snapshot)
		}
	})
	host.Core.SetEventSink(appcore.EventSinkFunc(func(_ context.Context, event appcore.ProbeEvent) {
		if opts.OnEmitEvent != nil {
			opts.OnEmitEvent(event)
		}
	}))
	host.DroppedSources.Add(opts.StartupSources)
	return host
}

func (h *Host) SetEventSink(fn func(appcore.ProbeEvent)) {
	h.options.OnEmitEvent = fn
	h.Core.SetEventSink(appcore.EventSinkFunc(func(_ context.Context, event appcore.ProbeEvent) {
		if fn != nil {
			fn(event)
		}
	}))
}

func (h *Host) installMode() string {
	if h.options.InstallMode != nil {
		return h.options.InstallMode()
	}
	return DefaultInstallMode(runtime.GOOS)
}

// PrepareRuntime 是桌面与 WebUI 共用的启动准备：迁移数据目录、启动运行时清理、检查 COLO 词典。
// 托盘和调度器各自留在调用方，测试可以只跑这一段而不创建系统托盘。
func (h *Host) PrepareRuntime(ctx context.Context) {
	now := time.Now()
	_, _ = appcore.RunStorageMigration(h.Core.StorageLayout(), now)
	_, _, _ = h.Core.CleanupBackups(now)
	cleanupStaleUpdateFiles(filepath.Join(storageRoot(), "updates"), now)
	if loaded, err := h.Core.LoadConfig(); err == nil {
		i18n.ApplySnapshotLanguage(loaded.Snapshot)
	}
	h.Core.StartRuntimeCleanup(ctx)
	h.Core.StartColoDictionaryWarmup()
}

func (h *Host) Shutdown() {
	h.Core.StopRuntimeCleanup()
	h.StopScheduler()
}

func (h *Host) GetHealth() HealthResult {
	return HealthResult{
		ConfigPath:     h.Core.StorageLayout().ConfigPath(),
		Online:         true,
		SchemaVersion:  appcore.CommandSchemaVersion,
		Service:        "CFST-GUI Host",
		Version:        AppVersion(),
		WailsTransport: "wails-v3",
	}
}

func (h *Host) GetAppInfo() appcore.CommandResult {
	return appcore.NewCommandResult("APP_INFO_READY", appInfoPayloadFor(h.installMode()), i18n.Text("应用信息已读取。", "App info loaded."), true, nil, nil)
}

func (h *Host) CheckForUpdates(payload map[string]any) appcore.CommandResult {
	_ = payload
	info, err := checkGitHubReleaseForUpdateWithInstallMode(context.Background(), h.installMode())
	if err != nil {
		return appcore.NewCommandResult("UPDATE_CHECK_FAILED", map[string]any{
			"current_version": AppVersion(),
			"release_url":     ReleasePageURL,
		}, err.Error(), false, nil, nil)

	}
	message := i18n.Text("当前已是最新版本。", "You are already on the latest version.")
	if info.UpdateAvailable {
		if !info.PlatformSupported {
			message = unsupportedUpdateMessage(info)
		} else {
			message = i18n.Textf("发现新版本 %s。", "New version %s is available.", info.LatestVersion)
		}
	}
	return appcore.NewCommandResult("UPDATE_CHECK_OK", info, message, true, nil, nil)
}

func unsupportedUpdateMessage(info UpdateInfo) string {
	if info.InstallMode == "docker_compose" && strings.TrimSpace(info.DockerImage) != "" {
		return i18n.Textf(
			"发现新版本 %s，但当前发行包未提供 %s 压缩包；请拉取 Docker 镜像（%s）或前往发行页查看。",
			"New version %s is available, but no %s archive is provided; pull the Docker image (%s) or check the release page.",
			info.LatestVersion, info.Platform, info.DockerImage,
		)
	}
	return i18n.Textf(
		"发现新版本 %s，但当前发行包暂无 %s 可安装资产；请前往发行页查看部署说明。",
		"New version %s is available, but no installable asset is provided for %s; check the release page for deployment instructions.",
		info.LatestVersion, info.Platform,
	)
}

func (h *Host) DownloadAndInstallUpdate(payload map[string]any) appcore.CommandResult {
	info, err := resolveGitHubReleaseUpdateWithInstallMode(context.Background(), h.installMode())
	if err != nil {
		return appcore.NewCommandResult("UPDATE_CHECK_FAILED", nil, err.Error(), false, nil, nil)
	}
	if !info.UpdateAvailable {
		return appcore.NewCommandResult("UPDATE_NOT_AVAILABLE", info, i18n.Text("当前已是最新版本。", "You are already on the latest version."), true, nil, nil)
	}
	if !info.PlatformSupported {
		return appcore.NewCommandResult("UPDATE_PLATFORM_UNSUPPORTED", info, unsupportedUpdateMessage(info), false, nil, nil)
	}
	result, err := downloadAndInstallUpdateWithProgress(
		context.Background(),
		info,
		configvalue.String(configvalue.FirstNonNil(payload["download_dir"], payload["downloadDir"]), ""),
		func(progress UpdateDownloadProgress) {
			h.emitUpdateProgress(info, progress)
		},
	)
	if err != nil {
		return appcore.NewCommandResult("UPDATE_INSTALL_FAILED", result, err.Error(), false, nil, nil)
	}
	if result.InstallStarted && h.options.OnQuitAfterUpdate != nil {
		h.options.OnQuitAfterUpdate()
	}
	message := i18n.Text("更新包已下载并触发安装流程。", "Update package downloaded and installation started.")
	if !result.InstallStarted && strings.TrimSpace(result.NextAction) == "manual" {
		message = i18n.Text("更新包已下载，请按当前平台的部署方式手动安装或替换。", "Update package downloaded. Please install or replace manually for your platform.")
	}
	return appcore.NewCommandResult("UPDATE_INSTALL_READY", result, message, true, nil, nil)
}

func (h *Host) emitUpdateProgress(info UpdateInfo, progress UpdateDownloadProgress) {
	if h.options.OnEmitEvent == nil {
		return
	}
	h.options.OnEmitEvent(appcore.ProbeEvent{
		Event:         "update.progress",
		SchemaVersion: appcore.CommandSchemaVersion,
		TS:            time.Now().Format(time.RFC3339),
		Payload: map[string]any{
			"asset_name":  info.AssetName,
			"bytes_read":  progress.BytesRead,
			"total_bytes": progress.TotalBytes,
			"percent":     progress.Percent,
		},
	})
}

func (h *Host) OpenReleasePage() appcore.CommandResult {
	if err := OpenExternalURL(ReleasePageURL); err != nil {
		return appcore.NewCommandResult("RELEASE_OPEN_FAILED", map[string]any{
			"release_url": ReleasePageURL,
		}, err.Error(), false, nil, nil)

	}
	return appcore.NewCommandResult("RELEASE_OPENED", map[string]any{
		"release_url": ReleasePageURL,
	}, i18n.Text("已打开发行页。", "Release page opened."), true, nil, nil)

}

func NormalizePathSelectionMode(mode string) string {
	mode = strings.ToLower(strings.TrimSpace(mode))
	mode = strings.ReplaceAll(mode, "-", "_")
	if mode == "" {
		return "source_file"
	}
	return mode
}

func SelectPathDefaultDirectory(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	info, err := os.Stat(path)
	if err == nil && info.IsDir() {
		return path
	}
	dir := filepath.Dir(path)
	if dir == "." || dir == "" {
		return ""
	}
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		return dir
	}
	return ""
}

func ConfigFilePath() string {
	return filepath.Join(storageRoot(), "config.json")
}

func DesktopConfigFilePath() string {
	return filepath.Join(storageRoot(), "desktop-config.json")
}

func DebugLogFilePath() string {
	return filepath.Join(LogDirectoryPath(), "cfip-log.txt")
}

func ErrorLogFilePath() string {
	return filepath.Join(LogDirectoryPath(), "error-log.txt")
}

func LogDirectoryPath() string {
	return filepath.Join(storageRoot(), "logs")
}
