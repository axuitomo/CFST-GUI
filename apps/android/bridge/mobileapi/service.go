package mobileapi

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func NewService() *Service {
	probeOptions := probecore.MobileConfigSnapshotOptions()
	service := &Service{}
	service.core = appcore.NewService(appcore.ServiceOptions{
		AppVersion: "mobile",
		SchedulerDefaults: appcore.SchedulerConfig{
			AutoDNSPush:                true,
			AutoGitHubExport:           true,
			SkipIfActive:               true,
			ConfigSource:               "saved",
			PostRunSourceProfileAction: appcore.SchedulerSourceProfileActionUpdate,
		},
		Storage: appcore.StorageLayout{
			ConfigFileName:     "mobile-config.json",
			DraftFileName:      "mobile-draft.json",
			SchedulerFileName:  "scheduler-status.json",
			SourceProfilesFile: "source-profiles.json",
		},
		ConfigPolicy:       appcore.NewConfigPolicy([]string{legacyMobileSchemaVersion}, probeOptions),
		ProbeConfigOptions: probeOptions,
		SourceHTTPTimeout:  20 * time.Second,
	})
	service.core.SetStorageCommandHooks(appcore.StorageCommandHooks{
		Set: func(payload map[string]any) (appcore.StorageSetResult, error) {
			return service.applyStorageDirectory(payload)
		},
		Health: func(payload map[string]any) (appcore.StorageHealthResult, error) {
			report := service.core.StorageHealthReport(payload)
			health := checkMobileStorageHealth(service.basePath())
			applyMobileStorageUsageReport(&health, report)
			status := service.storageStatus()
			status["health"] = health
			return appcore.StorageHealthResult{
				Health:  health,
				Storage: status,
			}, nil
		},
	})
	service.core.SetArchiveStorageStateProvider(func() any { return service.storageStatus() })
	service.core.SetConfigSavedHook(func(snapshot map[string]any) {
		i18n.ApplySnapshotLanguage(snapshot)
	})
	return service
}

func (s *Service) SetEventSink(sink EventSink) {
	s.stateMu.Lock()
	s.eventSink = sink
	s.stateMu.Unlock()
	s.core.SetEventSink(appcore.EventSinkFunc(func(_ context.Context, event appcore.ProbeEvent) {
		s.deliverProbeEvent(event)
	}))
}

// Initialize configures the mobile runtime root directory.
// Named Initialize rather than Init because gomobile maps Init to Objective-C's
// init: selector, which Clang ARC rejects unless it returns instancetype/id.
func (s *Service) Initialize(baseDir string) (resultJSON string) {
	defer s.recoverServicePanic(&resultJSON, "init")
	i18n.EnableSystemAutoDetection()
	baseDir = strings.TrimSpace(baseDir)
	if baseDir == "" {
		baseDir = defaultBaseDir()
	}
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return encodeCommand(appcore.NewCommandResult("MOBILE_INIT_FAILED", nil, err.Error(), false, nil, nil))
	}
	s.stateMu.Lock()
	s.baseDir = baseDir
	s.stateMu.Unlock()
	s.core.SetStorageLayout(appcore.StorageLayout{
		Root:               baseDir,
		ConfigFileName:     "mobile-config.json",
		DraftFileName:      "mobile-draft.json",
		SchedulerFileName:  "scheduler-status.json",
		SourceProfilesFile: "source-profiles.json",
	})
	s.core.SetColoPaths(s.coloDictionaryPaths())
	if loaded, err := s.core.LoadConfig(); err == nil {
		i18n.ApplySnapshotLanguage(loaded.Snapshot)
	}
	s.core.StartRuntimeCleanup(context.Background())
	s.core.StartColoDictionaryWarmup()
	go func() {
		_, _, _ = s.core.CleanupBackups(time.Now())
	}()
	s.trace("init", map[string]any{"base_dir": baseDir, "config_path": s.configPath()})
	return encodeCommand(appcore.NewCommandResult("MOBILE_INIT_OK", map[string]any{
		"base_dir": baseDir, "config_path": s.configPath(),
	}, i18n.Text("移动端 API 已初始化。", "Mobile API initialized."), true, nil, nil))
}

func (s *Service) basePath() string {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if strings.TrimSpace(s.baseDir) != "" {
		return s.baseDir
	}
	return defaultBaseDir()
}

func defaultBaseDir() string {
	dir, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		dir = "."
	}
	return filepath.Join(dir, "CFST-GUI", "mobile")
}

func (s *Service) configPath() string       { return filepath.Join(s.basePath(), "mobile-config.json") }
func (s *Service) errorLogPath() string     { return filepath.Join(s.logDirectoryPath(), "error-log.txt") }
func (s *Service) logDirectoryPath() string { return filepath.Join(s.basePath(), "logs") }
