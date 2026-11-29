package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"cat-keeper/server/internal/apperr"
	"cat-keeper/server/internal/localfile"
)

// FileDeleter 删除云存储里的文件（照片、头像）。由 wechat 包实现。
// 接口定义在使用方（service）：service 只关心「能删文件」，不关心背后调的是哪个微信接口。
type FileDeleter interface {
	DeleteFiles(ctx context.Context, fileIDs []string) error
}

// FileService 负责把图片存到服务器本地（还没开通云存储、用自己的电脑当服务器时用）。
type FileService struct {
	opt Options
}

var errUploadDisabled = apperr.NotImplemented("UPLOAD_DISABLED", "服务器没有开启图片存储，暂时不能上传图片")

// Upload 保存一张图片，返回存进数据库用的 ID（local:// 开头）。kind 是 records（记录照片）或 avatars（头像）。
// 路由上挂了 RequireMember，只有家庭成员能上传。
func (s *FileService) Upload(kind string, r io.Reader) (string, error) {
	if s.opt.LocalFiles == nil {
		return "", errUploadDisabled
	}
	id, err := s.opt.LocalFiles.Save(kind, r)
	switch {
	case errors.Is(err, localfile.ErrBadKind):
		return "", apperr.Invalid("图片类别不正确")
	case errors.Is(err, localfile.ErrNotImage):
		return "", apperr.Invalid("只能上传 JPG、PNG、WebP 格式的图片")
	case errors.Is(err, localfile.ErrTooLarge):
		return "", ErrImageTooLarge
	case err != nil:
		return "", fmt.Errorf("保存图片: %w", err)
	}
	return id, nil
}

// ErrImageTooLarge 是图片超过大小上限时的提示。HTTP 层也会用到：整个请求体太大、还没读到图片就失败时，提示一样。
// 1<<20 是 1MB，MaxSize/(1<<20) 算出上限是多少 MB
var ErrImageTooLarge = apperr.Invalid(fmt.Sprintf("图片不能超过 %dMB", localfile.MaxSize/(1<<20)))

// Path 返回本地图片的文件路径。没开启本地存储、ID 不对或者文件不存在时返回 false。
func (s *FileService) Path(id string) (string, bool) {
	if s.opt.LocalFiles == nil {
		return "", false
	}
	return s.opt.LocalFiles.Path(id)
}

// checkFileID 校验前端传来的图片 ID。图片有两个来源：
//   - 存在服务器本地的（local:// 开头）：开启了本地存储才接受，格式必须和上传时生成的一样；
//   - 云存储的 fileID：必须以 cloud://环境ID. 开头，挡住任意外部链接，也防止引用别的小程序环境里的文件。
func checkFileID(opt Options, fileID string) error {
	if opt.LocalFiles == nil && opt.WXEnvID == "" {
		return apperr.Invalid("服务还没配置图片存储，暂时不能上传图片")
	}
	if strings.HasPrefix(fileID, localfile.Prefix) {
		if opt.LocalFiles != nil && localfile.ValidID(fileID) {
			return nil
		}
	} else if opt.WXEnvID != "" && len(fileID) <= 255 && strings.HasPrefix(fileID, "cloud://"+opt.WXEnvID+".") {
		return nil
	}
	return apperr.Invalid("图片地址不正确")
}

// deleteFilesLater 在业务操作成功后删除不再使用的图片：本地存的自己删，云存储的交给微信接口删。
// 删除失败只记日志：文件删不掉最多是占点存储空间，不应该让用户的操作失败。
// 用 context.WithoutCancel：数据已经提交了，就算用户这时关掉小程序（请求的 ctx 被取消），文件也要接着删完。
func deleteFilesLater(ctx context.Context, opt Options, fileIDs []string) {
	var local, cloud []string
	for _, id := range fileIDs {
		if strings.HasPrefix(id, localfile.Prefix) {
			local = append(local, id)
		} else {
			cloud = append(cloud, id)
		}
	}
	ctx = context.WithoutCancel(ctx)
	if opt.LocalFiles != nil && len(local) > 0 {
		if err := opt.LocalFiles.DeleteFiles(ctx, local); err != nil {
			opt.Log.Warn("删除本地图片失败", "files", local, "err", err)
		}
	}
	if opt.Files != nil && len(cloud) > 0 {
		if err := opt.Files.DeleteFiles(ctx, cloud); err != nil {
			opt.Log.Warn("删除云存储文件失败", "files", cloud, "err", err)
		}
	}
}
