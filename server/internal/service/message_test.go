package service

import (
	"fmt"
	"slices"
	"testing"

	"cat-keeper/server/internal/datex"
	"cat-keeper/server/internal/model"
	"cat-keeper/server/internal/store"
)

// inbox 返回 a 收到的消息内容，最新的在前。
func (e *testEnv) inbox(t *testing.T, a Actor) []string {
	t.Helper()
	page, err := e.svc.Messages.List(e.ctx, a, "", 50)
	mustOK(t, err)
	out := make([]string, 0, len(page.Items))
	for _, m := range page.Items {
		out = append(out, m.Content)
	}
	return out
}

// 家人动态：家人记了一笔、完成或取消了提醒，家里其他人收到消息，自己不收。
func TestFamilyFeed(t *testing.T) {
	env := newTestEnv(t)
	dad := env.login(t, "dad")
	mustOK(t, env.svc.Household.UpdateDisplayName(env.ctx, dad, "爸爸"))
	dad = env.resolve(t, "dad")
	mom := env.join(t, dad, "mom")
	mustOK(t, env.svc.Household.UpdateDisplayName(env.ctx, mom, "妈妈"))
	mom = env.resolve(t, "mom")
	pet := env.newPet(t, dad)
	today := datex.Today(*env.now)

	remind := func(typ string) uint64 {
		t.Helper()
		r, err := env.svc.Reminders.Create(env.ctx, dad, ReminderInput{PetID: pet.ID, Type: typ, DueOn: today.AddDays(10)})
		mustOK(t, err)
		return r.ID
	}
	deworm := remind(model.TypeDewormInternal)
	vaccine := remind(model.TypeVaccine)
	checkup := remind(model.TypeCheckup)

	// 妈妈记了一笔驱虫，同时完成了爸爸建的驱虫提醒
	in := env.validRecord()
	in.DoneReminderIDs = []uint64{deworm}
	rec, err := env.svc.Records.Create(env.ctx, mom, pet.ID, in)
	mustOK(t, err)
	if got := env.inbox(t, dad); !slices.Equal(got, []string{"妈妈给福仔记了一笔「体内驱虫」，完成了 1 条提醒"}) {
		t.Fatalf("爸爸收到的消息不对：%v", got)
	}
	if got := env.inbox(t, mom); len(got) != 0 {
		t.Fatalf("自己做的事不应该通知自己：%v", got)
	}

	// 爸爸取消一条、直接完成一条
	_, err = env.svc.Reminders.Cancel(env.ctx, dad, vaccine)
	mustOK(t, err)
	_, err = env.svc.Reminders.Done(env.ctx, dad, checkup, nil)
	mustOK(t, err)
	want := []string{"爸爸完成了福仔的提醒「体检」", "爸爸取消了福仔的提醒「疫苗」"}
	if got := env.inbox(t, mom); !slices.Equal(got, want) {
		t.Fatalf("妈妈收到的消息 = %v，期望 %v（最新的在前）", got, want)
	}

	// 未读数和标记已读
	n, err := env.svc.Messages.UnreadCount(env.ctx, mom)
	mustOK(t, err)
	if n != 2 {
		t.Fatalf("未读数 = %d，期望 2", n)
	}
	mustOK(t, env.svc.Messages.MarkAllRead(env.ctx, mom))
	if n, _ := env.svc.Messages.UnreadCount(env.ctx, mom); n != 0 {
		t.Fatalf("标记已读后未读数 = %d", n)
	}

	// 别人家看不到
	if got := env.inbox(t, env.login(t, "stranger")); len(got) != 0 {
		t.Fatalf("别人家看到了消息：%v", got)
	}

	// 删掉记录后，消息还在，但不再指向这条记录
	mustOK(t, env.svc.Records.Delete(env.ctx, mom, rec.ID))
	page, err := env.svc.Messages.List(env.ctx, dad, "", 10)
	mustOK(t, err)
	if len(page.Items) != 1 || page.Items[0].RecordID != nil {
		t.Fatalf("删除记录后消息里的 record_id 应该为空：%+v", page.Items)
	}

	// 家人被移出家庭后，他的消息一起删掉
	mustOK(t, env.svc.Household.RemoveMember(env.ctx, dad, mom.UserID))
	if n := env.count(t, "messages", "user_id = ?", mom.UserID); n != 0 {
		t.Fatalf("被移出家庭的人还剩 %d 条消息", n)
	}
}

// 消息按 id 倒序翻页：25 条、每页 10 条，翻 3 页正好全部拿到，不重复不遗漏。
func TestMessagePagination(t *testing.T) {
	env := newTestEnv(t)
	me := env.login(t, "owner")
	pet := env.newPet(t, me)
	msgs := make([]model.Message, 25)
	for i := range msgs {
		msgs[i] = model.Message{
			HouseholdID: me.HouseholdID, UserID: me.UserID, Kind: model.MessageReminderDue,
			Type: model.TypeVaccine, PetID: pet.ID, Content: fmt.Sprintf("第 %d 条", i),
		}
	}
	mustOK(t, store.New(env.db).CreateMessages(env.ctx, msgs))

	var got []uint64
	cursor := ""
	for {
		page, err := env.svc.Messages.List(env.ctx, me, cursor, 10)
		mustOK(t, err)
		for _, m := range page.Items {
			got = append(got, m.ID)
		}
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	if len(got) != 25 || !slices.IsSortedFunc(got, func(a, b uint64) int { return int(b) - int(a) }) {
		t.Fatalf("翻页结果不对（应该 25 条、id 从大到小）：%v", got)
	}
	_, err := env.svc.Messages.List(env.ctx, me, "abc", 10)
	wantCode(t, err, "INVALID_ARGUMENT")
}
