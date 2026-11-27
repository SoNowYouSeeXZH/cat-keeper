// Package model 定义和数据库表一一对应的结构体（GORM 模型）。
// 这里只描述「数据长什么样」，业务规则放在 service 包。
//
// GORM 默认把字段名转成蛇形列名（HouseholdID → household_id），
// 只有不符合这个规则的地方才需要写 gorm:"column:..." 标签。
package model

import "time"

// 家庭成员的两种角色。
const (
	RoleOwner  = "owner"
	RoleMember = "member"
)

// User 对应 users 表。用户只靠微信 openid 识别，不存昵称、手机号等个人信息。
type User struct {
	ID        uint64 `gorm:"primaryKey"`
	OpenID    string `gorm:"column:openid"` // 默认会映射成 open_id，这里指定成表里的 openid
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Household 对应 households 表。
type Household struct {
	ID          uint64 `gorm:"primaryKey"`
	Name        string
	OwnerUserID uint64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Member 对应 household_members 表。
type Member struct {
	ID          uint64 `gorm:"primaryKey"`
	HouseholdID uint64
	UserID      uint64
	Role        string
	DisplayName string
	JoinedAt    time.Time // GORM 只自动填 CreatedAt/UpdatedAt，这个字段要自己赋值
}

// TableName 告诉 GORM 表名。默认会按结构体名推成 members，和实际表名不一致。
func (Member) TableName() string { return "household_members" }

// Invite 对应 household_invites 表。
type Invite struct {
	ID          uint64 `gorm:"primaryKey"`
	HouseholdID uint64
	Token       string
	CreatedBy   uint64
	ExpiresAt   time.Time
	UsedBy      *uint64    // 指针类型可以是 nil，对应数据库里的 NULL：还没人用过
	UsedAt      *time.Time // 同上
	CreatedAt   time.Time
}

// TableName 指定表名，原因同 Member。
func (Invite) TableName() string { return "household_invites" }
