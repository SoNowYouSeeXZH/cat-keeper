package store

import (
	"context"
	"time"

	"gorm.io/gorm/clause"

	"cat-keeper/server/internal/model"
)

// ActorRow 是「openid → 用户 + 所在家庭」一次联表查询的结果。
type ActorRow struct {
	UserID      uint64
	HouseholdID uint64
	Role        string
	DisplayName string
}

// ActorByOpenID 用一条联表 SQL 查出用户和他的家庭成员身份。
// 每个请求都会调用它，所以合并成一次查询，而不是先查用户再查成员。
func (s *Store) ActorByOpenID(ctx context.Context, openid string) (*ActorRow, error) {
	var row ActorRow
	err := s.q(ctx).Table("users AS u").
		Select("u.id AS user_id, m.household_id, m.role, m.display_name").
		Joins("JOIN household_members AS m ON m.user_id = u.id").
		Where("u.openid = ?", openid).
		Take(&row).Error
	if err != nil {
		return nil, translate(err)
	}
	return &row, nil
}

// UserByOpenID 按 openid 查用户。
func (s *Store) UserByOpenID(ctx context.Context, openid string) (*model.User, error) {
	var u model.User
	if err := s.q(ctx).Where("openid = ?", openid).Take(&u).Error; err != nil {
		return nil, translate(err)
	}
	return &u, nil
}

// CreateUser 新建用户。openid 已存在时返回 ErrDuplicate。
func (s *Store) CreateUser(ctx context.Context, u *model.User) error {
	return translate(s.q(ctx).Create(u).Error)
}

// MemberByUser 查用户的家庭成员身份（第一阶段一个人只属于一个家庭）。
func (s *Store) MemberByUser(ctx context.Context, userID uint64) (*model.Member, error) {
	var m model.Member
	if err := s.q(ctx).Where("user_id = ?", userID).Take(&m).Error; err != nil {
		return nil, translate(err)
	}
	return &m, nil
}

// MemberInHousehold 查某个家庭里的某个成员。
func (s *Store) MemberInHousehold(ctx context.Context, householdID, userID uint64) (*model.Member, error) {
	var m model.Member
	err := s.q(ctx).Where("household_id = ? AND user_id = ?", householdID, userID).Take(&m).Error
	if err != nil {
		return nil, translate(err)
	}
	return &m, nil
}

// MembersOf 列出家庭的全部成员，先加入的排在前面。
func (s *Store) MembersOf(ctx context.Context, householdID uint64) ([]model.Member, error) {
	var ms []model.Member
	err := s.q(ctx).Where("household_id = ?", householdID).Order("joined_at, id").Find(&ms).Error
	return ms, translate(err)
}

// MembersOfForUpdate 和 MembersOf 一样，但是加锁读（SELECT ... FOR UPDATE），只能在事务里用。
// 加锁读拿到的是最新提交的数据，而不是事务开始时的快照；事务结束前，别人也改不了、加不进这个家庭的成员。
func (s *Store) MembersOfForUpdate(ctx context.Context, householdID uint64) ([]model.Member, error) {
	var ms []model.Member
	err := s.q(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("household_id = ?", householdID).Order("joined_at, id").Find(&ms).Error
	return ms, translate(err)
}

// MemberOpenID 是家庭成员的用户 id 和 openid，推送订阅消息时用。
type MemberOpenID struct {
	UserID uint64
	OpenID string `gorm:"column:openid"`
}

// MemberOpenIDs 查出家庭所有成员的 openid。
func (s *Store) MemberOpenIDs(ctx context.Context, householdID uint64) ([]MemberOpenID, error) {
	var rows []MemberOpenID
	err := s.q(ctx).Table("household_members AS m").
		Select("m.user_id, u.openid").
		Joins("JOIN users AS u ON u.id = m.user_id").
		Where("m.household_id = ?", householdID).
		Order("m.id").
		Scan(&rows).Error
	return rows, translate(err)
}

// CountMembers 统计家庭成员数。
func (s *Store) CountMembers(ctx context.Context, householdID uint64) (int64, error) {
	var n int64
	err := s.q(ctx).Model(&model.Member{}).Where("household_id = ?", householdID).Count(&n).Error
	return n, translate(err)
}

// CountPets 统计家庭里的猫（包括已归档的），用来判断一个家庭是不是「空的」。
func (s *Store) CountPets(ctx context.Context, householdID uint64) (int64, error) {
	var n int64
	err := s.q(ctx).Table("pets").Where("household_id = ?", householdID).Count(&n).Error
	return n, translate(err)
}

// CreateHousehold 新建家庭，成功后 h.ID 会被填上自增 id。
func (s *Store) CreateHousehold(ctx context.Context, h *model.Household) error {
	return translate(s.q(ctx).Create(h).Error)
}

// HouseholdByID 按 id 查家庭。
func (s *Store) HouseholdByID(ctx context.Context, id uint64) (*model.Household, error) {
	var h model.Household
	if err := s.q(ctx).Where("id = ?", id).Take(&h).Error; err != nil {
		return nil, translate(err)
	}
	return &h, nil
}

// LockHousehold 锁住家庭这一行（SELECT ... FOR UPDATE），直到事务结束，只能在事务里用。
// 同一个家庭里会互相影响的操作（比如两个人同时注销）都先抢这把锁，就会排队执行。
func (s *Store) LockHousehold(ctx context.Context, id uint64) error {
	var h model.Household
	err := s.q(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&h).Error
	return translate(err)
}

// RenameHousehold 修改家庭名称。
func (s *Store) RenameHousehold(ctx context.Context, id uint64, name string) error {
	err := s.q(ctx).Model(&model.Household{}).Where("id = ?", id).Update("name", name).Error
	return translate(err)
}

// TransferOwner 把家庭主人换成 userID：家庭表记下新主人，新主人的成员角色改成 owner。
// 原主人的成员记录由调用方删除（注销账号时用）。
func (s *Store) TransferOwner(ctx context.Context, householdID, userID uint64) error {
	err := s.q(ctx).Model(&model.Household{}).Where("id = ?", householdID).Update("owner_user_id", userID).Error
	if err != nil {
		return translate(err)
	}
	err = s.q(ctx).Model(&model.Member{}).
		Where("household_id = ? AND user_id = ?", householdID, userID).
		Update("role", model.RoleOwner).Error
	return translate(err)
}

// PurgeHousehold 删除一个家庭的全部数据：照片行、记录、提醒、猫、邀请、消息、成员和家庭本身（家里最后一个人注销时用）。
// 返回要删的云存储文件（记录照片和猫的头像），调用方在事务提交后再删文件。
func (s *Store) PurgeHousehold(ctx context.Context, householdID uint64) ([]string, error) {
	var files []string
	err := s.q(ctx).Table("record_photos AS p").
		Joins("JOIN health_records AS r ON r.id = p.record_id").
		Where("r.household_id = ?", householdID).
		Pluck("p.file_id", &files).Error
	if err != nil {
		return nil, translate(err)
	}
	var avatars []string
	err = s.q(ctx).Model(&model.Pet{}).
		Where("household_id = ? AND avatar_file_id <> ''", householdID).
		Pluck("avatar_file_id", &avatars).Error
	if err != nil {
		return nil, translate(err)
	}
	files = append(files, avatars...)

	// 照片表没有 household_id，用子查询找出这个家庭的记录：DELETE ... WHERE record_id IN (SELECT id FROM health_records ...)
	records := s.q(ctx).Model(&model.Record{}).Select("id").Where("household_id = ?", householdID)
	if err := s.q(ctx).Where("record_id IN (?)", records).Delete(&model.Photo{}).Error; err != nil {
		return nil, translate(err)
	}
	// 其余的表都有 household_id，逐个删掉
	for _, table := range []any{&model.Record{}, &model.Reminder{}, &model.Pet{}, &model.Invite{}, &model.Message{}, &model.Member{}} {
		if err := s.q(ctx).Where("household_id = ?", householdID).Delete(table).Error; err != nil {
			return nil, translate(err)
		}
	}
	if err := s.q(ctx).Where("id = ?", householdID).Delete(&model.Household{}).Error; err != nil {
		return nil, translate(err)
	}
	return files, nil
}

// DeleteHousehold 删除家庭和它的邀请。只在家庭已经空了（没有成员、没有猫）时调用。
func (s *Store) DeleteHousehold(ctx context.Context, id uint64) error {
	if err := s.q(ctx).Where("household_id = ?", id).Delete(&model.Invite{}).Error; err != nil {
		return translate(err)
	}
	return translate(s.q(ctx).Where("id = ?", id).Delete(&model.Household{}).Error)
}

// CreateMember 新增家庭成员。这个用户已经属于某个家庭时返回 ErrDuplicate（uk_members_user）。
func (s *Store) CreateMember(ctx context.Context, m *model.Member) error {
	return translate(s.q(ctx).Create(m).Error)
}

// UpdateDisplayName 修改成员在家里的称呼。
// 用 Update("列名", 值) 而不是 Updates(结构体)：后者会跳过零值，改成空字符串时会「静默不生效」。
func (s *Store) UpdateDisplayName(ctx context.Context, householdID, userID uint64, name string) error {
	err := s.q(ctx).Model(&model.Member{}).
		Where("household_id = ? AND user_id = ?", householdID, userID).
		Update("display_name", name).Error
	return translate(err)
}

// DeleteMember 把成员移出家庭，返回实际删除的行数（0 表示这个人本来就不在这个家庭里）。
func (s *Store) DeleteMember(ctx context.Context, householdID, userID uint64) (int64, error) {
	res := s.q(ctx).Where("household_id = ? AND user_id = ?", householdID, userID).Delete(&model.Member{})
	return res.RowsAffected, translate(res.Error)
}

// DeleteRegularMember 把普通家人移出家庭，只删 role = member 的成员，返回删除的行数。
// 条件里带上角色：如果这个人恰好在同一时刻被转成了主人（原主人注销），这次删除不会生效，家庭不会变成没有主人。
func (s *Store) DeleteRegularMember(ctx context.Context, householdID, userID uint64) (int64, error) {
	res := s.q(ctx).Where("household_id = ? AND user_id = ? AND role = ?", householdID, userID, model.RoleMember).
		Delete(&model.Member{})
	return res.RowsAffected, translate(res.Error)
}

// DeleteUser 删除用户这一行（注销账号时用，成员关系和额度由调用方先删）。
func (s *Store) DeleteUser(ctx context.Context, userID uint64) error {
	return translate(s.q(ctx).Where("id = ?", userID).Delete(&model.User{}).Error)
}

// CreateInvite 保存一条邀请。
func (s *Store) CreateInvite(ctx context.Context, inv *model.Invite) error {
	return translate(s.q(ctx).Create(inv).Error)
}

// DeleteInvitesBy 删除某人在这个家庭发出的邀请（注销账号时用）。
func (s *Store) DeleteInvitesBy(ctx context.Context, householdID, userID uint64) error {
	err := s.q(ctx).Where("household_id = ? AND created_by = ?", householdID, userID).Delete(&model.Invite{}).Error
	return translate(err)
}

// InviteByToken 按 token 查邀请。
func (s *Store) InviteByToken(ctx context.Context, token string) (*model.Invite, error) {
	var inv model.Invite
	if err := s.q(ctx).Where("token = ?", token).Take(&inv).Error; err != nil {
		return nil, translate(err)
	}
	return &inv, nil
}

// MarkInviteUsed 把邀请标记为已使用，返回影响行数。
// 条件里带上「used_by IS NULL 且没过期」：两个人同时用同一个邀请时，数据库保证只有一个人能改成功，
// 另一个人影响行数是 0。这叫「条件更新」，比先查再改更可靠，因为查和改之间别人可能已经改了。
func (s *Store) MarkInviteUsed(ctx context.Context, inviteID, userID uint64, now time.Time) (int64, error) {
	res := s.q(ctx).Model(&model.Invite{}).
		Where("id = ? AND used_by IS NULL AND expires_at > ?", inviteID, now).
		Updates(map[string]any{"used_by": userID, "used_at": now})
	return res.RowsAffected, translate(res.Error)
}
