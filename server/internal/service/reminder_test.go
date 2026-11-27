package service

import (
	"strings"
	"testing"

	"cat-keeper/server/internal/datex"
	"cat-keeper/server/internal/model"
	"cat-keeper/server/internal/store"
)

func TestReminderCreateAndNotifiedAt(t *testing.T) {
	env := newTestEnv(t)
	me := env.login(t, "owner")
	pet := env.newPet(t, me)
	today := datex.Today(*env.now)

	// 未来的提醒：等到那天再推，notified_at 为空；标题没填时用类型名
	future, err := env.svc.Reminders.Create(env.ctx, me, ReminderInput{PetID: pet.ID, Type: model.TypeVaccine, DueOn: today.AddDays(30)})
	mustOK(t, err)
	if future.NotifiedAt != nil || future.Title != "疫苗" || future.PetName != "福仔" || future.Status != model.ReminderPending {
		t.Fatalf("未来提醒不对：%+v", future)
	}

	// 今天到期的提醒：用户刚建，不用再推，直接标记已处理
	todayR, err := env.svc.Reminders.Create(env.ctx, me, ReminderInput{PetID: pet.ID, Type: model.TypeCheckup, Title: "年度体检", DueOn: today})
	mustOK(t, err)
	if todayR.NotifiedAt == nil {
		t.Fatal("今天到期的提醒应该直接标记为已处理推送")
	}

	// 校验
	for name, in := range map[string]ReminderInput{
		"没有日期":    {PetID: pet.ID, Type: model.TypeVaccine},
		"五年以后":    {PetID: pet.ID, Type: model.TypeVaccine, DueOn: today.AddYears(5).AddDays(1)},
		"一年以前":    {PetID: pet.ID, Type: model.TypeVaccine, DueOn: today.AddYears(-1).AddDays(-1)},
		"类型不认识":   {PetID: pet.ID, Type: "bath", DueOn: today},
		"标题超过50字": {PetID: pet.ID, Type: model.TypeVaccine, DueOn: today, Title: strings.Repeat("喵", 51)},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := env.svc.Reminders.Create(env.ctx, me, in)
			wantCode(t, err, "INVALID_ARGUMENT")
		})
	}

	// 别人家的猫不能建提醒（已归档的猫不能建提醒，在 TestPetArchiveAndAvatar 里测过）
	other := env.login(t, "other")
	_, err = env.svc.Reminders.Create(env.ctx, other, ReminderInput{PetID: pet.ID, Type: model.TypeVaccine, DueOn: today})
	wantCode(t, err, "PET_NOT_FOUND")
}

func TestRecordWithNextReminder(t *testing.T) {
	env := newTestEnv(t)
	me := env.login(t, "owner")
	pet := env.newPet(t, me)
	today := datex.Today(*env.now)

	in := env.validRecord()
	in.NextReminder = &ReminderDraft{DueOn: today.AddDays(90)}
	r, err := env.svc.Records.Create(env.ctx, me, pet.ID, in)
	mustOK(t, err)

	rows, err := env.svc.Reminders.List(env.ctx, me, "", nil)
	mustOK(t, err)
	if len(rows) != 1 {
		t.Fatalf("应该生成 1 条提醒，实际 %d 条", len(rows))
	}
	got := rows[0]
	if got.Type != model.TypeDewormInternal || got.Title != "体内驱虫" || got.SourceRecordID == nil || *got.SourceRecordID != r.ID {
		t.Fatalf("生成的提醒不对：%+v", got)
	}

	// 下次提醒不合法时，记录也不能存进去（同一个事务，要么都成功，要么都不存）
	in.NextReminder = &ReminderDraft{DueOn: today.AddYears(6)}
	_, err = env.svc.Records.Create(env.ctx, me, pet.ID, in)
	wantCode(t, err, "INVALID_ARGUMENT")
	if n := env.count(t, "health_records", "pet_id = ?", pet.ID); n != 1 {
		t.Fatalf("记录数 = %d，期望仍是 1", n)
	}

	// 删除记录后，提醒还在，但指向它的 id 被置空
	mustOK(t, env.svc.Records.Delete(env.ctx, me, r.ID))
	row, err := env.svc.Reminders.Get(env.ctx, me, got.ID)
	mustOK(t, err)
	if row.SourceRecordID != nil {
		t.Fatalf("删除记录后 source_record_id 应该为空：%+v", row)
	}
}

// 记一笔时顺带完成提醒：只完成这只猫还在待办的提醒；别的猫的、别人家的、已经取消的都不动；
// 同一个请求里新建的下次提醒也不受影响。
func TestRecordCompletesReminders(t *testing.T) {
	env := newTestEnv(t)
	me := env.login(t, "owner")
	other := env.login(t, "other")
	pet := env.newPet(t, me)
	in := validPet()
	in.Name = "小黑"
	sibling, err := env.svc.Pets.Create(env.ctx, me, in)
	mustOK(t, err)
	otherPet := env.newPet(t, other)
	today := datex.Today(*env.now)

	remind := func(a Actor, petID uint64) uint64 {
		t.Helper()
		r, err := env.svc.Reminders.Create(env.ctx, a, ReminderInput{PetID: petID, Type: model.TypeDewormInternal, DueOn: today.AddDays(20)})
		mustOK(t, err)
		return r.ID
	}
	early := remind(me, pet.ID) // 提前驱虫了，这条应该完成
	cancelled := remind(me, pet.ID)
	_, err = env.svc.Reminders.Cancel(env.ctx, me, cancelled)
	mustOK(t, err)
	siblingR := remind(me, sibling.ID)
	otherR := remind(other, otherPet.ID)

	rec := env.validRecord()
	rec.NextReminder = &ReminderDraft{DueOn: today.AddDays(90)}
	rec.DoneReminderIDs = []uint64{early, cancelled, siblingR, otherR}
	r, err := env.svc.Records.Create(env.ctx, me, pet.ID, rec)
	mustOK(t, err)

	get := func(a Actor, id uint64) *store.ReminderRow {
		t.Helper()
		row, err := env.svc.Reminders.Get(env.ctx, a, id)
		mustOK(t, err)
		return row
	}
	if row := get(me, early); row.Status != model.ReminderDone || row.DoneRecordID == nil || *row.DoneRecordID != r.ID {
		t.Fatalf("这只猫的待办提醒应该完成并关联新记录：%+v", row)
	}
	if row := get(me, cancelled); row.Status != model.ReminderCancelled || row.DoneRecordID != nil {
		t.Fatalf("已取消的提醒不应该被改成完成：%+v", row)
	}
	if row := get(me, siblingR); row.Status != model.ReminderPending {
		t.Fatalf("另一只猫的提醒不应该被完成：%+v", row)
	}
	if row := get(other, otherR); row.Status != model.ReminderPending {
		t.Fatalf("别人家的提醒不应该被完成：%+v", row)
	}

	// 同时新建的下次提醒还是待办
	rows, err := env.svc.Reminders.List(env.ctx, me, "", nil)
	mustOK(t, err)
	var next *store.ReminderRow
	for i := range rows {
		if rows[i].SourceRecordID != nil && *rows[i].SourceRecordID == r.ID {
			next = &rows[i]
		}
	}
	if next == nil || !next.DueOn.Equal(today.AddDays(90)) {
		t.Fatalf("应该有一条由新记录生成的待办提醒：%+v", rows)
	}

	// 一次最多完成 20 条
	rec.NextReminder = nil
	rec.DoneReminderIDs = make([]uint64, 21)
	_, err = env.svc.Records.Create(env.ctx, me, pet.ID, rec)
	wantCode(t, err, "INVALID_ARGUMENT")
}

func TestReminderLifecycle(t *testing.T) {
	env := newTestEnv(t)
	me := env.login(t, "owner")
	pet := env.newPet(t, me)
	today := datex.Today(*env.now)

	r, err := env.svc.Reminders.Create(env.ctx, me, ReminderInput{PetID: pet.ID, Type: model.TypeVaccine, DueOn: today.AddDays(10)})
	mustOK(t, err)

	// 改到今天：直接标记已处理；再改回未来：重新等待推送
	d := today
	row, err := env.svc.Reminders.Update(env.ctx, me, r.ID, ReminderPatch{DueOn: &d})
	mustOK(t, err)
	if row.NotifiedAt == nil {
		t.Fatal("改到今天后应该标记为已处理")
	}
	d = today.AddDays(3)
	title := "猫三联第二针"
	row, err = env.svc.Reminders.Update(env.ctx, me, r.ID, ReminderPatch{DueOn: &d, Title: &title})
	mustOK(t, err)
	if row.NotifiedAt != nil || row.Title != title || !row.DueOn.Equal(d) {
		t.Fatalf("改到未来后应该重新等待推送：%+v", row)
	}

	// 完成时关联新记录；别人家的记录不能关联
	rec, err := env.svc.Records.Create(env.ctx, me, pet.ID, RecordInput{Type: model.TypeVaccine, OccurredOn: today})
	mustOK(t, err)
	other := env.login(t, "other")
	otherPet := env.newPet(t, other)
	otherRec, err := env.svc.Records.Create(env.ctx, other, otherPet.ID, RecordInput{Type: model.TypeVaccine, OccurredOn: today})
	mustOK(t, err)
	_, err = env.svc.Reminders.Done(env.ctx, me, r.ID, &otherRec.ID)
	wantCode(t, err, "RECORD_NOT_FOUND")

	row, err = env.svc.Reminders.Done(env.ctx, me, r.ID, &rec.ID)
	mustOK(t, err)
	if row.Status != model.ReminderDone || row.DoneRecordID == nil || *row.DoneRecordID != rec.ID {
		t.Fatalf("完成后状态不对：%+v", row)
	}

	// 已完成的提醒不能再改、再完成、再取消
	_, err = env.svc.Reminders.Update(env.ctx, me, r.ID, ReminderPatch{Title: &title})
	wantCode(t, err, "REMINDER_CLOSED")
	_, err = env.svc.Reminders.Done(env.ctx, me, r.ID, nil)
	wantCode(t, err, "REMINDER_CLOSED")
	_, err = env.svc.Reminders.Cancel(env.ctx, me, r.ID)
	wantCode(t, err, "REMINDER_CLOSED")

	// 别人看不到也动不了
	_, err = env.svc.Reminders.Cancel(env.ctx, other, r.ID)
	wantCode(t, err, "REMINDER_NOT_FOUND")

	done, err := env.svc.Reminders.List(env.ctx, me, model.ReminderDone, nil)
	mustOK(t, err)
	if len(done) != 1 {
		t.Fatalf("已完成列表应该有 1 条，实际 %d 条", len(done))
	}
}

func TestReminderListAndArchive(t *testing.T) {
	env := newTestEnv(t)
	me := env.login(t, "owner")
	pet := env.newPet(t, me)
	today := datex.Today(*env.now)

	for _, days := range []int{40, -3, 10} {
		_, err := env.svc.Reminders.Create(env.ctx, me, ReminderInput{PetID: pet.ID, Type: model.TypeDewormExternal, DueOn: today.AddDays(days)})
		mustOK(t, err)
	}
	until := today.AddDays(30)
	rows, err := env.svc.Reminders.List(env.ctx, me, "", &until)
	mustOK(t, err)
	if len(rows) != 2 || !rows[0].DueOn.Equal(today.AddDays(-3)) || !rows[1].DueOn.Equal(today.AddDays(10)) {
		t.Fatalf("30 天内的提醒应该是逾期 3 天和 10 天后两条，按日期排序：%+v", rows)
	}

	// 归档猫咪会取消它的全部待办提醒
	_, err = env.svc.Pets.Archive(env.ctx, me, pet.ID)
	mustOK(t, err)
	rows, err = env.svc.Reminders.List(env.ctx, me, "", nil)
	mustOK(t, err)
	if len(rows) != 0 {
		t.Fatalf("归档后不应该还有待办提醒：%+v", rows)
	}
	cancelled, err := env.svc.Reminders.List(env.ctx, me, model.ReminderCancelled, nil)
	mustOK(t, err)
	if len(cancelled) != 3 {
		t.Fatalf("应该有 3 条被取消的提醒，实际 %d 条", len(cancelled))
	}
}

func TestSubscriptions(t *testing.T) {
	env := newTestEnv(t)
	me := env.login(t, "owner")

	_, err := env.svc.Subscriptions.Accept(env.ctx, me, "other-template")
	wantCode(t, err, "INVALID_ARGUMENT")

	for want := uint32(1); want <= 3; want++ {
		n, err := env.svc.Subscriptions.Accept(env.ctx, me, "tpl-1")
		mustOK(t, err)
		if n != want {
			t.Fatalf("第 %d 次授权后额度 = %d", want, n)
		}
	}
	// 额度有上限，刷接口也只能到 50
	for range 60 {
		_, err := env.svc.Subscriptions.Accept(env.ctx, me, "tpl-1")
		mustOK(t, err)
	}
	n, err := env.svc.Subscriptions.Accept(env.ctx, me, "tpl-1")
	mustOK(t, err)
	if n != 50 {
		t.Fatalf("额度 = %d，期望封顶 50", n)
	}

	// 「我的」页查额度：攒满的人是 50；没授权过的人是 0
	st, err := env.svc.Subscriptions.Status(env.ctx, me)
	mustOK(t, err)
	if !st.Enabled || st.Remaining != 50 || st.Max != 50 {
		t.Fatalf("额度状态不对：%+v", st)
	}
	st, err = env.svc.Subscriptions.Status(env.ctx, env.login(t, "newcomer"))
	mustOK(t, err)
	if !st.Enabled || st.Remaining != 0 {
		t.Fatalf("没授权过的人额度应该是 0：%+v", st)
	}
	// 服务端没配置提醒模板时不会推送，前端不显示额度
	off := &SubscriptionService{st: store.New(env.db), opt: Options{}}
	st, err = off.Status(env.ctx, me)
	mustOK(t, err)
	if st.Enabled {
		t.Fatalf("没配置模板时 Enabled 应该是 false：%+v", st)
	}
}
