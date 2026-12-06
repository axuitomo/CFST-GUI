package appcore

import (
	"context"
	"fmt"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/sources"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
)

const sourcePreviewTimeout = 12 * time.Second

func (s *Service) inspectSource(request contracts.SourcePreviewRequest, fetch bool) CommandResult {
	if !sources.HasSourceInput(request.Source) {
		return NewCommandResult("SOURCE_INPUT_EMPTY", nil, "输入源缺少可读取的内容。", false, nil, nil)
	}

	s.mu.RLock()
	options := s.options.ProbeConfigOptions
	s.mu.RUnlock()
	options.Now = s.now()
	cfg, configWarnings := probecore.ConfigSnapshotToProbeConfig(cloneServiceMap(request.Config), options)
	request.Source = sources.SourcesWithGroupIPMode([]contracts.Source{request.Source}, sources.SourceGroupModeFromSnapshot(request.Config))[0]
	ctx := context.Background()
	var cancel context.CancelFunc
	if !fetch {
		ctx, cancel = context.WithTimeout(ctx, sourcePreviewTimeout)
		defer cancel()
	}
	result, err := s.processProbeSourceWithOptions(ctx, cfg, request.Source, s.sourceHTTPClient(cfg), s.now(), "", !fetch)
	warnings := append(configWarnings, result.Warnings...)
	if err != nil {
		return NewCommandResult("SOURCE_READ_FAILED", nil, err.Error(), false, nil, warnings)
	}

	persist := fetch || request.PersistState
	if persist {
		if err := s.PersistSourceStatuses([]contracts.SourceStatus{result.Status}); err != nil {
			warnings = append(warnings, fmt.Sprintf("更新输入源状态失败：%v", err))
		}
	}

	previewLimit := request.PreviewLimit
	if previewLimit <= 0 {
		previewLimit = 16
	}
	previewEntries := result.Entries
	if len(previewEntries) > previewLimit {
		previewEntries = previewEntries[:previewLimit]
	}
	action := "预览"
	if persist {
		action = "抓取"
	}

	return NewCommandResult("SOURCE_PREVIEW_READY", map[string]any{
		"preview_entries": previewEntries,
		"port_summary":    probecore.PortSummary(result.Entries, result.SourcePorts, cfg.TCPPort, cfg.PortPolicy),
		"source_status":   result.Status,
		"summary": map[string]any{
			"action":        action,
			"invalid_count": result.InvalidCount,
			"mode":          sources.SourceIPMode(request.Source),
			"name":          sources.SourceName(request.Source),
			"total_count":   len(result.Entries),
		},
	}, fmt.Sprintf("%s已完成，可预览 %d 条候选。", action, len(previewEntries)), true, nil, warnings)
}
