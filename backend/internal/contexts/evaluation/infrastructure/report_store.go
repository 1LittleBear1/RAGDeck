package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"interview-agents/internal/contexts/evaluation/domain"
)

// ReportStore 文件系统实现的评估报告存储。
type ReportStore struct{}

// NewReportStore 创建文件系统报告存储。
func NewReportStore() *ReportStore {
	return &ReportStore{}
}

// Save 将报告保存为 JSON 文件，返回文件路径。
func (s *ReportStore) Save(ctx context.Context, runID string, report *domain.Report) (string, error) {
	backendRoot, err := resolveBackendRoot()
	if err != nil {
		return "", err
	}
	reportDir := filepath.Join(backendRoot, "runtime", "eval-reports")
	if err := os.MkdirAll(reportDir, 0o755); err != nil {
		return "", err
	}
	reportPath := filepath.Join(reportDir, runID+".json")
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(reportPath, data, 0o644); err != nil {
		return "", err
	}
	return reportPath, nil
}

// Load 从文件路径加载评估报告。
func (s *ReportStore) Load(ctx context.Context, reportPath string) (*domain.Report, error) {
	data, err := os.ReadFile(reportPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read evaluation report: %w", err)
	}
	var report domain.Report
	if err := json.Unmarshal(data, &report); err != nil {
		return nil, fmt.Errorf("failed to parse evaluation report: %w", err)
	}
	return &report, nil
}

func resolveBackendRoot() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}

	current := wd
	for {
		if _, statErr := os.Stat(filepath.Join(current, "go.mod")); statErr == nil {
			return current, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("backend go.mod not found from %s", wd)
		}
		current = parent
	}
}
