package service

import (
	"fmt"
	"slices"
	"testing"

	"cat-keeper/server/internal/datex"
	"cat-keeper/server/internal/model"
)

// photo 生成本测试环境下合法的照片 fileID。
func photo(name string) string { return "cloud://test-env.x/records/" + name + ".jpg" }

// u32 返回指向 n 的指针，方便给 *uint32 字段赋值。
func u32(n uint32) *uint32 { return &n }

// newPet 给 a 的家庭建一只猫。
func (e *testEnv) newPet(t *testing.T, a Actor) *model.Pet {
	t.Helper()
	p, err := e.svc.Pets.Create(e.ctx, a, validPet())
	mustOK(t, err)
	return p
}

// validRecord 返回一份合法的记录表单。
func (e *testEnv) validRecord() RecordInput {
	return RecordInput{Type: model.TypeDewormInternal, OccurredOn: datex.Today(*e.now), Title: "体内驱虫"}
}

func TestRecordCRUD(t *testing.T) {
	env := newTestEnv(t)
	me := env.login(t, "owner")
	pet := env.newPet(t, me)

	in := env.validRecord()
	in.Photos = []string{photo("a"), photo("b")}
	in.WeightGrams = u32(4850)
	in.CostCents = u32(12000)
	r, err := env.svc.Records.Create(env.ctx, me, pet.ID, in)
	mustOK(t, err)
	if len(r.Photos) != 2 || r.Photos[0].FileID != photo("a") || *r.WeightGrams != 4850 || r.CreatedBy != me.UserID {
		t.Fatalf("新建结果不对：%+v", r)
	}

	// 修改：照片换成 [b, c]，清空体重和花费
	in.Photos = []string{photo("b"), photo("c")}
	in.WeightGrams = nil
	in.CostCents = nil
	r, err = env.svc.Records.Update(env.ctx, me, r.ID, in)
	mustOK(t, err)
	if r.WeightGrams != nil || r.CostCents != nil {
		t.Fatalf("体重和花费应该被清空：%+v", r)
	}
	if len(r.Photos) != 2 || r.Photos[0].FileID != photo("b") || r.Photos[1].FileID != photo("c") {
		t.Fatalf("照片顺序不对：%+v", r.Photos)
	}
	if !slices.Equal(env.files.deleted, []string{photo("a")}) {
		t.Fatalf("应该只删除被去掉的照片 a，实际删除 %v", env.files.deleted)
	}

	// 删除：照片行一起删掉，云文件也要删
	mustOK(t, env.svc.Records.Delete(env.ctx, me, r.ID))
	if got := env.count(t, "record_photos", "record_id = ?", r.ID); got != 0 {
		t.Fatalf("删除记录后还剩 %d 张照片", got)
	}
	if !slices.Contains(env.files.deleted, photo("b")) || !slices.Contains(env.files.deleted, photo("c")) {
		t.Fatalf("删除记录后应该删除它的云文件，实际 %v", env.files.deleted)
	}
	_, err = env.svc.Records.Get(env.ctx, me, r.ID)
	wantCode(t, err, "RECORD_NOT_FOUND")
}

func TestRecordPagination(t *testing.T) {
	env := newTestEnv(t)
	me := env.login(t, "owner")
	pet := env.newPet(t, me)
	today := datex.Today(*env.now)

	// 25 条记录，每 3 条同一天：专门测试「同一天多条记录」时游标不会重复或漏掉
	for i := range 25 {
		in := env.validRecord()
		in.OccurredOn = today.AddDays(-(i / 3))
		in.Title = fmt.Sprintf("第 %d 条", i)
		_, err := env.svc.Records.Create(env.ctx, me, pet.ID, in)
		mustOK(t, err)
	}
	var want []uint64
	mustOK(t, env.db.Table("health_records").Order("occurred_on DESC, id DESC").Pluck("id", &want).Error)

	var got []uint64
	cursor := ""
	for page := 0; ; page++ {
		res, err := env.svc.Records.List(env.ctx, me, pet.ID, "", cursor, 10)
		mustOK(t, err)
		for _, r := range res.Items {
			got = append(got, r.ID)
		}
		if page == 0 {
			// 翻页途中插入一条最新的记录：它排在第一页之前，不应该出现在后面的页里
			_, err := env.svc.Records.Create(env.ctx, me, pet.ID, env.validRecord())
			mustOK(t, err)
		}
		if res.NextCursor == "" {
			break
		}
		cursor = res.NextCursor
	}
	if !slices.Equal(got, want) {
		t.Fatalf("翻页结果和期望不一致\n得到 %v\n期望 %v", got, want)
	}

	_, err := env.svc.Records.List(env.ctx, me, pet.ID, "", "bad-cursor", 10)
	wantCode(t, err, "INVALID_ARGUMENT")
}

func TestRecordValidation(t *testing.T) {
	env := newTestEnv(t)
	me := env.login(t, "owner")
	pet := env.newPet(t, me)
	today := datex.Today(*env.now)

	tooMany := make([]string, 10)
	for i := range tooMany {
		tooMany[i] = photo(fmt.Sprint(i))
	}
	cases := []struct {
		name   string
		change func(*RecordInput)
	}{
		{"类型不认识", func(r *RecordInput) { r.Type = "bath" }},
		{"没有日期", func(r *RecordInput) { r.OccurredOn = datex.Date{} }},
		{"日期在后天", func(r *RecordInput) { r.OccurredOn = today.AddDays(2) }},
		{"体重太轻", func(r *RecordInput) { r.WeightGrams = u32(99) }},
		{"体重太重", func(r *RecordInput) { r.WeightGrams = u32(20001) }},
		{"称重记录没填体重", func(r *RecordInput) { r.Type = model.TypeWeight }},
		{"花费超过 100 万", func(r *RecordInput) { r.CostCents = u32(100_000_001) }},
		{"照片超过 9 张", func(r *RecordInput) { r.Photos = tooMany }},
		{"照片重复", func(r *RecordInput) { r.Photos = []string{photo("a"), photo("a")} }},
		{"照片不是云存储地址", func(r *RecordInput) { r.Photos = []string{"https://evil.example/x.jpg"} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := env.validRecord()
			tc.change(&in)
			_, err := env.svc.Records.Create(env.ctx, me, pet.ID, in)
			wantCode(t, err, "INVALID_ARGUMENT")
		})
	}

	// 明天是允许的（容忍手机时区设置的误差）
	in := env.validRecord()
	in.OccurredOn = today.AddDays(1)
	_, err := env.svc.Records.Create(env.ctx, me, pet.ID, in)
	mustOK(t, err)
}

func TestRecordIsolationAndArchive(t *testing.T) {
	env := newTestEnv(t)
	alice := env.login(t, "alice")
	bob := env.login(t, "bob")
	pet := env.newPet(t, alice)
	r, err := env.svc.Records.Create(env.ctx, alice, pet.ID, env.validRecord())
	mustOK(t, err)

	_, err = env.svc.Records.Get(env.ctx, bob, r.ID)
	wantCode(t, err, "RECORD_NOT_FOUND")
	_, err = env.svc.Records.Update(env.ctx, bob, r.ID, env.validRecord())
	wantCode(t, err, "RECORD_NOT_FOUND")
	wantCode(t, env.svc.Records.Delete(env.ctx, bob, r.ID), "RECORD_NOT_FOUND")
	_, err = env.svc.Records.List(env.ctx, bob, pet.ID, "", "", 0)
	wantCode(t, err, "PET_NOT_FOUND")
	_, err = env.svc.Records.Create(env.ctx, bob, pet.ID, env.validRecord())
	wantCode(t, err, "PET_NOT_FOUND")

	// 归档后不能新建记录，但原来的记录还能看
	_, err = env.svc.Pets.Archive(env.ctx, alice, pet.ID)
	mustOK(t, err)
	_, err = env.svc.Records.Create(env.ctx, alice, pet.ID, env.validRecord())
	wantCode(t, err, "PET_ARCHIVED")
	_, err = env.svc.Records.Get(env.ctx, alice, r.ID)
	mustOK(t, err)
}

func TestWeights(t *testing.T) {
	env := newTestEnv(t)
	me := env.login(t, "owner")
	pet := env.newPet(t, me)
	today := datex.Today(*env.now)

	add := func(typ string, daysAgo int, grams *uint32) {
		in := RecordInput{Type: typ, OccurredOn: today.AddDays(-daysAgo), WeightGrams: grams}
		_, err := env.svc.Records.Create(env.ctx, me, pet.ID, in)
		mustOK(t, err)
	}
	add(model.TypeWeight, 400, u32(4000))  // 超过一年，不在默认范围里
	add(model.TypeWeight, 100, u32(4500))  // 称重
	add(model.TypeCheckup, 30, u32(4700))  // 体检时顺手记的体重也算
	add(model.TypeDewormInternal, 10, nil) // 没有体重的记录不算
	add(model.TypeWeight, 0, u32(4850))    // 今天

	pts, err := env.svc.Records.Weights(env.ctx, me, pet.ID, 0)
	mustOK(t, err)
	var grams []uint32
	for _, p := range pts {
		grams = append(grams, p.WeightGrams)
	}
	if !slices.Equal(grams, []uint32{4500, 4700, 4850}) {
		t.Fatalf("体重点 = %v，期望按日期正序的 [4500 4700 4850]", grams)
	}
}
