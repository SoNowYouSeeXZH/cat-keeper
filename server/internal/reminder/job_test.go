package reminder

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"cat-keeper/server/internal/config"
	"cat-keeper/server/internal/datex"
	"cat-keeper/server/internal/model"
	"cat-keeper/server/internal/service"
	"cat-keeper/server/internal/store"
	"cat-keeper/server/internal/testdb"
	"cat-keeper/server/internal/wechat"
)

// fakeSender 记下发出的消息；fail 为 true 时假装发送失败。
// 有多个 goroutine 同时调用，所以用互斥锁保护。
type fakeSender struct {
	mu   sync.Mutex
	msgs []wechat.SubscribeMessage
	fail bool
}

func (f *fakeSender) SendSubscribe(ctx context.Context, msg wechat.SubscribeMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return errors.New("模拟发送失败")
	}
	f.msgs = append(f.msgs, msg)
	return nil
}

func (f *fakeSender) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.msgs)
}

var tpl = config.ReminderTemplate{ID: "tpl-1", KeyTitle: "thing1", KeyDate: "date2", KeyPet: "thing3"}

type fixture struct {
	ctx    context.Context
	svc    *service.Services
	st     *store.Store
	job    *Job
	sender *fakeSender
	now    *time.Time
}

// newFixture 准备测试环境。当前时间是北京时间 2026-11-26 10:00。
func newFixture(t *testing.T) *fixture {
	t.Helper()
	gdb := testdb.Open(t, "reminder")
	now := time.Date(2026, 11, 26, 2, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	st := store.New(gdb)
	svc := service.New(st, service.Options{Now: clock, WXEnvID: "test-env", ReminderTemplateID: tpl.ID})
	sender := &fakeSender{}
	job := NewJob(st, sender, tpl, "trial", slog.New(slog.NewTextHandler(io.Discard, nil)))
	job.now = clock
	return &fixture{ctx: context.Background(), svc: svc, st: st, job: job, sender: sender, now: &now}
}

// setup 建一个有两位成员的家庭和一只猫，返回主人、家人和猫。
func (f *fixture) setup(t *testing.T) (owner, member service.Actor, pet *model.Pet) {
	t.Helper()
	var err error
	owner, err = f.svc.Users.Bootstrap(f.ctx, "openid-owner")
	must(t, err)
	inv, err := f.svc.Household.CreateInvite(f.ctx, owner)
	must(t, err)
	guest, err := f.svc.Users.Bootstrap(f.ctx, "openid-member")
	must(t, err)
	must(t, f.svc.Household.Join(f.ctx, guest, inv.Token))
	member, err = f.svc.Users.ResolveActor(f.ctx, "openid-member")
	must(t, err)
	pet, err = f.svc.Pets.Create(f.ctx, owner, service.PetInput{Name: "福仔"})
	must(t, err)
	return owner, member, pet
}

// remindTomorrow 建一条明天到期的疫苗提醒。
func (f *fixture) remindTomorrow(t *testing.T, a service.Actor, petID uint64) {
	t.Helper()
	_, err := f.svc.Reminders.Create(f.ctx, a, service.ReminderInput{
		PetID: petID, Type: model.TypeVaccine, DueOn: datex.Today(*f.now).AddDays(1),
	})
	must(t, err)
}

// toTomorrowNineAM 把时钟拨到明天北京时间 9:00。
func (f *fixture) toTomorrowNineAM() {
	*f.now = time.Date(2026, 11, 27, 1, 0, 0, 0, time.UTC)
}

func (f *fixture) credit(t *testing.T, userID uint64) uint32 {
	t.Helper()
	n, err := f.st.Credit(f.ctx, userID, tpl.ID)
	must(t, err)
	return n
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("意外的错误: %v", err)
	}
}

func TestRunOnceSendsToMembersWithCredit(t *testing.T) {
	f := newFixture(t)
	owner, member, pet := f.setup(t)
	f.remindTomorrow(t, owner, pet.ID)
	_, err := f.svc.Subscriptions.Accept(f.ctx, owner, tpl.ID) // 只有主人授权过
	must(t, err)

	// 今天跑：提醒明天才到期，什么都不发
	sent, err := f.job.RunOnce(f.ctx)
	must(t, err)
	if sent != 0 {
		t.Fatalf("还没到期就发了 %d 条", sent)
	}

	f.toTomorrowNineAM()
	sent, err = f.job.RunOnce(f.ctx)
	must(t, err)
	if sent != 1 || f.sender.count() != 1 {
		t.Fatalf("应该只给有额度的主人发 1 条，实际 %d 条", sent)
	}
	msg := f.sender.msgs[0]
	if msg.ToUser != "openid-owner" || msg.Data["thing1"].Value != "疫苗" ||
		msg.Data["date2"].Value != "2026年11月27日" || msg.Data["thing3"].Value != "福仔" || msg.MiniprogramState != "trial" {
		t.Fatalf("消息内容不对：%+v", msg)
	}
	if f.credit(t, owner.UserID) != 0 || f.credit(t, member.UserID) != 0 {
		t.Fatal("主人的额度应该用掉，家人本来就没有额度")
	}

	// 同一天再跑一次（比如容器重启后补跑）：已经认领过，不会重复发
	sent, err = f.job.RunOnce(f.ctx)
	must(t, err)
	if sent != 0 || f.sender.count() != 1 {
		t.Fatalf("重复推送了：第二次发了 %d 条", sent)
	}
}

func TestRunOnceRefundsOnFailure(t *testing.T) {
	f := newFixture(t)
	owner, _, pet := f.setup(t)
	f.remindTomorrow(t, owner, pet.ID)
	_, err := f.svc.Subscriptions.Accept(f.ctx, owner, tpl.ID)
	must(t, err)

	f.sender.fail = true
	f.toTomorrowNineAM()
	sent, err := f.job.RunOnce(f.ctx)
	must(t, err) // 单条发送失败不算任务出错
	if sent != 0 {
		t.Fatalf("发送失败时不应该计数，实际 %d", sent)
	}
	if got := f.credit(t, owner.UserID); got != 1 {
		t.Fatalf("发送失败后额度应该退回，实际剩 %d", got)
	}
}

func TestRunOnceSkipsStaleReminders(t *testing.T) {
	f := newFixture(t)
	owner, _, pet := f.setup(t)
	f.remindTomorrow(t, owner, pet.ID)
	_, err := f.svc.Subscriptions.Accept(f.ctx, owner, tpl.ID)
	must(t, err)

	// 服务停了 10 天才启动：这条提醒已经过期 9 天，不再推送，但会被标记为已处理
	*f.now = f.now.Add(10 * 24 * time.Hour)
	sent, err := f.job.RunOnce(f.ctx)
	must(t, err)
	if sent != 0 || f.credit(t, owner.UserID) != 1 {
		t.Fatalf("过期太久的提醒不应该推送：发了 %d 条，额度剩 %d", sent, f.credit(t, owner.UserID))
	}
	rows, err := f.st.DueReminders(f.ctx, datex.Today(*f.now), 10)
	must(t, err)
	if len(rows) != 0 {
		t.Fatal("过期太久的提醒也要标记为已处理，否则每次都会被查出来")
	}
}

func TestRunOnceConcurrent(t *testing.T) {
	f := newFixture(t)
	owner, _, pet := f.setup(t)
	for range 5 {
		f.remindTomorrow(t, owner, pet.ID)
	}
	for range 10 {
		_, err := f.svc.Subscriptions.Accept(f.ctx, owner, tpl.ID)
		must(t, err)
	}

	// 模拟云托管扩容出 3 个实例，同时跑推送任务
	f.toTomorrowNineAM()
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if _, err := f.job.RunOnce(f.ctx); err != nil {
				t.Errorf("RunOnce: %v", err)
			}
		})
	}
	wg.Wait()
	if got := f.sender.count(); got != 5 {
		t.Fatalf("5 条提醒应该正好发 5 条消息，实际 %d 条", got)
	}
	if got := f.credit(t, owner.UserID); got != 5 {
		t.Fatalf("10 次额度用掉 5 次，应该剩 5，实际 %d", got)
	}
}

func TestRunOnceWithoutTemplate(t *testing.T) {
	f := newFixture(t)
	owner, member, pet := f.setup(t)
	f.remindTomorrow(t, owner, pet.ID)
	f.job.tpl = config.ReminderTemplate{} // 没配置模板

	f.toTomorrowNineAM()
	sent, err := f.job.RunOnce(f.ctx)
	must(t, err)
	if sent != 0 || f.sender.count() != 0 {
		t.Fatal("没配置模板时不应该推送微信通知")
	}
	// 站内消息照样发给每个家人，提醒也标记为已处理，第二天不会再发一遍
	for _, a := range []service.Actor{owner, member} {
		if got := f.messages(t, a); len(got) != 1 || got[0] != "福仔的「疫苗」今天到期" {
			t.Fatalf("用户 %d 的站内消息不对：%v", a.UserID, got)
		}
	}
	rows, err := f.st.DueReminders(f.ctx, datex.Today(*f.now), 10)
	must(t, err)
	if len(rows) != 0 {
		t.Fatal("发过站内消息的提醒应该标记为已处理")
	}
}

// 站内消息不需要订阅额度：没授权过的家人也能收到；逾期的写「已经逾期 N 天」；半年前的旧消息会被清理。
func TestRunOnceCreatesMessages(t *testing.T) {
	f := newFixture(t)
	owner, member, pet := f.setup(t)
	f.remindTomorrow(t, owner, pet.ID)
	old := model.Message{
		HouseholdID: owner.HouseholdID, UserID: owner.UserID, Kind: model.MessageReminderDue,
		Type: model.TypeVaccine, PetID: pet.ID, Content: "半年多以前的消息",
		CreatedAt: f.now.AddDate(0, 0, -messageKeepDays-1),
	}
	must(t, f.st.CreateMessages(f.ctx, []model.Message{old}))

	// 服务停了两天：提醒到期后的第 3 天才跑到，算逾期 2 天
	*f.now = f.now.Add(3 * 24 * time.Hour)
	_, err := f.job.RunOnce(f.ctx)
	must(t, err)
	for _, a := range []service.Actor{owner, member} {
		if got := f.messages(t, a); len(got) != 1 || got[0] != "福仔的「疫苗」已经逾期 2 天" {
			t.Fatalf("用户 %d 的站内消息不对：%v", a.UserID, got)
		}
	}
}

// messages 返回 a 收到的站内消息内容，最新的在前。
func (f *fixture) messages(t *testing.T, a service.Actor) []string {
	t.Helper()
	page, err := f.svc.Messages.List(f.ctx, a, "", 50)
	must(t, err)
	out := make([]string, 0, len(page.Items))
	for _, m := range page.Items {
		out = append(out, m.Content)
	}
	return out
}

func TestNextRun(t *testing.T) {
	cases := []struct {
		name string
		now  time.Time
		want string
	}{
		{"北京时间 8:30，当天 9 点", time.Date(2026, 11, 26, 0, 30, 0, 0, time.UTC), "2026-11-26 09:00"},
		{"正好 9 点，算第二天", time.Date(2026, 11, 26, 1, 0, 0, 0, time.UTC), "2026-11-27 09:00"},
		{"北京时间 23:00，跨月到下个月 1 号", time.Date(2026, 11, 30, 15, 0, 0, 0, time.UTC), "2026-12-01 09:00"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := nextRun(tc.now).In(datex.Shanghai).Format("2006-01-02 15:04"); got != tc.want {
				t.Fatalf("nextRun = %s，期望 %s", got, tc.want)
			}
		})
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("福仔", 20); got != "福仔" {
		t.Fatalf("没超长时原样返回，实际 %q", got)
	}
	got := truncate("一二三四五六七八九十一二三四五六七八九十一二", 20)
	if got != "一二三四五六七八九十一二三四五六七八九…" || len([]rune(got)) != 20 {
		t.Fatalf("截断结果 %q", got)
	}
}
