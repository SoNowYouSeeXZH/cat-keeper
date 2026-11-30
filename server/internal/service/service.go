package service

import (
	"log/slog"
	"time"

	"cat-keeper/server/internal/localfile"
	"cat-keeper/server/internal/repo"
	"cat-keeper/server/internal/store"
	"cat-keeper/server/internal/token"
)

// Options 是创建业务服务需要的配置和依赖。
type Options struct {
	// Now 返回当前时间。测试时换成固定时间，就能测「48 小时后邀请过期」这类逻辑而不用真的等。
	Now func() time.Time
	// WXEnvID 是云托管环境 ID，照片 fileID 必须以 cloud://环境ID. 开头。
	WXEnvID string
	// LocalFiles 是服务器本地存放图片的目录（还没开通云存储时用）。
	// 不为 nil 时可以上传图片，记录照片和头像也接受 local:// 开头的图片；为 nil 表示不开启。
	LocalFiles *localfile.Store
	// ReminderTemplateID 是订阅消息模板 ID，为空表示不接受订阅授权上报。
	ReminderTemplateID string
	// Files 负责删除云存储文件；为 nil 时只跳过删除。
	Files FileDeleter
	// Login 用 wx.login 的 code 换 openid（自建服务器模式），由 wechat.SessionClient 实现。
	// 为 nil 表示没开启微信登录：身份由云托管网关提供，POST /login 返回 LOGIN_DISABLED。
	Login CodeExchanger
	// TokenSecret 是签 token 的密钥，开启微信登录时必须配置（配置校验要求至少 32 个字符）。
	TokenSecret string
	Log         *slog.Logger
}

// Services 把各个业务模块放在一起，main 里创建一次，交给 HTTP 层使用。
type Services struct {
	Users         *UserService
	Household     *HouseholdService
	Pets          *PetService
	Records       *RecordService
	Reminders     *ReminderService
	Subscriptions *SubscriptionService
	Messages      *MessageService
	Files         *FileService
	StreetCats    *StreetCats
}

// New 创建全部业务服务。
func New(st *store.Store, opt Options) *Services {
	if opt.Now == nil {
		opt.Now = time.Now
	}
	if opt.Log == nil {
		opt.Log = slog.Default()
	}
	pets := &PetService{st: st, opt: opt}
	reminders := &ReminderService{st: st, opt: opt, pets: pets}
	users := &UserService{st: st, now: opt.Now, login: opt.Login}
	if opt.Login != nil {
		users.tokens = token.NewSigner(opt.TokenSecret, tokenTTL, opt.Now)
	}
	return &Services{
		Users:         users,
		Household:     &HouseholdService{st: st, now: opt.Now, opt: opt},
		Pets:          pets,
		Records:       &RecordService{st: st, opt: opt, pets: pets, reminders: reminders},
		Reminders:     reminders,
		Subscriptions: &SubscriptionService{st: st, opt: opt},
		Messages:      &MessageService{st: st, opt: opt},
		Files:         &FileService{opt: opt},
		StreetCats:    NewStreetCats(repo.NewStreetCats(st.DB())),
	}
}
