package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"cat-keeper/server/internal/apperr"
	"cat-keeper/server/internal/datex"
	"cat-keeper/server/internal/model"
	"cat-keeper/server/internal/store"
)

var (
	errReminderNotFound = apperr.NotFound("REMINDER_NOT_FOUND", "提醒不存在")
	errReminderClosed   = apperr.Conflict("REMINDER_CLOSED", "这个提醒已经完成或取消了")
)

// ReminderService 负责提醒。
type ReminderService struct {
	st   *store.Store
	opt  Options
	pets *PetService
}

// ReminderInput 是新建提醒的表单。
type ReminderInput struct {
	PetID uint64
	Type  string
	Title string
	DueOn datex.Date
}

// ReminderPatch 是修改提醒的内容。字段为 nil 表示不改它（这里没有「清空」的需求，用指针就够了）。
type ReminderPatch struct {
	Title *string
	DueOn *datex.Date
}

// ReminderDraft 是新建记录时顺带填写的「下次提醒」，类型和猫跟记录一致。
type ReminderDraft struct {
	DueOn datex.Date
	Title string // 为空时用类型的中文名
}

// List 列出家庭的提醒。status 为空时默认看待办；until 不为 nil 时只看到期日不晚于它的。
func (s *ReminderService) List(ctx context.Context, a Actor, status string, until *datex.Date) ([]store.ReminderRow, error) {
	switch status {
	case "":
		status = model.ReminderPending
	case model.ReminderPending, model.ReminderDone, model.ReminderCancelled:
	default:
		return nil, apperr.Invalid("提醒状态不正确")
	}
	rows, err := s.st.RemindersOf(ctx, a.HouseholdID, status, until)
	if err != nil {
		return nil, fmt.Errorf("查询提醒: %w", err)
	}
	return rows, nil
}

// Get 查一条带猫名的提醒。
func (s *ReminderService) Get(ctx context.Context, a Actor, id uint64) (*store.ReminderRow, error) {
	row, err := s.st.ReminderRowByID(ctx, a.HouseholdID, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, errReminderNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询提醒 %d: %w", id, err)
	}
	return row, nil
}

// Create 单独新建一条提醒（不是由记录生成的）。
func (s *ReminderService) Create(ctx context.Context, a Actor, in ReminderInput) (*store.ReminderRow, error) {
	if _, err := s.pets.activePet(ctx, a, in.PetID); err != nil {
		return nil, err
	}
	in, err := s.validate(in)
	if err != nil {
		return nil, err
	}
	r, err := s.insert(ctx, s.st, a, in, nil)
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, a, r.ID)
}

// insert 保存一条已经校验过的提醒。tx 可以是普通连接，也可以是事务（新建记录时顺带建提醒）。
func (s *ReminderService) insert(ctx context.Context, tx *store.Store, a Actor, in ReminderInput, sourceRecordID *uint64) (*model.Reminder, error) {
	r := &model.Reminder{
		HouseholdID:    a.HouseholdID,
		PetID:          in.PetID,
		Type:           in.Type,
		Title:          in.Title,
		DueOn:          in.DueOn,
		Status:         model.ReminderPending,
		SourceRecordID: sourceRecordID,
		NotifiedAt:     s.initialNotifiedAt(in.DueOn),
		CreatedBy:      a.UserID,
	}
	if err := tx.CreateReminder(ctx, r); err != nil {
		return nil, fmt.Errorf("保存提醒: %w", err)
	}
	return r, nil
}

// Update 修改待办提醒的标题或日期。改了日期就要重新判断要不要推送。
func (s *ReminderService) Update(ctx context.Context, a Actor, id uint64, p ReminderPatch) (*store.ReminderRow, error) {
	cur, err := s.Get(ctx, a, id)
	if err != nil {
		return nil, err
	}
	if cur.Status != model.ReminderPending {
		return nil, errReminderClosed
	}

	fields := map[string]any{}
	if p.Title != nil {
		title, err := cleanText("提醒标题", *p.Title, 1, 50)
		if err != nil {
			return nil, err
		}
		fields["title"] = title
	}
	if p.DueOn != nil {
		if err := s.checkDueOn(*p.DueOn); err != nil {
			return nil, err
		}
		fields["due_on"] = *p.DueOn
		fields["notified_at"] = s.initialNotifiedAt(*p.DueOn)
	}
	if len(fields) == 0 {
		return cur, nil // 什么都没改
	}
	n, err := s.st.UpdatePendingReminder(ctx, a.HouseholdID, id, fields)
	if err != nil {
		return nil, fmt.Errorf("修改提醒 %d: %w", id, err)
	}
	if n == 0 {
		return nil, errReminderClosed // 刚好被别人完成或取消了
	}
	return s.Get(ctx, a, id)
}

// Done 把提醒标记为完成。recordID 不为 nil 时关联完成时新建的记录。
// 小程序里完成提醒都是记一笔时顺带完成的（家人动态由记录那边发）；这个接口直接完成，所以自己发一条家人动态。
func (s *ReminderService) Done(ctx context.Context, a Actor, id uint64, recordID *uint64) (*store.ReminderRow, error) {
	if recordID != nil {
		if _, err := s.st.Record(ctx, a.HouseholdID, *recordID); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return nil, errRecordNotFound
			}
			return nil, fmt.Errorf("查询记录 %d: %w", *recordID, err)
		}
	}
	row, err := s.close(ctx, a, id, map[string]any{"status": model.ReminderDone, "done_record_id": recordID})
	if err != nil {
		return nil, err
	}
	s.notify(ctx, a, row, model.MessageReminderDone, "完成")
	return row, nil
}

// Cancel 取消提醒，并告诉家里其他人。
func (s *ReminderService) Cancel(ctx context.Context, a Actor, id uint64) (*store.ReminderRow, error) {
	row, err := s.close(ctx, a, id, map[string]any{"status": model.ReminderCancelled})
	if err != nil {
		return nil, err
	}
	s.notify(ctx, a, row, model.MessageReminderCancelled, "取消")
	return row, nil
}

// notify 发一条家人动态：谁完成（或取消）了哪只猫的哪条提醒。
func (s *ReminderService) notify(ctx context.Context, a Actor, r *store.ReminderRow, kind, verb string) {
	notifyFamily(ctx, s.st, s.opt, a, model.Message{
		Kind:       kind,
		Type:       r.Type,
		PetID:      r.PetID,
		ReminderID: &r.ID,
		Content:    fmt.Sprintf("%s%s了%s的提醒「%s」", actorName(a), verb, r.PetName, r.Title),
	})
}

// close 是完成和取消的共同部分：只有待办状态的提醒才能关闭。
func (s *ReminderService) close(ctx context.Context, a Actor, id uint64, fields map[string]any) (*store.ReminderRow, error) {
	if _, err := s.Get(ctx, a, id); err != nil {
		return nil, err
	}
	n, err := s.st.UpdatePendingReminder(ctx, a.HouseholdID, id, fields)
	if err != nil {
		return nil, fmt.Errorf("更新提醒 %d: %w", id, err)
	}
	if n == 0 {
		return nil, errReminderClosed
	}
	return s.Get(ctx, a, id)
}

// validate 校验并整理新建提醒的表单。标题没填时用类型的中文名。
func (s *ReminderService) validate(in ReminderInput) (ReminderInput, error) {
	if !model.ValidType(in.Type) {
		return in, apperr.Invalid("提醒类型不正确")
	}
	if err := s.checkDueOn(in.DueOn); err != nil {
		return in, err
	}
	title, err := cleanText("提醒标题", in.Title, 0, 50)
	if err != nil {
		return in, err
	}
	if title == "" {
		title = model.TypeLabel(in.Type)
	}
	in.Title = title
	return in, nil
}

// checkDueOn 提醒日期要在一年前到五年后之间。
func (s *ReminderService) checkDueOn(d datex.Date) error {
	if d.IsZero() {
		return apperr.Invalid("请选择提醒日期")
	}
	today := datex.Today(s.opt.Now())
	if d.Before(today.AddYears(-1)) || d.After(today.AddYears(5)) {
		return apperr.Invalid("提醒日期需要在一年前到五年后之间")
	}
	return nil
}

// initialNotifiedAt 决定新的提醒日期要不要推送。
// 日期是今天或更早：用户刚刚操作过，心里有数，不用再推，直接标记为已处理（返回当前时间）；
// 日期在以后：返回 nil，等到那天早上 9 点由每日任务推送。
func (s *ReminderService) initialNotifiedAt(due datex.Date) *time.Time {
	if due.After(datex.Today(s.opt.Now())) {
		return nil
	}
	now := s.opt.Now().UTC()
	return &now
}
