package service

import (
	"strings"
	"testing"

	"cat-keeper/server/internal/localfile"
)

// checkFileID 只看格式和开关，不碰数据库，所以是普通的单元测试。
func TestCheckFileID(t *testing.T) {
	local, err := localfile.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	localID := "local://records/" + strings.Repeat("a", 32) + ".jpg"
	cases := []struct {
		name   string
		opt    Options
		fileID string
		ok     bool
	}{
		{"本地图片", Options{LocalFiles: local}, localID, true},
		{"没开本地存储时不认本地图片", Options{WXEnvID: "env"}, localID, false},
		{"本地图片的格式不对", Options{LocalFiles: local}, "local://records/../secret.jpg", false},
		{"云存储的 fileID", Options{WXEnvID: "env"}, "cloud://env.x/records/a.jpg", true},
		{"只开了本地存储时不认云存储", Options{LocalFiles: local}, "cloud://env.x/records/a.jpg", false},
		{"外部链接", Options{WXEnvID: "env", LocalFiles: local}, "https://example.com/a.jpg", false},
		{"两种存储都没开", Options{}, "cloud://env.x/records/a.jpg", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkFileID(tc.opt, tc.fileID)
			if (err == nil) != tc.ok {
				t.Fatalf("checkFileID(%q) = %v，期望通过：%v", tc.fileID, err, tc.ok)
			}
		})
	}
}
