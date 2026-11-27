package model

import (
	"time"

	"cat-keeper/server/internal/datex"
)

// 提醒的三种状态。只有 pending 的提醒可以修改、完成、取消。
const (
	ReminderPending   = "pending"
	ReminderDone      = "done"
	ReminderCancelled = "cancelled"
)

// Reminder 对应 reminders 表。
type Reminder struct {
	ID             uint64 `gorm:"primaryKey"`
	HouseholdID    uint64
	PetID          uint64
	Type           string
	Title          string
	DueOn          datex.Date
	Status         string
	SourceRecordID *uint64    // 由哪条记录生成；单独建的提醒为 NULL
	DoneRecordID   *uint64    // 完成时新建的记录
	NotifiedAt     *time.Time // 推送已处理的时间；NULL 表示还没到推送的时候或者还没处理
	CreatedBy      uint64
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// SubscribeCredit 对应 subscribe_credits 表：某个用户对某个模板还剩几次推送额度。
// 两个字段都标了 primaryKey，表示联合主键。
type SubscribeCredit struct {
	UserID     uint64 `gorm:"primaryKey"`
	TemplateID string `gorm:"primaryKey"`
	Remaining  uint32
	UpdatedAt  time.Time
}

// TypeLabel 返回类型的中文名，用在默认标题和订阅消息里。
func TypeLabel(t string) string {
	switch t {
	case TypeVaccine:
		return "疫苗"
	case TypeDewormInternal:
		return "体内驱虫"
	case TypeDewormExternal:
		return "体外驱虫"
	case TypeCheckup:
		return "体检"
	case TypeVisit:
		return "就诊"
	case TypeWeight:
		return "称重"
	default:
		return "其他"
	}
}
