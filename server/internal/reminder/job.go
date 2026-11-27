// Package reminder 是每天早上处理到期提醒的后台任务：给每个家人发站内消息，配置了订阅消息模板时再推送微信通知。
package reminder

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"cat-keeper/server/internal/config"
	"cat-keeper/server/internal/datex"
	"cat-keeper/server/internal/model"
	"cat-keeper/server/internal/store"
	"cat-keeper/server/internal/wechat"
)

const (
	runHour         = 9   // 每天北京时间 9 点推送
	batchSize       = 100 // 每次从数据库取多少条
	staleDays       = 7   // 过期超过这么多天的提醒不再推送微信通知（比如服务停了很久之后重新启动）
	messageKeepDays = 180 // 站内消息保留半年，更早的每天清理掉
)

// Sender 发送订阅消息。由 wechat 包实现，测试时用假的。
type Sender interface {
	SendSubscribe(ctx context.Context, msg wechat.SubscribeMessage) error
}

// Job 是推送任务。
type Job struct {
	st     *store.Store
	sender Sender
	tpl    config.ReminderTemplate
	state  string           // 点开消息后打开哪个版本的小程序
	now    func() time.Time // 测试时换成固定时间
	log    *slog.Logger
}

// NewJob 创建推送任务。
func NewJob(st *store.Store, sender Sender, tpl config.ReminderTemplate, state string, log *slog.Logger) *Job {
	return &Job{st: st, sender: sender, tpl: tpl, state: state, now: time.Now, log: log}
}

// Run 一直运行，直到 ctx 被取消：启动时先补跑一次，之后每天北京时间 9:00 跑一次。
// 要在单独的 goroutine 里调用它，因为它不会自己返回。
func (j *Job) Run(ctx context.Context) {
	j.runAndLog(ctx) // 补跑：防止 9:00 那一刻容器正好在重启而错过
	for {
		wait := nextRun(j.now()).Sub(j.now())
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done(): // 服务要退出了
			timer.Stop()
			return
		case <-timer.C:
			j.runAndLog(ctx)
		}
	}
}

func (j *Job) runAndLog(ctx context.Context) {
	sent, err := j.RunOnce(ctx)
	if err != nil && ctx.Err() == nil {
		j.log.Error("提醒任务出错", "err", err, "sent", sent)
		return
	}
	j.log.Info("提醒任务完成", "sent", sent, "push_enabled", j.tpl.Enabled())
}

// RunOnce 处理所有到期、还没处理过的提醒：给每个家人写一条站内消息；
// 配置了订阅消息模板时，再给有额度的家人推送微信通知。最后清理半年前的站内消息。
// 返回成功推送的微信通知条数。
func (j *Job) RunOnce(ctx context.Context) (int, error) {
	today := datex.Today(j.now())
	sent := 0
	for {
		rows, err := j.st.DueReminders(ctx, today, batchSize)
		if err != nil {
			return sent, fmt.Errorf("查询到期提醒: %w", err)
		}
		for _, r := range rows {
			n, err := j.handle(ctx, r, today)
			sent += n
			if err != nil {
				// 认领失败时直接停下：不停的话，下一轮还会查到同一批提醒，陷入死循环
				return sent, err
			}
		}
		if len(rows) < batchSize {
			break
		}
	}
	if _, err := j.st.DeleteMessagesBefore(ctx, j.now().UTC().AddDate(0, 0, -messageKeepDays)); err != nil {
		j.log.Warn("清理旧消息失败", "err", err)
	}
	return sent, nil
}

// handle 处理一条提醒：认领 → 给每个家人写站内消息 → 给有额度的家人推送微信通知。返回推送成功的条数。
func (j *Job) handle(ctx context.Context, r store.ReminderRow, today datex.Date) (int, error) {
	now := j.now().UTC()
	// 先认领再处理：多个实例同时跑时，只有认领成功的那个负责这条提醒，不会重复发。
	// 代价是认领后如果进程崩溃，这条提醒就不会再发（用户打开小程序时首页仍能看到）。
	claimed, err := j.st.ClaimReminder(ctx, r.ID, now)
	if err != nil {
		return 0, fmt.Errorf("认领提醒 %d: %w", r.ID, err)
	}
	if !claimed {
		return 0, nil
	}

	members, err := j.st.MemberOpenIDs(ctx, r.HouseholdID)
	if err != nil {
		return 0, fmt.Errorf("查询家庭成员: %w", err)
	}
	// 站内消息不用订阅额度，过期很久的也照样写：打开小程序就能看到
	if err := j.st.CreateMessages(ctx, dueMessages(r, members, today)); err != nil {
		j.log.Error("写入站内消息失败", "reminder_id", r.ID, "err", err)
	}

	if !j.tpl.Enabled() {
		return 0, nil // 没配置订阅消息模板：只发站内消息
	}
	if r.DueOn.Before(today.AddDays(-staleDays)) {
		j.log.Info("提醒过期太久，不再推送微信通知", "reminder_id", r.ID, "due_on", r.DueOn.String())
		return 0, nil
	}
	sent := 0
	for _, m := range members {
		ok, err := j.st.TakeCredit(ctx, m.UserID, j.tpl.ID, now)
		if err != nil {
			j.log.Error("扣订阅额度失败", "reminder_id", r.ID, "user_id", m.UserID, "err", err)
			continue
		}
		if !ok {
			continue // 这个人没有额度（没授权过或用完了），跳过
		}
		if err := j.sender.SendSubscribe(ctx, j.message(r, m.OpenID)); err != nil {
			j.log.Warn("订阅消息发送失败，退回额度", "reminder_id", r.ID, "user_id", m.UserID, "err", err)
			if err := j.st.RefundCredit(ctx, m.UserID, j.tpl.ID, now); err != nil {
				j.log.Error("退回订阅额度失败", "user_id", m.UserID, "err", err)
			}
			continue
		}
		sent++
	}
	return sent, nil
}

// dueMessages 给家里每个人生成一条「提醒到期」站内消息，比如「福仔的「体内驱虫」今天到期」。
func dueMessages(r store.ReminderRow, members []store.MemberOpenID, today datex.Date) []model.Message {
	when := "今天到期"
	if days := today.Sub(r.DueOn); days > 0 {
		when = fmt.Sprintf("已经逾期 %d 天", days)
	}
	content := fmt.Sprintf("%s的「%s」%s", r.PetName, r.Title, when)
	msgs := make([]model.Message, 0, len(members))
	for _, m := range members {
		msgs = append(msgs, model.Message{
			HouseholdID: r.HouseholdID,
			UserID:      m.UserID,
			Kind:        model.MessageReminderDue,
			Type:        r.Type,
			PetID:       r.PetID,
			ReminderID:  &r.ID,
			Content:     content,
		})
	}
	return msgs
}

// message 组装订阅消息。字段名来自配置，因为不同模板的字段名不一样。
func (j *Job) message(r store.ReminderRow, openid string) wechat.SubscribeMessage {
	return wechat.SubscribeMessage{
		ToUser:           openid,
		TemplateID:       j.tpl.ID,
		Page:             "pages/home/index",
		MiniprogramState: j.state,
		Lang:             "zh_CN",
		Data: map[string]wechat.Value{
			// thing 类型的字段最多 20 个字，超出会发送失败，所以先截断
			j.tpl.KeyTitle: {Value: truncate(r.Title, 20)},
			j.tpl.KeyDate:  {Value: r.DueOn.Format("2006年1月2日")},
			j.tpl.KeyPet:   {Value: truncate(r.PetName, 20)},
		},
	}
}

// nextRun 返回 now 之后最近的一个北京时间 9:00（正好 9:00 时返回第二天的 9:00）。
func nextRun(now time.Time) time.Time {
	sh := now.In(datex.Shanghai)
	next := time.Date(sh.Year(), sh.Month(), sh.Day(), runHour, 0, 0, 0, datex.Shanghai)
	if !next.After(sh) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

// truncate 把字符串截到最多 n 个字，超出时最后一个字换成省略号。
func truncate(s string, n int) string {
	runes := []rune(s) // 转成 rune 切片才能按「字」截取，按字节截会把汉字截成乱码
	if len(runes) <= n {
		return s
	}
	return string(runes[:n-1]) + "…"
}
