// 我家猫的日记簿后端入口：读配置 → 连库并迁移 → 启动 HTTP 服务 → 收到退出信号后优雅关闭。
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"cat-keeper/server/internal/config"
	"cat-keeper/server/internal/db"
	"cat-keeper/server/internal/httpapi"
	"cat-keeper/server/internal/localfile"
	"cat-keeper/server/internal/reminder"
	"cat-keeper/server/internal/service"
	"cat-keeper/server/internal/store"
	"cat-keeper/server/internal/wechat"
)

func main() {
	// JSON 格式的结构化日志：云托管的日志系统可以按字段检索
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("服务异常退出", "err", err)
		os.Exit(1)
	}
}

// run 是真正的启动逻辑。放在返回 error 的函数里，main 只需处理一次错误，
// 而且 os.Exit 不会跳过这里的 defer（os.Exit 会直接结束进程，不执行 defer）。
func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("配置有误: %w", err)
	}
	if cfg.WXEnvID == "" && cfg.UploadDir == "" {
		log.Warn("未配置 WX_ENV_ID 和 UPLOAD_DIR，接口不会接受照片")
	}
	if !cfg.Reminder.Enabled() {
		log.Warn("未配置 WX_REMINDER_TEMPLATE_ID，提醒不会推送")
	}

	// 收到 Ctrl+C（本地）或 SIGTERM（云托管停止实例）时，ctx 会被取消。
	// 后面所有需要「停下来」的地方都监听这个 ctx。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	gdb, err := db.Open(ctx, cfg, log)
	if err != nil {
		return err
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		return fmt.Errorf("取底层连接池: %w", err)
	}
	defer sqlDB.Close()

	// 微信接口客户端：本地没有云托管的开放接口服务，用只写日志的假客户端；云托管上用真的。
	// 这个变量的类型是「同时满足两个接口」的匿名接口，两种客户端都实现了这两组方法。
	var wx interface {
		reminder.Sender
		service.FileDeleter
	} = wechat.LogClient{Log: log}
	if !cfg.IsDev() {
		wx = wechat.NewClient(cfg.WXEnvID)
	}

	// 组装各层：store（数据访问）→ service（业务规则）→ httpapi（HTTP 接口）
	st := store.New(gdb)
	opts := service.Options{
		WXEnvID:            cfg.WXEnvID,
		ReminderTemplateID: cfg.Reminder.ID,
		Files:              wx,
		Log:                log,
	}
	// 自建服务器模式：配置了 AppSecret，就由服务器自己调 code2Session 登录、签发 token
	if cfg.WXLoginEnabled() {
		opts.Login = wechat.NewSessionClient(cfg.WXAppID, cfg.WXAppSecret)
		opts.TokenSecret = cfg.SessionSecret
		log.Info("已开启微信登录：只认 /login 签发的 token，不认 X-WX-OPENID")
	}
	// 本地图片存储：还没开通云存储时，照片和头像存在这台电脑的目录里
	if cfg.UploadDir != "" {
		files, err := localfile.New(cfg.UploadDir)
		if err != nil {
			return err
		}
		opts.LocalFiles = files
		log.Info("已开启本地图片存储", "dir", files.Dir())
	}
	svc := service.New(st, opts)

	// 每日提醒推送在后台 goroutine 里跑；ctx 取消时它会自己退出，wg 用来等它真正退出
	var wg sync.WaitGroup
	job := reminder.NewJob(st, wx, cfg.Reminder, cfg.MiniprogramState, log)
	wg.Go(func() { job.Run(ctx) })

	router := httpapi.NewRouter(httpapi.Deps{Cfg: cfg, Log: log, Svc: svc})
	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second, // 防止故意很慢地发请求头、长期占着连接
	}

	// ListenAndServe 会一直阻塞，所以放进 goroutine；它返回（比如端口被占用）时通过 channel 通知主流程
	serveErr := make(chan error, 1)
	go func() {
		log.Info("HTTP 服务启动", "port", cfg.Port, "env", cfg.Env)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		stop() // 取消 ctx，让提醒任务也停下来
		wg.Wait()
		return fmt.Errorf("HTTP 服务: %w", err)
	case <-ctx.Done():
		log.Info("收到退出信号，开始优雅关闭")
	}

	// 最多等 10 秒，让正在处理的请求做完再退出
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("关闭 HTTP 服务: %w", err)
	}
	wg.Wait() // ctx 已经取消，等提醒任务退出
	log.Info("服务已停止")
	return nil
}
