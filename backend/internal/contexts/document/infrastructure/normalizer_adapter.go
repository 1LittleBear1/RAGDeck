package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"interview-agents/internal/cleaner"
	"interview-agents/internal/config"
	"interview-agents/internal/contexts/document/domain"
	"interview-agents/internal/documentparser"
	"interview-agents/internal/documentparser/canonical"
)

// NormalizerAdapter 包装现有 documentparser 的 DocumentNormalizer 适配器。
// 在保存 sidecar 前完成清洗和规范化。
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

// extractNormalizedDocument 解析源文件，按配置清洗并保存归一化结果。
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
			return nil, "", recordParseError(ctx, filePath, providerErr)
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
		return nil, "", recordParseError(ctx, filePath, err)
	}
	if config.Global.RAG.FeatureFlags.EnableCleaning {
		cfg := config.Global.RAG.Cleaner
		opts := cleaner.DefaultCleanOptions()
		opts.RemoveHeaderFooter = cfg.RemoveHeaderFooter
		opts.MergeBrokenLines = cfg.MergeBrokenLines
		opts.StripHTML = cfg.StripHTML
		opts.StripFrontMatter = cfg.StripFrontMatter
		opts.MaxConsecutiveBlankLines = cfg.MaxConsecutiveBlankLines
		opts.MinValidCharRatio = cfg.MinValidCharRatio
		opts.EnableDedup = cfg.EnableDedup
		opts.SimHashThreshold = cfg.SimHashThreshold
		opts.EnablePIIRedaction = cfg.EnablePIIRedaction
		opts.Verbose = cfg.Verbose
		if err := cleaner.CleanParsedDocument(ctx, doc, cleaner.NewPipeline(opts, true)); err != nil {
			return nil, "", recordParseError(ctx, filePath, err)
		}
	}
	doc, err = canonical.Normalize(doc)
	if err != nil {
		return nil, "", recordParseError(ctx, filePath, err)
	}

	sidecarPath, err := documentparser.SaveNormalizedSidecar(ctx, filePath, doc)
	if err != nil {
		return nil, "", err
	}
	return doc, sidecarPath, nil
}

func recordParseError(ctx context.Context, path string, cause error) error {
	if _, err := documentparser.SaveErrorSidecar(ctx, path, buildParseErrorSidecar(cause)); err != nil {
		return errors.Join(cause, fmt.Errorf("save parse error sidecar: %w", err))
	}
	return cause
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
