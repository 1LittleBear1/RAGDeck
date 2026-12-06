package native

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/milvus-io/milvus/client/v2/column"
	"github.com/milvus-io/milvus/client/v2/entity"
	"github.com/milvus-io/milvus/client/v2/index"
	mc "github.com/milvus-io/milvus/client/v2/milvusclient"
	"github.com/milvus-io/milvus/pkg/v2/util/merr"
	"google.golang.org/grpc"
	"interview-agents/internal/config"
	"strings"
	"time"
)

type Client struct {
	*CapabilityCache
	sdk    *mc.Client
	cfg    config.BM25Config
	metric entity.MetricType
}

func Connect(ctx context.Context, cfg config.MilvusConfig) (*Client, error) {
	if err := cfg.BM25.Validate(); err != nil {
		return nil, err
	}
	sdk, err := mc.New(ctx, &mc.ClientConfig{Address: cfg.Address, Username: cfg.Username, Password: cfg.Password, DBName: cfg.DatabaseName})
	if err != nil {
		return nil, err
	}
	c := &Client{sdk: sdk, cfg: cfg.BM25, metric: entity.MetricType(cfg.MetricType)}
	if c.metric == "" {
		c.metric = entity.COSINE
	}
	c.CapabilityCache = NewCapabilityCache(time.Duration(cfg.BM25.CapabilityCacheTTLSec)*time.Second, time.Now, func(ctx context.Context, name string) (*entity.Schema, error) {
		coll, err := sdk.DescribeCollection(ctx, mc.NewDescribeCollectionOption(name))
		if err != nil {
			return nil, err
		}
		return coll.Schema, nil
	})
	return c, nil
}

func (c *Client) Close(ctx context.Context) error { return c.sdk.Close(ctx) }

func (c *Client) EnsureCollection(ctx context.Context, name string, dim int) error {
	exists, err := c.sdk.HasCollection(ctx, mc.NewHasCollectionOption(name))
	if err != nil {
		return err
	}
	if !exists {
		schema, err := buildSchema(name, dim, c.cfg)
		if err != nil {
			return err
		}
		if err := c.sdk.CreateCollection(ctx, mc.NewCreateCollectionOption(name, schema)); err != nil {
			return err
		}
		c.Invalidate(name)
	}
	if exists {
		state, err := c.sdk.GetLoadState(ctx, mc.NewGetLoadStateOption(name))
		if err != nil {
			return err
		}
		if state.State == entity.LoadStateLoaded {
			return nil
		}
	}
	cap, err := c.Capability(ctx, name)
	if err != nil {
		return err
	}
	fields := []string{"vector"}
	if cap.HasNativeBM25 {
		fields = append(fields, "sparse")
	}
	// 分别等待索引与加载，建表中途失败也能从已完成的步骤继续。
	for _, field := range fields {
		indexes, err := c.sdk.ListIndexes(ctx, mc.NewListIndexOption(name).WithFieldName(field))
		if err != nil && !errors.Is(err, merr.ErrIndexNotFound) {
			return err
		}
		if len(indexes) > 0 {
			continue
		}
		opt := mc.NewCreateIndexOption(name, field, index.NewAutoIndex(c.metric))
		if field == "sparse" {
			opt = mc.NewCreateIndexOption(name, field, index.NewSparseInvertedIndex(entity.BM25, c.cfg.DropRatioBuild))
			opt.WithExtraParam("bm25_k1", c.cfg.K1)
			opt.WithExtraParam("bm25_b", c.cfg.B)
			opt.WithExtraParam("inverted_index_algo", "DAAT_MAXSCORE")
		}
		task, err := c.sdk.CreateIndex(ctx, opt)
		if err != nil {
			return err
		}
		if err := task.Await(ctx); err != nil {
			return err
		}
	}
	task, err := c.sdk.LoadCollection(ctx, mc.NewLoadCollectionOption(name))
	if err != nil {
		return err
	}
	return task.Await(ctx)
}

type Row struct {
	ID           string
	Content      string
	Vector       []float32
	MetadataJSON []byte
}

func writeColumns(rows []Row) ([]column.Column, error) {
	if len(rows) == 0 {
		return nil, fmt.Errorf("缺少写入行")
	}
	ids := make([]string, len(rows))
	contents := make([]string, len(rows))
	vectors := make([][]float32, len(rows))
	metadata := make([][]byte, len(rows))
	dim := len(rows[0].Vector)
	for i, r := range rows {
		if r.ID == "" || dim == 0 || len(r.Vector) != dim || !json.Valid(r.MetadataJSON) {
			return nil, fmt.Errorf("第 %d 行的主键、向量维度或元数据无效", i)
		}
		ids[i], contents[i], vectors[i], metadata[i] = r.ID, r.Content, r.Vector, r.MetadataJSON
	}
	return []column.Column{column.NewColumnVarChar("id", ids), column.NewColumnFloatVector("vector", dim, vectors), column.NewColumnVarChar("content", contents), column.NewColumnJSONBytes("metadata", metadata)}, nil
}

type rowWriter interface {
	Insert(context.Context, mc.InsertOption, ...grpc.CallOption) (mc.InsertResult, error)
	Upsert(context.Context, mc.UpsertOption, ...grpc.CallOption) (mc.UpsertResult, error)
}

func persistRows(ctx context.Context, w rowWriter, name string, cols []column.Column, upsert bool) (column.Column, error) {
	opt := mc.NewColumnBasedInsertOption(name, cols...)
	if upsert {
		result, err := w.Upsert(ctx, opt)
		return result.IDs, err
	}
	result, err := w.Insert(ctx, opt)
	return result.IDs, err
}

func (c *Client) Write(ctx context.Context, name string, rows []Row, upsert bool) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []string{}, nil
	}
	cols, err := writeColumns(rows)
	if err != nil {
		return nil, err
	}
	keys, err := persistRows(ctx, c.sdk, name, cols, upsert)
	if err != nil {
		return nil, err
	}
	if keys == nil || keys.Len() != len(rows) {
		return nil, fmt.Errorf("集合 %s 写入回执的主键数与行数不符", name)
	}
	if c.cfg.FlushAfterWrite {
		if err := c.flush(ctx, name); err != nil {
			return nil, err
		}
	}
	ids := make([]string, len(rows))
	for i := range rows {
		key, err := keys.GetAsString(i)
		if err != nil {
			return nil, err
		}
		ids[i] = key
	}
	return ids, nil
}

// 连续写批次可能超过服务端刷盘频率，仅重试刷盘请求，避免重复插入。
func (c *Client) flush(ctx context.Context, name string) error {
	for attempt := 0; ; attempt++ {
		task, err := c.sdk.Flush(ctx, mc.NewFlushOption(name))
		if err == nil {
			return task.Await(ctx)
		}
		if !errors.Is(err, merr.ErrServiceRateLimit) || attempt >= 4 {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second << attempt):
		}
	}
}

type Hit struct {
	ID, Content string
	Metadata    map[string]any
	Score       float32
}

func (c *Client) Dense(ctx context.Context, name string, vector []float32, filter string, k int) ([]Hit, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if k <= 0 {
		return nil, fmt.Errorf("检索条数必须为正数")
	}
	if len(vector) == 0 {
		return nil, fmt.Errorf("检索向量为空")
	}
	return c.search(ctx, searchOption(name, "vector", entity.FloatVector(vector), c.metric, filter, k, 0))
}
func (c *Client) BM25(ctx context.Context, name, query, filter string, k int) ([]Hit, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if k <= 0 {
		return nil, fmt.Errorf("检索条数必须为正数")
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("检索文本为空")
	}
	return c.search(ctx, searchOption(name, "sparse", entity.Text(query), entity.BM25, filter, k, c.cfg.DropRatioSearch))
}

func searchOption(name, field string, v entity.Vector, metric entity.MetricType, filter string, k int, drop float64) mc.SearchOption {
	opt := mc.NewSearchOption(name, k, []entity.Vector{v}).WithANNSField(field).WithFilter(filter).WithOutputFields("id", "content", "metadata").WithSearchParam("metric_type", string(metric))
	if field == "sparse" {
		p := index.NewSparseAnnParam()
		p.WithDropRatio(drop)
		opt.WithAnnParam(p)
	}
	return opt
}

func (c *Client) search(ctx context.Context, opt mc.SearchOption) ([]Hit, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	results, err := c.sdk.Search(ctx, opt)
	if err != nil {
		return nil, err
	}
	var hits []Hit
	for _, rs := range results {
		if rs.Err != nil {
			return nil, rs.Err
		}
		content, metadata := rs.GetColumn("content"), rs.GetColumn("metadata")
		if rs.ResultCount > 0 && (rs.IDs == nil || content == nil || metadata == nil || len(rs.Scores) != rs.ResultCount) {
			return nil, fmt.Errorf("检索结果字段不完整")
		}
		for i := 0; i < rs.ResultCount; i++ {
			id, err := rs.IDs.GetAsString(i)
			if err != nil {
				return nil, err
			}
			body, err := content.GetAsString(i)
			if err != nil {
				return nil, err
			}
			raw, err := metadata.Get(i)
			if err != nil {
				return nil, err
			}
			data, ok := raw.([]byte)
			if !ok {
				return nil, fmt.Errorf("未知的元数据格式 %T", raw)
			}
			h := Hit{ID: id, Content: body, Score: rs.Scores[i]}
			if err := json.Unmarshal(data, &h.Metadata); err != nil {
				return nil, err
			}
			hits = append(hits, h)
		}
	}
	return hits, nil
}
