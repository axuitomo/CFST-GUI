// Package dnspodcore implements the DNSPod (Tencent Cloud) record upload used by
// the multi-platform DNS push pipeline. Requests use the Tencent Cloud API 3.0
// signature (TC3-HMAC-SHA256) against dnspod.tencentcloudapi.com.
package dnspodcore

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

// Authorization builds the TC3-HMAC-SHA256 Authorization header for one request.
// It is exported so tests can pin the canonical request and signature shape.
func Authorization(secretID, secretKey, host, payload string, timestamp int64) string {
	date := time.Unix(timestamp, 0).UTC().Format(dateLayout)
	canonicalRequest := CanonicalRequest(host, payload)
	stringToSign := strings.Join([]string{
		algorithm,
		strconv.FormatInt(timestamp, 10),
		date + "/" + service + "/tc3_request",
		sha256Hex(canonicalRequest),
	}, "\n")
	secretDate := hmacSHA256([]byte("TC3"+secretKey), date)
	secretService := hmacSHA256(secretDate, service)
	secretSigning := hmacSHA256(secretService, "tc3_request")
	signature := hex.EncodeToString(hmacSHA256(secretSigning, stringToSign))
	credential := strings.Join([]string{secretID, date, service, "tc3_request"}, "/")
	return algorithm + " Credential=" + credential + ", SignedHeaders=content-type;host, Signature=" + signature
}

// CanonicalRequest returns the canonical request string for one payload, which
// documents the exact shape signed by Authorization.
func CanonicalRequest(host, payload string) string {
	return strings.Join([]string{
		http.MethodPost,
		"/",
		"",
		"content-type:" + contentTyp,
		"host:" + host,
		"",
		"content-type;host",
		sha256Hex(payload),
	}, "\n")
}

func sha256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, value string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(value))
	return mac.Sum(nil)
}

func (c *Client) call(ctx context.Context, action string, payload any, target any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	timestamp := c.now().UTC().Unix()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", Authorization(c.secretID, c.secretKey, c.host, string(body), timestamp))
	request.Header.Set("Content-Type", contentTyp)
	request.Header.Set("Host", c.host)
	request.Header.Set("X-TC-Action", action)
	request.Header.Set("X-TC-Timestamp", strconv.FormatInt(timestamp, 10))
	request.Header.Set("X-TC-Version", apiVersion)

	response, err := c.httpClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("%s: %w", i18n.Textf("DNSPod API 返回状态 %s", "DNSPod API returned status %s", response.Status), parseFailure(raw))
	}
	if len(raw) == 0 {
		return nil
	}
	parsed := envelope{}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return err
	}
	failure := responseFailure{}
	if err := json.Unmarshal(parsed.Response, &failure); err != nil {
		return err
	}
	if failure.Error != nil && strings.TrimSpace(failure.Error.Code) != "" {
		return &apiError{Code: failure.Error.Code, Message: failure.Error.Message, RequestID: failure.RequestID}
	}
	if target == nil {
		return nil
	}
	return json.Unmarshal(parsed.Response, target)
}

func parseFailure(raw []byte) error {
	parsed := envelope{}
	failure := responseFailure{}
	if err := json.Unmarshal(raw, &parsed); err == nil {
		if err := json.Unmarshal(parsed.Response, &failure); err == nil && failure.Error != nil && strings.TrimSpace(failure.Error.Code) != "" {
			return &apiError{Code: failure.Error.Code, Message: failure.Error.Message, RequestID: failure.RequestID}
		}
	}
	return errors.New(strings.TrimSpace(string(raw)))
}

// ErrorCode reports the DNSPod error code carried by err, if any.
func ErrorCode(err error) string {
	var failure *apiError
	if errors.As(err, &failure) {
		return strings.TrimSpace(failure.Code)
	}
	return ""
}
