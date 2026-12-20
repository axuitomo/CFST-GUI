package host

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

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
	defer output.Close()
	_, err = io.Copy(output, input)
	return err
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
