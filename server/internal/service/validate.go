package service

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"cat-keeper/server/internal/apperr"
)

// cleanText 去掉首尾空白，并检查字数在 [min, max] 之间。
// 用 utf8.RuneCountInString 数「字」而不是 len 数字节：一个汉字在 UTF-8 里占 3 个字节。
func cleanText(field, s string, min, max int) (string, error) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	if n < min || n > max {
		if min == 0 {
			return "", apperr.Invalid(fmt.Sprintf("%s最多 %d 个字", field, max))
		}
		return "", apperr.Invalid(fmt.Sprintf("%s需要 %d-%d 个字", field, min, max))
	}
	return s, nil
}
