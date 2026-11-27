package wechat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// code2Session 是公网接口，要用 https 访问。
// 和 client.go 里的地址不是一回事：那个是云托管内网的「开放接口服务」，只有部署在云托管上才能用。
const sessionBaseURL = "https://api.weixin.qq.com"

// ErrInvalidCode 表示 code 无效、过期或者已经用过（errcode 40029、40163）。
// wx.login 拿到的 code 5 分钟内有效、只能用一次。调用方用 errors.Is 判断它，让小程序重新登录。
var ErrInvalidCode = errors.New("登录 code 无效或已使用")

// SessionClient 调微信的 code2Session 接口，用小程序 wx.login 拿到的 code 换 openid。
//
// 只在自建服务器模式下用：走云托管 callContainer 的请求，微信网关已经把 openid 写进了 X-WX-OPENID，不需要这一步。
// 这个接口要带 AppSecret，所以只能在服务器上调；AppSecret 不能出现在小程序代码里，否则谁都能拿去冒用你的小程序。
type SessionClient struct {
	appID   string
	secret  string
	baseURL string
	http    *http.Client
}

// NewSessionClient 创建客户端。appID、secret 在小程序后台「开发管理 → 开发设置」里查看和生成。
func NewSessionClient(appID, secret string) *SessionClient {
	return &SessionClient{
		appID:   appID,
		secret:  secret,
		baseURL: sessionBaseURL,
		http:    &http.Client{Timeout: 10 * time.Second},
	}
}

// Code2Session 返回 code 对应用户的 openid。
// 接口还会返回 session_key（解密手机号这类加密数据用的密钥），我们用不到，不保存也不往外传。
func (c *SessionClient) Code2Session(ctx context.Context, code string) (string, error) {
	// url.Values 负责把参数拼成 a=1&b=2，并对特殊字符做转义
	q := url.Values{}
	q.Set("appid", c.appID)
	q.Set("secret", c.secret)
	q.Set("js_code", code)
	q.Set("grant_type", "authorization_code")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/sns/jscode2session?"+q.Encode(), nil)
	if err != nil {
		// 这里的错误信息会带上整个地址（含 AppSecret），所以不往外传。地址是常量拼出来的，实际不会出错
		return "", errors.New("创建 code2Session 请求失败")
	}

	res, err := c.http.Do(req)
	if err != nil {
		// http.Client 返回的错误（*url.Error）会带上完整的请求地址，地址里有 AppSecret。
		// 只保留里面真正的原因（超时、连不上等），免得 AppSecret 跟着错误一起被写进日志
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return "", fmt.Errorf("请求 code2Session: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("请求 code2Session: HTTP %d", res.StatusCode)
	}

	var out struct {
		OpenID  string `json:"openid"`
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("解析 code2Session 响应: %w", err)
	}
	switch {
	case out.ErrCode == 40029 || out.ErrCode == 40163:
		// 一个 fmt.Errorf 里用两次 %w（Go 1.20 起支持）：
		// 调用方既能用 errors.Is 判断 ErrInvalidCode，也能用 errors.As 取出具体的错误码
		return "", fmt.Errorf("%w: %w", ErrInvalidCode, &APIError{Code: out.ErrCode, Msg: out.ErrMsg})
	case out.ErrCode != 0:
		return "", &APIError{Code: out.ErrCode, Msg: out.ErrMsg}
	case out.OpenID == "":
		return "", errors.New("code2Session 没有返回 openid")
	}
	return out.OpenID, nil
}
