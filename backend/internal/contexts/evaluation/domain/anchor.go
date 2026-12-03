package domain

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type AnchorTarget struct {
	FileName    string `json:"file_name"`
	SectionHint string `json:"section_hint,omitempty"`
	Quote       string `json:"quote"`
}

type EvidenceText struct{ ID, Content string }

// EvidenceSnapshot 在同一份固定快照上匹配锚点、转换复用向量编号并读取相邻原文。
type EvidenceSnapshot interface {
	Match(DatasetCase, AnchorTarget) ([]string, error)
	CurrentID(string) string
	Text(string) (string, error)
	Window(string) ([]EvidenceText, error)
}

type anchorMatch struct {
	target AnchorTarget
	ids    []string
}

func NormalizeQuote(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		if r >= 0xff01 && r <= 0xff5e {
			return r - 0xfee0
		}
		return r
	}, s)
}

func ResolveDataset(input []DatasetCase, s EvidenceSnapshot) ([]DatasetCase, error) {
	out := slices.Clone(input)
	var issues []error
	for i := range out {
		c := &out[i]
		if c.Bucket != "" && !slices.Contains(Buckets(), c.Bucket) && !slices.Contains(PublicBuckets(), c.Bucket) {
			issues = append(issues, fmt.Errorf("%s: 未知分桶 %q", c.ID, c.Bucket))
		}
		if len(c.CrossChunkAnchors) > 0 && ((CaseBucket(*c) != "cross_section_detail" && CaseBucket(*c) != "cross_section_exception") || len(c.AnchorQuotes) == 0) {
			issues = append(issues, fmt.Errorf("%s: 扩读对照需要跨段桶和主锚点", c.ID))
		}
		c.evidence = nil
		c.RelevantIDs = slices.Clone(c.RelevantIDs)
		for _, a := range append(slices.Clone(c.AnchorQuotes), c.CrossChunkAnchors...) {
			if s == nil {
				return nil, fmt.Errorf("%s: 锚点评测缺少固定快照", c.ID)
			}
			ids, err := s.Match(*c, a)
			if err != nil || len(ids) == 0 {
				issues = append(issues, fmt.Errorf("%s %s %q 匹配失败 (%v)", c.ID, a.FileName, a.Quote, err))
				continue
			}
			c.evidence = append(c.evidence, anchorMatch{a, ids})
			for _, id := range ids {
				if !slices.Contains(c.RelevantIDs, id) {
					c.RelevantIDs = append(c.RelevantIDs, id)
				}
			}
		}
	}
	return out, errors.Join(issues...)
}

type WindowComparison struct {
	Single     float64 `json:"single"`
	Expanded   float64 `json:"expanded"`
	AddedChars int     `json:"added_chars"`
}

func completeness(matches []anchorMatch, texts map[string]string) float64 {
	hits := 0
	for _, m := range matches {
		for _, id := range m.ids {
			if text, ok := texts[id]; ok && strings.Contains(NormalizeQuote(text), NormalizeQuote(m.target.Quote)) {
				hits++
				break
			}
		}
	}
	return ratio(hits, len(matches))
}

func compareWindow(c DatasetCase, ids []string, s EvidenceSnapshot) (*WindowComparison, error) {
	if len(c.CrossChunkAnchors) == 0 {
		return nil, nil
	}
	texts := map[string]string{}
	for _, id := range ids {
		v, err := s.Text(id)
		if err != nil {
			return nil, err
		}
		texts[id] = v
	}
	w := WindowComparison{Single: completeness(c.evidence, texts)}
	// 只从实际命中的主证据扩读，避免借助标准答案提前定位例外段。
	for _, id := range ids {
		primary := slices.ContainsFunc(c.evidence[:len(c.AnchorQuotes)], func(m anchorMatch) bool { return slices.Contains(m.ids, id) })
		if !primary {
			continue
		}
		rows, err := s.Window(id)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			before := utf8.RuneCountInString(texts[row.ID])
			after := utf8.RuneCountInString(row.Content)
			if after > before {
				w.AddedChars += after - before
				texts[row.ID] = row.Content
			}
		}
	}
	w.Expanded = completeness(c.evidence, texts)
	return &w, nil
}
