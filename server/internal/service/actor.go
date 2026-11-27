// Package service 放业务规则：校验输入、判断能不能做、在事务里协调多张表的读写。
// 它不知道 HTTP 的存在，所以同样的规则既能被接口调用，也能被定时任务或测试直接调用。
package service

import "cat-keeper/server/internal/model"

// Actor 表示「谁在操作」：通过身份校验后的当前用户和他所在的家庭。
//
// 每个业务方法都接收 Actor，并用 HouseholdID 限定能访问的数据。
// 这样「只能看自己家的数据」不依赖每个接口记得去检查，而是数据访问的固定写法。
type Actor struct {
	UserID      uint64
	HouseholdID uint64
	Role        string // model.RoleOwner 或 model.RoleMember
	DisplayName string
}

// IsOwner 判断是否家庭主人。
func (a Actor) IsOwner() bool { return a.Role == model.RoleOwner }
