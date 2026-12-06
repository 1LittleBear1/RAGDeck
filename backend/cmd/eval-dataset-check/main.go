package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"gopkg.in/yaml.v3"
	"interview-agents/internal/config"
	d "interview-agents/internal/contexts/evaluation/domain"
	infra "interview-agents/internal/contexts/evaluation/infrastructure"
	kb "interview-agents/internal/contexts/kb/domain"
	policy "interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/repository"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type source struct {
	TextSHA256                               string `yaml:"text_sha256"`
	Path, Text, SHA256, Title, Category, URL string
	TenantID                                 uint64 `yaml:"tenant_id"`
	KBID                                     uint64 `yaml:"kb_id"`
}
type manifest struct {
	Kind    string
	Sources []source
}

func localCorpus(dir, path string) (*infra.Snapshot, string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	var m manifest
	if err = yaml.Unmarshal(raw, &m); err != nil {
		return nil, "", err
	}
	if m.Kind != "demo" && m.Kind != "real" && m.Kind != "public" {
		return nil, "", fmt.Errorf("清单 kind 须为 demo、real 或 public")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, "", err
	}
	defer func() {
		if err := root.Close(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}()
	var rows []infra.SnapshotChunk
	tenants := map[uint64]bool{}
	seen := map[string]bool{}
	for i, src := range m.Sources {
		if seen[src.Path] || src.Path == "" || src.TenantID == 0 || src.KBID == 0 || src.Category == "" || src.Title == "" {
			return nil, "", fmt.Errorf("第 %d 项重复或缺少文件、标签或范围", i+1)
		}
		seen[src.Path] = true
		tenants[src.TenantID] = true
		if m.Kind == "real" && !strings.HasPrefix(src.URL, "https://") {
			return nil, "", fmt.Errorf("%s 缺少公开来源", src.Path)
		}
		f, err := root.Open(src.Path)
		if err != nil {
			return nil, "", err
		}
		digest := sha256.New()
		_, readErr := io.Copy(digest, f)
		if err = errors.Join(readErr, f.Close()); err != nil {
			return nil, "", err
		}
		if !strings.EqualFold(src.SHA256, hex.EncodeToString(digest.Sum(nil))) {
			return nil, "", fmt.Errorf("%s 的 SHA256 不匹配", src.Path)
		}
		textPath := src.Text
		if textPath == "" {
			textPath = src.Path
		}
		content, err := root.ReadFile(textPath)
		if err != nil {
			return nil, "", err
		}
		if textPath != src.Path && !strings.EqualFold(fmt.Sprintf("%x", sha256.Sum256(content)), src.TextSHA256) {
			return nil, "", fmt.Errorf("%s 的解析原文 SHA256 不匹配", textPath)
		}
		if !utf8.Valid(content) || strings.TrimSpace(string(content)) == "" {
			return nil, "", fmt.Errorf("%s 需要非空 UTF-8 原文", textPath)
		}
		var heading [6]string
		idx := 0
		for _, para := range strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n\n") {
			para = strings.TrimSpace(para)
			if para == "" {
				continue
			}
			for _, line := range strings.Split(para, "\n") {
				n := len(line) - len(strings.TrimLeft(line, "#"))
				if n > 0 && n <= 6 && strings.HasPrefix(line[n:], " ") {
					clear(heading[n-1:])
					heading[n-1] = strings.TrimSpace(line[n:])
				}
			}
			rows = append(rows, infra.SnapshotChunk{DocumentID: uint64(i + 1), TenantID: src.TenantID, KBID: src.KBID, FileName: filepath.Base(src.Path), ChunkSnapshotRecord: kb.ChunkSnapshotRecord{ChunkIndex: idx, ChunkID: fmt.Sprintf("source:%s#%d", src.Path, idx), Content: para, SectionPath: strings.TrimSpace(strings.Join(heading[:], " "))}})
			idx++
		}
	}
	if len(tenants) != 3 {
		return nil, "", fmt.Errorf("清单需要三个租户，实际 %d", len(tenants))
	}
	snap, err := infra.NewSnapshot(rows)
	return snap, m.Kind, err
}

func validate(bundle d.DatasetBundle, kind string, snap d.EvidenceSnapshot) ([]d.DatasetCase, error) {
	counts := map[string]int{}
	ids := map[string]bool{}
	queries := map[string]bool{}
	var issues []error
	if strings.TrimSpace(bundle.DatasetVersion) == "" {
		issues = append(issues, errors.New("缺少 dataset_version"))
	}
	for _, c := range bundle.Cases {
		q := d.NormalizeQuote(c.Query)
		if strings.TrimSpace(c.ID) == "" || q == "" || ids[c.ID] || queries[q] || c.TenantID == 0 || len(c.KBIDs) == 0 || slices.Contains(c.KBIDs, uint64(0)) {
			issues = append(issues, fmt.Errorf("%q: 缺少必填字段或题目重复", c.ID))
		}
		ids[c.ID] = true
		queries[q] = true
		counts[c.Bucket]++
		refuse := c.Bucket == "out_of_domain_refusal"
		if refuse && (c.ExpectedBehavior != "refuse" || len(c.AnchorQuotes)+len(c.CrossChunkAnchors)+len(c.RelevantIDs)+len(c.CitationTargets) > 0) || !refuse && (c.ExpectedBehavior != "answer" || len(c.AnchorQuotes) == 0) {
			issues = append(issues, fmt.Errorf("%s: 预期行为与证据不一致", c.ID))
		}
		if c.Bucket == "multi_doc_filter" && len(c.MetadataFilter) == 0 || c.Bucket == "cross_section_detail" && len(c.CrossChunkAnchors) == 0 {
			issues = append(issues, fmt.Errorf("%s: 缺少分桶专用标注", c.ID))
		}
		if _, err := policy.CompileMetadataFilter(c.MetadataFilter); err != nil {
			issues = append(issues, fmt.Errorf("%s: %w", c.ID, err))
		}
	}
	want := []int{5, 5, 5, 5, 5}
	if kind == "real" {
		want = []int{30, 35, 35, 25, 25}
	}
	buckets := d.Buckets()
	if kind == "public" {
		buckets = d.PublicBuckets()
		if len(bundle.Cases) < 45 || len(bundle.Cases) > 50 {
			issues = append(issues, fmt.Errorf("公开题库需 45 至 50 题"))
		}
		for _, c := range bundle.Cases {
			if !slices.Contains(buckets, c.Bucket) {
				issues = append(issues, fmt.Errorf("%s: 未知公开分桶", c.ID))
			}
			if c.Bucket == "cross_section_exception" && len(c.CrossChunkAnchors) == 0 {
				issues = append(issues, fmt.Errorf("%s: 缺少例外条款锚点", c.ID))
			}
			if c.Bucket == "multi_doc_compare" {
				files := map[string]bool{}
				for _, a := range c.AnchorQuotes {
					files[a.FileName] = true
				}
				if len(files) < 2 {
					issues = append(issues, fmt.Errorf("%s: 比较题需引用两篇文档", c.ID))
				}
			}
		}
	}
	if kind != "public" {
		for bucket := range counts {
			if !slices.Contains(buckets, bucket) {
				issues = append(issues, fmt.Errorf("%s 清单不支持分桶 %s", kind, bucket))
			}
		}
	}
	for i, b := range buckets {
		if kind == "public" {
			if counts[b] < 8 || counts[b] > 10 {
				issues = append(issues, fmt.Errorf("%s 需要 8 至 10 题，实际 %d", b, counts[b]))
			}
			continue
		}
		if counts[b] != want[i] {
			issues = append(issues, fmt.Errorf("%s 需要 %d 题，实际 %d", b, want[i], counts[b]))
		}
	}
	resolved, err := d.ResolveDataset(bundle.Cases, snap)
	issues = append(issues, err)
	return resolved, errors.Join(issues...)
}

func run() error {
	dataset := flag.String("dataset", "", "题库 JSON")
	dir := flag.String("corpus-dir", "", "语料根目录")
	manifestPath := flag.String("manifest", "", "清单路径，默认使用语料目录下的 manifest.yaml")
	cfgPath := flag.String("config", "", "提供后同时验证数据库活动快照")
	mapped := flag.String("mapped", "", "保存已映射题库，需提供数据库配置")
	importURL := flag.String("import-demo", "", "通过此测试服务导入演示包，并将回执绑定到 --mapped 题库")
	flag.Parse()
	if *importURL != "" && *mapped == "" {
		return errors.New("导入演示包需要 --mapped 指定输出路径")
	}
	if *mapped != "" && *cfgPath == "" && *importURL == "" {
		return errors.New("写出真实切片编号需要 --config")
	}
	if *manifestPath == "" {
		*manifestPath = filepath.Join(*dir, "manifest.yaml")
	}
	bundle, err := infra.LoadDatasetBundle(*dataset)
	if err != nil {
		return err
	}
	snapshot, kind, err := localCorpus(*dir, *manifestPath)
	if err != nil {
		return err
	}
	if _, err = validate(bundle, kind, snapshot); err != nil {
		return err
	}
	if *importURL != "" {
		if kind != "demo" && kind != "public" {
			return errors.New("仅演示和公开清单可一键导入")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		bundle, err = importDemo(ctx, *importURL, *dir, *manifestPath, bundle)
		if err != nil {
			return err
		}
	}
	if *cfgPath != "" {
		cfg, err := config.LoadConfig(*cfgPath)
		if err != nil {
			return err
		}
		if err = repository.InitDatabaseOnly(cfg.Database); err != nil {
			return err
		}
		live, err := infra.LoadActiveSnapshot(context.Background(), repository.GetDB(), bundle.Cases)
		if err != nil {
			return err
		}
		bundle.Cases, err = validate(bundle, kind, live)
		if err != nil {
			return err
		}
	}
	if *mapped != "" {
		data, err := json.MarshalIndent(bundle, "", "  ")
		if err != nil {
			return err
		}
		if err = os.WriteFile(*mapped, data, 0600); err != nil {
			return err
		}
	}
	anchors := 0
	for _, c := range bundle.Cases {
		anchors += len(c.AnchorQuotes) + len(c.CrossChunkAnchors)
	}
	fmt.Printf("%s: %d 题，五桶配比通过，%d 个原文锚点全部匹配\n", kind, len(bundle.Cases), anchors)
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
