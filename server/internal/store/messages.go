package store

import (
	"context"
	"time"

	"cat-keeper/server/internal/model"
)

// CreateMessages 批量写入站内消息（传切片给 Create 会生成一条批量 INSERT）。
func (s *Store) CreateMessages(ctx context.Context, msgs []model.Message) error {
	if len(msgs) == 0 {
		return nil
	}
	return translate(s.q(ctx).Create(&msgs).Error)
}

// MessagesOf 按 id 倒序列出某人在某个家庭收到的消息。beforeID 为 0 表示第一页，否则只查 id 比它小的。
// 用 id 而不是时间翻页：id 不会重复，翻页途中来了新消息也不会重复或漏掉。
func (s *Store) MessagesOf(ctx context.Context, householdID, userID, beforeID uint64, limit int) ([]model.Message, error) {
	q := s.q(ctx).Where("user_id = ? AND household_id = ?", userID, householdID)
	if beforeID > 0 {
		q = q.Where("id < ?", beforeID)
	}
	var ms []model.Message
	err := q.Order("id DESC").Limit(limit).Find(&ms).Error
	return ms, translate(err)
}

// CountUnread 统计未读消息。
func (s *Store) CountUnread(ctx context.Context, householdID, userID uint64) (int64, error) {
	var n int64
	err := s.q(ctx).Model(&model.Message{}).
		Where("user_id = ? AND household_id = ? AND read_at IS NULL", userID, householdID).
		Count(&n).Error
	return n, translate(err)
}

// MarkAllRead 把某人的未读消息全部标记为已读。
func (s *Store) MarkAllRead(ctx context.Context, householdID, userID uint64, now time.Time) error {
	err := s.q(ctx).Model(&model.Message{}).
		Where("user_id = ? AND household_id = ? AND read_at IS NULL", userID, householdID).
		Update("read_at", now).Error
	return translate(err)
}

// DeleteMessagesOf 删除某人在某个家庭的全部消息（退出、被移出家庭或注销时用：人走了，消息也不留）。
func (s *Store) DeleteMessagesOf(ctx context.Context, householdID, userID uint64) error {
	err := s.q(ctx).Where("household_id = ? AND user_id = ?", householdID, userID).Delete(&model.Message{}).Error
	return translate(err)
}

// UnlinkMessagesRecord 删除记录前，把消息里指向这条记录的 id 置空：消息还在，只是点开时提示记录已删除。
func (s *Store) UnlinkMessagesRecord(ctx context.Context, householdID, recordID uint64) error {
	err := s.q(ctx).Model(&model.Message{}).
		Where("household_id = ? AND record_id = ?", householdID, recordID).
		Update("record_id", nil).Error
	return translate(err)
}

// DeleteMessagesBefore 删除 before 之前创建的消息（每日任务清理旧消息用，不限家庭），返回删除的条数。
func (s *Store) DeleteMessagesBefore(ctx context.Context, before time.Time) (int64, error) {
	res := s.q(ctx).Where("created_at < ?", before).Delete(&model.Message{})
	return res.RowsAffected, translate(res.Error)
}
