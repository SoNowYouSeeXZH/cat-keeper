package service

import (
	"context"
	"fmt"

	"cat-keeper/server/internal/apperr"
	"cat-keeper/server/internal/store"
)

// SubscriptionService 记录订阅消息的授权次数。
//
// 微信的一次性订阅：用户每点一次「允许」，开发者就能给他发一条这个模板的消息。
// 所以前端每次拿到「允许」都调一次 Accept，服务端把次数攒起来，推送时一次用掉一次。
type SubscriptionService struct {
	st  *store.Store
	opt Options
}

// Accept 记一次授权，返回这个模板现在剩余的次数。只接受配置里的提醒模板。
func (s *SubscriptionService) Accept(ctx context.Context, a Actor, templateID string) (uint32, error) {
	if s.opt.ReminderTemplateID == "" || templateID != s.opt.ReminderTemplateID {
		return 0, apperr.Invalid("不支持的订阅消息模板")
	}
	if err := s.st.AddCredit(ctx, a.UserID, templateID, s.opt.Now().UTC()); err != nil {
		return 0, fmt.Errorf("记录订阅授权: %w", err)
	}
	n, err := s.st.Credit(ctx, a.UserID, templateID)
	if err != nil {
		return 0, fmt.Errorf("查询订阅额度: %w", err)
	}
	return n, nil
}

// CreditStatus 是「我的」页显示的提醒推送额度。
type CreditStatus struct {
	// Enabled 表示服务端配置了提醒模板。没配置时不会推送，前端不显示额度
	Enabled   bool
	Remaining uint32
	Max       uint32
}

// Status 查当前用户还能收到几次提醒推送。
func (s *SubscriptionService) Status(ctx context.Context, a Actor) (CreditStatus, error) {
	st := CreditStatus{Enabled: s.opt.ReminderTemplateID != "", Max: store.MaxCredits}
	if !st.Enabled {
		return st, nil
	}
	n, err := s.st.Credit(ctx, a.UserID, s.opt.ReminderTemplateID)
	if err != nil {
		return CreditStatus{}, fmt.Errorf("查询订阅额度: %w", err)
	}
	st.Remaining = n
	return st, nil
}
