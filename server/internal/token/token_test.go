package token

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func TestIssueAndVerify(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	s := NewSigner(testSecret, time.Hour, func() time.Time { return now })

	tok, exp := s.Issue("openid-1")
	if !exp.Equal(now.Add(time.Hour)) {
		t.Fatalf("过期时间 = %v，期望一小时后", exp)
	}
	got, err := s.Verify(tok)
	if err != nil || got != "openid-1" {
		t.Fatalf("Verify = %q, %v", got, err)
	}
}

// 各种伪造、篡改、格式错误的 token 都要被拒绝。
func TestVerifyRejects(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	s := NewSigner(testSecret, time.Hour, clock)
	tok, _ := s.Issue("openid-1")
	body, sig, _ := strings.Cut(tok, ".")

	// 把内容换成别人的 openid，签名还用原来的
	forged, _ := json.Marshal(claims{Sub: "openid-2", Exp: now.Add(time.Hour).Unix()})
	// 用另一个密钥签出来的 token
	other, _ := NewSigner("another-secret-another-secret-xx", time.Hour, clock).Issue("openid-1")
	// 内容不是 JSON，但签名是用正确密钥算的：签名通过后解析内容也要能挡住
	junkBody := b64.EncodeToString([]byte("not json"))
	junk := junkBody + "." + b64.EncodeToString(s.sign(junkBody))

	cases := []struct{ name, tok string }{
		{"空字符串", ""},
		{"只有内容没有签名", body},
		{"签名不是 base64", body + ".!!!"},
		{"多了一段", tok + ".x"},
		{"改了内容", b64.EncodeToString(forged) + "." + sig},
		{"别的密钥签的", other},
		{"内容不是 JSON", junk},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := s.Verify(tc.tok); !errors.Is(err, ErrInvalid) {
				t.Fatalf("Verify 错误 = %v，期望 ErrInvalid", err)
			}
		})
	}
}

func TestVerifyExpired(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	// 闭包捕获的是变量 now 本身，后面修改 now，Signer 看到的时间也跟着变
	s := NewSigner(testSecret, time.Hour, func() time.Time { return now })
	tok, _ := s.Issue("openid-1")

	now = now.Add(59 * time.Minute)
	if _, err := s.Verify(tok); err != nil {
		t.Fatalf("还没过期：%v", err)
	}
	now = now.Add(time.Minute) // 正好到期也算过期
	if _, err := s.Verify(tok); !errors.Is(err, ErrExpired) {
		t.Fatalf("Verify 错误 = %v，期望 ErrExpired", err)
	}
}
