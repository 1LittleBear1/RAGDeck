package infrastructure

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"

	"interview-agents/internal/contexts/evaluation/domain"
)

// LoadDatasetBundle 从 JSON 文件加载评估数据集包。
func LoadDatasetBundle(path string) (domain.DatasetBundle, error) {
	var bundle domain.DatasetBundle
	data, err := os.ReadFile(path)
	if err != nil {
		return bundle, err
	}
	if !json.Valid(data) {
		return bundle, fmt.Errorf("数据集 %s 不是有效的 JSON", path)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&bundle); err != nil {
		return bundle, fmt.Errorf("parse dataset %s: %w", path, err)
	}
	return bundle, nil
}

// LoadProfileBundle 从 JSON 文件加载策略配置包。
func LoadProfileBundle(path string) (domain.ProfileBundle, error) {
	var bundle domain.ProfileBundle
	data, err := os.ReadFile(path)
	if err != nil {
		return bundle, err
	}
	if err := json.Unmarshal(data, &bundle); err != nil {
		return bundle, fmt.Errorf("parse profiles %s: %w", path, err)
	}
	return bundle, nil
}

// LoadGateThresholds 从 JSON 文件加载质量门阈值。
func LoadGateThresholds(path string) (domain.GateThresholds, error) {
	var thresholds domain.GateThresholds
	data, err := os.ReadFile(path)
	if err != nil {
		return thresholds, err
	}
	if err := json.Unmarshal(data, &thresholds); err != nil {
		return thresholds, fmt.Errorf("parse gate thresholds %s: %w", path, err)
	}
	return thresholds, nil
}

// SaveReportJSON 将评估报告保存为 JSON 文件。
func SaveReportJSON(path string, report *domain.Report) error {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// SaveReportMarkdown 将评估报告渲染为 Markdown 并保存到文件。
func SaveReportMarkdown(path string, report *domain.Report) error {
	content := domain.RenderMarkdownReport(report)
	return os.WriteFile(path, []byte(content), 0o644)
}
