// Package token 签发和校验登录凭证（token）。
//
// 用在自建服务器模式：小程序用 wx.login 拿到的 code 换到 openid 后，服务器发一个 token，
// 之后的每个请求都在 Authorization 头里带上它，服务器验一下签名就知道「你是谁」，不用每次都去问微信。
//
// token 的格式是「内容.签名」，两段都是 base64url 编码：
//   - 内容：JSON {"sub": openid, "exp": 过期时间的 Unix 秒数}；
//   - 签名：用服务器密钥对「内容」这段字符串算的 HMAC-SHA256。
//
// 内容只是编码、没有加密，谁都能解开来看；但没有密钥就算不出对应的签名，
// 所以客户端改不了里面的 openid 和过期时间，也伪造不了别人的 token。
// 这和 JWT 的 HS256 是同一个思路，只是省掉了 JWT 的头部、只支持这一种算法。
package token

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// 校验失败的两种原因。调用方一般不用区分，统一当作「没登录」处理。
var (
	ErrInvalid = errors.New("token 无效")
	ErrExpired = errors.New("token 已过期")
)

// claims 是 token 里的内容。字段名用短的，token 也短一点。
type claims struct {
	Sub string `json:"sub"` // openid
	Exp int64  `json:"exp"` // 过期时间，Unix 秒
}

// Signer 用同一个密钥签发和校验 token。
type Signer struct {
	key []byte
	ttl time.Duration
	now func() time.Time
}

// NewSigner 创建 Signer。ttl 是 token 的有效期；now 返回当前时间，测试时可以换成固定时间。
func NewSigner(secret string, ttl time.Duration, now func() time.Time) *Signer {
	return &Signer{key: []byte(secret), ttl: ttl, now: now}
}

// b64 是不带填充的 URL 安全 base64：结果里只有字母、数字、- 和 _，放进 HTTP 头不用再转义。
var b64 = base64.RawURLEncoding

// Issue 给 openid 签发一个 token，同时返回它的过期时间。
func (s *Signer) Issue(openid string) (string, time.Time) {
	exp := s.now().Add(s.ttl)
	// 结构体里只有字符串和整数，json.Marshal 不会出错，所以忽略它的错误
	payload, _ := json.Marshal(claims{Sub: openid, Exp: exp.Unix()})
	body := b64.EncodeToString(payload)
	return body + "." + b64.EncodeToString(s.sign(body)), exp
}

// Verify 校验 token，通过时返回其中的 openid。
func (s *Signer) Verify(tok string) (string, error) {
	// strings.Cut 按第一个「.」切成前后两段；没有「.」时 ok 为 false
	body, sig, ok := strings.Cut(tok, ".")
	if !ok {
		return "", ErrInvalid
	}
	got, err := b64.DecodeString(sig)
	if err != nil {
		return "", ErrInvalid
	}
	// 先验签名、再解析内容：签名不对的内容是别人随便写的，不值得去解析。
	// hmac.Equal 是「常量时间」比较：耗时和两个签名从第几个字节开始不同无关，
	// 攻击者没法靠测量响应时间，一个字节一个字节地猜出正确的签名。
	if !hmac.Equal(got, s.sign(body)) {
		return "", ErrInvalid
	}
	payload, err := b64.DecodeString(body)
	if err != nil {
		return "", ErrInvalid
	}
	var c claims
	if err := json.Unmarshal(payload, &c); err != nil || c.Sub == "" {
		return "", ErrInvalid
	}
	if !s.now().Before(time.Unix(c.Exp, 0)) {
		return "", ErrExpired
	}
	return c.Sub, nil
}

// sign 用密钥对内容算 HMAC-SHA256。
func (s *Signer) sign(body string) []byte {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte(body)) // 哈希的 Write 永远不会返回错误
	return m.Sum(nil)
}
