package service

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"

	"cat-keeper/server/internal/apperr"
	"cat-keeper/server/internal/store"
	"cat-keeper/server/internal/testdb"
)

// testEnv 是集成测试的公共环境：业务服务、数据库连接、可以手动拨动的「当前时间」。
type testEnv struct {
	svc   *Services
	db    *gorm.DB
	now   *time.Time
	ctx   context.Context
	files *fakeFiles // 记录被要求删除的云文件
}

// newTestEnv 连上测试库并创建业务服务。当前时间固定为 2026-11-26 10:00（北京时间）。
func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	gdb := testdb.Open(t, "service")
	now := time.Date(2026, 11, 26, 2, 0, 0, 0, time.UTC)
	files := &fakeFiles{}
	svc := New(store.New(gdb), Options{
		// 闭包捕获的是变量 now 本身，测试里修改 *env.now，服务看到的时间也会跟着变
		Now:                func() time.Time { return now },
		WXEnvID:            "test-env",
		ReminderTemplateID: "tpl-1",
		Files:              files,
	})
	return &testEnv{svc: svc, db: gdb, now: &now, ctx: context.Background(), files: files}
}

// login 模拟一个用户首次进入小程序。
func (e *testEnv) login(t *testing.T, openid string) Actor {
	t.Helper()
	a, err := e.svc.Users.Bootstrap(e.ctx, openid)
	if err != nil {
		t.Fatalf("登录 %s: %v", openid, err)
	}
	return a
}

// resolve 重新解析身份，拿到最新的家庭和角色。
func (e *testEnv) resolve(t *testing.T, openid string) Actor {
	t.Helper()
	a, err := e.svc.Users.ResolveActor(e.ctx, openid)
	if err != nil {
		t.Fatalf("解析身份 %s: %v", openid, err)
	}
	return a
}

// count 统计某张表满足条件的行数。
func (e *testEnv) count(t *testing.T, table, where string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := e.db.Table(table).Where(where, args...).Count(&n).Error; err != nil {
		t.Fatalf("统计 %s: %v", table, err)
	}
	return n
}

// wantCode 断言错误是指定错误码的业务错误。
func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	ae, ok := apperr.As(err)
	if !ok || ae.Code != code {
		t.Fatalf("错误 = %v，期望错误码 %s", err, code)
	}
}

// mustOK 断言没有错误。
func mustOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("意外的错误: %v", err)
	}
}

// fakeFiles 是 FileDeleter 的假实现：只记下被要求删除的文件。
type fakeFiles struct {
	deleted []string
}

func (f *fakeFiles) DeleteFiles(ctx context.Context, ids []string) error {
	f.deleted = append(f.deleted, ids...)
	return nil
}
