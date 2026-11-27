package service

import (
	"context"
	"errors"
	"fmt"

	"cat-keeper/server/internal/apperr"
	"cat-keeper/server/internal/datex"
	"cat-keeper/server/internal/model"
	"cat-keeper/server/internal/store"
)

var (
	errPetNotFound = apperr.NotFound("PET_NOT_FOUND", "猫咪不存在")
	errPetArchived = apperr.Conflict("PET_ARCHIVED", "这只猫已归档，不能再新增记录或提醒")
)

// petNameTaken 是名字和家里另一只没归档的猫重复时的错误。
// 重名由数据库的唯一索引 uk_pets_active_name 把关（见迁移 000002）：先查再插的话，两个请求同时到达时都会查到「没重名」。
// 这里只负责把唯一索引冲突翻译成给用户看的提示。
func petNameTaken(name, hint string) error {
	return apperr.Conflict("PET_NAME_TAKEN", fmt.Sprintf("家里已经有一只叫「%s」的猫了，%s", name, hint))
}

// PetService 负责猫咪档案。
type PetService struct {
	st  *store.Store
	opt Options
}

// PetInput 是新建或修改猫咪时提交的表单。修改时提交完整表单，没填的字段就是清空。
type PetInput struct {
	Name         string
	AvatarFileID string
	Breed        string
	Gender       string
	Birthday     *datex.Date
	Neutered     bool
	Note         string
}

// List 列出当前家庭的猫。archived 为 true 时列出已归档的。
func (s *PetService) List(ctx context.Context, a Actor, archived bool) ([]model.Pet, error) {
	pets, err := s.st.PetsOf(ctx, a.HouseholdID, archived)
	if err != nil {
		return nil, fmt.Errorf("查询猫咪列表: %w", err)
	}
	return pets, nil
}

// Get 查当前家庭的一只猫。
func (s *PetService) Get(ctx context.Context, a Actor, petID uint64) (*model.Pet, error) {
	p, err := s.st.Pet(ctx, a.HouseholdID, petID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, errPetNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询猫咪 %d: %w", petID, err)
	}
	return p, nil
}

// Create 新建一只猫。
func (s *PetService) Create(ctx context.Context, a Actor, in PetInput) (*model.Pet, error) {
	in, err := s.validate(in)
	if err != nil {
		return nil, err
	}
	p := &model.Pet{
		HouseholdID:  a.HouseholdID,
		Name:         in.Name,
		AvatarFileID: in.AvatarFileID,
		Breed:        in.Breed,
		Gender:       in.Gender,
		Birthday:     in.Birthday,
		Neutered:     in.Neutered,
		Note:         in.Note,
	}
	if err := s.st.CreatePet(ctx, p); err != nil {
		if errors.Is(err, store.ErrDuplicate) {
			return nil, petNameTaken(in.Name, "换个名字吧")
		}
		return nil, fmt.Errorf("保存猫咪: %w", err)
	}
	return p, nil
}

// Update 用完整表单修改一只猫。换了头像时，旧头像文件会在保存成功后删除。
func (s *PetService) Update(ctx context.Context, a Actor, petID uint64, in PetInput) (*model.Pet, error) {
	old, err := s.Get(ctx, a, petID)
	if err != nil {
		return nil, err
	}
	in, err = s.validate(in)
	if err != nil {
		return nil, err
	}
	err = s.st.UpdatePet(ctx, a.HouseholdID, petID, map[string]any{
		"name":           in.Name,
		"avatar_file_id": in.AvatarFileID,
		"breed":          in.Breed,
		"gender":         in.Gender,
		"birthday":       in.Birthday,
		"neutered":       in.Neutered,
		"note":           in.Note,
	})
	if errors.Is(err, store.ErrDuplicate) {
		return nil, petNameTaken(in.Name, "换个名字吧")
	}
	if err != nil {
		return nil, fmt.Errorf("修改猫咪 %d: %w", petID, err)
	}
	if old.AvatarFileID != "" && old.AvatarFileID != in.AvatarFileID {
		deleteFilesLater(ctx, s.opt, []string{old.AvatarFileID})
	}
	return s.Get(ctx, a, petID)
}

// Archive 归档一只猫（去喵星或送养）。记录都保留，只是默认列表里不再显示；它的待办提醒会被取消。
func (s *PetService) Archive(ctx context.Context, a Actor, petID uint64) (*model.Pet, error) {
	p, err := s.Get(ctx, a, petID)
	if err != nil {
		return nil, err
	}
	if p.Archived() {
		return p, nil // 已经归档过，重复操作直接返回，不报错
	}
	now := s.opt.Now().UTC()
	err = s.st.Tx(ctx, func(tx *store.Store) error {
		if err := tx.SetPetArchived(ctx, a.HouseholdID, petID, &now); err != nil {
			return fmt.Errorf("归档猫咪 %d: %w", petID, err)
		}
		if err := tx.CancelPendingRemindersOfPet(ctx, a.HouseholdID, petID); err != nil {
			return fmt.Errorf("取消猫咪 %d 的提醒: %w", petID, err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, a, petID)
}

// Unarchive 取消归档。归档期间家里可能来了一只同名的猫，这时会和它重名。
func (s *PetService) Unarchive(ctx context.Context, a Actor, petID uint64) (*model.Pet, error) {
	p, err := s.Get(ctx, a, petID)
	if err != nil {
		return nil, err
	}
	err = s.st.SetPetArchived(ctx, a.HouseholdID, petID, nil)
	if errors.Is(err, store.ErrDuplicate) {
		return nil, petNameTaken(p.Name, "先给其中一只改个名字再取消归档")
	}
	if err != nil {
		return nil, fmt.Errorf("取消归档猫咪 %d: %w", petID, err)
	}
	return s.Get(ctx, a, petID)
}

// activePet 查一只没归档的猫，给新建记录、提醒时用。
func (s *PetService) activePet(ctx context.Context, a Actor, petID uint64) (*model.Pet, error) {
	p, err := s.Get(ctx, a, petID)
	if err != nil {
		return nil, err
	}
	if p.Archived() {
		return nil, errPetArchived
	}
	return p, nil
}

// validate 校验并整理表单：去掉首尾空格、补默认值。返回整理后的表单。
func (s *PetService) validate(in PetInput) (PetInput, error) {
	var err error
	if in.Name, err = cleanText("名字", in.Name, 1, 20); err != nil {
		return in, err
	}
	if in.Breed, err = cleanText("品种", in.Breed, 0, 32); err != nil {
		return in, err
	}
	if in.Note, err = cleanText("备注", in.Note, 0, 500); err != nil {
		return in, err
	}
	switch in.Gender {
	case "":
		in.Gender = model.GenderUnknown
	case model.GenderMale, model.GenderFemale, model.GenderUnknown:
	default:
		return in, apperr.Invalid("性别只能是 male、female 或 unknown")
	}
	if in.Birthday != nil {
		today := datex.Today(s.opt.Now())
		if in.Birthday.After(today) {
			return in, apperr.Invalid("生日不能晚于今天")
		}
		if in.Birthday.Before(today.AddYears(-40)) {
			return in, apperr.Invalid("生日太早了，请检查一下")
		}
	}
	if in.AvatarFileID != "" {
		if err := checkFileID(s.opt.WXEnvID, in.AvatarFileID); err != nil {
			return in, err
		}
	}
	return in, nil
}
