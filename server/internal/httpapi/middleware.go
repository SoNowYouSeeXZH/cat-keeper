package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"cat-keeper/server/internal/apperr"
	"cat-keeper/server/internal/config"
	"cat-keeper/server/internal/service"
)

// 存进 gin.Context 的键。用常量避免各处手写字符串时拼错。
const (
	ctxRequestID = "request_id"
	ctxOpenID    = "openid"
	ctxUserID    = "user_id"
	ctxActor     = "actor"
)

// RequestLog 给每个请求分配一个 ID，请求结束后打一行日志（方法、路由、状态码、耗时）。
// 出问题时，用户把响应头里的 X-Request-ID 发过来，就能在日志里找到对应的那次请求。
func RequestLog(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		id := newRequestID()
		c.Set(ctxRequestID, id)
		c.Header("X-Request-ID", id)

		c.Next() // 先执行后面的中间件和 handler，回来后再记日志

		// 云托管每隔几秒就探测一次健康检查，记下来只会刷屏
		if c.FullPath() == "/healthz" {
			return
		}
		attrs := []any{
			"request_id", id,
			"method", c.Request.Method,
			"route", c.FullPath(), // 用路由模板（/pets/:id）而不是实际路径，日志更好聚合
			"status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
		}
		// 只记内部用户 id，不记 openid：openid 属于用户个人信息，没必要出现在日志里
		if v, ok := c.Get(ctxActor); ok {
			attrs = append(attrs, "user_id", v.(service.Actor).UserID)
		}
		log.Info("请求", attrs...)
	}
}

// BodyLimit 限制请求体大小。普通接口只收 JSON，maxBytes（64KB）绰绰有余；上传图片的接口在 larger 里按路由单独放宽。
// 超过时读取请求体会出错，bindJSON 会返回 400。这样一个超大的请求就占不满服务器内存。
// 全局中间件里也能用 c.FullPath()：Gin 先匹配好路由，再依次执行中间件和 handler。
func BodyLimit(maxBytes int64, larger map[string]int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		limit := maxBytes
		if n, ok := larger[c.FullPath()]; ok {
			limit = n
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		c.Next()
	}
}

// Recovery 接住 handler 里的 panic，返回 500，而不是让整个进程崩掉。
func Recovery(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		// defer + recover 是 Go 里捕获 panic 的固定写法：函数退出前执行，recover() 拿到 panic 的值
		defer func() {
			if r := recover(); r != nil {
				log.Error("panic", "request_id", requestID(c), "panic", r, "stack", string(debug.Stack()))
				c.AbortWithStatusJSON(500, internalError)
			}
		}()
		c.Next()
	}
}

// TokenVerifier 校验 POST /login 签发的 token，返回其中的 openid。由 service.UserService 实现。
type TokenVerifier interface {
	VerifyToken(token string) (string, error)
}

// Identity 只回答「你是谁」。身份从哪里来，取决于部署方式：
//
//   - 云托管（tokens 为 nil）：走 callContainer 的请求，X-WX-OPENID 由微信网关写入，可以信任；
//     前提是云托管服务关闭了公网访问，否则任何人都能自己往 header 里写一个 openid。
//   - 自建服务器（开启了微信登录，tokens 不为 nil）：服务前面没有微信网关，X-WX-OPENID 谁都能伪造，一律不认；
//     只认 POST /login 签发的 token，放在请求头 Authorization: Bearer <token> 里。
//
// 本地开发没有微信网关，所以只在 dev 环境额外接受 X-Dev-OpenID 模拟身份，方便在开发者工具里切换用户。
func Identity(env string, tokens TokenVerifier, log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		var openid string
		if tokens == nil {
			openid = c.GetHeader("X-WX-OPENID")
		} else if bearer, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer "); ok {
			id, err := tokens.VerifyToken(bearer)
			if err != nil {
				// 过期或被改过的 token 直接拒绝，不再看其他 header；小程序收到 401 会重新登录
				writeError(c, log, apperr.Unauthorized("UNAUTHORIZED", "登录已过期，请重试"))
				return
			}
			openid = id
		}
		if openid == "" && env == config.EnvDev {
			openid = c.GetHeader("X-Dev-OpenID")
		}
		// openid 列是 VARCHAR(64)，超长的一定不是真的 openid
		if openid == "" || len(openid) > 64 {
			writeError(c, log, apperr.Unauthorized("UNAUTHORIZED", "缺少微信身份"))
			return
		}
		c.Set(ctxOpenID, openid)
		c.Next()
	}
}

// UserResolver 按 openid 查出已注册用户，不要求家庭成员身份。
type UserResolver interface {
	ResolveUserID(ctx context.Context, openid string) (uint64, error)
}

var errUserIdentity = apperr.Unauthorized("UNAUTHORIZED", "缺少有效用户身份")

// RequireUser 在 Identity 之后使用，只要求用户已注册。
func RequireUser(res UserResolver, log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		openid := c.GetString(ctxOpenID)
		if openid == "" {
			writeError(c, log, errUserIdentity)
			return
		}
		userID, err := res.ResolveUserID(c.Request.Context(), openid)
		if err != nil {
			writeError(c, log, err)
			return
		}
		if userID == 0 {
			writeError(c, log, errUserIdentity)
			return
		}
		c.Set(ctxUserID, userID)
		c.Next()
	}
}

// userIDOf 只读取 RequireUser 设置的非零用户 ID，缺失或类型不对时返回 401。
func userIDOf(c *gin.Context) (uint64, error) {
	value, _ := c.Get(ctxUserID)
	userID, ok := value.(uint64)
	if !ok || userID == 0 {
		return 0, errUserIdentity
	}
	return userID, nil
}

// ActorResolver 按 openid 查出当前用户和家庭。由 service 层实现；测试时可以换成假的实现。
// 接口定义在使用方（这里）而不是实现方，这是 Go 的常见做法：用到什么方法就声明什么方法。
type ActorResolver interface {
	ResolveActor(ctx context.Context, openid string) (service.Actor, error)
}

// RequireMember 要求请求者已经注册并且属于某个家庭，查到后把 Actor 放进上下文。
// 每次请求都重新查，所以成员被移出家庭后，下一个请求就会失效。
func RequireMember(res ActorResolver, log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, err := res.ResolveActor(c.Request.Context(), c.GetString(ctxOpenID))
		if err != nil {
			writeError(c, log, err)
			return
		}
		c.Set(ctxActor, actor)
		c.Next()
	}
}

// actorOf 取出 RequireMember 放进去的 Actor。只在挂了 RequireMember 的路由里调用。
func actorOf(c *gin.Context) service.Actor {
	return c.MustGet(ctxActor).(service.Actor)
}

// requestID 取出当前请求的 ID，没有时返回空字符串。
func requestID(c *gin.Context) string {
	return c.GetString(ctxRequestID)
}

// newRequestID 生成 16 位十六进制的随机请求 ID。
func newRequestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b) // crypto/rand 的 Read 在支持的系统上不会失败
	return hex.EncodeToString(b)
}
