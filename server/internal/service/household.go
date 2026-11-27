package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"cat-keeper/server/internal/apperr"
	"cat-keeper/server/internal/model"
	"cat-keeper/server/internal/store"
)

// 邀请有效期。
const inviteTTL = 48 * time.Hour

// 邀请对某个人的状态，前端按它显示不同的提示。
const (
	InviteValid   = "valid"   // 可以加入
	InviteExpired = "expired" // 过期了
	InviteUsed    = "used"    // 已经被用过
	InviteJoined  = "joined"  // 你已经在这个家庭里
)

var (
	errOwnerOnly         = apperr.Forbidden("OWNER_ONLY", "只有家庭主人可以这样操作")
	errInviteNotFound    = apperr.NotFound("INVITE_NOT_FOUND", "邀请不存在")
	errInviteUsed        = apperr.Conflict("INVITE_USED", "这个邀请已经被使用了，请让家人重新邀请")
	errInviteExpired     = apperr.Conflict("INVITE_EXPIRED", "邀请已过期，请让家人重新邀请")
	errAlreadyJoined     = apperr.Conflict("ALREADY_IN_HOUSEHOLD", "你已经在这个家庭里了")
	errHasHouseholdData  = apperr.Conflict("HAS_HOUSEHOLD_DATA", "你当前的家庭里已有猫咪或家人。请先退出当前家庭，或者让家人加入你的家庭")
	errMembershipChanged = apperr.Conflict("MEMBERSHIP_CHANGED", "家庭成员刚刚有变化，请刷新后再试")
)

// HouseholdService 负责家庭、成员、邀请和注销账号。
type HouseholdService struct {
	st  *store.Store
	now func() time.Time
	opt Options // 注销账号时要删云存储文件
}

// Me 是「我」的完整信息：身份加家庭。
type Me struct {
	Actor     Actor
	Household model.Household
}

// Me 返回当前用户和家庭。
func (s *HouseholdService) Me(ctx context.Context, a Actor) (Me, error) {
	h, err := s.st.HouseholdByID(ctx, a.HouseholdID)
	if err != nil {
		return Me{}, fmt.Errorf("查询家庭: %w", err)
	}
	return Me{Actor: a, Household: *h}, nil
}

// HouseholdDetail 是家庭和成员列表。
type HouseholdDetail struct {
	Household model.Household
	Members   []model.Member
}

// Detail 返回当前家庭的信息和全部成员。
func (s *HouseholdService) Detail(ctx context.Context, a Actor) (HouseholdDetail, error) {
	h, err := s.st.HouseholdByID(ctx, a.HouseholdID)
	if err != nil {
		return HouseholdDetail{}, fmt.Errorf("查询家庭: %w", err)
	}
	ms, err := s.st.MembersOf(ctx, a.HouseholdID)
	if err != nil {
		return HouseholdDetail{}, fmt.Errorf("查询成员: %w", err)
	}
	return HouseholdDetail{Household: *h, Members: ms}, nil
}

// UpdateDisplayName 修改自己在家里的称呼，可以为空（前端显示为「家人」）。
func (s *HouseholdService) UpdateDisplayName(ctx context.Context, a Actor, name string) error {
	name, err := cleanText("称呼", name, 0, 16)
	if err != nil {
		return err
	}
	if err := s.st.UpdateDisplayName(ctx, a.HouseholdID, a.UserID, name); err != nil {
		return fmt.Errorf("修改称呼: %w", err)
	}
	return nil
}

// Rename 修改家庭名称。只有主人可以改，和邀请、移除家人的权限一致。
func (s *HouseholdService) Rename(ctx context.Context, a Actor, name string) error {
	if !a.IsOwner() {
		return errOwnerOnly
	}
	name, err := cleanText("家庭名称", name, 1, 32)
	if err != nil {
		return err
	}
	if err := s.st.RenameHousehold(ctx, a.HouseholdID, name); err != nil {
		return fmt.Errorf("修改家庭名称: %w", err)
	}
	return nil
}

// CreateInvite 生成一个 48 小时有效、只能用一次的邀请。只有主人可以邀请。
func (s *HouseholdService) CreateInvite(ctx context.Context, a Actor) (*model.Invite, error) {
	if !a.IsOwner() {
		return nil, errOwnerOnly
	}
	token, err := newToken()
	if err != nil {
		return nil, err
	}
	inv := &model.Invite{
		HouseholdID: a.HouseholdID,
		Token:       token,
		CreatedBy:   a.UserID,
		ExpiresAt:   s.now().UTC().Add(inviteTTL),
	}
	if err := s.st.CreateInvite(ctx, inv); err != nil {
		return nil, fmt.Errorf("保存邀请: %w", err)
	}
	return inv, nil
}

// InvitePreview 是点开邀请卡片时看到的内容。
type InvitePreview struct {
	HouseholdName string
	InviterName   string
	Status        string
	ExpiresAt     time.Time
}

// PreviewInvite 让被邀请的人先看看是谁邀请、能不能加入，再决定点不点「加入」。
func (s *HouseholdService) PreviewInvite(ctx context.Context, a Actor, token string) (InvitePreview, error) {
	inv, err := s.st.InviteByToken(ctx, token)
	if errors.Is(err, store.ErrNotFound) {
		return InvitePreview{}, errInviteNotFound
	}
	if err != nil {
		return InvitePreview{}, fmt.Errorf("查询邀请: %w", err)
	}
	h, err := s.st.HouseholdByID(ctx, inv.HouseholdID)
	if errors.Is(err, store.ErrNotFound) {
		return InvitePreview{}, errInviteNotFound // 家庭已经不存在了
	}
	if err != nil {
		return InvitePreview{}, fmt.Errorf("查询家庭: %w", err)
	}

	inviter := "家人"
	if m, err := s.st.MemberInHousehold(ctx, inv.HouseholdID, inv.CreatedBy); err == nil && m.DisplayName != "" {
		inviter = m.DisplayName
	}
	return InvitePreview{
		HouseholdName: h.Name,
		InviterName:   inviter,
		Status:        inviteStatus(inv, a, s.now().UTC()),
		ExpiresAt:     inv.ExpiresAt,
	}, nil
}

// Join 用邀请 token 加入家庭。所有检查和修改在一个事务里完成，中途失败不会留下一半的数据。
func (s *HouseholdService) Join(ctx context.Context, a Actor, token string) error {
	now := s.now().UTC()
	return s.st.Tx(ctx, func(tx *store.Store) error {
		inv, err := tx.InviteByToken(ctx, token)
		if errors.Is(err, store.ErrNotFound) {
			return errInviteNotFound
		}
		if err != nil {
			return fmt.Errorf("查询邀请: %w", err)
		}
		switch inviteStatus(inv, a, now) {
		case InviteJoined:
			return errAlreadyJoined
		case InviteUsed:
			return errInviteUsed
		case InviteExpired:
			return errInviteExpired
		}

		// 只有当前家庭里只有自己、也没有猫时，才能丢掉它去加入新家庭；否则会丢数据。
		// 第一阶段不做两个家庭的数据合并。
		members, err := tx.CountMembers(ctx, a.HouseholdID)
		if err != nil {
			return fmt.Errorf("统计成员: %w", err)
		}
		pets, err := tx.CountPets(ctx, a.HouseholdID)
		if err != nil {
			return fmt.Errorf("统计猫咪: %w", err)
		}
		if members > 1 || pets > 0 {
			return errHasHouseholdData
		}

		// 条件更新抢占邀请：并发时只有一个人能把 used_by 从 NULL 改成自己
		n, err := tx.MarkInviteUsed(ctx, inv.ID, a.UserID, now)
		if err != nil {
			return fmt.Errorf("标记邀请已使用: %w", err)
		}
		if n == 0 {
			return errInviteUsed
		}

		if _, err := tx.DeleteMember(ctx, a.HouseholdID, a.UserID); err != nil {
			return fmt.Errorf("离开旧家庭: %w", err)
		}
		if err := tx.DeleteHousehold(ctx, a.HouseholdID); err != nil {
			return fmt.Errorf("删除空的旧家庭: %w", err)
		}
		m := &model.Member{HouseholdID: inv.HouseholdID, UserID: a.UserID, Role: model.RoleMember, JoinedAt: now}
		if err := tx.CreateMember(ctx, m); err != nil {
			return fmt.Errorf("加入新家庭: %w", err)
		}
		return nil
	})
}

// RemoveMember 移除家庭成员。userID 是自己时表示「退出家庭」。
// 规则：主人可以移除别人，但不能退出；普通成员只能退出，不能移除别人。
func (s *HouseholdService) RemoveMember(ctx context.Context, a Actor, userID uint64) error {
	if userID == a.UserID {
		if a.IsOwner() {
			return apperr.Conflict("OWNER_CANNOT_LEAVE", "家庭主人暂时不能退出家庭")
		}
	} else if !a.IsOwner() {
		return errOwnerOnly
	}

	// 只删普通家人：如果自己恰好在这一刻成了主人（原主人注销，主人转给了自己），这次退出不会生效。
	// 人走了，他在这个家里收到的消息也一起删掉，和删成员放在同一个事务里
	var n int64
	err := s.st.Tx(ctx, func(tx *store.Store) error {
		var err error
		if n, err = tx.DeleteRegularMember(ctx, a.HouseholdID, userID); err != nil {
			return fmt.Errorf("移除成员: %w", err)
		}
		if n == 0 {
			return nil
		}
		if err := tx.DeleteMessagesOf(ctx, a.HouseholdID, userID); err != nil {
			return fmt.Errorf("删除成员的消息: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if n == 0 {
		if userID == a.UserID {
			return errMembershipChanged
		}
		return apperr.NotFound("MEMBER_NOT_FOUND", "这位家人不在家庭里")
	}
	return nil
}

// DeleteAccount 注销账号，立即删除，不能恢复。
//   - 家里还有别人：只删自己。猫和记录留给家里；自己是主人的话，主人转给最早加入的家人。
//   - 家里只剩自己：整个家庭的数据（猫、记录、照片、提醒、邀请）一起删除，云存储文件在事务提交后删除。
//
// 注销后再用同一个微信打开小程序，会作为新用户重新开始。
func (s *HouseholdService) DeleteAccount(ctx context.Context, a Actor) error {
	var files []string
	err := s.st.Tx(ctx, func(tx *store.Store) error {
		// 先锁住家庭这一行，同一个家庭里的注销就会排队执行。
		// 不锁的话，两个人同时注销都会以为「家里还有别人」，结果谁都没删家庭数据，留下一个没人能访问的家庭
		if err := tx.LockHousehold(ctx, a.HouseholdID); err != nil {
			return fmt.Errorf("锁定家庭: %w", err)
		}
		// 再删自己发出的邀请（只有主人能发）。正在用这些邀请加入的人会因为邀请没了而失败，
		// 不会加入一个马上被删除的家庭
		if err := tx.DeleteInvitesBy(ctx, a.HouseholdID, a.UserID); err != nil {
			return fmt.Errorf("删除邀请: %w", err)
		}
		members, err := tx.MembersOfForUpdate(ctx, a.HouseholdID)
		if err != nil {
			return fmt.Errorf("查询成员: %w", err)
		}
		var me *model.Member
		var others []model.Member
		for i := range members {
			if members[i].UserID == a.UserID {
				me = &members[i]
			} else {
				others = append(others, members[i])
			}
		}
		if me == nil {
			return errMembershipChanged // 刚刚被移出了家庭
		}

		if len(others) == 0 {
			if files, err = tx.PurgeHousehold(ctx, a.HouseholdID); err != nil {
				return fmt.Errorf("删除家庭数据: %w", err)
			}
		} else {
			// 角色以加锁读到的为准，不用请求开始时的 a.Role：排队期间原主人可能已经注销，把主人转给了自己。
			// others 按加入时间排好了序，第一个就是最早加入的家人
			if me.Role == model.RoleOwner {
				if err := tx.TransferOwner(ctx, a.HouseholdID, others[0].UserID); err != nil {
					return fmt.Errorf("转移家庭主人: %w", err)
				}
			}
			if _, err := tx.DeleteMember(ctx, a.HouseholdID, a.UserID); err != nil {
				return fmt.Errorf("退出家庭: %w", err)
			}
			if err := tx.DeleteMessagesOf(ctx, a.HouseholdID, a.UserID); err != nil {
				return fmt.Errorf("删除消息: %w", err)
			}
		}
		if err := tx.DeleteCredits(ctx, a.UserID); err != nil {
			return fmt.Errorf("删除推送额度: %w", err)
		}
		if err := tx.DeleteUser(ctx, a.UserID); err != nil {
			return fmt.Errorf("删除用户: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	// 事务提交后才删文件：先删文件、事务却回滚的话，数据还在，图片却没了
	deleteFilesLater(ctx, s.opt, files)
	return nil
}

// inviteStatus 判断一个邀请对某个人当前是什么状态。写成纯函数（不读数据库），方便单元测试。
func inviteStatus(inv *model.Invite, a Actor, now time.Time) string {
	switch {
	case inv.HouseholdID == a.HouseholdID:
		return InviteJoined
	case inv.UsedBy != nil:
		return InviteUsed
	case !now.Before(inv.ExpiresAt):
		return InviteExpired
	default:
		return InviteValid
	}
}

// newToken 生成 32 位十六进制的随机 token。
// 必须用 crypto/rand（密码学安全的随机数），math/rand 的结果可以被预测，别人能猜出 token。
func newToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("生成随机 token: %w", err)
	}
	return hex.EncodeToString(b), nil
}
