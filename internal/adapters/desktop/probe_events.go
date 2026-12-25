package desktop

import (
	"github.com/axuitomo/CFST-GUI/internal/adapters/desktop/wailsruntime"
	"github.com/axuitomo/CFST-GUI/internal/adapters/host"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

func (a *App) emitProbeEvent(event appcore.ProbeEvent) {
	defer func() {
		if recovered := recover(); recovered != nil {
			_ = utils.AppendErrorLog(host.ErrorLogFilePath(), "desktop.probe_event_emit_failed", map[string]any{
				"event":   event.Event,
				"message": i18n.Textf("桌面探测事件发送失败：%v", "Failed to emit desktop probe event: %v", recovered),
				"task_id": event.TaskID,
			})
		}
	}()
	// 上传结论的系统通知在 Go 侧发：托盘常驻时窗口可能是隐藏的，前端发起通知既拿不到
	// 焦点也没法保证宿主可用。消息体与前端此前的通知文案保持一致。
	if body := uploadNotificationBody(event); body != "" {
		go sendDesktopNotification(i18n.Text("CFST 上传结论", "CFST Upload Summary"), body)
	}
	ctx := a.currentContext()
	if ctx == nil {
		return
	}
	wailsruntime.EventsEmit(ctx, appcore.ProbeEventChannel, event)
}
