// Package dnspodcore implements the DNSPod (Tencent Cloud) record upload used by
// the multi-platform DNS push pipeline. Requests use the Tencent Cloud API 3.0
// signature (TC3-HMAC-SHA256) against dnspod.tencentcloudapi.com.
package dnspodcore

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnspush"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpcfg"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpclient"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

var APIBaseURL = "https://dnspod.tencentcloudapi.com/"

const (
	RecordTypeA    = "A"
	RecordTypeAAAA = "AAAA"
	DefaultTTL     = 600
	DefaultLine    = "默认"

	apiVersion  = "2021-03-23"
	service     = "dnspod"
	algorithm   = "TC3-HMAC-SHA256"
	dateLayout  = "2006-01-02"
	contentTyp  = "application/json; charset=utf-8"
	maxPageSize = 100
)

type Config struct {
	AllowCNAME bool
	RecordName string
	RecordType string
	SecretID   string
	SecretKey  string
	TTL        int
}

type Zone struct {
	Name string
}

type ClientOptions struct {
	SecretID   string
	SecretKey  string
	BaseURL    string
	HTTPClient *http.Client
	Now        func() time.Time
}

type Client struct {
	secretID   string
	secretKey  string
	baseURL    string
	host       string
	httpClient *http.Client
	now        func() time.Time
}

type apiError struct {
	Code      string
	Message   string
	RequestID string
}

func (e *apiError) Error() string {
	message := strings.TrimSpace(e.Message)
	if message == "" {
		message = i18n.Text("DNSPod API 返回失败", "DNSPod API returned an error")
	}
	if code := strings.TrimSpace(e.Code); code != "" {
		return message + " (" + code + ")"
	}
	return message
}

type envelope struct {
	Response json.RawMessage `json:"Response"`
}

type responseFailure struct {
	Error *struct {
		Code    string `json:"Code"`
		Message string `json:"Message"`
	} `json:"Error"`
	RequestID string `json:"RequestId"`
}

type domainListResponse struct {
	DomainCountInfo struct {
		AllTotal int `json:"AllTotal"`
	} `json:"DomainCountInfo"`
	DomainList []struct {
		Domain string `json:"Domain"`
	} `json:"DomainList"`
}

type recordListResponse struct {
	RecordCountInfo struct {
		TotalCount int `json:"TotalCount"`
	} `json:"RecordCountInfo"`
	RecordList []apiRecord `json:"RecordList"`
}

type recordIDResponse struct {
	RecordID int64 `json:"RecordId"`
}

type apiRecord struct {
	RecordID int64  `json:"RecordId"`
	Name     string `json:"Name"`
	Type     string `json:"Type"`
	Value    string `json:"Value"`
	TTL      int    `json:"TTL"`
	Line     string `json:"Line"`
	Status   string `json:"Status"`
}

func NewClient(secretID, secretKey string) *Client {
	return NewClientWithOptions(ClientOptions{SecretID: secretID, SecretKey: secretKey})
}

func NewClientWithOptions(options ClientOptions) *Client {
	baseURL := strings.TrimSpace(options.BaseURL)
	if baseURL == "" {
		baseURL = APIBaseURL
	}
	parsed, err := url.Parse(baseURL)
	host := ""
	if err == nil {
		host = parsed.Host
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
		secretID:   strings.TrimSpace(options.SecretID),
		secretKey:  strings.TrimSpace(options.SecretKey),
		baseURL:    strings.TrimRight(baseURL, "/") + "/",
		host:       host,
		httpClient: httpClient,
		now:        now,
	}
}

// ListZones reads every domain in the account.
func (c *Client) ListZones(ctx context.Context) ([]Zone, error) {
	zones := make([]Zone, 0)
	for offset := 0; offset < 10000; offset += maxPageSize {
		var response domainListResponse
		err := c.call(ctx, "DescribeDomainList", map[string]any{
			"Offset": offset,
			"Limit":  maxPageSize,
		}, &response)
		if err != nil {
			return nil, err
		}
		for _, item := range response.DomainList {
			if name := normalizeDomain(item.Domain); name != "" {
				zones = append(zones, Zone{Name: name})
			}
		}
		if len(response.DomainList) == 0 || len(zones) >= response.DomainCountInfo.AllTotal {
			break
		}
	}
	return zones, nil
}

// ResolveZone finds the DNSPod domain that owns fullName.
func (c *Client) ResolveZone(ctx context.Context, fullName string) (Zone, error) {
	fullName = normalizeDomain(fullName)
	if fullName == "" {
		return Zone{}, errors.New(i18n.Text("缺少 DNSPod 域名", "Missing DNSPod domain name"))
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
		return Zone{}, errors.New(i18n.Textf("DNSPod 账号下找不到与 %s 匹配的域名，请先在 DNSPod 控制台添加该域名", "No domain matching %s was found in the DNSPod account; add it in the DNSPod console first", fullName))
	}
	return Zone{Name: name}, nil
}

func (c *Client) ListRecords(ctx context.Context, zone Zone) ([]dnspush.Record, error) {
	zone.Name = normalizeDomain(zone.Name)
	records := make([]dnspush.Record, 0)
	for offset := 0; offset < 10000; offset += maxPageSize {
		var response recordListResponse
		err := c.call(ctx, "DescribeRecordList", map[string]any{
			"Domain": zone.Name,
			"Limit":  maxPageSize,
			"Offset": offset,
		}, &response)
		if err != nil {
			return nil, err
		}
		for _, item := range response.RecordList {
			records = append(records, fromAPIRecord(zone, item))
		}
		if len(response.RecordList) == 0 || len(records) >= response.RecordCountInfo.TotalCount {
			break
		}
	}
	return records, nil
}

func (c *Client) CreateRecord(ctx context.Context, zone Zone, record dnspush.Record) (dnspush.Record, error) {
	payload := map[string]any{
		"Domain":     zone.Name,
		"RecordLine": DefaultLine,
		"RecordType": strings.ToUpper(strings.TrimSpace(record.Type)),
		"SubDomain":  relativeName(zone.Name, record.Name),
		"TTL":        normalizedTTL(record.TTL),
		"Value":      strings.TrimSpace(record.Content),
	}
	var response recordIDResponse
	if err := c.call(ctx, "CreateRecord", payload, &response); err != nil {
		return dnspush.Record{}, err
	}
	created := record
	created.ID = strconv.FormatInt(response.RecordID, 10)
	created.TTL = normalizedTTL(record.TTL)
	return created, nil
}

func (c *Client) UpdateRecord(ctx context.Context, zone Zone, record dnspush.Record) (dnspush.Record, error) {
	recordID, err := recordIDNumber(record.ID)
	if err != nil {
		return dnspush.Record{}, err
	}
	payload := map[string]any{
		"Domain":     zone.Name,
		"RecordId":   recordID,
		"RecordLine": DefaultLine,
		"RecordType": strings.ToUpper(strings.TrimSpace(record.Type)),
		"SubDomain":  relativeName(zone.Name, record.Name),
		"TTL":        normalizedTTL(record.TTL),
		"Value":      strings.TrimSpace(record.Content),
	}
	var response recordIDResponse
	if err := c.call(ctx, "ModifyRecord", payload, &response); err != nil {
		return dnspush.Record{}, err
	}
	updated := record
	updated.TTL = normalizedTTL(record.TTL)
	return updated, nil
}

func (c *Client) DeleteRecord(ctx context.Context, zone Zone, record dnspush.Record) error {
	recordID, err := recordIDNumber(record.ID)
	if err != nil {
		return err
	}
	return c.call(ctx, "DeleteRecord", map[string]any{
		"Domain":   zone.Name,
		"RecordId": recordID,
	}, nil)
}
