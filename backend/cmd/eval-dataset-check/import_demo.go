package main

import (
	"context"
	"encoding/json"
	"fmt"
	"gopkg.in/yaml.v3"
	d "interview-agents/internal/contexts/evaluation/domain"
	kb "interview-agents/internal/contexts/kb/domain"
	"interview-agents/internal/mcp/client"
	"os"
	"strconv"
	"time"
)

type destination struct {
	tenant, kb uint64
	collection string
	api        *client.Client
}

func demoDestinations(url string) (map[uint64]destination, error) {
	out := map[uint64]destination{}
	seen := map[uint64]bool{}
	for i := uint64(1); i <= 3; i++ {
		prefix := fmt.Sprintf("S24_%d_", i)
		tenant, err := strconv.ParseUint(os.Getenv(prefix+"TENANT_ID"), 10, 64)
		if err != nil || tenant == 0 || seen[tenant] {
			return nil, fmt.Errorf("请配置三个独立测试租户的 %sTENANT_ID", prefix)
		}
		seen[tenant] = true
		id, err := strconv.ParseUint(os.Getenv(prefix+"KB_ID"), 10, 64)
		if err != nil || id == 0 {
			return nil, fmt.Errorf("请配置 %sKB_ID", prefix)
		}
		key := os.Getenv(prefix + "API_KEY")
		if key == "" {
			return nil, fmt.Errorf("请配置 %sAPI_KEY", prefix)
		}
		api, err := client.New(url, key, 15*time.Second)
		if err != nil {
			return nil, err
		}
		out[i] = destination{tenant, id, os.Getenv(prefix + "COLLECTION"), api}
	}
	return out, nil
}
func importDemo(ctx context.Context, url, dir, manifestPath string, b d.DatasetBundle) (d.DatasetBundle, error) {
	dest, err := demoDestinations(url)
	if err != nil {
		return b, err
	}
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return b, err
	}
	var m manifest
	if err = yaml.Unmarshal(raw, &m); err != nil {
		return b, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return b, err
	}
	defer func() {
		if e := root.Close(); e != nil {
			fmt.Fprintln(os.Stderr, e)
		}
	}()
	docs := map[uint64]uint64{}
	for i, s := range m.Sources {
		target, ok := dest[s.TenantID]
		if !ok {
			return b, fmt.Errorf("未知演示租户 %d", s.TenantID)
		}
		content, err := root.ReadFile(s.Path)
		if err != nil {
			return b, err
		}
		note := client.IngestNoteOrURLRequest{KBID: target.kb, PublicIngestInput: kb.PublicIngestInput{Title: s.Title, Content: string(content)}}
		job, err := target.api.IngestNoteOrURL(ctx, note)
		if err != nil {
			return b, fmt.Errorf("%s: %w", s.Path, err)
		}
		if job.DocumentID == 0 || job.KBID != target.kb {
			return b, fmt.Errorf("%s 入库回执缺少文档或知识库不匹配", s.Path)
		}
		for status := job.TaskStatus; status != "completed"; {
			if status != "working" || job.JobID == 0 {
				return b, fmt.Errorf("%s 入库状态 %q", s.Path, status)
			}
			select {
			case <-ctx.Done():
				return b, ctx.Err()
			case <-time.After(time.Second):
			}
			state, err := target.api.GetIngestTask(ctx, job.JobID)
			if err != nil {
				return b, err
			}
			if state.DocumentID != job.DocumentID || state.KBID != target.kb {
				return b, fmt.Errorf("任务文档范围不一致")
			}
			status = state.Status
		}
		docs[uint64(i+1)] = job.DocumentID
	}
	for i := range b.Cases {
		c := &b.Cases[i]
		target := dest[c.TenantID]
		c.TenantID = target.tenant
		c.KBIDs = []uint64{target.kb}
		c.Collection = target.collection
		if rawID, ok := c.MetadataFilter["document_id"]; ok {
			n, ok := rawID.(json.Number)
			if !ok {
				return b, fmt.Errorf("%s 的逻辑文档编号无效", c.ID)
			}
			id, err := strconv.ParseUint(string(n), 10, 64)
			if err != nil || docs[id] == 0 {
				return b, fmt.Errorf("%s 没有对应的入库回执", c.ID)
			}
			c.MetadataFilter["document_id"] = docs[id]
		}
	}
	return b, nil
}
