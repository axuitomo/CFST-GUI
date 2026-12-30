package notify

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestWeComMobileMessageRedactsSecretsAndChecksErrCode(t *testing.T) {
	secret := "super-secret-wecom-value"
	accessToken := "super-secret-access-token"

	t.Run("transport error redacts corpsecret", func(t *testing.T) {
		client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return nil, errors.New("dial failed for " + req.URL.String())
		})}
		err := sendWeComMobileMessage(context.Background(), WebhookNotificationConfig{
			WeComCorpID:  "corp1",
			WeComAgentID: "1001",
			WeComSecret:  secret,
			WeComMobiles: []string{"13800138000"},
		}, "hello", client)
		if err == nil {
			t.Fatal("expected error")
		}
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("error leaked WeComSecret: %v", err)
		}
	})

	t.Run("transport error redacts access_token", func(t *testing.T) {
		client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if strings.Contains(req.URL.Path, "/cgi-bin/gettoken") {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(bytes.NewBufferString(`{"errcode":0,"access_token":"` + accessToken + `"}`)),
				}, nil
			}
			return nil, errors.New("lookup failed for " + req.URL.String())
		})}
		err := sendWeComMobileMessage(context.Background(), WebhookNotificationConfig{
			WeComCorpID:  "corp1",
			WeComAgentID: "1001",
			WeComSecret:  secret,
			WeComMobiles: []string{"13800138000"},
		}, "hello", client)
		if err == nil {
			t.Fatal("expected error")
		}
		if strings.Contains(err.Error(), accessToken) {
			t.Fatalf("error leaked AccessToken: %v", err)
		}
	})

	t.Run("send errcode fails and other webhook targets still execute", func(t *testing.T) {
		genericCalled := false
		genericServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			genericCalled = true
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		}))
		defer genericServer.Close()

		client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Host == "qyapi.weixin.qq.com" {
				switch req.URL.Path {
				case "/cgi-bin/gettoken":
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     make(http.Header),
						Body:       io.NopCloser(bytes.NewBufferString(`{"errcode":0,"access_token":"` + accessToken + `"}`)),
					}, nil
				case "/cgi-bin/user/getuserid":
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     make(http.Header),
						Body:       io.NopCloser(bytes.NewBufferString(`{"errcode":0,"userid":"alice"}`)),
					}, nil
				case "/cgi-bin/message/send":
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     make(http.Header),
						Body:       io.NopCloser(bytes.NewBufferString(`{"errcode":81013,"errmsg":"invalid userid"}`)),
					}, nil
				}
			}
			return http.DefaultTransport.RoundTrip(req)
		})}

		err := sendWebhookPayload(context.Background(), WebhookNotificationConfig{
			Enabled:      true,
			URLs:         []string{genericServer.URL},
			WeComCorpID:  "corp1",
			WeComAgentID: "1001",
			WeComSecret:  secret,
			WeComMobiles: []string{"13800138000"},
		}, map[string]any{"event": "test"}, "hello", client)
		if !genericCalled {
			t.Fatal("generic webhook target did not run after WeCom mobile failure")
		}
		if err == nil || !strings.Contains(err.Error(), "81013") {
			t.Fatalf("err = %v, want WeCom errcode 81013", err)
		}
		if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), accessToken) {
			t.Fatalf("error leaked secrets: %v", err)
		}
	})
}
