package store

import (
	"context"
	"errors"
	"time"

	"cat-keeper/server/internal/model"
)

// MaxCredits 是单个模板最多攒的额度。正常用户远远用不到；这个上限防止有人刷接口把数字刷得很大。
const MaxCredits = 50

// AddCredit 给用户的某个模板加一次推送额度。
// INSERT ... ON DUPLICATE KEY UPDATE：没有这一行就插入 1，已经有了就在原值上 +1，一条 SQL 完成，并发也安全。
func (s *Store) AddCredit(ctx context.Context, userID uint64, templateID string, now time.Time) error {
	err := s.q(ctx).Exec(`
		INSERT INTO subscribe_credits (user_id, template_id, remaining, updated_at)
		VALUES (?, ?, 1, ?)
		ON DUPLICATE KEY UPDATE remaining = LEAST(remaining + 1, ?), updated_at = ?`,
		userID, templateID, now, MaxCredits, now).Error
	return translate(err)
}

// TakeCredit 扣一次额度，返回是否扣到了。
// 条件 remaining > 0 保证不会扣成负数；两个实例同时扣，也只有额度够的那次能成功。
func (s *Store) TakeCredit(ctx context.Context, userID uint64, templateID string, now time.Time) (bool, error) {
	res := s.q(ctx).Exec(`
		UPDATE subscribe_credits SET remaining = remaining - 1, updated_at = ?
		WHERE user_id = ? AND template_id = ? AND remaining > 0`,
		now, userID, templateID)
	return res.RowsAffected == 1, translate(res.Error)
}

// RefundCredit 把扣掉的额度加回去（发送失败时用）。
func (s *Store) RefundCredit(ctx context.Context, userID uint64, templateID string, now time.Time) error {
	err := s.q(ctx).Exec(`
		UPDATE subscribe_credits SET remaining = LEAST(remaining + 1, ?), updated_at = ?
		WHERE user_id = ? AND template_id = ?`,
		MaxCredits, now, userID, templateID).Error
	return translate(err)
}

// Credit 查用户某个模板还剩几次额度；没有记录时是 0。
func (s *Store) Credit(ctx context.Context, userID uint64, templateID string) (uint32, error) {
	var c model.SubscribeCredit
	err := translate(s.q(ctx).Where("user_id = ? AND template_id = ?", userID, templateID).Take(&c).Error)
	switch {
	case err == nil:
		return c.Remaining, nil
	case errors.Is(err, ErrNotFound):
		return 0, nil // 从没授权过，额度就是 0，不算错误
	default:
		return 0, err
	}
}

// DeleteCredits 删除用户所有的推送额度（注销账号时用）。
func (s *Store) DeleteCredits(ctx context.Context, userID uint64) error {
	return translate(s.q(ctx).Where("user_id = ?", userID).Delete(&model.SubscribeCredit{}).Error)
}
