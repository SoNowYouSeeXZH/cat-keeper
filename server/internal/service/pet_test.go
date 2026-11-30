package service

import (
	"testing"

	"cat-keeper/server/internal/datex"
	"cat-keeper/server/internal/model"
)

// validPet 返回一份合法的猫咪表单，测试里在它的基础上改出各种情况。
func validPet() PetInput {
	birthday := datex.New(2023, 5, 1)
	return PetInput{Name: "福仔", Breed: "英短", Gender: model.GenderMale, Birthday: &birthday, Neutered: true}
}

func TestPetCRUD(t *testing.T) {
	env := newTestEnv(t)
	me := env.login(t, "owner")

	in := validPet()
	in.Name = "  福仔  "
	in.Gender = ""
	p, err := env.svc.Pets.Create(env.ctx, me, in)
	mustOK(t, err)
	if p.Name != "福仔" || p.Gender != model.GenderUnknown || p.HouseholdID != me.HouseholdID {
		t.Fatalf("新建结果不对：%+v", p)
	}

	// 修改时提交完整表单：把「已绝育」改回 false、清空品种，都应该生效（结构体更新会跳过零值，这里用的是 map）
	in = validPet()
	in.Neutered = false
	in.Breed = ""
	in.Birthday = nil
	got, err := env.svc.Pets.Update(env.ctx, me, p.ID, in)
	mustOK(t, err)
	if got.Neutered || got.Breed != "" || got.Birthday != nil {
		t.Fatalf("零值字段没有更新：%+v", got)
	}

	list, err := env.svc.Pets.List(env.ctx, me, false)
	mustOK(t, err)
	if len(list) != 1 {
		t.Fatalf("列表长度 = %d，期望 1", len(list))
	}
}

func TestPetValidation(t *testing.T) {
	env := newTestEnv(t)
	me := env.login(t, "owner")
	tomorrow := datex.Today(*env.now).AddDays(1)

	cases := []struct {
		name   string
		change func(*PetInput)
	}{
		{"名字为空", func(p *PetInput) { p.Name = "   " }},
		{"名字太长", func(p *PetInput) { p.Name = "一二三四五六七八九十一二三四五六七八九十一" }},
		{"性别不认识", func(p *PetInput) { p.Gender = "boy" }},
		{"生日在未来", func(p *PetInput) { p.Birthday = &tomorrow }},
		{"头像不是本环境的文件", func(p *PetInput) { p.AvatarFileID = "https://example.com/a.jpg" }},
		{"头像是别的环境的文件", func(p *PetInput) { p.AvatarFileID = "cloud://other-env.xxx/a.jpg" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := validPet()
			tc.change(&in)
			_, err := env.svc.Pets.Create(env.ctx, me, in)
			wantCode(t, err, "INVALID_ARGUMENT")
		})
	}

	in := validPet()
	in.AvatarFileID = "cloud://test-env.7465-test-env-1300000000/avatars/a.jpg"
	_, err := env.svc.Pets.Create(env.ctx, me, in)
	mustOK(t, err)
}

func TestPetIsolation(t *testing.T) {
	env := newTestEnv(t)
	alice := env.login(t, "alice")
	bob := env.login(t, "bob")
	p, err := env.svc.Pets.Create(env.ctx, alice, validPet())
	mustOK(t, err)

	// bob 不在 alice 的家庭里：读、改、归档都当作不存在
	_, err = env.svc.Pets.Get(env.ctx, bob, p.ID)
	wantCode(t, err, "PET_NOT_FOUND")
	_, err = env.svc.Pets.Update(env.ctx, bob, p.ID, validPet())
	wantCode(t, err, "PET_NOT_FOUND")
	_, err = env.svc.Pets.Archive(env.ctx, bob, p.ID)
	wantCode(t, err, "PET_NOT_FOUND")
	list, err := env.svc.Pets.List(env.ctx, bob, false)
	mustOK(t, err)
	if len(list) != 0 {
		t.Fatalf("bob 看到了别人家的猫：%+v", list)
	}

	// alice 的猫没有被 bob 改动
	got, err := env.svc.Pets.Get(env.ctx, alice, p.ID)
	mustOK(t, err)
	if got.Name != "福仔" || got.Archived() {
		t.Fatalf("alice 的猫被改了：%+v", got)
	}
}

func TestPetArchiveAndAvatar(t *testing.T) {
	env := newTestEnv(t)
	me := env.login(t, "owner")
	files := env.files

	in := validPet()
	in.AvatarFileID = "cloud://test-env.x/avatars/old.jpg"
	p, err := env.svc.Pets.Create(env.ctx, me, in)
	mustOK(t, err)

	in.AvatarFileID = "cloud://test-env.x/avatars/new.jpg"
	_, err = env.svc.Pets.Update(env.ctx, me, p.ID, in)
	mustOK(t, err)
	if len(files.deleted) != 1 || files.deleted[0] != "cloud://test-env.x/avatars/old.jpg" {
		t.Fatalf("换头像后应该删除旧头像，实际删除了 %v", files.deleted)
	}

	archived, err := env.svc.Pets.Archive(env.ctx, me, p.ID)
	mustOK(t, err)
	if !archived.Archived() {
		t.Fatal("归档后 Archived() 应该为 true")
	}
	active, _ := env.svc.Pets.List(env.ctx, me, false)
	gone, _ := env.svc.Pets.List(env.ctx, me, true)
	if len(active) != 0 || len(gone) != 1 {
		t.Fatalf("归档后列表不对：未归档 %d 只，已归档 %d 只", len(active), len(gone))
	}
	_, err = env.svc.Pets.activePet(env.ctx, me, p.ID)
	wantCode(t, err, "PET_ARCHIVED")

	back, err := env.svc.Pets.Unarchive(env.ctx, me, p.ID)
	mustOK(t, err)
	if back.Archived() {
		t.Fatal("取消归档后 Archived() 应该为 false")
	}
}

// 同一个家里没归档的猫不能重名；归档的猫不占名字；别的家庭不受影响。
func TestPetNameUnique(t *testing.T) {
	env := newTestEnv(t)
	me := env.login(t, "owner")
	other := env.login(t, "other")

	first, err := env.svc.Pets.Create(env.ctx, me, validPet())
	mustOK(t, err)
	_, err = env.svc.Pets.Create(env.ctx, me, validPet())
	wantCode(t, err, "PET_NAME_TAKEN")
	_, err = env.svc.Pets.Create(env.ctx, other, validPet())
	mustOK(t, err)

	// 改名成家里已有的名字不行；只改别的字段、名字不变，不算和自己重名
	in := validPet()
	in.Name = "小黑"
	second, err := env.svc.Pets.Create(env.ctx, me, in)
	mustOK(t, err)
	_, err = env.svc.Pets.Update(env.ctx, me, second.ID, validPet())
	wantCode(t, err, "PET_NAME_TAKEN")
	in.Breed = "狸花"
	_, err = env.svc.Pets.Update(env.ctx, me, second.ID, in)
	mustOK(t, err)

	// 归档后名字空出来，新来的猫可以用；这时再取消归档，就和新来的猫重名了
	_, err = env.svc.Pets.Archive(env.ctx, me, first.ID)
	mustOK(t, err)
	_, err = env.svc.Pets.Create(env.ctx, me, validPet())
	mustOK(t, err)
	_, err = env.svc.Pets.Unarchive(env.ctx, me, first.ID)
	wantCode(t, err, "PET_NAME_TAKEN")
}

// 更换排序规则后，名字仍应忽略大小写和重音，同时能完整保存中文和四字节 emoji。
func TestPetNameComparison(t *testing.T) {
	cases := []struct {
		name      string
		first     string
		duplicate string
	}{
		{"大小写视为重名", "Mimi", "mimi"},
		{"重音视为重名", "Mimi", "Mimí"},
		{"中文和emoji可以保存", "福仔🐱", "福仔🐱"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := newTestEnv(t)
			me := env.login(t, "owner")
			in := validPet()
			in.Name = tc.first
			first, err := env.svc.Pets.Create(env.ctx, me, in)
			mustOK(t, err)
			got, err := env.svc.Pets.Get(env.ctx, me, first.ID)
			mustOK(t, err)
			if got.Name != tc.first {
				t.Fatalf("名字保存后变成 %q，期望 %q", got.Name, tc.first)
			}

			in.Name = tc.duplicate
			_, err = env.svc.Pets.Create(env.ctx, me, in)
			wantCode(t, err, "PET_NAME_TAKEN")

			// 归档后同一套比较规则释放名字，新的猫可以使用原先冲突的写法。
			_, err = env.svc.Pets.Archive(env.ctx, me, first.ID)
			mustOK(t, err)
			_, err = env.svc.Pets.Create(env.ctx, me, in)
			mustOK(t, err)
			_, err = env.svc.Pets.Unarchive(env.ctx, me, first.ID)
			wantCode(t, err, "PET_NAME_TAKEN")
		})
	}
}

// 两个不同的 emoji 必须能区分，否则「福仔🐱」和「福仔🐶」会被数据库误判为重名。
func TestPetNamesWithDifferentEmoji(t *testing.T) {
	env := newTestEnv(t)
	me := env.login(t, "owner")
	for _, name := range []string{"福仔🐱", "福仔🐶"} {
		in := validPet()
		in.Name = name
		_, err := env.svc.Pets.Create(env.ctx, me, in)
		mustOK(t, err)
	}
	pets, err := env.svc.Pets.List(env.ctx, me, false)
	mustOK(t, err)
	if len(pets) != 2 {
		t.Fatalf("不同 emoji 的名字应该能共存，实际有 %d 只猫", len(pets))
	}
}
