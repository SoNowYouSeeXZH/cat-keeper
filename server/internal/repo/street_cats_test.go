package repo_test

import (
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"cat-keeper/server/internal/apperr"
	"cat-keeper/server/internal/repo"
	"cat-keeper/server/internal/service"
	"cat-keeper/server/internal/testdb"
)

func newStreetCatUpdateEnv(t *testing.T) (*gorm.DB, *repo.StreetCats, *repo.StreetCat) {
	t.Helper()
	gdb := testdb.Open(t, "street_cats_repo")
	r := repo.NewStreetCats(gdb)
	cat := &repo.StreetCat{
		UserID: 42, Nickname: "小橘", Location: "公园",
		FoundDate:   time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC),
		Description: "橘色短毛", Photo: "street-cat.jpg",
	}
	if err := r.Create(t.Context(), cat); err != nil {
		t.Fatal(err)
	}
	stored, err := r.Get(t.Context(), cat.ID)
	if err != nil {
		t.Fatal(err)
	}
	return gdb, r, stored
}

func TestStreetCatsUpdate(t *testing.T) {
	t.Run("删除后更新旧副本不复活记录", func(t *testing.T) {
		gdb, r, old := newStreetCatUpdateEnv(t)
		if err := r.Delete(t.Context(), old.ID, old.UserID); err != nil {
			t.Fatal(err)
		}
		old.Nickname = "不应复活"
		if err := r.Update(t.Context(), old); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("更新已删除记录：错误 = %v，期望 ErrRecordNotFound", err)
		}
		var count int64
		if err := gdb.Model(&repo.StreetCat{}).Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("更新旧副本后行数 = %d，期望 0", count)
		}
	})

	t.Run("同值零受影响行更新不误报不存在", func(t *testing.T) {
		gdb, _, cat := newStreetCatUpdateEnv(t)
		// 固定数据库毫秒精度时间，确保 updated_at 也不变化。
		fixed := cat.UpdatedAt
		r := repo.NewStreetCats(gdb.Session(&gorm.Session{
			NowFunc: func() time.Time { return fixed },
		}))
		result := gdb.Exec("UPDATE street_cats SET updated_at = updated_at WHERE id = ? AND user_id = ?", cat.ID, cat.UserID)
		if result.Error != nil {
			t.Fatal(result.Error)
		}
		if result.RowsAffected != 0 {
			t.Fatalf("MySQL 同值更新受影响行 = %d，期望 0", result.RowsAffected)
		}
		before := *cat
		if err := r.Update(t.Context(), cat); err != nil {
			t.Fatalf("同值更新应成功：%v", err)
		}
		after, err := r.Get(t.Context(), cat.ID)
		if err != nil {
			t.Fatal(err)
		}
		if *after != before {
			t.Fatalf("同值更新改变了记录：更新前 %+v，更新后 %+v", before, *after)
		}
	})

	t.Run("正常更新可清空可选字段且保留记录者", func(t *testing.T) {
		_, r, cat := newStreetCatUpdateEnv(t)
		createdAt, userID := cat.CreatedAt, cat.UserID
		cat.Nickname, cat.Description, cat.Photo = "", "", ""
		cat.Location = "小区门口"
		cat.FoundDate = cat.FoundDate.AddDate(0, 0, -1)
		// 创建时间不是可更新字段，旧副本不能覆盖它。
		cat.CreatedAt = time.Time{}
		if err := r.Update(t.Context(), cat); err != nil {
			t.Fatal(err)
		}
		after, err := r.Get(t.Context(), cat.ID)
		if err != nil {
			t.Fatal(err)
		}
		if after.Nickname != "" || after.Description != "" || after.Photo != "" ||
			after.Location != cat.Location || !after.FoundDate.Equal(cat.FoundDate) ||
			after.UserID != userID || !after.CreatedAt.Equal(createdAt) {
			t.Fatalf("更新字段不对：%+v", after)
		}
	})

	t.Run("更新条件必须匹配记录者", func(t *testing.T) {
		_, r, cat := newStreetCatUpdateEnv(t)
		userID := cat.UserID
		cat.UserID++
		cat.Nickname = "不应生效"
		if err := r.Update(t.Context(), cat); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("错误记录者更新：错误 = %v，期望 ErrRecordNotFound", err)
		}
		after, err := r.Get(t.Context(), cat.ID)
		if err != nil {
			t.Fatal(err)
		}
		if after.UserID != userID || after.Nickname != "小橘" {
			t.Fatalf("错误记录者改变了记录：%+v", after)
		}
	})

	t.Run("读取后删除服务返回404且保留403校验", func(t *testing.T) {
		gdb, r, cat := newStreetCatUpdateEnv(t)
		svc := service.NewStreetCats(r)
		input := service.StreetCatInput{Location: "公园", FoundDate: "2026-12-05"}
		_, err := svc.Update(t.Context(), cat.ID, cat.UserID+1, input)
		if ae, ok := apperr.As(err); !ok || ae.Status != 403 || ae.Code != "STREET_CAT_FORBIDDEN" {
			t.Fatalf("非本人更新应返回403：%v", err)
		}

		// 在真实查询完成后删除，确定性模拟 Get 与 Update 之间的并发删除。
		deleted := false
		const callback = "test:street_cat_delete_after_read"
		if err := gdb.Callback().Query().After("gorm:query").Register(callback, func(tx *gorm.DB) {
			if deleted || tx.Error != nil || tx.Statement.Table != "street_cats" {
				return
			}
			deleted = true
			if err := r.Delete(t.Context(), cat.ID, cat.UserID); err != nil {
				tx.AddError(err)
			}
		}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := gdb.Callback().Query().Remove(callback); err != nil {
				t.Error(err)
			}
		})
		_, err = svc.Update(t.Context(), cat.ID, cat.UserID, input)
		if ae, ok := apperr.As(err); !ok || ae.Status != 404 || ae.Code != "STREET_CAT_NOT_FOUND" {
			t.Fatalf("读取后删除应返回404：%v", err)
		}
		if !deleted {
			t.Fatal("未触发读取后的删除")
		}
		if _, err := r.Get(t.Context(), cat.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("服务更新复活了已删除记录：%v", err)
		}
	})
}
