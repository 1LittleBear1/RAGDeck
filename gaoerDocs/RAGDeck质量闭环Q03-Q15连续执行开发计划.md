# RAGDeck 质量闭环 Q03-Q15 连续执行开发计划

> 生成时间：2026-07-25  
> 生成者：AI（gen-plan skill）  
> 状态：待管理员评审

## 一、需求概述

在 Q01、Q02 已完成代码与自动化验证的基础上，按阶段 Gate 连续完成 Q03-Q15，最终形成“问题发现、Trace 解释、反馈审核、样本沉淀、离线评测、受控发布、线上观察、回滚与持续治理”的质量闭环。

本计划负责确定执行批次、依赖、跨批契约、测试门槛、上下文切换和协作方式。它不提前规定每个功能的具体实现文件或新增 API；每个批次启动前，由执行者扫描最新代码并生成该批次的精确目标、边界、字段/API 契约和验收清单，经评审后执行。

### 1. 已确认的代码事实

1. Q01、Q02 的代码与自动化验证已完成，但真实数据报告尚待补充，Phase 0 尚未通过。
2. 当前评测运行已有 `run_id`，失败样本已有 `baseline_request_id` 与 `candidate_request_id`。
3. 当前评测请求 ID 的生成仍主要基于 Profile 与 Case，重复 Eval Run 存在关联碰撞风险。
4. 当前仓库未发现完整的 Feedback/Issue 领域聚合，Q05 很可能触发持久化设计。
5. 当前已有评测数据集、运行、报告、Trace、策略版本、实验、发布与回滚基础，可优先复用。

### 2. 总体执行顺序

```text
批次 A：Q03 -> Q04 -> Phase 0 Gate
批次 B：Q05 -> Q06 -> Phase 1 Gate
批次 C：(Q07 || Q08)
批次 D：(Q09 || Q10) -> Q11 -> Phase 2 Gate
批次 E：Q12 -> Q13 -> Phase 3 Gate
批次 F：Q14 -> Q15 -> Phase 4 Gate
```

只有 Q07/Q08、Q09/Q10 适合并行实现。其他任务共享关键标识、状态机或版本语义，保持串行。

### 3. 分批目标、边界与验收

#### 批次 A：可信评测收口（Q03 -> Q04）

目标：不同 Eval Run 的 Trace 可唯一定位；评测报告、失败样本、导出和前端类型使用一致契约。

边界：只处理运行身份、Trace 下钻及报告契约兼容；不扩展反馈、页面体验或发布流程；默认不修改 migrations、不引入新依赖。

验收：

- 重复执行相同 Dataset/Profile/Case 时，不同 Run 的请求身份不碰撞。
- 可通过 `run_id + profile + case_id` 找到唯一 `request_id`，并从报告进入对应 Trace。
- Go DTO、TypeScript 类型、JSON/Markdown 导出和缺失值语义一致。
- Phase 0 自动化测试、稳定 Baseline 与可复现报告证据齐备后，才允许进入批次 B。

#### 批次 B：最小反馈闭环（Q05 -> Q06）

目标：真实负反馈或异常 Trace 进入问题池，经分诊和人工审核后成为可回归样本，并能回写验证结果。

边界：只建立最小人工闭环；不做无人审核自动入集、复杂运营看板或自动策略学习；涉及 migrations 必须先给出方案并单独确认。

验收：

- 走通“反馈 -> 分诊 -> 标注 -> 转样本 -> 复测 -> 关闭”。
- 未审核数据不能进入 Active Dataset。
- Feedback/Issue、原始 Trace、Case、Dataset 和 Run 可双向追踪。
- 状态变更有操作人、原因和时间；跨租户访问被拒绝。

#### 批次 C：创建体验轻量化（Q07 || Q08）

目标：普通用户无需手写内部 JSON，即可完成样本标注和评测任务创建。

边界：Q07 负责 Dataset/Case 业务表单与版本体验；Q08 负责任务、策略预设和 Gate 模板；高级字段保留折叠入口，不删除专业能力。

验收：

- 可以通过业务字段和原文选择生成有效样本。
- 可以通过 Baseline/Candidate 版本或预设创建有效运行。
- 缺失、不适用、执行失败和真实 `0` 保持可区分。
- 两项并行前必须先冻结共享 TypeScript 类型和 API 字段，避免同时修改共享契约。

#### 批次 D：结论、诊断与趋势工作台（Q09 || Q10 -> Q11）

目标：报告先给出发布结论和风险，Trace 解释异常阶段，质量工作台汇总离线趋势、线上信号和问题入口。

边界：Q09 负责报告结论与多原因归因；Q10 负责 Trace 时间线和诊断摘要；Q11 在两者契约稳定后集成，不用假数据宣称线上闭环完成。

验收：

- 报告首屏能回答是否变好、能否发布、哪里退化和下一步查看什么。
- Trace 能展示阶段、耗时、异常原因及原始字段下钻。
- 工作台可按有效维度查看趋势、异常和未闭环问题，并下钻到 Run/Case/Trace。
- 桌面端、窄屏、空状态、错误状态和无权限状态通过前端测试。

#### 批次 E：评测驱动发布与回滚（Q12 -> Q13）

目标：Candidate 只有凭评测证据才能进入影子/灰度/全量；线上异常可以暂停并回滚到明确 Baseline。

边界：先建立发布申请、状态机、版本和审计，再建立观察窗与回滚建议；不做无人审核的自动全量发布或自动回滚。

验收：

- 高风险 Candidate 未通过离线 Gate 时不能全量发布。
- 每次发布可定位 Dataset 版本、Eval Run、Candidate、Baseline 和操作人。
- 灰度期间可对照质量、错误、延迟和反馈信号。
- 完成一次正常放量演练和一次异常暂停/回滚演练，历史记录仍可审计。

#### 批次 F：持续治理与 Judge 校准（Q14 -> Q15）

目标：建立数据集生命周期、定时回归、失败告警和报告，在稳定黄金集基础上灰度引入 LLM Judge。

边界：先完成数据集与回归治理，再实现 Judge 版本、偏差抽检和降级；涉及调度基础设施、migrations、环境变量或新依赖时必须单独确认。

验收：

- 核心数据集有版本、状态、覆盖说明和最近验证时间。
- 定时回归失败不会静默丢失，可告警并重试或转人工。
- Judge 结果绑定 Judge 版本和黄金集版本，版本变化不覆盖历史报告。
- Judge 异常时可降级为确定性指标与人工审核，多租户数据严格隔离。

### 4. 上下文与窗口管理

建议按以下窗口执行：

1. 当前窗口：只生成并评审本计划。
2. 窗口 1：批次 A（Q03-Q04）。
3. 窗口 2：批次 B（Q05-Q06）。
4. 窗口 3：批次 C（Q07-Q08）。
5. 窗口 4：批次 D（Q09-Q11）。
6. 窗口 5：批次 E（Q12-Q13）。
7. 窗口 6：批次 F（Q14-Q15）。

在建议切换窗口前，执行者必须先明确告诉用户，并写入交接记录：已完成目标、契约变化、测试证据、Gate 状态、未完成项、风险和下一批启动条件。若当前上下文仍充足且用户希望继续，可不机械切换。

### 5. 协作代理使用规则

1. 主代理负责契约、共享类型、最终集成、验证和状态更新。
2. Q07/Q08 可分配两个代理并行实现，但必须先冻结共享接口，避免同时编辑同一类型文件。
3. Q09/Q10 可分配两个代理并行实现，Q11 由主代理在汇合后完成。
4. 其他串行批次中，协作代理只承担只读审计、测试矩阵或互不重叠的验证，不并行设计同一状态机。
5. 每个代理都必须遵守同一分层、测试和注释规范；主代理合并前检查冲突和完整回归。

## 二、分层落点

### 涉及文件

以下是已确认的主要代码区域，单批次精确文件清单以启动时扫描结果为准：

- `backend/internal/contexts/evaluation/domain/`：评测实体、指标、Gate、报告及端口契约。
- `backend/internal/contexts/evaluation/application/`：Eval Run、Report、Dataset 等业务编排。
- `backend/internal/contexts/evaluation/infrastructure/`：评测执行、Trace 查找和持久化适配。
- `backend/internal/contexts/evaluation/interfaces/`：评测请求/响应 DTO 与转换。
- `backend/internal/contexts/retrieval/`：检索请求身份、Trace 阶段和诊断数据来源。
- `backend/internal/contexts/governance/`：策略、发布、实验、审计与回滚。
- `backend/api/handler/`：HTTP 参数解析、应用服务调用和响应组装。
- `admin/src/types/`：前后端 API 契约类型。
- `admin/src/services/`：API 调用与服务端状态管理。
- `admin/src/components/admin/`：评测、Trace、质量工作台和策略发布交互。
- `admin/src/__tests__/`：前端行为与契约回归测试。

### 允许依赖

- Domain：仅 Go 标准库及自身包内类型。
- Application：对应 Domain 端口、Repository 抽象、错误封装和必要基础能力。
- Infrastructure/Repository：GORM、Redis、Milvus 等基础设施客户端，通过 Domain 端口向上提供实现。
- Handler：Application/Service、统一 response、中间件及 Hertz HTTP 类型。
- 前端页面/组件：通过 `admin/src/services/` 获取数据，使用 `admin/src/types/` 契约和 Ant Design 5。

### 禁止依赖（引用 `.claude/rules/` 规则）

- Domain 禁止依赖 GORM、Hertz、Repository 实现、Application 或 `api/*`：引用 `.claude/rules/domain.md`。
- Handler 禁止直接依赖 Repository、GORM Model、Milvus 核心或直接读取配置：引用 `.claude/rules/handler.md`。
- Application/Service 禁止依赖 Handler、HTTP response 或 Hertz：引用 `.claude/rules/service.md`。
- Repository 禁止反向依赖 Application/Service、`api/*` 或业务检索逻辑：引用 `.claude/rules/repository.md`。
- 检索核心禁止依赖 `api/*`、上层 Application/Service 或直接操作 MySQL：引用 `.claude/rules/milvus.md`。
- 前端组件禁止直接调用 `fetch/axios`，页面禁止承载复杂业务逻辑，禁止使用 `any`：引用 `.claude/rules/frontend.md`。
- 新代码不得新增到遗留 `internal/ragplatform/`：引用 `.claude/rules/service.md`。

## 三、接口契约

### 请求参数

本总计划只冻结跨批次关联契约；业务 API 的精确请求字段由对应批次计划在实现前确定。

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `run_id` | `string` | 是 | Eval Run 唯一业务标识；不得由 Profile 与 Case 推导 |
| `profile` | `string` | 是 | 本次执行使用的 Profile 身份；必须能区分 Baseline/Candidate 实际配置 |
| `case_id` | `string` | 是 | 数据集内稳定的评测样本标识 |
| `request_id` | `string` | 是 | 单次检索/问答执行唯一标识；跨 Run 不得碰撞 |
| `dataset_id` | `uint64` | 是 | 评测数据集标识 |
| `dataset_version` | `string` | 是 | 生成报告和发布证据所使用的数据集版本 |
| `strategy_version` | `string` | 条件必填 | 涉及 Candidate 评测、灰度或发布时必须提供 |
| `tenant_id` | `uint64` | 条件必填 | 涉及反馈、样本、报告和发布持久化时必须参与权限隔离，不信任客户端越权传值 |

### 响应数据

| 字段 | 类型 | 说明 |
|------|------|------|
| `run_id` | `string` | 当前报告或回归运行身份 |
| `case_id` | `string` | 当前样本身份 |
| `baseline_request_id` | `string?` | Baseline Trace 身份；未执行或不可用时缺失，不返回伪造值 |
| `candidate_request_id` | `string?` | Candidate Trace 身份；未执行或不可用时缺失，不返回伪造值 |
| `dataset_version` | `string` | 报告可复现所依赖的数据集版本 |
| `profile_version` | `string` | 报告可复现所依赖的 Profile/策略定义版本 |
| `status` | `string` | 使用对应领域已评审的状态枚举，禁止用布尔值代替完整状态机 |
| `failure_reasons` | `string[]` | 可保留多个失败原因；空数组与字段缺失语义不得混用 |

### 错误码

现有 HTTP 错误码保持兼容；新增业务错误在单批次计划中映射为项目统一错误响应。

| 错误码 | 含义 | 触发条件 |
|--------|------|---------|
| `400` | 请求或状态转换无效 | 标识缺失、非法枚举、非法状态转换或字段组合冲突 |
| `403` | 无权限 | 跨租户访问、无权审核、发布或回滚 |
| `404` | 资源不存在 | Run、Case、Trace、Dataset、Feedback、策略版本或回滚目标不存在 |
| `409` | 资源状态冲突 | 重复处理、版本冲突、Gate 未通过却申请高风险发布 |
| `422` | 数据不可评测或不可发布 | Ground Truth、必要证据、稳定 Baseline 或回滚目标缺失 |
| `500` | 内部执行失败 | 持久化、检索、报告、调度或外部服务异常 |

## 四、测试要求

### 正常用例

- [ ] 相同 Dataset/Profile/Case 在不同 Run 中生成不同且可下钻的 Trace 身份。
- [ ] Go Report、前端类型、JSON/Markdown 导出保持字段与缺失值语义一致。
- [ ] 一条真实负反馈经审核转为样本、发起回归并关闭问题。
- [ ] 用户无需手写 JSON 即可创建样本和评测运行。
- [ ] 报告、Trace 和工作台能互相下钻并给出一致结论。
- [ ] Candidate 通过 Gate 后完成受控灰度与正常放量演练。
- [ ] 定时回归生成版本化结果，Judge 可在黄金集上完成校准。

### 边界用例

- [ ] 缺失、不适用、执行失败和真实 `0` 被分别展示和计算。
- [ ] 小样本、缺少 Ground Truth 或置信度不足时不输出确定性收益结论。
- [ ] 未审核反馈只能进入 Draft/Staging，不能进入 Active Dataset。
- [ ] 历史 Dataset、指标、策略或 Judge 版本仍能解释历史报告。
- [ ] 空状态、窄屏、无数据、无权限和部分 Trace 不可用时页面有明确提示。
- [ ] 灰度样本量不足时保持观察状态，不自动全量发布。

### 异常用例

- [ ] 重复 Run 不串联 Trace，错误 request_id 不返回其他 Run 数据。
- [ ] 跨租户读取或操作反馈、样本、报告和策略被拒绝并记录审计信息。
- [ ] MySQL、Redis、Milvus、Embedding、Judge 或调度异常时错误可见且不伪造成功。
- [ ] 非法状态转换、重复审核、重复发布和无效回滚目标被拒绝。
- [ ] 灰度质量、错误或延迟异常时可以暂停并回滚到稳定 Baseline。
- [ ] 定时回归失败会告警并进入重试或人工处理，不会静默丢失。

## 五、验收清单

- [ ] 每个批次启动前已基于最新代码生成目标、边界和精确契约。
- [ ] 后端相关包编译与测试通过。
- [ ] 前端类型检查、相关测试和核心页面构建检查通过。
- [ ] 分层依赖符合 `.claude/rules/` 规则。
- [ ] 注释使用中文，技术术语可保留英文。
- [ ] 新增代码已配套测试，已有测试未被删除。
- [ ] 所有 error 已检查且带必要上下文。
- [ ] 每个 Phase Gate 有测试、报告、演练或人工验收证据。
- [ ] 母路线图已更新实际状态、剩余项和下一批启动条件。
- [ ] 切换窗口前已生成交接记录并明确通知用户。

### 风险点

- Q05、Q14 很可能需要新增持久化结构，未经确认不能修改 migrations。
- Q14、Q15 可能涉及调度基础设施、环境变量或新依赖，必须先说明用途与替代方案。
- Q07/Q08、Q09/Q10 虽可并行，但共享 TypeScript 类型或 DTO；未冻结契约会产生冲突。
- 真实数据报告依赖 Embedding、Milvus 等运行环境；自动化通过不能替代真实质量 Gate。
- 当前工作区已有 Q02 相关未提交改动，执行 Q03 前必须识别并保护这些变更。
- 长周期执行可能发生代码基线漂移，每批开始时必须重新扫描，不能机械沿用旧文件清单。

### 回滚方式

- 每个批次独立提交并保留可逆边界；不得将多个 Phase 混入同一不可分割提交。
- 无持久化变更的批次通过回退对应提交恢复，保留兼容字段直到调用方完成迁移。
- 涉及持久化时，单批计划必须补充向前/向后兼容、备份与恢复方案；未评审不得执行 migration。
- 发布与 Judge 能力通过现有或新增的受控开关逐步启用；异常时回到最近稳定 Baseline 或确定性评测路径。
- 回滚代码不得删除历史报告、审计记录或已审核样本。

### 涉及基础设施变更

- [x] 可能涉及 DB 表结构变更（Q05、Q14，需单独确认）
- [x] 可能涉及环境变量变更（Q14、Q15，需单独确认）
- [x] 可能涉及配置项变更（发布 Gate、调度、Judge 灰度）
- [ ] 均不涉及

---

请交管理员评审，通过后才执行。评审通过后，先在新窗口启动批次 A；执行者将先生成 Q03-Q04 的精确开发契约，再开始修改代码。
