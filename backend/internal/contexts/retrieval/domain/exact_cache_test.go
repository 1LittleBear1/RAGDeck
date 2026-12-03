package domain

import "testing"

func TestNormalizeExactCacheQuery(t *testing.T) {
	for _, q := range []string{"  ＧａＮ－１４０Ｗ　 保价？！。 ", "GaN-140W\t\n 保价 ? 、"} {
		if got := NormalizeExactCacheQuery(q); got != "gan-140w 保价" {
			t.Errorf("%q => %q", q, got)
		}
	}
	for _, pair := range [][2]string{{"2025年双11退货", "2026年双11退货"}, {"未拆封能否退货", "已拆封能否退货"}, {"GaN-140W", "GaN-65W"}, {"7天退货", "15天退货"}, {"a.b", "ab"}, {"Ａ＿Ｂ", "a-b"}} {
		if NormalizeExactCacheQuery(pair[0]) == NormalizeExactCacheQuery(pair[1]) {
			t.Fatal(pair)
		}
	}
}
