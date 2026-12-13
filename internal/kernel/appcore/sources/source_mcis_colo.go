package sources

import (
	"slices"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/colodict"
	mcisengine "github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/mcis/engine"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/task"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func applyMCISColoFilter(mcisCfg *mcisengine.Config, mode string, colos []string) {
	if task.NormalizeColoFilterMode(mode) == task.ColoFilterModeDeny {
		mcisCfg.ColoBlock = colos
		mcisCfg.ColoAllow = nil
		return
	}
	mcisCfg.ColoAllow = colos
	mcisCfg.ColoBlock = nil
}

func buildMCISEngineConfigForSource(cfg probecore.ProbeConfig, source contracts.Source, limit int, cidrs []string, coloPaths colodict.Paths) (mcisengine.Config, bool, error) {
	mcisCfg := buildMCISEngineConfigBase(cfg, limit, cidrs)
	allow, block, impossible, err := resolveMCISSourceColoFilters(cfg, source, coloPaths)
	if err != nil || impossible {
		return mcisengine.Config{}, impossible, err
	}
	mcisCfg.ColoAllow = allow
	mcisCfg.ColoBlock = block
	return mcisCfg, false, nil
}

// resolveMCISSourceColoFilters 解析全局 TraceCFColo 以及（在 stage2 模式下）输入源级 ColoFilter，
// 展开国家码并合并为单一的 allow 或 block 列表。
func resolveMCISSourceColoFilters(cfg probecore.ProbeConfig, source contracts.Source, coloPaths colodict.Paths) (allow []string, block []string, impossible bool, err error) {
	globalColos, err := colodict.ResolveConfiguredColos(coloPaths, cfg.TraceCFColo, i18n.Text("MICS抽样全局 COLO 筛选", "MICS global COLO filter"))
	if err != nil {
		return nil, nil, false, err
	}
	globalActive := len(globalColos) > 0
	globalMode := task.NormalizeColoFilterMode(cfg.TraceCFColoMode)

	var sourceColos []string
	sourceActive := false
	sourceMode := task.NormalizeColoFilterMode(source.ColoFilterMode)
	if cfg.SourceColoFilterPhase == probecore.SourceColoFilterPhaseStage2 && strings.TrimSpace(source.ColoFilter) != "" {
		sourceColos, err = colodict.ResolveConfiguredColos(coloPaths, source.ColoFilter, i18n.Textf("输入源 %s 的 COLO 筛选", "COLO filter for source %s", SourceName(source)))
		if err != nil {
			return nil, nil, false, err
		}
		sourceActive = len(sourceColos) > 0
	}

	if !globalActive && !sourceActive {
		return nil, nil, false, nil
	}
	if !sourceActive {
		if globalMode == task.ColoFilterModeDeny {
			return nil, globalColos, false, nil
		}
		return globalColos, nil, false, nil
	}
	if !globalActive {
		if sourceMode == task.ColoFilterModeDeny {
			return nil, sourceColos, false, nil
		}
		return sourceColos, nil, false, nil
	}

	switch {
	case globalMode == task.ColoFilterModeAllow && sourceMode == task.ColoFilterModeAllow:
		merged := intersectStrings(globalColos, sourceColos)
		if len(merged) == 0 {
			return nil, nil, true, nil
		}
		return merged, nil, false, nil
	case globalMode == task.ColoFilterModeAllow && sourceMode == task.ColoFilterModeDeny:
		merged := subtractStrings(globalColos, sourceColos)
		if len(merged) == 0 {
			return nil, nil, true, nil
		}
		return merged, nil, false, nil
	case globalMode == task.ColoFilterModeDeny && sourceMode == task.ColoFilterModeAllow:
		merged := subtractStrings(sourceColos, globalColos)
		if len(merged) == 0 {
			return nil, nil, true, nil
		}
		return merged, nil, false, nil
	default:
		return nil, unionStrings(globalColos, sourceColos), false, nil
	}
}

func intersectStrings(left, right []string) []string {
	rightSet := make(map[string]struct{}, len(right))
	for _, item := range right {
		rightSet[item] = struct{}{}
	}
	result := make([]string, 0, minInt(len(left), len(right)))
	for _, item := range left {
		if _, ok := rightSet[item]; ok {
			result = append(result, item)
		}
	}
	return result
}

func subtractStrings(base, excluded []string) []string {
	excludedSet := make(map[string]struct{}, len(excluded))
	for _, item := range excluded {
		excludedSet[item] = struct{}{}
	}
	result := make([]string, 0, len(base))
	for _, item := range base {
		if _, ok := excludedSet[item]; !ok {
			result = append(result, item)
		}
	}
	return result
}

func unionStrings(left, right []string) []string {
	seen := make(map[string]struct{}, len(left)+len(right))
	result := make([]string, 0, len(left)+len(right))
	for _, item := range left {
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		result = append(result, item)
	}
	for _, item := range right {
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		result = append(result, item)
	}
	slices.Sort(result)
	return result
}
