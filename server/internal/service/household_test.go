package service

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"cat-keeper/server/internal/model"
	"cat-keeper/server/internal/store"
)

func TestInviteStatus(t *testing.T) {
	now := time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)
	used := uint64(9)
	a := Actor{UserID: 1, HouseholdID: 10}
	cases := []struct {
		name string
		inv  model.Invite
		want string
	}{
		{"有效", model.Invite{HouseholdID: 20, ExpiresAt: now.Add(time.Hour)}, InviteValid},
		{"刚好到期算过期", model.Invite{HouseholdID: 20, ExpiresAt: now}, InviteExpired},
		{"已被使用", model.Invite{HouseholdID: 20, ExpiresAt: now.Add(time.Hour), UsedBy: &used}, InviteUsed},
		{"已经在这个家庭里，优先于其他状态", model.Invite{HouseholdID: 10, ExpiresAt: now, UsedBy: &used}, InviteJoined},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := inviteStatus(&tc.inv, a, now); got != tc.want {
				t.Fatalf("状态 = %s，期望 %s", got, tc.want)
			}
		})
	}
}

func TestBootstrapConcurrent(t *testing.T) {
	env := newTestEnv(t)
	const n = 8
	actors := make([]Actor, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		// wg.Go（Go 1.25 起）= wg.Add(1) + go func(){ defer wg.Done() ... }()
		wg.Go(func() {
			actors[i], errs[i] = env.svc.Users.Bootstrap(env.ctx, "openid-concurrent")
		})
	}
	wg.Wait()

	for i := range n {
		mustOK(t, errs[i])
		if actors[i] != actors[0] {
			t.Fatalf("第 %d 个请求拿到了不同的身份：%+v vs %+v", i, actors[i], actors[0])
		}
	}
	if got := env.count(t, "users", "1 = 1"); got != 1 {
		t.Fatalf("用户数 = %d，期望 1", got)
	}
	if got := env.count(t, "households", "1 = 1"); got != 1 {
		t.Fatalf("家庭数 = %d，期望 1（并发首次登录不能建出多个家庭）", got)
	}
	if !actors[0].IsOwner() {
		t.Fatalf("新用户应该是自己家庭的主人：%+v", actors[0])
	}
}

func TestResolveUserID(t *testing.T) {
	env := newTestEnv(t)
	st := store.New(env.db)
	user := &model.User{OpenID: "registered-without-household"}
	mustOK(t, st.CreateUser(env.ctx, user))
	id, err := env.svc.Users.ResolveUserID(env.ctx, user.OpenID)
	mustOK(t, err)
	if id == 0 || id != user.ID {
		t.Fatalf("用户 ID = %d，期望 %d", id, user.ID)
	}
	_, err = env.svc.Users.ResolveActor(env.ctx, user.OpenID)
	wantCode(t, err, "NOT_REGISTERED")

	id, err = env.svc.Users.ResolveUserID(env.ctx, "not-registered")
	wantCode(t, err, "NOT_REGISTERED")
	if id != 0 {
		t.Fatalf("未注册用户 ID = %d，期望 0", id)
	}
	actor := env.login(t, "registered-with-household")
	id, err = env.svc.Users.ResolveUserID(env.ctx, "registered-with-household")
	mustOK(t, err)
	if id != actor.UserID {
		t.Fatalf("家庭成员用户 ID = %d，期望 %d", id, actor.UserID)
	}
	for table, want := range map[string]int64{"users": 2, "households": 1, "household_members": 1} {
		if got := env.count(t, table, "1 = 1"); got != want {
			t.Fatalf("%s 行数 = %d，期望 %d；身份解析不应隐式创建数据", table, got, want)
		}
	}
}

func TestJoinFlow(t *testing.T) {
	env := newTestEnv(t)
	owner := env.login(t, "owner")
	guest := env.login(t, "guest")

	inv, err := env.svc.Household.CreateInvite(env.ctx, owner)
	mustOK(t, err)
	if len(inv.Token) != 32 || !inv.ExpiresAt.Equal(env.now.Add(48*time.Hour)) {
		t.Fatalf("邀请不对：%+v", inv)
	}

	p, err := env.svc.Household.PreviewInvite(env.ctx, guest, inv.Token)
	mustOK(t, err)
	if p.Status != InviteValid || p.HouseholdName != defaultHouseholdName {
		t.Fatalf("预览不对：%+v", p)
	}

	mustOK(t, env.svc.Household.Join(env.ctx, guest, inv.Token))
	joined := env.resolve(t, "guest")
	if joined.HouseholdID != owner.HouseholdID || joined.Role != model.RoleMember {
		t.Fatalf("加入后身份不对：%+v", joined)
	}
	if got := env.count(t, "households", "id = ?", guest.HouseholdID); got != 0 {
		t.Fatal("加入者原来的空家庭应该被删掉")
	}

	// 同一个邀请不能再用
	third := env.login(t, "third")
	wantCode(t, env.svc.Household.Join(env.ctx, third, inv.Token), "INVITE_USED")

	// 已经在家庭里的人再看这个邀请，显示「已加入」
	p, err = env.svc.Household.PreviewInvite(env.ctx, joined, inv.Token)
	mustOK(t, err)
	if p.Status != InviteJoined {
		t.Fatalf("状态 = %s，期望 joined", p.Status)
	}
}

func TestJoinRules(t *testing.T) {
	env := newTestEnv(t)
	owner := env.login(t, "owner")

	t.Run("过期的邀请不能用", func(t *testing.T) {
		inv, err := env.svc.Household.CreateInvite(env.ctx, owner)
		mustOK(t, err)
		*env.now = env.now.Add(49 * time.Hour)
		defer func() { *env.now = env.now.Add(-49 * time.Hour) }()
		guest := env.login(t, "late-guest")
		wantCode(t, env.svc.Household.Join(env.ctx, guest, inv.Token), "INVITE_EXPIRED")
	})

	t.Run("自己家里已经有猫时不能加入", func(t *testing.T) {
		inv, err := env.svc.Household.CreateInvite(env.ctx, owner)
		mustOK(t, err)
		guest := env.login(t, "guest-with-cat")
		mustOK(t, env.db.Exec(
			"INSERT INTO pets (household_id, name, created_at, updated_at) VALUES (?, '咪咪', NOW(3), NOW(3))",
			guest.HouseholdID).Error)
		wantCode(t, env.svc.Household.Join(env.ctx, guest, inv.Token), "HAS_HOUSEHOLD_DATA")
		if got := env.count(t, "household_invites", "token = ? AND used_by IS NULL", inv.Token); got != 1 {
			t.Fatal("加入失败时邀请不应该被标记为已使用")
		}
	})

	t.Run("不存在的邀请", func(t *testing.T) {
		guest := env.login(t, "guest-404")
		wantCode(t, env.svc.Household.Join(env.ctx, guest, strings.Repeat("0", 32)), "INVITE_NOT_FOUND")
	})
}

func TestJoinRace(t *testing.T) {
	env := newTestEnv(t)
	owner := env.login(t, "owner")
	inv, err := env.svc.Household.CreateInvite(env.ctx, owner)
	mustOK(t, err)

	// 5 个人同时用同一个邀请，只能有一个人成功
	const n = 5
	guests := make([]Actor, n)
	for i := range n {
		guests[i] = env.login(t, fmt.Sprintf("racer-%d", i))
	}
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { errs[i] = env.svc.Household.Join(env.ctx, guests[i], inv.Token) })
	}
	wg.Wait()

	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
			continue
		}
		wantCode(t, err, "INVITE_USED")
	}
	if succeeded != 1 {
		t.Fatalf("成功加入 %d 人，期望正好 1 人", succeeded)
	}
	if got := env.count(t, "household_members", "household_id = ?", owner.HouseholdID); got != 2 {
		t.Fatalf("家庭成员数 = %d，期望 2", got)
	}
}

func TestMembers(t *testing.T) {
	env := newTestEnv(t)
	owner := env.login(t, "owner")
	inv, err := env.svc.Household.CreateInvite(env.ctx, owner)
	mustOK(t, err)
	mustOK(t, env.svc.Household.Join(env.ctx, env.login(t, "guest"), inv.Token))
	guest := env.resolve(t, "guest")

	wantCode(t, func() error { _, err := env.svc.Household.CreateInvite(env.ctx, guest); return err }(), "OWNER_ONLY")
	wantCode(t, env.svc.Household.RemoveMember(env.ctx, guest, owner.UserID), "OWNER_ONLY")
	wantCode(t, env.svc.Household.RemoveMember(env.ctx, owner, owner.UserID), "OWNER_CANNOT_LEAVE")

	// 称呼可以改，也可以清空；超过 16 个字不行
	mustOK(t, env.svc.Household.UpdateDisplayName(env.ctx, guest, "  妈妈 "))
	if got := env.resolve(t, "guest").DisplayName; got != "妈妈" {
		t.Fatalf("称呼 = %q，期望去掉空格后的「妈妈」", got)
	}
	mustOK(t, env.svc.Household.UpdateDisplayName(env.ctx, guest, ""))
	wantCode(t, env.svc.Household.UpdateDisplayName(env.ctx, guest, strings.Repeat("喵", 17)), "INVALID_ARGUMENT")

	d, err := env.svc.Household.Detail(env.ctx, owner)
	mustOK(t, err)
	if len(d.Members) != 2 || d.Members[0].UserID != owner.UserID {
		t.Fatalf("成员列表不对：%+v", d.Members)
	}

	// 主人移除家人后，家人的下一个请求就失效；重新登录会得到一个新的空家庭
	mustOK(t, env.svc.Household.RemoveMember(env.ctx, owner, guest.UserID))
	_, err = env.svc.Users.ResolveActor(env.ctx, "guest")
	wantCode(t, err, "NOT_REGISTERED")
	again := env.login(t, "guest")
	if again.HouseholdID == owner.HouseholdID || !again.IsOwner() {
		t.Fatalf("重新登录后应该在自己的新家庭里：%+v", again)
	}
	wantCode(t, env.svc.Household.RemoveMember(env.ctx, owner, guest.UserID), "MEMBER_NOT_FOUND")
}
