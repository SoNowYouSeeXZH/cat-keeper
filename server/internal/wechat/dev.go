// Package wechat 封装需要调用的微信开放接口：发送订阅消息、删除云存储文件、用登录 code 换 openid。
package wechat

import (
	"context"
	"log/slog"
)

// LogClient 是本地开发用的实现：不真的调用微信，只把要做的事写进日志。
// 本地没有云托管的「开放接口服务」，调了也会失败。
type LogClient struct {
	Log *slog.Logger
}

// DeleteFiles 只记日志，不删除任何文件。
func (c LogClient) DeleteFiles(ctx context.Context, fileIDs []string) error {
	c.Log.Info("[开发模式] 跳过删除云存储文件", "files", fileIDs)
	return nil
}

// SendSubscribe 只记日志，不发送。日志里不写 openid（属于用户个人信息）。
func (c LogClient) SendSubscribe(ctx context.Context, msg SubscribeMessage) error {
	c.Log.Info("[开发模式] 跳过发送订阅消息", "template", msg.TemplateID, "data", msg.Data)
	return nil
}
