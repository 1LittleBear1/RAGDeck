package infrastructure

import (
	"strings"
	"sync"
	"time"

	"interview-agents/internal/contexts/governance/domain"
)

// releaseRuntimeOverride 发布运行时覆盖内部类型（内存态），由 ReleaseOverrideAdapter 暴露为 domain.ReleaseOverride。
type releaseRuntimeOverride struct {
	Active    bool      `json:"active"`
	Stage     string    `json:"stage"`
	Reason    string    `json:"reason"`
	UpdatedBy uint      `json:"updated_by"`
	UpdatedAt time.Time `json:"updated_at"`
}

// 发布运行时覆盖的可变内存态，进程内全局唯一，行为与历史实现一致。
var (
	runtimeOverrideMu sync.RWMutex
	runtimeOverride   releaseRuntimeOverride
)

// GetRuntimeOverride 获取当前发布运行时覆盖。
func GetRuntimeOverride() releaseRuntimeOverride {
	runtimeOverrideMu.RLock()
	defer runtimeOverrideMu.RUnlock()
	return runtimeOverride
}

// SetRuntimeOverride 设置发布运行时覆盖，stage 经 domain.NormalizeStage 归一化。
func SetRuntimeOverride(stage, reason string, updatedBy uint) releaseRuntimeOverride {
	override := releaseRuntimeOverride{
		Active:    true,
		Stage:     domain.NormalizeStage(stage),
		Reason:    strings.TrimSpace(reason),
		UpdatedBy: updatedBy,
		UpdatedAt: time.Now().UTC(),
	}
	runtimeOverrideMu.Lock()
	runtimeOverride = override
	runtimeOverrideMu.Unlock()
	return override
}

// ClearRuntimeOverride 清除发布运行时覆盖。
func ClearRuntimeOverride() {
	runtimeOverrideMu.Lock()
	runtimeOverride = releaseRuntimeOverride{}
	runtimeOverrideMu.Unlock()
}
