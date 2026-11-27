package service

import (
	"context"
	"fmt"
	"strconv"

	"cat-keeper/server/internal/apperr"
	"cat-keeper/server/internal/model"
	"cat-keeper/server/internal/store"
)

// MessageService 负责站内消息：列表、未读数、标记已读。
// 消息由两处生成：每日任务生成「提醒到期」（见 reminder 包），业务操作成功后用 notifyFamily 生成家人动态。
type MessageService struct {
	st  *store.Store
	opt Options
}

// MessagePage 是一页消息。NextCursor 为空表示没有下一页。
type MessagePage struct {
	Items      []model.Message
	NextCursor string
}

// List 列出我在当前家庭收到的消息，最新的在前。游标是上一页最后一条的 id。
func (s *MessageService) List(ctx context.Context, a Actor, cursor string, limit int) (MessagePage, error) {
	var before uint64
	if cursor != "" {
		id, err := strconv.ParseUint(cursor, 10, 64)
		if err != nil || id == 0 {
			return MessagePage{}, apperr.Invalid("分页参数不正确")
		}
		before = id
	}
	if limit <= 0 {
		limit = defaultPageSize
	}
	limit = min(limit, maxPageSize)

	// 多查一条：查到了说明还有下一页
	ms, err := s.st.MessagesOf(ctx, a.HouseholdID, a.UserID, before, limit+1)
	if err != nil {
		return MessagePage{}, fmt.Errorf("查询消息: %w", err)
	}
	page := MessagePage{Items: ms}
	if len(ms) > limit {
		page.Items = ms[:limit]
		page.NextCursor = strconv.FormatUint(page.Items[limit-1].ID, 10)
	}
	return page, nil
}

// UnreadCount 返回我的未读消息数。
func (s *MessageService) UnreadCount(ctx context.Context, a Actor) (int64, error) {
	n, err := s.st.CountUnread(ctx, a.HouseholdID, a.UserID)
	if err != nil {
		return 0, fmt.Errorf("统计未读消息: %w", err)
	}
	return n, nil
}

// MarkAllRead 把我的消息全部标记为已读（打开消息页时调用）。
func (s *MessageService) MarkAllRead(ctx context.Context, a Actor) error {
	if err := s.st.MarkAllRead(ctx, a.HouseholdID, a.UserID, s.opt.Now().UTC()); err != nil {
		return fmt.Errorf("标记已读: %w", err)
	}
	return nil
}

// notifyFamily 给家里除了 a 以外的每个人发一条家人动态，m 里填好种类、类型、猫、关联的提醒或记录和内容。
// 在业务操作成功之后调用；发失败只记日志：消息只是顺带的通知，不应该让用户刚才的操作失败。
func notifyFamily(ctx context.Context, st *store.Store, opt Options, a Actor, m model.Message) {
	members, err := st.MembersOf(ctx, a.HouseholdID)
	if err != nil {
		opt.Log.Warn("查询家人失败，没有发家人动态", "household_id", a.HouseholdID, "err", err)
		return
	}
	msgs := make([]model.Message, 0, len(members))
	for _, mem := range members {
		if mem.UserID == a.UserID {
			continue // 自己做的事不用通知自己
		}
		one := m // 结构体赋值是复制一份，改 one 不会影响 m
		one.HouseholdID = a.HouseholdID
		one.UserID = mem.UserID
		msgs = append(msgs, one)
	}
	if err := st.CreateMessages(ctx, msgs); err != nil {
		opt.Log.Warn("写入家人动态失败", "household_id", a.HouseholdID, "kind", m.Kind, "err", err)
	}
}

// actorName 是消息里怎么称呼做这件事的人：没设置称呼时叫「家人」。
func actorName(a Actor) string {
	if a.DisplayName != "" {
		return a.DisplayName
	}
	return "家人"
}

// recordLabel 是消息里怎么称呼一条记录：有名称用名称，没有就用类型名。
func recordLabel(title, typ string) string {
	if title != "" {
		return title
	}
	return model.TypeLabel(typ)
}
