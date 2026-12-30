package probecore

import (
	"errors"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

type WorkflowConfig struct {
	DownloadSpeedMetric string
	PrintNum            int
	TCPPort             int
}

type WorkflowSource struct {
	Summary  SourceSummary
	Text     string
	Warnings []string
}

type WorkflowRunRequest struct {
	Config        WorkflowConfig
	Groups        []PortGroup
	SourceDomains map[string]string
	SourcePorts   map[string]int
	Source        WorkflowSource
	TaskContext   TaskContext
	TaskID        string
}

type WorkflowGroupRequest struct {
	DisableDebugLog bool
	DisableExport   bool
	Group           PortGroup
	// Source 是本组已展开去重的候选摘要；非空时执行器不必再解析 SourceText。
	Source      SourceSummary
	SourceText  string
	TaskContext TaskContext
	TaskID      string
}

type WorkflowGroupResult struct {
	DebugLogPath     string
	DurationMS       int64
	FailureStage     string
	OutputFile       string
	RawResults       []utils.CloudflareIPData
	Results          []ProbeRow
	Source           SourceSummary
	StartedAt        string
	Summary          ProbeSummary
	TaskContext      TaskContext
	TraceDiagnostics map[string]any
	Warnings         []string
}

type WorkflowExportRequest struct {
	DebugLogPath string
	RawResults   []utils.CloudflareIPData
	TaskID       string
}

type WorkflowExportResult struct {
	OutputFile string
	Warnings   []string
}

type WorkflowLifecycle struct {
	DebugLogPath string
	StartedAt    time.Time
	Warnings     []string
	Close        func()
}

type WorkflowAdapter struct {
	BeginMultiGroup func(WorkflowRunRequest) (WorkflowLifecycle, error)
	Export          func(WorkflowExportRequest) (WorkflowExportResult, error)
	Now             func() time.Time
	RunGroup        func(WorkflowGroupRequest) (WorkflowGroupResult, error)
}

type WorkflowRunResult struct {
	DebugLogPath     string
	DurationMS       int64
	FailureStage     string
	OutputFile       string
	RawResults       []utils.CloudflareIPData
	Results          []ProbeRow
	Source           SourceSummary
	StartedAt        string
	Summary          ProbeSummary
	TaskContext      TaskContext
	TraceDiagnostics map[string]any
	Warnings         []string
}

func RunProbeWorkflow(req WorkflowRunRequest, adapter WorkflowAdapter) (WorkflowRunResult, error) {
	if adapter.RunGroup == nil {
		return WorkflowRunResult{}, errors.New("probe workflow missing RunGroup adapter")
	}

	groups := normalizedWorkflowGroups(req)
	if len(groups) <= 1 {
		return runSingleGroupWorkflow(req, groups, adapter)
	}

	return runMultiGroupWorkflow(req, groups, adapter)
}

func runSingleGroupWorkflow(req WorkflowRunRequest, groups []PortGroup, adapter WorkflowAdapter) (WorkflowRunResult, error) {
	groupReq := singleWorkflowGroupRequest(req, groups)
	groupResult, err := adapter.RunGroup(groupReq)
	return workflowResultFromGroup(req, groupReq, groupResult), err
}

func runMultiGroupWorkflow(req WorkflowRunRequest, groups []PortGroup, adapter WorkflowAdapter) (WorkflowRunResult, error) {
	now := time.Now
	if adapter.Now != nil {
		now = adapter.Now
	}
	lifecycle := WorkflowLifecycle{StartedAt: now()}
	if adapter.BeginMultiGroup != nil {
		started, err := adapter.BeginMultiGroup(req)
		if err != nil {
			return WorkflowRunResult{}, err
		}
		lifecycle = started
		if lifecycle.StartedAt.IsZero() {
			lifecycle.StartedAt = now()
		}
	}
	if lifecycle.Close != nil {
		defer lifecycle.Close()
	}

	combinedRaw := make([]utils.CloudflareIPData, 0, req.Source.Summary.ValidCount)
	combinedRows := make([]ProbeRow, 0, req.Source.Summary.ValidCount)
	warnings := append([]string(nil), lifecycle.Warnings...)
	summaryTotal := 0
	summaryFailed := 0
	summaryProcessed := 0
	summarySkipped := 0
	hasGroupProcessed := false
	debugLogPath := lifecycle.DebugLogPath
	var traceDiagnostics map[string]any

	for _, group := range groups {
		groupReq := WorkflowGroupRequest{
			DisableDebugLog: true,
			DisableExport:   true,
			Group:           group,
			Source:          SummarizeEntries(group.IPs),
			SourceText:      strings.Join(group.IPs, "\n"),
			TaskContext:     taskContextForWorkflowPort(req.TaskContext, group.Port),
			TaskID:          req.TaskID,
		}
		groupResult, err := adapter.RunGroup(groupReq)
		warnings = append(warnings, groupResult.Warnings...)
		traceDiagnostics = mergeTraceDiagnostics(traceDiagnostics, groupResult.TraceDiagnostics)
		if groupResult.DebugLogPath != "" {
			debugLogPath = groupResult.DebugLogPath
		}
		if err != nil {
			if errors.Is(err, ErrProbeCanceled) {
				if groupResult.FailureStage == StageDownload {
					for _, item := range groupResult.RawResults {
						combinedRaw = append(combinedRaw, item)
						ip := item.IP.String()
						combinedRows = append(combinedRows, ConvertProbeRowWithSource(item, sourcePortForIP(req.SourcePorts, ip), sourceDomainForIP(req.SourceDomains, ip), group.Port))
					}
					if groupResult.Summary.Total > 0 {
						summaryTotal += groupResult.Summary.Total
						summaryFailed += groupResult.Summary.Failed
						hasGroupProcessed = true
						summaryProcessed += groupResult.Summary.Processed
						summarySkipped += groupResult.Summary.Skipped
					}
				}
				if len(combinedRaw) > 0 {
					selectedRaw, selectedRows := LimitFinalProbeResults(combinedRaw, combinedRows, req.Config.PrintNum, req.Config.DownloadSpeedMetric)
					if summaryTotal <= 0 {
						summaryTotal = len(combinedRows)
						summaryProcessed = summaryTotal
						summaryFailed = max(0, summaryTotal-len(selectedRows))
					}
					summary := SummarizeProbeRows(selectedRows, summaryTotal)
					if hasGroupProcessed {
						summary.Failed = summaryFailed
						summary.Processed = summaryProcessed
						summary.Skipped = summarySkipped
					}
					taskContext := req.TaskContext
					taskContext.CurrentTestPort = 0
					outputFile := ""
					if adapter.Export != nil && len(selectedRaw) > 0 {
						exported, exportErr := adapter.Export(WorkflowExportRequest{
							DebugLogPath: debugLogPath,
							RawResults:   selectedRaw,
							TaskID:       req.TaskID,
						})
						warnings = append(warnings, exported.Warnings...)
						if exportErr == nil {
							outputFile = exported.OutputFile
						} else {
							warnings = append(warnings, i18n.Textf("提前导出结果失败：%v", "Failed to export early results: %v", exportErr))
						}
					}
					return WorkflowRunResult{
						DebugLogPath:     debugLogPath,
						DurationMS:       now().Sub(lifecycle.StartedAt).Milliseconds(),
						FailureStage:     StageDownload,
						OutputFile:       outputFile,
						RawResults:       append([]utils.CloudflareIPData(nil), selectedRaw...),
						Results:          selectedRows,
						Source:           req.Source.Summary,
						StartedAt:        lifecycle.StartedAt.Format(time.RFC3339),
						Summary:          summary,
						TaskContext:      taskContext,
						TraceDiagnostics: traceDiagnostics,
						Warnings:         DedupeStrings(append(warnings, req.Source.Warnings...)),
					}, err
				}
			}
			failed := workflowResultFromGroup(req, groupReq, groupResult)
			failed.DebugLogPath = debugLogPath
			failed.TraceDiagnostics = traceDiagnostics
			failed.Warnings = DedupeStrings(warnings)
			return failed, err
		}
		if groupResult.Summary.Total > 0 {
			summaryTotal += groupResult.Summary.Total
			summaryFailed += groupResult.Summary.Failed
			if groupResult.Summary.Processed > 0 || groupResult.Summary.Skipped > 0 {
				hasGroupProcessed = true
				summaryProcessed += groupResult.Summary.Processed
				summarySkipped += groupResult.Summary.Skipped
			} else {
				summaryProcessed += groupResult.Summary.Total
			}
		}
		for _, item := range groupResult.RawResults {
			combinedRaw = append(combinedRaw, item)
			ip := item.IP.String()
			combinedRows = append(combinedRows, ConvertProbeRowWithSource(item, sourcePortForIP(req.SourcePorts, ip), sourceDomainForIP(req.SourceDomains, ip), group.Port))
		}
	}

	selectedRaw, selectedRows := LimitFinalProbeResults(combinedRaw, combinedRows, req.Config.PrintNum, req.Config.DownloadSpeedMetric)
	outputFile := ""
	if len(selectedRaw) > 0 && adapter.Export != nil {
		exportResult, err := adapter.Export(WorkflowExportRequest{
			DebugLogPath: debugLogPath,
			RawResults:   selectedRaw,
			TaskID:       req.TaskID,
		})
		warnings = append(warnings, exportResult.Warnings...)
		if err != nil {
			warnings = append(warnings, err.Error())
		} else {
			outputFile = exportResult.OutputFile
		}
	}

	if summaryTotal <= 0 {
		summaryTotal = len(combinedRows)
		if summaryTotal == 0 {
			summaryTotal = req.Source.Summary.ValidCount
		}
		summaryProcessed = summaryTotal
		summaryFailed = max(0, summaryTotal-len(selectedRows))
	}
	summary := SummarizeProbeRows(selectedRows, summaryTotal)
	if hasGroupProcessed {
		summary.Failed = summaryFailed
		summary.Processed = summaryProcessed
		summary.Skipped = summarySkipped
	} else {
		summary.Processed = summaryTotal
	}

	taskContext := req.TaskContext
	taskContext.CurrentTestPort = 0

	return WorkflowRunResult{
		DebugLogPath:     debugLogPath,
		DurationMS:       now().Sub(lifecycle.StartedAt).Milliseconds(),
		OutputFile:       outputFile,
		RawResults:       append([]utils.CloudflareIPData(nil), selectedRaw...),
		Results:          selectedRows,
		Source:           req.Source.Summary,
		StartedAt:        lifecycle.StartedAt.Format(time.RFC3339),
		Summary:          summary,
		TaskContext:      taskContext,
		TraceDiagnostics: traceDiagnostics,
		Warnings:         DedupeStrings(append(warnings, req.Source.Warnings...)),
	}, nil
}

func mergeTraceDiagnostics(dst, src map[string]any) map[string]any {
	if len(src) == 0 {
		return dst
	}
	if dst == nil {
		dst = make(map[string]any, len(src))
	}
	for key, value := range src {
		switch key {
		case "reason_counts", "status_counts":
			if incoming, ok := value.(map[string]int); ok {
				merged, ok := dst[key].(map[string]int)
				if !ok || merged == nil {
					merged = make(map[string]int, len(incoming))
				}
				for k, v := range incoming {
					merged[k] += v
				}
				dst[key] = merged
				continue
			}
		case "samples":
			if incoming, ok := value.([]map[string]any); ok {
				existing, _ := dst[key].([]map[string]any)
				merged := make([]map[string]any, 0, len(existing)+len(incoming))
				merged = append(merged, existing...)
				merged = append(merged, incoming...)
				dst[key] = merged
				continue
			}
		}
		if _, exists := dst[key]; !exists {
			dst[key] = value
		}
	}
	return dst
}

func normalizedWorkflowGroups(req WorkflowRunRequest) []PortGroup {
	if len(req.Groups) > 0 {
		return req.Groups
	}
	globalPort := req.TaskContext.GlobalTCPPort
	if globalPort <= 0 {
		globalPort = req.Config.TCPPort
	}
	if len(req.Source.Summary.Valid) > 0 {
		return PortGroups(req.Source.Summary.Valid, req.SourcePorts, globalPort, req.TaskContext.PortPolicy)
	}
	return nil
}

func singleWorkflowGroupRequest(req WorkflowRunRequest, groups []PortGroup) WorkflowGroupRequest {
	sourceText := req.Source.Text
	taskContext := req.TaskContext
	group := PortGroup{}
	if len(groups) == 1 {
		group = groups[0]
		if len(group.IPs) > 0 {
			sourceText = strings.Join(group.IPs, "\n")
		}
		taskContext = taskContextForWorkflowPort(taskContext, group.Port)
	} else if taskContext.CurrentTestPort <= 0 {
		taskContext = taskContextForWorkflowPort(taskContext, req.Config.TCPPort)
	}
	groupRequest := WorkflowGroupRequest{
		Group:       group,
		SourceText:  sourceText,
		TaskContext: taskContext,
		TaskID:      req.TaskID,
	}
	if len(group.IPs) > 0 {
		groupRequest.Source = SummarizeEntries(group.IPs)
	} else if len(req.Source.Summary.Valid) > 0 {
		groupRequest.Source = req.Source.Summary
	}
	return groupRequest
}

func workflowResultFromGroup(req WorkflowRunRequest, groupReq WorkflowGroupRequest, groupResult WorkflowGroupResult) WorkflowRunResult {
	rows := groupResult.Results
	if len(rows) == 0 && len(groupResult.RawResults) > 0 {
		rows = make([]ProbeRow, 0, len(groupResult.RawResults))
		for _, item := range groupResult.RawResults {
			ip := item.IP.String()
			rows = append(rows, ConvertProbeRowWithSource(item, sourcePortForIP(req.SourcePorts, ip), sourceDomainForIP(req.SourceDomains, ip), groupReq.Group.Port))
		}
	}
	source := groupResult.Source
	if source.CandidateCount == 0 && source.ValidCount == 0 {
		source = req.Source.Summary
	}
	taskContext := groupResult.TaskContext
	if taskContext.PortPolicy == "" {
		taskContext = groupReq.TaskContext
	}
	summary := groupResult.Summary
	if summary.Total <= 0 {
		summary = SummarizeProbeRows(rows, len(rows))
	}
	return WorkflowRunResult{
		DebugLogPath:     groupResult.DebugLogPath,
		DurationMS:       groupResult.DurationMS,
		FailureStage:     groupResult.FailureStage,
		OutputFile:       groupResult.OutputFile,
		RawResults:       append([]utils.CloudflareIPData(nil), groupResult.RawResults...),
		Results:          rows,
		Source:           source,
		StartedAt:        groupResult.StartedAt,
		Summary:          summary,
		TaskContext:      taskContext,
		TraceDiagnostics: groupResult.TraceDiagnostics,
		Warnings:         DedupeStrings(groupResult.Warnings),
	}
}

func taskContextForWorkflowPort(taskContext TaskContext, port int) TaskContext {
	if taskContext.PortPolicy == "" {
		taskContext.PortPolicy = PortPolicyFixedGlobal
	}
	if port > 0 {
		taskContext.CurrentTestPort = port
		if taskContext.GlobalTCPPort <= 0 {
			taskContext.GlobalTCPPort = port
		}
	}
	return taskContext
}

func sourcePortForIP(sourcePorts map[string]int, ip string) int {
	if len(sourcePorts) == 0 {
		return 0
	}
	return sourcePorts[strings.TrimSpace(ip)]
}

func sourceDomainForIP(sourceDomains map[string]string, ip string) string {
	if len(sourceDomains) == 0 {
		return ""
	}
	return strings.TrimSpace(sourceDomains[strings.TrimSpace(ip)])
}
