package appcore

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/notify"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
)

func TestPushDNSProvidersWritesAliyunAndDNSPodPlatforms(t *testing.T) {
	var mu sync.Mutex
	aliyunCreated := 0
	aliyunServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		query := r.URL.Query()
		if query.Get("Signature") == "" {
			t.Errorf("aliyun request without signature: %v", query)
		}
		switch query.Get("Action") {
		case "DescribeDomains":
			fmt.Fprint(w, `{"TotalCount":1,"Domains":{"Domain":[{"DomainName":"example.com"}]}}`)
		case "DescribeDomainRecords":
			fmt.Fprint(w, `{"TotalCount":0,"DomainRecords":{"Record":[]}}`)
		case "AddDomainRecord":
			mu.Lock()
			aliyunCreated++
			mu.Unlock()
			fmt.Fprint(w, `{"RecordId":"71"}`)
		default:
			t.Errorf("unexpected aliyun action %q", query.Get("Action"))
		}
	}))
	defer aliyunServer.Close()

	dnspodCreated := 0
	dnspodServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Header.Get("X-TC-Action") {
		case "DescribeDomainList":
			fmt.Fprint(w, `{"Response":{"DomainCountInfo":{"AllTotal":1},"DomainList":[{"Domain":"example.com"}]}}`)
		case "DescribeRecordList":
			fmt.Fprint(w, `{"Response":{"RecordCountInfo":{"TotalCount":0},"RecordList":[]}}`)
		case "CreateRecord":
			mu.Lock()
			dnspodCreated++
			mu.Unlock()
			fmt.Fprint(w, `{"Response":{"RecordId":81}}`)
		default:
			t.Errorf("unexpected dnspod action %q", r.Header.Get("X-TC-Action"))
		}
	}))
	defer dnspodServer.Close()

	service := NewService(ServiceOptions{
		AliyunAPIBaseURL: aliyunServer.URL,
		DNSPodAPIBaseURL: dnspodServer.URL,
		Storage:          StorageLayout{Root: t.TempDir()},
	})
	snapshot := map[string]any{
		"dns_providers": []any{
			map[string]any{"enabled": true, "id": "ali", "label": "阿里云主站", "provider": "aliyun", "api_key": "ak", "api_secret": "secret", "record_name": "api.example.com", "record_type": "A", "ttl": 600, "top_n": 1},
			map[string]any{"enabled": true, "id": "dp", "provider": "dnspod", "api_key": "secret-id", "api_secret": "secret-key", "record_name": "edge.example.com", "record_type": "A", "ttl": 600, "top_n": 1},
		},
	}
	result := service.PushDNSProviders(context.Background(), map[string]any{
		"config":  snapshot,
		"results": []probecore.ProbeRow{{IP: "1.1.1.1", Colo: "LAX", DownloadSpeedMB: 10}},
	})
	if !result.OK || result.Code != "DNS_PUSH_COMPLETED" {
		t.Fatalf("result = %+v, want completed push", result)
	}
	if aliyunCreated != 1 || dnspodCreated != 1 {
		t.Fatalf("created = aliyun %d dnspod %d, want 1 and 1", aliyunCreated, dnspodCreated)
	}
	providers := configItemMaps(mapValue(result.Data)["providers"])
	if len(providers) != 2 {
		t.Fatalf("providers = %#v, want 2 entries", providers)
	}
	for _, provider := range providers {
		if provider["status"] != notify.UploadNotificationStatusCompleted || provider["upload_count"] != 1 {
			t.Fatalf("provider report = %#v", provider)
		}
	}
	if providers[0]["provider"] != DNSProviderAliyun || providers[0]["label"] != "阿里云主站" {
		t.Fatalf("aliyun report = %#v", providers[0])
	}
	if providers[1]["label"] != "DNSPod (edge.example.com)" {
		t.Fatalf("dnspod report label = %v", providers[1]["label"])
	}
}

func TestPushDNSProvidersReportsMissingAliyunCredentials(t *testing.T) {
	service := NewService(ServiceOptions{Storage: StorageLayout{Root: t.TempDir()}})
	snapshot := map[string]any{
		"dns_providers": []any{
			map[string]any{"enabled": true, "id": "ali", "provider": "aliyun", "api_key": "ak", "record_name": "api.example.com", "record_type": "A", "ttl": 600, "top_n": 5},
			map[string]any{"enabled": true, "id": "dp", "provider": "dnspod", "api_key": "id", "api_secret": "key", "record_type": "A", "ttl": 600, "top_n": 5},
		},
	}
	result := service.PushDNSProviders(context.Background(), map[string]any{
		"config":  snapshot,
		"results": []probecore.ProbeRow{{IP: "1.1.1.1", DownloadSpeedMB: 10}},
	})
	if result.OK {
		t.Fatalf("result = %+v, want failure for incomplete providers", result)
	}
	providers := configItemMaps(mapValue(result.Data)["providers"])
	if len(providers) != 2 {
		t.Fatalf("providers = %#v", providers)
	}
	for _, provider := range providers {
		if provider["code"] != "DNS_CONFIG_INVALID" {
			t.Fatalf("provider report = %#v", provider)
		}
	}
}

func TestPushDNSHERoutingTargetsWriteEveryRecordName(t *testing.T) {
	var mu sync.Mutex
	records := make([]map[string]any, 0)
	createdNames := make(map[string]int)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("endpoint") + "." + r.URL.Query().Get("action") {
		case "subdomains.list":
			fmt.Fprint(w, `{"success":true,"subdomains":[{"id":9,"subdomain":"edge","rootdomain":"example.com","full_domain":"edge.example.com"}]}`)
		case "dns_records.list":
			mu.Lock()
			snapshot := append([]map[string]any(nil), records...)
			mu.Unlock()
			payload, _ := json.Marshal(map[string]any{"success": true, "records": snapshot})
			w.Write(payload)
		case "dns_records.create":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode create body: %v", err)
				return
			}
			name := fmt.Sprint(body["name"])
			fullName := "edge.example.com"
			if name != "@" {
				fullName = name + ".edge.example.com"
			}
			mu.Lock()
			createdNames[name]++
			records = append(records, map[string]any{"id": len(records) + 1, "name": fullName, "type": body["type"], "content": body["content"], "ttl": body["ttl"]})
			mu.Unlock()
			fmt.Fprint(w, `{"success":true}`)
		default:
			t.Errorf("unexpected dnshe request %s", r.URL.RawQuery)
		}
	}))
	defer server.Close()

	service := NewService(ServiceOptions{DNSHEAPIBaseURL: server.URL, Storage: StorageLayout{Root: t.TempDir()}})
	snapshot := map[string]any{
		"dns_providers": []any{map[string]any{
			"enabled": true, "id": "he", "provider": "dnshe", "api_key": "key-1", "api_secret": "secret-1",
			"subdomain": "edge", "record_type": "A", "ttl": 600, "top_n": 3,
			"routing_enabled": true,
			"routing_rules": []any{
				map[string]any{"enabled": true, "name": "LAX", "filter_tokens": "LAX", "record_name": "lax.edge.example.com", "record_type": "A", "top_n": 1},
				map[string]any{"enabled": true, "name": "NRT", "filter_tokens": "NRT", "record_name": "nrt.edge.example.com", "record_type": "A", "top_n": 1},
			},
		}},
	}
	result := service.PushDNSProviders(context.Background(), map[string]any{
		"config": snapshot,
		"results": []probecore.ProbeRow{
			{IP: "1.1.1.1", Colo: "LAX", DownloadSpeedMB: 10},
			{IP: "2.2.2.2", Colo: "NRT", DownloadSpeedMB: 10},
			{IP: "3.3.3.3", Colo: "SJC", DownloadSpeedMB: 10},
		},
	})
	if !result.OK || result.Code != "DNS_PUSH_COMPLETED" {
		t.Fatalf("result = %+v, want completed push", result)
	}
	if createdNames["@"] != 3 || createdNames["lax"] != 1 || createdNames["nrt"] != 1 {
		t.Fatalf("created names = %#v, want @=3 lax=1 nrt=1", createdNames)
	}
	providers := configItemMaps(mapValue(result.Data)["providers"])
	if len(providers) != 1 || providers[0]["routing_enabled"] != true || providers[0]["upload_count"] != 5 {
		t.Fatalf("provider report = %#v", providers)
	}
	if len(configItemMaps(providers[0]["targets"])) != 3 {
		t.Fatalf("targets = %#v, want primary + 2 routes", providers[0]["targets"])
	}
}

func TestPushAliyunRoutingWithoutPrimaryRecord(t *testing.T) {
	var mu sync.Mutex
	createdRR := make(map[string]int)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		query := r.URL.Query()
		switch query.Get("Action") {
		case "DescribeDomains":
			fmt.Fprint(w, `{"TotalCount":1,"Domains":{"Domain":[{"DomainName":"example.com"}]}}`)
		case "DescribeDomainRecords":
			fmt.Fprint(w, `{"TotalCount":0,"DomainRecords":{"Record":[]}}`)
		case "AddDomainRecord":
			mu.Lock()
			createdRR[query.Get("RR")]++
			mu.Unlock()
			fmt.Fprint(w, `{"RecordId":"71"}`)
		default:
			t.Errorf("unexpected aliyun action %q", query.Get("Action"))
		}
	}))
	defer server.Close()

	service := NewService(ServiceOptions{AliyunAPIBaseURL: server.URL, Storage: StorageLayout{Root: t.TempDir()}})
	snapshot := map[string]any{
		"dns_providers": []any{map[string]any{
			"enabled": true, "id": "ali", "provider": "aliyun", "api_key": "ak", "api_secret": "secret",
			"record_type": "A", "ttl": 600, "top_n": 1,
			"routing_enabled": true,
			"routing_rules": []any{
				map[string]any{"enabled": true, "name": "LAX", "filter_tokens": "LAX", "record_name": "lax.example.com", "record_type": "A", "top_n": 1},
				map[string]any{"enabled": true, "name": "NRT", "filter_tokens": "NRT", "record_name": "nrt.example.com", "record_type": "A", "top_n": 1},
			},
		}},
	}
	result := service.PushDNSProviders(context.Background(), map[string]any{
		"config": snapshot,
		"results": []probecore.ProbeRow{
			{IP: "1.1.1.1", Colo: "LAX", DownloadSpeedMB: 10},
			{IP: "2.2.2.2", Colo: "NRT", DownloadSpeedMB: 10},
		},
	})
	if !result.OK || result.Code != "DNS_PUSH_COMPLETED" {
		t.Fatalf("result = %+v, want completed push", result)
	}
	if createdRR["lax"] != 1 || createdRR["nrt"] != 1 || len(createdRR) != 2 {
		t.Fatalf("created RR = %#v, want lax=1 nrt=1", createdRR)
	}
	providers := configItemMaps(mapValue(result.Data)["providers"])
	if len(providers) != 1 || providers[0]["routing_enabled"] != true || providers[0]["upload_count"] != 2 {
		t.Fatalf("provider report = %#v", providers)
	}
}

func TestDNSProvidersFromSnapshotNormalizesNewPlatforms(t *testing.T) {
	snapshot := map[string]any{}
	raw := []map[string]any{
		{"provider": "alidns", "api_key": " ak ", "api_secret": " sk ", "record_name": "API.Example.com.", "ttl": 10},
		{"provider": "dndps", "api_key": " id ", "api_secret": " key ", "record_name": "edge.example.com", "ttl": 0},
		{"provider": "tencentcloud", "record_name": "www.example.com"},
		{"provider": "unknown-platform"},
	}
	items := make([]any, 0, len(raw))
	for _, item := range raw {
		items = append(items, item)
	}
	snapshot["dns_providers"] = items
	providers := DNSProvidersFromSnapshot(snapshot)
	if len(providers) != 3 {
		t.Fatalf("providers = %#v, want 3", providers)
	}
	if providers[0].Provider != DNSProviderAliyun || providers[0].APIKey != "ak" || providers[0].TTL != DefaultAliyunTTL {
		t.Fatalf("aliyun provider = %#v", providers[0])
	}
	if providers[1].Provider != DNSProviderDNSPod || providers[1].TTL != DefaultDNSPodTTL {
		t.Fatalf("dnspod provider = %#v", providers[1])
	}
	if providers[2].Provider != DNSProviderDNSPod || providers[2].TTL != DefaultDNSPodTTL {
		t.Fatalf("tencent alias provider = %#v", providers[2])
	}
	if problem := dnsProviderConfigProblem(providers[0]); problem != "" {
		t.Fatalf("aliyun config problem = %q", problem)
	}
	if problem := dnsProviderConfigProblem(providers[2]); problem == "" {
		t.Fatal("dnspod provider without credentials reports no problem")
	}
	encoded, err := json.Marshal(dnspodDNSConfig(providers[2]))
	if err != nil || len(encoded) == 0 {
		t.Fatalf("dnspod config marshal: %v", err)
	}
}

func TestDNSProvidersFromSnapshotAllowCNAMEDefaultsOff(t *testing.T) {
	snapshot := map[string]any{"dns_providers": []any{
		map[string]any{"provider": "cloudflare", "api_token": "token", "record_name": "cf.example.com", "zone_id": "zone"},
		map[string]any{"provider": "dnshe", "api_key": "k", "api_secret": "s", "subdomain": "edge"},
		map[string]any{"provider": "aliyun", "api_key": "ak", "api_secret": "sk", "record_name": "ali.example.com", "allow_cname": true},
		map[string]any{"provider": "dnspod", "api_key": "id", "api_secret": "key", "record_name": "pod.example.com", "allowCNAME": true},
	}}
	providers := DNSProvidersFromSnapshot(snapshot)
	if len(providers) != 4 {
		t.Fatalf("providers = %#v, want 4", providers)
	}
	want := []bool{false, false, true, true}
	for index, provider := range providers {
		if provider.AllowCNAME != want[index] {
			t.Fatalf("provider %d (%s) allow_cname = %v, want %v", index, provider.Provider, provider.AllowCNAME, want[index])
		}
	}
	if providers[0].AllowCNAME != false {
		t.Fatal("cloudflare allow_cname should default to false")
	}

	legacy := DNSProvidersFromSnapshot(map[string]any{"cloudflare": map[string]any{
		"api_token":   "token",
		"allow_cname": true,
		"record_name": "cf.example.com",
		"zone_id":     "zone",
	}})
	if len(legacy) != 1 || !legacy[0].AllowCNAME {
		t.Fatalf("legacy cloudflare provider = %#v, want allow_cname=true", legacy)
	}
}

func TestDNSProviderSnapshotClonesUploadMapConcurrently(t *testing.T) {
	originalUploadCF := map[string]any{"top_n": 99}
	snapshot := map[string]any{
		"upload": map[string]any{
			"cloudflare": originalUploadCF,
			"marker":     "keep",
		},
	}
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			cloned := dnsProviderSnapshot(snapshot, DNSProviderConfig{
				ID:     fmt.Sprintf("p-%d", idx),
				TopN:   idx + 1,
				ZoneID: "z",
			})
			upload := mapValue(cloned["upload"])
			uploadCF := mapValue(upload["cloudflare"])
			if uploadCF["top_n"] != idx+1 {
				t.Errorf("provider %d top_n = %#v, want %d", idx, uploadCF["top_n"], idx+1)
			}
		}(i)
	}
	wg.Wait()
	if got := mapValue(mapValue(snapshot["upload"])["cloudflare"])["top_n"]; got != 99 {
		t.Fatalf("caller snapshot upload.cloudflare.top_n mutated to %#v, want 99", got)
	}
}
