package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"cat-keeper/server/internal/apperr"
	"cat-keeper/server/internal/localfile"
	"cat-keeper/server/internal/service"
)

// filesPath 是读取本地图片的路由前缀：GET /files/records/xxx.jpg 对应 ID local://records/xxx.jpg。
const filesPath = "/files/"

var errFileNotFound = apperr.NotFound("FILE_NOT_FOUND", "图片不存在")

// uploadFile 对应 POST /files：上传一张图片。multipart 表单里 file 是图片，kind 是 records（记录照片）或 avatars（头像）。
// 返回 {"file_id": "..."}，是能直接显示的地址；保存记录、猫咪资料时原样提交回来即可。
func (h *api) uploadFile(c *gin.Context) error {
	fh, err := c.FormFile("file")
	if err != nil {
		// 请求体超过 BodyLimit 的上限时，解析表单会失败，错误里包着 *http.MaxBytesError
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return service.ErrImageTooLarge
		}
		return apperr.Invalid("请选择要上传的图片")
	}
	f, err := fh.Open()
	if err != nil {
		return fmt.Errorf("打开上传的图片: %w", err)
	}
	defer f.Close()
	id, err := h.svc.Files.Upload(c.PostForm("kind"), f)
	if err != nil {
		return err
	}
	c.JSON(http.StatusCreated, gin.H{"file_id": fileURL(c, id)})
	return nil
}

// serveFile 对应 GET /files/:kind/:name：返回本地存储的图片。
// 不要求登录：小程序的 <image> 组件和 wx.previewImage 加载图片时带不了请求头。
// 文件名是 32 位随机十六进制，没见过地址的人猜不到，和云存储设成「所有用户可读」是一样的做法。
func (h *api) serveFile(c *gin.Context) error {
	path, ok := h.svc.Files.Path(localfile.Prefix + c.Param("kind") + "/" + c.Param("name"))
	if !ok {
		return errFileNotFound
	}
	// 文件名是随机的，同一个地址的内容永远不会变，手机可以一直用缓存，不用每次都重新下载
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	c.File(path)
	return nil
}

// fileURL 把数据库里存的图片 ID 换成小程序能直接显示的地址。
// 本地存储的图片（local://records/xxx.jpg）换成 http://请求里的 Host/files/records/xxx.jpg：
// 小程序用哪个地址连上的服务器，图片就用同一个地址，电脑换了 IP 也不用改数据库。
// 云存储的 fileID（cloud://）小程序的 <image> 能直接显示，原样返回；空字符串（没有头像）也原样返回。
func fileURL(c *gin.Context, id string) string {
	rest, ok := strings.CutPrefix(id, localfile.Prefix)
	if !ok {
		return id
	}
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + c.Request.Host + filesPath + rest
}

// storedFileID 是 fileURL 反过来：小程序提交回来的本地图片地址，换回存进数据库的 ID。
// 只看路径、不看主机名：电脑换了 IP，用旧地址提交回来也认得出。
// 其他内容（cloud:// 的 fileID、随便填的链接）原样返回，由 service 层校验。
func storedFileID(s string) string {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return s
	}
	if rest, ok := strings.CutPrefix(u.Path, filesPath); ok {
		return localfile.Prefix + rest
	}
	return s
}
