package probe

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
)

func TestReadProbeResultRowsFromCSVHandlesBOMHeader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "result.csv")
	raw := "\xEF\xBB\xBFIP 地址,已发送,已接收,丢包率,TCP延迟(ms),平均速率(MB/s),最高速率(MB/s),地区码,追踪延迟(ms)\n1.1.1.1,3,3,0.00,12.34,56.78,78.90,HKG,34.56\n"
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	rows, err := ReadProbeResultRowsFromCSV(path)
	if err != nil {
		t.Fatalf("ReadProbeResultRowsFromCSV returned error: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("len(rows) = %d, want 1", len(rows))
	}
	if rows[0].Address != "1.1.1.1" {
		t.Fatalf("Address = %q, want 1.1.1.1", rows[0].Address)
	}
	if rows[0].Colo == nil || *rows[0].Colo != "HKG" {
		t.Fatalf("Colo = %#v, want HKG", rows[0].Colo)
	}
}

func TestReadProbeResultRowsFromCSVParsesSameColumnPort(t *testing.T) {
	path := filepath.Join(t.TempDir(), "result.csv")
	raw := "IP 地址,已发送,已接收,丢包率,TCP延迟(ms),平均速率(MB/s),最高速率(MB/s),地区码,国家/地区,追踪延迟(ms),数据中心\n" +
		"1.1.1.1:443,3,3,0.00,12.34,56.78,78.90,HKG,中国香港,34.56,HKG\n" +
		"[2606:4700::1111]:8443,3,3,0.00,15.00,40.00,50.00,NRT,日本,20.00,NRT\n"
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	rows, err := ReadProbeResultRowsFromCSV(path)
	if err != nil {
		t.Fatalf("ReadProbeResultRowsFromCSV returned error: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("len(rows) = %d, want 2", len(rows))
	}
	if rows[0].Address != "1.1.1.1" || rows[0].TestPort == nil || *rows[0].TestPort != 443 {
		t.Fatalf("row[0] = %#v, want IP=1.1.1.1 TestPort=443", rows[0])
	}
	if rows[1].Address != "2606:4700::1111" || rows[1].TestPort == nil || *rows[1].TestPort != 8443 {
		t.Fatalf("row[1] = %#v, want IP=2606:4700::1111 TestPort=8443", rows[1])
	}
}

func TestQueryProbeResultRowsFromCSVStreamsAndPaginates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "result.csv")
	raw := "IP 地址,平均速率(MB/s)\n1.1.1.1,10\n2.2.2.2,20\n3.3.3.3,30\n"
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}
	page, err := QueryProbeResultRowsFromCSV(path, contracts.TaskResultsRequest{SortBy: "download", Order: "desc", Limit: 1, Offset: 1})
	if err != nil {
		t.Fatalf("QueryProbeResultRowsFromCSV returned error: %v", err)
	}
	if !page.Found || page.SourceKind != "csv" || page.SourceCount != 3 || page.TotalCount != 3 || page.Count != 1 {
		t.Fatalf("page = %#v", page)
	}
	if page.Results[0].Address != "2.2.2.2" {
		t.Fatalf("paged address = %q, want 2.2.2.2", page.Results[0].Address)
	}
}

func TestFilterSortProbeResultRowsFiltersIPVersionAndSorts(t *testing.T) {
	rows := []contracts.ProbeResultRow{
		{Address: "2606:4700:4700::1111", DownloadMbps: probeTestFloatPtr(20), ExportStatus: "exported", StageStatus: "completed"},
		{Address: "1.1.1.1", DownloadMbps: probeTestFloatPtr(10), ExportStatus: "exported", StageStatus: "completed"},
		{Address: "2.2.2.2", DownloadMbps: probeTestFloatPtr(30), ExportStatus: "pending", StageStatus: "completed"},
	}

	filtered := FilterSortProbeResultRows(rows, "download", "desc", "exported", "ipv4")
	if len(filtered) != 1 {
		t.Fatalf("len(filtered) = %d, want 1: %#v", len(filtered), filtered)
	}
	if filtered[0].Address != "1.1.1.1" {
		t.Fatalf("filtered[0].Address = %q, want 1.1.1.1", filtered[0].Address)
	}
}

func TestFilterSortProbeResultRowsTieBreaksDownloadByMaxDownload(t *testing.T) {
	rows := []contracts.ProbeResultRow{
		{Address: "1.1.1.1", DownloadMbps: probeTestFloatPtr(10), MaxDownloadMbps: probeTestFloatPtr(20)},
		{Address: "2.2.2.2", DownloadMbps: probeTestFloatPtr(10), MaxDownloadMbps: probeTestFloatPtr(30)},
	}

	sorted := FilterSortProbeResultRows(rows, "download", "desc", "", "")
	if len(sorted) != 2 || sorted[0].Address != "2.2.2.2" {
		t.Fatalf("sorted = %#v, want 2.2.2.2 first when DownloadMbps ties", sorted)
	}
}

func TestPaginateProbeResultRowsReturnsCopyWindow(t *testing.T) {
	rows := []contracts.ProbeResultRow{
		{Address: "1.1.1.1"},
		{Address: "2.2.2.2"},
		{Address: "3.3.3.3"},
	}

	paged := PaginateProbeResultRows(rows, 1, 1)
	if len(paged) != 1 || paged[0].Address != "2.2.2.2" {
		t.Fatalf("paged = %#v, want only 2.2.2.2", paged)
	}

	paged[0].Address = "changed"
	if rows[1].Address != "2.2.2.2" {
		t.Fatalf("source row changed to %q, want copy window", rows[1].Address)
	}
}

func TestProbeRowsRoundTripPreservesSourceDomain(t *testing.T) {
	rows := ProbeRowsToResultRows([]probecore.ProbeRow{
		{IP: "203.0.113.10", Colo: "TPE", DelayMS: 12.5, DownloadSpeedMB: 42.1, MaxDownloadSpeedMB: 50.0, SourceDomain: "edge.example.com", SourcePort: 8443, TestPort: 443},
		{IP: "1.1.1.1", Colo: "HKG", DelayMS: 10.0, DownloadSpeedMB: 30.0, MaxDownloadSpeedMB: 35.0, TestPort: 443},
	})
	if len(rows) != 2 {
		t.Fatalf("len(rows) = %d, want 2", len(rows))
	}
	if rows[0].SourceDomain == nil || *rows[0].SourceDomain != "edge.example.com" {
		t.Fatalf("rows[0].SourceDomain = %#v, want edge.example.com", rows[0].SourceDomain)
	}
	if rows[1].SourceDomain != nil {
		t.Fatalf("rows[1].SourceDomain = %#v, want nil for literal IP", rows[1].SourceDomain)
	}
	roundTrip := ResultRowsToProbeRows(rows)
	if roundTrip[0].SourceDomain != "edge.example.com" || roundTrip[1].SourceDomain != "" {
		t.Fatalf("roundTrip = %#v, want edge.example.com and empty", roundTrip)
	}
}

func probeTestFloatPtr(value float64) *float64 {
	return &value
}
