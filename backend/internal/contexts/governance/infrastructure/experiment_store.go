package infrastructure

import (
	"context"
	"fmt"
	"hash/fnv"
	"sort"
	"strings"
	"sync"
	"time"

	"interview-agents/internal/config"
)

// CompensationEnqueuer 补偿任务入队端口，由外部注入以避免与 governance/infrastructure 形成循环依赖。
// governance/infrastructure 通过 SetCompensationEnqueuer 注入 CompensationQueue 的包装实现。
type CompensationEnqueuer interface {
	Enqueue(scope, traceID, requestID, reason string, payload map[string]interface{})
}

// noopCompensationEnqueuer 默认空实现，未注入时不执行任何操作。
type noopCompensationEnqueuer struct{}

func (noopCompensationEnqueuer) Enqueue(scope, traceID, requestID, reason string, payload map[string]interface{}) {
}

// compensationEnqueuer 包级注入实例，默认 noop。由 governance/infrastructure 调用
// SetCompensationEnqueuer 注入真实实现。
var compensationEnqueuer CompensationEnqueuer = noopCompensationEnqueuer{}

// SetCompensationEnqueuer 注入补偿任务入队实现（由 main 或 adapter 初始化时调用）。
func SetCompensationEnqueuer(enq CompensationEnqueuer) {
	if enq == nil {
		compensationEnqueuer = noopCompensationEnqueuer{}
		return
	}
	compensationEnqueuer = enq
}

const (
	StrategyTypeRewrite       = "rewrite"       // 改写策略
	StrategyTypeCandidateTopK = "candidate_topk" // 候选 TopK 策略

	GroupBaseline  = "baseline"  // 基线组
	GroupCandidate = "candidate" // 候选组
	GroupShadow    = "shadow"    // 影子组

	StatusDraft    = "draft"    // 草稿
	StatusRunning  = "running"  // 运行中
	StatusPaused   = "paused"   // 已暂停
	StatusStopped  = "stopped"  // 已停止
	StatusFinished = "finished" // 已完成

	EnvAll      = "all"      // 全部环境
	EnvInternal = "internal" // 内部环境（管理员）
	EnvExternal = "external" // 外部环境（普通用户）
)

// experimentConfigRecord 实验配置记录（infrastructure 内部类型，外部使用 domain.ExperimentRecord）。
type experimentConfigRecord struct {
	ExperimentID      string    `json:"experiment_id"`
	ExperimentName    string    `json:"experiment_name"`
	StrategyType      string    `json:"strategy_type"`
	BaselineVersion   string    `json:"baseline_version"`
	CandidateVersion  string    `json:"candidate_version"`
	TrafficRatio      int       `json:"traffic_ratio"`
	TargetKBIDs       []uint64  `json:"target_kb_ids,omitempty"`
	TargetQueryTypes  []string  `json:"target_query_types,omitempty"`
	TargetEnvironment string    `json:"target_environment,omitempty"`
	ShadowMode        bool      `json:"shadow_mode"`
	StartTime         time.Time `json:"start_time"`
	EndTime           time.Time `json:"end_time"`
	Owner             string    `json:"owner"`
	Status            string    `json:"status"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// experimentOverride 实验覆盖项（infrastructure 内部类型）。
type experimentOverride struct {
	QueryType       string
	CandidateTopK   int
	ForceRewriteOff bool
}

// experimentDecision 实验决策结果（infrastructure 内部类型）。
type experimentDecision struct {
	ExperimentID      string             `json:"experiment_id"`
	ExperimentName    string             `json:"experiment_name,omitempty"`
	StrategyType      string             `json:"strategy_type,omitempty"`
	Group             string             `json:"group,omitempty"`
	BaselineVersion   string             `json:"baseline_version,omitempty"`
	CandidateVersion  string             `json:"candidate_version,omitempty"`
	TrafficRatio      int                `json:"traffic_ratio,omitempty"`
	TargetKBIDs       []uint64           `json:"target_kb_ids,omitempty"`
	TargetQueryTypes  []string           `json:"target_query_types,omitempty"`
	TargetEnvironment string             `json:"target_environment,omitempty"`
	ShadowMode        bool               `json:"shadow_mode"`
	Matched           bool               `json:"matched"`
	Reason            string             `json:"reason,omitempty"`
	Override          experimentOverride `json:"override"`
}

// experimentSummary 实验汇总（infrastructure 内部类型）。
type experimentSummary struct {
	ExperimentID          string    `json:"experiment_id"`
	ExperimentName        string    `json:"experiment_name"`
	StrategyType          string    `json:"strategy_type"`
	Status                string    `json:"status"`
	ShadowMode            bool      `json:"shadow_mode"`
	TrafficRatio          int       `json:"traffic_ratio"`
	BaselineVersion       string    `json:"baseline_version"`
	CandidateVersion      string    `json:"candidate_version"`
	StartTime             time.Time `json:"start_time"`
	EndTime               time.Time `json:"end_time"`
	Owner                 string    `json:"owner"`
	BaselineSampleSize    int       `json:"baseline_sample_size"`
	CandidateSampleSize   int       `json:"candidate_sample_size"`
	ShadowSampleSize      int       `json:"shadow_sample_size"`
	AvgDurationDeltaMS    float64   `json:"avg_duration_delta_ms"`
	AvgContextTokensDelta float64   `json:"avg_context_tokens_delta"`
	ErrorRateDelta        float64   `json:"error_rate_delta"`
	UpdatedAt             time.Time `json:"updated_at"`
}

// requestScope 请求上下文作用域，用于实验分组决策。
type requestScope struct {
	userID    uint
	userRole  string
	kbIDs     []uint64
	queryType string
	requestID string
	query     string
	topK      int
	now       time.Time
}

var (
	experimentStateMu sync.RWMutex
	experiments       = map[string]experimentConfigRecord{}
	order             []string
	experimentSeq     int
)

// List 列出所有实验配置记录。
func List() []experimentConfigRecord {
	experimentStateMu.RLock()
	defer experimentStateMu.RUnlock()

	items := make([]experimentConfigRecord, 0, len(order))
	for _, id := range order {
		record, ok := experiments[id]
		if ok {
			items = append(items, cloneRecord(record))
		}
	}
	return items
}

// Get 获取指定实验配置记录。
func Get(experimentID string) (experimentConfigRecord, bool) {
	experimentStateMu.RLock()
	defer experimentStateMu.RUnlock()

	record, ok := experiments[strings.TrimSpace(experimentID)]
	if !ok {
		return experimentConfigRecord{}, false
	}
	return cloneRecord(record), true
}

// Save 创建或更新实验配置记录。
func Save(record experimentConfigRecord) (experimentConfigRecord, error) {
	experimentStateMu.Lock()
	defer experimentStateMu.Unlock()

	now := time.Now().UTC()
	if record.ExperimentID == "" {
		experimentSeq++
		record.ExperimentID = fmt.Sprintf("exp-%d", experimentSeq)
		record.CreatedAt = now
		order = append([]string{record.ExperimentID}, order...)
	} else if existing, ok := experiments[record.ExperimentID]; ok {
		record.CreatedAt = existing.CreatedAt
	}
	record.ExperimentName = strings.TrimSpace(record.ExperimentName)
	record.StrategyType = normalizeStrategyType(record.StrategyType)
	record.BaselineVersion = strings.TrimSpace(record.BaselineVersion)
	record.CandidateVersion = strings.TrimSpace(record.CandidateVersion)
	record.TargetEnvironment = normalizeEnvironment(record.TargetEnvironment)
	record.Owner = strings.TrimSpace(record.Owner)
	record.Status = normalizeStatus(record.Status)
	record.TargetQueryTypes = normalizeStrings(record.TargetQueryTypes)
	record.TargetKBIDs = append([]uint64(nil), record.TargetKBIDs...)
	record.UpdatedAt = now

	if err := validateRecord(record); err != nil {
		return experimentConfigRecord{}, err
	}
	experiments[record.ExperimentID] = record
	return cloneRecord(record), nil
}

// RollbackExperimentConfig 回滚实验，停止实验并清零流量。
func RollbackExperimentConfig(ctx context.Context, cfg *config.Config, experimentID, reason string) (experimentConfigRecord, error) {
	experimentStateMu.Lock()
	defer experimentStateMu.Unlock()

	record, ok := experiments[strings.TrimSpace(experimentID)]
	if !ok {
		return experimentConfigRecord{}, fmt.Errorf("experiment not found: %s", experimentID)
	}
	record.Status = StatusStopped
	record.TrafficRatio = 0
	record.UpdatedAt = time.Now().UTC()
	experiments[record.ExperimentID] = record

	compensationEnqueuer.Enqueue(
		"experiment_rollback",
		record.ExperimentID,
		"",
		firstNonEmpty(strings.TrimSpace(reason), "experiment_stopped"),
		map[string]interface{}{
			"experiment_id":     record.ExperimentID,
			"candidate_version": record.CandidateVersion,
		},
	)
	return cloneRecord(record), nil
}

// Decide 根据请求上下文决策实验分组。
func Decide(cfg *config.Config, userID uint, userRole string, kbIDs []uint64, query, requestID string, topK int) experimentDecision {
	experimentStateMu.RLock()
	defer experimentStateMu.RUnlock()

	scope := requestScope{
		userID:    userID,
		userRole:  userRole,
		kbIDs:     append([]uint64(nil), kbIDs...),
		queryType: classifyQueryType(query),
		requestID: requestID,
		query:     query,
		topK:      topK,
		now:       time.Now().UTC(),
	}

	for _, id := range order {
		record, ok := experiments[id]
		if !ok {
			continue
		}
		decision := decideOne(cfg, record, scope)
		if decision.Matched {
			return decision
		}
	}
	return experimentDecision{Reason: "no_active_experiment"}
}

// BuildSummary 构建实验汇总。
func BuildSummary(logs []RetrieveLogLike) []experimentSummary {
	experimentStateMu.RLock()
	defer experimentStateMu.RUnlock()

	summaries := make([]experimentSummary, 0, len(order))
	for _, id := range order {
		record, ok := experiments[id]
		if !ok {
			continue
		}
		summaries = append(summaries, summarizeRecord(record, logs))
	}
	return summaries
}

// RetrieveLogLike 实验检索日志接口。
type RetrieveLogLike interface {
	GetExperimentID() string
	GetExperimentGroup() string
	GetDurationMS() int64
	GetContextTokens() int
	GetResultStatus() string
}

// decideOne 对单个实验配置执行分组决策。
// 依次校验：特性开关、运行状态、时间窗口、环境匹配、KB 匹配、查询类型匹配，
// 通过后按 shadow/traffic ratio 分配到 baseline/candidate 组。
func decideOne(cfg *config.Config, record experimentConfigRecord, scope requestScope) experimentDecision {
	decision := experimentDecision{
		ExperimentID:      record.ExperimentID,
		ExperimentName:    record.ExperimentName,
		StrategyType:      record.StrategyType,
		BaselineVersion:   record.BaselineVersion,
		CandidateVersion:  record.CandidateVersion,
		TrafficRatio:      record.TrafficRatio,
		TargetKBIDs:       append([]uint64(nil), record.TargetKBIDs...),
		TargetQueryTypes:  append([]string(nil), record.TargetQueryTypes...),
		TargetEnvironment: record.TargetEnvironment,
		ShadowMode:        record.ShadowMode,
	}
	if !cfg.RAG.FeatureFlags.EnableExperimentPlatform {
		decision.Reason = "experiment_platform_disabled"
		return decision
	}
	if record.Status != StatusRunning {
		decision.Reason = "experiment_not_running"
		return decision
	}
	if !record.StartTime.IsZero() && scope.now.Before(record.StartTime) {
		decision.Reason = "before_start_time"
		return decision
	}
	if !record.EndTime.IsZero() && scope.now.After(record.EndTime) {
		decision.Reason = "after_end_time"
		return decision
	}
	if !matchesEnvironment(scope.userRole, record.TargetEnvironment) {
		decision.Reason = "environment_mismatch"
		return decision
	}
	if len(record.TargetKBIDs) > 0 && !matchesAnyKB(scope.kbIDs, record.TargetKBIDs) {
		decision.Reason = "kb_mismatch"
		return decision
	}
	if len(record.TargetQueryTypes) > 0 && !containsFold(record.TargetQueryTypes, scope.queryType) {
		decision.Reason = "query_type_mismatch"
		return decision
	}
	if record.ShadowMode {
		decision.Matched = true
		decision.Group = GroupShadow
		decision.Reason = "shadow_mode"
		decision.Override = buildOverride(record, scope)
		return decision
	}
	if !matchesBucket(scope.userID, scope.requestID, record.TrafficRatio) {
		decision.Matched = true
		decision.Group = GroupBaseline
		decision.Reason = "baseline_bucket"
		return decision
	}
	decision.Matched = true
	decision.Group = GroupCandidate
	decision.Reason = "candidate_bucket"
	decision.Override = buildOverride(record, scope)
	return decision
}

// buildOverride 根据实验策略类型构建参数覆盖。
func buildOverride(record experimentConfigRecord, scope requestScope) experimentOverride {
	override := experimentOverride{
		QueryType: scope.queryType,
	}
	switch record.StrategyType {
	case StrategyTypeCandidateTopK:
		if value, err := parseCandidateTopK(record.CandidateVersion); err == nil {
			override.CandidateTopK = value
		}
	case StrategyTypeRewrite:
		if strings.EqualFold(strings.TrimSpace(record.CandidateVersion), "rewrite_off") {
			override.ForceRewriteOff = true
		}
	}
	return override
}

// summarizeRecord 根据实验配置和检索日志构建实验汇总统计。
func summarizeRecord(record experimentConfigRecord, logs []RetrieveLogLike) experimentSummary {
	summary := experimentSummary{
		ExperimentID:     record.ExperimentID,
		ExperimentName:   record.ExperimentName,
		StrategyType:     record.StrategyType,
		Status:           record.Status,
		ShadowMode:       record.ShadowMode,
		TrafficRatio:     record.TrafficRatio,
		BaselineVersion:  record.BaselineVersion,
		CandidateVersion: record.CandidateVersion,
		StartTime:        record.StartTime,
		EndTime:          record.EndTime,
		Owner:            record.Owner,
		UpdatedAt:        record.UpdatedAt,
	}

	var (
		baselineDuration  int64
		candidateDuration int64
		baselineTokens    int
		candidateTokens   int
		baselineErrors    int
		candidateErrors   int
	)
	for _, logEntry := range logs {
		if logEntry == nil || strings.TrimSpace(logEntry.GetExperimentID()) != record.ExperimentID {
			continue
		}
		switch classifyLogGroup(logEntry.GetExperimentGroup(), record.ShadowMode) {
		case GroupShadow:
			summary.ShadowSampleSize++
		case GroupCandidate:
			summary.CandidateSampleSize++
			candidateDuration += logEntry.GetDurationMS()
			candidateTokens += logEntry.GetContextTokens()
			if !strings.EqualFold(logEntry.GetResultStatus(), "success") {
				candidateErrors++
			}
		default:
			summary.BaselineSampleSize++
			baselineDuration += logEntry.GetDurationMS()
			baselineTokens += logEntry.GetContextTokens()
			if !strings.EqualFold(logEntry.GetResultStatus(), "success") {
				baselineErrors++
			}
		}
	}
	if summary.BaselineSampleSize > 0 && summary.CandidateSampleSize > 0 {
		summary.AvgDurationDeltaMS = avgInt64(candidateDuration, summary.CandidateSampleSize) - avgInt64(baselineDuration, summary.BaselineSampleSize)
		summary.AvgContextTokensDelta = avgInt(candidateTokens, summary.CandidateSampleSize) - avgInt(baselineTokens, summary.BaselineSampleSize)
		summary.ErrorRateDelta = rate(candidateErrors, summary.CandidateSampleSize) - rate(baselineErrors, summary.BaselineSampleSize)
	}
	return summary
}

// classifyLogGroup 根据日志中的实验分组字段判断所属组别。
func classifyLogGroup(experimentGroup string, shadowMode bool) string {
	if strings.TrimSpace(experimentGroup) != "" {
		return strings.TrimSpace(experimentGroup)
	}
	if shadowMode {
		return GroupShadow
	}
	return GroupBaseline
}

// validateRecord 校验实验配置记录的必填字段和取值范围。
func validateRecord(record experimentConfigRecord) error {
	if record.ExperimentName == "" {
		return fmt.Errorf("experiment_name is required")
	}
	if record.StrategyType != StrategyTypeRewrite && record.StrategyType != StrategyTypeCandidateTopK {
		return fmt.Errorf("unsupported strategy_type: %s", record.StrategyType)
	}
	if record.BaselineVersion == "" {
		return fmt.Errorf("baseline_version is required")
	}
	if record.CandidateVersion == "" {
		return fmt.Errorf("candidate_version is required")
	}
	if record.TrafficRatio < 0 || record.TrafficRatio > 100 {
		return fmt.Errorf("traffic_ratio must be between 0 and 100")
	}
	if record.TargetEnvironment != EnvAll && record.TargetEnvironment != EnvInternal && record.TargetEnvironment != EnvExternal {
		return fmt.Errorf("unsupported target_environment: %s", record.TargetEnvironment)
	}
	if record.Status != StatusDraft && record.Status != StatusRunning && record.Status != StatusPaused &&
		record.Status != StatusStopped && record.Status != StatusFinished {
		return fmt.Errorf("unsupported status: %s", record.Status)
	}
	if !record.StartTime.IsZero() && !record.EndTime.IsZero() && record.EndTime.Before(record.StartTime) {
		return fmt.Errorf("end_time cannot be earlier than start_time")
	}
	if record.StrategyType == StrategyTypeCandidateTopK {
		if _, err := parseCandidateTopK(record.CandidateVersion); err != nil {
			return err
		}
	}
	return nil
}

// parseCandidateTopK 解析候选 TopK 版本字符串（如 "topk:8"）。
func parseCandidateTopK(version string) (int, error) {
	value := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(version), "topk:"))
	switch value {
	case "":
		return 0, fmt.Errorf("candidate_version must be like topk:8")
	default:
		var parsed int
		_, err := fmt.Sscanf(value, "%d", &parsed)
		if err != nil || parsed <= 0 {
			return 0, fmt.Errorf("candidate_version must be like topk:8")
		}
		return parsed, nil
	}
}

// classifyQueryType 根据查询内容推断查询类型（reasoning/entity/general/unknown）。
func classifyQueryType(query string) string {
	trimmed := strings.TrimSpace(strings.ToLower(query))
	switch {
	case trimmed == "":
		return "unknown"
	case strings.Contains(trimmed, "how") || strings.Contains(trimmed, "为什么") || strings.Contains(trimmed, "怎么"):
		return "reasoning"
	case strings.Contains(trimmed, "what") || strings.Contains(trimmed, "是什么"):
		return "entity"
	default:
		return "general"
	}
}

// matchesEnvironment 判断用户角色是否匹配目标环境。
func matchesEnvironment(userRole, target string) bool {
	switch normalizeEnvironment(target) {
	case EnvInternal:
		return strings.EqualFold(strings.TrimSpace(userRole), "admin")
	case EnvExternal:
		return !strings.EqualFold(strings.TrimSpace(userRole), "admin")
	default:
		return true
	}
}

// matchesAnyKB 判断请求 KB 列表是否与目标 KB 列表存在交集。
func matchesAnyKB(requestKBs, targetKBs []uint64) bool {
	lookup := make(map[uint64]struct{}, len(targetKBs))
	for _, kbID := range targetKBs {
		lookup[kbID] = struct{}{}
	}
	for _, kbID := range requestKBs {
		if _, ok := lookup[kbID]; ok {
			return true
		}
	}
	return false
}

// matchesBucket 通过 FNV 哈希确定用户请求是否落入指定百分比的流量桶。
func matchesBucket(userID uint, requestID string, percent int) bool {
	if percent <= 0 {
		return false
	}
	if percent >= 100 {
		return true
	}
	key := strings.TrimSpace(requestID)
	if key == "" {
		key = fmt.Sprintf("%d", userID)
	}
	hasher := fnv.New32a()
	_, _ = hasher.Write([]byte(key))
	return int(hasher.Sum32()%100) < percent
}

// containsFold 忽略大小写检查切片中是否包含目标字符串。
func containsFold(items []string, target string) bool {
	for _, item := range items {
		if strings.EqualFold(strings.TrimSpace(item), strings.TrimSpace(target)) {
			return true
		}
	}
	return false
}

// normalizeEnvironment 标准化环境字符串为空值默认为 "all"。
func normalizeEnvironment(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", EnvAll:
		return EnvAll
	case EnvInternal:
		return EnvInternal
	case EnvExternal:
		return EnvExternal
	default:
		return strings.ToLower(strings.TrimSpace(value))
	}
}

// normalizeStrategyType 标准化策略类型字符串为小写。
func normalizeStrategyType(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

// normalizeStatus 标准化实验状态字符串，空值默认为 "draft"。
func normalizeStatus(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", StatusDraft:
		return StatusDraft
	case StatusRunning:
		return StatusRunning
	case StatusPaused:
		return StatusPaused
	case StatusStopped:
		return StatusStopped
	case StatusFinished:
		return StatusFinished
	default:
		return strings.ToLower(strings.TrimSpace(value))
	}
}

// normalizeStrings 去重并排序字符串切片，去除空白项。
func normalizeStrings(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(items))
	result := make([]string, 0, len(items))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, trimmed)
	}
	sort.Strings(result)
	return result
}

// cloneRecord 深拷贝实验配置记录的切片字段，防止外部修改影响内部状态。
func cloneRecord(record experimentConfigRecord) experimentConfigRecord {
	record.TargetKBIDs = append([]uint64(nil), record.TargetKBIDs...)
	record.TargetQueryTypes = append([]string(nil), record.TargetQueryTypes...)
	return record
}

// avgInt64 计算 int64 平均值。
func avgInt64(total int64, count int) float64 {
	if count <= 0 {
		return 0
	}
	return float64(total) / float64(count)
}

// avgInt 计算 int 平均值。
func avgInt(total int, count int) float64 {
	if count <= 0 {
		return 0
	}
	return float64(total) / float64(count)
}

// rate 计算比率（分子/分母），分母为 0 时返回 0。
func rate(numerator, denominator int) float64 {
	if denominator <= 0 {
		return 0
	}
	return float64(numerator) / float64(denominator)
}

// firstNonEmpty 返回参数列表中第一个非空字符串。
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
