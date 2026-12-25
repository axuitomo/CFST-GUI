package host

import (
	"encoding/json"
	"fmt"
	"runtime/debug"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

func (h *Host) Invoke(command string, payloadJSON string) (response string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			_ = utils.AppendErrorLog(ErrorLogFilePath(), "host.command_panic", map[string]any{
				"command": command,
				"panic":   fmt.Sprintf("%v", recovered),
				"stack":   string(debug.Stack()),
			})
			response = encodeInvokeResult(appcore.NewCommandResult("COMMAND_PANIC", nil, fmt.Sprintf("command panicked: %v", recovered), false, nil, nil))
		}
	}()
	if strings.EqualFold(strings.TrimSpace(command), DroppedSourcesCommand) {
		return encodeInvokeResult(h.consumeDroppedSourcesResult())
	}
	return encodeInvokeResult(h.Core.Invoke(command, payloadJSON))
}

func encodeInvokeResult(result any) string {
	raw, err := json.Marshal(result)
	if err == nil {
		return string(raw)
	}
	fallback, _ := json.Marshal(appcore.NewCommandResult("COMMAND_ENCODE_FAILED", nil, err.Error(), false, nil, nil))
	return string(fallback)
}
