package sources

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/colodict"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/task"
)

func TestMCISEngineConfigScalesBudgetToUniqueCandidateSpace(t *testing.T) {
	cfg := probecore.DefaultProbeConfig()

	if got := BuildMCISEngineConfigForCIDRs(cfg, 20, []string{"198.51.100.10/32", "198.51.100.10/32"}).Budget; got != 1 {
		t.Fatalf("single unique candidate budget = %d, want 1", got)
	}
	if got := BuildMCISEngineConfigForCIDRs(cfg, 20, []string{"198.51.100.0/30"}).Budget; got != 4 {
		t.Fatalf("four candidate budget = %d, want 4", got)
	}
	// limit*3 = 60 is below the /24's 256 candidates, so the budget follows the
	// ratio instead of the fixed 256 floor that predates this change.
	if got := BuildMCISEngineConfigForCIDRs(cfg, 20, []string{"198.51.100.0/24"}).Budget; got != 60 {
		t.Fatalf("/24 budget = %d, want 60 (limit*3)", got)
	}
}

func TestMCISSamplingBudgetHasNoFixedUpperLimit(t *testing.T) {
	if got := mcisSamplingBudget(0, 1, nil); got != 3 {
		t.Fatalf("limit=1 budget = %d, want 3", got)
	}
	if got := mcisSamplingBudget(0, 100, nil); got != 300 {
		t.Fatalf("limit=100 budget = %d, want 300", got)
	}
	if got := mcisSamplingBudget(0, 3000, nil); got != 9000 {
		t.Fatalf("limit=3000 budget = %d, want 9000 without cap", got)
	}
	if got := mcisSamplingBudget(10000, 100, nil); got != 10000 {
		t.Fatalf("manual budget = %d, want 10000", got)
	}
}

func TestMCISSamplingBudgetDeduplicatesOverlappingCIDRs(t *testing.T) {
	// /24 (256) plus its contained /25 (128) still only exposes 256 unique
	// candidates; the ratio budget is 300, so the budget drops to 256.
	if got := mcisSamplingBudget(0, 100, []string{"198.51.100.0/24", "198.51.100.0/25"}); got != 256 {
		t.Fatalf("overlapping budget = %d, want 256 unique", got)
	}
	// duplicate single addresses collapse to one candidate.
	if got := mcisSamplingBudget(0, 100, []string{"198.51.100.10/32", "198.51.100.10/32", "198.51.100.10/32"}); got != 1 {
		t.Fatalf("duplicate single budget = %d, want 1", got)
	}
}

func TestMCISSamplingBudgetHandlesIPv6AndLargeSubnets(t *testing.T) {
	// All addresses in an IPv6 range narrower than /64 collapse to one candidate.
	if got := mcisSamplingBudget(0, 100, []string{"2001:db8::/126"}); got != 1 {
		t.Fatalf("IPv6 /126 budget = %d, want 1 /64 candidate", got)
	}
	// Huge IPv6/IPv4 ranges bail out immediately; the budget stays at the ratio.
	if got := mcisSamplingBudget(0, 100, []string{"2001:db8::/48"}); got != 300 {
		t.Fatalf("IPv6 /48 budget = %d, want 300 (ratio)", got)
	}
	if got := mcisSamplingBudget(0, 100, []string{"10.0.0.0/8"}); got != 300 {
		t.Fatalf("IPv4 /8 budget = %d, want 300 (ratio)", got)
	}
}

func TestBuildMCISEngineConfigKeepsCompatWithoutCIDRs(t *testing.T) {
	cfg := probecore.DefaultProbeConfig()
	got := BuildMCISEngineConfig(cfg, 100)
	if got.Budget != 300 {
		t.Fatalf("compat budget = %d, want 300 (limit*3)", got.Budget)
	}
	if got.TopN != 100 {
		t.Fatalf("compat TopN = %d, want 100", got.TopN)
	}
}
func TestBuildMCISEngineConfigUsesManualOverrides(t *testing.T) {
	cfg := probecore.DefaultProbeConfig()
	cfg.MCISBudget = 10000
	cfg.MCISConcurrency = 777
	got := BuildMCISEngineConfig(cfg, 100)
	if got.Budget != 10000 {
		t.Fatalf("manual budget = %d, want 10000", got.Budget)
	}
	if got.Concurrency != 777 {
		t.Fatalf("manual concurrency = %d, want 777", got.Concurrency)
	}
}

func TestSafeMCISConcurrencyMatchesTCP(t *testing.T) {
	for _, routines := range []int{1, 8, 200, 1000} {
		if got := safeMCISConcurrency(routines); got != routines {
			t.Fatalf("automatic concurrency = %d, want TCP concurrency %d", got, routines)
		}
	}
}

func TestBuildMCISProbeConfigUsesTraceURLAndTLSSetting(t *testing.T) {
	cfg := probecore.DefaultProbeConfig()
	cfg.URL = "https://download.example.com/500m"
	cfg.TraceURL = "https://trace.example.com/cdn-cgi/trace"
	cfg.HostHeader = ""
	cfg.SNI = ""
	cfg.VerifyTLSCertificate = true

	probeCfg, warnings := BuildMCISProbeConfig(cfg)
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v, want none", warnings)
	}
	if probeCfg.InsecureSkipVerify {
		t.Fatal("InsecureSkipVerify = true, want false when certificate verification is enabled")
	}
	if probeCfg.HostHeader != "trace.example.com" || probeCfg.SNI != "trace.example.com" {
		t.Fatalf("HostHeader/SNI = %q/%q, want trace.example.com", probeCfg.HostHeader, probeCfg.SNI)
	}
	if probeCfg.Path != "/cdn-cgi/trace" {
		t.Fatalf("Path = %q, want /cdn-cgi/trace", probeCfg.Path)
	}

	cfg.VerifyTLSCertificate = false
	probeCfg, _ = BuildMCISProbeConfig(cfg)
	if !probeCfg.InsecureSkipVerify {
		t.Fatal("InsecureSkipVerify = false, want true when certificate verification is disabled")
	}
}

func TestBuildMCISProbeConfigTargetPrecedence(t *testing.T) {
	tests := []struct {
		name       string
		traceURL   string
		url        string
		hostHeader string
		sni        string
		wantHost   string
		wantSNI    string
	}{
		{
			name:     "trace URL before download URL",
			traceURL: "https://trace.example.com/cdn-cgi/trace",
			url:      "https://download.example.com/500m",
			wantHost: "trace.example.com",
			wantSNI:  "trace.example.com",
		},
		{
			name:     "download URL fallback",
			url:      "https://download.example.com/500m",
			wantHost: "download.example.com",
			wantSNI:  "download.example.com",
		},
		{
			name:       "explicit host and SNI",
			traceURL:   "https://trace.example.com/cdn-cgi/trace",
			url:        "https://download.example.com/500m",
			hostHeader: "host.example.net",
			sni:        "sni.example.net",
			wantHost:   "host.example.net",
			wantSNI:    "sni.example.net",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := probecore.DefaultProbeConfig()
			cfg.TraceURL = tt.traceURL
			cfg.URL = tt.url
			cfg.HostHeader = tt.hostHeader
			cfg.SNI = tt.sni

			probeCfg, warnings := BuildMCISProbeConfig(cfg)
			if len(warnings) != 0 {
				t.Fatalf("warnings = %v, want none", warnings)
			}
			if probeCfg.HostHeader != tt.wantHost || probeCfg.SNI != tt.wantSNI {
				t.Fatalf("HostHeader/SNI = %q/%q, want %q/%q", probeCfg.HostHeader, probeCfg.SNI, tt.wantHost, tt.wantSNI)
			}
		})
	}
}

func TestBuildMCISEngineConfigMapsColoFilters(t *testing.T) {
	tests := []struct {
		name      string
		raw       string
		mode      string
		wantAllow []string
		wantBlock []string
	}{
		{
			name:      "allow mixed case and separators",
			raw:       "sjc, HkG; nrt sjc",
			mode:      task.ColoFilterModeAllow,
			wantAllow: []string{"SJC", "HKG", "NRT"},
		},
		{
			name:      "deny",
			raw:       "sjc,hkg",
			mode:      task.ColoFilterModeDeny,
			wantBlock: []string{"SJC", "HKG"},
		},
		{
			name: "empty",
			mode: task.ColoFilterModeAllow,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := probecore.DefaultProbeConfig()
			cfg.TraceCFColo = tt.raw
			cfg.TraceCFColoMode = tt.mode

			engineCfg := BuildMCISEngineConfig(cfg, 20)
			if !reflect.DeepEqual(engineCfg.ColoAllow, tt.wantAllow) {
				t.Fatalf("ColoAllow = %v, want %v", engineCfg.ColoAllow, tt.wantAllow)
			}
			if !reflect.DeepEqual(engineCfg.ColoBlock, tt.wantBlock) {
				t.Fatalf("ColoBlock = %v, want %v", engineCfg.ColoBlock, tt.wantBlock)
			}
		})
	}
}

func writeMCISTestColoDictionary(t *testing.T) colodict.Paths {
	t.Helper()
	paths := colodict.DefaultPaths(filepath.Join(t.TempDir(), "colo"))
	if err := os.MkdirAll(filepath.Dir(paths.Colo), 0o700); err != nil {
		t.Fatalf("create colo dir: %v", err)
	}
	raw, err := colodict.EncodeColoEntries([]colodict.ColoEntry{
		{Prefix: netip.MustParsePrefix("104.16.0.0/14"), Colo: "NRT", Country: "JP", City: "Tokyo"},
		{Prefix: netip.MustParsePrefix("104.20.0.0/14"), Colo: "KIX", Country: "JP", City: "Osaka"},
		{Prefix: netip.MustParsePrefix("104.24.0.0/14"), Colo: "LHR", Country: "GB", City: "London"},
		{Prefix: netip.MustParsePrefix("104.28.0.0/14"), Colo: "HKG", Country: "HK", City: "Hong Kong"},
	})
	if err != nil {
		t.Fatalf("EncodeColoEntries returned error: %v", err)
	}
	if err := os.WriteFile(paths.Colo, raw, 0o600); err != nil {
		t.Fatalf("write colo file: %v", err)
	}
	return paths
}

func TestBuildMCISEngineConfigWithColoPathsExpandsCountryCodes(t *testing.T) {
	paths := writeMCISTestColoDictionary(t)
	missing := colodict.DefaultPaths(filepath.Join(t.TempDir(), "missing"))

	t.Run("pure colo codes work without dictionary", func(t *testing.T) {
		cfg := probecore.DefaultProbeConfig()
		cfg.TraceCFColo = "hkg, nrt"
		got, err := BuildMCISEngineConfigWithColoPaths(cfg, 20, missing)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if want := []string{"HKG", "NRT"}; !reflect.DeepEqual(got.ColoAllow, want) {
			t.Fatalf("ColoAllow = %v, want %v", got.ColoAllow, want)
		}
	})

	t.Run("country and mixed codes expand via dictionary", func(t *testing.T) {
		cfg := probecore.DefaultProbeConfig()
		cfg.TraceCFColo = "HKG,jp,uk"
		got, err := BuildMCISEngineConfigWithColoPaths(cfg, 20, paths)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if want := []string{"HKG", "KIX", "LHR", "NRT"}; !reflect.DeepEqual(got.ColoAllow, want) {
			t.Fatalf("ColoAllow = %v, want %v", got.ColoAllow, want)
		}
	})

	t.Run("deny mode expands country codes to ColoBlock", func(t *testing.T) {
		cfg := probecore.DefaultProbeConfig()
		cfg.TraceCFColo = "JP"
		cfg.TraceCFColoMode = task.ColoFilterModeDeny
		got, err := BuildMCISEngineConfigWithColoPaths(cfg, 20, paths)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if want := []string{"KIX", "NRT"}; !reflect.DeepEqual(got.ColoBlock, want) || len(got.ColoAllow) != 0 {
			t.Fatalf("ColoAllow/ColoBlock = %v/%v, want []/%v", got.ColoAllow, got.ColoBlock, want)
		}
	})

	t.Run("country code requires dictionary", func(t *testing.T) {
		cfg := probecore.DefaultProbeConfig()
		cfg.TraceCFColo = "JP"
		_, err := BuildMCISEngineConfigWithColoPaths(cfg, 20, missing)
		if err == nil || !strings.Contains(err.Error(), "COLO 文件不存在") {
			t.Fatalf("err = %v, want missing COLO dictionary error", err)
		}
	})

	t.Run("unmatched token returns error", func(t *testing.T) {
		cfg := probecore.DefaultProbeConfig()
		cfg.TraceCFColo = "HKG,TOOLONG"
		_, err := BuildMCISEngineConfigWithColoPaths(cfg, 20, paths)
		if err == nil || !strings.Contains(err.Error(), "未匹配") {
			t.Fatalf("err = %v, want unmatched token error", err)
		}
	})
}

func TestResolveMCISSourceColoFilters(t *testing.T) {
	paths := writeMCISTestColoDictionary(t)

	tests := []struct {
		name           string
		phase          string
		globalRaw      string
		globalMode     string
		sourceRaw      string
		sourceMode     string
		wantAllow      []string
		wantBlock      []string
		wantImpossible bool
	}{
		{
			name:       "stage2 allow intersection expands country codes",
			phase:      probecore.SourceColoFilterPhaseStage2,
			globalRaw:  "JP,HKG",
			globalMode: task.ColoFilterModeAllow,
			sourceRaw:  "JP",
			sourceMode: task.ColoFilterModeAllow,
			wantAllow:  []string{"KIX", "NRT"},
		},
		{
			name:           "stage2 disjoint allow returns impossible",
			phase:          probecore.SourceColoFilterPhaseStage2,
			globalRaw:      "JP",
			globalMode:     task.ColoFilterModeAllow,
			sourceRaw:      "HKG",
			sourceMode:     task.ColoFilterModeAllow,
			wantImpossible: true,
		},
		{
			name:       "stage2 global allow minus source deny",
			phase:      probecore.SourceColoFilterPhaseStage2,
			globalRaw:  "JP",
			globalMode: task.ColoFilterModeAllow,
			sourceRaw:  "KIX",
			sourceMode: task.ColoFilterModeDeny,
			wantAllow:  []string{"NRT"},
		},
		{
			name:       "stage2 global deny plus source allow",
			phase:      probecore.SourceColoFilterPhaseStage2,
			globalRaw:  "NRT",
			globalMode: task.ColoFilterModeDeny,
			sourceRaw:  "JP",
			sourceMode: task.ColoFilterModeAllow,
			wantAllow:  []string{"KIX"},
		},
		{
			name:       "stage2 deny union",
			phase:      probecore.SourceColoFilterPhaseStage2,
			globalRaw:  "HKG",
			globalMode: task.ColoFilterModeDeny,
			sourceRaw:  "JP",
			sourceMode: task.ColoFilterModeDeny,
			wantBlock:  []string{"HKG", "KIX", "NRT"},
		},
		{
			name:       "precheck phase keeps only global filter for MCIS",
			phase:      probecore.SourceColoFilterPhasePrecheck,
			globalRaw:  "JP",
			globalMode: task.ColoFilterModeAllow,
			sourceRaw:  "HKG",
			sourceMode: task.ColoFilterModeAllow,
			wantAllow:  []string{"KIX", "NRT"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := probecore.DefaultProbeConfig()
			cfg.SourceColoFilterPhase = tt.phase
			cfg.TraceCFColo = tt.globalRaw
			cfg.TraceCFColoMode = tt.globalMode
			source := contracts.Source{Name: "mcis", ColoFilter: tt.sourceRaw, ColoFilterMode: tt.sourceMode}

			allow, block, impossible, err := resolveMCISSourceColoFilters(cfg, source, paths)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if impossible != tt.wantImpossible {
				t.Fatalf("impossible = %v, want %v", impossible, tt.wantImpossible)
			}
			if !reflect.DeepEqual(allow, tt.wantAllow) {
				t.Fatalf("allow = %v, want %v", allow, tt.wantAllow)
			}
			if !reflect.DeepEqual(block, tt.wantBlock) {
				t.Fatalf("block = %v, want %v", block, tt.wantBlock)
			}
		})
	}
}

func TestRunMCISSearchCandidatesContextWithOptionsHandlesDictionaryAndEmptyIntersection(t *testing.T) {
	paths := writeMCISTestColoDictionary(t)
	missing := colodict.DefaultPaths(filepath.Join(t.TempDir(), "missing"))

	cfg := probecore.DefaultProbeConfig()
	cfg.TraceCFColo = "JP"
	_, _, err := RunMCISSearchCandidatesContextWithOptions(context.Background(), []string{"1.1.1.0/24"}, contracts.Source{Name: "cf"}, cfg, 10, MCISSearchOptions{
		ColoDictionaryPaths: missing,
	})
	if err == nil || !strings.Contains(err.Error(), "COLO 文件不存在") {
		t.Fatalf("err = %v, want missing COLO dictionary error", err)
	}

	cfg.SourceColoFilterPhase = probecore.SourceColoFilterPhaseStage2
	candidates, warnings, err := RunMCISSearchCandidatesContextWithOptions(context.Background(), []string{"1.1.1.0/24"}, contracts.Source{
		Name:           "cf",
		ColoFilter:     "HKG",
		ColoFilterMode: task.ColoFilterModeAllow,
	}, cfg, 10, MCISSearchOptions{
		ColoDictionaryPaths: paths,
	})
	if err != nil {
		t.Fatalf("unexpected error for empty intersection: %v", err)
	}
	if len(candidates) != 0 {
		t.Fatalf("candidates = %#v, want empty", candidates)
	}
	if !strings.Contains(strings.Join(warnings, "\n"), "交集为空") {
		t.Fatalf("warnings = %#v, want empty intersection warning", warnings)
	}
}

func TestBuildMCISEngineConfigExpandsMaxTreeNodesForLargeCIDRLists(t *testing.T) {
	cfg := probecore.DefaultProbeConfig()
	cidrs := make([]string, 0, 5000)
	for i := 0; i < 5000; i++ {
		cidrs = append(cidrs, fmt.Sprintf("10.%d.%d.%d/32", (i>>16)&0xff, (i>>8)&0xff, i&0xff))
	}
	mcisCfg := BuildMCISEngineConfigForCIDRs(cfg, 20, cidrs)
	if mcisCfg.MaxTreeNodes < len(cidrs) {
		t.Fatalf("MaxTreeNodes = %d, want >= %d", mcisCfg.MaxTreeNodes, len(cidrs))
	}
	if err := mcisCfg.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestRunMCISSearchCandidatesContextWithOptionsWarnsOnInternalTimeout(t *testing.T) {
	t.Setenv("CFST_HTTP_PROTOCOL", "h1")
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(60 * time.Millisecond)
		_, _ = io.WriteString(w, "colo=SJC\n")
	}))
	t.Cleanup(server.Close)

	cfg := probecore.DefaultProbeConfig()
	cfg.MCISBudget = 10
	cfg.MCISConcurrency = 1
	cfg.PingTimes = 1
	cfg.VerifyTLSCertificate = false
	cfg.Debug = true
	cfg.DebugCaptureEnabled = true
	cfg.DebugCaptureAddress = strings.TrimPrefix(server.URL, "https://")
	cfg.TraceURL = "https://trace.example.com/cdn-cgi/trace"

	_, warnings, err := RunMCISSearchCandidatesContextWithOptions(context.Background(), []string{"198.51.100.0/24"}, contracts.Source{Name: "cf"}, cfg, 10, MCISSearchOptions{
		Timeout: 35 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("unexpected error on internal timeout: %v", err)
	}
	if !strings.Contains(strings.Join(warnings, "\n"), "超时上限") {
		t.Fatalf("warnings = %#v, want timeout warning", warnings)
	}
}
