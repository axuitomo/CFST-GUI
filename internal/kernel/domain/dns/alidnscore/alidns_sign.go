// Package alidnscore implements the Alibaba Cloud DNS (Alidns) record upload
// used by the multi-platform DNS push pipeline. Requests are signed with the
// RPC style SignatureVersion 1.0 (HMAC-SHA1) declared by the API.
package alidnscore

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

// Sign returns the base64 Signature for the given query parameters, using the
// Alidns RPC SignatureVersion 1.0 rules (RFC3986 encoding, sorted canonical
// query, HMAC-SHA1 over "GET&%2F&<encoded canonical query>").
func (c *Client) Sign(params map[string]string) string {
	return signParams(params, c.accessKeySecret)
}

func signParams(params map[string]string, secret string) string {
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, key := range keys {
		pairs = append(pairs, percentEncode(key)+"="+percentEncode(params[key]))
	}
	stringToSign := "GET&" + percentEncode("/") + "&" + percentEncode(strings.Join(pairs, "&"))
	mac := hmac.New(sha1.New, []byte(secret+"&"))
	mac.Write([]byte(stringToSign))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func percentEncode(value string) string {
	var builder strings.Builder
	builder.Grow(len(value))
	for index := 0; index < len(value); index++ {
		ch := value[index]
		switch {
		case ch >= 'A' && ch <= 'Z', ch >= 'a' && ch <= 'z', ch >= '0' && ch <= '9':
			builder.WriteByte(ch)
		case ch == '-' || ch == '_' || ch == '.' || ch == '~':
			builder.WriteByte(ch)
		default:
			fmt.Fprintf(&builder, "%%%02X", ch)
		}
	}
	return builder.String()
}

func (c *Client) do(ctx context.Context, action string, params map[string]string, target any) error {
	// 不按 len(params) 预分配：params 来自外部配置，长度加法在极端输入下会溢出，
	// 得到负的分配尺寸；这个 map 只有十来个键，容量提示没有意义。
	query := make(map[string]string)
	for key, value := range params {
		query[key] = value
	}
	query["AccessKeyId"] = c.accessKeyID
	query["Action"] = action
	query["Format"] = "JSON"
	query["SignatureMethod"] = signatureMethod
	now := c.now().UTC()
	query["SignatureNonce"] = strconv.FormatInt(now.UnixNano(), 10)
	query["SignatureVersion"] = signatureVersion
	query["Timestamp"] = now.Format(dateLayout)
	query["Version"] = apiVersion
	query["Signature"] = c.Sign(query)

	endpoint, err := url.Parse(c.baseURL + "/")
	if err != nil {
		return err
	}
	values := endpoint.Query()
	for key, value := range query {
		values.Set(key, value)
	}
	endpoint.RawQuery = values.Encode()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/json")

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
		return fmt.Errorf("%s: %w", i18n.Textf("阿里云 DNS API 返回状态 %s", "Aliyun DNS API returned status %s", response.Status), parseFailure(raw))
	}
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return err
	}
	return nil
}

func parseFailure(raw []byte) error {
	failure := &apiError{}
	if err := json.Unmarshal(raw, failure); err == nil && failure.Error() != "" {
		return failure
	}
	return errors.New(strings.TrimSpace(string(raw)))
}

// ErrorCode reports the Alidns error code carried by err, if any.
func ErrorCode(err error) string {
	var failure *apiError
	if errors.As(err, &failure) {
		return strings.TrimSpace(failure.Code)
	}
	return ""
}
