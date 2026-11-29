package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"cat-keeper/server/internal/apperr"
	"cat-keeper/server/internal/datex"
	"cat-keeper/server/internal/model"
	"cat-keeper/server/internal/store"
)

const (
	maxPhotos        = 9
	maxDoneReminders = 20
	defaultPageSize  = 20
	maxPageSize      = 50
	maxWeightDays    = 3650
)

var errRecordNotFound = apperr.NotFound("RECORD_NOT_FOUND", "记录不存在")

// RecordService 负责健康记录和照片。
type RecordService struct {
	st        *store.Store
	opt       Options
	pets      *PetService
	reminders *ReminderService
}

// RecordInput 是新建或修改记录时提交的表单（修改时也是完整表单）。
type RecordInput struct {
	Type        string
	OccurredOn  datex.Date
	Title       string
	WeightGrams *uint32
	CostCents   *uint32
	Hospital    string
	Note        string
	Photos      []string // 云存储 fileID，按显示顺序

	// NextReminder 只在新建时使用：不为 nil 时，在同一个事务里建一条「下次提醒」。
	NextReminder *ReminderDraft

	// DoneReminderIDs 只在新建时使用：这些提醒在同一个事务里标记为完成，并关联这条新记录。
	// 比如提前驱虫了，原来那条驱虫提醒就不会到期再推送。不是这只猫的、已经完成或取消的提醒会被跳过。
	DoneReminderIDs []uint64
}

// RecordPage 是一页记录。NextCursor 为空表示没有下一页。
type RecordPage struct {
	Items      []model.Record
	NextCursor string
}

// List 按日期倒序分页列出一只猫的记录。typ 为空表示全部类型。
func (s *RecordService) List(ctx context.Context, a Actor, petID uint64, typ, cursor string, limit int) (RecordPage, error) {
	if _, err := s.pets.Get(ctx, a, petID); err != nil {
		return RecordPage{}, err
	}
	if typ != "" && !model.ValidType(typ) {
		return RecordPage{}, apperr.Invalid("记录类型不正确")
	}
	cur, err := parseCursor(cursor)
	if err != nil {
		return RecordPage{}, err
	}
	if limit <= 0 {
		limit = defaultPageSize
	}
	limit = min(limit, maxPageSize) // min 是 Go 1.21 起的内置函数

	// 多查一条：查到了说明还有下一页，这样不用再单独查总数
	rs, err := s.st.RecordsOfPet(ctx, a.HouseholdID, petID, typ, cur, limit+1)
	if err != nil {
		return RecordPage{}, fmt.Errorf("查询记录: %w", err)
	}
	page := RecordPage{Items: rs}
	if len(rs) > limit {
		page.Items = rs[:limit]
		page.NextCursor = formatCursor(page.Items[limit-1])
	}
	if err := s.attachPhotos(ctx, page.Items); err != nil {
		return RecordPage{}, err
	}
	return page, nil
}

// Get 查一条记录和它的照片。
func (s *RecordService) Get(ctx context.Context, a Actor, id uint64) (*model.Record, error) {
	r, err := s.st.Record(ctx, a.HouseholdID, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, errRecordNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询记录 %d: %w", id, err)
	}
	list := []model.Record{*r}
	if err := s.attachPhotos(ctx, list); err != nil {
		return nil, err
	}
	return &list[0], nil
}

// Create 给一只猫新建记录。已归档的猫不能新建。保存成功后告诉家里其他人（家人动态）。
func (s *RecordService) Create(ctx context.Context, a Actor, petID uint64, in RecordInput) (*model.Record, error) {
	pet, err := s.pets.activePet(ctx, a, petID)
	if err != nil {
		return nil, err
	}
	in, err = s.validate(in)
	if err != nil {
		return nil, err
	}
	// 「下次提醒」也要在动数据库之前校验完，免得记录存进去了才发现提醒不合法
	var next *ReminderInput
	if in.NextReminder != nil {
		ri, err := s.reminders.validate(ReminderInput{
			PetID: petID, Type: in.Type, Title: in.NextReminder.Title, DueOn: in.NextReminder.DueOn,
		})
		if err != nil {
			return nil, err
		}
		next = &ri
	}
	if len(in.DoneReminderIDs) > maxDoneReminders {
		return nil, apperr.Invalid(fmt.Sprintf("一次最多完成 %d 条提醒", maxDoneReminders))
	}
	r := &model.Record{
		HouseholdID: a.HouseholdID,
		PetID:       petID,
		Type:        in.Type,
		OccurredOn:  in.OccurredOn,
		Title:       in.Title,
		WeightGrams: in.WeightGrams,
		CostCents:   in.CostCents,
		Hospital:    in.Hospital,
		Note:        in.Note,
		CreatedBy:   a.UserID,
	}
	// 记录、照片、完成旧提醒、下次提醒在同一个事务里保存：不会出现「记录存了、提醒没改」的半成品
	var done int64 // 顺带完成了几条提醒，写进家人动态里
	err = s.st.Tx(ctx, func(tx *store.Store) error {
		if err := tx.CreateRecord(ctx, r); err != nil {
			return fmt.Errorf("保存记录: %w", err)
		}
		if _, err := tx.ReplacePhotos(ctx, r.ID, in.Photos); err != nil {
			return fmt.Errorf("保存照片: %w", err)
		}
		// 先完成旧提醒、再建下次提醒：这样新建的那条一定不会被一起标记为完成
		if len(in.DoneReminderIDs) > 0 {
			n, err := tx.CompletePendingReminders(ctx, a.HouseholdID, petID, in.DoneReminderIDs, r.ID)
			if err != nil {
				return fmt.Errorf("完成提醒: %w", err)
			}
			done = n
		}
		if next != nil {
			if _, err := s.reminders.insert(ctx, tx, a, *next, &r.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	content := fmt.Sprintf("%s给%s记了一笔「%s」", actorName(a), pet.Name, recordLabel(in.Title, in.Type))
	if done > 0 {
		content += fmt.Sprintf("，完成了 %d 条提醒", done)
	}
	notifyFamily(ctx, s.st, s.opt, a, model.Message{
		Kind: model.MessageRecordCreated, Type: in.Type, PetID: petID, RecordID: &r.ID, Content: content,
	})
	return s.Get(ctx, a, r.ID)
}

// Update 用完整表单修改记录。被去掉的照片在保存成功后从云存储删除。
func (s *RecordService) Update(ctx context.Context, a Actor, id uint64, in RecordInput) (*model.Record, error) {
	if _, err := s.Get(ctx, a, id); err != nil {
		return nil, err
	}
	in, err := s.validate(in)
	if err != nil {
		return nil, err
	}
	var removed []string
	err = s.st.Tx(ctx, func(tx *store.Store) error {
		err := tx.UpdateRecord(ctx, a.HouseholdID, id, map[string]any{
			"type":         in.Type,
			"occurred_on":  in.OccurredOn,
			"title":        in.Title,
			"weight_grams": in.WeightGrams,
			"cost_cents":   in.CostCents,
			"hospital":     in.Hospital,
			"note":         in.Note,
		})
		if err != nil {
			return fmt.Errorf("修改记录 %d: %w", id, err)
		}
		if removed, err = tx.ReplacePhotos(ctx, id, in.Photos); err != nil {
			return fmt.Errorf("保存照片: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// 事务提交之后才删文件：如果先删文件、事务却回滚了，记录就会指向一张已经不存在的图片
	deleteFilesLater(ctx, s.opt, removed)
	return s.Get(ctx, a, id)
}

// Delete 删除记录：同一个事务里删照片行和记录本身，提交后再删云存储文件。
func (s *RecordService) Delete(ctx context.Context, a Actor, id uint64) error {
	if _, err := s.Get(ctx, a, id); err != nil {
		return err
	}
	var removed []string
	err := s.st.Tx(ctx, func(tx *store.Store) error {
		var err error
		if removed, err = tx.ReplacePhotos(ctx, id, nil); err != nil {
			return fmt.Errorf("删除照片: %w", err)
		}
		if err := tx.UnlinkRecord(ctx, a.HouseholdID, id); err != nil {
			return fmt.Errorf("解除提醒关联: %w", err)
		}
		if err := tx.UnlinkMessagesRecord(ctx, a.HouseholdID, id); err != nil {
			return fmt.Errorf("解除消息关联: %w", err)
		}
		if err := tx.DeleteRecord(ctx, a.HouseholdID, id); err != nil {
			return fmt.Errorf("删除记录 %d: %w", id, err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	deleteFilesLater(ctx, s.opt, removed)
	return nil
}

// Weights 返回一只猫最近 days 天的体重点，给体重曲线用。
func (s *RecordService) Weights(ctx context.Context, a Actor, petID uint64, days int) ([]store.WeightPoint, error) {
	if _, err := s.pets.Get(ctx, a, petID); err != nil {
		return nil, err
	}
	if days <= 0 {
		days = 365
	}
	days = min(days, maxWeightDays)
	since := datex.Today(s.opt.Now()).AddDays(-days)
	pts, err := s.st.Weights(ctx, a.HouseholdID, petID, since)
	if err != nil {
		return nil, fmt.Errorf("查询体重: %w", err)
	}
	return pts, nil
}

// CostSummary 是一只猫一年的花费：合计、按类型拆开，以及有花费记录的所有年份（给前端切换年份用）。
type CostSummary struct {
	Year       int
	TotalCents uint64
	Count      int64 // 有几条记录填了花费
	ByType     []store.TypeCost
	Years      []int
}

// Costs 汇总一只猫某一年的花费。year 为 0 表示今年（北京时间）。已归档的猫也能看。
func (s *RecordService) Costs(ctx context.Context, a Actor, petID uint64, year int) (CostSummary, error) {
	if _, err := s.pets.Get(ctx, a, petID); err != nil {
		return CostSummary{}, err
	}
	if year == 0 {
		year = datex.Today(s.opt.Now()).Year()
	}
	// 只挡住明显不对的输入；范围内没有记录的年份正常返回 0
	if year < 1900 || year > 2100 {
		return CostSummary{}, apperr.Invalid("年份不正确")
	}
	// 一年 = [当年 1 月 1 日, 下一年 1 月 1 日)，左闭右开，不用操心 12 月 31 日算不算进去
	from := datex.New(year, time.January, 1)
	byType, err := s.st.CostsOfPet(ctx, a.HouseholdID, petID, from, from.AddYears(1))
	if err != nil {
		return CostSummary{}, fmt.Errorf("汇总花费: %w", err)
	}
	years, err := s.st.CostYearsOfPet(ctx, a.HouseholdID, petID)
	if err != nil {
		return CostSummary{}, fmt.Errorf("查询有花费的年份: %w", err)
	}
	sum := CostSummary{Year: year, ByType: byType, Years: years}
	for _, c := range byType {
		sum.TotalCents += c.TotalCents
		sum.Count += c.Count
	}
	return sum, nil
}

// 记一笔时，「医院」下面最多列出几家常去的医院
const maxHospitals = 8

// Hospitals 列出家里记过的医院，最近去过的在前。记一笔时点一下就能填上，不用每次手打。
func (s *RecordService) Hospitals(ctx context.Context, a Actor) ([]string, error) {
	names, err := s.st.RecentHospitals(ctx, a.HouseholdID, maxHospitals)
	if err != nil {
		return nil, fmt.Errorf("查询常去的医院: %w", err)
	}
	return names, nil
}

// PetStats 是首页「小发现」要用的几项统计。体重趋势和年龄前端用已有的数据自己算，不放在这里。
type PetStats struct {
	RecordCount   int64        // 一共记了几笔
	RecorderCount int          // 有几个人记过，包括已经离开家庭的人
	TopRecorder   *TopRecorder // 记得最多的人；有人并列第一、或者这个人已经不在家里时是 nil
	LastVisitOn   *datex.Date  // 最近一次就诊的日期；没有就诊记录时是 nil
	YearCostCents uint64       // 今年（北京时间）的花费合计
}

// TopRecorder 是给这只猫记得最多的家人。
type TopRecorder struct {
	UserID      uint64
	DisplayName string
	Count       int64
}

// Stats 汇总一只猫的几项统计，给首页的「小发现」拼句子用。已归档的猫也能看。
func (s *RecordService) Stats(ctx context.Context, a Actor, petID uint64) (PetStats, error) {
	if _, err := s.pets.Get(ctx, a, petID); err != nil {
		return PetStats{}, err
	}
	counts, err := s.st.RecordCountsByUser(ctx, a.HouseholdID, petID)
	if err != nil {
		return PetStats{}, fmt.Errorf("统计记录人: %w", err)
	}
	stats := PetStats{RecorderCount: len(counts)}
	for _, c := range counts {
		stats.RecordCount += c.Count
	}
	// 只有一个人记过，或者第一名比第二名多，才说谁「记得最多」；并列第一时不挑某一个人。
	// || 是短路求值：只有一个人时不会去读 counts[1]，不会越界
	if len(counts) > 0 && (len(counts) == 1 || counts[0].Count > counts[1].Count) {
		m, err := s.st.MemberInHousehold(ctx, a.HouseholdID, counts[0].UserID)
		switch {
		case err == nil:
			stats.TopRecorder = &TopRecorder{UserID: m.UserID, DisplayName: m.DisplayName, Count: counts[0].Count}
		case !errors.Is(err, store.ErrNotFound):
			return PetStats{}, fmt.Errorf("查询记录人 %d: %w", counts[0].UserID, err)
		}
		// 查不到说明这个人已经离开家庭，不点他的名，TopRecorder 留空
	}

	// 最近一次就诊：复用记录列表的查询，只按类型筛、取第一条（列表本来就是日期倒序）
	visits, err := s.st.RecordsOfPet(ctx, a.HouseholdID, petID, model.TypeVisit, nil, 1)
	if err != nil {
		return PetStats{}, fmt.Errorf("查询最近一次就诊: %w", err)
	}
	if len(visits) > 0 {
		stats.LastVisitOn = &visits[0].OccurredOn
	}

	// 今年的花费：和花费卡片用同一个按类型汇总的查询，再把各类型加起来
	from := datex.New(datex.Today(s.opt.Now()).Year(), time.January, 1)
	byType, err := s.st.CostsOfPet(ctx, a.HouseholdID, petID, from, from.AddYears(1))
	if err != nil {
		return PetStats{}, fmt.Errorf("汇总今年的花费: %w", err)
	}
	for _, c := range byType {
		stats.YearCostCents += c.TotalCents
	}
	return stats, nil
}

// attachPhotos 给一批记录填上照片。直接修改切片里的元素，所以用下标遍历而不是 for _, r := range
// （range 拿到的 r 是元素的副本，改它不会影响切片里的数据）。
func (s *RecordService) attachPhotos(ctx context.Context, rs []model.Record) error {
	ids := make([]uint64, len(rs))
	for i := range rs {
		ids[i] = rs[i].ID
	}
	photos, err := s.st.PhotosOf(ctx, ids)
	if err != nil {
		return fmt.Errorf("查询照片: %w", err)
	}
	for i := range rs {
		rs[i].Photos = photos[rs[i].ID]
	}
	return nil
}

// validate 校验并整理记录表单。
func (s *RecordService) validate(in RecordInput) (RecordInput, error) {
	if !model.ValidType(in.Type) {
		return in, apperr.Invalid("记录类型不正确")
	}
	if in.OccurredOn.IsZero() {
		return in, apperr.Invalid("请选择日期")
	}
	today := datex.Today(s.opt.Now())
	// 允许到明天：手机时区设置不对时，前端算出的「今天」可能比服务端早一天
	if in.OccurredOn.After(today.AddDays(1)) {
		return in, apperr.Invalid("日期不能晚于明天")
	}
	if in.OccurredOn.Before(today.AddYears(-40)) {
		return in, apperr.Invalid("日期太早了，请检查一下")
	}

	var err error
	if in.Title, err = cleanText("名称", in.Title, 0, 50); err != nil {
		return in, err
	}
	if in.Hospital, err = cleanText("医院", in.Hospital, 0, 50); err != nil {
		return in, err
	}
	if in.Note, err = cleanText("备注", in.Note, 0, 1000); err != nil {
		return in, err
	}

	if in.WeightGrams != nil && (*in.WeightGrams < 100 || *in.WeightGrams > 20000) {
		return in, apperr.Invalid("体重需要在 0.1 到 20 公斤之间")
	}
	if in.Type == model.TypeWeight && in.WeightGrams == nil {
		return in, apperr.Invalid("称重记录需要填写体重")
	}
	if in.CostCents != nil && *in.CostCents > 100_000_000 { // 数字里的下划线只是分隔符，方便读：1 亿分 = 100 万元
		return in, apperr.Invalid("花费不能超过 100 万元")
	}

	if len(in.Photos) > maxPhotos {
		return in, apperr.Invalid(fmt.Sprintf("最多 %d 张照片", maxPhotos))
	}
	seen := make(map[string]bool, len(in.Photos))
	for _, id := range in.Photos {
		if err := checkFileID(s.opt, id); err != nil {
			return in, err
		}
		if seen[id] {
			return in, apperr.Invalid("照片重复了")
		}
		seen[id] = true
	}
	return in, nil
}

// 游标格式是 "2026-11-26_123"（日期_id）。对前端来说它只是一个不透明的字符串，原样传回来即可。
func formatCursor(r model.Record) string {
	return r.OccurredOn.String() + "_" + strconv.FormatUint(r.ID, 10)
}

func parseCursor(s string) (*store.RecordCursor, error) {
	if s == "" {
		return nil, nil
	}
	datePart, idPart, ok := strings.Cut(s, "_")
	d, dateErr := datex.Parse(datePart)
	id, idErr := strconv.ParseUint(idPart, 10, 64)
	if !ok || dateErr != nil || idErr != nil || id == 0 {
		return nil, apperr.Invalid("分页参数不正确")
	}
	return &store.RecordCursor{OccurredOn: d, ID: id}, nil
}
