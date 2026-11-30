// Package store 是数据访问层：把「查什么、改什么」写成一个个方法，service 层不直接拼 SQL。
//
// 约定：凡是属于某个家庭的数据，查询条件里一定带 household_id。
// 这样即使上层忘了检查权限，也查不到别人家的数据。
package store

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

// 两个哨兵错误（sentinel error）：service 层用 errors.Is 判断，不用关心底层是 GORM 还是别的。
var (
	ErrNotFound  = errors.New("记录不存在")
	ErrDuplicate = errors.New("违反唯一索引")
)

// Store 包装 GORM 连接。它既可以代表普通连接，也可以代表一个事务（见 Tx）。
type Store struct {
	db *gorm.DB
}

// New 用 GORM 连接创建 Store。
func New(db *gorm.DB) *Store { return &Store{db: db} }

// Tx 在一个数据库事务里执行 fn：fn 返回错误或 panic 时整体回滚，返回 nil 时提交。
// fn 拿到的 tx 绑定在这个事务上，用它做的所有读写要么一起成功，要么一起作废。
func (s *Store) Tx(ctx context.Context, fn func(tx *Store) error) error {
	return s.db.WithContext(ctx).Transaction(func(gtx *gorm.DB) error {
		return fn(&Store{db: gtx})
	})
}

// q 返回带 ctx 的查询起点。请求被取消（比如用户关掉页面）时，正在执行的 SQL 也会跟着取消。
func (s *Store) q(ctx context.Context) *gorm.DB { return s.db.WithContext(ctx) }

// DB 返回底层 GORM 连接，供 repo 层使用。
func (s *Store) DB() *gorm.DB { return s.db }

// translate 把 GORM 的错误换成本包的哨兵错误，其他错误原样返回。
func translate(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, gorm.ErrRecordNotFound):
		return ErrNotFound
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return ErrDuplicate
	default:
		return err
	}
}
