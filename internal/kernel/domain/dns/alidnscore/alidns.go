// Package alidnscore implements the Alibaba Cloud DNS (Alidns) record upload
// used by the multi-platform DNS push pipeline. Requests are signed with the
// RPC style SignatureVersion 1.0 (HMAC-SHA1) declared by the API.
package alidnscore

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnspush"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpcfg"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpclient"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

var APIBaseURL = "https://alidns.aliyuncs.com/"

const (
	RecordTypeA    = "A"
	RecordTypeAAAA = "AAAA"
	DefaultTTL     = 600

	apiVersion        = "2015-01-09"
	dateLayout        = "2006-01-02T15:04:05Z"
	maxZonePageSize   = 100
	maxRecordPageSize = 500
	signatureMethod   = "HMAC-SHA1"
	signatureVersion  = "1.0"
)

type Config struct {
	AccessKeyID     string
	AccessKeySecret string
	AllowCNAME      bool
	RecordName      string
	RecordType      string
	TTL             int
}

type Zone struct {
	Name string
}

type ClientOptions struct {
	AccessKeyID     string
	AccessKeySecret string
	BaseURL         string
	HTTPClient      *http.Client
	Now             func() time.Time
}

type Client struct {
	accessKeyID     string
	accessKeySecret string
	baseURL         string
	httpClient      *http.Client
	now             func() time.Time
}

type apiError struct {
	Code      string `json:"Code"`
	Message   string `json:"Message"`
	RequestID string `json:"RequestId"`
}

func (e *apiError) Error() string {
	message := strings.TrimSpace(e.Message)
	if message == "" {
		message = i18n.Text("阿里云 DNS API 返回失败", "Aliyun DNS API returned an error")
	}
	if code := strings.TrimSpace(e.Code); code != "" {
		return message + " (" + code + ")"
	}
	return message
}

type domainsResponse struct {
	RequestID  string `json:"RequestId"`
	TotalCount int    `json:"TotalCount"`
	Domains    struct {
		Domain []struct {
			DomainName string `json:"DomainName"`
		} `json:"Domain"`
	} `json:"Domains"`
}

type domainRecordsResponse struct {
	RequestID     string `json:"RequestId"`
	TotalCount    int    `json:"TotalCount"`
	DomainRecords struct {
		Record []apiRecord `json:"Record"`
	} `json:"DomainRecords"`
}

type recordIDResponse struct {
	RequestID string `json:"RequestId"`
	RecordID  string `json:"RecordId"`
}

type apiRecord struct {
	RecordID   string `json:"RecordId"`
	RR         string `json:"RR"`
	Type       string `json:"Type"`
	Value      string `json:"Value"`
	TTL        int    `json:"TTL"`
	DomainName string `json:"DomainName"`
	Line       string `json:"Line"`
	Status     string `json:"Status"`
}

func NewClient(accessKeyID, accessKeySecret string) *Client {
	return NewClientWithOptions(ClientOptions{AccessKeyID: accessKeyID, AccessKeySecret: accessKeySecret})
}

func NewClientWithOptions(options ClientOptions) *Client {
	baseURL := strings.TrimSpace(options.BaseURL)
	if baseURL == "" {
		baseURL = APIBaseURL
	}
	httpClient := options.HTTPClient
	if httpClient == nil {
		httpClient = httpclient.NewClient(httpclient.Options{
			DisableProxy:  true,
			CheckRedirect: httpclient.SameHostRedirect,
			Profile:       httpcfg.Resolve("", "", "", "", false),
			Protocol:      httpclient.ProtocolTCP,
			Timeout:       30 * time.Second,
		})
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	return &Client{
		accessKeyID:     strings.TrimSpace(options.AccessKeyID),
		accessKeySecret: strings.TrimSpace(options.AccessKeySecret),
		baseURL:         strings.TrimRight(baseURL, "/"),
		httpClient:      httpClient,
		now:             now,
	}
}

// ListZones reads every domain in the account.
func (c *Client) ListZones(ctx context.Context) ([]Zone, error) {
	zones := make([]Zone, 0)
	for page := 1; page <= 100; page++ {
		var response domainsResponse
		err := c.do(ctx, "DescribeDomains", map[string]string{
			"PageNumber": strconv.Itoa(page),
			"PageSize":   strconv.Itoa(maxZonePageSize),
		}, &response)
		if err != nil {
			return nil, err
		}
		for _, item := range response.Domains.Domain {
			if name := normalizeDomain(item.DomainName); name != "" {
				zones = append(zones, Zone{Name: name})
			}
		}
		if len(response.Domains.Domain) == 0 || len(zones) >= response.TotalCount {
			break
		}
	}
	return zones, nil
}

// ResolveZone finds the cloud zone that owns fullName.
func (c *Client) ResolveZone(ctx context.Context, fullName string) (Zone, error) {
	fullName = normalizeDomain(fullName)
	if fullName == "" {
		return Zone{}, errors.New(i18n.Text("缺少阿里云 DNS 域名", "Missing Aliyun DNS domain name"))
	}
	zones, err := c.ListZones(ctx)
	if err != nil {
		return Zone{}, err
	}
	names := make([]string, 0, len(zones))
	for _, zone := range zones {
		names = append(names, zone.Name)
	}
	name, ok := dnspush.MatchZone(names, fullName)
	if !ok {
		return Zone{}, errors.New(i18n.Textf("阿里云账号下找不到与 %s 匹配的域名，请先在云解析 DNS 中添加该域名", "No domain matching %s was found in the Aliyun account; add it in Alibaba Cloud DNS first", fullName))
	}
	return Zone{Name: name}, nil
}

func (c *Client) ListRecords(ctx context.Context, zone Zone) ([]dnspush.Record, error) {
	zone.Name = normalizeDomain(zone.Name)
	records := make([]dnspush.Record, 0)
	for page := 1; page <= 100; page++ {
		var response domainRecordsResponse
		err := c.do(ctx, "DescribeDomainRecords", map[string]string{
			"DomainName": zone.Name,
			"PageNumber": strconv.Itoa(page),
			"PageSize":   strconv.Itoa(maxRecordPageSize),
		}, &response)
		if err != nil {
			return nil, err
		}
		for _, item := range response.DomainRecords.Record {
			records = append(records, fromAPIRecord(zone, item))
		}
		if len(response.DomainRecords.Record) == 0 || len(records) >= response.TotalCount {
			break
		}
	}
	return records, nil
}

func (c *Client) CreateRecord(ctx context.Context, zone Zone, record dnspush.Record) (dnspush.Record, error) {
	var response recordIDResponse
	err := c.do(ctx, "AddDomainRecord", map[string]string{
		"DomainName": zone.Name,
		"RR":         relativeName(zone.Name, record.Name),
		"TTL":        strconv.Itoa(normalizedTTL(record.TTL)),
		"Type":       strings.ToUpper(strings.TrimSpace(record.Type)),
		"Value":      strings.TrimSpace(record.Content),
	}, &response)
	if err != nil {
		return dnspush.Record{}, err
	}
	created := record
	created.ID = strings.TrimSpace(response.RecordID)
	created.TTL = normalizedTTL(record.TTL)
	return created, nil
}

func (c *Client) UpdateRecord(ctx context.Context, zone Zone, record dnspush.Record) (dnspush.Record, error) {
	if strings.TrimSpace(record.ID) == "" {
		return dnspush.Record{}, errors.New(i18n.Text("缺少阿里云 DNS 记录 ID", "Missing Aliyun DNS record ID"))
	}
	var response recordIDResponse
	err := c.do(ctx, "UpdateDomainRecord", map[string]string{
		"RecordId": strings.TrimSpace(record.ID),
		"RR":       relativeName(zone.Name, record.Name),
		"TTL":      strconv.Itoa(normalizedTTL(record.TTL)),
		"Type":     strings.ToUpper(strings.TrimSpace(record.Type)),
		"Value":    strings.TrimSpace(record.Content),
	}, &response)
	if err != nil {
		return dnspush.Record{}, err
	}
	updated := record
	updated.TTL = normalizedTTL(record.TTL)
	return updated, nil
}

func (c *Client) DeleteRecord(ctx context.Context, _ Zone, record dnspush.Record) error {
	if strings.TrimSpace(record.ID) == "" {
		return errors.New(i18n.Text("缺少阿里云 DNS 记录 ID", "Missing Aliyun DNS record ID"))
	}
	var response recordIDResponse
	return c.do(ctx, "DeleteDomainRecord", map[string]string{"RecordId": strings.TrimSpace(record.ID)}, &response)
}
