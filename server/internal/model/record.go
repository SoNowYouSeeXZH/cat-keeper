package model

import (
	"time"

	"cat-keeper/server/internal/datex"
)

// 健康记录和提醒共用的类型。
const (
	TypeVaccine        = "vaccine"         // 疫苗
	TypeDewormInternal = "deworm_internal" // 体内驱虫
	TypeDewormExternal = "deworm_external" // 体外驱虫
	TypeCheckup        = "checkup"         // 体检
	TypeVisit          = "visit"           // 就诊
	TypeWeight         = "weight"          // 称重
	TypeOther          = "other"           // 其他
)

// ValidType 判断是不是认识的类型。
func ValidType(t string) bool {
	switch t {
	case TypeVaccine, TypeDewormInternal, TypeDewormExternal, TypeCheckup, TypeVisit, TypeWeight, TypeOther:
		return true
	}
	return false
}

// Record 对应 health_records 表。
type Record struct {
	ID          uint64 `gorm:"primaryKey"`
	HouseholdID uint64
	PetID       uint64
	Type        string
	OccurredOn  datex.Date
	Title       string
	WeightGrams *uint32 // 指针：没称重时是 NULL
	CostCents   *uint32 // 指针：没填花费时是 NULL
	Hospital    string
	Note        string
	CreatedBy   uint64
	CreatedAt   time.Time
	UpdatedAt   time.Time

	// Photos 不是表里的列（gorm:"-" 让 GORM 忽略它），由 store 单独查出来填进去。
	// 没用 GORM 的关联功能：它会在保存记录时自动增删照片，行为不够直观。
	Photos []Photo `gorm:"-"`
}

// TableName 指定表名。
func (Record) TableName() string { return "health_records" }

// Photo 对应 record_photos 表。
type Photo struct {
	ID        uint64 `gorm:"primaryKey"`
	RecordID  uint64
	FileID    string
	Sort      uint8
	CreatedAt time.Time
}

// TableName 指定表名。
func (Photo) TableName() string { return "record_photos" }
