package service

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"cat-keeper/server/internal/apperr"
	"cat-keeper/server/internal/repo"
)

var (
	errStreetCatNotFound  = apperr.NotFound("STREET_CAT_NOT_FOUND", "记录不存在")
	errStreetCatForbidden = apperr.Forbidden("STREET_CAT_FORBIDDEN", "只能修改自己的记录")
	errStreetCatInvalid   = apperr.Invalid("日期格式不正确")
)

// StreetCatDTO 街道猫响应
type StreetCatDTO struct {
	ID          uint64 `json:"id"`
	UserID      uint64 `json:"userId"`
	Nickname    string `json:"nickname"`
	Location    string `json:"location"`
	FoundDate   string `json:"foundDate"` // YYYY-MM-DD
	Description string `json:"description"`
	Photo       string `json:"photo"`
	CreatedAt   string `json:"createdAt"` // ISO 8601
}

// StreetCatInput 创建/更新输入
type StreetCatInput struct {
	Nickname    string `json:"nickname"`
	Location    string `json:"location" binding:"required,max=200"`
	FoundDate   string `json:"foundDate" binding:"required"` // YYYY-MM-DD
	Description string `json:"description"`
	Photo       string `json:"photo"`
}

// StreetCatListResult 列表结果
type StreetCatListResult struct {
	Cats  []StreetCatDTO `json:"cats"`
	Total int64          `json:"total"`
}

// StreetCats 街道猫服务
type StreetCats struct {
	repo *repo.StreetCats
}

func NewStreetCats(r *repo.StreetCats) *StreetCats {
	return &StreetCats{repo: r}
}

func toStreetCatDTO(cat *repo.StreetCat) StreetCatDTO {
	return StreetCatDTO{
		ID:          cat.ID,
		UserID:      cat.UserID,
		Nickname:    cat.Nickname,
		Location:    cat.Location,
		FoundDate:   cat.FoundDate.Format("2006-01-02"),
		Description: cat.Description,
		Photo:       cat.Photo,
		CreatedAt:   cat.CreatedAt.Format(time.RFC3339),
	}
}

// List 获取街道猫列表
func (s *StreetCats) List(ctx context.Context, limit, offset int) (*StreetCatListResult, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	cats, total, err := s.repo.List(ctx, limit, offset)
	if err != nil {
		return nil, err
	}
	dtos := make([]StreetCatDTO, len(cats))
	for i := range cats {
		dtos[i] = toStreetCatDTO(&cats[i])
	}
	return &StreetCatListResult{Cats: dtos, Total: total}, nil
}

// Get 获取单条记录
func (s *StreetCats) Get(ctx context.Context, id uint64) (*StreetCatDTO, error) {
	cat, err := s.repo.Get(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errStreetCatNotFound
		}
		return nil, err
	}
	dto := toStreetCatDTO(cat)
	return &dto, nil
}

// Create 创建记录
func (s *StreetCats) Create(ctx context.Context, userID uint64, input StreetCatInput) (*StreetCatDTO, error) {
	foundDate, err := time.Parse("2006-01-02", input.FoundDate)
	if err != nil {
		return nil, errStreetCatInvalid
	}
	cat := &repo.StreetCat{
		UserID:      userID,
		Nickname:    input.Nickname,
		Location:    input.Location,
		FoundDate:   foundDate,
		Description: input.Description,
		Photo:       input.Photo,
	}
	if err := s.repo.Create(ctx, cat); err != nil {
		return nil, err
	}
	dto := toStreetCatDTO(cat)
	return &dto, nil
}

// Update 更新记录（只能更新自己的）
func (s *StreetCats) Update(ctx context.Context, id, userID uint64, input StreetCatInput) (*StreetCatDTO, error) {
	cat, err := s.repo.Get(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errStreetCatNotFound
		}
		return nil, err
	}
	if cat.UserID != userID {
		return nil, errStreetCatForbidden
	}
	foundDate, err := time.Parse("2006-01-02", input.FoundDate)
	if err != nil {
		return nil, errStreetCatInvalid
	}
	cat.Nickname = input.Nickname
	cat.Location = input.Location
	cat.FoundDate = foundDate
	cat.Description = input.Description
	cat.Photo = input.Photo
	if err := s.repo.Update(ctx, cat); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errStreetCatNotFound
		}
		return nil, err
	}
	dto := toStreetCatDTO(cat)
	return &dto, nil
}

// Delete 删除记录（只能删除自己的）
func (s *StreetCats) Delete(ctx context.Context, id, userID uint64) error {
	cat, err := s.repo.Get(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errStreetCatNotFound
		}
		return err
	}
	if cat.UserID != userID {
		return errStreetCatForbidden
	}
	return s.repo.Delete(ctx, id, userID)
}
