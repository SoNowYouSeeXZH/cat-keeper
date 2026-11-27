package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"cat-keeper/server/internal/apperr"
	"cat-keeper/server/internal/datex"
	"cat-keeper/server/internal/service"
	"cat-keeper/server/internal/store"
)

type reminderDTO struct {
	ID             uint64     `json:"id"`
	PetID          uint64     `json:"pet_id"`
	PetName        string     `json:"pet_name"`
	Type           string     `json:"type"`
	Title          string     `json:"title"`
	DueOn          datex.Date `json:"due_on"`
	Status         string     `json:"status"`
	SourceRecordID *uint64    `json:"source_record_id"`
	DoneRecordID   *uint64    `json:"done_record_id"`
	CreatedAt      time.Time  `json:"created_at"`
}

func toReminderDTO(r *store.ReminderRow) reminderDTO {
	return reminderDTO{
		ID:             r.ID,
		PetID:          r.PetID,
		PetName:        r.PetName,
		Type:           r.Type,
		Title:          r.Title,
		DueOn:          r.DueOn,
		Status:         r.Status,
		SourceRecordID: r.SourceRecordID,
		DoneRecordID:   r.DoneRecordID,
		CreatedAt:      r.CreatedAt,
	}
}

// listReminders 对应 GET /reminders?status=pending&until=YYYY-MM-DD。
func (h *api) listReminders(c *gin.Context) error {
	var until *datex.Date
	if s := c.Query("until"); s != "" {
		d, err := datex.Parse(s)
		if err != nil {
			return apperr.Invalid("until " + err.Error())
		}
		until = &d
	}
	rows, err := h.svc.Reminders.List(c.Request.Context(), actorOf(c), c.Query("status"), until)
	if err != nil {
		return err
	}
	items := make([]reminderDTO, 0, len(rows))
	for i := range rows {
		items = append(items, toReminderDTO(&rows[i]))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
	return nil
}

// getReminder 对应 GET /reminders/:id（提醒编辑页用）。
func (h *api) getReminder(c *gin.Context) error {
	id, err := pathID(c, "id")
	if err != nil {
		return err
	}
	row, err := h.svc.Reminders.Get(c.Request.Context(), actorOf(c), id)
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, toReminderDTO(row))
	return nil
}

// createReminder 对应 POST /reminders。
func (h *api) createReminder(c *gin.Context) error {
	var req struct {
		PetID uint64     `json:"pet_id"`
		Type  string     `json:"type"`
		Title string     `json:"title"`
		DueOn datex.Date `json:"due_on"`
	}
	if err := bindJSON(c, &req); err != nil {
		return err
	}
	row, err := h.svc.Reminders.Create(c.Request.Context(), actorOf(c), service.ReminderInput{
		PetID: req.PetID, Type: req.Type, Title: req.Title, DueOn: req.DueOn,
	})
	if err != nil {
		return err
	}
	c.JSON(http.StatusCreated, toReminderDTO(row))
	return nil
}

// updateReminder 对应 PUT /reminders/:id：只改传了的字段（title、due_on 都可以不传）。
func (h *api) updateReminder(c *gin.Context) error {
	id, err := pathID(c, "id")
	if err != nil {
		return err
	}
	var req struct {
		Title *string     `json:"title"`
		DueOn *datex.Date `json:"due_on"`
	}
	if err := bindJSON(c, &req); err != nil {
		return err
	}
	row, err := h.svc.Reminders.Update(c.Request.Context(), actorOf(c), id, service.ReminderPatch{
		Title: req.Title, DueOn: req.DueOn,
	})
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, toReminderDTO(row))
	return nil
}

// doneReminder 对应 POST /reminders/:id/done，请求体可以带 {"record_id": 123}。
func (h *api) doneReminder(c *gin.Context) error {
	id, err := pathID(c, "id")
	if err != nil {
		return err
	}
	var req struct {
		RecordID *uint64 `json:"record_id"`
	}
	// 请求体可以为空：没有关联记录时，前端可以什么都不传
	if err := bindOptionalJSON(c, &req); err != nil {
		return err
	}
	row, err := h.svc.Reminders.Done(c.Request.Context(), actorOf(c), id, req.RecordID)
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, toReminderDTO(row))
	return nil
}

// cancelReminder 对应 POST /reminders/:id/cancel。
func (h *api) cancelReminder(c *gin.Context) error {
	id, err := pathID(c, "id")
	if err != nil {
		return err
	}
	row, err := h.svc.Reminders.Cancel(c.Request.Context(), actorOf(c), id)
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, toReminderDTO(row))
	return nil
}

// acceptSubscription 对应 POST /subscriptions：用户在弹窗里点了「允许」，记一次额度。
func (h *api) acceptSubscription(c *gin.Context) error {
	var req struct {
		TemplateID string `json:"template_id"`
	}
	if err := bindJSON(c, &req); err != nil {
		return err
	}
	n, err := h.svc.Subscriptions.Accept(c.Request.Context(), actorOf(c), req.TemplateID)
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, gin.H{"remaining": n})
	return nil
}

// getSubscription 对应 GET /subscriptions：「我的」页显示还能收到几次提醒推送。
func (h *api) getSubscription(c *gin.Context) error {
	st, err := h.svc.Subscriptions.Status(c.Request.Context(), actorOf(c))
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, gin.H{"enabled": st.Enabled, "remaining": st.Remaining, "max": st.Max})
	return nil
}
