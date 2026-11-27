package wechat

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// newTestSessionClient 启动一个假的微信服务器，handler 决定它怎么回应。
func newTestSessionClient(t *testing.T, handler http.HandlerFunc) *SessionClient {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c := NewSessionClient("wx-app", "app-secret")
	c.baseURL = srv.URL
	return c
}

func TestCode2Session(t *testing.T) {
	var gotPath string
	var got url.Values
	c := newTestSessionClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		got = r.URL.Query()
		_, _ = w.Write([]byte(`{"openid":"openid-1","session_key":"sk"}`))
	})

	openid, err := c.Code2Session(context.Background(), "code-1")
	if err != nil || openid != "openid-1" {
		t.Fatalf("Code2Session = %q, %v", openid, err)
	}
	if gotPath != "/sns/jscode2session" {
		t.Fatalf("路径 = %s", gotPath)
	}
	if got.Get("appid") != "wx-app" || got.Get("secret") != "app-secret" ||
		got.Get("js_code") != "code-1" || got.Get("grant_type") != "authorization_code" {
		t.Fatalf("参数不对：%v", got)
	}
}

// code 无效（40029）和已经用过（40163）都要能用 errors.Is 认出来，同时保留具体的错误码。
func TestCode2SessionInvalidCode(t *testing.T) {
	for _, body := range []string{
		`{"errcode":40029,"errmsg":"invalid code"}`,
		`{"errcode":40163,"errmsg":"code been used"}`,
	} {
		c := newTestSessionClient(t, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(body))
		})
		_, err := c.Code2Session(context.Background(), "code-1")
		var apiErr *APIError
		if !errors.Is(err, ErrInvalidCode) || !errors.As(err, &apiErr) {
			t.Fatalf("%s：错误 = %v，期望 ErrInvalidCode", body, err)
		}
	}
}

// 其他错误码（比如调用太频繁）不算 code 无效，按服务器错误处理。
func TestCode2SessionOtherError(t *testing.T) {
	c := newTestSessionClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":45011,"errmsg":"api minute-quota reach limit"}`))
	})
	_, err := c.Code2Session(context.Background(), "code-1")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != 45011 || errors.Is(err, ErrInvalidCode) {
		t.Fatalf("错误 = %v，期望 errcode 45011", err)
	}
}

// 连不上微信时，错误信息里不能带出 AppSecret：http 包的错误默认包含完整的请求地址。
func TestCode2SessionErrorHidesSecret(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	addr := srv.URL
	srv.Close() // 先关掉服务器，请求一定会连接失败

	c := NewSessionClient("wx-app", "app-secret")
	c.baseURL = addr
	_, err := c.Code2Session(context.Background(), "code-1")
	if err == nil {
		t.Fatal("服务器关掉了，应该返回错误")
	}
	if strings.Contains(err.Error(), "app-secret") {
		t.Fatalf("错误信息里出现了 AppSecret：%v", err)
	}
}
