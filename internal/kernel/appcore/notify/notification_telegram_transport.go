package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf16"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpclient"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func sendTelegramMessageToChat(ctx context.Context, botToken string, chatID string, text string, client *http.Client, apiBaseURL string) error {
	for _, chunk := range splitTelegramMessage(text, MaxTelegramMessageLength) {
		if err := sendTelegramMessageChunk(ctx, botToken, chatID, chunk, client, apiBaseURL); err != nil {
			return err
		}
	}
	return nil
}

func validateTelegramBotToken(botToken string) error {
	token := strings.TrimSpace(botToken)
	if token == "" {
		return errors.New(i18n.Text("Telegram Bot Token 不能为空", "Telegram Bot Token cannot be empty."))
	}
	if strings.Contains(token, "..") || strings.ContainsAny(token, "/\\?#@") {
		return errors.New(i18n.Text("Telegram Bot Token 格式无效", "Telegram Bot Token format is invalid."))
	}
	for _, r := range token {
		if r <= 0x20 || r == 0x7f {
			return errors.New(i18n.Text("Telegram Bot Token 不能包含空白或控制字符", "Telegram Bot Token cannot contain whitespace or control characters."))
		}
	}
	return nil
}

func buildTelegramSendMessageURL(apiBaseURL, botToken string) (string, error) {
	if err := validateTelegramBotToken(botToken); err != nil {
		return "", err
	}
	parsed, err := httpclient.ValidateEndpointURL(apiBaseURL, true)
	if err != nil {
		return "", fmt.Errorf("%s: %w", i18n.Text("Telegram API 地址无效", "Invalid Telegram API URL"), err)
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New(i18n.Text("Telegram API 根地址不能包含查询参数或锚点", "Telegram API base URL cannot contain query parameters or fragments."))
	}
	endpoint := *parsed
	endpoint.Path = strings.TrimRight(endpoint.Path, "/") + "/bot" + url.PathEscape(strings.TrimSpace(botToken)) + "/sendMessage"
	return endpoint.String(), nil
}

func sendTelegramMessageChunk(ctx context.Context, botToken string, chatID string, text string, client *http.Client, apiBaseURL string) error {
	endpointURL, err := buildTelegramSendMessageURL(apiBaseURL, botToken)
	if err != nil {
		return redactTelegramRequestError(err, botToken)
	}
	body, err := json.Marshal(map[string]any{
		"chat_id":                  chatID,
		"disable_web_page_preview": true,
		"text":                     text,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpointURL, bytes.NewReader(body))
	if err != nil {
		return redactTelegramRequestError(err, botToken)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return redactTelegramRequestError(err, botToken)
	}
	defer res.Body.Close()
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return nil
	}
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
	message := strings.TrimSpace(string(raw))
	if message == "" {
		message = res.Status
	}
	return redactTelegramRequestError(errors.New(i18n.Textf("Telegram 通知发送失败：HTTP %d：%s", "Failed to send Telegram notification: HTTP %d: %s", res.StatusCode, truncateTelegramLine(message, 300))), botToken)
}

func redactTelegramRequestError(err error, botToken string) error {
	if err == nil {
		return nil
	}
	message := err.Error()
	if token := strings.TrimSpace(botToken); token != "" {
		message = strings.ReplaceAll(message, token, "<redacted>")
	}
	return errors.New(message)
}

func normalizeTelegramRecipientMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case TelegramNotificationRecipientPersonal, "private", "direct", "user", "me":
		return TelegramNotificationRecipientPersonal
	case TelegramNotificationRecipientBoth, "all", "chat_personal", "chat_and_personal", "personal_and_chat":
		return TelegramNotificationRecipientBoth
	default:
		return TelegramNotificationRecipientChat
	}
}

func normalizeTelegramTopN(value int) int {
	if value < 0 {
		return 0
	}
	if value > MaxTelegramNotificationTopN {
		return MaxTelegramNotificationTopN
	}
	return value
}

func splitTelegramMessage(value string, limit int) []string {
	if value == "" {
		return nil
	}
	if limit <= 0 {
		return []string{value}
	}
	chunks := make([]string, 0)
	runes := []rune(value)
	start := 0
	units := 0
	for index, r := range runes {
		runeUnits := utf16.RuneLen(r)
		if units > 0 && units+runeUnits > limit {
			chunks = append(chunks, string(runes[start:index]))
			start = index
			units = 0
		}
		units += runeUnits
	}
	if start < len(runes) {
		chunks = append(chunks, string(runes[start:]))
	}
	return chunks
}
