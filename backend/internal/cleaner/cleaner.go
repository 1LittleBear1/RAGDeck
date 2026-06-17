package cleaner

import "context"

// Cleaner 数据清洗器接口，每种文件类型实现一个 Cleaner。
type Cleaner interface {
	// Clean 对原始文本执行清洗，返回清洗后的文本和清洗报告。
	Clean(ctx context.Context, raw string, opts CleanOptions) (string, *CleanReport, error)
	// FileType 返回该清洗器处理的文件类型。
	FileType() string
}

// CleanOptions 清洗选项，可在全局配置或知识库级别配置。
type CleanOptions struct {
	// Stage 0: 文档质量评估
	EnableQualityCheck bool    `json:"enable_quality_check"` // 是否启用质量评估
	MinQualityScore    float64 `json:"min_quality_score"`    // 低于此分拒绝入库 (默认 0.4)

	// Stage 1: 格式清洗
	RemoveHeaderFooter       bool `json:"remove_header_footer"`
	MergeBrokenLines         bool `json:"merge_broken_lines"`
	StripHTML                bool `json:"strip_html"`
	StripFrontMatter         bool `json:"strip_front_matter"`
	MaxConsecutiveBlankLines int  `json:"max_consecutive_blank_lines"`

	// Stage 2: 去重
	EnableDedup      bool `json:"enable_dedup"`      // 是否启用去重检查
	SimHashThreshold int  `json:"simhash_threshold"` // SimHash 汉明距离阈值 (默认 4)

	// Stage 3: 敏感信息脱敏
	EnablePIIRedaction bool `json:"enable_pii_redaction"` // 是否启用 PII 脱敏

	// 通用
	MinValidCharRatio float64  `json:"min_valid_char_ratio"`
	RemovePatterns    []string `json:"remove_patterns"`
	Verbose           bool     `json:"verbose"`
	ShadowMode        bool     `json:"shadow_mode"`
}

// DefaultCleanOptions 返回默认清洗选项。
func DefaultCleanOptions() CleanOptions {
	return CleanOptions{
		EnableQualityCheck:       true,
		MinQualityScore:          0.4,
		RemoveHeaderFooter:       false,
		MergeBrokenLines:         false,
		StripHTML:                false,
		StripFrontMatter:         false,
		MaxConsecutiveBlankLines: 3,
		EnableDedup:              false,
		SimHashThreshold:         4,
		EnablePIIRedaction:       false,
		MinValidCharRatio:        0.3,
		RemovePatterns:           nil,
		Verbose:                  false,
		ShadowMode:               false,
	}
}

// CleanReport 清洗报告，记录每一步的变更情况。
type CleanReport struct {
	OriginalLength int          `json:"original_length"`
	CleanedLength  int          `json:"cleaned_length"`
	RemovedChars   int          `json:"removed_chars"`
	QualityScore   float64      `json:"quality_score"` // 文档质量评分 (Stage 0)
	QualityGrade   string       `json:"quality_grade"` // 质量等级: high/medium/low
	SimHash        uint64       `json:"simhash"`       // 64 位 SimHash 指纹 (Stage 2)
	ExactHash      string       `json:"exact_hash"`    // SHA-256 精确哈希 (Stage 2)
	Steps          []StepReport `json:"steps"`
	Warnings       []string     `json:"warnings"`
}

// StepReport 单个清洗步骤的报告。
type StepReport struct {
	StepName    string `json:"step_name"`
	CharsBefore int    `json:"chars_before"`
	CharsAfter  int    `json:"chars_after"`
	Removed     int    `json:"removed"`
	Details     string `json:"details"`
}

// AddStep 向报告中添加一个步骤记录。
func (r *CleanReport) AddStep(name string, before, after int, details string) {
	removed := before - after
	if removed < 0 {
		removed = 0
	}
	r.Steps = append(r.Steps, StepReport{
		StepName:    name,
		CharsBefore: before,
		CharsAfter:  after,
		Removed:     removed,
		Details:     details,
	})
}

// AddWarning 向报告中添加一条警告。
func (r *CleanReport) AddWarning(warning string) {
	r.Warnings = append(r.Warnings, warning)
}

// Finalize 计算最终的统计数据和质量评分。
// 如果 QualityScore 已由 Stage 0 设置则保留，否则按清洗后文本计算。
func (r *CleanReport) Finalize() {
	r.RemovedChars = r.OriginalLength - r.CleanedLength
	if r.RemovedChars < 0 {
		r.RemovedChars = 0
	}
	// 仅在 QualityScore 未被 Stage 0 设置时计算（保持为 0 时也允许覆盖）
	if r.QualityScore == 0 && r.OriginalLength > 0 {
		r.QualityScore = float64(r.CleanedLength) / float64(r.OriginalLength)
	}
	if r.QualityGrade == "" {
		r.QualityGrade = scoreToGrade(r.QualityScore)
	}
}
