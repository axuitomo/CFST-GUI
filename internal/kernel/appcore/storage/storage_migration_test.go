package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
)

func TestRunStorageMigrationMovesLogsAndCopiesLegacyFiles(t *testing.T) {
	root := t.TempDir()
	layout := contracts.NewStorageLayout(root)
	mustWrite := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(layout.LegacyPath(contracts.FileDebugLog), "debug\n")
	mustWrite(layout.LegacyPath(contracts.FileErrorLog), "error\n")
	mustWrite(layout.LegacyPath(contracts.FileBootstrap), `{"storage_dir":"legacy-root","schema_version":"cfst-gui-storage-v1"}`)
	mustWrite(layout.LegacyPath(contracts.FileConfig), "config\n")
	mustWrite(layout.LegacyPath(contracts.FileScheduler), "scheduler\n")
	if err := os.MkdirAll(layout.LegacyPath(contracts.DirExports), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(filepath.Join(layout.LegacyPath(contracts.DirExports), "result.csv"), "id,value\n")

	now := time.Date(2026, time.August, 25, 12, 0, 0, 0, time.UTC)
	state, err := RunStorageMigration(layout, now)
	if err != nil {
		t.Fatal(err)
	}
	if state.MigrationSteps["logs_migrated"] != true || state.MigrationSteps["error_logs_migrated"] != true || state.MigrationSteps["config_migrated"] != true || state.MigrationSteps["scheduler_migrated"] != true {
		t.Fatalf("startup migration steps = %#v", state.MigrationSteps)
	}
	if _, err := os.Stat(layout.LegacyPath(contracts.FileDebugLog)); !os.IsNotExist(err) {
		t.Fatalf("legacy debug log still exists, err=%v", err)
	}
	if body, err := os.ReadFile(layout.DebugLogPath()); err != nil || string(body) != "debug\n" {
		t.Fatalf("migrated debug log = %q, err=%v", body, err)
	}
	// Config and scheduler must already be visible before RunStorageMigration returns.
	if body, err := os.ReadFile(layout.ConfigPath()); err != nil || string(body) != "config\n" {
		t.Fatalf("synchronous config migration = %q, err=%v", body, err)
	}
	if body, err := os.ReadFile(layout.SchedulerPath()); err != nil || string(body) != "scheduler\n" {
		t.Fatalf("synchronous scheduler migration = %q, err=%v", body, err)
	}
	if _, err := os.Stat(layout.LegacyPath(contracts.FileConfig)); err != nil {
		t.Fatalf("legacy config should remain during rollback window: %v", err)
	}
	deadline := time.Now().Add(time.Second)
	var bootstrap []byte
	var bootstrapErr error
	for {
		bootstrap, bootstrapErr = os.ReadFile(layout.LegacyPath(contracts.FileBootstrap))
		if bootstrapErr == nil && strings.Contains(string(bootstrap), `"layered_migration_completed": true`) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("background storage migration did not complete: bootstrap=%q, err=%v", bootstrap, bootstrapErr)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if body, err := os.ReadFile(layout.ConfigPath()); err != nil || string(body) != "config\n" {
		t.Fatalf("migrated config = %q, err=%v", body, err)
	}
	if !strings.Contains(string(bootstrap), `"storage_dir": "legacy-root"`) {
		t.Fatalf("bootstrap compatibility fields lost: %q", bootstrap)
	}
	if _, err := os.Stat(filepath.Join(layout.ExportsRoot(), "result.csv")); err != nil {
		t.Fatalf("migrated export missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(layout.LegacyPath(contracts.DirExports), "result.csv")); err != nil {
		t.Fatalf("legacy export should remain during rollback window: %v", err)
	}
}
