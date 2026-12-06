package main

import (
	"fmt"
	d "interview-agents/internal/contexts/evaluation/domain"
	infra "interview-agents/internal/contexts/evaluation/infrastructure"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDemoCorpus(t *testing.T) {
	dir := "../../scripts/evaluation/s24_demo_corpus"
	s, kind, err := localCorpus(dir, filepath.Join(dir, "manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := infra.LoadDatasetBundle(filepath.Join(dir, "dataset_s24_demo_25.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = validate(b, kind, s); err != nil {
		t.Fatal(err)
	}
	if _, err = validate(b, "real", s); err == nil {
		t.Fatal("真实题库数量校验未触发")
	}
	b.Cases[1] = b.Cases[0]
	if _, err = validate(b, kind, s); err == nil {
		t.Fatal("重复题目未报错")
	}
}

func TestRealDistributionAndTamper(t *testing.T) {
	dir := "../../scripts/evaluation/s24_demo_corpus"
	snap, _, err := localCorpus(dir, filepath.Join(dir, "manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	demo, err := infra.LoadDatasetBundle(filepath.Join(dir, "dataset_s24_demo_25.json"))
	if err != nil {
		t.Fatal(err)
	}
	// 仅生成校验器的计数夹具，不把重复改写当作真实标注。
	fixture := d.DatasetBundle{DatasetVersion: "计数夹具"}
	for i, count := range []int{30, 35, 35, 25, 25} {
		for j := 0; j < count; j++ {
			c := demo.Cases[i*5+j%5]
			c.ID = fmt.Sprintf("%d-%d", i, j)
			c.Query += c.ID
			fixture.Cases = append(fixture.Cases, c)
		}
	}
	if _, err = validate(fixture, "real", snap); err != nil {
		t.Fatal(err)
	}
	fixture.Cases[149].ExpectedBehavior = "answer"
	if _, err = validate(fixture, "real", snap); err == nil {
		t.Fatal("拒答矛盾未报错")
	}
	tmp := t.TempDir()
	if err = os.CopyFS(tmp, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(tmp, "02_tenant_3c_hardware", "星岚X1.md"), []byte("变化"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err = localCorpus(tmp, filepath.Join(tmp, "manifest.yaml")); err == nil || !strings.Contains(err.Error(), "SHA256") {
		t.Fatal(err)
	}
}

func TestPublicRejectsMissingComparisonEvidence(t *testing.T) {
	dir := "../../scripts/evaluation/s44_public_corpus"
	snap, kind, err := localCorpus(dir, filepath.Join(dir, "manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := infra.LoadDatasetBundle(filepath.Join(dir, "dataset_s44_public_50.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := validate(b, kind, snap); err != nil {
		t.Fatal(err)
	}
	for i := range b.Cases {
		if b.Cases[i].Bucket == "multi_doc_compare" {
			b.Cases[i].AnchorQuotes = b.Cases[i].AnchorQuotes[:1]
			break
		}
	}
	if _, err := validate(b, kind, snap); err == nil {
		t.Fatal("缺少第二份文档的比较题不应通过")
	}
}

func TestDemoRejectsExtraPublicBucket(t *testing.T) {
	dir := "../../scripts/evaluation/s24_demo_corpus"
	snap, kind, err := localCorpus(dir, filepath.Join(dir, "manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := infra.LoadDatasetBundle(filepath.Join(dir, "dataset_s24_demo_25.json"))
	if err != nil {
		t.Fatal(err)
	}
	extra := b.Cases[0]
	extra.ID = "extra"
	extra.Query = "这道新增题是否越过了原题库的边界？"
	extra.Bucket = "multi_doc_compare"
	b.Cases = append(b.Cases, extra)
	if _, err := validate(b, kind, snap); err == nil {
		t.Fatal("旧清单不可额外夹带公开分桶")
	}
}
