package service

import (
	"context"
	"strings"

	"cat-keeper/server/internal/apperr"
)

// FileDeleter 删除云存储里的文件（照片、头像）。由 wechat 包实现。
// 接口定义在使用方（service）：service 只关心「能删文件」，不关心背后调的是哪个微信接口。
type FileDeleter interface {
	DeleteFiles(ctx context.Context, fileIDs []string) error
}

// checkFileID 校验前端传来的云存储 fileID。
// 必须以 cloud://环境ID. 开头：挡住任意外部链接，也防止引用别的小程序环境里的文件。
func checkFileID(envID, fileID string) error {
	if envID == "" {
		return apperr.Invalid("服务还没配置云存储，暂时不能上传图片")
	}
	if len(fileID) > 255 || !strings.HasPrefix(fileID, "cloud://"+envID+".") {
		return apperr.Invalid("图片地址不正确")
	}
	return nil
}

// deleteFilesLater 在业务操作成功后删除不再使用的云文件。
// 删除失败只记日志：文件删不掉最多是占点存储空间，不应该让用户的操作失败。
// 用 context.WithoutCancel：数据已经提交了，就算用户这时关掉小程序（请求的 ctx 被取消），文件也要接着删完。
func deleteFilesLater(ctx context.Context, opt Options, fileIDs []string) {
	if opt.Files == nil || len(fileIDs) == 0 {
		return
	}
	if err := opt.Files.DeleteFiles(context.WithoutCancel(ctx), fileIDs); err != nil {
		opt.Log.Warn("删除云存储文件失败", "files", fileIDs, "err", err)
	}
}
