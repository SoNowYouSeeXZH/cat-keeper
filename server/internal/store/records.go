package store

import (
	"context"

	"cat-keeper/server/internal/datex"
	"cat-keeper/server/internal/model"
)

// RecordCursor 是分页游标：上一页最后一条记录的日期和 id。
// 列表按「日期倒序、id 倒序」排列，下一页就是排在这条之后的记录。
type RecordCursor struct {
	OccurredOn datex.Date
	ID         uint64
}

// RecordsOfPet 按日期倒序列出一只猫的记录。typ 为空表示不限类型；cursor 为 nil 表示第一页。
func (s *Store) RecordsOfPet(ctx context.Context, householdID, petID uint64, typ string, cursor *RecordCursor, limit int) ([]model.Record, error) {
	q := s.q(ctx).Where("household_id = ? AND pet_id = ?", householdID, petID)
	if typ != "" {
		q = q.Where("type = ?", typ)
	}
	if cursor != nil {
		// 「排在游标之后」：日期更早；或者日期相同但 id 更小
		q = q.Where("(occurred_on < ? OR (occurred_on = ? AND id < ?))", cursor.OccurredOn, cursor.OccurredOn, cursor.ID)
	}
	var rs []model.Record
	err := q.Order("occurred_on DESC, id DESC").Limit(limit).Find(&rs).Error
	return rs, translate(err)
}

// Record 在指定家庭里查一条记录。
func (s *Store) Record(ctx context.Context, householdID, id uint64) (*model.Record, error) {
	var r model.Record
	if err := s.q(ctx).Where("id = ? AND household_id = ?", id, householdID).Take(&r).Error; err != nil {
		return nil, translate(err)
	}
	return &r, nil
}

// CreateRecord 新建记录（不含照片，照片用 ReplacePhotos 保存）。
func (s *Store) CreateRecord(ctx context.Context, r *model.Record) error {
	return translate(s.q(ctx).Create(r).Error)
}

// UpdateRecord 用 map 更新记录的指定字段（map 不会跳过零值，原因见 UpdatePet）。
func (s *Store) UpdateRecord(ctx context.Context, householdID, id uint64, fields map[string]any) error {
	err := s.q(ctx).Model(&model.Record{}).
		Where("id = ? AND household_id = ?", id, householdID).
		Updates(fields).Error
	return translate(err)
}

// DeleteRecord 删除一条记录（照片要另外删）。
func (s *Store) DeleteRecord(ctx context.Context, householdID, id uint64) error {
	err := s.q(ctx).Where("id = ? AND household_id = ?", id, householdID).Delete(&model.Record{}).Error
	return translate(err)
}

// PhotosOf 一次查出多条记录的照片，按记录分组、按顺序排好。
// 列表页有 20 条记录时只查 1 次照片表，而不是 20 次（避免所谓的 N+1 查询）。
func (s *Store) PhotosOf(ctx context.Context, recordIDs []uint64) (map[uint64][]model.Photo, error) {
	out := make(map[uint64][]model.Photo, len(recordIDs))
	if len(recordIDs) == 0 {
		return out, nil
	}
	var ps []model.Photo
	err := s.q(ctx).Where("record_id IN ?", recordIDs).Order("record_id, sort").Find(&ps).Error
	if err != nil {
		return nil, translate(err)
	}
	for _, p := range ps {
		out[p.RecordID] = append(out[p.RecordID], p)
	}
	return out, nil
}

// ReplacePhotos 把记录的照片换成 fileIDs（按给定顺序），返回不再使用的旧 fileID，供之后删除云文件。
func (s *Store) ReplacePhotos(ctx context.Context, recordID uint64, fileIDs []string) ([]string, error) {
	var old []model.Photo
	if err := s.q(ctx).Where("record_id = ?", recordID).Find(&old).Error; err != nil {
		return nil, translate(err)
	}
	if err := s.q(ctx).Where("record_id = ?", recordID).Delete(&model.Photo{}).Error; err != nil {
		return nil, translate(err)
	}
	if len(fileIDs) > 0 {
		rows := make([]model.Photo, len(fileIDs))
		for i, id := range fileIDs {
			rows[i] = model.Photo{RecordID: recordID, FileID: id, Sort: uint8(i)}
		}
		// 传切片给 Create 会生成一条批量 INSERT
		if err := s.q(ctx).Create(&rows).Error; err != nil {
			return nil, translate(err)
		}
	}

	keep := make(map[string]bool, len(fileIDs))
	for _, id := range fileIDs {
		keep[id] = true
	}
	var removed []string
	for _, p := range old {
		if !keep[p.FileID] {
			removed = append(removed, p.FileID)
		}
	}
	return removed, nil
}

// WeightPoint 是体重曲线上的一个点。
type WeightPoint struct {
	OccurredOn  datex.Date
	WeightGrams uint32
}

// Weights 查一只猫从 since 开始的所有体重，按日期正序。
// 不只看「称重」类型：体检、就诊时顺手记的体重也算。
func (s *Store) Weights(ctx context.Context, householdID, petID uint64, since datex.Date) ([]WeightPoint, error) {
	var pts []WeightPoint
	err := s.q(ctx).Model(&model.Record{}).
		Select("occurred_on, weight_grams").
		Where("household_id = ? AND pet_id = ? AND weight_grams IS NOT NULL AND occurred_on >= ?", householdID, petID, since).
		Order("occurred_on, id").
		Scan(&pts).Error
	return pts, translate(err)
}

// TypeCost 是一种记录类型的花费合计。
type TypeCost struct {
	Type       string
	TotalCents uint64
	Count      int64 // 有几条记录填了花费
}

// CostsOfPet 按类型汇总一只猫在 [from, to) 这段日期里的花费，金额从高到低。没填花费（NULL）的记录不算。
// 求和交给数据库（GROUP BY + SUM），不用把每条记录都查出来再自己加。
func (s *Store) CostsOfPet(ctx context.Context, householdID, petID uint64, from, to datex.Date) ([]TypeCost, error) {
	var out []TypeCost
	err := s.q(ctx).Model(&model.Record{}).
		Select("type, SUM(cost_cents) AS total_cents, COUNT(*) AS count").
		Where("household_id = ? AND pet_id = ? AND cost_cents IS NOT NULL AND occurred_on >= ? AND occurred_on < ?",
			householdID, petID, from, to).
		Group("type").
		Order("total_cents DESC, type").
		Scan(&out).Error
	return out, translate(err)
}

// CostYearsOfPet 列出这只猫有花费记录的年份，最近的在前，给前端切换年份用。
func (s *Store) CostYearsOfPet(ctx context.Context, householdID, petID uint64) ([]int, error) {
	var years []int
	// Pluck 只取一列放进切片；列名里有括号时，GORM 会把它当作原样的 SQL 表达式
	err := s.q(ctx).Model(&model.Record{}).
		Where("household_id = ? AND pet_id = ? AND cost_cents IS NOT NULL", householdID, petID).
		Group("YEAR(occurred_on)").
		Order("YEAR(occurred_on) DESC").
		Pluck("YEAR(occurred_on)", &years).Error
	return years, translate(err)
}

// RecorderCount 是一个人给一只猫记了几笔。
type RecorderCount struct {
	UserID uint64
	Count  int64
}

// RecordCountsByUser 统计一只猫的记录分别是谁记的、各记了几笔，记得多的在前。
// 已经离开家庭的人记的记录还留在家里，也算在内。
func (s *Store) RecordCountsByUser(ctx context.Context, householdID, petID uint64) ([]RecorderCount, error) {
	var out []RecorderCount
	err := s.q(ctx).Model(&model.Record{}).
		Select("created_by AS user_id, COUNT(*) AS count").
		Where("household_id = ? AND pet_id = ?", householdID, petID).
		Group("created_by").
		Order("count DESC, created_by").
		Scan(&out).Error
	return out, translate(err)
}

// RecentHospitals 列出家里记录里填过的医院，去掉重复，最近去过的在前。
func (s *Store) RecentHospitals(ctx context.Context, householdID uint64, limit int) ([]string, error) {
	var names []string
	err := s.q(ctx).Model(&model.Record{}).
		Where("household_id = ? AND hospital <> ''", householdID).
		Group("hospital").
		// 每家医院取它最近一次出现的日期来排序；日期相同再看谁的记录更新
		Order("MAX(occurred_on) DESC, MAX(id) DESC").
		Limit(limit).
		Pluck("hospital", &names).Error
	return names, translate(err)
}
