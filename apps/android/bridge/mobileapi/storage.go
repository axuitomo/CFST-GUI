package mobileapi

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/fileio"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

const storageSchemaVersion = "cfst-gui-storage-v1"

type mobileStorageBootstrap struct {
	DisplayName    string `json:"display_name,omitempty"`
	PortableMode   bool   `json:"portable_mode"`
	SchemaVersion  string `json:"schema_version"`
	SetupCompleted bool   `json:"setup_completed"`
	StorageDir     string `json:"storage_dir,omitempty"`
	StorageURI     string `json:"storage_uri,omitempty"`
	UpdatedAt      string `json:"updated_at"`
}

type mobileStorageHealth struct {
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

func applyMobileStorageUsageReport(health *mobileStorageHealth, report map[string]any) {
	if health == nil || len(report) == 0 {
		return
	}
	parsed := appcore.ParseStorageUsageReport(report)
	health.TotalUsedBytes = parsed.TotalUsedBytes
	health.EstimatedReclaimableBytes = parsed.EstimatedReclaimableBytes
	health.Tiers = parsed.Tiers
	health.MigrationErrors = parsed.MigrationErrors
}

func (s *Service) storageBootstrapPath() string {
	return filepath.Join(s.basePath(), "storage.json")
}

func (s *Service) storageStatus() map[string]any {
	health := checkMobileStorageHealth(s.basePath())
	return map[string]any{
		"backend":         "private",
		"bootstrap_path":  s.storageBootstrapPath(),
		"current_dir":     s.basePath(),
		"default_dir":     s.basePath(),
		"display_name":    "",
		"health":          health,
		"last_sync_at":    "",
		"last_sync_error": "",
		"log_uri":         "",
		"permission_ok":   true,
		"portable_mode":   false,
		"runtime_dir":     s.basePath(),
		"setup_completed": true,
		"setup_required":  false,
		"storage_uri":     "",
		"writable":        health.Writable,
	}
}

func (s *Service) writeStorageBootstrap(bootstrap mobileStorageBootstrap) error {
	bootstrap.SchemaVersion = storageSchemaVersion
	bootstrap.UpdatedAt = time.Now().Format(time.RFC3339)
	if err := os.MkdirAll(filepath.Dir(s.storageBootstrapPath()), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(bootstrap)
	if err != nil {
		return err
	}
	return fileio.WriteFileAtomic(s.storageBootstrapPath(), raw, 0o600)
}

func checkMobileStorageHealth(path string) mobileStorageHealth {
	health := mobileStorageHealth{
		CheckedAt: time.Now().Format(time.RFC3339),
		FreeBytes: -1,
		Path:      path,
	}
	if strings.TrimSpace(path) == "" {
		health.Message = i18n.Text("应用私有目录为空。", "App private directory is empty.")
		return health
	}
	info, err := os.Stat(path)
	if err == nil {
		health.Exists = true
		health.IsDir = info.IsDir()
	} else if errors.Is(err, os.ErrNotExist) {
		health.IsDir = true
	} else {
		health.Message = err.Error()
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
	health.Exists = true
	health.Writable = true
	health.Message = i18n.Text("应用私有目录可用。", "App private directory is ready.")
	return health
}

func (s *Service) applyStorageDirectory(_ map[string]any) (appcore.StorageSetResult, error) {
	bootstrap := mobileStorageBootstrap{
		PortableMode:   false,
		SchemaVersion:  storageSchemaVersion,
		SetupCompleted: true,
		StorageDir:     s.basePath(),
	}
	if err := s.writeStorageBootstrap(bootstrap); err != nil {
		return appcore.StorageSetResult{Storage: s.storageStatus()}, err
	}
	return appcore.StorageSetResult{
		Migration: map[string]any{"copied": []string{}, "failed": []string{}, "skipped": []string{}},
		Storage:   s.storageStatus(),
	}, nil
}
