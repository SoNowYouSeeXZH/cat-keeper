// Package datex 提供「日历日期」类型 Date：只有年月日，没有时分秒，也没有时区。
//
// 为什么需要它：生日、记录日期这类数据如果用 time.Time 处理，经过时区换算很容易差一天
// （北京时间 11 月 26 日 0 点，换算成 UTC 是 11 月 25 日 16 点）。
// Date 在 JSON 里是 "2026-11-26"，在 MySQL 里对应 DATE 列，全程不做时区换算。
package datex

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	// 把时区数据库编译进二进制。精简的容器镜像里通常没有 /usr/share/zoneinfo，
	// 不加这一行，下面的 time.LoadLocation("Asia/Shanghai") 在容器里会失败。
	// 前面的下划线表示「只要这个包的副作用（注册时区数据），不直接用它的函数」。
	//
	// 为什么写在这里而不是 main 里：Go 按依赖顺序初始化包，写在用到时区的包里，
	// 才能保证时区数据先于下面的 Shanghai 变量准备好。
	_ "time/tzdata"
)

// Go 的时间格式不用 YYYY-MM-DD，而是用一个固定的参考时间「2006-01-02 15:04:05」来表示各个位置。
const layout = "2006-01-02"

// ErrFormat 表示日期字符串格式不对。HTTP 层据此返回更具体的提示。
var ErrFormat = errors.New("日期格式应为 YYYY-MM-DD")

// Shanghai 是北京时间所在的时区。「今天是几号」按北京时间算。
var Shanghai = mustLoad("Asia/Shanghai")

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(fmt.Sprintf("加载时区 %s 失败（是否漏了 import _ \"time/tzdata\"？）: %v", name, err))
	}
	return loc
}

// Date 是日历日期。零值表示「没有日期」。
// 内部用 UTC 零点的 time.Time 保存，只是为了复用 time 包的日期加减和比较。
type Date struct {
	t time.Time
}

// New 用年月日创建日期。月份、日期超出范围时会自动进位，比如 2 月 30 日变成 3 月 2 日。
func New(year int, month time.Month, day int) Date {
	return Date{t: time.Date(year, month, day, 0, 0, 0, 0, time.UTC)}
}

// Parse 解析 "2026-11-26" 格式的字符串。
func Parse(s string) (Date, error) {
	t, err := time.Parse(layout, s)
	if err != nil {
		return Date{}, ErrFormat
	}
	return Date{t: t}, nil
}

// Today 返回北京时间的今天。now 由调用方传入，测试时可以传一个固定时间。
func Today(now time.Time) Date {
	y, m, d := now.In(Shanghai).Date()
	return New(y, m, d)
}

// String 返回 "2026-11-26"；零值返回空字符串。
func (d Date) String() string {
	if d.t.IsZero() {
		return ""
	}
	return d.t.Format(layout)
}

// IsZero 判断是否「没有日期」。
func (d Date) IsZero() bool { return d.t.IsZero() }

// Format 按 Go 的时间格式输出，比如 d.Format("2006年1月2日") 得到「2026年11月26日」。
func (d Date) Format(layout string) string { return d.t.Format(layout) }

// Year 返回年份，比如 2026。
func (d Date) Year() int { return d.t.Year() }

// AddDays 返回 n 天后（n 为负数时是 n 天前）的日期。
func (d Date) AddDays(n int) Date { return Date{t: d.t.AddDate(0, 0, n)} }

// AddYears 返回 n 年后的日期。2 月 29 日加一年会进位成 3 月 1 日，用于范围校验足够了。
func (d Date) AddYears(n int) Date { return Date{t: d.t.AddDate(n, 0, 0)} }

// Before、After、Equal 比较两个日期的先后。
func (d Date) Before(o Date) bool { return d.t.Before(o.t) }
func (d Date) After(o Date) bool  { return d.t.After(o.t) }
func (d Date) Equal(o Date) bool  { return d.t.Equal(o.t) }

// Sub 返回 d 比 o 晚几天，可以是负数。两个日期都存成 UTC 零点，相减正好是整天数。
func (d Date) Sub(o Date) int { return int(d.t.Sub(o.t).Hours() / 24) }

// At 返回这一天在指定时区的某个时刻，比如北京时间这天的 9:00。
func (d Date) At(hour int, loc *time.Location) time.Time {
	y, m, day := d.t.Date()
	return time.Date(y, m, day, hour, 0, 0, 0, loc)
}

// MarshalJSON 让 Date 在 JSON 里显示成 "2026-11-26"。
// 实现了 json.Marshaler 接口，encoding/json 序列化时会自动调用它。
func (d Date) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.String())
}

// UnmarshalJSON 解析 JSON 里的 "2026-11-26"。用指针接收者，因为要修改 d 本身。
func (d *Date) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return ErrFormat
	}
	parsed, err := Parse(s)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

// Value 实现 driver.Valuer：写数据库时转成 "2026-11-26" 字符串。
func (d Date) Value() (driver.Value, error) {
	if d.IsZero() {
		return nil, nil
	}
	return d.String(), nil
}

// Scan 实现 sql.Scanner：从数据库读出 DATE 列。
// 连接串开了 parseTime，驱动给的是 time.Time；没开时是 []byte，两种都处理。
func (d *Date) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*d = Date{}
	case time.Time:
		*d = New(v.Year(), v.Month(), v.Day())
	case []byte:
		parsed, err := Parse(string(v))
		if err != nil {
			return err
		}
		*d = parsed
	case string:
		parsed, err := Parse(v)
		if err != nil {
			return err
		}
		*d = parsed
	default:
		return fmt.Errorf("无法把 %T 转换成日期", src)
	}
	return nil
}
