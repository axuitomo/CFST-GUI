// Package main 实现 CFST-GUI 的安装器。
//
// 结构：
//   - install_windows.go / folder_windows.go / app_running_windows.go：纯安装逻辑（解压、注册表、目录与运行中检查），可单测
//   - shortcut_windows.go：.lnk 创建（WScript.Shell COM）
//   - precheck_windows.go：WebView2 运行时检测与原生提示
//   - safety_windows.go / i18n_windows.go：路径安全校验与安装器双语文本
//   - main.go：参数解析、静默路径、Wails 窗口与 HTTP 接口
//
// 设计约束：
//   - 安装器自身依赖 WebView2 渲染界面，而它的职责包含检测 WebView2，
//     所以检测与提示必须在创建窗口之前用原生 MessageBox 完成。
//   - /S 与 --silent 走完全无窗口路径，保证 winget/choco 批量部署可用。
//   - 同一份二进制既是安装器也是卸载器：装好时复制自身为 uninstall.exe，
//     带 --uninstall 启动即执行卸载，UI 与安装器完全一致。
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/fileio"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	appName    = "CFST-GUI"
	appExeName = "cfst-gui.exe"
	uninstName = "uninstall.exe"
	publisher  = "axuitomo"
	uninstKey  = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\axuitomoCFST-GUI`
)

// Options 是一次安装的全部输入，来自界面或命令行。
type Options struct {
	Dir             string
	DesktopShortcut bool
	Launch          bool
	Silent          bool
}

// Progress 由一个事件回调消费；percent 为 0-100，line 为控制台输出。
type Progress func(percent int, line string) error

// ErrCancelled 表示用户在中途取消。
var ErrCancelled = errors.New(it("已取消", "Canceled"))

func defaultInstallDir() string {
	base := os.Getenv("ProgramFiles")
	if base == "" {
		base = `C:\Program Files`
	}
	return filepath.Join(base, publisher, appName)
}

// 安装流程：落盘 → 快捷方式 → 卸载项 → 可选启动。
// payload 是内嵌的主程序字节；self 是安装器自身路径，用来放卸载器副本。
func Install(payload []byte, self string, opts Options, emit Progress) (retErr error) {
	registered, err := registeredInstallDir()
	if err != nil {
		return err
	}
	dir, err := validateInstallDir(opts.Dir, registered)
	if err != nil {
		return err
	}
	if len(payload) == 0 {
		return errNoPayload
	}
	uninstaller, err := os.ReadFile(self)
	if err != nil {
		return fmt.Errorf(it("读取卸载程序失败：%w", "Failed to read the uninstaller: %w"), err)
	}
	programs, err := windowsStartMenuDir()
	if err != nil {
		return fmt.Errorf(it("定位开始菜单失败：%w", "Failed to locate the Start Menu: %w"), err)
	}
	target := filepath.Join(dir, appExeName)
	// 正在运行的主程序会锁定 exe，覆盖前必须先让用户关闭它；
	// 界面会在开始安装前询问，这里兜住静默安装与竞态。
	if pids, err := runningProcessIDs(target); err == nil && len(pids) > 0 {
		return appRunningError(pids)
	}
	legalFiles, legalErr := installerLegalFiles(payloadFS)
	paths := []string{target, filepath.Join(dir, uninstName), filepath.Join(programs, appName+".lnk")}
	if opts.DesktopShortcut {
		desktop, err := windowsDesktopDir()
		if err != nil {
			return fmt.Errorf(it("定位桌面失败：%w", "Failed to locate the Desktop: %w"), err)
		}
		paths = append(paths, filepath.Join(desktop, appName+".lnk"))
	}
	for _, name := range installerLegalFileNames {
		paths = append(paths, filepath.Join(dir, name))
	}
	states, err := fileio.CaptureFileStates(paths...)
	if err != nil {
		return err
	}
	for _, state := range states {
		if state.SymlinkTarget != "" {
			return errors.New(itf("拒绝替换符号链接安装文件：%s", "Refusing to replace symlinked install file: %s", state.Path))
		}
	}
	_, dirErr := os.Stat(dir)
	createdDir := errors.Is(dirErr, os.ErrNotExist)
	var changed []fileio.FileState
	committed := false
	defer func() {
		if retErr == nil || committed {
			return
		}
		retErr = errors.Join(retErr, fileio.RestoreFileStates(changed))
		if createdDir {
			_ = os.Remove(dir) // Only remove an empty directory created by this attempt.
		}
	}()
	start := time.Now()
	if err := emit(2, it("正在准备安装目录：", "Preparing install directory: ")+dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf(it("创建安装目录失败：%w", "Failed to create the install directory: %w"), err)
	}
	if err := emit(10, it("正在解压 ", "Extracting ")+appExeName+it(" 到 ", " to ")+dir+`\`); err != nil {
		return err
	}
	if err := fileio.WriteFileAtomic(target, payload, 0o755); err != nil {
		return fmt.Errorf(it("写入主程序失败：%w", "Failed to write the main program: %w"), err)
	}
	changed = append(changed, states[0])
	if err := emit(55, it("正在安装卸载程序", "Installing the uninstaller")); err != nil {
		return err
	}
	if err := fileio.WriteFileAtomic(paths[1], uninstaller, 0o755); err != nil {
		return fmt.Errorf(it("安装卸载程序失败：%w", "Failed to install the uninstaller: %w"), err)
	}
	changed = append(changed, states[1])
	if err := emit(62, it("正在创建开始菜单快捷方式", "Creating the Start Menu shortcut")); err != nil {
		return err
	}
	if legalErr != nil {
		return fmt.Errorf(it("读取安装包许可证文件失败：%w", "Failed to read bundled license files: %w"), legalErr)
	}
	changed = append(changed, states[2])
	if err := os.MkdirAll(programs, 0o755); err != nil {
		return err
	}
	if err := createShortcut(paths[2], target, target); err != nil {
		return fmt.Errorf(it("创建开始菜单快捷方式失败：%w", "Failed to create the Start Menu shortcut: %w"), err)
	}
	if opts.DesktopShortcut {
		if err := emit(70, it("正在创建桌面快捷方式...", "Creating the Desktop shortcut...")); err != nil {
			return err
		}
		changed = append(changed, states[3])
		if err := createShortcut(paths[3], target, target); err != nil {
			return fmt.Errorf(it("创建桌面快捷方式失败：%w", "Failed to create the Desktop shortcut: %w"), err)
		}
	}
	if err := emit(75, it("正在安装许可证文件", "Installing license files")); err != nil {
		return err
	}

	legalStateStart := len(states) - len(legalFiles)
	for i, file := range legalFiles {
		if err := fileio.WriteFileAtomic(paths[legalStateStart+i], file.data, 0o644); err != nil {
			return fmt.Errorf(it("写入许可证文件 %s 失败：%w", "Failed to write license file %s: %w"), file.name, err)
		}
		changed = append(changed, states[legalStateStart+i])
	}
	if err := emit(82, it("正在写入系统卸载信息...", "Writing system uninstall information...")); err != nil {
		return err
	}
	if err := writeUninstallEntry(dir); err != nil {
		return fmt.Errorf(it("写入卸载注册表项失败：%w", "Failed to write the uninstall registry key: %w"), err)
	}
	// Cancellation after the final commit must not undo an installed application.
	committed = true
	_ = emit(96, it("正在收尾", "Finishing up"))
	_ = emit(100, itf("安装完成，用时 %.2f 秒", "Installation complete in %.2f seconds", time.Since(start).Seconds()))
	if opts.Launch && !opts.Silent {
		if err := launch(target); err != nil {
			return fmt.Errorf(it("安装已完成，但启动应用失败：%w", "Installation completed, but failed to launch the application: %w"), err)
		}
	}
	return nil
}

// Uninstall 验证注册位置，只删除应用文件；失败时保留系统卸载入口供重试。
func Uninstall(dir, self string, emit Progress) error {
	registered, err := registeredInstallDir()
	if err != nil {
		return err
	}
	if err := validateUninstallLocation(dir, self, registered); err != nil {
		return err
	}
	if pids, err := runningProcessIDs(filepath.Join(dir, appExeName)); err == nil && len(pids) > 0 {
		return appRunningError(pids)
	}
	if err := emit(10, it("正在移除应用文件", "Removing application files")); err != nil {
		return err
	}
	if err := uninstallFiles(dir, self); err != nil {
		return err
	}
	if err := emit(70, it("正在移除系统卸载信息", "Removing system uninstall information")); err != nil {
		return err
	}
	if err := removeUninstallEntry(); err != nil {
		return err
	}
	for _, folder := range []*windows.KNOWNFOLDERID{
		windows.FOLDERID_Desktop, windows.FOLDERID_Programs,
		windows.FOLDERID_PublicDesktop, windows.FOLDERID_CommonPrograms,
	} {
		if path, err := windows.KnownFolderPath(folder, 0); err == nil {
			_ = os.Remove(filepath.Join(path, appName+".lnk"))
		}
	}
	return emit(100, it("卸载完成", "Uninstall complete"))
}

// uninstallFiles 不清空目录，保留用户文件及运行中的卸载器。
func uninstallFiles(dir, self string) error {
	target := filepath.Join(dir, appExeName)
	if strings.EqualFold(target, self) {
		return errors.New(it("拒绝删除正在运行的应用", "Refusing to delete the running application"))
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf(it("删除 %s 失败：%w", "Failed to delete %s: %w"), appExeName, err)
	}
	for _, name := range installerLegalFileNames {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf(it("删除 %s 失败：%w", "Failed to delete %s: %w"), name, err)
		}
	}
	return nil
}

func removeUninstallEntry() error {
	if err := registry.DeleteKey(registry.LOCAL_MACHINE, uninstKey); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf(it("删除卸载注册表项失败：%w", "Failed to delete the uninstall registry key: %w"), err)
	}
	return nil
}

func writeUninstallEntry(dir string) (retErr error) {
	key, existed, err := registry.CreateKey(registry.LOCAL_MACHINE, uninstKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer func() {
		_ = key.Close()
		if retErr != nil && !existed {
			retErr = errors.Join(retErr, registry.DeleteKey(registry.LOCAL_MACHINE, uninstKey))
		}
	}()

	uninstExe := filepath.Join(dir, uninstName)
	sizeKB := estimateSizeKB(dir)
	values := map[string]string{
		"Publisher":            publisher,
		"DisplayName":          appName,
		"DisplayVersion":       version,
		"DisplayIcon":          filepath.Join(dir, appExeName),
		"UninstallString":      `"` + uninstExe + `" --uninstall`,
		"QuietUninstallString": `"` + uninstExe + `" --uninstall --silent`,
		"InstallLocation":      dir,
	}
	return updateUninstallValues(key, values, uint32(sizeKB))
}

func estimateSizeKB(dir string) int64 {
	var total int64
	_ = filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total / 1024
}

func windowsDesktopDir() (string, error) {
	return windows.KnownFolderPath(windows.FOLDERID_PublicDesktop, 0)
}

func windowsStartMenuDir() (string, error) {
	return windows.KnownFolderPath(windows.FOLDERID_CommonPrograms, 0)
}
