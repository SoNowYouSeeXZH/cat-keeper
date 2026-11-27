package model

import (
	"time"

	"cat-keeper/server/internal/datex"
)

// 猫的性别。
const (
	GenderMale    = "male"
	GenderFemale  = "female"
	GenderUnknown = "unknown"
)

// Pet 对应 pets 表。
type Pet struct {
	ID           uint64 `gorm:"primaryKey"`
	HouseholdID  uint64
	Name         string
	AvatarFileID string
	Breed        string
	Gender       string
	Birthday     *datex.Date // 指针：生日可以不填（NULL）
	Neutered     bool        // 是否绝育，对应 TINYINT(1)
	Note         string
	ArchivedAt   *time.Time // 不为 nil 表示已归档
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Archived 判断是否已归档。
func (p Pet) Archived() bool { return p.ArchivedAt != nil }
