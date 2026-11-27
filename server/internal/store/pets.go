package store

import (
	"context"
	"time"

	"cat-keeper/server/internal/model"
)

// PetsOf 列出家庭的猫。archived 为 true 时只列已归档的，否则只列没归档的。先养的排在前面。
func (s *Store) PetsOf(ctx context.Context, householdID uint64, archived bool) ([]model.Pet, error) {
	q := s.q(ctx).Where("household_id = ?", householdID)
	if archived {
		q = q.Where("archived_at IS NOT NULL")
	} else {
		q = q.Where("archived_at IS NULL")
	}
	var pets []model.Pet
	err := q.Order("created_at, id").Find(&pets).Error
	return pets, translate(err)
}

// Pet 在指定家庭里查一只猫。不属于这个家庭时和不存在一样，返回 ErrNotFound。
func (s *Store) Pet(ctx context.Context, householdID, petID uint64) (*model.Pet, error) {
	var p model.Pet
	err := s.q(ctx).Where("id = ? AND household_id = ?", petID, householdID).Take(&p).Error
	if err != nil {
		return nil, translate(err)
	}
	return &p, nil
}

// CreatePet 新建一只猫。
func (s *Store) CreatePet(ctx context.Context, p *model.Pet) error {
	return translate(s.q(ctx).Create(p).Error)
}

// UpdatePet 用 map 更新指定字段。
// 用 map 而不是结构体：结构体更新会跳过零值（比如把「已绝育」改回 false、把备注清空），map 不会。
func (s *Store) UpdatePet(ctx context.Context, householdID, petID uint64, fields map[string]any) error {
	err := s.q(ctx).Model(&model.Pet{}).
		Where("id = ? AND household_id = ?", petID, householdID).
		Updates(fields).Error
	return translate(err)
}

// SetPetArchived 设置或清除归档时间（at 为 nil 表示取消归档）。
func (s *Store) SetPetArchived(ctx context.Context, householdID, petID uint64, at *time.Time) error {
	err := s.q(ctx).Model(&model.Pet{}).
		Where("id = ? AND household_id = ?", petID, householdID).
		Update("archived_at", at).Error
	return translate(err)
}
