package probecore

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/colodict"
)

func TestBuildSourceEntriesReturnsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := BuildSourceEntries(SourceBuildOptions{
		Context: ctx,
		Limit:   100,
		Raw:     "10.0.0.0/8",
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("BuildSourceEntries error = %v, want context canceled", err)
	}
}

func TestBuildSourceEntriesExpandsCIDRAndPreservesSourcePorts(t *testing.T) {
	result, err := BuildSourceEntries(SourceBuildOptions{
		Raw:   "8.8.8.8:2053\n1.1.1.0/30",
		Name:  "Test",
		Mode:  "traverse",
		Limit: 3,
	})
	if err != nil {
		t.Fatalf("BuildSourceEntries returned error: %v", err)
	}
	if len(result.Entries) != 3 {
		t.Fatalf("entries = %#v, want 3 limited entries", result.Entries)
	}
	if result.SourcePorts["8.8.8.8"] != 2053 {
		t.Fatalf("source ports = %#v, want 8.8.8.8:2053", result.SourcePorts)
	}
	if strings.Join(result.Warnings, "\n") == "" || !strings.Contains(strings.Join(result.Warnings, "\n"), "达到 IP 上限") {
		t.Fatalf("warnings = %#v, want truncation warning", result.Warnings)
	}
}

func TestBuildSourceEntriesMCISDropsSourcePortsWithWarning(t *testing.T) {
	result, err := BuildSourceEntries(SourceBuildOptions{
		Raw:   "8.8.8.8:2053",
		Name:  "MICS",
		Mode:  "mcis",
		Limit: 10,
		MCISRunner: func(tokens []string, limit int) ([]MCISCandidate, []string, error) {
			return []MCISCandidate{{IP: "8.8.8.8", TotalMS: 10}}, nil, nil
		},
	})
	if err != nil {
		t.Fatalf("BuildSourceEntries returned error: %v", err)
	}
	if len(result.SourcePorts) != 0 {
		t.Fatalf("source ports = %#v, want nil/empty for MICS", result.SourcePorts)
	}
	if !strings.Contains(strings.Join(result.Warnings, "\n"), "暂不继承源端口") {
		t.Fatalf("warnings = %#v, want MICS port fallback warning", result.Warnings)
	}
}

func TestBuildSourceEntriesPureColoPrecheckDoesNotRequireDictionary(t *testing.T) {
	result, err := BuildSourceEntries(SourceBuildOptions{
		Raw:                 "8.8.8.8\n1.1.1.1",
		Name:                "Pure COLO",
		Mode:                "traverse",
		Limit:               10,
		ColoFilter:          "HKG,NRT",
		ColoDictionaryPaths: colodict.Paths{Colo: filepath.Join(t.TempDir(), "missing-cloudflare-colos.csv")},
	})
	if err != nil {
		t.Fatalf("BuildSourceEntries returned error: %v", err)
	}
	if got, want := len(result.Entries), 2; got != want {
		t.Fatalf("entries = %#v, want %d original candidates", result.Entries, want)
	}
	if !strings.Contains(strings.Join(result.Warnings, "\n"), "已保留原始候选") {
		t.Fatalf("warnings = %#v, want dictionary fallback warning", result.Warnings)
	}
}

func TestBuildSourceEntriesCountryPrecheckStillRequiresDictionary(t *testing.T) {
	_, err := BuildSourceEntries(SourceBuildOptions{
		Raw:                 "8.8.8.8",
		Name:                "Country COLO",
		Mode:                "traverse",
		Limit:               10,
		ColoFilter:          "JP",
		ColoDictionaryPaths: colodict.Paths{Colo: filepath.Join(t.TempDir(), "missing-cloudflare-colos.csv")},
	})
	if err == nil || !strings.Contains(err.Error(), "COLO 文件不存在") {
		t.Fatalf("err = %v, want missing COLO dictionary error", err)
	}
}

func TestExpandTraverseTokenSamplesOneIPv6Per64(t *testing.T) {
	entries, truncated := ExpandTraverseToken("2001:db8::/63", 10)
	if truncated {
		t.Fatal("IPv6 /63 unexpectedly truncated")
	}
	if got, want := strings.Join(entries, ","), "2001:db8::,2001:db8:0:1::"; got != want {
		t.Fatalf("entries = %q, want %q", got, want)
	}

	entries, truncated = ExpandTraverseToken("2001:db8::/64", 10)
	if truncated || len(entries) != 1 {
		t.Fatalf("IPv6 /64 entries = %#v truncated=%v, want one", entries, truncated)
	}
}

func TestBuildSourceEntriesNegativeLimitUsesPoolCeiling(t *testing.T) {
	result, err := BuildSourceEntries(SourceBuildOptions{
		Raw:   "1.1.1.1\n2.2.2.2",
		Mode:  "traverse",
		Limit: -1,
	})
	if err != nil {
		t.Fatalf("BuildSourceEntries returned error: %v", err)
	}
	if got, want := strings.Join(result.Entries, ","), "1.1.1.1,2.2.2.2"; got != want {
		t.Fatalf("entries = %q, want %q (negative limit must not empty the pool)", got, want)
	}
}

func TestBuildSourceEntriesClampsLimitAboveConfiguredPoolCeiling(t *testing.T) {
	result, err := BuildSourceEntries(SourceBuildOptions{
		Raw:         "1.1.1.1\n2.2.2.2\n3.3.3.3",
		Mode:        "traverse",
		Limit:       500,
		MaxPoolSize: 2,
	})
	if err != nil {
		t.Fatalf("BuildSourceEntries returned error: %v", err)
	}
	if len(result.Entries) != 2 {
		t.Fatalf("entries = %#v, want 2 entries limited by the configured ceiling", result.Entries)
	}
	if !strings.Contains(strings.Join(result.Warnings, "\n"), "超过池上限 2") {
		t.Fatalf("warnings = %#v, want configured ceiling warning", result.Warnings)
	}
}

func TestBuildSourceEntriesUnlimitedHonorsConfiguredPoolCeiling(t *testing.T) {
	result, err := BuildSourceEntries(SourceBuildOptions{
		Raw:         "1.1.1.1\n2.2.2.2\n3.3.3.3",
		Mode:        "traverse",
		Limit:       -1,
		MaxPoolSize: 2,
	})
	if err != nil {
		t.Fatalf("BuildSourceEntries returned error: %v", err)
	}
	if len(result.Entries) != 2 {
		t.Fatalf("entries = %#v, want 2 entries limited by the configured ceiling", result.Entries)
	}
	if !strings.Contains(strings.Join(result.Warnings, "\n"), "达到 IP 上限 2") {
		t.Fatalf("warnings = %#v, want truncation warning", result.Warnings)
	}
}

func TestBuildSourceEntriesDoesNotWarnWhenPoolFillsExactly(t *testing.T) {
	result, err := BuildSourceEntries(SourceBuildOptions{
		Raw:   "1.1.1.1\n2.2.2.2",
		Mode:  "traverse",
		Limit: 2,
	})
	if err != nil {
		t.Fatalf("BuildSourceEntries returned error: %v", err)
	}
	if len(result.Entries) != 2 {
		t.Fatalf("entries = %#v, want 2 entries", result.Entries)
	}
	if strings.Contains(strings.Join(result.Warnings, "\n"), "达到 IP 上限") {
		t.Fatalf("warnings = %#v, want no truncation warning when nothing was dropped", result.Warnings)
	}
}

func TestBuildSourceEntriesPrefilterParseBudgetIsBounded(t *testing.T) {
	dir := t.TempDir()
	coloPath := filepath.Join(dir, "colo.csv")
	entries, err := colodict.EncodeColoEntries([]colodict.ColoEntry{{Prefix: netip.MustParsePrefix("1.1.1.0/24"), Colo: "HKG"}})
	if err != nil {
		t.Fatalf("EncodeColoEntries() error = %v", err)
	}
	if err := os.WriteFile(coloPath, entries, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	lines := make([]string, 0, 40)
	for index := 0; index < 40; index++ {
		lines = append(lines, fmt.Sprintf("1.1.1.%d", index))
	}
	result, err := BuildSourceEntries(SourceBuildOptions{
		Raw:                 strings.Join(lines, "\n"),
		Name:                "Prefilter",
		Mode:                "traverse",
		Limit:               4,
		MaxPoolSize:         2,
		ColoFilter:          "HKG",
		ColoDictionaryPaths: colodict.Paths{Colo: coloPath},
	})
	if err != nil {
		t.Fatalf("BuildSourceEntries returned error: %v", err)
	}
	if len(result.Entries) != 2 {
		t.Fatalf("entries = %#v, want 2 entries limited by the pool ceiling", result.Entries)
	}
	warnings := strings.Join(result.Warnings, "\n")
	if !strings.Contains(warnings, "COLO 预筛解析达到预算 16 条") {
		t.Fatalf("warnings = %#v, want prefilter parse budget warning", result.Warnings)
	}
	if !strings.Contains(warnings, "达到 IP 上限 2") {
		t.Fatalf("warnings = %#v, want pool truncation warning", result.Warnings)
	}
}

func TestBuildSourceEntriesCountsDuplicateCandidates(t *testing.T) {
	result, err := BuildSourceEntries(SourceBuildOptions{
		Raw:   "1.1.1.1\n1.1.1.1\n2001:db8::1\n2001:db8::2\n2.2.2.2",
		Name:  "Test",
		Mode:  "traverse",
		Limit: 100,
	})
	if err != nil {
		t.Fatalf("BuildSourceEntries returned error: %v", err)
	}
	if len(result.Entries) != 3 {
		t.Fatalf("entries = %#v, want 3 unique candidates", result.Entries)
	}
	// 重复的 IPv4 与同 /64 的 IPv6 都要计入过滤条数，否则上层只能显示"过滤 0 条"。
	if result.DuplicateCount != 2 {
		t.Fatalf("DuplicateCount = %d, want 2", result.DuplicateCount)
	}
}

func TestBuildSourceEntriesPreserveCIDRForPreview(t *testing.T) {
	result, err := BuildSourceEntries(SourceBuildOptions{
		Raw:          "104.16.0.0/16\n2606:4700::/48\n1.1.1.1:443",
		Name:         "Preview",
		Mode:         "mcis",
		Limit:        16,
		PreserveCIDR: true,
	})
	if err != nil {
		t.Fatalf("BuildSourceEntries returned error: %v", err)
	}
	want := []string{"104.16.0.0/16", "2606:4700::/48", "1.1.1.1"}
	if !slices.Equal(result.Entries, want) {
		t.Fatalf("entries = %#v, want %#v (CIDR tokens preserved without expanding hosts)", result.Entries, want)
	}
}

func TestBuildSourceEntriesRejectsEmptyHTMLWebpage(t *testing.T) {
	_, err := BuildSourceEntries(SourceBuildOptions{
		Raw:   `<!DOCTYPE html><html><head><script src="https://cdn.example.com/app.js"></script></head><body><div>Loading</div></body></html>`,
		Name:  "VPS789",
		Mode:  "traverse",
		Limit: 16,
	})
	if err == nil || !strings.Contains(err.Error(), "HTML 网页") {
		t.Fatalf("err = %v, want HTML webpage rejection error", err)
	}
}

type sourceBuildTestResolver func(context.Context, string) ([]net.IPAddr, error)

func (fn sourceBuildTestResolver) LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error) {
	return fn(ctx, host)
}

func TestBuildSourceEntriesPreservesSourceDomainsOnlyForDomains(t *testing.T) {
	resolver := sourceBuildTestResolver(func(_ context.Context, host string) ([]net.IPAddr, error) {
		switch host {
		case "edge.example.com":
			return []net.IPAddr{{IP: net.ParseIP("203.0.113.10")}, {IP: net.ParseIP("203.0.113.11")}}, nil
		default:
			return nil, errors.New("unexpected host " + host)
		}
	})
	result, err := BuildSourceEntries(SourceBuildOptions{
		Raw:      "1.1.1.1\nedge.example.com:8443",
		Name:     "Mixed",
		Mode:     "traverse",
		Limit:    2,
		Resolver: resolver,
	})
	if err != nil {
		t.Fatalf("BuildSourceEntries returned error: %v", err)
	}
	wantDomains := map[string]string{"203.0.113.10": "edge.example.com"}
	if !reflect.DeepEqual(result.SourceDomains, wantDomains) {
		t.Fatalf("SourceDomains = %#v, want %#v", result.SourceDomains, wantDomains)
	}
}
