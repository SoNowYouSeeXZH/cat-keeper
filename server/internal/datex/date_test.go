package datex

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestToday(t *testing.T) {
	// UTC 11 月 25 日 16:30 在北京已经是 11 月 26 日 00:30，「今天」应该是 26 日
	now := time.Date(2026, 11, 25, 16, 30, 0, 0, time.UTC)
	if got := Today(now).String(); got != "2026-11-26" {
		t.Fatalf("Today = %s，期望 2026-11-26", got)
	}
	// UTC 11 月 25 日 15:59 在北京是 25 日 23:59
	now = time.Date(2026, 11, 25, 15, 59, 0, 0, time.UTC)
	if got := Today(now).String(); got != "2026-11-25" {
		t.Fatalf("Today = %s，期望 2026-11-25", got)
	}
}

func TestParse(t *testing.T) {
	for _, bad := range []string{"", "2026/11/26", "2026-13-01", "2026-02-30", "26-11-2026"} {
		if _, err := Parse(bad); !errors.Is(err, ErrFormat) {
			t.Errorf("Parse(%q) 应该返回 ErrFormat，实际 %v", bad, err)
		}
	}
	d, err := Parse("2028-02-29")
	if err != nil || d.String() != "2028-02-29" {
		t.Fatalf("闰年 2 月 29 日应该合法：%v %v", d, err)
	}
}

func TestJSON(t *testing.T) {
	type wrapper struct {
		D *Date `json:"d"`
	}
	var w wrapper
	if err := json.Unmarshal([]byte(`{"d":"2026-11-26"}`), &w); err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(w)
	if string(out) != `{"d":"2026-11-26"}` {
		t.Fatalf("往返结果 %s", out)
	}

	w = wrapper{}
	if err := json.Unmarshal([]byte(`{"d":null}`), &w); err != nil || w.D != nil {
		t.Fatalf("null 应该解析成 nil：%v %v", w.D, err)
	}
	if err := json.Unmarshal([]byte(`{"d":"11/26"}`), &w); !errors.Is(err, ErrFormat) {
		t.Fatalf("错误格式应该返回 ErrFormat，实际 %v", err)
	}
}

func TestScanAndValue(t *testing.T) {
	var d Date
	// 驱动按 UTC 读出 DATE 列，给的是当天 UTC 零点
	if err := d.Scan(time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)); err != nil || d.String() != "2026-11-26" {
		t.Fatalf("Scan(time.Time) = %v %v", d, err)
	}
	if err := d.Scan([]byte("2027-02-26")); err != nil || d.String() != "2027-02-26" {
		t.Fatalf("Scan([]byte) = %v %v", d, err)
	}
	v, err := d.Value()
	if err != nil || v != "2027-02-26" {
		t.Fatalf("Value = %v %v", v, err)
	}
	if v, _ := (Date{}).Value(); v != nil {
		t.Fatalf("零值应该写成 NULL，实际 %v", v)
	}
}

func TestAt(t *testing.T) {
	at := New(2026, 11, 26).At(9, Shanghai)
	if got := at.UTC().Format(time.RFC3339); got != "2026-11-26T01:00:00Z" {
		t.Fatalf("北京时间 9 点 = %s，期望 UTC 1 点", got)
	}
}

func TestSub(t *testing.T) {
	d := New(2026, 11, 26)
	if got := d.Sub(New(2026, 11, 23)); got != 3 {
		t.Fatalf("相差天数 = %d，期望 3", got)
	}
	if got := New(2027, 1, 1).Sub(New(2026, 12, 31)); got != 1 {
		t.Fatalf("跨年相差天数 = %d，期望 1", got)
	}
	if got := New(2026, 11, 23).Sub(d); got != -3 {
		t.Fatalf("早的减晚的应该是负数，实际 %d", got)
	}
}
