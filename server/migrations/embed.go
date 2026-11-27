// Package migrations 存放数据库迁移文件，并把它们打包进 Go 二进制。
//
// 为什么要打包：部署到云托管时只有一个可执行文件，不用再额外拷贝 SQL 文件，
// 也不会出现「代码是新的、SQL 文件是旧的」这种不一致。
package migrations

import "embed"

// FS 里是本目录下所有 .sql 文件。
// 「//go:embed」是编译指令：编译时把匹配的文件内容嵌进变量里，运行时像读普通文件一样读。
//
//go:embed *.sql
var FS embed.FS
