package repo

import (
	"context"
	"time"

	"gorm.io/gorm"
)

// StreetCat 街道上的猫
type StreetCat struct {
	ID          uint64    `gorm:"primaryKey;autoIncrement"`
	UserID      uint64    `gorm:"not null;index:idx_user"`
	Nickname    string    `gorm:"size:50"`
	Location    string    `gorm:"size:200;not null"`
	FoundDate   time.Time `gorm:"type:date;not null"`
	Description string    `gorm:"type:text"`
	Photo       string    `gorm:"size:500"`
	CreatedAt   time.Time `gorm:"not null;index:idx_created,sort:desc"`
	UpdatedAt   time.Time `gorm:"not null"`
}

func (StreetCat) TableName() string { return "street_cats" }

// StreetCats 街道猫仓库
type StreetCats struct {
	db *gorm.DB
}

func NewStreetCats(db *gorm.DB) *StreetCats {
	return &StreetCats{db: db}
}

// List 分页获取所有街道猫（按创建时间倒序）
func (r *StreetCats) List(ctx context.Context, limit, offset int) ([]StreetCat, int64, error) {
	var total int64
	if err := r.db.WithContext(ctx).Model(&StreetCat{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var cats []StreetCat
	err := r.db.WithContext(ctx).
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&cats).Error
	return cats, total, err
}

// Get 获取单条记录
func (r *StreetCats) Get(ctx context.Context, id uint64) (*StreetCat, error) {
	var cat StreetCat
	err := r.db.WithContext(ctx).First(&cat, id).Error
	if err != nil {
		return nil, err
	}
	return &cat, nil
}

// Create 创建记录
func (r *StreetCats) Create(ctx context.Context, cat *StreetCat) error {
	now := time.Now()
	cat.CreatedAt = now
	cat.UpdatedAt = now
	return r.db.WithContext(ctx).Create(cat).Error
}

// Update 更新记录（只能更新自己的）
func (r *StreetCats) Update(ctx context.Context, cat *StreetCat) error {
	cat.UpdatedAt = r.db.NowFunc()
	result := r.db.WithContext(ctx).Model(&StreetCat{}).
		Where("id = ? AND user_id = ?", cat.ID, cat.UserID).
		Updates(map[string]any{
			"nickname":    cat.Nickname,
			"location":    cat.Location,
			"found_date":  cat.FoundDate,
			"description": cat.Description,
			"photo":       cat.Photo,
			"updated_at":  cat.UpdatedAt,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 0 {
		return nil
	}
	// MySQL 同值更新也可能返回 0；只查存在性，绝不回退到 INSERT。
	return r.db.WithContext(ctx).Select("id").
		Where("id = ? AND user_id = ?", cat.ID, cat.UserID).
		Take(&StreetCat{}).Error
}

// Delete 删除记录（只能删除自己的）
func (r *StreetCats) Delete(ctx context.Context, id, userID uint64) error {
	return r.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", id, userID).
		Delete(&StreetCat{}).Error
}
