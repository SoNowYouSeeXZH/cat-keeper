package wechat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// 云托管容器里调用微信接口的地址。
// 开启「开放接口服务」后，用 http（不是 https）访问它，云托管网关会自动带上 access_token，
// 所以代码里不需要保存 AppSecret，也不用自己定时刷新 token。
const defaultBaseURL = "http://api.weixin.qq.com"

// Client 通过云托管的开放接口服务调用微信接口。
type Client struct {
	envID   string
	baseURL string
	http    *http.Client
}

// NewClient 创建客户端。envID 是云托管环境 ID（删除云存储文件时要用）。
func NewClient(envID string) *Client {
	return &Client{
		envID:   envID,
		baseURL: defaultBaseURL,
		// 一定要设超时：默认的 http.Client 没有超时，微信接口卡住时会一直等下去
		http: &http.Client{Timeout: 10 * time.Second},
	}
}

// Value 是订阅消息里一个字段的值，JSON 形如 {"value": "体内驱虫"}。
type Value struct {
	Value string `json:"value"`
}

// SubscribeMessage 是一条订阅消息。字段名和微信接口文档一致。
type SubscribeMessage struct {
	ToUser           string           `json:"touser"`
	TemplateID       string           `json:"template_id"`
	Page             string           `json:"page,omitempty"`              // 点开消息后进入的页面
	MiniprogramState string           `json:"miniprogram_state,omitempty"` // developer / trial / formal
	Lang             string           `json:"lang,omitempty"`
	Data             map[string]Value `json:"data"`
}

// APIError 是微信接口返回的业务错误（errcode 不为 0）。
type APIError struct {
	Code int
	Msg  string
}

func (e *APIError) Error() string { return fmt.Sprintf("微信接口错误 %d: %s", e.Code, e.Msg) }

// SendSubscribe 发送一条订阅消息。
func (c *Client) SendSubscribe(ctx context.Context, msg SubscribeMessage) error {
	var resp struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := c.post(ctx, "/cgi-bin/message/subscribe/send", msg, &resp); err != nil {
		return err
	}
	if resp.ErrCode != 0 {
		return &APIError{Code: resp.ErrCode, Msg: resp.ErrMsg}
	}
	return nil
}

// 云存储删除接口一次最多删 50 个文件，超过要分批。
const maxDeletePerCall = 50

// DeleteFiles 批量删除云存储文件，超过 50 个时分批调用。
// 某一批失败时继续删后面的批次，最后把所有错误合在一起返回（errors.Join 是 Go 1.20 起的标准库函数）。
func (c *Client) DeleteFiles(ctx context.Context, fileIDs []string) error {
	var errs []error
	for start := 0; start < len(fileIDs); start += maxDeletePerCall {
		end := min(start+maxDeletePerCall, len(fileIDs))
		if err := c.deleteBatch(ctx, fileIDs[start:end]); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// deleteBatch 调一次删除接口，最多 50 个文件。
func (c *Client) deleteBatch(ctx context.Context, fileIDs []string) error {
	body := map[string]any{"env": c.envID, "fileid_list": fileIDs}
	var resp struct {
		ErrCode    int    `json:"errcode"`
		ErrMsg     string `json:"errmsg"`
		DeleteList []struct {
			FileID string `json:"fileid"`
			Status int    `json:"status"`
			ErrMsg string `json:"errmsg"`
		} `json:"delete_list"`
	}
	if err := c.post(ctx, "/tcb/batchdeletefile", body, &resp); err != nil {
		return err
	}
	if resp.ErrCode != 0 {
		return &APIError{Code: resp.ErrCode, Msg: resp.ErrMsg}
	}
	// 整体成功时，每个文件还有自己的结果；把失败的文件拼进错误信息，方便排查
	var failed []string
	for _, d := range resp.DeleteList {
		if d.Status != 0 {
			failed = append(failed, fmt.Sprintf("%s(%s)", d.FileID, d.ErrMsg))
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("部分文件删除失败: %v", failed)
	}
	return nil
}

// post 发一个 JSON POST 请求，并把响应 JSON 解析到 out。
func (c *Client) post(ctx context.Context, path string, in, out any) error {
	payload, err := json.Marshal(in)
	if err != nil {
		return fmt.Errorf("编码请求 %s: %w", path, err)
	}
	// NewRequestWithContext：ctx 被取消（比如服务正在关闭）时，请求会立刻中断
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("创建请求 %s: %w", path, err)
	}
	req.Header.Set("Content-Type", "application/json")

	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("请求 %s: %w", path, err)
	}
	defer res.Body.Close() // 不关闭响应体的话，底层连接没法复用，久了会耗尽连接
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("请求 %s: HTTP %d", path, res.StatusCode)
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("解析响应 %s: %w", path, err)
	}
	return nil
}
