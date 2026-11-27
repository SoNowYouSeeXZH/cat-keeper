// Package testdb 给集成测试准备真实的 MySQL 测试库。
//
// 为什么用真实数据库而不是假的：这个项目的很多规则靠数据库保证（唯一索引、条件更新、事务回滚），
// 用假的数据库测不出这些。
//
// 没有设置 TEST_MYSQL_DSN 时直接跳过集成测试，没开 Docker 的时候也能跑单元测试。
// 本地用法：TEST_MYSQL_DSN='root:catkeeper-dev@tcp(127.0.0.1:3307)/' go test ./...
package testdb

import (
	"context"
	"io"
	"log/slog"
	"os"
	"sync"
	"testing"

	mysqldrv "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"cat-keeper/server/internal/config"
	"cat-keeper/server/internal/db"
)

// 同一个测试进程里，同名的库只建一次连接（建库 + 迁移比较慢）。
var (
	mu    sync.Mutex
	cache = map[string]*gorm.DB{}
)

// Open 返回测试库 cat_keeper_test_<name> 的连接，并清空所有业务表。
// 每个测试包传不同的 name：go test 会同时跑多个包，共用一个库的话会互相清掉对方的数据。
func Open(t *testing.T, name string) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("未设置 TEST_MYSQL_DSN，跳过集成测试")
	}

	mu.Lock()
	defer mu.Unlock()
	gdb, ok := cache[name]
	if !ok {
		parsed, err := mysqldrv.ParseDSN(dsn)
		if err != nil {
			t.Fatalf("TEST_MYSQL_DSN 格式不对: %v", err)
		}
		cfg := config.Config{
			Env:           config.EnvDev,
			MySQLAddress:  parsed.Addr,
			MySQLUsername: parsed.User,
			MySQLPassword: parsed.Passwd,
			MySQLDatabase: "cat_keeper_test_" + name,
		}
		gdb, err = db.Open(context.Background(), cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
		if err != nil {
			t.Fatalf("打开测试库: %v", err)
		}
		// 测试里会故意制造唯一索引冲突，GORM 默认会把它们打印成错误；这里关掉 SQL 日志，输出更干净
		gdb = gdb.Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
		cache[name] = gdb
	}
	truncateAll(t, gdb)
	return gdb
}

// truncateAll 清空除迁移记录以外的所有表，让每个测试从干净的数据开始。
func truncateAll(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	var tables []string
	if err := gdb.Raw("SHOW TABLES").Scan(&tables).Error; err != nil {
		t.Fatalf("列出表: %v", err)
	}
	for _, tbl := range tables {
		if tbl == "schema_migrations" {
			continue
		}
		if err := gdb.Exec("TRUNCATE TABLE `" + tbl + "`").Error; err != nil {
			t.Fatalf("清空表 %s: %v", tbl, err)
		}
	}
}
