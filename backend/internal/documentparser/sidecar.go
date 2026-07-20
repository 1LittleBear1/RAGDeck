package documentparser

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
)

// ErrorSidecar 解析错误 sidecar，记录解析失败时的错误码、消息、阶段、页码与质量信息。
type ErrorSidecar struct {
	ErrorCode string       `json:"error_code"`
	Message   string       `json:"message"`
	Stage     string       `json:"stage,omitempty"`
	Page      int          `json:"page,omitempty"`
	Quality   ParseQuality `json:"quality,omitempty"`
}

// SaveNormalizedSidecar 将归一化文档校验后写入 sourcePath 同名的 .normalized.json sidecar 文件，返回写入路径。
func SaveNormalizedSidecar(ctx context.Context, sourcePath string, doc *NormalizedDocument) (string, error) {
	_ = ctx
	if err := doc.Validate(); err != nil {
		return "", err
	}
	path := sourcePath + ".normalized.json"
	if err := writeJSONFile(path, doc); err != nil {
		return "", fmt.Errorf("write normalized sidecar: %w", err)
	}
	return path, nil
}

// SaveErrorSidecar 将解析错误 sidecar 写入 sourcePath 同名的 .normalized.error.json 文件，返回写入路径。
func SaveErrorSidecar(ctx context.Context, sourcePath string, sidecar ErrorSidecar) (string, error) {
	_ = ctx
	path := sourcePath + ".normalized.error.json"
	if sidecar.ErrorCode == "" {
		sidecar.ErrorCode = "parse_error"
	}
	if err := writeJSONFile(path, sidecar); err != nil {
		return "", fmt.Errorf("write normalized error sidecar: %w", err)
	}
	return path, nil
}

func writeJSONFile(path string, value interface{}) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
