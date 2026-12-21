package sources

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/colodict"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/task"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

type SourceContentResult struct {
	Raw      string
	Warnings []string
}

type SourceProcessResult struct {
	Entries          []string
	MCISCandidates   []probecore.MCISCandidate
	InvalidCount     int
	DuplicateCount   int
	SourceDomains    map[string]string
	SourcePorts      map[string]int
	ColoFilter       string
	ColoFilterActive bool
	ColoFilterColos  []string
	ColoMode         string
	Status           contracts.SourceStatus
	Warnings         []string
}

type PreparedSources struct {
	Error             error
	Entries           []string
	Text              string
	FatalErrors       []string
	InvalidCount      int
	DuplicateCount    int
	MCISCandidates    map[string]probecore.MCISCandidate
	SourceDomains     map[string]string
	SourcePorts       map[string]int
	SourceColoFilters task.SourceColoFilterMap
	SourceStatuses    []contracts.SourceStatus
	Warnings          []string
}

type PrepareSourcesOptions struct {
	Context       context.Context
	Config        probecore.ProbeConfig
	ProcessSource func(contracts.Source) (SourceProcessResult, error)
	Sources       []contracts.Source
}

func HasSourceInput(source contracts.Source) bool {
	switch SourceKind(source) {
	case "inline":
		return strings.TrimSpace(source.Content) != ""
	case "file":
		return strings.TrimSpace(source.Path) != ""
	default:
		return strings.TrimSpace(source.URL) != ""
	}
}

func SourceName(source contracts.Source) string {
	if name := strings.TrimSpace(source.Name); name != "" {
		return name
	}
	if label := strings.TrimSpace(source.Label); label != "" {
		return label
	}
	switch SourceKind(source) {
	case "file":
		return i18n.Text("本地文件来源", "Local File Source")
	case "inline":
		return i18n.Text("手动输入来源", "Inline Input Source")
	default:
		return i18n.Text("远程来源", "Remote Source")
	}
}

func SourceKind(source contracts.Source) string {
	switch strings.ToLower(strings.TrimSpace(source.Kind)) {
	case "inline", "file":
		return strings.ToLower(strings.TrimSpace(source.Kind))
	default:
		return "url"
	}
}

// SourceEnabled 判断输入源是否参与任务。SourcesFromAny 会把缺少 enabled 字段的
// 旧配置补成启用，这里保留全空（旧版单源）也视为启用的兜底。
func SourceEnabled(source contracts.Source) bool {
	if source.Enabled {
		return true
	}
	return source.ID == "" && source.Name == "" && source.IPLimit == 0 && source.IPMode == ""
}

// SourceIPLimit 把输入源配置的 ip_limit 翻译成具体的候选池容量。
// 0 表示使用 fallback；负值表示"不限量"，原样下传，由构建器按可配置的池上限执行。
func SourceIPLimit(source contracts.Source, fallback int) int {
	if source.IPLimit < 0 {
		return source.IPLimit
	}
	if source.IPLimit == 0 {
		return fallback
	}
	return source.IPLimit
}

func SourceIPMode(source contracts.Source) string {
	if strings.EqualFold(strings.TrimSpace(source.IPMode), "mcis") {
		return "mcis"
	}
	return "traverse"
}

func ProcessSource(
	source contracts.Source,
	cfg probecore.ProbeConfig,
	client *http.Client,
	now time.Time,
	loadContent func(contracts.Source, probecore.ProbeConfig, *http.Client) (SourceContentResult, error),
	buildEntries func(string, contracts.Source, probecore.ProbeConfig) (probecore.SourceBuildResult, error),
) (SourceProcessResult, error) {
	status := contracts.SourceStatus{
		ID:               strings.TrimSpace(source.ID),
		LastFetchedAt:    strings.TrimSpace(source.LastFetchedAt),
		LastFetchedCount: source.LastFetchedCount,
		StatusText:       strings.TrimSpace(source.StatusText),
	}

	content, err := loadContent(source, cfg, client)
	if err != nil {
		// 失败只改状态文本：last_fetched_at/count 表示最后一次成功读取，
		// 失败时覆盖会让一次网络抖动抹掉历史可用信息。
		status.StatusText = truncateStatusText(i18n.Textf("最近读取失败 · %s", "Last load failed · %s", err.Error()), maxSourceStatusTextRunes)
		return SourceProcessResult{Status: status}, err
	}

	buildResult, err := buildEntries(content.Raw, source, cfg)
	entries := buildResult.Entries
	sourceDomains := buildResult.SourceDomains
	sourcePorts := buildResult.SourcePorts
	warnings := buildResult.Warnings
	invalidCount := buildResult.InvalidCount
	warnings = append(content.Warnings, warnings...)
	if err != nil {
		status.StatusText = truncateStatusText(i18n.Textf("最近读取失败 · %s", "Last load failed · %s", err.Error()), maxSourceStatusTextRunes)
		return SourceProcessResult{
			InvalidCount:     invalidCount,
			ColoFilterActive: buildResult.ColoFilterActive,
			ColoFilterColos:  append([]string(nil), buildResult.ColoFilterColos...),
			Status:           status,
			Warnings:         warnings,
		}, err
	}

	action := i18n.Text("载入", "load")
	if SourceKind(source) == "url" {
		action = i18n.Text("抓取", "fetch")
	}
	status.LastFetchedAt = now.Format(time.RFC3339)
	status.LastFetchedCount = len(entries)
	if len(entries) > 0 {
		status.StatusText = i18n.Textf("最近%s成功 · %s · %d 条", "Last %s succeeded · %s · %d items", action, now.Format("2006/1/2 15:04:05"), len(entries))
	} else {
		status.StatusText = i18n.Textf("最近%s完成 · %s · 0 条", "Last %s finished · %s · 0 items", action, now.Format("2006/1/2 15:04:05"))
	}

	return SourceProcessResult{
		Entries:          entries,
		MCISCandidates:   append([]probecore.MCISCandidate(nil), buildResult.MCISCandidates...),
		InvalidCount:     invalidCount,
		DuplicateCount:   buildResult.DuplicateCount,
		SourceDomains:    sourceDomains,
		SourcePorts:      sourcePorts,
		ColoFilter:       strings.TrimSpace(source.ColoFilter),
		ColoFilterActive: buildResult.ColoFilterActive,
		ColoFilterColos:  append([]string(nil), buildResult.ColoFilterColos...),
		ColoMode:         task.NormalizeColoFilterMode(source.ColoFilterMode),
		Status:           status,
		Warnings:         warnings,
	}, nil
}

// sourcePrepareConcurrency 限制同时读取的输入源数量。
// 源之间没有依赖，串行读取会让阶段 0 的耗时变成各源耗时之和（每源还要付 DoH、ECH、
// jsDelivr 兜底与 429 退避）；但同一 host 并发过高会撞限流，所以只开到 4。
const sourcePrepareConcurrency = 4

// sourcePrepareOutcome 按输入源下标存放单个源的读取结果。聚合阶段再顺序合并，
// 保证警告、状态与 fatal 错误的顺序与串行实现完全一致。
type sourcePrepareOutcome struct {
	disabled bool
	result   SourceProcessResult
	err      error
}

func PrepareSources(options PrepareSourcesOptions) PreparedSources {
	ctx := options.Context
	if ctx == nil {
		ctx = context.Background()
	}
	// 已经取消的调用不再起 goroutine：每个源都会立刻失败，没有任何意义。
	if err := ctx.Err(); err != nil {
		return PreparedSources{Error: err}
	}

	// 阶段 A：并发读取各源。每个 goroutine 只写自己下标的元素，聚合留到阶段 B 顺序做。
	outcomes := make([]sourcePrepareOutcome, len(options.Sources))
	var wg sync.WaitGroup
	sem := make(chan struct{}, sourcePrepareConcurrency)
	for index, source := range options.Sources {
		if !SourceEnabled(source) {
			outcomes[index].disabled = true
			continue
		}
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			// 子 goroutine 的 panic 不会被调用方的 recover 接住，不在这里兜住就是整进程闪退：
			// 单个源解析异常只该让这个源失败，其余源照常合并。
			defer func() {
				recovered := recover()
				if recovered == nil {
					return
				}
				outcomes[index].result = SourceProcessResult{
					Status: contracts.SourceStatus{
						ID:         strings.TrimSpace(source.ID),
						StatusText: truncateStatusText(i18n.Textf("读取异常中断 · %v", "Load aborted abnormally · %v", recovered), maxSourceStatusTextRunes),
					},
				}
				outcomes[index].err = errors.New(i18n.Textf("输入源读取异常：%v", "Source load panic: %v", recovered))
			}()
			outcomes[index].result, outcomes[index].err = options.ProcessSource(source)
		})
	}
	// ctx 取消时立即返回，不让用户按「终止」后还等一个源的自然结束
	// （单个源的 HTTP 超时默认 30 秒）。在途 goroutine 会因 ctx 取消自行退出；
	// outcomes 是本函数的局部变量，返回后无人再读，因此不存在数据竞争。
	// 代价是这些 goroutine 要过一会儿才真正结束，期间不再发进度（见调用方的取消判断）。
	finished := make(chan struct{})
	go func() {
		wg.Wait()
		close(finished)
	}()
	select {
	case <-finished:
	case <-ctx.Done():
		return PreparedSources{Error: ctx.Err()}
	}

	// 阶段 B：按输入源顺序合并，语义与逐源串行处理完全相同。
	entries := make([]string, 0)
	attempted, failed := 0, 0
	statuses := make([]contracts.SourceStatus, 0, len(options.Sources))
	warnings := make([]string, 0)
	fatalErrors := make([]string, 0)
	invalidCount := 0
	// 单源内部重复在候选池里被静默丢弃，这里把它带出来，聚合后才能报"过滤"条数。
	duplicateCount := 0
	sourceDomains := make(map[string]string)
	sourcePorts := make(map[string]int)
	mcisCandidates := make(map[string]probecore.MCISCandidate)
	var sourceColoFilters task.SourceColoFilterMap
	if options.Config.SourceColoFilterPhase == probecore.SourceColoFilterPhaseStage2 {
		sourceColoFilters = make(task.SourceColoFilterMap)
	}

	for index, source := range options.Sources {
		if err := ctx.Err(); err != nil {
			return PreparedSources{Error: err, SourceStatuses: statuses}
		}
		name := strings.TrimSpace(SourceName(source))
		if name == "" {
			name = i18n.Textf("输入源 %d", "Source %d", index+1)
		}

		outcome := outcomes[index]
		if outcome.disabled {
			status := contracts.SourceStatus{
				ID:               strings.TrimSpace(source.ID),
				LastFetchedAt:    strings.TrimSpace(source.LastFetchedAt),
				LastFetchedCount: source.LastFetchedCount,
				StatusText:       strings.TrimSpace(source.StatusText),
			}
			if status.StatusText == "" {
				status.StatusText = i18n.Text("已停用，启动任务时不会读取该输入源。", "Disabled; this source will not be loaded when starting a task.")
			}
			statuses = append(statuses, status)
			continue
		}

		attempted++
		result, err := outcome.result, outcome.err
		if err != nil {
			failed++
			if ctx.Err() != nil {
				return PreparedSources{Error: ctx.Err(), SourceStatuses: statuses}
			}
			statuses = append(statuses, result.Status)
			invalidCount += result.InvalidCount
			message := i18n.Textf("输入源 %s 读取失败：%v", "Source %s failed to load: %v", name, err)
			warnings = append(warnings, message)
			if isMissingColoFileError(err) {
				fatalErrors = append(fatalErrors, message)
			}
			warnings = append(warnings, result.Warnings...)
			continue
		}

		warnings = append(warnings, result.Warnings...)
		invalidCount += result.InvalidCount
		duplicateCount += result.DuplicateCount
		// 候选池保留最先出现的候选，端口与域名来源也必须跟着那一条走，否则被过滤掉的
		// 重复条目仍能改写保留下来的候选的测速端口或域名来源。
		for token, domain := range result.SourceDomains {
			if _, exists := sourceDomains[token]; !exists && strings.TrimSpace(domain) != "" {
				sourceDomains[token] = strings.TrimSpace(domain)
			}
		}
		for token, port := range result.SourcePorts {
			if _, exists := sourcePorts[token]; !exists {
				sourcePorts[token] = port
			}
		}
		for _, candidate := range result.MCISCandidates {
			existing, ok := mcisCandidates[candidate.IP]
			if !ok || candidate.TotalMS < existing.TotalMS {
				mcisCandidates[candidate.IP] = candidate
			}
		}
		if len(result.Entries) > 0 {
			entries = append(entries, result.Entries...)
			if sourceColoFilters != nil {
				task.MergeSourceColoFiltersWithResolvedColos(sourceColoFilters, result.Entries, result.ColoFilterColos, result.ColoMode, result.ColoFilterActive)
			}
		}
		statuses = append(statuses, result.Status)
	}
	if err := ctx.Err(); err != nil {
		return PreparedSources{Error: err, SourceStatuses: statuses}
	}
	if attempted > 0 && failed == attempted && len(fatalErrors) == 0 {
		// 输入源跟随系统代理读取，全部失败时给出这条线索，省得只看到若干网络错误。
		warnings = append(warnings, i18n.Text("所有启用的输入源都读取失败：输入源读取跟随系统代理（未配置时回退 HTTP_PROXY/HTTPS_PROXY 等环境变量），请检查网络、系统代理与来源可达性。", "All enabled sources failed to load: source loading follows the system proxy (falling back to HTTP_PROXY/HTTPS_PROXY when unset). Check your network, system proxy, and source reachability."))
	}

	return PreparedSources{
		Entries:           entries,
		Text:              strings.Join(entries, "\n"),
		FatalErrors:       dedupeSourceStrings(fatalErrors),
		InvalidCount:      invalidCount,
		DuplicateCount:    duplicateCount,
		MCISCandidates:    mcisCandidates,
		SourceDomains:     probecore.CloneStringMap(sourceDomains),
		SourcePorts:       probecore.CloneStringIntMap(sourcePorts),
		SourceColoFilters: sourceColoFilters,
		SourceStatuses:    statuses,
		Warnings:          dedupeSourceStrings(warnings),
	}
}

func isMissingColoFileError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, colodict.ErrColoFileNotFound) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "COLO 文件不存在") || strings.Contains(msg, "COLO file does not exist") || strings.Contains(msg, "COLO file not found")
}

const maxSourceStatusTextRunes = 512

func truncateStatusText(value string, maxRunes int) string {
	value = strings.TrimSpace(value)
	if maxRunes <= 0 {
		return value
	}
	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}
	return string(runes[:maxRunes]) + "..."
}

func dedupeSourceStrings(values []string) []string {
	if len(values) <= 1 {
		return values
	}
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
