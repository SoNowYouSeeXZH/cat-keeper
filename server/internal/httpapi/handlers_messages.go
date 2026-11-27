package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"cat-keeper/server/internal/model"
)

type messageDTO struct {
	ID         uint64    `json:"id"`
	Kind       string    `json:"kind"` // reminder_due / record_created / reminder_done / reminder_cancelled
	Type       string    `json:"type"` // 记录或提醒的类型，前端按它显示图标
	Content    string    `json:"content"`
	PetID      uint64    `json:"pet_id"`
	ReminderID *uint64   `json:"reminder_id"`
	RecordID   *uint64   `json:"record_id"` // 记录被删除后是 null
	Read       bool      `json:"read"`
	CreatedAt  time.Time `json:"created_at"`
}

func toMessageDTO(m *model.Message) messageDTO {
	return messageDTO{
		ID:         m.ID,
		Kind:       m.Kind,
		Type:       m.Type,
		Content:    m.Content,
		PetID:      m.PetID,
		ReminderID: m.ReminderID,
		RecordID:   m.RecordID,
		Read:       m.ReadAt != nil,
		CreatedAt:  m.CreatedAt,
	}
}

// listMessages 对应 GET /messages?cursor=&limit=：我的站内消息，最新的在前。
func (h *api) listMessages(c *gin.Context) error {
	page, err := h.svc.Messages.List(c.Request.Context(), actorOf(c), c.Query("cursor"), queryInt(c, "limit"))
	if err != nil {
		return err
	}
	items := make([]messageDTO, 0, len(page.Items))
	for i := range page.Items {
		items = append(items, toMessageDTO(&page.Items[i]))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "next_cursor": page.NextCursor})
	return nil
}

// unreadMessages 对应 GET /messages/unread：未读消息数，「我的」页和 tab 角标用。
func (h *api) unreadMessages(c *gin.Context) error {
	n, err := h.svc.Messages.UnreadCount(c.Request.Context(), actorOf(c))
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, gin.H{"count": n})
	return nil
}

// readMessages 对应 POST /messages/read：把我的消息全部标记为已读（打开消息页时调用）。
func (h *api) readMessages(c *gin.Context) error {
	if err := h.svc.Messages.MarkAllRead(c.Request.Context(), actorOf(c)); err != nil {
		return err
	}
	c.Status(http.StatusNoContent)
	return nil
}
