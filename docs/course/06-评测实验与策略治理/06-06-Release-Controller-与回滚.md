# 06-06 Release Controller 与回滚

这一节讲发布控制器。评测和实验告诉我们策略是否值得放量，Release Controller 决定每个真实请求到底走 Phase1 还是 Phase2，以及在异常时如何快速切回稳定路径。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂发布阶段常量与归一化 | `backend/internal/contexts/governance/domain/release_stage.go` |
| 看懂发布阶段决策与回滚编排 | `backend/internal/contexts/governance/application/release_service.go` |
| 看懂运行时覆盖适配与存储 | `backend/internal/contexts/governance/infrastructure/release_override_adapter.go`、`release_store.go` |
| 看懂发布控制测试 | `backend/internal/contexts/governance/application/release_service_test.go` |
| 看懂检索主链路如何使用发布决策 | `backend/api/handler/kb/handler.go` |
| 看懂发布状态和回滚 API | `backend/api/handler/kb/handler.go` |
| 对照回滚演练文档 | `backend/docs/rag/phase0-rollback-playbook.md` |
| 对照上线验收模板 | `backend/docs/rag/kb-l8-phase2-rollout-acceptance-template.md` |

## 2. 先用业务场景讲清楚它为什么存在

Phase2 混合检索通过了离线评测，也在 10% 灰度里表现稳定。团队准备扩大到批量流量。但上线后如果出现 P95 延迟飙升、空结果率升高或错误率上升，系统必须能在不重新发版的情况下回滚。

Release Controller 解决的就是“每个请求走哪条策略路径”和“紧急情况下如何切回 baseline”。

## 3. 先补齐必须懂的基础概念

发布阶段，项目里包括 `phase1`、`internal`、`small_flow`、`batch`、`full`。它们代表从关闭新策略到全量放开的不同阶段。

Phase1，表示基线检索路径。通常是稳定版本，回滚会切回这里。

Phase2，表示高级检索路径，例如混合检索、重排、改写等能力组合。

Allowlist，中文叫白名单。即使还没进入大范围灰度，白名单用户也可以优先走 Phase2。

Runtime Override，中文叫运行时覆盖。它让管理员在不改持久配置的情况下临时切阶段，适合紧急回滚。

## 4. 本项目真实功能链路总览

### 4.1 架构图

```mermaid
flowchart TD
  A["RAG Release Config"] --> B["ReleaseGovernanceService.Decide"]
  C["Runtime Override"] --> B
  D["userID/userRole"] --> B
  B --> E{"UsePhase2?"}
  E -->|是| F["Hybrid / Phase2 检索路径"]
  E -->|否| G["Phase1 检索路径"]
  B --> H["ReleaseStage / Reason 写入日志"]
```

### 4.2 发布阶段流转

```mermaid
stateDiagram-v2
  [*] --> phase1
  phase1 --> internal
  internal --> small_flow
  small_flow --> batch
  batch --> full
  internal --> phase1: rollback
  small_flow --> phase1: rollback
  batch --> phase1: rollback
  full --> phase1: rollback
```

## 5. 本项目核心代码精读

文件：`backend/internal/contexts/governance/application/release_service.go`

```go
// Decide 是发布控制器的核心入口。
// 它在每次检索请求时决定使用 phase1 还是 phase2。
// 如果 Phase2 不可用或运行时覆盖要求回滚，必须优先保护线上稳定性。
func (s *ReleaseGovernanceService) Decide(ctx context.Context, ragCfg config.RAGConfig, phase2Available bool, userID uint, userRole string) ReleaseDecision {
	if !phase2Available {
		return ReleaseDecision{
			Strategy: domain.StrategyPhase1,
			Stage:    domain.StagePhase1,
			Reason:   "phase2_unavailable",
		}
	}

	override := s.GetRuntimeOverride(ctx)
	if override.Active {
		stage := domain.NormalizeStage(override.Stage)
		if stage == domain.StagePhase1 {
			return ReleaseDecision{
				Strategy: domain.StrategyPhase1,
				Stage:    domain.StagePhase1,
				Reason:   firstNonEmpty(strings.TrimSpace(override.Reason), "runtime_override_phase1"),
			}
		}
		return evaluateStage(ragCfg.Release, stage, userID, userRole, firstNonEmpty(strings.TrimSpace(override.Reason), "runtime_override"))
	}
	if !ragCfg.Release.Enabled {
		return ReleaseDecision{
			Strategy:  domain.StrategyPhase2,
			Stage:     domain.StageFull,
			Reason:    "legacy_flags",
			UsePhase2: true,
		}
	}

	return evaluateStage(ragCfg.Release, domain.NormalizeStage(ragCfg.Release.Stage), userID, userRole, "")
}
```

文件：`backend/internal/contexts/governance/application/release_service.go`

```go
// evaluateStage 把发布阶段翻译成单个请求的路由决策。
// 内部角色和白名单可以优先走 Phase2；小流量和批量阶段通过稳定桶控制比例。
// 如果这里使用随机数，每次请求可能走不同策略，日志和用户体验都会变得不可解释。
func evaluateStage(releaseCfg config.RAGReleaseConfig, stage string, userID uint, userRole string, reasonPrefix string) ReleaseDecision {
	if isAllowlisted(userID, releaseCfg.UserAllowlist) {
		return phase2Decision(stage, firstNonEmpty(reasonPrefix, "allowlist"))
	}
	if isInternalRole(userRole, releaseCfg.InternalRoles) {
		return phase2Decision(stage, firstNonEmpty(reasonPrefix, "internal_role"))
	}

	switch stage {
	case domain.StagePhase1:
		return ReleaseDecision{Strategy: domain.StrategyPhase1, Stage: domain.StagePhase1, Reason: firstNonEmpty(reasonPrefix, "release_stage_phase1")}
	case domain.StageSmall:
		if matchesStableBucket(userID, releaseCfg.CanaryPercent) {
			return phase2Decision(stage, firstNonEmpty(reasonPrefix, "canary_bucket"))
		}
		return ReleaseDecision{Strategy: domain.StrategyPhase1, Stage: stage, Reason: firstNonEmpty(reasonPrefix, "outside_canary_bucket")}
	case domain.StageFull:
		return phase2Decision(stage, firstNonEmpty(reasonPrefix, "full_release"))
	default:
		return ReleaseDecision{Strategy: domain.StrategyPhase1, Stage: domain.StagePhase1, Reason: firstNonEmpty(reasonPrefix, "invalid_stage")}
	}
}
```

文件：`backend/internal/contexts/governance/application/release_service.go`

```go
// RollbackPlan 是回滚操作的标准步骤说明。
// 它让运维和研发在紧急情况下按固定清单执行，而不是临时猜哪些开关要关。
// 如果新增高风险策略，也应该把对应关闭动作加入类似回滚清单。
func (s *ReleaseGovernanceService) RollbackPlan() []string {
	return []string{
		"Set runtime release stage to phase1 via /api/admin/kb/release/rollback",
		"Disable RAG_ENABLE_HYBRID_RETRIEVAL in persistent config after emergency rollback",
		"Disable RAG_ENABLE_QUERY_REWRITE and RAG_ENABLE_DYNAMIC_TOPK if online metrics still regress",
		"Disable RAG_ENABLE_ADVANCED_RERANK when rerank latency keeps rising",
		"Confirm retrieve P95, empty-after-filter, and error rate return to Phase 1 baseline",
	}
}
```

## 6. 专业字段和设计细节拆解

| 字段 | 中文解释 | 影响 |
|---|---|---|
| `StagePhase1` | 基线阶段 | 所有流量走 Phase1 |
| `StageInternal` | 内部阶段 | 仅内部角色和白名单走 Phase2 |
| `StageSmall` | 小流量灰度 | 内部全量，外部按 `CanaryPercent` |
| `StageBatch` | 批量灰度 | 外部按 `BatchPercent` |
| `StageFull` | 全量阶段 | 所有可用流量走 Phase2 |
| `UsePhase2` | 是否启用 Phase2 | 检索主链路据此选择检索器 |
| `Reason` | 决策原因 | 写入日志，支撑排障和审计 |
| `RuntimeOverride` | 临时覆盖 | 紧急回滚或临时切阶段 |

## 7. 当时 AI 为什么可能会这样设计

发布控制器没有直接依赖评测模块，而是只做请求级路由决策。这是合理边界：评测和策略中心负责判断“是否应该放量”，Release Controller 负责执行“这个请求是否走新路径”。这样在紧急回滚时，不需要重新计算评测，也不需要重新部署服务。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

```text
请阅读发布控制器实现：
backend/internal/contexts/governance/domain/release_stage.go
backend/internal/contexts/governance/application/release_service.go
backend/internal/contexts/governance/application/release_service_test.go
backend/internal/contexts/governance/infrastructure/release_override_adapter.go
backend/internal/contexts/governance/infrastructure/release_store.go
backend/api/handler/kb/handler.go
backend/docs/rag/phase0-rollback-playbook.md

请输出：
各发布阶段的流量规则；
RuntimeOverride 的优先级；
检索主链路如何读取 UsePhase2；
回滚计划应检查哪些线上指标；
如果新增 shadow 阶段，需要改哪些状态归一化、决策、测试和页面说明。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| Phase2 不可用时强制 Phase1 | 防止空指针或异常路径 |
| RuntimeOverride 优先级最高 | 紧急回滚必须立即生效 |
| 灰度使用稳定桶 | 避免同一用户反复切策略 |
| 决策原因写入日志 | 上线排障必须知道为什么走某路径 |
| 回滚计划包含指标确认 | 切回不是结束，还要确认指标恢复 |
| 测试覆盖 internal/small/batch/full | 发布状态机不能靠人工验证 |

## 10. 常见问题和排障方法

| 症状 | 可能原因 | 检查位置 | 修复结果 |
|---|---|---|---|
| 外部用户仍走 Phase1 | 当前 stage 是 internal 或未命中桶 | `ReleaseGovernanceService.Decide` 的 `Reason` | 调整阶段或灰度比例 |
| 回滚后仍走 Phase2 | RuntimeOverride 未设置到 phase1 | `/release/status`、`GetRuntimeOverride` | 重新调用 rollback |
| 小流量样本不稳定 | 使用了请求随机而非稳定桶 | `matchesStableBucket` | 同一用户稳定落桶 |
| Phase2 不可用时报错 | 未检查 `phase2Available` | `Decide` 调用处 | 不可用时走 Phase1 |
| 指标恢复不明显 | 只回滚发布阶段，开关仍异常 | `RollbackPlan` | 同步关闭高风险 Feature Flag |

## 11. 本节总结和练习

三个要点：

1. Release Controller 是请求级发布路由器。
2. Runtime Override 是紧急回滚的最高优先级入口。
3. 回滚必须配合质量指标确认，不能只看接口返回成功。

练习：

1. 阅读 `controller_test.go`，列出哪些阶段会让普通外部用户走 Phase2。
2. 写一份从 internal 到 full 的发布计划，包含每阶段观察指标。
3. 让 AI 增加一个 `shadow` 阶段，然后你检查状态归一化、路由决策、测试和文档是否完整。
