package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"cat-keeper/server/internal/store"
	"cat-keeper/server/internal/token"
	"cat-keeper/server/internal/wechat"
)

// fakeExchanger 是 CodeExchanger 的假实现：code「code-dad」换出 openid「wx-dad」；
// 「broken」模拟微信接口出错；其他 code 当作无效。
type fakeExchanger struct{}

func (fakeExchanger) Code2Session(ctx context.Context, code string) (string, error) {
	if name, ok := strings.CutPrefix(code, "code-"); ok {
		return "wx-" + name, nil
	}
	if code == "broken" {
		return "", &wechat.APIError{Code: -1, Msg: "system error"}
	}
	return "", fmt.Errorf("假的微信接口: %w", wechat.ErrInvalidCode)
}

func TestLogin(t *testing.T) {
	env := newTestEnv(t)

	// 没开启微信登录时（云托管模式）不能用 /login
	_, err := env.svc.Users.Login(env.ctx, "code-dad")
	wantCode(t, err, "LOGIN_DISABLED")

	svc := New(store.New(env.db), Options{
		Now:         func() time.Time { return *env.now },
		Login:       fakeExchanger{},
		TokenSecret: strings.Repeat("k", 32),
	})
	users := svc.Users

	t.Run("登录后建好用户和家庭，token 能验出 openid", func(t *testing.T) {
		res, err := users.Login(env.ctx, "code-dad")
		mustOK(t, err)
		if res.Actor.Role != "owner" || res.Token == "" {
			t.Fatalf("登录结果不对：%+v", res)
		}
		openid, err := users.VerifyToken(res.Token)
		if err != nil || openid != "wx-dad" {
			t.Fatalf("VerifyToken = %q, %v", openid, err)
		}

		// 再登录一次还是同一个用户、同一个家庭
		again, err := users.Login(env.ctx, "code-dad")
		mustOK(t, err)
		if again.Actor.UserID != res.Actor.UserID || again.Actor.HouseholdID != res.Actor.HouseholdID {
			t.Fatalf("同一个人重复登录变成了别人：%+v / %+v", res.Actor, again.Actor)
		}
	})

	t.Run("code 有问题", func(t *testing.T) {
		_, err := users.Login(env.ctx, "")
		wantCode(t, err, "INVALID_ARGUMENT")
		_, err = users.Login(env.ctx, strings.Repeat("a", maxCodeLen+1))
		wantCode(t, err, "INVALID_ARGUMENT")
		_, err = users.Login(env.ctx, "used-code")
		wantCode(t, err, "LOGIN_CODE_INVALID")
	})

	t.Run("微信接口出错时返回内部错误，不当作 code 无效", func(t *testing.T) {
		_, err := users.Login(env.ctx, "broken")
		var apiErr *wechat.APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("错误 = %v，期望包着微信的错误", err)
		}
	})

	t.Run("token 一天后过期", func(t *testing.T) {
		res, err := users.Login(env.ctx, "code-mom")
		mustOK(t, err)
		*env.now = env.now.Add(tokenTTL)
		if _, err := users.VerifyToken(res.Token); !errors.Is(err, token.ErrExpired) {
			t.Fatalf("VerifyToken 错误 = %v，期望 ErrExpired", err)
		}
	})
}
