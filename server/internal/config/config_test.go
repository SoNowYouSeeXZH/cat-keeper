package config

import (
	"strings"
	"testing"
)

// 微信登录相关的三项配置：只配 AppSecret 时，另外两项缺了要报错，而不是悄悄用一个空密钥签 token。
func TestLoadWXLogin(t *testing.T) {
	// 先把其他配置固定下来（t.Setenv 在测试结束后会自动恢复原值），免得受本机环境变量影响
	t.Setenv("APP_ENV", "dev")
	t.Setenv("PORT", "8090")
	t.Setenv("MYSQL_ADDRESS", "127.0.0.1:3307")
	t.Setenv("MYSQL_USERNAME", "root")
	t.Setenv("MYSQL_DATABASE", "cat_keeper")
	t.Setenv("WX_MINIPROGRAM_STATE", "trial")

	key := strings.Repeat("k", minSessionSecretLen)
	cases := []struct {
		name                         string
		appID, appSecret, sessionKey string
		wantErr, wantEnabled         bool
	}{
		{"都不配：不开启", "", "", "", false, false},
		{"三项都配：开启", "wx-app", "secret", key, false, true},
		{"缺 AppID", "", "secret", key, true, true},
		{"缺签名密钥", "wx-app", "secret", "", true, true},
		{"签名密钥太短", "wx-app", "secret", key[1:], true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("WX_APPID", tc.appID)
			t.Setenv("WX_APPSECRET", tc.appSecret)
			t.Setenv("SESSION_SECRET", tc.sessionKey)
			cfg, err := Load()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Load 错误 = %v，期望出错：%v", err, tc.wantErr)
			}
			if cfg.WXLoginEnabled() != tc.wantEnabled {
				t.Fatalf("WXLoginEnabled = %v，期望 %v", cfg.WXLoginEnabled(), tc.wantEnabled)
			}
		})
	}
}

// 本地图片存储目录：dev 不配置时有默认值，prod 不配置就不开启，配置了就用配置的
func TestLoadUploadDir(t *testing.T) {
	t.Setenv("PORT", "8090")
	t.Setenv("MYSQL_ADDRESS", "127.0.0.1:3307")
	t.Setenv("MYSQL_USERNAME", "root")
	t.Setenv("MYSQL_DATABASE", "cat_keeper")
	t.Setenv("WX_MINIPROGRAM_STATE", "trial")
	t.Setenv("WX_APPSECRET", "")

	cases := []struct{ env, dir, want string }{
		{"dev", "", "data/uploads"},
		{"prod", "", ""},
		{"prod", "/srv/uploads", "/srv/uploads"},
	}
	for _, tc := range cases {
		t.Setenv("APP_ENV", tc.env)
		t.Setenv("UPLOAD_DIR", tc.dir)
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.UploadDir != tc.want {
			t.Fatalf("APP_ENV=%s、UPLOAD_DIR=%q 时 UploadDir = %q，期望 %q", tc.env, tc.dir, cfg.UploadDir, tc.want)
		}
	}
}
