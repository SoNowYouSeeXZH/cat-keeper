package service

import (
	"fmt"
	"slices"
	"testing"

	"cat-keeper/server/internal/datex"
	"cat-keeper/server/internal/model"
	"cat-keeper/server/internal/store"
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

func TestCosts(t *testing.T) {
	env := newTestEnv(t) // 当前时间是 2026-11-26
	me := env.login(t, "owner")
	pet := env.newPet(t, me)
	in := validPet()
	in.Name = "二仔"
	other, err := env.svc.Pets.Create(env.ctx, me, in)
	mustOK(t, err)
	stranger := env.login(t, "stranger")
	today := datex.Today(*env.now)

	add := func(petID uint64, typ string, on datex.Date, cents *uint32) {
		_, err := env.svc.Records.Create(env.ctx, me, petID, RecordInput{Type: typ, OccurredOn: on, CostCents: cents})
		mustOK(t, err)
	}
	add(pet.ID, model.TypeVaccine, today, u32(10000))
	add(pet.ID, model.TypeVaccine, today.AddDays(-30), u32(5000))
	add(pet.ID, model.TypeVisit, today.AddDays(-60), u32(30000))
	add(pet.ID, model.TypeDewormInternal, today, nil)                   // 没填花费，不算
	add(pet.ID, model.TypeCheckup, datex.New(2025, 12, 31), u32(20000)) // 去年最后一天，算在 2025 年
	add(other.ID, model.TypeVisit, today, u32(99900))                   // 另一只猫的，不算

	sum, err := env.svc.Records.Costs(env.ctx, me, pet.ID, 0) // 0 表示今年
	mustOK(t, err)
	if sum.Year != 2026 || sum.TotalCents != 45000 || sum.Count != 3 {
		t.Fatalf("今年合计不对：%+v", sum)
	}
	// 按金额从高到低：就诊 300 元在前，两次疫苗共 150 元在后
	want := []store.TypeCost{
		{Type: model.TypeVisit, TotalCents: 30000, Count: 1},
		{Type: model.TypeVaccine, TotalCents: 15000, Count: 2},
	}
	if !slices.Equal(sum.ByType, want) {
		t.Fatalf("按类型汇总 = %+v，期望 %+v", sum.ByType, want)
	}
	if !slices.Equal(sum.Years, []int{2026, 2025}) {
		t.Fatalf("有花费的年份 = %v，期望 [2026 2025]", sum.Years)
	}

	last, err := env.svc.Records.Costs(env.ctx, me, pet.ID, 2025)
	mustOK(t, err)
	if last.TotalCents != 20000 || len(last.ByType) != 1 || last.ByType[0].Type != model.TypeCheckup {
		t.Fatalf("2025 年的花费不对：%+v", last)
	}

	_, err = env.svc.Records.Costs(env.ctx, me, pet.ID, 99999)
	wantCode(t, err, "INVALID_ARGUMENT")
	_, err = env.svc.Records.Costs(env.ctx, stranger, pet.ID, 0) // 别人家的猫
	wantCode(t, err, "PET_NOT_FOUND")
}

func TestHospitals(t *testing.T) {
	env := newTestEnv(t)
	me := env.login(t, "owner")
	pet := env.newPet(t, me)
	stranger := env.login(t, "stranger")
	strangerPet := env.newPet(t, stranger)
	today := datex.Today(*env.now)

	add := func(a Actor, petID uint64, daysAgo int, hospital string) {
		in := RecordInput{Type: model.TypeVisit, OccurredOn: today.AddDays(-daysAgo), Hospital: hospital}
		_, err := env.svc.Records.Create(env.ctx, a, petID, in)
		mustOK(t, err)
	}
	add(me, pet.ID, 30, "安安宠物医院")
	add(me, pet.ID, 10, "瑞派宠物医院")
	add(me, pet.ID, 0, " 安安宠物医院 ") // 保存时去掉首尾空格，和第一条算同一家；今天又去了，排到最前
	add(me, pet.ID, 5, "")         // 没填医院的不算
	add(stranger, strangerPet.ID, 0, "别人家的医院")

	names, err := env.svc.Records.Hospitals(env.ctx, me)
	mustOK(t, err)
	if !slices.Equal(names, []string{"安安宠物医院", "瑞派宠物医院"}) {
		t.Fatalf("常去的医院 = %v，期望 [安安宠物医院 瑞派宠物医院]", names)
	}
}

func TestStats(t *testing.T) {
	env := newTestEnv(t) // 当前时间是 2026-11-26
	dad := env.login(t, "dad")
	mom := env.join(t, dad, "mom")
	mustOK(t, env.svc.Household.UpdateDisplayName(env.ctx, mom, "妈妈"))
	pet := env.newPet(t, dad)
	stranger := env.login(t, "stranger")
	today := datex.Today(*env.now)

	stats := func() PetStats {
		t.Helper()
		st, err := env.svc.Records.Stats(env.ctx, dad, pet.ID)
		mustOK(t, err)
		return st
	}
	add := func(a Actor, typ string, on datex.Date, cents *uint32) {
		t.Helper()
		_, err := env.svc.Records.Create(env.ctx, a, pet.ID, RecordInput{Type: typ, OccurredOn: on, CostCents: cents})
		mustOK(t, err)
	}

	// 还没有记录：全是零值
	if st := stats(); st.RecordCount != 0 || st.RecorderCount != 0 || st.TopRecorder != nil || st.LastVisitOn != nil || st.YearCostCents != 0 {
		t.Fatalf("没有记录时应该全是零值：%+v", st)
	}

	// 只有爸爸记过：他就是记得最多的人（没设称呼，DisplayName 是空的）
	add(dad, model.TypeVisit, today.AddDays(-100), u32(30000))
	add(dad, model.TypeVisit, datex.New(2025, 12, 31), u32(20000)) // 去年的就诊：不是最近一次，花费也不算进今年
	st := stats()
	if st.RecordCount != 2 || st.RecorderCount != 1 || st.TopRecorder == nil || st.TopRecorder.UserID != dad.UserID {
		t.Fatalf("只有爸爸记过时不对：%+v", st)
	}
	if st.LastVisitOn == nil || !st.LastVisitOn.Equal(today.AddDays(-100)) || st.YearCostCents != 30000 {
		t.Fatalf("最近一次就诊或今年的花费不对：%+v", st)
	}

	// 妈妈也记了 2 笔，和爸爸并列：不挑出某一个人
	add(mom, model.TypeDewormInternal, today, u32(5000))
	add(mom, model.TypeOther, today, nil)
	if st := stats(); st.RecordCount != 4 || st.RecorderCount != 2 || st.TopRecorder != nil {
		t.Fatalf("并列第一时不应该有 TopRecorder：%+v", st)
	}

	// 妈妈再记一笔，比爸爸多
	add(mom, model.TypeOther, today, nil)
	st = stats()
	if st.TopRecorder == nil || st.TopRecorder.UserID != mom.UserID || st.TopRecorder.DisplayName != "妈妈" || st.TopRecorder.Count != 3 {
		t.Fatalf("记得最多的应该是妈妈：%+v", st.TopRecorder)
	}
	if st.YearCostCents != 35000 {
		t.Fatalf("今年的花费 = %d，期望 35000", st.YearCostCents)
	}

	// 妈妈退出家庭：她记的记录还在、照样算数，但不再点她的名
	mustOK(t, env.svc.Household.RemoveMember(env.ctx, mom, mom.UserID))
	if st := stats(); st.RecordCount != 5 || st.RecorderCount != 2 || st.TopRecorder != nil {
		t.Fatalf("记得最多的人离开家庭后不对：%+v", st)
	}

	_, err := env.svc.Records.Stats(env.ctx, stranger, pet.ID) // 别人家的猫
	wantCode(t, err, "PET_NOT_FOUND")
}
