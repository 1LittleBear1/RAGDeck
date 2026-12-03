package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	appconfig "interview-agents/internal/config"
	"interview-agents/internal/milvus/chunkmeta"
	"interview-agents/internal/milvus/native"

	"github.com/cloudwego/eino-ext/components/indexer/milvus"
	"github.com/cloudwego/eino/schema"
	"github.com/milvus-io/milvus-sdk-go/v2/client"
	"github.com/milvus-io/milvus-sdk-go/v2/entity"
)

//参考文档 https://www.cloudwego.io/zh/docs/eino/ecosystem_integration/indexer/indexer_milvus/

// NativeIndexer 定义建集合与写入的原生客户端接口。
type NativeIndexer interface {
	EnsureCollection(context.Context, string, int) error
	Write(context.Context, string, []native.Row, bool) ([]string, error)
}

// IndexerService 封装 Milvus 索引器服务。
type IndexerService struct {
	native                       NativeIndexer
	indexer                      *milvus.Indexer
	config                       *milvus.IndexerConfig
	saveEmbeddingContentForDebug bool
	embeddingContentMaxLength    int
}

// NewIndexerServiceWithDimension 创建新的索引器服务（指定维度）
func NewIndexerServiceWithDimension(ctx context.Context, config *milvus.IndexerConfig, dimension int, splitterConfig *appconfig.SplitterConfig) (*IndexerService, error) {
	if config == nil {
		return nil, fmt.Errorf("config is nil")
	}
	if config.Client == nil {
		return nil, fmt.Errorf("milvus client is nil")
	}
	if config.Collection == "" {
		return nil, fmt.Errorf("collection name is required")
	}
	if config.Embedding == nil {
		return nil, fmt.Errorf("embedding is required")
	}
	if dimension <= 0 {
		return nil, fmt.Errorf("dimension must be positive, got %d", dimension)
	}
	// 构建 Milvus Indexer 配置
	// 使用浮点向量字段以支持 HNSW 等高效索引
	indexerConfig := &milvus.IndexerConfig{
		Client:     config.Client,
		Collection: config.Collection,
		Embedding:  config.Embedding,
		// 显式指定字段，使用 FloatVector 而非默认的 BinaryVector
		Fields: []*entity.Field{
			entity.NewField().
				WithName("id").
				WithDescription("the unique id of the document").
				WithIsPrimaryKey(true).
				WithDataType(entity.FieldTypeVarChar).
				WithMaxLength(255),
			entity.NewField().
				WithName("vector").
				WithDescription("the vector of the document").
				WithIsPrimaryKey(false).
				WithDataType(entity.FieldTypeFloatVector). // 使用浮点向量
				WithDim(int64(dimension)),                 // 使用传入的向量维度
			entity.NewField().
				WithName("content").
				WithDescription("the content of the document").
				WithIsPrimaryKey(false).
				WithDataType(entity.FieldTypeVarChar).
				WithMaxLength(4096), // 增加长度以支持更长的文档
			entity.NewField().
				WithName("metadata").
				WithDescription("the metadata of the document").
				WithIsPrimaryKey(false).
				WithDataType(entity.FieldTypeJSON),
		},
		// 使用 L2 或 COSINE 度量类型（适用于浮点向量）
		MetricType:        milvus.COSINE,
		DocumentConverter: FloatVectorDocumentConverter,
	}
	// 创建 Indexer
	indexer, err := milvus.NewIndexer(ctx, indexerConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create milvus indexer: %w", err)
	}
	return &IndexerService{
		indexer:                      indexer,
		config:                       indexerConfig,
		saveEmbeddingContentForDebug: splitterConfig != nil && splitterConfig.SaveEmbeddingContentForDebug,
		embeddingContentMaxLength: func() int {
			if splitterConfig == nil {
				return 0
			}
			return splitterConfig.EmbeddingContentMaxLength
		}(),
	}, nil
}

// NewNativeIndexerService 复用现有嵌入与元数据转换，集合和写入由现代 SDK 管理。
func NewNativeIndexerService(ctx context.Context, client NativeIndexer, cfg *milvus.IndexerConfig, dim int, splitter *appconfig.SplitterConfig) (*IndexerService, error) {
	if client == nil || cfg == nil || cfg.Client == nil || cfg.Embedding == nil {
		return nil, fmt.Errorf("索引器配置不完整")
	}
	if err := client.EnsureCollection(ctx, cfg.Collection, dim); err != nil {
		return nil, err
	}
	opts := *cfg
	opts.DocumentConverter = FloatVectorDocumentConverter
	s := &IndexerService{config: &opts, native: client}
	if splitter != nil {
		s.saveEmbeddingContentForDebug = splitter.SaveEmbeddingContentForDebug
		s.embeddingContentMaxLength = splitter.EmbeddingContentMaxLength
	}
	return s, nil
}

// Store 存储文档到 Milvus
func (s *IndexerService) Store(ctx context.Context, docs []*schema.Document) ([]string, error) {
	if (s.native == nil && s.indexer == nil) || s.config == nil {
		return nil, fmt.Errorf("indexer is not initialized")
	}

	texts := make([]string, 0, len(docs))
	for _, doc := range docs {
		texts = append(texts, chunkmeta.ResolveEmbeddingText(doc))
	}

	vectors, err := s.config.Embedding.EmbedStrings(ctx, texts)
	if err != nil {
		return nil, fmt.Errorf("failed to embed documents: %w", err)
	}
	if len(vectors) != len(docs) {
		return nil, fmt.Errorf("embedding result length mismatch: %d != %d", len(vectors), len(docs))
	}

	chunkmeta.StripIndexOnlyMetadata(docs, chunkmeta.ContextOptions{
		SaveContentForDebug:   s.saveEmbeddingContentForDebug,
		StoredContentMaxChars: s.embeddingContentMaxLength,
	})

	rows, err := s.config.DocumentConverter(ctx, docs, vectors)
	if err != nil {
		return nil, fmt.Errorf("failed to convert documents: %w", err)
	}

	if s.native != nil {
		ids := make([]string, 0, len(rows))
		for start := 0; start < len(rows); {
			upsert := docs[start].MetaData["snapshot_version"] != nil
			end := start
			var batch []native.Row
			for end < len(rows) && (docs[end].MetaData["snapshot_version"] != nil) == upsert {
				row, ok := rows[end].(*FloatVectorSchema)
				if !ok {
					return nil, fmt.Errorf("未知写入行类型 %T", rows[end])
				}
				batch = append(batch, native.Row{ID: row.ID, Content: row.Content, Vector: row.Vector, MetadataJSON: row.Metadata})
				end++
			}
			keys, err := s.native.Write(ctx, s.config.Collection, batch, upsert)
			if err != nil {
				return nil, err
			}
			ids = append(ids, keys...)
			start = end
		}
		return ids, nil
	}
	var results entity.Column
	if len(docs) > 0 && docs[0].MetaData["snapshot_version"] != nil {
		// 同一任务宕机后可能再次写入相同主键。
		coll, e := s.config.Client.DescribeCollection(ctx, s.config.Collection)
		if e != nil {
			return nil, e
		}
		cols, e := snapshotColumns(rows, coll.Schema)
		if e != nil {
			return nil, e
		}
		results, err = s.config.Client.Upsert(ctx, s.config.Collection, s.config.PartitionName, cols...)
	} else {
		results, err = s.config.Client.InsertRows(ctx, s.config.Collection, s.config.PartitionName, rows)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to insert rows: %w", err)
	}
	if err := s.config.Client.Flush(ctx, s.config.Collection, false); err != nil {
		return nil, fmt.Errorf("failed to flush collection: %w", err)
	}

	ids := make([]string, results.Len())
	for idx := 0; idx < results.Len(); idx++ {
		ids[idx], err = results.GetAsString(idx)
		if err != nil {
			return nil, fmt.Errorf("failed to read inserted id: %w", err)
		}
	}
	return ids, nil
}

// snapshotColumns 修正 SDK v2.4.2 将 VarChar 转成 String、导致 Upsert 拒收的问题。
func snapshotColumns(rows []interface{}, schema *entity.Schema) ([]entity.Column, error) {
	columns, err := entity.AnyToColumns(rows, schema)
	if err != nil {
		return nil, err
	}
	varchar := map[string]bool{}
	for _, f := range schema.Fields {
		varchar[f.Name] = f.DataType == entity.FieldTypeVarChar
	}
	for i, c := range columns {
		if str, ok := c.(*entity.ColumnString); ok && varchar[c.Name()] {
			columns[i] = entity.NewColumnVarChar(c.Name(), str.Data())
		}
	}
	return columns, nil
}

// GetIndexer 获取底层的 Indexer 实例
func (s *IndexerService) GetIndexer() *milvus.Indexer {
	return s.indexer
}

// GetConfig 获取配置
func (s *IndexerService) DeleteByExpr(ctx context.Context, collection string, expr string) error {
	if s.config == nil || s.config.Client == nil {
		return fmt.Errorf("milvus client is nil")
	}
	if collection == "" {
		return fmt.Errorf("collection name is empty")
	}
	if expr == "" {
		return fmt.Errorf("delete expression is empty")
	}
	if err := s.config.Client.Delete(ctx, collection, "", expr); err != nil {
		return fmt.Errorf("failed to delete vectors from collection %s: %w", collection, err)
	}
	return nil
}

func (s *IndexerService) GetConfig() *milvus.IndexerConfig {
	return s.config
}

// 使用 JSON 字符串数组编码主键，避免主键中的引号改变表达式结构。
func (s *IndexerService) DeleteByIDs(ctx context.Context, collection string, ids []string) error {
	for len(ids) > 0 {
		n := min(256, len(ids))
		encoded, err := json.Marshal(ids[:n])
		if err != nil {
			return err
		}
		if collection == "" && s.config != nil {
			collection = s.config.Collection
		}
		if err := s.DeleteByExpr(ctx, collection, "id in "+string(encoded)); err != nil {
			return err
		}
		ids = ids[n:]
	}
	return nil
}

func (s *IndexerService) DocumentVectorIDs(ctx context.Context, collection string, docID uint64) (map[uint32][]string, error) {
	if collection == "" {
		collection = s.config.Collection
	}
	// 首次入库可能在创建集合之前宕机，此时没有遗留主键。
	exists, err := s.config.Client.HasCollection(ctx, collection)
	if err != nil || !exists {
		return nil, err
	}
	opt := client.NewQueryIteratorOption(collection).WithExpr(fmt.Sprintf(`metadata["document_id"] == %d`, docID)).WithOutputFields("id", "metadata")
	iter, err := s.config.Client.QueryIterator(ctx, opt)
	if err != nil {
		return nil, err
	}
	ids := make(map[uint32][]string)
	for {
		rows, err := iter.Next(ctx)
		if errors.Is(err, io.EOF) {
			return ids, nil
		}
		if err != nil {
			return nil, err
		}
		meta, ok := rows.GetColumn("metadata").(*entity.ColumnJSONBytes)
		keys := rows.GetColumn("id")
		if !ok || keys == nil {
			return nil, fmt.Errorf("旧向量查询缺少元数据或主键")
		}
		for i, raw := range meta.Data() {
			var fields struct {
				Version uint32 `json:"snapshot_version"`
			}
			if err := json.Unmarshal(raw, &fields); err != nil {
				return nil, err
			}
			id, err := keys.GetAsString(i)
			if err != nil {
				return nil, err
			}
			ids[fields.Version] = append(ids[fields.Version], id)
		}
	}
}
