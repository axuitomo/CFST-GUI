package probecore

import (
	"slices"
	"testing"
)

func TestNormalizePortPolicyDefaultsToFixedGlobal(t *testing.T) {
	if got := NormalizePortPolicy(""); got != PortPolicyFixedGlobal {
		t.Fatalf("NormalizePortPolicy(empty) = %q, want %q", got, PortPolicyFixedGlobal)
	}
	if got := NormalizePortPolicy(PortPolicySourceOverrideGlobal); got != PortPolicySourceOverrideGlobal {
		t.Fatalf("NormalizePortPolicy(explicit source policy) = %q, want %q", got, PortPolicySourceOverrideGlobal)
	}
}

func TestPortSummaryUsesActualPortGroups(t *testing.T) {
	tests := []struct {
		name        string
		entries     []string
		sourcePorts map[string]int
		wantCurrent int
		wantGrouped []int
		wantSource  []int
	}{
		{
			name:        "global only",
			entries:     []string{"1.1.1.1", "8.8.8.8"},
			wantCurrent: 443,
			wantGrouped: []int{443},
			wantSource:  []int{},
		},
		{
			name:        "single source port only",
			entries:     []string{"1.1.1.1"},
			sourcePorts: map[string]int{"1.1.1.1": 2053},
			wantCurrent: 2053,
			wantGrouped: []int{2053},
			wantSource:  []int{2053},
		},
		{
			name:        "single source port plus global fallback",
			entries:     []string{"1.1.1.1", "8.8.8.8"},
			sourcePorts: map[string]int{"1.1.1.1": 2053},
			wantCurrent: 0,
			wantGrouped: []int{443, 2053},
			wantSource:  []int{2053},
		},
		{
			name:        "multiple source ports",
			entries:     []string{"1.1.1.1", "1.1.1.2"},
			sourcePorts: map[string]int{"1.1.1.1": 2053, "1.1.1.2": 8443},
			wantCurrent: 0,
			wantGrouped: []int{2053, 8443},
			wantSource:  []int{2053, 8443},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			summary := PortSummary(tt.entries, tt.sourcePorts, 443, PortPolicySourceOverrideGlobal)
			if got := summary["current_test_port"]; got != tt.wantCurrent {
				t.Fatalf("current_test_port = %#v, want %d", got, tt.wantCurrent)
			}
			if got := summaryIntSlice(summary, "grouped_ports"); !slices.Equal(got, tt.wantGrouped) {
				t.Fatalf("grouped_ports = %#v, want %#v", got, tt.wantGrouped)
			}
			if got := summaryIntSlice(summary, "source_port_values"); !slices.Equal(got, tt.wantSource) {
				t.Fatalf("source_port_values = %#v, want %#v", got, tt.wantSource)
			}
		})
	}
}

func TestPortSummaryFixedGlobalIgnoresSourcePortGrouping(t *testing.T) {
	summary := PortSummary([]string{"1.1.1.1", "1.1.1.2"}, map[string]int{
		"1.1.1.1": 2053,
		"1.1.1.2": 8443,
	}, 443, PortPolicyFixedGlobal)
	if got := summary["current_test_port"]; got != 443 {
		t.Fatalf("current_test_port = %#v, want 443", got)
	}
	if got := summaryIntSlice(summary, "grouped_ports"); !slices.Equal(got, []int{443}) {
		t.Fatalf("grouped_ports = %#v, want [443]", got)
	}
}

func summaryIntSlice(summary map[string]any, key string) []int {
	values, ok := summary[key].([]int)
	if !ok {
		return nil
	}
	return values
}

func TestTaskContextForPortsWithEntriesPreservesUnspecifiedGroupAndWarning(t *testing.T) {
	ctx, warnings := TaskContextForPortsWithEntries(
		[]string{"1.1.1.1", "8.8.8.8"},
		443,
		map[string]int{"1.1.1.1": 2053},
		PortPolicySourceOverrideGlobal,
	)
	if ctx.CurrentTestPort != 0 {
		t.Fatalf("CurrentTestPort = %d, want 0", ctx.CurrentTestPort)
	}
	if !slices.Equal(ctx.GroupedPorts, []int{443, 2053}) {
		t.Fatalf("GroupedPorts = %#v, want [443 2053]", ctx.GroupedPorts)
	}
	if len(warnings) == 0 {
		t.Fatal("expected mixed-port warning")
	}
}
