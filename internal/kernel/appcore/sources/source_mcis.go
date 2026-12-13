package sources

import (
	"context"
	"errors"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/colodict"
	mcisengine "github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/mcis/engine"
	mcisprobe "github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/mcis/probe"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/task"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpcfg"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func RunMCISSearch(tokens []string, source contracts.Source, cfg probecore.ProbeConfig, limit int) ([]string, []string, error) {
	candidates, warnings, err := RunMCISSearchCandidates(tokens, source, cfg, limit)
	return mcisCandidateIPs(candidates), warnings, err
}

func RunMCISSearchContext(ctx context.Context, tokens []string, source contracts.Source, cfg probecore.ProbeConfig, limit int) ([]string, []string, error) {
	candidates, warnings, err := RunMCISSearchCandidatesContext(ctx, tokens, source, cfg, limit)
	return mcisCandidateIPs(candidates), warnings, err
}

func RunMCISSearchContextWithProgress(ctx context.Context, tokens []string, source contracts.Source, cfg probecore.ProbeConfig, limit int, onProgress func(mcisengine.Progress)) ([]string, []string, error) {
	candidates, warnings, err := RunMCISSearchCandidatesContextWithProgress(ctx, tokens, source, cfg, limit, onProgress)
	return mcisCandidateIPs(candidates), warnings, err
}

func RunMCISSearchCandidates(tokens []string, source contracts.Source, cfg probecore.ProbeConfig, limit int) ([]probecore.MCISCandidate, []string, error) {
	return RunMCISSearchCandidatesContext(context.Background(), tokens, source, cfg, limit)
}

func RunMCISSearchCandidatesContext(ctx context.Context, tokens []string, source contracts.Source, cfg probecore.ProbeConfig, limit int) ([]probecore.MCISCandidate, []string, error) {
	return RunMCISSearchCandidatesContextWithProgress(ctx, tokens, source, cfg, limit, nil)
}

// MCISSearchOptions 控制 MICS 抽样执行时的附加配置与进度回调。
type MCISSearchOptions struct {
	ColoDictionaryPaths colodict.Paths
	OnProgress          func(mcisengine.Progress)
	WaitPaused          func()
	Timeout             time.Duration
}

func RunMCISSearchCandidatesContextWithProgress(ctx context.Context, tokens []string, source contracts.Source, cfg probecore.ProbeConfig, limit int, onProgress func(mcisengine.Progress)) ([]probecore.MCISCandidate, []string, error) {
	return RunMCISSearchCandidatesContextWithOptions(ctx, tokens, source, cfg, limit, MCISSearchOptions{
		OnProgress: onProgress,
	})
}

func RunMCISSearchCandidatesContextWithOptions(ctx context.Context, tokens []string, source contracts.Source, cfg probecore.ProbeConfig, limit int, options MCISSearchOptions) ([]probecore.MCISCandidate, []string, error) {
	if limit <= 0 {
		return nil, nil, nil
	}
	cidrs := normalizeMCISTokens(tokens)
	if len(cidrs) == 0 {
		return nil, nil, errors.New(i18n.Text("MICS抽样没有可用的 CIDR/IP 输入", "No valid CIDR/IP input available for MICS sampling"))
	}

	mcisCfg, impossible, err := buildMCISEngineConfigForSource(cfg, source, limit, cidrs, options.ColoDictionaryPaths)
	if err != nil {
		return nil, nil, err
	}
	if impossible {
		return nil, []string{i18n.Textf("输入源 %s 的 MICS抽样 COLO 筛选条件交集为空，未抽取候选。", "Source %s has an empty MICS sampling COLO filter intersection; no candidates sampled.", SourceName(source))}, nil
	}
	mcisCfg.OnProgress = options.OnProgress
	mcisCfg.WaitPaused = options.WaitPaused
	probeCfg, warnings := BuildMCISProbeConfig(cfg)
	engine := mcisengine.New(mcisCfg, probeCfg)

	if ctx == nil {
		ctx = context.Background()
	}
	parentCtx := ctx
	timeout := options.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(parentCtx, timeout)
	defer cancel()

	response, err := engine.Run(ctx, mcisengine.Request{
		CIDRs: cidrs,
		Probe: probeCfg,
	})
	if err != nil {
		return nil, warnings, err
	}
	if parentErr := parentCtx.Err(); parentErr != nil {
		return nil, warnings, parentErr
	}
	if response.TimedOut {
		warnings = append(warnings, i18n.Textf("输入源 %s 的 MICS抽样达到超时上限，已提前结束并保留已完成结果（%d/%d）。", "Source %s MICS sampling reached the timeout limit and stopped early, keeping completed results (%d/%d).", SourceName(source), response.Completed, response.Budget))
	}

	candidates := make([]probecore.MCISCandidate, 0, minInt(limit, len(response.Top)))
	for _, item := range response.Top {
		colo := ""
		if item.Trace != nil {
			colo = item.Trace["colo"]
		}
		candidates = append(candidates, probecore.MCISCandidate{
			IP: item.IP.String(), Prefix: item.Prefix.String(), Colo: colo,
			ConnectMS: item.ConnectMS, TLSMS: item.TLSMS, TTFBMS: item.TTFBMS, TotalMS: item.TotalMS,
			ProbeRounds: item.ProbeRounds, PrefixSamples: item.PrefixSamples, PrefixOK: item.PrefixOK, PrefixFail: item.PrefixFail,
		})
		if len(candidates) >= limit {
			break
		}
	}

	warnings = append(warnings, i18n.Textf("输入源 %s 的 MICS抽样结果将复用已有延迟与 COLO，跳过重复 TCP 测速。", "Source %s MICS sampling results will reuse existing latency and COLO, skipping duplicate TCP probing.", SourceName(source)))
	return candidates, probecore.DedupeStrings(warnings), nil
}

func BuildMCISEngineConfig(cfg probecore.ProbeConfig, limit int) mcisengine.Config {
	return BuildMCISEngineConfigForCIDRs(cfg, limit, nil)
}

func BuildMCISEngineConfigWithColoPaths(cfg probecore.ProbeConfig, limit int, coloPaths colodict.Paths) (mcisengine.Config, error) {
	return BuildMCISEngineConfigForCIDRsWithColoPaths(cfg, limit, nil, coloPaths)
}

func BuildMCISEngineConfigForCIDRs(cfg probecore.ProbeConfig, limit int, cidrs []string) mcisengine.Config {
	mcisCfg := buildMCISEngineConfigBase(cfg, limit, cidrs)
	applyMCISColoFilter(&mcisCfg, cfg.TraceCFColoMode, task.ParseColoAllowList(cfg.TraceCFColo))
	return mcisCfg
}

func BuildMCISEngineConfigForCIDRsWithColoPaths(cfg probecore.ProbeConfig, limit int, cidrs []string, coloPaths colodict.Paths) (mcisengine.Config, error) {
	mcisCfg := buildMCISEngineConfigBase(cfg, limit, cidrs)
	colos, err := colodict.ResolveConfiguredColos(coloPaths, cfg.TraceCFColo, i18n.Text("MICS抽样全局 COLO 筛选", "MICS global COLO filter"))
	if err != nil {
		return mcisengine.Config{}, err
	}
	applyMCISColoFilter(&mcisCfg, cfg.TraceCFColoMode, colos)
	return mcisCfg, nil
}

func buildMCISEngineConfigBase(cfg probecore.ProbeConfig, limit int, cidrs []string) mcisengine.Config {
	mcisCfg := mcisengine.DefaultConfig()
	mcisCfg.TopN = limit
	mcisCfg.Budget = mcisSamplingBudget(cfg.MCISBudget, limit, cidrs)
	mcisCfg.Concurrency = cfg.MCISConcurrency
	if mcisCfg.Concurrency <= 0 {
		mcisCfg.Concurrency = safeMCISConcurrency(cfg.Routines)
	}
	mcisCfg.Heads = clampInt(maxInt(limit/256, 4), 4, 8)
	mcisCfg.Beam = clampInt(maxInt(limit/64, 24), 24, 48)
	if len(cidrs) >= mcisCfg.MaxTreeNodes {
		mcisCfg.MaxTreeNodes = len(cidrs) + 1024
	}
	mcisCfg.Verbose = false
	return mcisCfg
}

// mcisSamplingBudget returns the configured budget or the automatic limit*3 budget.
// A positive manual override is still reduced when the input contains fewer unique candidates.
func mcisSamplingBudget(override, limit int, cidrs []string) int {
	base := override
	if base <= 0 {
		base = limit
		maxInt := int(^uint(0) >> 1)
		if base > maxInt/3 {
			base = maxInt
		} else {
			base *= 3
		}
	}
	if base <= 0 {
		return 0
	}
	capacity := uniqueMCISCandidateCapacity(cidrs, base)
	if capacity > 0 && capacity < base {
		return capacity
	}
	return base
}

// uniqueMCISCandidateCapacity counts the number of deduplicated candidate
// addresses across all input CIDR/IP tokens, stopping as soon as stopAt
// unique addresses are found. Duplicate IPs and overlapping CIDRs are
// counted once. Huge ranges (whose address count alone exceeds stopAt or
// whose host bits overflow the shift) bail out immediately because they already
// contain at least the requested budget.
func uniqueMCISCandidateCapacity(cidrs []string, stopAt int) int {
	if len(cidrs) == 0 || stopAt <= 0 {
		return 0
	}
	initialCapacity := stopAt
	if initialCapacity > 4096 {
		initialCapacity = 4096
	}
	seen := make(map[netip.Prefix]struct{}, initialCapacity)
	for _, token := range cidrs {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(token))
		if err != nil {
			continue
		}
		prefix = prefix.Masked()
		bits := 32 - prefix.Bits()
		if prefix.Addr().Is6() {
			bits = 64 - minInt(prefix.Bits(), 64)
		}
		if bits >= 63 || (bits >= 0 && (uint64(1)<<uint(bits)) > uint64(stopAt)) {
			return stopAt
		}
		count := 1 << uint(bits)
		addr := prefix.Addr()
		for offset := 0; offset < count; offset++ {
			seen[mcisNetworkKey(addr)] = struct{}{}
			if len(seen) >= stopAt {
				return len(seen)
			}
			addr = nextMCISNetwork(addr)
		}
	}
	return len(seen)
}

func mcisNetworkKey(addr netip.Addr) netip.Prefix {
	bits := 32
	if addr.Is6() {
		bits = 64
	}
	return netip.PrefixFrom(addr, bits).Masked()
}

func nextMCISNetwork(addr netip.Addr) netip.Addr {
	if addr.Is4() {
		return addr.Next()
	}
	value := addr.As16()
	for i := 7; i >= 0; i-- {
		value[i]++
		if value[i] != 0 {
			break
		}
	}
	return netip.AddrFrom16(value)
}

// safeMCISConcurrency follows the TCP concurrency in automatic mode.
func safeMCISConcurrency(routines int) int {
	return maxInt(routines, 1)
}

func BuildMCISProbeConfig(cfg probecore.ProbeConfig) (mcisprobe.Config, []string) {
	probeCfg := mcisprobe.Config{
		Path:               "/cdn-cgi/trace",
		Rounds:             maxInt(cfg.PingTimes+1, 4),
		SkipFirst:          1,
		Timeout:            time.Duration(clampInt(cfg.MaxDelayMS, 1000, 3000)) * time.Millisecond,
		UserAgent:          strings.TrimSpace(cfg.UserAgent),
		InsecureSkipVerify: !cfg.VerifyTLSCertificate,
	}
	warnings := make([]string, 0, 1)
	if captureAddress := EffectiveDebugCaptureAddress(cfg); captureAddress != "" {
		probeCfg.DialAddress = captureAddress
	}

	targetURL := strings.TrimSpace(cfg.TraceURL)
	if targetURL == "" {
		targetURL = strings.TrimSpace(cfg.URL)
	}
	if targetURL == "" {
		defaults := probecore.DefaultProbeConfig()
		targetURL = strings.TrimSpace(defaults.TraceURL)
		if targetURL == "" {
			targetURL = strings.TrimSpace(defaults.URL)
		}
	}

	if parsed, err := url.Parse(targetURL); err == nil {
		host := strings.TrimSpace(parsed.Hostname())
		// 自定义 Host/SNI 只看字段是否非空；留空即按 URL 自己的域名探测。
		hostHeader, sni := "", ""
		if probecore.HasCustomRequestAuthority(cfg) {
			hostHeader = strings.TrimSpace(cfg.HostHeader)
			sni = strings.TrimSpace(cfg.SNI)
		}
		if hostHeader != "" {
			probeCfg.HostHeader = hostHeader
		} else if host != "" {
			probeCfg.HostHeader = host
		}
		if sni != "" {
			probeCfg.SNI = sni
		} else if probeCfg.HostHeader != "" {
			probeCfg.SNI = probeCfg.HostHeader
		}
		if path := strings.TrimSpace(parsed.EscapedPath()); path == "/cdn-cgi/trace" {
			probeCfg.Path = path
		}
	}

	if probeCfg.SNI == "" {
		probeCfg.SNI = "cf.xiu2.xyz"
		probeCfg.HostHeader = probeCfg.SNI
		warnings = append(warnings, i18n.Text("MICS抽样未能从测速 URL 解析 Host，已回退到默认 Host。", "MICS sampling could not parse Host from the speedtest URL; fell back to default Host."))
	}

	return probeCfg, warnings
}

func mcisCandidateIPs(candidates []probecore.MCISCandidate) []string {
	if candidates == nil {
		return nil
	}
	ips := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		if ip := strings.TrimSpace(candidate.IP); ip != "" {
			ips = append(ips, ip)
		}
	}
	return ips
}

func normalizeMCISTokens(tokens []string) []string {
	cidrs := make([]string, 0, len(tokens))
	for _, token := range tokens {
		if strings.Contains(token, "/") {
			cidrs = append(cidrs, token)
			continue
		}
		addr, err := netip.ParseAddr(token)
		if err != nil {
			continue
		}
		if addr.Is4() {
			cidrs = append(cidrs, addr.String()+"/32")
		} else {
			cidrs = append(cidrs, addr.String()+"/128")
		}
	}
	return cidrs
}

func EffectiveDebugCaptureAddress(cfg probecore.ProbeConfig) string {
	if !cfg.Debug || !cfg.DebugCaptureEnabled || strings.TrimSpace(cfg.DebugCaptureAddress) == "" {
		return ""
	}
	return httpcfg.Resolve("", "", "", cfg.DebugCaptureAddress, true).CaptureAddress
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}

func maxInt(left, right int) int {
	if left > right {
		return left
	}
	return right
}

func clampInt(value, minValue, maxValue int) int {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}
