package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"cat-keeper/server/internal/apperr"
	"cat-keeper/server/internal/config"
	"cat-keeper/server/internal/service"
)

// 测试里不需要看日志，丢进 io.Discard
var discardLog = slog.New(slog.NewTextHandler(io.Discard, nil))

func init() {
	gin.SetMode(gin.TestMode) // 测试时不打印 Gin 的调试信息
}

// fakeResolver 是 ActorResolver 的假实现：返回预先设定的结果，不连数据库。
type fakeResolver struct {
	actor service.Actor
	err   error
}

func (f fakeResolver) ResolveActor(ctx context.Context, openid string) (service.Actor, error) {
	return f.actor, f.err
}

// newTestEngine 组装一个只带指定中间件的引擎，路由 /t 返回 openid 和 actor 的用户 id。
func newTestEngine(handlers ...gin.HandlerFunc) *gin.Engine {
	r := gin.New()
	r.Use(RequestLog(discardLog), Recovery(discardLog))
	handlers = append(handlers, func(c *gin.Context) {
		resp := gin.H{"openid": c.GetString(ctxOpenID)}
		if v, ok := c.Get(ctxActor); ok {
			resp["user_id"] = v.(service.Actor).UserID
		}
		c.JSON(http.StatusOK, resp)
	})
	r.GET("/t", handlers...)
	return r
}

// do 发一个 GET /t 请求，返回状态码和解析后的 JSON。
func do(t *testing.T, r http.Handler, header map[string]string) (int, map[string]any) {
	t.Helper() // 断言失败时，报错行号指向调用 do 的地方，而不是这里
	req := httptest.NewRequest(http.MethodGet, "/t", nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是 JSON: %q", w.Body.String())
	}
	return w.Code, body
}

// fakeVerifier 是 TokenVerifier 的假实现：只有「good」是有效 token，对应 openid「wx-1」。
type fakeVerifier struct{}

func (fakeVerifier) VerifyToken(tok string) (string, error) {
	if tok == "good" {
		return "wx-1", nil
	}
	return "", errors.New("token 无效")
}

func TestIdentity(t *testing.T) {
	// 表驱动测试：把多组「输入 → 期望」写成一张表，循环执行。Go 里很常见的写法。
	// tokens 为 nil 是云托管模式，为 fakeVerifier 是开启了微信登录的自建服务器模式
	cases := []struct {
		name       string
		env        string
		tokens     TokenVerifier
		header     map[string]string
		wantStatus int
		wantOpenID string
	}{
		{"生产环境读云托管注入的 openid", config.EnvProd, nil, map[string]string{"X-WX-OPENID": "wx-1"}, 200, "wx-1"},
		{"生产环境忽略开发用的 header", config.EnvProd, nil, map[string]string{"X-Dev-OpenID": "dev-1"}, 401, ""},
		{"开发环境接受开发用的 header", config.EnvDev, nil, map[string]string{"X-Dev-OpenID": "dev-1"}, 200, "dev-1"},
		{"两个都有时以云托管的为准", config.EnvDev, nil, map[string]string{"X-WX-OPENID": "wx-1", "X-Dev-OpenID": "dev-1"}, 200, "wx-1"},
		{"没有身份返回 401", config.EnvDev, nil, nil, 401, ""},
		{"超长 openid 返回 401", config.EnvProd, nil, map[string]string{"X-WX-OPENID": strings.Repeat("a", 65)}, 401, ""},

		{"自建服务器：带有效 token", config.EnvProd, fakeVerifier{}, map[string]string{"Authorization": "Bearer good"}, 200, "wx-1"},
		{"自建服务器：token 无效", config.EnvProd, fakeVerifier{}, map[string]string{"Authorization": "Bearer bad"}, 401, ""},
		{"自建服务器：不是 Bearer 格式", config.EnvProd, fakeVerifier{}, map[string]string{"Authorization": "good"}, 401, ""},
		{"自建服务器：不认 X-WX-OPENID", config.EnvProd, fakeVerifier{}, map[string]string{"X-WX-OPENID": "wx-2"}, 401, ""},
		{"自建服务器开发环境：没 token 时接受开发用的 header", config.EnvDev, fakeVerifier{}, map[string]string{"X-Dev-OpenID": "dev-1"}, 200, "dev-1"},
		{"自建服务器开发环境：token 无效时不退回开发用的 header", config.EnvDev, fakeVerifier{},
			map[string]string{"Authorization": "Bearer bad", "X-Dev-OpenID": "dev-1"}, 401, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, body := do(t, newTestEngine(Identity(tc.env, tc.tokens, discardLog)), tc.header)
			if status != tc.wantStatus {
				t.Fatalf("状态码 = %d，期望 %d，响应 %v", status, tc.wantStatus, body)
			}
			if tc.wantStatus == 200 && body["openid"] != tc.wantOpenID {
				t.Fatalf("openid = %v，期望 %q", body["openid"], tc.wantOpenID)
			}
			if tc.wantStatus == 401 && body["code"] != "UNAUTHORIZED" {
				t.Fatalf("错误码 = %v，期望 UNAUTHORIZED", body["code"])
			}
		})
	}
}

func TestRequireMember(t *testing.T) {
	identity := Identity(config.EnvProd, nil, discardLog)
	header := map[string]string{"X-WX-OPENID": "wx-1"}

	t.Run("查到成员时放进上下文", func(t *testing.T) {
		r := newTestEngine(identity, RequireMember(fakeResolver{actor: service.Actor{UserID: 42}}, discardLog))
		status, body := do(t, r, header)
		if status != 200 || body["user_id"] != float64(42) { // JSON 数字解析成 float64
			t.Fatalf("状态码 %d，响应 %v", status, body)
		}
	})

	t.Run("没注册时返回业务错误", func(t *testing.T) {
		notRegistered := apperr.Unauthorized("NOT_REGISTERED", "请先登录")
		r := newTestEngine(identity, RequireMember(fakeResolver{err: notRegistered}, discardLog))
		status, body := do(t, r, header)
		if status != 401 || body["code"] != "NOT_REGISTERED" {
			t.Fatalf("状态码 %d，响应 %v", status, body)
		}
	})
}

type userResolverFunc func(context.Context, string) (uint64, error)

func (f userResolverFunc) ResolveUserID(ctx context.Context, openid string) (uint64, error) {
	return f(ctx, openid)
}

func TestRequireUser(t *testing.T) {
	cases := []struct {
		name       string
		openid     string
		userID     uint64
		err        error
		wantStatus int
		wantCode   string
	}{
		{"已注册用户", "wx-1", 42, nil, 200, ""},
		{"缺少身份", "", 42, nil, 401, "UNAUTHORIZED"},
		{"未注册用户", "wx-1", 0, apperr.Unauthorized("NOT_REGISTERED", "请先登录"), 401, "NOT_REGISTERED"},
		{"零用户ID", "wx-1", 0, nil, 401, "UNAUTHORIZED"},
		{"查询失败", "wx-1", 0, errors.New("查询失败"), 500, "INTERNAL"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called, reached := false, false
			res := userResolverFunc(func(ctx context.Context, openid string) (uint64, error) {
				called = true
				if ctx == nil || openid != tc.openid {
					t.Fatalf("身份解析参数不对：ctx=%v，openid=%q", ctx, openid)
				}
				return tc.userID, tc.err
			})
			r := gin.New()
			r.Use(RequestLog(discardLog), Recovery(discardLog))
			r.GET("/t", func(c *gin.Context) {
				c.Set(ctxOpenID, tc.openid)
			}, RequireUser(res, discardLog), wrap(discardLog, func(c *gin.Context) error {
				reached = true
				if _, ok := c.Get(ctxActor); ok {
					t.Fatal("RequireUser 不应设置家庭 Actor")
				}
				id, err := userIDOf(c)
				if err != nil {
					return err
				}
				c.JSON(200, gin.H{"user_id": id})
				return nil
			}))
			status, body := do(t, r, nil)
			if status != tc.wantStatus {
				t.Fatalf("状态码 %d，响应 %v", status, body)
			}
			if called != (tc.openid != "") || reached != (tc.wantStatus == 200) {
				t.Fatalf("解析调用=%v，handler执行=%v", called, reached)
			}
			if tc.wantStatus == 200 && body["user_id"] != float64(tc.userID) {
				t.Fatalf("用户 ID 不对：%v", body)
			}
			if tc.wantCode != "" && body["code"] != tc.wantCode {
				t.Fatalf("错误码 = %v，期望 %s", body["code"], tc.wantCode)
			}
		})
	}
}

func TestUserIDOf(t *testing.T) {
	cases := []struct {
		name       string
		value      any
		wantStatus int
	}{
		{"非零用户ID", uint64(42), 200},
		{"上下文缺失", nil, 401},
		{"零用户ID", uint64(0), 401},
		{"类型不正确", "42", 401},
		{"不接受int类型", 42, 401},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newTestEngine(func(c *gin.Context) {
				// 即使存在家庭 Actor，也不能代替专用用户 ID。
				c.Set(ctxActor, service.Actor{UserID: 99})
				if tc.value != nil {
					c.Set(ctxUserID, tc.value)
				}
			}, wrap(discardLog, func(c *gin.Context) error {
				id, err := userIDOf(c)
				if err == nil && id != 42 {
					t.Fatalf("用户 ID = %d，期望 42", id)
				}
				return err
			}))
			status, body := do(t, r, nil)
			if status != tc.wantStatus || (status == 401 && body["code"] != "UNAUTHORIZED") {
				t.Fatalf("状态码 %d，响应 %v", status, body)
			}
		})
	}
}

func TestStreetCatHandlersRequireUserID(t *testing.T) {
	a := &api{log: discardLog}
	for name, handler := range map[string]handlerFunc{
		"create": a.createStreetCat,
		"update": a.updateStreetCat,
		"delete": a.deleteStreetCat,
	} {
		t.Run(name, func(t *testing.T) {
			status, body := do(t, newTestEngine(wrap(discardLog, handler)), nil)
			if status != 401 || body["code"] != "UNAUTHORIZED" {
				t.Fatalf("缺少用户上下文应返回401，不应panic：状态码 %d，响应 %v", status, body)
			}
		})
	}
}

func TestWriteError(t *testing.T) {
	t.Run("业务错误按原样返回，包装过也能识别", func(t *testing.T) {
		r := newTestEngine(wrap(discardLog, func(c *gin.Context) error {
			return errors.Join(errors.New("外层"), apperr.NotFound("PET_NOT_FOUND", "猫咪不存在"))
		}))
		status, body := do(t, r, nil)
		if status != 404 || body["code"] != "PET_NOT_FOUND" || body["message"] != "猫咪不存在" {
			t.Fatalf("状态码 %d，响应 %v", status, body)
		}
	})

	t.Run("未知错误返回 500 且不泄露细节", func(t *testing.T) {
		r := newTestEngine(wrap(discardLog, func(c *gin.Context) error {
			return errors.New("dial tcp 10.0.0.1:3306: connection refused")
		}))
		status, body := do(t, r, nil)
		if status != 500 || body["code"] != "INTERNAL" {
			t.Fatalf("状态码 %d，响应 %v", status, body)
		}
		if strings.Contains(body["message"].(string), "3306") {
			t.Fatalf("错误细节泄露给了前端：%v", body["message"])
		}
	})
}

func TestRecovery(t *testing.T) {
	r := newTestEngine(func(c *gin.Context) { panic("意外") })
	status, body := do(t, r, nil)
	if status != 500 || body["code"] != "INTERNAL" {
		t.Fatalf("状态码 %d，响应 %v", status, body)
	}
}
