package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"cat-keeper/server/internal/config"
	"cat-keeper/server/internal/datex"
	"cat-keeper/server/internal/localfile"
	"cat-keeper/server/internal/service"
	"cat-keeper/server/internal/store"
	"cat-keeper/server/internal/testdb"
)

// 一张「图片」：http.DetectContentType 只看开头的 PNG 文件头，后面随便补点内容
var testPNG = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{1}, 100)...)

// uploadImage 用 multipart 表单调 POST /files，和小程序的 wx.uploadFile 发的请求一样。返回状态码和响应 JSON。
func uploadImage(t *testing.T, router http.Handler, openid, kind string, data []byte) (int, map[string]string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := mw.WriteField("kind", kind); err != nil {
		t.Fatal(err)
	}
	fw, err := mw.CreateFormFile("file", "photo.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil { // Close 写入表单的结束分隔符
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/v1/files", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if openid != "" {
		req.Header.Set("X-Dev-OpenID", openid)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	var out map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &out) // 出错时 out 是 nil，下面的断言会报出来
	return w.Code, out
}

// TestLocalFiles 本地图片存储：上传、读取图片，记录照片和头像用上传后返回的地址，删除记录后文件跟着删掉。
func TestLocalFiles(t *testing.T) {
	gdb := testdb.Open(t, "httpapi")
	files, err := localfile.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(store.New(gdb), service.Options{LocalFiles: files, Log: discardLog})
	router := NewRouter(Deps{Cfg: config.Config{Env: config.EnvDev}, Log: discardLog, Svc: svc})
	dad := &client{t: t, router: router, openid: "dev-dad"}
	dad.mustStatus(200, "POST", "/session", nil, nil)

	// 1. 上传：返回能直接显示的地址。httptest 发的请求 Host 是 example.com，地址就用这个主机名
	status, out := uploadImage(t, router, "dev-dad", "records", testPNG)
	photoURL := out["file_id"]
	if status != 201 || !regexp.MustCompile(`^http://example\.com/files/records/[0-9a-f]{32}\.png$`).MatchString(photoURL) {
		t.Fatalf("上传结果不对：%d %v", status, out)
	}
	photoID := localfile.Prefix + strings.TrimPrefix(photoURL, "http://example.com/files/")

	// 2. 不登录也能打开图片（<image> 带不了请求头），内容和上传的一样
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", strings.TrimPrefix(photoURL, "http://example.com"), nil))
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), testPNG) || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("读取图片不对：%d %s", w.Code, w.Header().Get("Content-Type"))
	}
	for _, path := range []string{"/files/records/not-a-name.png", "/files/other/" + strings.Repeat("a", 32) + ".png"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 404 {
			t.Fatalf("GET %s 状态码 = %d，期望 404", path, w.Code)
		}
	}

	// 3. 记录里用上传后的地址：数据库存的是 local:// 的 ID，返回的还是能显示的地址
	var pet petDTO
	dad.mustStatus(201, "POST", "/pets", map[string]any{"name": "福仔"}, &pet)
	var rec recordDTO
	today := datex.Today(time.Now())
	dad.mustStatus(201, "POST", fmt.Sprintf("/pets/%d/records", pet.ID), map[string]any{
		"type": "visit", "occurred_on": today.String(), "photos": []string{photoURL},
	}, &rec)
	if len(rec.Photos) != 1 || rec.Photos[0] != photoURL {
		t.Fatalf("记录的照片不对：%v", rec.Photos)
	}
	var stored string
	if err := gdb.Table("record_photos").Select("file_id").Where("record_id = ?", rec.ID).Scan(&stored).Error; err != nil || stored != photoID {
		t.Fatalf("数据库里存的照片 = %q（err=%v），期望 %q", stored, err, photoID)
	}

	// 4. 电脑换了 IP：小程序用旧地址提交回来，照样认得出是同一张，返回的是新地址
	oldHost := strings.Replace(photoURL, "example.com", "192.168.5.16:8090", 1)
	dad.mustStatus(200, "PUT", fmt.Sprintf("/records/%d", rec.ID), map[string]any{
		"type": "visit", "occurred_on": today.String(), "photos": []string{oldHost},
	}, &rec)
	if len(rec.Photos) != 1 || rec.Photos[0] != photoURL {
		t.Fatalf("用旧地址提交后照片不对：%v", rec.Photos)
	}
	if _, ok := files.Path(photoID); !ok {
		t.Fatal("照片没换，不应该被删掉")
	}

	// 5. 头像也一样
	_, out = uploadImage(t, router, "dev-dad", "avatars", testPNG)
	dad.mustStatus(200, "PUT", fmt.Sprintf("/pets/%d", pet.ID), map[string]any{"name": "福仔", "avatar_file_id": out["file_id"]}, &pet)
	if pet.AvatarFileID != out["file_id"] || !strings.Contains(pet.AvatarFileID, "/files/avatars/") {
		t.Fatalf("头像不对：%q，上传返回 %q", pet.AvatarFileID, out["file_id"])
	}

	// 6. 删除记录后，照片文件也删掉
	dad.mustStatus(204, "DELETE", fmt.Sprintf("/records/%d", rec.ID), nil, nil)
	if _, ok := files.Path(photoID); ok {
		t.Fatal("删除记录后照片文件还在")
	}

	// 7. 各种不合格的上传
	cases := []struct {
		name, openid, kind string
		data               []byte
		status             int
		message            string
	}{
		{"没登录", "", "records", testPNG, 401, "缺少微信身份"},
		{"不是图片", "dev-dad", "records", []byte("<html>hi</html>"), 400, "只能上传 JPG、PNG、WebP 格式的图片"},
		{"不认识的类别", "dev-dad", "secrets", testPNG, 400, "图片类别不正确"},
		// 比上限大 1 字节：请求体没超过 BodyLimit，保存时才发现
		{"图片超过上限", "dev-dad", "records", append(append([]byte{}, testPNG...), make([]byte, localfile.MaxSize)...), 400, "图片不能超过 10MB"},
		// 整个请求体超过 BodyLimit：解析表单时就失败了，提示一样
		{"请求体超过上限", "dev-dad", "records", make([]byte, localfile.MaxSize+128<<10), 400, "图片不能超过 10MB"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, out := uploadImage(t, router, tc.openid, tc.kind, tc.data)
			if status != tc.status || out["message"] != tc.message {
				t.Fatalf("状态码 %d、提示 %q，期望 %d、%q", status, out["message"], tc.status, tc.message)
			}
		})
	}

	// 8. 没开启本地存储的服务器：上传接口返回 501
	plain := NewRouter(Deps{Cfg: config.Config{Env: config.EnvDev}, Log: discardLog, Svc: service.New(store.New(gdb), service.Options{Log: discardLog})})
	if status, out := uploadImage(t, plain, "dev-dad", "records", testPNG); status != 501 || out["code"] != "UPLOAD_DISABLED" {
		t.Fatalf("没开启本地存储时：%d %v", status, out)
	}
}
