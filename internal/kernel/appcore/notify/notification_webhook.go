package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpclient"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

type WebhookNotificationConfig struct {
	Enabled        bool              `json:"enabled"`
	URLs           []string          `json:"urls"`
	DingTalkURL    string            `json:"dingtalk_url"`
	DingTalkSecret string            `json:"dingtalk_secret"`
	WeComURLs      []string          `json:"wecom_urls"`
	Headers        map[string]string `json:"headers"`
	WeComCorpID    string            `json:"wecom_corp_id"`
	WeComAgentID   string            `json:"wecom_agent_id"`
	WeComSecret    string            `json:"wecom_secret"`
	WeComMobiles   []string          `json:"wecom_mobiles"`
}

func WebhookNotificationConfigFromSnapshot(snapshot map[string]any) WebhookNotificationConfig {
	notifications := mapValue(firstNonNil(snapshot["notifications"], snapshot["notification"]))
	webhook := mapValue(notifications["webhook"])
	return WebhookNotificationConfig{
		Enabled:        boolValue(webhook["enabled"], false),
		URLs:           uniqueNonEmptyStrings(stringSlice(firstNonNil(webhook["urls"], webhook["url"]))),
		DingTalkURL:    strings.TrimSpace(stringValue(webhook["dingtalk_url"], "")),
		DingTalkSecret: strings.TrimSpace(stringValue(webhook["dingtalk_secret"], "")),
		WeComURLs:      uniqueNonEmptyStrings(stringSlice(webhook["wecom_urls"])),
		Headers:        stringMap(webhook["headers"]),
		WeComCorpID:    strings.TrimSpace(stringValue(webhook["wecom_corp_id"], "")),
		WeComAgentID:   strings.TrimSpace(stringValue(webhook["wecom_agent_id"], "")),
		WeComSecret:    strings.TrimSpace(stringValue(webhook["wecom_secret"], "")),
		WeComMobiles:   uniqueNonEmptyStrings(stringSlice(webhook["wecom_mobiles"])),
	}
}

// NotificationHTTPClient 让通知渠道按策略决定是否跟随系统代理（Telegram 固定跟随，
// Webhook 固定直连）。直连时必须显式禁用代理：http.DefaultClient 只读 HTTP_PROXY 等
// 环境变量，会悄悄套上代理。跟随系统代理时显式配置的 HTTPS_PROXY 优先于系统代理，
// 服务器上没有系统代理设置也能只靠环境变量走代理。
func NotificationHTTPClient(client *http.Client, useSystemProxy bool) *http.Client {
	if client != nil && client != http.DefaultClient {
		return client
	}
	timeout := TelegramNotificationSendTimeout
	if client != nil && client.Timeout > 0 {
		timeout = client.Timeout
	}
	options := httpclient.Options{
		BlockLinkLocal: true,
		Protocol:       httpclient.ProtocolTCP,
		Timeout:        timeout,
	}
	if useSystemProxy {
		options.Proxy = httpclient.EnvFirstProxy
	} else {
		options.DisableProxy = true
	}
	return httpclient.NewClient(options)
}

func SendWebhookUploadNotification(ctx context.Context, snapshot map[string]any, notification UploadNotification, client *http.Client) error {
	cfg := WebhookNotificationConfigFromSnapshot(snapshot)
	if !cfg.Enabled {
		return nil
	}
	return sendWebhookPayload(ctx, cfg, UploadNotificationEventPayload(notification), UploadNotificationSummaryText(notification), client)
}

func SendWebhookTaskFailureNotification(ctx context.Context, snapshot map[string]any, input TaskFailureNotificationInput, client *http.Client) error {
	cfg := WebhookNotificationConfigFromSnapshot(snapshot)
	if !cfg.Enabled {
		return nil
	}
	return sendWebhookPayload(ctx, cfg, map[string]any{"event": "task_failure", "task": input}, TaskFailureNotificationText(input), client)
}

func sendWebhookPayload(ctx context.Context, cfg WebhookNotificationConfig, payload any, text string, client *http.Client) error {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := contextWithTelegramNotificationTimeout(ctx)
	defer cancel()
	client = notificationHTTPClient(client, false)
	failures := make([]string, 0)
	if cfg.WeComCorpID != "" && cfg.WeComAgentID != "" && cfg.WeComSecret != "" && len(cfg.WeComMobiles) > 0 {
		if err := sendWeComMobileMessage(ctx, cfg, text, client); err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", i18n.Text("企业微信应用消息", "WeCom mobile"), err))
		}
	}
	type target struct {
		kind, name, endpoint string
		payload              any
	}
	targets := make([]target, 0)
	for _, endpoint := range cfg.URLs {
		targets = append(targets, target{"generic", "Generic", endpoint, payload})
	}
	for _, endpoint := range cfg.WeComURLs {
		targets = append(targets, target{"wecom", i18n.Text("企业微信", "WeCom"), endpoint, map[string]any{"msgtype": "text", "text": map[string]string{"content": text}}})
	}
	if cfg.DingTalkURL != "" {
		endpoint := cfg.DingTalkURL
		if cfg.DingTalkSecret != "" {
			if utils.IsMaskedSecret(cfg.DingTalkSecret) {
				return errors.New(i18n.Text("钉钉 Webhook 密钥为脱敏占位符，请重新输入完整密钥", "DingTalk Webhook secret is a masked placeholder; please re-enter the full secret."))
			}
			parsed, err := url.Parse(endpoint)
			if err != nil {
				return errors.New(i18n.Text("钉钉 Webhook 地址无效", "Invalid DingTalk Webhook URL."))
			}
			timestamp := fmt.Sprintf("%d", time.Now().UnixMilli())
			mac := hmac.New(sha256.New, []byte(cfg.DingTalkSecret))
			_, _ = mac.Write([]byte(timestamp + "\n" + cfg.DingTalkSecret))
			query := parsed.Query()
			query.Set("timestamp", timestamp)
			query.Set("sign", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
			parsed.RawQuery = query.Encode()
			endpoint = parsed.String()
		}
		targets = append(targets, target{"dingtalk", i18n.Text("钉钉", "DingTalk"), endpoint, map[string]any{"msgtype": "text", "text": map[string]string{"content": text}}})
	}
	for index, item := range targets {
		parsed, err := httpclient.ValidateEndpointURL(item.endpoint, true)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s target %d: %v", item.name, index+1, err))
			continue
		}
		body, err := json.Marshal(item.payload)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, parsed.String(), bytes.NewReader(body))
		if err != nil {
			failures = append(failures, i18n.Textf("%s target %d: 请求构造失败", "%s target %d: failed to create request", item.name, index+1))
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		for key, value := range cfg.Headers {
			req.Header.Set(key, value)
		}
		res, err := client.Do(req)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s target %d: %v", item.name, index+1, redactWebhookError(err, item.endpoint)))
			continue
		}
		var response struct {
			ErrCode int    `json:"errcode"`
			ErrMsg  string `json:"errmsg"`
		}
		decodeErr := json.NewDecoder(io.LimitReader(res.Body, 2048)).Decode(&response)
		res.Body.Close()
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			failures = append(failures, fmt.Sprintf("%s target %d: HTTP %d", item.name, index+1, res.StatusCode))
		} else if (item.kind == "dingtalk" || item.kind == "wecom") && decodeErr == nil && response.ErrCode != 0 {
			failures = append(failures, fmt.Sprintf("%s target %d: errcode %d", item.name, index+1, response.ErrCode))
		}
	}
	if len(failures) > 0 {
		return errors.New(strings.Join(failures, i18n.Text("；", "; ")))
	}
	return nil
}

func sendWeComMobileMessage(ctx context.Context, cfg WebhookNotificationConfig, text string, client *http.Client) error {
	if utils.IsMaskedSecret(cfg.WeComSecret) {
		return errors.New(i18n.Text("企业微信 Secret 为脱敏占位符，请重新输入完整凭据", "WeCom secret is a masked placeholder; please re-enter the full credential."))
	}
	tokenReq, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://qyapi.weixin.qq.com/cgi-bin/gettoken?corpid="+url.QueryEscape(cfg.WeComCorpID)+"&corpsecret="+url.QueryEscape(cfg.WeComSecret), nil)
	if err != nil {
		return redactWeComError(err, cfg, "")
	}
	tokenRes, err := client.Do(tokenReq)
	if err != nil {
		return redactWeComError(err, cfg, "")
	}
	defer tokenRes.Body.Close()
	if tokenRes.StatusCode < 200 || tokenRes.StatusCode >= 300 {
		return errors.New(i18n.Textf("企业微信 token 失败：HTTP %d", "WeCom token request failed: HTTP %d", tokenRes.StatusCode))
	}
	var token struct {
		AccessToken string `json:"access_token"`
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
	}
	if err := json.NewDecoder(io.LimitReader(tokenRes.Body, 4096)).Decode(&token); err != nil {
		return redactWeComError(err, cfg, "")
	}
	if token.ErrCode != 0 || token.AccessToken == "" {
		return errors.New(i18n.Textf("企业微信 token 失败：%d", "WeCom token request failed: %d", token.ErrCode))
	}
	for _, mobile := range cfg.WeComMobiles {
		mobileBody, err := json.Marshal(map[string]string{"mobile": mobile})
		if err != nil {
			return redactWeComError(err, cfg, token.AccessToken)
		}
		lookup, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://qyapi.weixin.qq.com/cgi-bin/user/getuserid?access_token="+url.QueryEscape(token.AccessToken), bytes.NewReader(mobileBody))
		if err != nil {
			return redactWeComError(err, cfg, token.AccessToken)
		}
		lookup.Header.Set("Content-Type", "application/json")
		lookupRes, err := client.Do(lookup)
		if err != nil {
			return redactWeComError(err, cfg, token.AccessToken)
		}
		var user struct {
			UserID  string `json:"userid"`
			ErrCode int    `json:"errcode"`
		}
		lookupStatus := lookupRes.StatusCode
		decodeErr := json.NewDecoder(io.LimitReader(lookupRes.Body, 4096)).Decode(&user)
		lookupRes.Body.Close()
		if lookupStatus < 200 || lookupStatus >= 300 {
			return errors.New(i18n.Textf("企业微信成员查询失败：HTTP %d", "WeCom user lookup failed: HTTP %d", lookupStatus))
		}
		if decodeErr != nil {
			return redactWeComError(decodeErr, cfg, token.AccessToken)
		}
		if user.ErrCode != 0 || user.UserID == "" {
			return errors.New(i18n.Textf("企业微信手机号无对应成员：%s", "No WeCom member found for mobile: %s", mobile))
		}
		body, err := json.Marshal(map[string]any{"touser": user.UserID, "msgtype": "text", "agentid": cfg.WeComAgentID, "text": map[string]string{"content": text}})
		if err != nil {
			return redactWeComError(err, cfg, token.AccessToken)
		}
		send, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://qyapi.weixin.qq.com/cgi-bin/message/send?access_token="+url.QueryEscape(token.AccessToken), bytes.NewReader(body))
		if err != nil {
			return redactWeComError(err, cfg, token.AccessToken)
		}
		send.Header.Set("Content-Type", "application/json")
		sendRes, err := client.Do(send)
		if err != nil {
			return redactWeComError(err, cfg, token.AccessToken)
		}
		var sendResp struct {
			ErrCode int    `json:"errcode"`
			ErrMsg  string `json:"errmsg"`
		}
		sendStatus := sendRes.StatusCode
		sendDecodeErr := json.NewDecoder(io.LimitReader(sendRes.Body, 4096)).Decode(&sendResp)
		sendRes.Body.Close()
		if sendStatus < 200 || sendStatus >= 300 {
			return errors.New(i18n.Textf("企业微信消息发送失败：HTTP %d", "Failed to send WeCom message: HTTP %d", sendStatus))
		}
		if sendDecodeErr == nil && sendResp.ErrCode != 0 {
			if msg := strings.TrimSpace(sendResp.ErrMsg); msg != "" {
				return redactWeComError(errors.New(i18n.Textf("企业微信消息发送失败：errcode %d (%s)", "Failed to send WeCom message: errcode %d (%s)", sendResp.ErrCode, msg)), cfg, token.AccessToken)
			}
			return errors.New(i18n.Textf("企业微信消息发送失败：errcode %d", "Failed to send WeCom message: errcode %d", sendResp.ErrCode))
		}
	}
	return nil
}

func redactWeComError(err error, cfg WebhookNotificationConfig, accessToken string) error {
	msg := err.Error()
	for _, secret := range []string{cfg.WeComSecret, url.QueryEscape(cfg.WeComSecret), accessToken, url.QueryEscape(accessToken)} {
		if secret != "" {
			msg = strings.ReplaceAll(msg, secret, "<redacted>")
		}
	}
	return errors.New(utils.RedactSensitiveText(msg))
}

func redactWebhookError(err error, endpoint string) error {
	return errors.New(strings.ReplaceAll(err.Error(), endpoint, "<redacted webhook URL>"))
}
