// Package config 把环境变量读成一个结构体，启动时一次性读好并校验。
//
// 为什么用环境变量：云托管在控制台里配置环境变量，本地用 .env 文件加载，
// 这样代码里不会出现数据库密码之类的敏感信息。
package config

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
)

// 两种运行环境。dev 会放宽身份校验（接受 X-Dev-OpenID），所以没配置时默认按 prod 处理，宁可更严格。
const (
	EnvDev  = "dev"
	EnvProd = "prod"
)

// Config 是整个服务的配置。
type Config struct {
	Env  string // dev 或 prod
	Port int    // HTTP 监听端口

	MySQLAddress  string // host:port
	MySQLUsername string
	MySQLPassword string
	MySQLDatabase string

	WXEnvID          string           // 云托管环境 ID：校验照片 fileID 前缀、删除云存储文件
	Reminder         ReminderTemplate // 「待办提醒」订阅消息模板
	MiniprogramState string           // 点开订阅消息时打开哪个版本：developer / trial / formal

	// UploadDir 是本地图片存储目录：还没开通云存储、用自己的电脑当服务器时，照片和头像存在这里。
	// 为空表示不开启。dev 环境不配置时默认是 data/uploads（相对启动目录，一般是 server/）
	UploadDir string

	// 微信登录，用在自建服务器模式（比如用自己的电脑当服务器给体验版用）：
	// 小程序用 wx.login 拿到 code，服务器拿 AppID + AppSecret 调 code2Session 换出 openid，再签发 token。
	// 部署到云托管时不用配：callContainer 的请求里，微信网关已经带上了 openid。
	WXAppID       string
	WXAppSecret   string
	SessionSecret string // 签 token 的密钥
}

// SESSION_SECRET 的最短长度。密钥太短可能被暴力猜出来，猜出来就能给任何 openid 伪造 token。
const minSessionSecretLen = 32

// ReminderTemplate 描述订阅消息模板：模板 ID 和三个字段名。
// 不同模板的字段名不一样（thing1、date2……），做成配置后换模板不用改代码。
type ReminderTemplate struct {
	ID       string
	KeyTitle string
	KeyDate  string
	KeyPet   string
}

// Enabled 表示是否配置了模板。没配置时只记录提醒，不推送。
func (t ReminderTemplate) Enabled() bool { return t.ID != "" }

// IsDev 判断是否本地开发环境。
func (c Config) IsDev() bool { return c.Env == EnvDev }

// WXLoginEnabled 判断是否开启了微信登录（自建服务器模式）。配置了 AppSecret 就算开启。
// 开启后不再信任 X-WX-OPENID：服务前面没有微信网关，谁都能往请求里写这个 header。
func (c Config) WXLoginEnabled() bool { return c.WXAppSecret != "" }

// 库名会直接拼进 CREATE DATABASE 语句（这条语句不支持 ? 占位符），
// 所以只允许字母、数字、下划线，杜绝 SQL 注入。
var dbNamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

// Load 读取并校验配置。返回的错误会一次列出所有问题，方便一次改完。
func Load() (Config, error) {
	var problems []error

	cfg := Config{
		Env:           getenv("APP_ENV", EnvProd),
		MySQLAddress:  os.Getenv("MYSQL_ADDRESS"),
		MySQLUsername: os.Getenv("MYSQL_USERNAME"),
		MySQLPassword: os.Getenv("MYSQL_PASSWORD"),
		MySQLDatabase: getenv("MYSQL_DATABASE", "cat_keeper"),
		WXEnvID:       os.Getenv("WX_ENV_ID"),
		Reminder: ReminderTemplate{
			ID:       os.Getenv("WX_REMINDER_TEMPLATE_ID"),
			KeyTitle: getenv("WX_REMINDER_KEY_TITLE", "thing1"),
			KeyDate:  getenv("WX_REMINDER_KEY_DATE", "date2"),
			KeyPet:   getenv("WX_REMINDER_KEY_PET", "thing3"),
		},
		MiniprogramState: getenv("WX_MINIPROGRAM_STATE", "formal"),
		UploadDir:        os.Getenv("UPLOAD_DIR"),
		WXAppID:          os.Getenv("WX_APPID"),
		WXAppSecret:      os.Getenv("WX_APPSECRET"),
		SessionSecret:    os.Getenv("SESSION_SECRET"),
	}

	if cfg.Env != EnvDev && cfg.Env != EnvProd {
		problems = append(problems, fmt.Errorf("APP_ENV 只能是 dev 或 prod，现在是 %q", cfg.Env))
	}
	// 本地开发默认开启本地图片存储，不用额外配置。云托管（prod）上默认不开：容器重启后本地文件就没了，要用云存储
	if cfg.UploadDir == "" && cfg.Env == EnvDev {
		cfg.UploadDir = "data/uploads"
	}

	portText := getenv("PORT", "8080")
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		problems = append(problems, fmt.Errorf("PORT 不是合法端口：%q", portText))
	}
	cfg.Port = port

	if cfg.MySQLAddress == "" {
		problems = append(problems, errors.New("缺少 MYSQL_ADDRESS"))
	}
	if cfg.MySQLUsername == "" {
		problems = append(problems, errors.New("缺少 MYSQL_USERNAME"))
	}
	if !dbNamePattern.MatchString(cfg.MySQLDatabase) {
		problems = append(problems, fmt.Errorf("MYSQL_DATABASE 只能包含字母、数字、下划线：%q", cfg.MySQLDatabase))
	}

	switch cfg.MiniprogramState {
	case "developer", "trial", "formal":
	default:
		problems = append(problems, fmt.Errorf("WX_MINIPROGRAM_STATE 只能是 developer、trial、formal：%q", cfg.MiniprogramState))
	}

	// 配置了 AppSecret 就表示开启微信登录，另外两项也必须配上
	if cfg.WXLoginEnabled() {
		if cfg.WXAppID == "" {
			problems = append(problems, errors.New("配置了 WX_APPSECRET 时还要配置 WX_APPID"))
		}
		if len(cfg.SessionSecret) < minSessionSecretLen {
			problems = append(problems, fmt.Errorf("SESSION_SECRET 至少要 %d 个字符，可以用 openssl rand -hex 32 生成", minSessionSecretLen))
		}
	}

	// errors.Join 把多个错误合成一个；一个错误都没有时返回 nil
	return cfg, errors.Join(problems...)
}

// getenv 读环境变量，没设置或为空字符串时用默认值。
func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
