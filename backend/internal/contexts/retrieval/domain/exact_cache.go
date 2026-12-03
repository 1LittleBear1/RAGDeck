package domain

import (
	"strings"
	"unicode"
)

// NormalizeExactCacheQuery 只统一排版，保留正文标点、否定词、日期和型号。
func NormalizeExactCacheQuery(raw string) string {
	s := strings.Map(func(r rune) rune {
		if r >= 0xff01 && r <= 0xff5e {
			r -= 0xfee0
		}
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		return r
	}, raw)
	return strings.TrimRightFunc(strings.Join(strings.Fields(s), " "), func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("?!.,。、", r) })
}
