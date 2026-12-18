//go:build windows

package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed all:ui
var uiFS embed.FS

//go:embed all:payload
var payloadFS embed.FS

var installerLegalFileNames = [...]string{"LICENSE", "THIRD-PARTY-NOTICES.md"}

type installerLegalFile struct {
	name string
	data []byte
}

func installerLegalFiles(source fs.FS) ([]installerLegalFile, error) {
	files := make([]installerLegalFile, 0, len(installerLegalFileNames))
	for _, name := range installerLegalFileNames {
		data, err := fs.ReadFile(source, "payload/"+name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", it("读取内嵌许可证文件失败：", "failed to read bundled license file: ")+name, err)
		}
		if len(data) == 0 {
			return nil, fmt.Errorf("%s", itf("内嵌许可证文件 %s 为空", "bundled license file %s is empty", name))
		}
		files = append(files, installerLegalFile{name: name, data: data})
	}
	return files, nil
}

// payloadBytes 只接受发布脚本写入的固定载荷，不能把遗留文件当作主程序。
func payloadBytes(source fs.FS) ([]byte, error) {
	data, err := fs.ReadFile(source, "payload/cfst-gui.exe")
	if err != nil || len(data) == 0 {
		return nil, errNoPayload
	}
	return data, nil
}

// installerUIMessages 是安装器页面的双语文案单一来源：静态 HTML 占位符与 JS 动态文本共用。
var installerUIMessages = map[string][2]string{
	"page_title":                {"CFST-GUI 安装程序", "CFST-GUI Installer"},
	"brand_suffix":              {"安装程序", "Installer"},
	"close":                     {"关闭", "Close"},
	"subtitle":                  {"Cloudflare 测速与优选 IP 控制面板", "Cloudflare speed test and preferred IP control panel"},
	"section_location":          {"安装目录", "Install location"},
	"browse":                    {"浏览...", "Browse..."},
	"section_options":           {"安装选项", "Install options"},
	"desktop_shortcut":          {"创建桌面快捷方式", "Create desktop shortcut"},
	"launch_after":              {"安装完成后立即启动", "Launch when installation finishes"},
	"status_label":              {"状态：", "Status: "},
	"installing":                {"正在安装...", "Installing..."},
	"legal_open_title":          {"查看安装包内嵌的许可证", "View licenses bundled with this installer"},
	"legal_open":                {"查看许可证", "View licenses"},
	"cancel":                    {"取消", "Cancel"},
	"legal_title":               {"许可证", "Licenses"},
	"legal_tab_license":         {"GPL-3.0 许可证", "GPL-3.0 License"},
	"legal_tab_notices":         {"第三方声明", "Third-party notices"},
	"loading":                   {"加载中…", "Loading..."},
	"running_title":             {"应用正在运行", "Application is running"},
	"running_body":              {"检测到 CFST-GUI 正在运行。安装前需要先关闭它，是否关闭应用并继续安装？", "CFST-GUI is running. It must be closed before installation. Do you want to close it and continue?"},
	"running_note":              {"安装会先结束该安装目录下的应用进程。", "Installation will first end the app process in the selected install directory."},
	"running_confirm":           {"关闭应用并继续", "Close app and continue"},
	"status_waiting":            {"等待安装", "Ready to install"},
	"install_now":               {"立即安装", "Install now"},
	"demo_legal":                {"演示模式：安装包构建后在此显示内嵌许可证原文。", "Demo mode: the bundled license text is shown here in a built installer."},
	"legal_error_prefix":        {"无法读取许可证：", "Unable to read license: "},
	"status_completed":          {"安装完成", "Installation complete"},
	"status_failed":             {"安装失败", "Installation failed"},
	"tail_success":              {"成功", "OK"},
	"tail_failed":               {"失败", "Failed"},
	"closing_app":               {"正在关闭应用…", "Closing application..."},
	"close_app_failed_fallback": {"未能关闭应用", "Unable to close the application"},
	"close_app_failed_prefix":   {"关闭失败：", "Close failed: "},
	"retry_manual_suffix":       {"。请手动退出应用后重试。", ". Please exit the application manually and try again."},
	"install_canceled_line":     {"已取消安装", "Installation canceled"},
	"demo_webview_check":        {"正在检查 Microsoft Edge WebView2 运行时... ", "Checking Microsoft Edge WebView2 Runtime... "},
	"demo_ok":                   {"正常", "OK"},
	"demo_extract_prefix":       {"正在解压 cfst-gui.exe 到 ", "Extracting cfst-gui.exe to "},
	"demo_shortcut":             {"正在创建桌面快捷方式... ", "Creating desktop shortcut... "},
	"demo_done":                 {"完成", "Done"},
	"demo_registry":             {"正在写入系统卸载信息... ", "Writing system uninstall information... "},
	"connection_lost":           {"连接中断", "Connection lost"},
	"canceled":                  {"已取消", "Canceled"},
}

func installerUIString(key string) string {
	pair, ok := installerUIMessages[key]
	if !ok {
		return key
	}
	if installerIsEnglish() {
		return pair[1]
	}
	return pair[0]
}

func installerUIJSON() string {
	values := make(map[string]string, len(installerUIMessages))
	for key := range installerUIMessages {
		values[key] = installerUIString(key)
	}
	data, err := json.Marshal(values)
	if err != nil {
		return "{}"
	}
	return string(data)
}

// renderUI 把运行期才知道的值注入静态页。
// 走字符串替换而不是模板引擎：页面只有一个，替换点固定且可 grep。
// S3 拆分后样式/脚本是独立静态资源（handleUIAsset），占位符只存在于 index.html。
func renderUI(opts Options, webview2OK bool) string {
	state, text := "ok", it("WebView2 运行时：已就绪", "WebView2 runtime: ready")
	if !webview2OK {
		state, text = "missing", it("WebView2 运行时：未安装", "WebView2 runtime: not installed")
	}
	checked := func(enabled bool) string {
		if enabled {
			return "checked"
		}
		return ""
	}
	replacer := strings.NewReplacer(
		"{{VERSION}}", html.EscapeString(version),
		"{{TARGET_DIR}}", html.EscapeString(opts.Dir),
		"{{DESKTOP_CHECKED}}", checked(opts.DesktopShortcut),
		"{{LAUNCH_CHECKED}}", checked(opts.Launch),
		"{{WEBVIEW2_STATE}}", state,
		"{{WEBVIEW2_TEXT}}", text,
		"{{LANG}}", installerLocaleTag(),
		"{{I18N_JSON}}", installerUIJSON(),
	)
	page, err := fs.ReadFile(uiFS, "ui/index.html")
	if err != nil {
		// 编译期嵌入缺失属于构建错误，运行期不可能发生。
		panic("installer: embedded ui/index.html missing: " + err.Error())
	}
	rendered := replacer.Replace(string(page))
	for key := range installerUIMessages {
		rendered = strings.ReplaceAll(rendered, "{{T_"+key+"}}", html.EscapeString(installerUIString(key)))
	}
	return rendered
}

// handleUIAsset 服务拆分后的安装器静态样式/脚本：编译期嵌入、运行期只读。
// 与 handleIndex 一致 no-store，避免 WebView2 缓存旧版页面资源。
func handleUIAsset(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := fs.ReadFile(uiFS, "ui/"+name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(data)
	}
}
