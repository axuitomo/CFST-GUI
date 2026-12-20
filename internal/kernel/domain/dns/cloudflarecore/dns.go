package cloudflarecore

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	configvalue "github.com/axuitomo/CFST-GUI/internal/kernel/domain/config"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnspush"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpcfg"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpclient"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

var APIBaseURL = "https://api.cloudflare.com/client/v4"

const (
	RecordTypeA     = "A"
	RecordTypeAAAA  = "AAAA"
	RecordTypeCNAME = "CNAME"
	DefaultTTL      = 300

	OperationList   = "list"
	OperationCreate = "create"
	OperationUpdate = "update"
	OperationDelete = "delete"
)

type Config struct {
	AllowCNAME bool
	APIToken   string
	Comment    string
	Proxied    bool
	RecordName string
	RecordType string
	TTL        int
	ZoneID     string
}

type Record struct {
	Comment    string `json:"comment"`
	Content    string `json:"content"`
	CreatedOn  string `json:"created_on,omitempty"`
	ID         string `json:"id"`
	ModifiedOn string `json:"modified_on,omitempty"`
	Name       string `json:"name"`
	Proxied    bool   `json:"proxied"`
	TTL        int    `json:"ttl"`
	Type       string `json:"type"`
	ZoneName   string `json:"zone_name,omitempty"`
}

type PushSummary = dnspush.Summary

type PushIPGroups = dnspush.IPGroups

type ListOptions struct {
	Name string
	Type string
}

type PushResult struct {
	HasInputIPs    bool
	IgnoredEntries []string
	RecordsAfter   []Record
	Summary        PushSummary
	Warnings       []string
}

type Client struct {
	baseURL    string
	httpClient *http.Client
	token      string
}

type ClientOptions struct {
	BaseURL    string
	HTTPClient *http.Client
	Token      string
}

type OperationError = dnspush.OperationError

type listResponse struct {
	Success    bool       `json:"success"`
	Errors     []apiError `json:"errors"`
	Messages   []apiError `json:"messages"`
	Result     []Record   `json:"result"`
	ResultInfo struct {
		Page       int `json:"page"`
		TotalPages int `json:"total_pages"`
	} `json:"result_info"`
}

type recordResponse struct {
	Success  bool       `json:"success"`
	Errors   []apiError `json:"errors"`
	Messages []apiError `json:"messages"`
	Result   Record     `json:"result"`
}

type apiError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func ParseConfigFromPayload(payload map[string]any) (Config, []string, error) {
	return parseConfigFromPayload(payload, true)
}

func ParseListConfigFromPayload(payload map[string]any) (Config, []string, error) {
	return parseConfigFromPayload(payload, false)
}

func parseConfigFromPayload(payload map[string]any, requireRecordName bool) (Config, []string, error) {
	config := configvalue.Map(payload["config"])
	if len(config) == 0 {
		config = configvalue.Map(payload["config_snapshot"])
	}
	if len(config) == 0 {
		config = payload
	}
	cloudflare := configvalue.Map(config["cloudflare"])
	if len(cloudflare) == 0 {
		cloudflare = config
	}

	cfg := Config{
		AllowCNAME: configvalue.Bool(configvalue.FirstNonNil(cloudflare["allow_cname"], cloudflare["allowCNAME"], cloudflare["allow_modify_cname"], cloudflare["allowModifyCNAME"]), false),
		APIToken:   strings.TrimSpace(configvalue.String(configvalue.FirstNonNil(cloudflare["api_token"], cloudflare["apiToken"]), "")),
		Comment:    strings.TrimSpace(configvalue.String(cloudflare["comment"], "")),
		Proxied:    configvalue.Bool(cloudflare["proxied"], false),
		RecordName: strings.TrimSpace(configvalue.String(configvalue.FirstNonNil(cloudflare["record_name"], cloudflare["recordName"]), "")),
		RecordType: strings.ToUpper(strings.TrimSpace(configvalue.String(configvalue.FirstNonNil(cloudflare["record_type"], cloudflare["recordType"]), RecordTypeA))),
		TTL:        DefaultTTL,
		ZoneID:     strings.TrimSpace(configvalue.String(configvalue.FirstNonNil(cloudflare["zone_id"], cloudflare["zoneId"]), "")),
	}

	warnings := make([]string, 0)
	if cfg.RecordType != RecordTypeAAAA {
		cfg.RecordType = RecordTypeA
	}
	if rawTTL := cloudflare["ttl"]; rawTTL != nil {
		cfg.TTL = configvalue.Int(rawTTL, 0)
		if !IsAllowedTTL(cfg.TTL) {
			cfg.TTL = DefaultTTL
			warnings = append(warnings, i18n.Text("Cloudflare TTL 仅支持 60、300、600 秒，已改为 300 秒。", "Cloudflare TTL only supports 60, 300, or 600 seconds; reset to 300 seconds."))
		}
	}

	if cfg.APIToken == "" || IsMaskedSecret(cfg.APIToken) {
		return cfg, warnings, errors.New(i18n.Text("缺少完整 Cloudflare API Token", "Missing full Cloudflare API Token"))
	}
	if cfg.ZoneID == "" {
		return cfg, warnings, errors.New(i18n.Text("缺少 Cloudflare Zone ID", "Missing Cloudflare Zone ID"))
	}
	if requireRecordName && cfg.RecordName == "" {
		return cfg, warnings, errors.New(i18n.Text("缺少 Cloudflare DNS 记录名称", "Missing Cloudflare DNS record name"))
	}
	return cfg, warnings, nil
}

func IsAllowedTTL(ttl int) bool {
	return ttl == 60 || ttl == 300 || ttl == 600
}

func NewClient(token string) *Client {
	return NewClientWithOptions(ClientOptions{Token: token})
}

func NewClientWithOptions(options ClientOptions) *Client {
	baseURL := strings.TrimRight(options.BaseURL, "/")
	if baseURL == "" {
		baseURL = strings.TrimRight(APIBaseURL, "/")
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
	return &Client{
		baseURL:    baseURL,
		httpClient: httpClient,
		token:      options.Token,
	}
}

func (c *Client) ListRecords(ctx context.Context, cfg Config) ([]Record, error) {
	records := make([]Record, 0)
	for _, recordType := range []string{RecordTypeA, RecordTypeAAAA} {
		items, err := c.ListRecordsByType(ctx, cfg, recordType)
		if err != nil {
			return nil, err
		}
		records = append(records, items...)
	}
	return records, nil
}

func (c *Client) ListRecordsWithOptions(ctx context.Context, cfg Config, options ListOptions) ([]Record, error) {
	recordType := normalizeListRecordType(options.Type)
	if recordType != "" {
		return c.ListRecordsByNameAndType(ctx, cfg, strings.TrimSpace(options.Name), recordType)
	}
	return c.listRecords(ctx, cfg, strings.TrimSpace(options.Name), "")
}

func (c *Client) ListRecordsByType(ctx context.Context, cfg Config, recordType string) ([]Record, error) {
	return c.ListRecordsByNameAndType(ctx, cfg, cfg.RecordName, recordType)
}

func (c *Client) ListRecordsByNameAndType(ctx context.Context, cfg Config, name string, recordType string) ([]Record, error) {
	return c.listRecords(ctx, cfg, strings.TrimSpace(name), normalizeListRecordType(recordType))
}

func (c *Client) listRecords(ctx context.Context, cfg Config, name string, recordType string) ([]Record, error) {
	records := make([]Record, 0)
	for pageNum := 1; ; pageNum++ {
		endpoint, err := c.endpoint("/zones/" + url.PathEscape(cfg.ZoneID) + "/dns_records")
		if err != nil {
			return nil, err
		}
		query := endpoint.Query()
		if name != "" {
			query.Set("name", name)
		}
		if recordType != "" {
			query.Set("type", recordType)
		}
		query.Set("per_page", "100")
		query.Set("page", fmt.Sprint(pageNum))
		endpoint.RawQuery = query.Encode()

		var response listResponse
		if err := c.do(ctx, http.MethodGet, endpoint.String(), nil, &response); err != nil {
			return nil, err
		}
		records = append(records, response.Result...)
		if response.ResultInfo.TotalPages <= 0 || pageNum >= response.ResultInfo.TotalPages {
			break
		}
	}
	return records, nil
}

func normalizeListRecordType(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case RecordTypeA:
		return RecordTypeA
	case RecordTypeAAAA:
		return RecordTypeAAAA
	default:
		return ""
	}
}

func (c *Client) CreateRecord(ctx context.Context, cfg Config, record Record) (Record, error) {
	var response recordResponse
	endpoint, err := c.endpoint("/zones/" + url.PathEscape(cfg.ZoneID) + "/dns_records")
	if err != nil {
		return Record{}, err
	}
	if err := c.do(ctx, http.MethodPost, endpoint.String(), record, &response); err != nil {
		return Record{}, err
	}
	return response.Result, nil
}

func (c *Client) UpdateRecord(ctx context.Context, cfg Config, recordID string, record Record) (Record, error) {
	var response recordResponse
	endpoint, err := c.endpoint("/zones/" + url.PathEscape(cfg.ZoneID) + "/dns_records/" + url.PathEscape(recordID))
	if err != nil {
		return Record{}, err
	}
	if err := c.do(ctx, http.MethodPatch, endpoint.String(), record, &response); err != nil {
		return Record{}, err
	}
	return response.Result, nil
}

func (c *Client) DeleteRecord(ctx context.Context, cfg Config, recordID string) error {
	endpoint, err := c.endpoint("/zones/" + url.PathEscape(cfg.ZoneID) + "/dns_records/" + url.PathEscape(recordID))
	if err != nil {
		return err
	}
	var response recordResponse
	return c.do(ctx, http.MethodDelete, endpoint.String(), nil, &response)
}
