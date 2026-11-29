package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"cat-keeper/server/internal/datex"
	"cat-keeper/server/internal/model"
	"cat-keeper/server/internal/service"
)

// recordRequest 是新建、修改记录时的请求体。
type recordRequest struct {
	Type        string     `json:"type"`
	OccurredOn  datex.Date `json:"occurred_on"`
	Title       string     `json:"title"`
	WeightGrams *uint32    `json:"weight_grams"` // 克；null 表示没称重
	CostCents   *uint32    `json:"cost_cents"`   // 分；null 表示没填
	Hospital    string     `json:"hospital"`
	Note        string     `json:"note"`
	Photos      []string   `json:"photos"`
	// 只在新建时有效：顺带建一条「下次提醒」
	NextReminder *struct {
		DueOn datex.Date `json:"due_on"`
		Title string     `json:"title"`
	} `json:"next_reminder"`
	// 只在新建时有效：同时把这些待办提醒标记为完成
	DoneReminderIDs []uint64 `json:"done_reminder_ids"`
}

func (r recordRequest) input() service.RecordInput {
	// 本地图片的地址换回 local:// 的 ID 再交给 service（见 storedFileID）
	photos := make([]string, len(r.Photos))
	for i, p := range r.Photos {
		photos[i] = storedFileID(p)
	}
	in := service.RecordInput{
		Type:            r.Type,
		OccurredOn:      r.OccurredOn,
		Title:           r.Title,
		WeightGrams:     r.WeightGrams,
		CostCents:       r.CostCents,
		Hospital:        r.Hospital,
		Note:            r.Note,
		Photos:          photos,
		DoneReminderIDs: r.DoneReminderIDs,
	}
	if r.NextReminder != nil {
		in.NextReminder = &service.ReminderDraft{DueOn: r.NextReminder.DueOn, Title: r.NextReminder.Title}
	}
	return in
}

type recordDTO struct {
	ID          uint64     `json:"id"`
	PetID       uint64     `json:"pet_id"`
	Type        string     `json:"type"`
	OccurredOn  datex.Date `json:"occurred_on"`
	Title       string     `json:"title"`
	WeightGrams *uint32    `json:"weight_grams"`
	CostCents   *uint32    `json:"cost_cents"`
	Hospital    string     `json:"hospital"`
	Note        string     `json:"note"`
	Photos      []string   `json:"photos"` // 云存储的 fileID，或者本地图片能直接显示的地址
	CreatedBy   uint64     `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
}

// toRecordDTO 转成返回给前端的格式。c 用来拼出本地图片的完整地址（见 fileURL）。
func toRecordDTO(c *gin.Context, r *model.Record) recordDTO {
	photos := make([]string, 0, len(r.Photos))
	for _, p := range r.Photos {
		photos = append(photos, fileURL(c, p.FileID))
	}
	return recordDTO{
		ID:          r.ID,
		PetID:       r.PetID,
		Type:        r.Type,
		OccurredOn:  r.OccurredOn,
		Title:       r.Title,
		WeightGrams: r.WeightGrams,
		CostCents:   r.CostCents,
		Hospital:    r.Hospital,
		Note:        r.Note,
		Photos:      photos,
		CreatedBy:   r.CreatedBy,
		CreatedAt:   r.CreatedAt,
	}
}

// queryInt 读取查询参数里的整数，没传或不是数字时返回 0（由 service 换成默认值）。
func queryInt(c *gin.Context, name string) int {
	n, err := strconv.Atoi(c.Query(name))
	if err != nil {
		return 0
	}
	return n
}

// listRecords 对应 GET /pets/:id/records?type=&cursor=&limit=。
func (h *api) listRecords(c *gin.Context) error {
	petID, err := pathID(c, "id")
	if err != nil {
		return err
	}
	page, err := h.svc.Records.List(c.Request.Context(), actorOf(c), petID,
		c.Query("type"), c.Query("cursor"), queryInt(c, "limit"))
	if err != nil {
		return err
	}
	items := make([]recordDTO, 0, len(page.Items))
	for i := range page.Items {
		items = append(items, toRecordDTO(c, &page.Items[i]))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "next_cursor": page.NextCursor})
	return nil
}

// createRecord 对应 POST /pets/:id/records。
func (h *api) createRecord(c *gin.Context) error {
	petID, err := pathID(c, "id")
	if err != nil {
		return err
	}
	var req recordRequest
	if err := bindJSON(c, &req); err != nil {
		return err
	}
	r, err := h.svc.Records.Create(c.Request.Context(), actorOf(c), petID, req.input())
	if err != nil {
		return err
	}
	c.JSON(http.StatusCreated, toRecordDTO(c, r))
	return nil
}

// getRecord 对应 GET /records/:id。
func (h *api) getRecord(c *gin.Context) error {
	id, err := pathID(c, "id")
	if err != nil {
		return err
	}
	r, err := h.svc.Records.Get(c.Request.Context(), actorOf(c), id)
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, toRecordDTO(c, r))
	return nil
}

// updateRecord 对应 PUT /records/:id（完整表单替换）。
func (h *api) updateRecord(c *gin.Context) error {
	id, err := pathID(c, "id")
	if err != nil {
		return err
	}
	var req recordRequest
	if err := bindJSON(c, &req); err != nil {
		return err
	}
	r, err := h.svc.Records.Update(c.Request.Context(), actorOf(c), id, req.input())
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, toRecordDTO(c, r))
	return nil
}

// deleteRecord 对应 DELETE /records/:id。
func (h *api) deleteRecord(c *gin.Context) error {
	id, err := pathID(c, "id")
	if err != nil {
		return err
	}
	if err := h.svc.Records.Delete(c.Request.Context(), actorOf(c), id); err != nil {
		return err
	}
	c.Status(http.StatusNoContent)
	return nil
}

type weightDTO struct {
	Date  datex.Date `json:"date"`
	Grams uint32     `json:"grams"`
}

// listWeights 对应 GET /pets/:id/weights?days=365。
func (h *api) listWeights(c *gin.Context) error {
	petID, err := pathID(c, "id")
	if err != nil {
		return err
	}
	pts, err := h.svc.Records.Weights(c.Request.Context(), actorOf(c), petID, queryInt(c, "days"))
	if err != nil {
		return err
	}
	items := make([]weightDTO, 0, len(pts))
	for _, p := range pts {
		items = append(items, weightDTO{Date: p.OccurredOn, Grams: p.WeightGrams})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
	return nil
}

type typeCostDTO struct {
	Type       string `json:"type"`
	TotalCents uint64 `json:"total_cents"`
	Count      int64  `json:"count"`
}

type costsDTO struct {
	Year       int           `json:"year"`
	TotalCents uint64        `json:"total_cents"`
	Count      int64         `json:"count"`
	ByType     []typeCostDTO `json:"by_type"` // 金额从高到低
	Years      []int         `json:"years"`   // 有花费记录的年份，最近的在前
}

// getCosts 对应 GET /pets/:id/costs?year=2026：一只猫一年的花费，按类型汇总。不传 year 表示今年。
func (h *api) getCosts(c *gin.Context) error {
	petID, err := pathID(c, "id")
	if err != nil {
		return err
	}
	sum, err := h.svc.Records.Costs(c.Request.Context(), actorOf(c), petID, queryInt(c, "year"))
	if err != nil {
		return err
	}
	byType := make([]typeCostDTO, 0, len(sum.ByType))
	for _, t := range sum.ByType {
		byType = append(byType, typeCostDTO{Type: t.Type, TotalCents: t.TotalCents, Count: t.Count})
	}
	// 一条花费记录都没有时 Years 是 nil，JSON 里会变成 null；换成空切片，前端拿到的总是数组
	years := sum.Years
	if years == nil {
		years = []int{}
	}
	c.JSON(http.StatusOK, costsDTO{Year: sum.Year, TotalCents: sum.TotalCents, Count: sum.Count, ByType: byType, Years: years})
	return nil
}

type topRecorderDTO struct {
	UserID      uint64 `json:"user_id"`
	DisplayName string `json:"display_name"`
	IsMe        bool   `json:"is_me"` // 前端用它决定说「你」还是说称呼
	Count       int64  `json:"count"`
}

type statsDTO struct {
	RecordCount   int64           `json:"record_count"`
	RecorderCount int             `json:"recorder_count"`
	TopRecorder   *topRecorderDTO `json:"top_recorder"`  // 指针：并列第一、或者这个人已经不在家里时是 null
	LastVisitOn   *datex.Date     `json:"last_visit_on"` // 指针：没有就诊记录时是 null
	YearCostCents uint64          `json:"year_cost_cents"`
}

// getStats 对应 GET /pets/:id/stats：首页「小发现」用的几项统计。
func (h *api) getStats(c *gin.Context) error {
	petID, err := pathID(c, "id")
	if err != nil {
		return err
	}
	a := actorOf(c)
	st, err := h.svc.Records.Stats(c.Request.Context(), a, petID)
	if err != nil {
		return err
	}
	out := statsDTO{
		RecordCount:   st.RecordCount,
		RecorderCount: st.RecorderCount,
		LastVisitOn:   st.LastVisitOn,
		YearCostCents: st.YearCostCents,
	}
	if t := st.TopRecorder; t != nil {
		out.TopRecorder = &topRecorderDTO{UserID: t.UserID, DisplayName: t.DisplayName, IsMe: t.UserID == a.UserID, Count: t.Count}
	}
	c.JSON(http.StatusOK, out)
	return nil
}

// listHospitals 对应 GET /hospitals：家里记过的医院，最近去过的在前。
func (h *api) listHospitals(c *gin.Context) error {
	names, err := h.svc.Records.Hospitals(c.Request.Context(), actorOf(c))
	if err != nil {
		return err
	}
	if names == nil {
		names = []string{}
	}
	c.JSON(http.StatusOK, gin.H{"items": names})
	return nil
}
