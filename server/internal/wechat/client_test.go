package wechat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

// newTestClient 启动一个假的微信服务器，handler 决定它怎么回应。
func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close) // 测试结束时自动关掉
	c := NewClient("env-1")
	c.baseURL = srv.URL
	return c
}

func TestSendSubscribe(t *testing.T) {
	var gotPath string
	var gotBody map[string]any
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	})

	err := c.SendSubscribe(context.Background(), SubscribeMessage{
		ToUser: "openid-1", TemplateID: "tpl", MiniprogramState: "trial",
		Data: map[string]Value{"thing1": {Value: "体内驱虫"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/cgi-bin/message/subscribe/send" {
		t.Fatalf("路径 = %s", gotPath)
	}
	data := gotBody["data"].(map[string]any)["thing1"].(map[string]any)
	if gotBody["touser"] != "openid-1" || data["value"] != "体内驱虫" {
		t.Fatalf("请求体不对：%v", gotBody)
	}
}

func TestSendSubscribeAPIError(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":43101,"errmsg":"user refuse to accept the msg"}`))
	})
	err := c.SendSubscribe(context.Background(), SubscribeMessage{ToUser: "x", TemplateID: "tpl"})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != 43101 {
		t.Fatalf("应该返回 errcode 43101，实际 %v", err)
	}
}

func TestDeleteFiles(t *testing.T) {
	var gotBody map[string]any
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/tcb/batchdeletefile" {
			t.Errorf("路径 = %s", r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","delete_list":[
			{"fileid":"cloud://a","status":0,"errmsg":"ok"},
			{"fileid":"cloud://b","status":-1,"errmsg":"file not exist"}]}`))
	})

	err := c.DeleteFiles(context.Background(), []string{"cloud://a", "cloud://b"})
	if gotBody["env"] != "env-1" {
		t.Fatalf("请求里要带环境 ID：%v", gotBody)
	}
	if err == nil {
		t.Fatal("有文件删除失败时应该返回错误")
	}

	// 空列表不发请求
	if err := c.DeleteFiles(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
}

// 删除接口一次最多 50 个文件：120 个要分 3 次发，分别是 50、50、20 个。
func TestDeleteFilesInBatches(t *testing.T) {
	var sizes []int
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			FileIDList []string `json:"fileid_list"`
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		sizes = append(sizes, len(body.FileIDList))
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","delete_list":[]}`))
	})

	ids := make([]string, 120)
	for i := range ids {
		ids[i] = fmt.Sprintf("cloud://env-1.x/records/%d.jpg", i)
	}
	if err := c.DeleteFiles(context.Background(), ids); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sizes, []int{50, 50, 20}) {
		t.Fatalf("每批文件数 = %v，期望 [50 50 20]", sizes)
	}
}

func TestHTTPError(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	})
	if err := c.SendSubscribe(context.Background(), SubscribeMessage{}); err == nil {
		t.Fatal("HTTP 502 应该返回错误")
	}
}
