package localfile

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 各种图片的文件头。http.DetectContentType 只看开头的这几个字节，后面随便补点内容就行
var (
	pngData  = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{1}, 100)...)
	jpegData = append([]byte("\xff\xd8\xff\xe0"), bytes.Repeat([]byte{2}, 100)...)
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := New(t.TempDir()) // t.TempDir 建一个临时目录，测试结束后自动删掉
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSaveAndPath(t *testing.T) {
	s := newStore(t)
	id, err := s.Save("records", bytes.NewReader(pngData))
	if err != nil {
		t.Fatal(err)
	}
	if !ValidID(id) || !strings.HasPrefix(id, "local://records/") || !strings.HasSuffix(id, ".png") {
		t.Fatalf("ID 格式不对：%s", id)
	}
	p, ok := s.Path(id)
	if !ok {
		t.Fatalf("刚存的图片找不到：%s", id)
	}
	got, err := os.ReadFile(p)
	if err != nil || !bytes.Equal(got, pngData) {
		t.Fatalf("存下来的内容和上传的不一样（err=%v）", err)
	}

	// 扩展名跟着实际的图片类型走；两次保存的文件名不一样
	id2, err := s.Save("avatars", bytes.NewReader(jpegData))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(id2, "local://avatars/") || !strings.HasSuffix(id2, ".jpg") || id2 == id {
		t.Fatalf("第二张图片的 ID 不对：%s", id2)
	}
}

func TestSaveRejects(t *testing.T) {
	s := newStore(t)
	if _, err := s.Save("secrets", bytes.NewReader(pngData)); !errors.Is(err, ErrBadKind) {
		t.Fatalf("不认识的类别：err = %v，期望 ErrBadKind", err)
	}
	if _, err := s.Save("records", strings.NewReader("<html>不是图片</html>")); !errors.Is(err, ErrNotImage) {
		t.Fatalf("不是图片：err = %v，期望 ErrNotImage", err)
	}
	// 比上限多出一个文件头的大小
	big := bytes.NewReader(append(append([]byte{}, pngData...), make([]byte, MaxSize)...))
	if _, err := s.Save("records", big); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("超过上限：err = %v，期望 ErrTooLarge", err)
	}
	// 失败时不留下任何文件，包括写了一半的临时文件
	entries, err := os.ReadDir(filepath.Join(s.Dir(), "records"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("保存失败后目录里还有 %d 个文件（err=%v）", len(entries), err)
	}
}

func TestPathRejectsBadIDs(t *testing.T) {
	s := newStore(t)
	name := strings.Repeat("a", 32)
	for _, id := range []string{
		"local://records/../../etc/passwd",     // 想跳出存放目录
		"local://records/" + name + ".exe",     // 不是图片的扩展名
		"local://other/" + name + ".jpg",       // 不认识的类别
		"local://records/" + name[1:] + ".jpg", // 文件名长度不对
		"cloud://env.x/records/a.jpg",          // 云存储的 fileID
		"local://records/" + name + ".jpg",     // 格式对，但文件不存在
	} {
		if _, ok := s.Path(id); ok {
			t.Errorf("Path(%q) 应该返回 false", id)
		}
	}
}

func TestDeleteFiles(t *testing.T) {
	s := newStore(t)
	id, err := s.Save("records", bytes.NewReader(pngData))
	if err != nil {
		t.Fatal(err)
	}
	missing := "local://records/" + strings.Repeat("b", 32) + ".jpg"
	// 云存储的 ID 跳过、已经不在的文件也不算错
	if err := s.DeleteFiles(context.Background(), []string{id, "cloud://env.x/a.jpg", missing}); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Path(id); ok {
		t.Fatalf("删除后图片还在：%s", id)
	}
}
