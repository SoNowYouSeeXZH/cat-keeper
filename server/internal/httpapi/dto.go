package httpapi

import (
	"time"

	"cat-keeper/server/internal/service"
)

// 这个文件定义接口返回给前端的 JSON 结构（DTO：Data Transfer Object，数据传输对象）。
//
// 为什么不直接把数据库模型转成 JSON：
//  1. 模型里可能有前端不该看到的字段（比如 openid）；
//  2. 表结构一调整，接口格式就悄悄跟着变，前端会莫名其妙地出错。
// 单独定义 DTO，接口格式就只在这里改，改的时候心里有数。

type householdDTO struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

type meDTO struct {
	UserID      uint64       `json:"user_id"`
	Role        string       `json:"role"`
	DisplayName string       `json:"display_name"`
	Household   householdDTO `json:"household"`
}

func toMeDTO(me service.Me) meDTO {
	return meDTO{
		UserID:      me.Actor.UserID,
		Role:        me.Actor.Role,
		DisplayName: me.Actor.DisplayName,
		Household:   householdDTO{ID: me.Household.ID, Name: me.Household.Name},
	}
}

// loginDTO 是 POST /login 的响应：之后的请求都在 Authorization 头里带上 token。
type loginDTO struct {
	Token string `json:"token"`
	Me    meDTO  `json:"me"`
}

type memberDTO struct {
	UserID      uint64    `json:"user_id"`
	Role        string    `json:"role"`
	DisplayName string    `json:"display_name"`
	JoinedAt    time.Time `json:"joined_at"`
	IsMe        bool      `json:"is_me"` // 前端用它决定显示「退出」还是「移除」
}

type householdDetailDTO struct {
	ID      uint64      `json:"id"`
	Name    string      `json:"name"`
	Members []memberDTO `json:"members"`
}

func toHouseholdDetailDTO(d service.HouseholdDetail, myUserID uint64) householdDetailDTO {
	// make 预先分配好容量；就算没有成员，JSON 里也是 [] 而不是 null，前端不用额外判空
	members := make([]memberDTO, 0, len(d.Members))
	for _, m := range d.Members {
		members = append(members, memberDTO{
			UserID:      m.UserID,
			Role:        m.Role,
			DisplayName: m.DisplayName,
			JoinedAt:    m.JoinedAt,
			IsMe:        m.UserID == myUserID,
		})
	}
	return householdDetailDTO{ID: d.Household.ID, Name: d.Household.Name, Members: members}
}

type inviteDTO struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

type invitePreviewDTO struct {
	HouseholdName string    `json:"household_name"`
	InviterName   string    `json:"inviter_name"`
	Status        string    `json:"status"` // valid / expired / used / joined
	ExpiresAt     time.Time `json:"expires_at"`
}
