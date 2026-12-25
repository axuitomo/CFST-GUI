package webui

import (
	"github.com/axuitomo/CFST-GUI/internal/adapters/host"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

func (a *App) emitProbeEvent(event appcore.ProbeEvent) {
	defer func() {
		if recovered := recover(); recovered != nil {
			_ = utils.AppendErrorLog(host.ErrorLogFilePath(), "webui.probe_event_emit_failed", map[string]any{
				"event":   event.Event,
				"message": i18n.Textf("WebUI 探测事件发送失败：%v", "Failed to emit WebUI probe event: %v", recovered),
				"task_id": event.TaskID,
			})
		}
	}()
	if a.eventHub != nil {
		a.eventHub.publish(event)
	}
}
