package native

import (
	"fmt"
	"github.com/milvus-io/milvus/client/v2/entity"
	"interview-agents/internal/config"
)

func analyzerParams(kind string) (map[string]any, error) {
	switch kind {
	case "jieba_lowercase":
		return map[string]any{"tokenizer": "jieba", "filter": []string{"lowercase"}}, nil
	case "chinese", "standard":
		return map[string]any{"type": kind}, nil
	default:
		return nil, fmt.Errorf("未知分词配置 %q", kind)
	}
}

func buildSchema(name string, dim int, cfg config.BM25Config) (*entity.Schema, error) {
	if name == "" || dim <= 0 {
		return nil, fmt.Errorf("集合名为空或向量维度无效")
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	content := entity.NewField().WithName("content").WithDataType(entity.FieldTypeVarChar).WithMaxLength(int64(cfg.ContentMaxLength))
	s := entity.NewSchema().WithName(name).
		WithField(entity.NewField().WithName("id").WithDataType(entity.FieldTypeVarChar).WithIsPrimaryKey(true).WithMaxLength(255)).
		WithField(entity.NewField().WithName("vector").WithDataType(entity.FieldTypeFloatVector).WithDim(int64(dim))).
		WithField(content).WithField(entity.NewField().WithName("metadata").WithDataType(entity.FieldTypeJSON))
	if cfg.Enabled {
		params, err := analyzerParams(cfg.AnalyzerType)
		if err != nil {
			return nil, err
		}
		content.WithEnableAnalyzer(true).WithEnableMatch(true).WithAnalyzerParams(params)
		s.WithField(entity.NewField().WithName("sparse").WithDataType(entity.FieldTypeSparseVector)).
			WithFunction(entity.NewFunction().WithName("content_bm25").WithType(entity.FunctionTypeBM25).WithInputFields("content").WithOutputFields("sparse"))
	}
	return s, nil
}
