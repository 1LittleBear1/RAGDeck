package domain

import (
	"context"
	"errors"

	"interview-agents/internal/model"
)

const (
	ReleaseStatusDraft      = "draft"
	ReleaseStatusInternal   = "internal"
	ReleaseStatusCanary     = "canary"
	ReleaseStatusObserving  = "observing"
	ReleaseStatusFull       = "full"
	ReleaseStatusPaused     = "paused"
	ReleaseStatusRolledBack = "rolled_back"
)

var (
	ErrReleaseNotFound       = errors.New("release request not found")
	ErrReleaseInvalidState   = errors.New("invalid release state transition")
	ErrReleaseGateBlocked    = errors.New("high risk release requires passed offline gate")
	ErrReleaseEvidenceNeeded = errors.New("release evidence is incomplete")
)

// ReleaseWorkflowRepository 定义发布聚合的事务持久化端口。
type ReleaseWorkflowRepository interface {
	Create(context.Context, *model.KBReleaseRequest, *model.KBReleaseOperation) error
	Get(context.Context, uint64, uint64) (*model.KBReleaseRequest, error)
	Transition(context.Context, *model.KBReleaseRequest, *model.KBReleaseOperation, *model.KBReleaseObservation) error
}
