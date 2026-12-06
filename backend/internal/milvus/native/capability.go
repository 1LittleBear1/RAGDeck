package native

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/milvus-io/milvus/client/v2/entity"
	"slices"
	"sync"
	"time"
)

type CollectionCapability struct {
	Collection                             string
	HasNativeBM25                          bool
	ContentField, SparseField, VectorField string
	Analyzer                               string
	CheckedAt                              time.Time
}

type CapabilityCache struct {
	mu         sync.RWMutex
	entries    map[string]CollectionCapability
	generation uint64
	ttl        time.Duration
	clock      func() time.Time
	describe   func(context.Context, string) (*entity.Schema, error)
}

func NewCapabilityCache(ttl time.Duration, clock func() time.Time, describe func(context.Context, string) (*entity.Schema, error)) *CapabilityCache {
	return &CapabilityCache{entries: make(map[string]CollectionCapability), ttl: ttl, clock: clock, describe: describe}
}

func (c *CapabilityCache) Invalidate(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, name)
	c.generation++
}

func (c *CapabilityCache) Capability(ctx context.Context, name string) (CollectionCapability, error) {
	if err := ctx.Err(); err != nil {
		return CollectionCapability{}, err
	}
	c.mu.RLock()
	hit, ok := c.entries[name]
	gen := c.generation
	c.mu.RUnlock()
	if ok && c.clock().Sub(hit.CheckedAt) < c.ttl {
		return hit, nil
	}
	schema, err := c.describe(ctx, name)
	if err != nil {
		return CollectionCapability{}, err
	}
	if schema == nil {
		return CollectionCapability{}, fmt.Errorf("集合 %s 缺少 Schema", name)
	}
	v := CollectionCapability{Collection: name, CheckedAt: c.clock()}
	for _, f := range schema.Fields {
		switch {
		case f.Name == "sparse" && f.DataType == entity.FieldTypeSparseVector:
			v.SparseField = f.Name
		case f.Name == "content":
			v.ContentField = f.Name
			v.Analyzer = analyzerName(f.TypeParams["analyzer_params"])
		case f.Name == "vector":
			v.VectorField = f.Name
		}
	}
	for _, fn := range schema.Functions {
		if fn.Type == entity.FunctionTypeBM25 && v.SparseField != "" && slices.Equal(fn.InputFieldNames, []string{"content"}) && slices.Equal(fn.OutputFieldNames, []string{"sparse"}) {
			v.HasNativeBM25 = true
			break
		}
	}
	c.mu.Lock()
	// 重建期间已失效的描述结果不能覆盖新的缓存记录。
	if gen == c.generation {
		c.entries[name] = v
	}
	c.mu.Unlock()
	return v, nil
}

func analyzerName(raw string) string {
	var params struct {
		Type      string
		Tokenizer string
		Filter    []string
	}
	if err := json.Unmarshal([]byte(raw), &params); err != nil {
		return "unknown"
	}
	if params.Type != "" {
		return params.Type
	}
	if params.Tokenizer == "jieba" && slices.Equal(params.Filter, []string{"lowercase"}) {
		return "jieba_lowercase"
	}
	return "custom"
}
