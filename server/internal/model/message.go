package model

import "time"

// 站内消息的种类。
const (
	MessageReminderDue       = "reminder_due"       // 提醒到期了（每天 9 点生成，发给每个家人）
	MessageRecordCreated     = "record_created"     // 家人记了一笔
	MessageReminderDone      = "reminder_done"      // 家人直接完成了提醒（没有记一笔）
	MessageReminderCancelled = "reminder_cancelled" // 家人取消了提醒
)

// Message 对应 messages 表。每个收件人一行，各自记已读状态。
type Message struct {
	ID          uint64 `gorm:"primaryKey"`
	HouseholdID uint64
	UserID      uint64 // 收消息的人
	Kind        string
	Type        string // 记录或提醒的类型，前端按它显示图标
	PetID       uint64
	ReminderID  *uint64
	RecordID    *uint64
	Content     string     // 生成时拼好的一句话，之后改了猫名也不变，和真的通知一样
	ReadAt      *time.Time // NULL 表示未读
	CreatedAt   time.Time
}
