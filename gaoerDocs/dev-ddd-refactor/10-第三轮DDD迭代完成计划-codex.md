# DDD 第三轮迭代完成计划（Codex）

> 状态：第三轮实施计划（草稿）  
> 基准分支：`dev`  
> 基准文件：`09-DDD第二轮重构集中验收报告-codex.md`、`08-DDD第三轮旧包清理候选清单-codex.md`  
> 适用范围：完成 DDD 最后一轮收口，目标是让系统从“主链路已迁入”进入“旧包可安全删除、边界可硬约束”的状态

## 1. 背景与目标

第二轮已经完成主链路纵切：

- Retrieval 主链路已迁入 `contexts/retrieval/application`。
- Governance 已通过 `application + infrastructure adapter` 收口。
- Docker 核心服务、API smoke、`go build`、`go test` 均已通过。

但第二轮遗留的 DDD 问题仍然明确：

1. 仍有休眠代码和旧包引用未清干净。
2. handler 仍存在对 `phase3/phase3admin/experiment/release/governance` 等旧包的直引。
3. `contexts` 中仍存在 `gorm.io/gorm`、`config.Global` 等疑似 domain 边界问题。
4. 检索链路仍直接依赖 `internal/milvus/retrieval` 的共享类型（如 `SearchMetrics/SearchResult`）。

因此，第三轮目标不是“继续铺新骨架”，而是：

**彻底完成 DDD 迭代，删除旧包可删除部分，收口必须保留部分，并形成 domain purity 硬约束。**

## 2. 第三轮目标

### 2.1 必须达成目标

1. 删除第二轮已确认的休眠代码。
2. 删除仅被休眠代码引用的旧包。
3. 收敛 `phase3/phase3admin/experiment/release/governance` 的 handler 直引。
4. 补齐 application / adapter 接口，使旧包不再是业务主路径。
5. 完成 domain purity 核验，确认 `contexts/*/domain` 不引入基础设施依赖。
6. 最终通过 `go build`、`go test`、Docker 核心服务、API smoke 验收。

### 2.2 进度目标

第二轮完成后进度约为 60%-70%。  
第三轮完成后应达到 **90%-100%**，即：

- 旧包不再承担业务编排中心角色；
- 删除清单基本清零（除 `ragqueue` 等真实基础设施）；
- handler 只做协议适配，不再承载核心业务编排；
- domain 层具备可审计的纯业务语义边界。

## 3. 非目标

第三轮仍然不建议做以下事情：

1. 不修改 HTTP API 契约。
2. 不改数据库表结构 / migration。
3. 不重写检索、评估、治理算法本身。
4. 不删除仍是真实基础设施的包（如 `internal/ragqueue`）。
5. 不做“只删文件、不补接口”的机械清理。
6. 不引入新的外部依赖或基础设施组件。

## 4. 总体策略

第三轮采用“先删休眠 → 再迁常量/接口 → 再收口主链路 → 再删旧包”的策略。

### 推荐顺序

1. **Wave 1：删除休眠代码**
   - 删除 `internal/service/kb/eval_execution.go`
   - 删除 `internal/milvus/evaluation`

2. **Wave 2：迁移 governance action 常量**
   - 把 `internal/rag/governance` 中常量迁入 governance domain
   - 通过 adapter 收口补偿队列
   - 删除 `internal/rag/governance`（在确认无直引后）

3. **Wave 3：迁移 phase3 常量**
   - 把 `internal/rag/phase3` 常量迁入 governance domain
   - 更新 `ragrouter`、handler_strategy_insights 等引用
   - 删除 `internal/rag/phase3`

4. **Wave 4：补齐 phase3admin adapter**
   - 在 StrategyGovernanceService 中补齐 `GetVersion`
   - 消除 handler_strategy_insights 对 phase3admin 的直接依赖
   - 删除 `internal/rag/phase3admin`

5. **Wave 5：收口 experiment / release**
   - 在 retrieval/governance application 包装 `experiment.Decide`
   - 在 retrieval/governance application 包装 `release.Decide`
   - 迁移 release 相关 handler 到 governance application
   - 删除 `internal/rag/experiment`、`internal/rag/release`

6. **Wave 6：提取检索共享类型**
   - 提取 `SearchMetrics`、`SearchResult`、`DebugTrace` 等类型
   - 将 handler 的类型依赖改为通过 application/interfaces
   - 降低对 `internal/milvus/retrieval` 的直接类型依赖

7. **Wave 7：semantic cache 与 handler 最终瘦身**
   - 对 semantic cache 做端口抽象
   - 将 retrieve 链路剩余编排（release/experiment decision、annotation、evidence gate）迁入 application
   - 完成 handler.go 最终瘦身

8. **Wave 8：终验**
   - `go build ./...`
   - `go test ./...`
   - Docker 核心服务启动与健康检查
   - API smoke test（KB/Document/Retrieval/Evaluation/Governance）
   - domain purity 扫描

## 5. 执行清单（按任务粒度）

### 5.1 Wave 1：休眠代码删除
- 确认 `internal/service/kb/eval_execution.go` 无外部调用
- 删除文件
- 确认 `contexts/evaluation/domain` 类型完整
- 删除 `internal/milvus/evaluation`

### 5.2 Wave 2：governance 常量迁移
- 提取 `internal/rag/governance/governance.go` 的 action 常量
- 迁入 `contexts/governance/domain`
- 更新所有 handler 引用
- 补偿队列通过 adapter 收口
- 删除 `internal/rag/governance`

### 5.3 Wave 3：phase3 常量迁移
- 提取 `internal/rag/phase3/contract.go` 常量
- 迁入 `contexts/governance/domain/flag_state.go`
- 更新 ragrouter、handler_strategy_insights 等引用
- 删除 `internal/rag/phase3`

### 5.4 Wave 4：phase3admin 收口
- 在 `StrategyGovernanceService` 补齐 `GetVersion`
- 迁移 `handler_strategy_insights.go` 直接调用
- 删除 `internal/rag/phase3admin`

### 5.5 Wave 5：experiment / release 收口
- 在 retrieval application 包装 `experiment.Decide`
- 在 retrieval/governance application 包装 `release.Decide`
- 迁移 release handler 到 governance application
- 将 semantic cache 依赖通过端口抽象收口
- 删除 `internal/rag/experiment`、`internal/rag/release`

### 5.6 Wave 6：检索共享类型提取
- 新增共享类型包（建议放在 retrieval interfaces 或独立 shared types 包）
- 替换 handler 中对 `internal/milvus/retrieval` 的直接类型引用
- 保留 adapter 对真实检索引擎的调用

### 5.7 Wave 7：handler 最终瘦身
- 将 `handler.go` 中 Retrieve 编排逻辑迁入 application
- semantic cache、annotation、debug trace 依赖通过接口访问
- handler 仅保留 HTTP 协议适配

### 5.8 Wave 8：终验
- 执行 `go build ./...`
- 执行 `go test ./...`
- 执行 Docker 核心服务启动与健康检查
- 执行 API smoke test
- 执行 domain purity 扫描（`rg` / 代码审查）
- 输出第三轮验收报告

## 6. 验收标准（第三轮结束条件）

第三轮完成必须满足以下条件：

1. `go build ./...` 通过
2. `go test ./...` 通过
3. Docker 核心服务 healthy
4. KB / Document / Retrieval / Evaluation / Governance API smoke 通过
5. 第二轮候选清单中的“可删除包”已删除
6. 旧包对 handler 的直引显著收敛
7. `contexts/*/domain` 无明确基础设施依赖
8. 无未解释的 P0/P1 问题

## 7. 风险与控制

| 风险 | 影响 | 控制手段 |
| --- | --- | --- |
| 旧包删除过早导致编译失败 | 高 | 先补接口/adapter，再删包 |
| handler 行为变化导致 API 回归 | 高 | 保留 smoke test 与 baseline diff |
| domain purity 只看注释误判 | 中 | 区分“注释引用”与“真实 import” |
| semantic cache / debug trace 收口过快 | 中 | 先抽象端口，再迁移实现 |
| 多人并行修改 handler.go | 中 | 第三轮仍建议波次串行主干 |

## 8. 推荐交付顺序

1. 先交付 Wave 1（低风险、快速见效）
2. 再交付 Wave 2、3（常量收敛）
3. 再交付 Wave 4、5（高频旧包收口）
4. 再交付 Wave 6、7（类型提取与 handler 最终瘦身）
5. 最后做 Wave 8 集中终验

## 9. 预期结果

第三轮完成后，系统应具备以下状态：

- DDD 迭代基本完成；
- 旧包仅保留真实基础设施；
- handler 不再是业务主编排中心；
- domain 层成为可审计的业务语义中心；
- 第四轮不再需要“主链路迁移”，只做命名统一、文档补全、性能与观测优化等收尾。

