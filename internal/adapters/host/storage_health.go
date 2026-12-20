package host

import (
	"errors"
	"os"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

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
