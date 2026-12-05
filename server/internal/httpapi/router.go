// Package httpapi 是 HTTP 层：路由、中间件、把请求交给 service、把结果写成 JSON。
// 这一层不写业务规则，只做「HTTP ↔ Go 函数调用」的翻译。
package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"cat-keeper/server/internal/config"
	"cat-keeper/server/internal/localfile"
	"cat-keeper/server/internal/service"
)

// Deps 是路由需要的全部依赖，由 main 组装好再传进来。
// 这样做（依赖注入）的好处：测试时可以换成测试数据库或假的微信客户端。
type Deps struct {
	Cfg config.Config
	Log *slog.Logger
	Svc *service.Services
}

// NewRouter 组装 Gin 引擎并注册所有路由。
func NewRouter(d Deps) *gin.Engine {
	if !d.Cfg.IsDev() {
		gin.SetMode(gin.ReleaseMode) // 生产环境不打印 Gin 的调试信息
	}
	// gin.New() 不带任何默认中间件；日志、错误恢复用我们自己的版本
	r := gin.New()
	// 上传图片的接口：请求体上限是图片上限再加 64KB，留给 multipart 表单的分隔符和其他字段
	larger := map[string]int64{"/api/v1/files": localfile.MaxSize + 64<<10}
	// 顺序有讲究：RequestLog 在最外层，Recovery 把 panic 转成 500 之后，这次请求仍会被记进日志
	r.Use(RequestLog(d.Log), Recovery(d.Log), BodyLimit(64<<10, larger)) // 64<<10 = 64×1024 字节

	// 健康检查故意不查数据库：云托管会频繁调用它，每次都查库的话 MySQL 就没法休眠
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	h := &api{log: d.Log, svc: d.Svc}
	// w 是个小工具函数，少写一点重复的 wrap(d.Log, ...)
	w := func(fn handlerFunc) gin.HandlerFunc { return wrap(d.Log, fn) }

	// 本地存储的图片：不经过 Identity，因为小程序的 <image> 组件加载图片时带不了请求头（原因见 serveFile）
	r.GET(filesPath+":kind/:name", w(h.serveFile))

	// /login 不经过 Identity：调用它时小程序还没有 token，正是来拿 token 的
	r.POST("/api/v1/login", w(h.login))

	// 开启了微信登录（自建服务器模式）才认 token；云托管模式下 tokens 保持 nil，改认网关写入的 X-WX-OPENID。
	// 先声明接口类型的变量、再按条件赋值，没赋值时它就是 nil，中间件靠 tokens == nil 区分两种模式
	var tokens TokenVerifier
	if d.Cfg.WXLoginEnabled() {
		tokens = d.Svc.Users
	}

	// 所有业务接口都要先通过 Identity：知道「你是谁」
	v1 := r.Group("/api/v1", Identity(d.Cfg.Env, tokens, d.Log))
	v1.POST("/session", w(h.session))

	// 家庭相关接口要求「你已注册并且在某个家庭里」
	// 注意：小程序的 wx.request 和 callContainer 都不支持 PATCH 方法，所以修改类接口一律用 PUT
	m := v1.Group("", RequireMember(d.Svc.Users, d.Log))
	m.GET("/me", w(h.getMe))
	m.PUT("/me", w(h.updateMe))
	m.DELETE("/me", w(h.deleteMe))
	m.GET("/household", w(h.getHousehold))
	m.PUT("/household", w(h.updateHousehold))
	m.POST("/household/invites", w(h.createInvite))
	m.GET("/household/invites/:token", w(h.previewInvite))
	m.POST("/household/join", w(h.joinHousehold))
	m.DELETE("/household/members/:userId", w(h.removeMember))

	m.GET("/pets", w(h.listPets))
	m.POST("/pets", w(h.createPet))
	m.GET("/pets/:id", w(h.getPet))
	m.PUT("/pets/:id", w(h.updatePet))
	m.POST("/pets/:id/archive", w(h.archivePet))
	m.POST("/pets/:id/unarchive", w(h.unarchivePet))

	m.GET("/pets/:id/records", w(h.listRecords))
	m.POST("/pets/:id/records", w(h.createRecord))
	m.GET("/pets/:id/weights", w(h.listWeights))
	m.GET("/pets/:id/costs", w(h.getCosts))
	m.GET("/pets/:id/stats", w(h.getStats))
	m.GET("/records/:id", w(h.getRecord))
	m.PUT("/records/:id", w(h.updateRecord))
	m.DELETE("/records/:id", w(h.deleteRecord))
	m.GET("/hospitals", w(h.listHospitals))
	m.POST("/files", w(h.uploadFile))

	m.GET("/reminders", w(h.listReminders))
	m.POST("/reminders", w(h.createReminder))
	m.GET("/reminders/:id", w(h.getReminder))
	m.PUT("/reminders/:id", w(h.updateReminder))
	m.POST("/reminders/:id/done", w(h.doneReminder))
	m.POST("/reminders/:id/cancel", w(h.cancelReminder))

	m.GET("/subscriptions", w(h.getSubscription))
	m.POST("/subscriptions", w(h.acceptSubscription))

	m.GET("/messages", w(h.listMessages))
	m.GET("/messages/unread", w(h.unreadMessages))
	m.POST("/messages/read", w(h.readMessages))

	// 街猫全局共享：读取只要求微信身份，写入要求已注册，不要求家庭成员身份。
	v1.GET("/street-cats", w(h.listStreetCats))
	v1.GET("/street-cats/:id", w(h.getStreetCat))
	u := v1.Group("", RequireUser(d.Svc.Users, d.Log))
	u.POST("/street-cats", w(h.createStreetCat))
	u.PUT("/street-cats/:id", w(h.updateStreetCat))
	u.DELETE("/street-cats/:id", w(h.deleteStreetCat))

	return r
}
