package service

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"cat-keeper/server/internal/datex"
	"cat-keeper/server/internal/model"
	"cat-keeper/server/internal/store"
)

// join 让 openid 对应的新用户用 owner 发出的邀请加入 owner 的家庭，返回加入后的身份。
func (e *testEnv) join(t *testing.T, owner Actor, openid string) Actor {
	t.Helper()
	inv, err := e.svc.Household.CreateInvite(e.ctx, owner)
	mustOK(t, err)
	mustOK(t, e.svc.Household.Join(e.ctx, e.login(t, openid), inv.Token))
	return e.resolve(t, openid)
}

func TestRenameHousehold(t *testing.T) {
	env := newTestEnv(t)
	owner := env.login(t, "owner")
	member := env.join(t, owner, "member")

	mustOK(t, env.svc.Household.Rename(env.ctx, owner, "  福仔的家 "))
	d, err := env.svc.Household.Detail(env.ctx, member)
	mustOK(t, err)
	if d.Household.Name != "福仔的家" {
		t.Fatalf("家庭名称 = %q，期望去掉空格后的「福仔的家」", d.Household.Name)
	}
	wantCode(t, env.svc.Household.Rename(env.ctx, member, "改个名"), "OWNER_ONLY")
	wantCode(t, env.svc.Household.Rename(env.ctx, owner, "   "), "INVALID_ARGUMENT")
	wantCode(t, env.svc.Household.Rename(env.ctx, owner, strings.Repeat("喵", 33)), "INVALID_ARGUMENT")
}

// 普通家人注销：只删自己的账号和额度，他记的记录留在家里。
func TestDeleteAccountMember(t *testing.T) {
	env := newTestEnv(t)
	owner := env.login(t, "owner")
	pet := env.newPet(t, owner)
	member := env.join(t, owner, "member")
	_, err := env.svc.Records.Create(env.ctx, member, pet.ID, env.validRecord())
	mustOK(t, err)
	_, err = env.svc.Subscriptions.Accept(env.ctx, member, "tpl-1")
	mustOK(t, err)

	mustOK(t, env.svc.Household.DeleteAccount(env.ctx, member))

	_, err = env.svc.Users.ResolveActor(env.ctx, "member")
	wantCode(t, err, "NOT_REGISTERED")
	if n := env.count(t, "users", "id = ?", member.UserID); n != 0 {
		t.Fatal("用户行应该被删除")
	}
	if n := env.count(t, "subscribe_credits", "user_id = ?", member.UserID); n != 0 {
		t.Fatal("推送额度应该被删除")
	}
	if n := env.count(t, "health_records", "pet_id = ?", pet.ID); n != 1 {
		t.Fatalf("家人记的记录应该留在家里，实际剩 %d 条", n)
	}
	d, err := env.svc.Household.Detail(env.ctx, owner)
	mustOK(t, err)
	if len(d.Members) != 1 || !env.resolve(t, "owner").IsOwner() {
		t.Fatalf("家里应该只剩主人：%+v", d.Members)
	}

	// 再用同一个微信进来，是一个全新的用户和家庭
	again := env.login(t, "member")
	if again.UserID == member.UserID || again.HouseholdID == owner.HouseholdID || !again.IsOwner() {
		t.Fatalf("注销后重新进入应该是新用户、新家庭：%+v", again)
	}
}

// 主人注销而家里还有人：主人转给最早加入的家人，猫留给家里，原主人发过的邀请作废、他的消息删掉。
func TestDeleteAccountOwnerTransfers(t *testing.T) {
	env := newTestEnv(t)
	owner := env.login(t, "owner")
	pet := env.newPet(t, owner)
	*env.now = env.now.Add(time.Hour)
	first := env.join(t, owner, "first")
	*env.now = env.now.Add(time.Hour)
	second := env.join(t, owner, "second")
	pending, err := env.svc.Household.CreateInvite(env.ctx, owner) // 还没人用过的邀请
	mustOK(t, err)
	// 后加入的家人记了一笔：主人和最早加入的家人各收到一条消息
	_, err = env.svc.Records.Create(env.ctx, second, pet.ID, env.validRecord())
	mustOK(t, err)

	mustOK(t, env.svc.Household.DeleteAccount(env.ctx, owner))

	if n := env.count(t, "messages", "user_id = ?", owner.UserID); n != 0 {
		t.Fatalf("注销的人还剩 %d 条消息", n)
	}
	if n := env.count(t, "messages", "user_id = ?", first.UserID); n != 1 {
		t.Fatalf("留在家里的人的消息不应该被删，实际剩 %d 条", n)
	}
	newOwner := env.resolve(t, "first")
	if !newOwner.IsOwner() || newOwner.HouseholdID != owner.HouseholdID {
		t.Fatalf("最早加入的家人应该成为主人：%+v", newOwner)
	}
	if env.resolve(t, "second").IsOwner() {
		t.Fatal("后加入的家人不应该成为主人")
	}
	me, err := env.svc.Household.Me(env.ctx, newOwner)
	mustOK(t, err)
	if me.Household.OwnerUserID != first.UserID {
		t.Fatalf("家庭表里的主人 = %d，期望 %d", me.Household.OwnerUserID, first.UserID)
	}
	if n := env.count(t, "household_invites", "created_by = ?", owner.UserID); n != 0 {
		t.Fatalf("原主人发过的邀请应该全部删除，还剩 %d 条", n)
	}
	wantCode(t, env.svc.Household.Join(env.ctx, env.login(t, "late"), pending.Token), "INVITE_NOT_FOUND")
	_, err = env.svc.Pets.Get(env.ctx, second, pet.ID)
	mustOK(t, err)
	_, err = env.svc.Household.CreateInvite(env.ctx, newOwner)
	mustOK(t, err)
}

// 家里最后一个人注销：整个家庭的数据都删除，云存储里的照片和头像也删掉；别的家庭不受影响。
func TestDeleteAccountLastMemberPurges(t *testing.T) {
	env := newTestEnv(t)
	me := env.login(t, "owner")
	other := env.login(t, "other")
	avatar := "cloud://test-env.x/avatars/fuzai.jpg"
	in := validPet()
	in.AvatarFileID = avatar
	pet, err := env.svc.Pets.Create(env.ctx, me, in)
	mustOK(t, err)
	rec := env.validRecord()
	rec.Photos = []string{photo("a"), photo("b")}
	rec.NextReminder = &ReminderDraft{DueOn: datex.Today(*env.now).AddDays(30)}
	r, err := env.svc.Records.Create(env.ctx, me, pet.ID, rec)
	mustOK(t, err)
	_, err = env.svc.Household.CreateInvite(env.ctx, me)
	mustOK(t, err)
	otherPet := env.newPet(t, other)
	_, err = env.svc.Records.Create(env.ctx, other, otherPet.ID, env.validRecord())
	mustOK(t, err)
	mustOK(t, store.New(env.db).CreateMessages(env.ctx, []model.Message{{
		HouseholdID: me.HouseholdID, UserID: me.UserID, Kind: model.MessageReminderDue,
		Type: model.TypeVaccine, PetID: pet.ID, Content: "福仔的「疫苗」今天到期",
	}}))

	mustOK(t, env.svc.Household.DeleteAccount(env.ctx, me))

	for _, table := range []string{"household_members", "household_invites", "pets", "health_records", "reminders", "messages"} {
		if n := env.count(t, table, "household_id = ?", me.HouseholdID); n != 0 {
			t.Errorf("%s 还剩 %d 行", table, n)
		}
	}
	if n := env.count(t, "households", "id = ?", me.HouseholdID); n != 0 {
		t.Error("家庭应该被删除")
	}
	if n := env.count(t, "record_photos", "record_id = ?", r.ID); n != 0 {
		t.Errorf("照片行还剩 %d 行", n)
	}
	if n := env.count(t, "users", "id = ?", me.UserID); n != 0 {
		t.Error("用户行应该被删除")
	}
	got := slices.Clone(env.files.deleted)
	want := []string{photo("a"), photo("b"), avatar}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("删除的云文件 = %v，期望 %v", got, want)
	}

	// 别人家的数据还在
	if n := env.count(t, "health_records", "household_id = ?", other.HouseholdID); n != 1 {
		t.Fatalf("别人家的记录被删了，还剩 %d 条", n)
	}
}

// 两个人同时注销：排队执行，后一个人看到家里只剩自己，就把家庭数据删干净，不会留下没人能访问的家庭。
func TestDeleteAccountConcurrent(t *testing.T) {
	env := newTestEnv(t)
	owner := env.login(t, "owner")
	env.newPet(t, owner)
	member := env.join(t, owner, "member")

	actors := []Actor{owner, member}
	errs := make([]error, len(actors))
	var wg sync.WaitGroup
	for i, a := range actors {
		wg.Go(func() { errs[i] = env.svc.Household.DeleteAccount(env.ctx, a) })
	}
	wg.Wait()

	for _, err := range errs {
		mustOK(t, err)
	}
	if n := env.count(t, "households", "id = ?", owner.HouseholdID); n != 0 {
		t.Fatal("两个人都注销后，家庭应该被删除")
	}
	if n := env.count(t, "pets", "household_id = ?", owner.HouseholdID); n != 0 {
		t.Fatalf("家庭的猫还剩 %d 只", n)
	}
	if n := env.count(t, "users", "openid IN ?", []string{"owner", "member"}); n != 0 {
		t.Fatalf("还剩 %d 个用户", n)
	}
}

// 家人点「退出」时恰好被转成了主人（原主人刚注销）：退出不生效，家庭不会变成没有主人。
func TestLeaveAfterBecomingOwner(t *testing.T) {
	env := newTestEnv(t)
	owner := env.login(t, "owner")
	member := env.join(t, owner, "member") // 这个身份是注销前解析的，角色还是 member

	mustOK(t, env.svc.Household.DeleteAccount(env.ctx, owner))
	wantCode(t, env.svc.Household.RemoveMember(env.ctx, member, member.UserID), "MEMBERSHIP_CHANGED")
	if got := env.resolve(t, "member"); !got.IsOwner() || got.HouseholdID != owner.HouseholdID {
		t.Fatalf("家人应该还在家里并且是主人：%+v", got)
	}
}
