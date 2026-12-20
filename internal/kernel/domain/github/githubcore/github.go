package githubcore

import (
	"errors"
	"net/http"
	"strings"
	"time"

	configvalue "github.com/axuitomo/CFST-GUI/internal/kernel/domain/config"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpclient"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

const (
	DefaultBranch                = "main"
	DefaultCommitMessageTemplate = "CFST results {date} {time}"
	DefaultOwner                 = "axuitomo"
	DefaultPathTemplate          = "cfst-results/{date}/{time}-{task_id}.csv"
	DefaultRepo                  = "CFST-GUI"
)

var APIBaseURL = "https://api.github.com"

var ErrContentNotFound = errors.New("github content not found")

type Config struct {
	Enabled               bool
	APIBaseURL            string
	Owner                 string
	Repo                  string
	Branch                string
	PathTemplate          string
	Token                 string
	CommitMessageTemplate string
	LastExportAt          string
	CSVEncoding           string
	CSVPortPolicy         string
	Format                string
	CSVHeaderTemplate     string
	CSVRowTemplate        string
	TXTRowTemplate        string
}

type ConfigDefaults struct {
	Owner string
	Repo  string
}

type ExportResult struct {
	Branch      string `json:"branch"`
	CommitSHA   string `json:"commit_sha"`
	ContentSHA  string `json:"content_sha"`
	ExportedAt  string `json:"exported_at"`
	HTMLURL     string `json:"html_url"`
	Owner       string `json:"owner"`
	Path        string `json:"path"`
	Repo        string `json:"repo"`
	WrittenRows int    `json:"written_rows"`
}

type ContentsResponse struct {
	SHA string `json:"sha"`
}

type PutContentsResponse struct {
	Commit struct {
		SHA string `json:"sha"`
	} `json:"commit"`
	Content struct {
		HTMLURL string `json:"html_url"`
		Path    string `json:"path"`
		SHA     string `json:"sha"`
	} `json:"content"`
}

type ContentsPutRequest struct {
	Branch  string `json:"branch,omitempty"`
	Content string `json:"content"`
	Message string `json:"message"`
	SHA     string `json:"sha,omitempty"`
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

func ParseConfigFromPayload(payload map[string]any, defaults ConfigDefaults) (Config, []string, error) {
	config := configvalue.Map(configvalue.FirstNonNil(payload["config"], payload["config_snapshot"], payload["configSnapshot"]))
	if len(config) == 0 {
		config = payload
	}
	return ParseConfigFromSnapshot(config, defaults)
}

func ParseConfigFromSnapshot(config map[string]any, defaults ConfigDefaults) (Config, []string, error) {
	defaults = normalizeConfigDefaults(defaults)
	exportCfg := configvalue.Map(config["export"])
	legacyGithubCfg := configvalue.Map(exportCfg["github"])
	githubCfg := configvalue.Map(config["github"])
	if len(githubCfg) == 0 {
		githubCfg = legacyGithubCfg
	}
	cfg := Config{
		Enabled:               configvalue.Bool(githubCfg["enabled"], false),
		APIBaseURL:            strings.TrimSpace(configvalue.String(configvalue.FirstNonNil(githubCfg["api_base_url"], githubCfg["apiBaseUrl"], githubCfg["apiHost"]), "")),
		Owner:                 strings.TrimSpace(configvalue.String(githubCfg["owner"], defaults.Owner)),
		Repo:                  strings.TrimSpace(configvalue.String(githubCfg["repo"], defaults.Repo)),
		Branch:                strings.TrimSpace(configvalue.String(githubCfg["branch"], DefaultBranch)),
		PathTemplate:          strings.TrimSpace(configvalue.String(configvalue.FirstNonNil(githubCfg["path_template"], githubCfg["pathTemplate"]), DefaultPathTemplate)),
		Token:                 strings.TrimSpace(configvalue.String(githubCfg["token"], "")),
		CommitMessageTemplate: strings.TrimSpace(configvalue.String(configvalue.FirstNonNil(githubCfg["commit_message_template"], githubCfg["commitMessageTemplate"]), DefaultCommitMessageTemplate)),
		LastExportAt:          strings.TrimSpace(configvalue.String(configvalue.FirstNonNil(githubCfg["last_export_at"], githubCfg["lastExportAt"]), "")),
		CSVEncoding:           utils.NormalizeCSVEncoding(configvalue.String(configvalue.FirstNonNil(exportCfg["csv_encoding"], exportCfg["csvEncoding"]), utils.CSVEncodingUTF8)),
		CSVPortPolicy:         utils.NormalizeCSVPortPolicy(configvalue.String(configvalue.FirstNonNil(exportCfg["port_policy"], exportCfg["portPolicy"]), utils.CSVPortPolicySeparateColumn)),
		Format:                NormalizeGitHubExportFormat(configvalue.String(configvalue.FirstNonNil(githubCfg["format"], githubCfg["github_format"], exportCfg["github_format"]), "csv")),
		CSVHeaderTemplate:     configvalue.String(configvalue.FirstNonNil(githubCfg["csv_header_template"], githubCfg["csvHeaderTemplate"]), ""),
		CSVRowTemplate:        configvalue.String(configvalue.FirstNonNil(githubCfg["csv_row_template"], githubCfg["csvRowTemplate"]), ""),
		TXTRowTemplate:        configvalue.String(configvalue.FirstNonNil(githubCfg["txt_row_template"], githubCfg["txtRowTemplate"]), "{ip}"),
	}
	if cfg.Branch == "" {
		cfg.Branch = DefaultBranch
	}
	if cfg.PathTemplate == "" {
		cfg.PathTemplate = DefaultPathTemplate
	}
	if cfg.CommitMessageTemplate == "" {
		cfg.CommitMessageTemplate = DefaultCommitMessageTemplate
	}
	warnings := make([]string, 0)
	if cfg.APIBaseURL != "" {
		normalizedBaseURL, baseErr := NormalizeAPIBaseURL(cfg.APIBaseURL)
		if baseErr != nil {
			return cfg, warnings, baseErr
		}
		cfg.APIBaseURL = normalizedBaseURL
	}
	if cfg.Owner == "" {
		return cfg, warnings, errors.New(i18n.Text("缺少 GitHub owner", "Missing GitHub owner"))
	}
	if cfg.Repo == "" {
		return cfg, warnings, errors.New(i18n.Text("缺少 GitHub repo", "Missing GitHub repo"))
	}
	if cfg.Token == "" || isMaskedSecret(cfg.Token) {
		return cfg, warnings, errors.New(i18n.Text("缺少完整 GitHub PAT", "Missing full GitHub PAT"))
	}
	return cfg, warnings, nil
}

func CSVEncodingFromPayload(payload map[string]any) string {
	config := configvalue.Map(configvalue.FirstNonNil(payload["config"], payload["config_snapshot"], payload["configSnapshot"]))
	if len(config) == 0 {
		config = payload
	}
	exportCfg := configvalue.Map(config["export"])
	return utils.NormalizeCSVEncoding(configvalue.String(configvalue.FirstNonNil(exportCfg["csv_encoding"], exportCfg["csvEncoding"]), utils.CSVEncodingUTF8))
}

func CSVPortPolicyFromPayload(payload map[string]any) string {
	config := configvalue.Map(configvalue.FirstNonNil(payload["config"], payload["config_snapshot"], payload["configSnapshot"]))
	if len(config) == 0 {
		config = payload
	}
	exportCfg := configvalue.Map(config["export"])
	return utils.NormalizeCSVPortPolicy(configvalue.String(configvalue.FirstNonNil(exportCfg["port_policy"], exportCfg["portPolicy"]), utils.CSVPortPolicySeparateColumn))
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
		// 仓库上传/检查不是测速阶段：固定直连，不跟随系统代理或环境代理变量。
		httpClient = httpclient.NewClient(httpclient.Options{
			DisableProxy:  true,
			CheckRedirect: httpclient.SameHostRedirect,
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
