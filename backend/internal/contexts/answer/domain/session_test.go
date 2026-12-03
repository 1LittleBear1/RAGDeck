package domain

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSessionNormalization(t *testing.T) {
	if v := DeriveSessionTitle(" "+strings.Repeat("茶", 30), "新对话"); utf8.RuneCountInString(v) != 25 {
		t.Fatal(v)
	}
	if DeriveSessionTitle(" ", "新对话") != "新对话" {
		t.Fatal("空标题")
	}
	v := make([]CitationSnapshot, 21)
	v[0] = CitationSnapshot{FileName: "条款", Content: "中文原文"}
	out := BuildCitationSnapshots(v, 0, 2)
	if len(out) != 20 || out[0].Content != "中文" || out[0].FileName != "条款" || v[0].Content != "中文原文" {
		t.Fatal(out)
	}
	for _, p := range []string{"strict", "strict_policy", "deep", "deep_study", "standard"} {
		got := NormalizeStrategyProfile(p)
		if got != NormalizeStrategyProfile(got) || p == "strict" && got != "strict_policy" || p == "deep" && got != "deep_study" {
			t.Fatal(p, got)
		}
	}
}
