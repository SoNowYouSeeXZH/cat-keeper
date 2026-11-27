package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"cat-keeper/server/internal/apperr"
	"cat-keeper/server/internal/service"
)

// api 持有 handler 需要的依赖，所有 handler 都写成它的方法。
type api struct {
	log *slog.Logger
	svc *service.Services
}

// session 对应 POST /session：找或建用户和默认家庭。
func (h *api) session(c *gin.Context) error {
	actor, err := h.svc.Users.Bootstrap(c.Request.Context(), c.GetString(ctxOpenID))
	if err != nil {
		return err
	}
	return h.respondMe(c, actor)
}

// login 对应 POST /login（自建服务器模式）：用 wx.login 拿到的 code 登录，返回 token 和「我」的信息。
// 这个接口不经过 Identity 中间件：调用它的时候小程序还没有 token，正是来拿 token 的。
func (h *api) login(c *gin.Context) error {
	var req struct {
		Code string `json:"code"`
	}
	if err := bindJSON(c, &req); err != nil {
		return err
	}
	ctx := c.Request.Context()
	res, err := h.svc.Users.Login(ctx, req.Code)
	if err != nil {
		return err
	}
	me, err := h.svc.Household.Me(ctx, res.Actor)
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, loginDTO{Token: res.Token, Me: toMeDTO(me)})
	return nil
}

// getMe 对应 GET /me。
func (h *api) getMe(c *gin.Context) error {
	return h.respondMe(c, actorOf(c))
}

// updateMe 对应 PUT /me，目前只能改称呼。
func (h *api) updateMe(c *gin.Context) error {
	// 用指针区分「没传这个字段」和「传了空字符串」：前者是请求错误，后者表示清空称呼
	var req struct {
		DisplayName *string `json:"display_name"`
	}
	if err := bindJSON(c, &req); err != nil {
		return err
	}
	if req.DisplayName == nil {
		return apperr.Invalid("缺少 display_name")
	}
	ctx := c.Request.Context()
	if err := h.svc.Household.UpdateDisplayName(ctx, actorOf(c), *req.DisplayName); err != nil {
		return err
	}
	// 重新解析一次身份，拿到改过之后的称呼
	actor, err := h.svc.Users.ResolveActor(ctx, c.GetString(ctxOpenID))
	if err != nil {
		return err
	}
	return h.respondMe(c, actor)
}

// respondMe 查出家庭信息，返回「我」的完整信息。
func (h *api) respondMe(c *gin.Context, a service.Actor) error {
	me, err := h.svc.Household.Me(c.Request.Context(), a)
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, toMeDTO(me))
	return nil
}

// deleteMe 对应 DELETE /me：注销账号，立即删除。规则见 HouseholdService.DeleteAccount。
func (h *api) deleteMe(c *gin.Context) error {
	if err := h.svc.Household.DeleteAccount(c.Request.Context(), actorOf(c)); err != nil {
		return err
	}
	c.Status(http.StatusNoContent)
	return nil
}

// getHousehold 对应 GET /household：家庭信息和成员列表。
func (h *api) getHousehold(c *gin.Context) error {
	a := actorOf(c)
	d, err := h.svc.Household.Detail(c.Request.Context(), a)
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, toHouseholdDetailDTO(d, a.UserID))
	return nil
}

// updateHousehold 对应 PUT /household：主人修改家庭名称，返回修改后的家庭信息和成员列表。
func (h *api) updateHousehold(c *gin.Context) error {
	var req struct {
		Name string `json:"name"`
	}
	if err := bindJSON(c, &req); err != nil {
		return err
	}
	a := actorOf(c)
	ctx := c.Request.Context()
	if err := h.svc.Household.Rename(ctx, a, req.Name); err != nil {
		return err
	}
	d, err := h.svc.Household.Detail(ctx, a)
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, toHouseholdDetailDTO(d, a.UserID))
	return nil
}

// createInvite 对应 POST /household/invites。
func (h *api) createInvite(c *gin.Context) error {
	inv, err := h.svc.Household.CreateInvite(c.Request.Context(), actorOf(c))
	if err != nil {
		return err
	}
	c.JSON(http.StatusCreated, inviteDTO{Token: inv.Token, ExpiresAt: inv.ExpiresAt})
	return nil
}

// previewInvite 对应 GET /household/invites/:token。
func (h *api) previewInvite(c *gin.Context) error {
	token := c.Param("token")
	// token 一定是 32 位；长度不对的直接当不存在处理，不用去查库
	if len(token) != 32 {
		return apperr.NotFound("INVITE_NOT_FOUND", "邀请不存在")
	}
	p, err := h.svc.Household.PreviewInvite(c.Request.Context(), actorOf(c), token)
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, invitePreviewDTO{
		HouseholdName: p.HouseholdName,
		InviterName:   p.InviterName,
		Status:        p.Status,
		ExpiresAt:     p.ExpiresAt,
	})
	return nil
}

// joinHousehold 对应 POST /household/join，成功后返回新的「我」。
func (h *api) joinHousehold(c *gin.Context) error {
	var req struct {
		Token string `json:"token"`
	}
	if err := bindJSON(c, &req); err != nil {
		return err
	}
	if len(req.Token) != 32 {
		return apperr.NotFound("INVITE_NOT_FOUND", "邀请不存在")
	}
	ctx := c.Request.Context()
	if err := h.svc.Household.Join(ctx, actorOf(c), req.Token); err != nil {
		return err
	}
	actor, err := h.svc.Users.ResolveActor(ctx, c.GetString(ctxOpenID))
	if err != nil {
		return err
	}
	return h.respondMe(c, actor)
}

// removeMember 对应 DELETE /household/members/:userId。传自己的 id 表示退出家庭。
func (h *api) removeMember(c *gin.Context) error {
	userID, err := pathID(c, "userId")
	if err != nil {
		return err
	}
	if err := h.svc.Household.RemoveMember(c.Request.Context(), actorOf(c), userID); err != nil {
		return err
	}
	c.Status(http.StatusNoContent)
	return nil
}
