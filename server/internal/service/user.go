package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"cat-keeper/server/internal/apperr"
	"cat-keeper/server/internal/model"
	"cat-keeper/server/internal/store"
	"cat-keeper/server/internal/token"
	"cat-keeper/server/internal/wechat"
)

// 新用户默认家庭的名字。
const defaultHouseholdName = "我的家"

// token 的有效期。小程序每次启动都会重新登录，一个 token 只要撑过这一次使用；
// 过期了前端收到 401 也会自动重新登录，用户感觉不到。所以设得短一些：万一被截获，能冒用的时间也短。
const tokenTTL = 24 * time.Hour

// 微信的登录 code 是几十个字符的字符串，超过这个长度的一定不是，不用拿去调微信接口。
const maxCodeLen = 128

// errNotRegistered：查不到用户或成员关系。前端收到后会重新调 /session 再重试。
var errNotRegistered = apperr.Unauthorized("NOT_REGISTERED", "请先登录")

var (
	errLoginDisabled = apperr.NotImplemented("LOGIN_DISABLED", "服务器没有开启微信登录")
	errInvalidCode   = apperr.Unauthorized("LOGIN_CODE_INVALID", "微信登录失败，请重新打开小程序")
)

// CodeExchanger 用小程序 wx.login 拿到的 code 换 openid。由 wechat.SessionClient 实现，测试时换成假的。
type CodeExchanger interface {
	Code2Session(ctx context.Context, code string) (openid string, err error)
}

// UserService 负责「你是谁、你在哪个家庭」。
type UserService struct {
	st  *store.Store
	now func() time.Time
	// 下面两个只在开启了微信登录（自建服务器模式）时才有值
	login  CodeExchanger
	tokens *token.Signer
}

// ResolveUserID 只查已注册用户，不要求家庭成员身份，也不创建用户或家庭。
func (s *UserService) ResolveUserID(ctx context.Context, openid string) (uint64, error) {
	user, err := s.st.UserByOpenID(ctx, openid)
	if errors.Is(err, store.ErrNotFound) {
		return 0, errNotRegistered
	}
	if err != nil {
		return 0, fmt.Errorf("解析用户身份: %w", err)
	}
	return user.ID, nil
}

// ResolveActor 是每个请求都会走的身份解析：openid → 用户 + 家庭。
// 它实现了 httpapi.ActorResolver 接口（Go 的接口是隐式实现的，方法签名对上就行，不用写 implements）。
func (s *UserService) ResolveActor(ctx context.Context, openid string) (Actor, error) {
	row, err := s.st.ActorByOpenID(ctx, openid)
	if errors.Is(err, store.ErrNotFound) {
		return Actor{}, errNotRegistered
	}
	if err != nil {
		return Actor{}, fmt.Errorf("解析身份: %w", err)
	}
	return Actor{UserID: row.UserID, HouseholdID: row.HouseholdID, Role: row.Role, DisplayName: row.DisplayName}, nil
}

// Bootstrap 是 POST /session 的逻辑：按 openid 找或建用户；不属于任何家庭时新建一个默认家庭。
//
// 小程序启动时可能同时发出两个首次请求，两边都会走到「新建」。这里不加锁，而是靠唯一索引兜底：
// 插入冲突说明另一个请求已经建好了，本次回滚后重新查一次即可。
func (s *UserService) Bootstrap(ctx context.Context, openid string) (Actor, error) {
	user, err := s.findOrCreateUser(ctx, openid)
	if err != nil {
		return Actor{}, err
	}

	member, err := s.st.MemberByUser(ctx, user.ID)
	if err == nil {
		return newActor(member), nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return Actor{}, fmt.Errorf("查询成员关系: %w", err)
	}

	err = s.st.Tx(ctx, func(tx *store.Store) error {
		h := &model.Household{Name: defaultHouseholdName, OwnerUserID: user.ID}
		if err := tx.CreateHousehold(ctx, h); err != nil {
			return fmt.Errorf("创建家庭: %w", err)
		}
		m := &model.Member{HouseholdID: h.ID, UserID: user.ID, Role: model.RoleOwner, JoinedAt: s.now().UTC()}
		if err := tx.CreateMember(ctx, m); err != nil {
			return fmt.Errorf("创建家庭成员: %w", err)
		}
		member = m
		return nil
	})
	if errors.Is(err, store.ErrDuplicate) {
		// 并发的另一个请求已经建好了家庭；本次事务整体回滚（多建的家庭也撤销了），直接用已有的
		member, err = s.st.MemberByUser(ctx, user.ID)
	}
	if err != nil {
		return Actor{}, err
	}
	return newActor(member), nil
}

// LoginResult 是 Login 的结果：当前身份，和发给小程序的 token。
type LoginResult struct {
	Actor Actor
	Token string
}

// Login 是 POST /login 的逻辑（自建服务器模式）：用 wx.login 的 code 换出 openid，找或建用户和家庭，再签发 token。
// 小程序之后的请求都带上这个 token，Identity 中间件验过签名就知道是谁，不用每次都去问微信。
func (s *UserService) Login(ctx context.Context, code string) (LoginResult, error) {
	if s.login == nil {
		return LoginResult{}, errLoginDisabled
	}
	if code == "" || len(code) > maxCodeLen {
		return LoginResult{}, apperr.Invalid("登录 code 不正确")
	}
	openid, err := s.login.Code2Session(ctx, code)
	if errors.Is(err, wechat.ErrInvalidCode) {
		return LoginResult{}, errInvalidCode
	}
	if err != nil {
		return LoginResult{}, fmt.Errorf("用 code 换 openid: %w", err)
	}
	actor, err := s.Bootstrap(ctx, openid)
	if err != nil {
		return LoginResult{}, err
	}
	tok, _ := s.tokens.Issue(openid)
	return LoginResult{Actor: actor, Token: tok}, nil
}

// VerifyToken 校验 Login 签发的 token，返回其中的 openid。它实现了 httpapi.TokenVerifier 接口。
func (s *UserService) VerifyToken(tok string) (string, error) {
	if s.tokens == nil {
		return "", errLoginDisabled
	}
	return s.tokens.Verify(tok)
}

// findOrCreateUser 按 openid 找用户，找不到就建一个。
func (s *UserService) findOrCreateUser(ctx context.Context, openid string) (*model.User, error) {
	u, err := s.st.UserByOpenID(ctx, openid)
	if err == nil {
		return u, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("查询用户: %w", err)
	}

	u = &model.User{OpenID: openid}
	err = s.st.CreateUser(ctx, u)
	if errors.Is(err, store.ErrDuplicate) {
		// 并发请求刚刚建好了这个用户
		return s.st.UserByOpenID(ctx, openid)
	}
	if err != nil {
		return nil, fmt.Errorf("创建用户: %w", err)
	}
	return u, nil
}

// newActor 用成员记录构造 Actor。
func newActor(m *model.Member) Actor {
	return Actor{UserID: m.UserID, HouseholdID: m.HouseholdID, Role: m.Role, DisplayName: m.DisplayName}
}
