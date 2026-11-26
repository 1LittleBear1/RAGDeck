package domain

import (
	"errors"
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
