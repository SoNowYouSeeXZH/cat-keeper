// Package db 负责数据库的准备工作：等 MySQL 可连、确保库存在、执行迁移、返回 GORM 连接池。
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	stdlog "log"
	"log/slog"
	"os"
	"time"

	mysqldrv "github.com/go-sql-driver/mysql"
	"github.com/golang-migrate/migrate/v4"
	migratemysql "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"cat-keeper/server/internal/config"
	"cat-keeper/server/migrations"
)

// 云端数据库未必支持 MySQL 8 专用的 0900 排序规则；连接和建库统一使用兼容 5.7/8.0 的规则。
// unicode_520_ci 保留不分大小写和重音的比较，同时能区分不同 emoji，避免猫名被误判为重名。
const mysqlCollation = "utf8mb4_unicode_520_ci"

// Open 依次完成：等 MySQL 可连 → 建库 → 执行迁移 → 打开 GORM 连接池。
func Open(ctx context.Context, cfg config.Config, log *slog.Logger) (*gorm.DB, error) {
	if err := ensureDatabase(ctx, cfg, log); err != nil {
		return nil, err
	}
	if err := migrateUp(cfg, log); err != nil {
		return nil, err
	}

	gdb, err := gorm.Open(gormmysql.Open(DSN(cfg, cfg.MySQLDatabase, false)), &gorm.Config{
		// GORM 自动填写 created_at / updated_at 时用 UTC，和「DATETIME 一律存 UTC」的约定一致
		NowFunc: func() time.Time { return time.Now().UTC() },
		// 把 MySQL 的「唯一索引冲突」翻译成 gorm.ErrDuplicatedKey，业务代码用 errors.Is 就能判断
		TranslateError: true,
		Logger: logger.New(stdlog.New(os.Stdout, "", 0), logger.Config{
			SlowThreshold:             200 * time.Millisecond, // 超过 200ms 的查询记为慢查询
			LogLevel:                  logger.Warn,            // 只打印慢查询和错误，不刷屏
			IgnoreRecordNotFoundError: true,                   // 查不到是正常业务情况，不当错误打印
			Colorful:                  false,                  // 颜色控制符在云托管日志里会变成乱码
		}),
	})
	if err != nil {
		return nil, fmt.Errorf("打开 GORM 连接: %w", err)
	}

	sqlDB, err := gdb.DB()
	if err != nil {
		return nil, fmt.Errorf("取底层连接池: %w", err)
	}
	sqlDB.SetMaxOpenConns(10)
	sqlDB.SetMaxIdleConns(2)
	// 空闲连接 5 分钟就关闭：没人用的时候不和数据库保持连接，云托管 MySQL 才能休眠、少计费
	sqlDB.SetConnMaxIdleTime(5 * time.Minute)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	return gdb, nil
}

// DSN 拼出 MySQL 连接串。dbName 为空表示只连服务器、不选库（建库时用）。
// 用驱动自带的 Config 结构体生成，而不是手拼字符串，密码里有特殊字符也不会出错。
func DSN(cfg config.Config, dbName string, multiStatements bool) string {
	c := mysqldrv.NewConfig()
	c.User = cfg.MySQLUsername
	c.Passwd = cfg.MySQLPassword
	c.Net = "tcp"
	c.Addr = cfg.MySQLAddress
	c.DBName = dbName
	c.ParseTime = true // DATE / DATETIME 读出来直接是 time.Time
	c.Loc = time.UTC   // 驱动按 UTC 解释和写入时间
	c.Collation = mysqlCollation
	c.MultiStatements = multiStatements
	// 会话时区也设成 UTC，这样 NOW() 之类的 SQL 函数返回的也是 UTC
	c.Params = map[string]string{"time_zone": "'+00:00'"}
	c.Timeout = 5 * time.Second
	c.ReadTimeout = 30 * time.Second
	c.WriteTimeout = 30 * time.Second
	return c.FormatDSN()
}

// ensureDatabase 连上 MySQL 服务器（不指定库），库不存在时创建。
// 云托管的 MySQL 闲置时会休眠，唤醒要几秒，所以连不上时会重试几次。
func ensureDatabase(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	server, err := sql.Open("mysql", DSN(cfg, "", false))
	if err != nil {
		return fmt.Errorf("准备 MySQL 连接: %w", err)
	}
	defer server.Close()

	const attempts = 10
	for i := 1; ; i++ {
		err = server.PingContext(ctx)
		if err == nil {
			break
		}
		if i == attempts {
			return fmt.Errorf("连接 MySQL %s 失败（已试 %d 次）: %w", cfg.MySQLAddress, attempts, err)
		}
		log.Warn("MySQL 暂时连不上，3 秒后重试", "attempt", i, "err", err)
		// select 同时等两件事：3 秒到了就重试；ctx 被取消（收到退出信号）就立刻返回
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}

	// CREATE DATABASE 不支持 ? 占位符；库名已在 config 里限制为字母、数字、下划线，拼接是安全的
	stmt := "CREATE DATABASE IF NOT EXISTS `" + cfg.MySQLDatabase + "` CHARACTER SET utf8mb4 COLLATE " + mysqlCollation
	if _, err := server.ExecContext(ctx, stmt); err != nil {
		return fmt.Errorf("创建数据库 %s: %w", cfg.MySQLDatabase, err)
	}
	return nil
}

// migrateUp 执行 migrations 目录里还没执行过的迁移。
// golang-migrate 的 MySQL 驱动执行前会用 GET_LOCK 加锁，多个实例同时启动也只有一个在迁移。
func migrateUp(cfg config.Config, log *slog.Logger) error {
	// 一个迁移文件里有多条 SQL，需要开 multiStatements。
	// 业务连接不开这个选项：万一哪里出现 SQL 拼接漏洞，也没法一次塞进多条语句。
	conn, err := sql.Open("mysql", DSN(cfg, cfg.MySQLDatabase, true))
	if err != nil {
		return fmt.Errorf("准备迁移连接: %w", err)
	}
	defer conn.Close()

	driver, err := migratemysql.WithInstance(conn, &migratemysql.Config{})
	if err != nil {
		return fmt.Errorf("初始化迁移驱动: %w", err)
	}
	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("读取迁移文件: %w", err)
	}
	m, err := migrate.NewWithInstance("iofs", source, "mysql", driver)
	if err != nil {
		return fmt.Errorf("创建迁移器: %w", err)
	}
	defer m.Close()

	// ErrNoChange 表示所有迁移都执行过了，是正常情况
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("执行迁移: %w", err)
	}
	version, dirty, err := m.Version()
	if err != nil {
		return fmt.Errorf("读取迁移版本: %w", err)
	}
	log.Info("数据库迁移完成", "version", version, "dirty", dirty)
	return nil
}
