package store

import (
	"context"
	"time"

	"gorm.io/gorm"

	"cat-keeper/server/internal/datex"
	"cat-keeper/server/internal/model"
)

// ReminderRow 是带猫名的提醒，列表和详情接口用。
// 嵌入 model.Reminder：GORM 会把嵌入结构体的字段当成同一层的列来填。
type ReminderRow struct {
	model.Reminder
	PetName string
}

// remindersWithPet 是「提醒 JOIN 猫」查询的公共部分。每次调用都返回一个全新的查询，可以放心继续拼条件。
func (s *Store) remindersWithPet(ctx context.Context) *gorm.DB {
	return s.q(ctx).Table("reminders AS r").
		Select("r.*, p.name AS pet_name").
		Joins("JOIN pets AS p ON p.id = r.pet_id")
}

// RemindersOf 按到期日期列出家庭的提醒。until 不为 nil 时只列到期日不晚于它的。
func (s *Store) RemindersOf(ctx context.Context, householdID uint64, status string, until *datex.Date) ([]ReminderRow, error) {
	q := s.remindersWithPet(ctx).Where("r.household_id = ? AND r.status = ?", householdID, status)
	if until != nil {
		q = q.Where("r.due_on <= ?", *until)
	}
	var rows []ReminderRow
	err := q.Order("r.due_on, r.id").Scan(&rows).Error
	return rows, translate(err)
}

// ReminderRowByID 查一条带猫名的提醒。
func (s *Store) ReminderRowByID(ctx context.Context, householdID, id uint64) (*ReminderRow, error) {
	var rows []ReminderRow
	err := s.remindersWithPet(ctx).Where("r.id = ? AND r.household_id = ?", id, householdID).Limit(1).Scan(&rows).Error
	if err != nil {
		return nil, translate(err)
	}
	// Scan 查不到时不会返回 ErrRecordNotFound，所以自己判断
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return &rows[0], nil
}

// Reminder 在指定家庭里查一条提醒。
func (s *Store) Reminder(ctx context.Context, householdID, id uint64) (*model.Reminder, error) {
	var r model.Reminder
	if err := s.q(ctx).Where("id = ? AND household_id = ?", id, householdID).Take(&r).Error; err != nil {
		return nil, translate(err)
	}
	return &r, nil
}

// CreateReminder 新建提醒。
func (s *Store) CreateReminder(ctx context.Context, r *model.Reminder) error {
	return translate(s.q(ctx).Create(r).Error)
}

// UpdatePendingReminder 只在提醒还是 pending 时更新，返回影响行数。
// 把「还是 pending」写进 WHERE：如果另一个人刚把它标记为完成，这次修改就不会生效。
func (s *Store) UpdatePendingReminder(ctx context.Context, householdID, id uint64, fields map[string]any) (int64, error) {
	res := s.q(ctx).Model(&model.Reminder{}).
		Where("id = ? AND household_id = ? AND status = ?", id, householdID, model.ReminderPending).
		Updates(fields)
	return res.RowsAffected, translate(res.Error)
}

// CancelPendingRemindersOfPet 取消一只猫所有待办的提醒（归档时用）。
func (s *Store) CancelPendingRemindersOfPet(ctx context.Context, householdID, petID uint64) error {
	err := s.q(ctx).Model(&model.Reminder{}).
		Where("household_id = ? AND pet_id = ? AND status = ?", householdID, petID, model.ReminderPending).
		Update("status", model.ReminderCancelled).Error
	return translate(err)
}

// CompletePendingReminders 把一只猫的几条待办提醒标记为完成，并关联完成时新建的记录（记一笔时顺带完成用），
// 返回实际完成的条数。
// 条件里带上 pet_id 和 status：别的猫的、刚被家人完成或取消的提醒都不会被改到。
// 「id IN ?」传切片，GORM 会展开成 IN (?, ?, ...)。
func (s *Store) CompletePendingReminders(ctx context.Context, householdID, petID uint64, ids []uint64, recordID uint64) (int64, error) {
	res := s.q(ctx).Model(&model.Reminder{}).
		Where("id IN ? AND household_id = ? AND pet_id = ? AND status = ?", ids, householdID, petID, model.ReminderPending).
		Updates(map[string]any{"status": model.ReminderDone, "done_record_id": recordID})
	return res.RowsAffected, translate(res.Error)
}

// UnlinkRecord 删除记录前，把提醒里指向这条记录的 id 置空，避免留下指向不存在记录的「悬空引用」。
//
// 注意这里两条更新各自从 s.q(ctx) 重新开始写，而不是共用一个 base 查询：
// GORM 链式调用中间产生的对象会累积条件，复用它的话，第二条更新会带上第一条的 WHERE。
func (s *Store) UnlinkRecord(ctx context.Context, householdID, recordID uint64) error {
	err := s.q(ctx).Model(&model.Reminder{}).
		Where("household_id = ? AND source_record_id = ?", householdID, recordID).
		Update("source_record_id", nil).Error
	if err != nil {
		return translate(err)
	}
	err = s.q(ctx).Model(&model.Reminder{}).
		Where("household_id = ? AND done_record_id = ?", householdID, recordID).
		Update("done_record_id", nil).Error
	return translate(err)
}

// DueReminders 查到期了、还没处理推送的提醒（每日任务用，不限家庭）。
func (s *Store) DueReminders(ctx context.Context, today datex.Date, limit int) ([]ReminderRow, error) {
	var rows []ReminderRow
	err := s.remindersWithPet(ctx).
		Where("r.status = ? AND r.due_on <= ? AND r.notified_at IS NULL", model.ReminderPending, today).
		Order("r.due_on, r.id").Limit(limit).
		Scan(&rows).Error
	return rows, translate(err)
}

// ClaimReminder 认领一条提醒的推送：把 notified_at 从 NULL 改成 now。
// 返回 true 表示认领成功；多个实例同时跑任务时，只有一个能改成功。
func (s *Store) ClaimReminder(ctx context.Context, id uint64, now time.Time) (bool, error) {
	res := s.q(ctx).Model(&model.Reminder{}).
		Where("id = ? AND status = ? AND notified_at IS NULL", id, model.ReminderPending).
		Update("notified_at", now)
	return res.RowsAffected == 1, translate(res.Error)
}
