package domain

import "errors"

// JobStatus 入库任务状态，与 model.KBIngestJobStatus 保持一致。
type JobStatus string

const (
	JobStatusPending    JobStatus = "pending"
	JobStatusProcessing JobStatus = "processing"
	JobStatusCompleted  JobStatus = "completed"
	JobStatusFailed     JobStatus = "failed"
	JobStatusRetrying   JobStatus = "retrying"
	JobStatusDead       JobStatus = "dead"
	JobStatusCanceled   JobStatus = "canceled"
)

// ErrInvalidJobTransition 非法任务状态转移，与 model.ErrInvalidKBIngestJobTransition 对应。
var ErrInvalidJobTransition = errors.New("invalid kb ingest job status transition")

// jobTransitions 任务状态转移映射，与 model.kbIngestJobTransitions 保持一致。
// 保留 retry/cancel/claim/dead 重试规则。
var jobTransitions = map[JobStatus]map[JobStatus]struct{}{
	JobStatusPending: {
		JobStatusProcessing: {},
		JobStatusFailed:     {},
		JobStatusCanceled:   {},
	},
	JobStatusProcessing: {
		JobStatusCompleted: {},
		JobStatusFailed:    {},
		JobStatusRetrying:  {},
		JobStatusCanceled:  {},
	},
	JobStatusFailed: {
		JobStatusRetrying: {},
		JobStatusDead:     {},
		JobStatusCanceled: {},
	},
	JobStatusRetrying: {
		JobStatusProcessing: {},
		JobStatusFailed:     {},
		JobStatusDead:       {},
		JobStatusCanceled:   {},
	},
	JobStatusDead: {
		JobStatusRetrying: {},
	},
}

// CanTransition 判断任务是否可以从 from 状态转移到 to 状态。
// 保留与 model.canKBIngestJobTransition 完全一致的语义。
func CanTransition(from, to JobStatus) bool {
	targets, ok := jobTransitions[from]
	if !ok {
		return false
	}
	_, ok = targets[to]
	return ok
}

// TransitionSourcesTo 返回可以转移到 to 状态的所有源状态。
// 与 model.transitionSourcesTo 保持一致。
func TransitionSourcesTo(to JobStatus) []JobStatus {
	allowed := make([]JobStatus, 0)
	for from, targets := range jobTransitions {
		if _, ok := targets[to]; ok {
			allowed = append(allowed, from)
		}
	}
	return allowed
}

// IsKnownJobStatus 判断是否为已知任务状态。
// 与 model.isKnownKBIngestJobStatus 保持一致。
func IsKnownJobStatus(status JobStatus) bool {
	switch status {
	case JobStatusPending,
		JobStatusProcessing,
		JobStatusCompleted,
		JobStatusFailed,
		JobStatusRetrying,
		JobStatusDead,
		JobStatusCanceled:
		return true
	default:
		return false
	}
}

// ParseJobStatus 解析任务状态字符串，与 model.ParseKBIngestJobStatus 保持一致。
func ParseJobStatus(raw string) (JobStatus, bool) {
	status := JobStatus(raw)
	return status, IsKnownJobStatus(status)
}

// FilterAllowedFromStatuses 从候选源状态中筛选出能合法转移到 to 的状态。
// 与 model.updateWithCustomFields 中的过滤逻辑保持一致。
// 若没有任何候选状态可转移，返回 ErrInvalidJobTransition。
func FilterAllowedFromStatuses(fromStatuses []JobStatus, to JobStatus) ([]JobStatus, error) {
	if len(fromStatuses) == 0 {
		return nil, ErrInvalidJobTransition
	}
	allowed := make([]JobStatus, 0, len(fromStatuses))
	for _, from := range fromStatuses {
		if !CanTransition(from, to) {
			continue
		}
		allowed = append(allowed, from)
	}
	if len(allowed) == 0 {
		return nil, ErrInvalidJobTransition
	}
	return allowed, nil
}

// RetryAllowedFrom 判断任务是否允许从给定状态手动重试。
// 与 RetryJob handler 中 "manual retry only allowed for failed/dead jobs" 保持一致。
func RetryAllowedFrom(status JobStatus) bool {
	return status == JobStatusFailed || status == JobStatusDead
}

// CancelAllowedFrom 判断任务是否允许从给定状态取消。
// 与 CancelJob handler 中 "job cannot be canceled in current status" 保持一致：
// completed 和 canceled 不允许取消。
func CancelAllowedFrom(status JobStatus) bool {
	return status != JobStatusCompleted && status != JobStatusCanceled
}

// JobActiveStatuses 返回活跃任务状态列表，用于 delete KB 前检查。
// 与 DeleteKnowledgeBase handler 中的 activeStatuses 保持一致。
func JobActiveStatuses() []JobStatus {
	return []JobStatus{
		JobStatusPending,
		JobStatusProcessing,
		JobStatusRetrying,
	}
}

// MarkRetryingFrom 判断 MarkRetrying 允许的源状态。
// 与 model.KBIngestJobDao.MarkRetrying 保持一致：仅 failed/dead 允许手动重试。
func MarkRetryingFrom() []JobStatus {
	return []JobStatus{JobStatusFailed, JobStatusDead}
}

// MarkCanceledFrom 返回 MarkCanceled 的默认允许源状态。
// 与 model.KBIngestJobDao.MarkCanceled 默认 fromStatuses 保持一致。
func MarkCanceledFrom() []JobStatus {
	return []JobStatus{
		JobStatusPending,
		JobStatusRetrying,
		JobStatusProcessing,
		JobStatusFailed,
	}
}
