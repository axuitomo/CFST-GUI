//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"time"
)

func (s *server) handleLegal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, it("请求方法不受支持", "Method not allowed"), http.StatusMethodNotAllowed)
		return
	}
	name := r.URL.Query().Get("name")
	allowed := false
	for _, candidate := range installerLegalFileNames {
		if candidate == name {
			allowed = true
			break
		}
	}
	if !allowed {
		http.Error(w, it("未知的许可证文件", "Unknown license file"), http.StatusNotFound)
		return
	}
	source := s.legalFS
	if source == nil {
		source = payloadFS
	}
	files, err := installerLegalFiles(source)
	if err != nil {
		http.Error(w, it("安装包中没有内嵌许可证文本", "No bundled license text found in the installer"), http.StatusServiceUnavailable)
		return
	}
	for _, file := range files {
		if file.name != name {
			continue
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(file.data)
		return
	}
	http.Error(w, it("未知的许可证文件", "Unknown license file"), http.StatusNotFound)
}

func (s *server) handleBrowse(w http.ResponseWriter, r *http.Request) {
	dir, err := pickFolder(s.opts.Dir)
	if err != nil || dir == "" {
		writeJSON(w, map[string]string{"dir": "", "error": errString(err)})
		return
	}
	writeJSON(w, map[string]string{"dir": dir})
}

// handleRunning 供界面在开始安装前判断目标程序是否正在运行。
func (s *server) handleRunning(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, it("请求方法不受支持", "Method not allowed"), http.StatusMethodNotAllowed)
		return
	}
	dir := r.URL.Query().Get("dir")
	if dir == "" {
		dir = s.opts.Dir
	}
	pids, err := runningProcessIDs(filepath.Join(dir, appExeName))
	if err != nil {
		writeJSON(w, map[string]any{"running": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"running": len(pids) > 0, "count": len(pids)})
}

// handleCloseApp 只在用户确认关闭应用后调用：结束目标安装目录里的主程序。
func (s *server) handleCloseApp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, it("请求方法不受支持", "Method not allowed"), http.StatusMethodNotAllowed)
		return
	}
	dir := r.URL.Query().Get("dir")
	if dir == "" {
		dir = s.opts.Dir
	}
	target := filepath.Join(dir, appExeName)
	pids, err := runningProcessIDs(target)
	if err != nil {
		writeJSON(w, map[string]any{"closed": false, "error": it("检测应用运行状态失败：", "Failed to check whether the application is running: ") + err.Error()})
		return
	}
	if len(pids) == 0 {
		writeJSON(w, map[string]any{"closed": true})
		return
	}
	if err := closeProcesses(pids); err != nil {
		writeJSON(w, map[string]any{"closed": false, "error": err.Error()})
		return
	}
	// 进程结束后系统还需要一点时间释放 exe 句柄，等它彻底可替换再返回。
	var remaining []uint32
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		remaining, _ = runningProcessIDs(target)
		if len(remaining) == 0 {
			break
		}
	}
	if len(remaining) > 0 {
		writeJSON(w, map[string]any{"closed": false, "error": it("应用仍在运行，请手动退出后重试", "The application is still running. Exit it manually and try again.")})
		return
	}
	writeJSON(w, map[string]any{"closed": true})
}

// handleDrag 由标题栏的 mousedown 调用，交给 Wails 走原生窗口拖动。
// 不依赖 WebView2 的运行时消息转发，提权运行时同样有效。
func (s *server) handleDrag(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, it("请求方法不受支持", "Method not allowed"), http.StatusMethodNotAllowed)
		return
	}
	if s.startDrag == nil {
		http.Error(w, it("窗口尚未就绪", "Window is not ready"), http.StatusServiceUnavailable)
		return
	}
	s.startDrag()
	writeJSON(w, map[string]bool{"ok": true})
}

// handleInstall 用 SSE 推进度：EventSource 只支持 GET，所以选项走查询参数。
func (s *server) handleInstall(w http.ResponseWriter, r *http.Request) {
	if !s.running.CompareAndSwap(false, true) {
		http.Error(w, it("安装已在进行中", "Installation is already in progress"), http.StatusConflict)
		return
	}
	defer s.running.Store(false)
	s.cancelled.Store(false)

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, it("当前环境不支持进度推送", "Progress streaming is not supported in this environment"), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")

	opts := s.opts
	if dir := r.URL.Query().Get("dir"); dir != "" {
		opts.Dir = dir
	}
	opts.DesktopShortcut = queryBool(r, "desktop", opts.DesktopShortcut)
	opts.Launch = queryBool(r, "launch", opts.Launch)

	send := func(v any) {
		data, err := json.Marshal(v)
		if err != nil {
			return
		}
		_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
		flusher.Flush()
	}

	emit := func(percent int, line string) error {
		if s.cancelled.Load() {
			return ErrCancelled
		}
		send(map[string]any{"p": percent, "line": line})
		return nil
	}

	err := Install(s.payload, s.self, opts, emit)
	switch {
	case errors.Is(err, ErrCancelled):
		send(map[string]any{"p": 0, "line": it("已取消", "Canceled"), "done": true, "cancelled": true})
	default:
		if err != nil {
			send(map[string]any{"line": err.Error(), "done": true, "error": err.Error()})
			return
		}
		send(map[string]any{"p": 100, "line": it("安装完成", "Installation complete"), "done": true, "ok": true})
		// 成功安装后自动关闭安装器；保留短暂停留让完成日志可见。
		// 失败和取消不走这里，窗口继续保留给用户排查。
		s.scheduleQuit(installerAutoCloseDelay)
	}
}
