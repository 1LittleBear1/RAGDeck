package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"interview-agents/internal/config"
	"interview-agents/internal/contexts/document/domain"
	"interview-agents/internal/documentparser"
	"interview-agents/internal/documentparser/canonical"
)

// NormalizerAdapter 包装现有 documentparser 的 DocumentNormalizer 适配器。
// 复用 consumer 中 extractNormalizedKnowledgeDocument 的解析逻辑，不改变行为。
type NormalizerAdapter struct{}

// NewNormalizerAdapter 创建规范化适配器
func NewNormalizerAdapter() *NormalizerAdapter {
	return &NormalizerAdapter{}
}

// Normalize 将文件解析为规范化文档视图，返回文档视图和 sidecar 路径
func (a *NormalizerAdapter) Normalize(ctx context.Context, filePath, fileType, fileName string) (domain.NormalizedDocumentView, string, error) {
	doc, sidecarPath, err := extractNormalizedDocument(ctx, filePath, fileType, fileName)
	if err != nil {
		return domain.NormalizedDocumentView{}, "", err
	}
	return normalizedDocumentToView(doc), sidecarPath, nil
}

// extractNormalizedDocument 复用 consumer 中的解析逻辑，行为完全一致
func extractNormalizedDocument(ctx context.Context, filePath, fileType, fileName string) (*documentparser.NormalizedDocument, string, error) {
	if strings.TrimSpace(filePath) == "" {
		return nil, "", fmt.Errorf("file path is empty")
	}
	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read source file: %w", err)
	}

	normalizedType := documentparser.NormalizeFileType(fileType)
	if normalizedType == "" {
		return nil, "", fmt.Errorf("file type is empty")
	}

	var doc *documentparser.NormalizedDocument
	if documentparser.IsLocalType(normalizedType) {
		doc, err = documentparser.NormalizeLocal(ctx, documentparser.LocalRequest{
			FileName:   fileName,
			FileType:   normalizedType,
			SourcePath: filePath,
			Content:    content,
		})
	} else if documentparser.IsProviderType(normalizedType) {
		timeout := time.Duration(config.Global.RAG.DocumentParser.TimeoutMS) * time.Millisecond
		provider, providerErr := documentparser.NewProvider(documentparser.ProviderConfig{
			Provider: config.Global.RAG.DocumentParser.Provider,
			Endpoint: config.Global.RAG.DocumentParser.Endpoint,
			Timeout:  timeout,
		})
		if providerErr != nil {
			_, _ = documentparser.SaveErrorSidecar(ctx, filePath, buildParseErrorSidecar(providerErr))
			return nil, "", providerErr
		}
		options := map[string]interface{}{
			"engine":      config.Global.RAG.DocumentParser.Engine,
			"strict_mode": config.Global.RAG.DocumentParser.StrictMode,
			"ocr": map[string]interface{}{
				"provider":   config.Global.RAG.DocumentParser.OCR.Provider,
				"endpoint":   config.Global.RAG.DocumentParser.OCR.Endpoint,
				"timeout_ms": config.Global.RAG.DocumentParser.OCR.TimeoutMS,
			},
		}
		if normalizedType == "pdf" {
			options["pdf_backend"] = "pypdfium2"
		}
		doc, err = provider.Parse(ctx, documentparser.ProviderRequest{
			FileName: fileName,
			FileType: normalizedType,
			Content:  content,
			Options:  options,
		})
	} else {
		return nil, "", fmt.Errorf("unsupported file type: %s", normalizedType)
	}
	if err != nil {
		_, _ = documentparser.SaveErrorSidecar(ctx, filePath, buildParseErrorSidecar(err))
		return nil, "", err
	}
	doc, err = canonical.Normalize(doc)
	if err != nil {
		_, _ = documentparser.SaveErrorSidecar(ctx, filePath, buildParseErrorSidecar(err))
		return nil, "", err
	}

	sidecarPath, err := documentparser.SaveNormalizedSidecar(ctx, filePath, doc)
	if err != nil {
		return nil, "", err
	}
	return doc, sidecarPath, nil
}

// buildParseErrorSidecar 构建解析错误 sidecar
func buildParseErrorSidecar(err error) documentparser.ErrorSidecar {
	sidecar := documentparser.ErrorSidecar{
		ErrorCode: "parse_error",
		Message:   err.Error(),
	}

	var providerErr *documentparser.ProviderError
	if errors.As(err, &providerErr) {
		sidecar.ErrorCode = providerErr.Code
		sidecar.Message = providerErr.Message
		sidecar.Stage = providerErr.Stage
		sidecar.Page = providerErr.Page
	}
	return sidecar
}
