//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

var version = "2.3.1"

var errNoPayload = errors.New(
	it(
		"安装包内没有主程序：发布构建需先把 cfst-gui.exe 放进 apps/installer/payload/ 再编译",
		"Installer payload is missing the main executable: place cfst-gui.exe in apps/installer/payload/ before building a release",
	))

func main() {
	opts, silent, uninstall, err := parseArgs(os.Args[1:])
	if err != nil {
		if silent {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fail(err)
	}

	// 卸载必须先于 WebView2 预检：装完之后运行时可能已被移除，
	// 但卸载不能因此卡住。
	if uninstall {
		runUninstall(silent)
		return
	}

	if !webView2Installed() {
		// 界面依赖 WebView2，所以这条路径只能用原生对话框。
		if silent {
			os.Exit(66)
		}
		messageBox(webview2Missing(), appName+it(" 安装程序", " Installer"), mbOK|mbIconExclamation)
		_ = openURL(webview2URL)
		os.Exit(66)
	}

	if silent {
		runSilent(opts)
		return
	}
	runGUI(opts)
}

// parseArgs 同时接受 NSIS 风格的 /S、/D= 与常规 --flag，方便沿用现有部署脚本。
func parseArgs(args []string) (Options, bool, bool, error) {
	opts := Options{Dir: defaultInstallDir(), DesktopShortcut: true, Launch: true}
	var silent, uninstall bool
	for _, arg := range args {
		switch {
		case strings.EqualFold(arg, "/S"), strings.EqualFold(arg, "/silent"), arg == "--silent":
			silent = true
			opts.Silent = true
		case arg == "--uninstall":
			uninstall = true
		case strings.HasPrefix(arg, "--dir="):
			opts.Dir = strings.TrimPrefix(arg, "--dir=")
		case strings.HasPrefix(arg, "/D="):
			opts.Dir = strings.TrimPrefix(arg, "/D=")
		case arg == "--no-desktop":
			opts.DesktopShortcut = false
		case arg == "--no-launch":
			opts.Launch = false
		case arg == "--help", arg == "/?":
			fmt.Println(it(
				"CFST-GUI 安装程序\n  /S、--silent      无界面安装\n  --uninstall      卸载\n  --dir=<路径>     指定安装目录\n  --no-desktop     不创建桌面快捷方式\n  --no-launch      安装完成后不启动",
				"CFST-GUI Installer\n  /S, --silent      Silent install\n  --uninstall      Uninstall\n  --dir=<path>     Set install directory\n  --no-desktop     Do not create desktop shortcut\n  --no-launch      Do not launch after installation",
			))
			os.Exit(0)
		default:
			return opts, silent, uninstall, errors.New(itf("无法识别的参数：%s", "Unrecognized argument: %s", arg))
		}
	}
	return opts, silent, uninstall, nil
}

func fail(err error) {
	messageBox(err.Error(), appName+it(" 安装程序", " Installer"), mbOK|mbIconError)
	os.Exit(1)
}

// noop 用于静默路径：进度没人看，但要满足 Progress 契约。
func noop(int, string) error { return nil }

func runSilent(opts Options) {
	payload, err := payloadBytes(payloadFS)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := Install(payload, selfPath(), opts, noop); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runUninstall(silent bool) {
	self := selfPath()
	dir := filepath.Dir(self)
	if !silent {
		// 卸载用原生确认框：装完之后 WebView2 可能已不在，不能再依赖界面渲染。
		if messageBox(itf("确定要卸载 %s 吗？", "Uninstall %s?", appName), appName+it(" 卸载", " Uninstall"), mbYesNo|mbIconQuestion) != idYes {
			return
		}
	}
	if err := Uninstall(dir, self, noop); err != nil {
		if !silent {
			messageBox(err.Error(), appName+it(" 卸载", " Uninstall"), mbOK|mbIconError)
		}
		os.Exit(1)
	}
	scheduleDelete(dir)
}

func selfPath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return exe
}

// scheduleDelete 用独立工作目录延迟删除运行中的卸载器。
func scheduleDelete(dir string) {
	comspec := os.Getenv("COMSPEC")
	if comspec == "" {
		comspec = filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	}
	cmd := exec.Command(comspec)
	// cmd.exe 不使用 Go 默认的参数转义；环境变量避免路径中的 %、& 被再次解析。
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow: true,
		CmdLine:    `"` + comspec + `" /D /V:OFF /C ping -n 3 127.0.0.1 >nul & del /f /q "%CFST_INSTALLER_REMOVE_EXE%" >nul 2>&1 & rd "%CFST_INSTALLER_REMOVE_DIR%" >nul 2>&1`,
	}
	cmd.Env = append(os.Environ(), "CFST_INSTALLER_REMOVE_DIR="+dir, "CFST_INSTALLER_REMOVE_EXE="+filepath.Join(dir, uninstName))
	cmd.Dir = os.Getenv("SystemRoot")
	_ = cmd.Start()
}

// ── 界面 ──────────────────────────────────────────────────────────────
