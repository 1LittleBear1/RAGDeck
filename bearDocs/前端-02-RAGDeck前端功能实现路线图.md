# RAGDeck 前端功能实现路线图（AI Vibe Coding 开发基线）

> 文档类型：前端功能实施总路线 + AI 开发契约 + 阶段验收手册
> 文档状态：管理员评审通过（依据 2026-07-16 用户 `/goal` 执行指令）
> 更新日期：2026-07-16
> 上位文档：`bearDocs/产品-01-RAGDeck产品定位与演进路线图.md`
> 产品方案：`bearDocs/前端-01-RAGDeck前端产品体验改进方案.md`
> 适用对象：AI Coding Agent、前端、后端、产品、QA、项目管理员

---

## 1. 文档定位与使用方式

本文档将《RAGDeck 前端产品体验改进方案》转换为可由 AI 和开发者分批执行的功能实现路线。

它不是视觉灵感清单，而是开发入口闸门，用于冻结：

1. 当前代码与测试 Baseline。
2. 前端分层、允许依赖和禁止依赖。
3. FE0-FE3 每一批的范围与非目标。
4. 新页面、公共组件、服务、类型和路由落点。
5. 前后端接口契约的状态与前置 Gate。
6. AI 每一步允许修改什么、必须验证什么。
7. 阶段验收、降级、回滚和下一阶段交接条件。

### 1.1 执行规则

1. 本文状态变为“管理员评审通过”后，AI 才能按路线实施代码。
2. 一次只执行一个 `L` 路线；不得用一次 Prompt 实现整份路线图。
3. 每条路线开始前，AI 必须重新读取本路线的范围、涉及文件和 Gate。
4. 每条路线结束后，必须提交功能清单、变更文件、测试结果、遗留风险和回滚说明。
5. 当前路线 Gate 未通过，不得开始依赖它的后续路线。
6. 后端没有真实数据时，前端展示空状态或契约缺口；禁止编造成功数据、进度、引用或回答。
7. 发现本文与当前代码不一致时，停止扩展范围，先更新 Baseline 与影响分析。
8. 涉及数据库、migration、环境变量或新依赖时，必须另行评审，不能顺带实施。

### 1.2 统一口径

1. `知识空间`：普通用户模式，包含开始、知识库、知识问答和 Agent 接入。
2. `高级控制台`：现有 RetrievalOps 专业页面集合。
3. `开始页`：任务型用户首页；专业指标 Dashboard 仍属于高级控制台。
4. `知识问答`：服务端生成的、带引用和拒答状态的回答体验。
5. `证据预览`：只展示真实 `/retrieve` 结果，不称为自然语言回答。
6. `冻结契约`：字段、类型、状态、错误和权限行为均已由前后端确认并有示例或契约测试。
7. `Baseline`：当前稳定代码、测试和用户路径快照。
8. `Candidate`：当前路线产生的候选实现。
9. `Gate`：Candidate 必须同时满足的功能、测试、权限、性能和回滚条件。
10. `FE0-FE3`：产品方案中的前端交付批次；本文使用 `L0-L12` 表达实际执行路线。

---

## 2. 当前稳定 Baseline

## 2.1 技术与目录基线

1. Next.js 14 App Router、React 18、TypeScript。
2. Ant Design 5 与 Tailwind；第一轮不替换 UI 技术栈。
3. Axios API Client 已支持 JWT、refresh token、统一错误归一化。
4. TanStack Query、Zustand 已安装，但当前页面使用方式尚未完全按规则收口。
5. Vitest、Testing Library 和 jsdom 已配置。
6. 当前主页面与业务组件主要位于：
   - `admin/src/app/(admin)/**/page.tsx`
   - `admin/src/components/admin/*.tsx`
   - `admin/src/services/`
   - `admin/src/types/`
   - `admin/src/config/api.ts`
   - `admin/src/__tests__/`

## 2.2 已有可复用功能

1. 登录、注册、会话恢复、JWT 刷新和退出。
2. `AdminShell`、侧边栏、Header、面包屑、用户菜单。
3. `KnowledgeBaseProvider` 与当前知识库选择。
4. 知识库创建、列表、详情和删除。
5. 文档上传、列表、删除、任务重试和取消。
6. 检索调优、引用字段展示、`request_id`、Trace 和评测样本保存。
7. API Key 创建、轮换、吊销和列表。
8. 接入文档中的 curl、Python 和 Go 示例。
9. Trace、Evaluation、Strategy、Cost、Audit、Alert、Cache、Vector Ops 等专业页面。
10. `PageHeader`、`ActionEmpty`、`StatusBadge`、`RiskConfirmModal` 等公共组件。

## 2.3 已有自动化测试基线

至少保留并继续通过：

1. `admin/src/__tests__/api-client.test.ts`
2. `admin/src/__tests__/api-errors.test.ts`
3. `admin/src/__tests__/auth-session.test.ts`
4. `admin/src/__tests__/dashboard-page.test.tsx`
5. `admin/src/__tests__/knowledge-base-detail-page.test.tsx`
6. `admin/src/__tests__/retrieval-debug-page.test.tsx`
7. `admin/src/__tests__/retrieval-logs-page.test.tsx`
8. `admin/src/__tests__/strategy-center-page.test.tsx`
9. `admin/src/__tests__/cost-ops-cost-page.test.tsx`
10. `admin/src/__tests__/ui-copy-guard.test.ts`

### Baseline 冻结命令

开始实施前必须记录：

```powershell
Set-Location admin
npm test
npm run build
```

如测试或构建在未改代码前已经失败，必须记录失败用例、错误信息和责任归属；不得把存量失败算作 Candidate 引入，也不得借机删除测试。

## 2.4 当前已知结构问题

1. `AdminShell` 同时承担导航定义、路由选中、权限过滤、租户摘要、模式布局和用户操作，职责过重。
2. 多个 `components/admin/*-page.tsx` 直接调用 `apiClient`，与 `.claude/rules/frontend.md` 中“组件纯展示、API 进入 services”的目标不一致。
3. 服务端状态没有统一收口到 TanStack Query，页面各自维护 loading/error/refetch。
4. 知识空间和高级控制台未分离，普通用户默认承担专业导航复杂度。
5. `/retrieval-lab` 是调试工具，不是普通知识问答。
6. 现有后端只确认了检索证据接口；自然语言答案、SSE、会话、引用预览尚未冻结为可执行契约。

这些问题通过本文渐进收口；不得为了“架构干净”一次性重写所有现有页面。

---

## 3. 分层规则与代码落点

本文引用实际存在的 `AGENTS.md` 与 `.claude/rules/frontend.md`。仓库未发现 `.Codex/rules/`，因此不得引用不存在的规则文件。

## 3.1 页面层：`admin/src/app/`

### 职责

1. 声明路由。
2. 读取 `params` 与 `searchParams`。
3. 组合 Provider、Feature 页面入口。
4. 不承载复杂业务逻辑。

### 允许依赖

1. `admin/src/components/`
2. 必要的 `admin/src/services/` 查询入口。
3. `admin/src/types/`

### 禁止

1. 在 `page.tsx` 编写大段业务状态机。
2. 直接调用 `fetch` 或 `axios`。
3. 复制业务组件代码。

## 3.2 功能组件层：`admin/src/components/`

目标结构：

```text
components/
├─ admin/           # 现有高级控制台组件，渐进保留
├─ workspace/       # 知识空间 Shell、开始页、知识库体验
├─ knowledge/       # 知识问答、引用、原文预览
├─ integrations/    # Agent 接入向导
└─ ui/              # 通用无业务组件
```

### 职责

1. 展示 UI 与处理用户事件。
2. 通过 props 或 feature hook 获取业务数据和动作。
3. 不直接创建 Axios 实例或拼接 API 路径。

### 允许依赖

1. Ant Design 5。
2. Tailwind class。
3. `types`、`services` 暴露的 hook 或 action。
4. 公共 UI 组件。

### 禁止

1. 新组件直接调用 `fetch`、`axios` 或 `apiClient`。
2. 使用 `any`。
3. 在 UI 组件中实现租户、权限、检索或缓存业务规则。
4. 在多个页面复制状态映射和错误映射。

## 3.3 服务层：`admin/src/services/`

目标结构：

```text
services/
├─ api/                 # HTTP client 与错误归一化
├─ auth/                # 会话与权限
├─ workspace/           # 开始页、模式状态
├─ knowledge-bases/     # KB、文档、任务查询与 mutation
├─ knowledge/           # Answer/SSE/Conversation
└─ integrations/        # API Key、权限、连通测试
```

### 职责

1. 封装 API 调用。
2. 定义 TanStack Query key、query 和 mutation hook。
3. 统一缓存失效与后台刷新。
4. 将网络错误转换为前端可消费错误，不生成用户文案。

### 禁止

1. 返回 Ant Design 组件或 ReactNode。
2. 在服务层写路由跳转和页面布局。
3. 吞掉 error 或返回伪成功。

## 3.4 类型层：`admin/src/types/`

### 职责

1. 定义 API 请求、响应和领域视图类型。
2. 对外契约字段使用明确类型。
3. 区分 API 原始状态与 UI 映射状态。

### 禁止

1. 使用 `any`。
2. 用 `Record<string, unknown>` 代替已冻结的核心契约。
3. 在类型文件中执行副作用。

## 3.5 前端领域映射与纯函数

以下逻辑必须成为可单测纯函数，不能散落在 JSX 中：

1. 产品模式与导航过滤。
2. 知识库可用状态映射。
3. 文档生命周期映射。
4. Onboarding 下一步计算。
5. 错误码到错误类别和建议动作的映射。
6. Citation 编号与去重。
7. 接入方式到配置模板的映射。

建议落点：各 feature 的 `*.helpers.ts`，而不是新增一个无限扩张的 `utils.ts`。

---

## 4. 总范围边界

## 4.1 本路线必须完成

1. 知识空间与高级控制台双模式导航。
2. 任务型开始页与 Onboarding 状态。
3. 知识库列表的可用状态与任务型操作。
4. 文档生命周期、上传反馈、失败建议与风险确认。
5. 独立知识问答页面骨架、服务端答案接入、引用和拒答。
6. Agent 接入向导、API Key、知识库授权、配置生成与真实连通测试。
7. 统一页面状态、错误分类、文案和响应式基线。
8. 服务层、类型层和服务端状态边界的渐进收口。
9. 每条路线配套测试、回滚和阶段交接。

## 4.2 本路线明确不做

1. 不重写 Trace、Evaluation、Strategy、Cost、Audit 等专业页面业务能力。
2. 不删除或重命名现有专业路由。
3. 不引入新的 UI 框架、图表库、状态管理库或 CSS-in-JS。
4. 不修改数据库表或 migration。
5. 不在浏览器直接调用第三方 LLM。
6. 不把 `/v1/retrieve` 的 Chunk 列表拼接后冒充自然语言回答。
7. 不在前端实施租户、KB ACL 或 API Key 的最终授权判断；服务端必须再次鉴权。
8. 不在 FE0/FE1 提前实现会话持久化、Agent Workflow、GraphRAG、多模态或商业计费。
9. 不伪造后台没有的处理百分比、预计完成时间、页码、章节和引用。
10. 不顺手修复所有存量前端架构技术债，只重构本路线触达的纵向切片。

## 4.3 基础设施影响

1. 数据库 migration：不涉及。
2. `.env`：默认不涉及；如 SSE endpoint 或部署代理需要新变量，必须另行评审。
3. 新 NPM 依赖：不允许，除非单独说明用途、替代方案、包体影响和安全风险。
4. Docker Compose：默认不涉及。

---

## 5. 总体目标与通过标准（Final Gate）

全部路线完成后必须同时满足：

1. 普通用户默认只看到开始、知识库、知识问答和 Agent 接入四个入口。
2. 所有现有专业页面仍可从高级控制台访问，原有深链不失效。
3. 新用户在真实服务环境中可完成“创建 KB -> 上传 -> 可提问 -> 带引用回答”。
4. 文档处理状态不伪造；失败原因、重试和删除影响可理解。
5. 知识问答严格区分 `grounded / insufficient_evidence / failed`。
6. 每条知识性回答引用可定位到当前用户有权访问的真实证据。
7. 开发者可在一个向导内完成 API Key、KB 授权、配置复制和真实测试。
8. 所有新增组件不直接调用 `apiClient`；API 调用收口在 `services`。
9. 新代码没有 `any`，中文注释符合项目规范。
10. `npm test`、`npm run build` 通过，现有测试不删除。
11. 375px、768px、1440px 核心路径无阻塞性布局问题。
12. 每批都有可执行回滚方式，不影响原有知识库管理和 `/retrieval-lab`。

---

## 6. 实现路线总览（L0-L12）

| 路线 | 对应批次 | 路线主题 | 核心交付 |
| --- | --- | --- | --- |
| L0 | Baseline | 基线冻结与契约盘点 | 测试快照、路由/接口/状态矩阵 |
| L1 | 公共底座 | 分层收口与公共状态 | services、query keys、PageState、错误分类 |
| L2 | FE0 | 导航配置与产品模式 | 知识空间/高级控制台切换 |
| L3 | FE0 | 任务型开始页 | Onboarding、下一步、待处理事项 |
| L4 | FE1 | 知识库列表体验 | 可用状态、筛选、任务型操作 |
| L5 | FE1 | 文档生命周期 | 状态时间线、失败建议、风险确认 |
| L6 | FE1 | 上传闭环 | 格式校验、处理反馈、去提问入口 |
| L7 | FE2 Gate | 知识问答契约冻结 | Answer/SSE/Citation/Refusal 契约 |
| L8 | FE2 | 知识问答页面 | 对话、流式、拒答、错误恢复 |
| L9 | FE2 | 引用与原文 | Citation Drawer、原文权限、Trace 深链 |
| L10 | FE3 Gate | Agent 接入契约冻结 | Key、KB 权限、配置、测试契约 |
| L11 | FE3 | Agent 接入向导 | 四步接入、一次性 Key、真实连通测试 |
| L12 | FE3/收口 | 响应式、引导与总验收 | 视觉验证、E2E、回滚演练、交接 |

推荐顺序：

```text
L0 -> L1 -> L2 -> L3 -> L4 -> L5 -> L6
   -> L7 Gate -> L8 -> L9
   -> L10 Gate -> L11 -> L12
```

允许并行但必须遵守合流条件：

1. L3 可在 L2 导航契约冻结后与 L2 UI 收尾并行。
2. L4、L5、L6 可在知识库服务层和状态映射冻结后分组件并行。
3. L7 的后端契约评审可与 L4-L6 并行，但 L8 不得提前接假接口。
4. L10 的接入契约评审可与 L8-L9 并行，但 L11 必须等待 Gate。

---

## 7. 详细路线拆解

## 7.1 L0 基线冻结与契约盘点

### 目标

在代码变更前记录真实 Baseline，并把“已存在、缺失、候选”三类能力分开，防止 AI 根据方案文档臆造接口。

### 输入

1. 当前 `LittleBear` 分支最新提交。
2. 两份上位产品文档。
3. `AGENTS.md` 与 `.claude/rules/frontend.md`。
4. 当前前端代码、路由、类型、API 配置和测试。

### 功能任务

1. 执行并记录 `npm test` 与 `npm run build`。
2. 输出当前所有 App Router 路由清单，标记普通入口和专业入口。
3. 输出 `AdminShell` 导航、角色过滤和 open/selected key 映射矩阵。
4. 输出知识库、文档、任务、Retrieve、API Key 的真实字段矩阵。
5. 记录以下接口状态：
   - 已存在且可调用。
   - 已存在但字段缺口。
   - 尚不存在，只是候选契约。
6. 冻结不可回退路径：登录、知识库、上传、重试、取消、删除、检索、Trace、API Key。
7. 记录 375px、768px、1440px 的当前关键页面截图或人工验证结果。
8. 创建路线执行记录，填写 Baseline commit、执行日期、执行人和已知失败。

### 允许修改

1. 本路线图的执行记录或独立验收记录。
2. 测试辅助文件仅在 Baseline 无法稳定运行且原因明确时修改。

### 禁止修改

1. 不改产品功能。
2. 不改公开 API。
3. 不删除失败测试。

### 验收

1. Baseline commit 唯一且可追溯。
2. 测试和构建结果有原始输出摘要。
3. 接口状态表明确区分“已有”和“候选”。
4. 不可回退路径已冻结。

### 交接

L1 只基于已确认的路由、类型和服务依赖开始分层收口。

## 7.2 L1 分层收口与公共状态底座

### 目标

为后续页面建立符合前端规则的服务、类型、状态和错误边界，避免新页面继续复制“组件直接请求 API”的存量模式。

### 功能任务

1. 建立 Query Provider；如果当前根布局尚未提供 TanStack Query Client，则在 Admin Provider 层补齐，不在单页重复创建。
2. 新增稳定 Query Key 工厂：
   - `workspaceKeys`
   - `knowledgeBaseKeys`
   - `documentKeys`
   - `ingestJobKeys`
   - 后续预留 `conversationKeys`、`integrationKeys`
3. 在 `services/knowledge-bases/` 封装被 L3-L6 触达的知识库、文档、任务 query/mutation。
4. 保持现有 `apiClient` 作为唯一 Axios 入口，不再创建第二套业务 Client。
5. 新增 UI 视图类型：
   - `PageStatus`
   - `KnowledgeBaseAvailability`
   - `DocumentLifecycleStatus`
   - `ActionableError`
6. 新增纯函数：状态映射、错误分类、下一步行动计算。
7. 新增公共组件：
   - `PageState`
   - `InlineErrorAction`
   - 必要时增强 `ActionEmpty`，但保持兼容。
8. 只迁移 L3-L6 需要的请求逻辑；不批量重写所有专业页面。

### 建议文件

1. `admin/src/app/(admin)/layout.tsx`
2. `admin/src/services/query-client.tsx`
3. `admin/src/services/knowledge-bases/queries.ts`
4. `admin/src/services/knowledge-bases/mutations.ts`
5. `admin/src/services/knowledge-bases/keys.ts`
6. `admin/src/types/workspace.ts`
7. `admin/src/components/ui/page-state.tsx`
8. `admin/src/components/ui/inline-error-action.tsx`
9. 对应 `*.test.ts(x)`。

### 测试要求

1. Query Key 对不同 `kb_id/page/filter` 不冲突。
2. Mutation 成功后只失效相关 KB、文档或任务缓存。
3. 401 仍复用现有 refresh/redirect 行为。
4. 错误分类覆盖 400、401、403、404、409、422、429、500、timeout/network。
5. `PageState` 覆盖 initial/loading/empty/partial/error/forbidden。

### 验收

1. 新增组件不直接调用 `apiClient`。
2. 被迁移的服务端状态使用 TanStack Query。
3. 不影响现有鉴权刷新测试。
4. `npm test` 与 `npm run build` 通过。

### 回滚

按 feature 逐页保留原加载函数，Candidate 失败时恢复原组件数据入口；公共 Query Provider 可以保留但不得造成重复请求。

## 7.3 L2 导航配置与产品模式

### 目标

将 `AdminShell` 中的混合导航拆成配置和模式，让普通用户默认只看到四个入口，同时保持全部专业路由可访问。

### 功能任务

1. 从 `admin-shell.tsx` 提取：
   - 导航项配置。
   - `getSelectedNavKey`。
   - `getOpenKeys`。
   - 角色过滤。
2. 定义 `ProductMode = 'workspace' | 'advanced'`。
3. 知识空间导航固定为：
   - `/dashboard`，标签“开始”。
   - `/knowledge-bases`，标签“知识库”。
   - `/chat`，标签“知识问答”。
   - `/integrations`，标签“Agent 接入”。
4. 高级控制台包含现有专业导航；不修改原路由。
5. 顶部加入模式切换，模式保存在本地非敏感偏好中。
6. 深链进入专业路由时自动显示高级控制台，不能把当前页面隐藏在错误模式。
7. 当前知识库在模式切换后保持。
8. 对尚未实现的 `/chat`、`/integrations`，在对应路线合入前不放可点击死链；可先展示带“建设中”说明的受控入口，或与页面骨架同批合入。

### 建议文件

1. `admin/src/config/navigation.tsx`
2. `admin/src/services/workspace/mode-store.ts`
3. `admin/src/components/workspace/product-mode-switcher.tsx`
4. `admin/src/components/admin/admin-shell.tsx`
5. `admin/src/__tests__/admin-shell-navigation.test.tsx`

### 测试要求

1. 首次进入默认 workspace。
2. workspace 只显示四项。
3. advanced 显示现有专业导航。
4. 无权限入口被过滤。
5. 刷新保持模式。
6. 专业深链自动进入 advanced。
7. 语义缓存/Embedding 缓存分组仍正确选中和展开。

### Gate

1. 原有专业路由零删除。
2. 原有选中态、展开态和权限行为不回退。
3. 新用户默认导航复杂度收敛。
4. 可通过配置回退到原单模式导航。

## 7.4 L3 任务型开始页

### 目标

将普通模式首页从“看指标”转为“完成下一步”，同时保留高级控制台的专业监控入口。

### 状态决策契约

按优先级计算唯一主要行动：

```text
没有知识库 -> 创建知识库
有知识库但无文档 -> 上传资料
存在失败/Dead 任务 -> 处理失败任务
存在进行中任务 -> 查看处理状态
存在可用文档 -> 开始提问
问答可用且没有 Agent Key -> 接入 Agent
其他 -> 继续最近知识库
```

不得用前端猜测不存在的最近问答。

### 功能任务

1. 将现有 Dashboard 专业指标抽成可保留组件或高级页，不删除。
2. 开始页展示：
   - Onboarding 四步。
   - 唯一主要行动。
   - 最近更新知识库（仅用真实已有字段）。
   - 失败/进行中任务的待处理项。
3. 若“最近问答”没有真实接口，则不展示该区域或展示明确未启用状态。
4. 空账号不展示全 0 指标，展示创建知识库引导。
5. 待处理项深链到 `/knowledge-bases/[kbId]` 对应任务区域。
6. 复用 L1 Query 和 PageState。

### 建议文件

1. `admin/src/components/workspace/home-page.tsx`
2. `admin/src/components/workspace/onboarding-steps.tsx`
3. `admin/src/components/workspace/next-action-card.tsx`
4. `admin/src/components/workspace/home.helpers.ts`
5. `admin/src/app/(admin)/dashboard/page.tsx`
6. `admin/src/__tests__/home-page.test.tsx`

### 测试要求

1. 无 KB -> 创建知识库。
2. 空 KB -> 上传资料。
3. 失败任务优先于开始提问。
4. 进行中任务展示状态但不伪造百分比。
5. 可用文档 -> 开始提问。
6. 多状态同时存在时只出现一个主要 CTA。
7. 接口部分失败时保留可用区域并显示 partial 状态。

### Gate

1. 从登录到创建 KB 不超过两次主要点击。
2. 每种状态有清晰下一步。
3. 无假数据、假趋势和假最近问答。
4. 原 Dashboard 专业能力有可访问承接位。

## 7.5 L4 知识库列表体验

### 目标

让用户在列表层判断知识库是否可用、是否处理中、是否需要处理，并通过主要行动继续任务。

### 功能任务

1. 冻结 `KnowledgeBaseAvailability` 计算规则：
   - `empty`
   - `processing`
   - `ready`
   - `needs_attention`
2. 优先使用服务端聚合字段；没有时只能基于已冻结的文档/任务事实计算。
3. 展示名称、说明、状态、文档摘要和更新时间。
4. 支持名称搜索、状态筛选和最近更新排序。
5. 状态对应主要操作：上传资料、查看进度、处理失败、去提问。
6. `/chat` 未达到 L8 Gate 前，“去提问”不得链接到不可用页面；可以链接到证据预览或受控提示。
7. 保持创建、进入详情和删除原功能。

### 建议文件

1. `admin/src/components/workspace/knowledge-base-list-page.tsx`
2. `admin/src/components/workspace/knowledge-base-card.tsx`
3. `admin/src/components/workspace/knowledge-base.helpers.ts`
4. `admin/src/app/(admin)/knowledge-bases/page.tsx`
5. `admin/src/__tests__/knowledge-bases-page.test.tsx`

### 测试要求

1. 四种 availability 映射。
2. 搜索大小写与空白处理。
3. 状态筛选和更新时间排序。
4. 状态 CTA 正确。
5. 空列表展示创建路径。
6. 后端字段缺失时不显示虚假统计。

### Gate

1. 用户不进详情即可判断主要状态。
2. 原创建、删除和详情跳转不回退。
3. 所有状态来自真实数据。

## 7.6 L5 文档生命周期与任务反馈

### 目标

将文档与任务的工程状态翻译成“资料什么时候可以提问、失败后怎么做”。

### 状态映射契约

第一版只映射后端真实状态：

| 后端事实 | 用户状态 | 允许动作 |
| --- | --- | --- |
| 文档/任务 pending | 等待处理 | 查看、取消（支持时） |
| processing/retrying | 正在处理 | 查看状态 |
| completed 且 chunk_count > 0 | 可以提问 | 去提问、查看资料、删除 |
| failed/dead | 处理失败 | 查看原因、重试、重新上传 |
| canceled | 已取消 | 重新上传或重试（按接口能力） |

如果后端没有 `stage/progress`，前端只显示“正在处理”，不得展示“解析 30%”“Embedding 68%”。

### 功能任务

1. 新增 `DocumentLifecycle` 与状态纯函数。
2. 知识库详情页将文档、任务和设置的层级收敛为用户任务。
3. 点击状态打开 Drawer：
   - 当前用户状态。
   - 原始后端状态。
   - 时间字段。
   - 可读失败分类。
   - 建议动作。
4. 错误码映射和原始诊断分层展示；默认不展示堆栈。
5. 删除文档提示“删除后不再参与后续问答”。
6. 重试、取消、删除继续使用统一风险确认。
7. 后台轮询由 TanStack Query `refetchInterval` 根据进行中任务决定，终态自动停止。

### 建议文件

1. `admin/src/components/workspace/document-lifecycle.tsx`
2. `admin/src/components/workspace/document-status-drawer.tsx`
3. `admin/src/components/workspace/document-lifecycle.helpers.ts`
4. `admin/src/components/admin/knowledge-base-detail-page.tsx` 或渐进拆出的 workspace 版本。
5. `admin/src/__tests__/document-lifecycle.test.tsx`
6. 扩展 `knowledge-base-detail-page.test.tsx`。

### 测试要求

1. 所有后端状态均有唯一映射。
2. 缺 stage/progress 不显示百分比。
3. 失败错误映射和 fallback。
4. 终态停止轮询。
5. unmount 后无重复刷新。
6. 删除/取消/重试确认与 mutation 结果。

### Gate

1. 用户能判断文档是否可提问。
2. 失败状态包含可执行动作。
3. 无敏感堆栈泄露。
4. 原上传、删除、重试、取消行为不回退。

## 7.7 L6 上传闭环

### 目标

把“文件请求成功”与“知识可用”清楚分开，形成上传、处理、可提问的连续体验。

### 功能任务

1. 复用后端真实支持格式生成上传提示；格式来源必须有唯一维护点。
2. 上传前校验：文件是否选择、扩展名、服务端已知大小限制（有契约时）。
3. 展示待上传列表和单文件校验结果。
4. 上传成功后刷新文档与任务 Query，自动进入处理视图。
5. 多文件能力只有在后端支持时启用；否则保持单文件，不做前端伪批量。
6. 单个失败不覆盖其他真实结果（仅在后端支持批量时）。
7. 文档完成后显示“去提问”；L8 未上线前指向检索证据预览并明确其性质。
8. 上传错误映射为文件问题、认证、权限、配额、解析服务或未知错误。

### 建议文件

1. `admin/src/components/workspace/upload-document-wizard.tsx`
2. `admin/src/components/workspace/upload.helpers.ts`
3. `admin/src/services/knowledge-bases/mutations.ts`
4. `admin/src/__tests__/upload-document-wizard.test.tsx`

### 测试要求

1. 所有真实支持格式可选择。
2. 不支持格式提交前阻止。
3. 上传成功后进入处理状态，而非显示“已可提问”。
4. API 失败保留待上传信息，允许重试。
5. 敏感文件内容不出现在日志和错误文案。

### Gate

1. 上传与入库语义不混淆。
2. 用户可以从上传连续走到处理状态。
3. 原上传 API 和 FormData 行为不回退。

## 7.8 L7 知识问答契约冻结（阻塞 Gate）

### 目标

在实现 `/chat` 前冻结服务端 Answer、SSE、Citation、Refusal、权限和错误契约。此路线可以只产出契约与测试样例，不要求同一 PR 实现后端。

### 本路线必须冻结

1. Endpoint 与认证方式。
2. 请求字段和类型。
3. SSE 事件顺序、数据结构、终止和错误行为。
4. `answer_status` 枚举。
5. Citation 最小字段和缺失字段处理。
6. Conversation 是否持久化；第一版允许无持久化，但必须明确。
7. 知识库授权在服务端的强制行为。
8. Evidence insufficient 与 system failed 的区别。
9. Trace `request_id` 的贯穿方式。
10. 中断、重连、重复提交和幂等语义。

### 建议第一版请求

```json
{
  "conversation_id": "conv_123",
  "query": "Go 的 GMP 调度模型是什么？",
  "kb_ids": [1]
}
```

字段约束：

| 字段 | 类型 | 必填 | 约束 |
| --- | --- | --- | --- |
| `conversation_id` | `string` | 否 | 无会话持久化时省略；不得伪造已保存 |
| `query` | `string` | 是 | trim 后非空；最大长度由后端冻结 |
| `kb_ids` | `number[]` | 是 | 至少一个，服务端按当前身份重新授权 |

### 建议 SSE 事件

| 事件 | 数据 | 说明 |
| --- | --- | --- |
| `answer.started` | `message_id/request_id` | 请求被接受 |
| `answer.delta` | `text` | 流式正文增量 |
| `answer.citations` | `Citation[]` | 可在正文后或过程中发送，顺序需冻结 |
| `answer.completed` | `answer_status/request_id` | `grounded` 或 `insufficient_evidence` |
| `answer.error` | `error_code/message/request_id?` | 系统失败，不得作为助手正文 |

### Citation 最小字段

```text
kb_id: number
document_id: number
chunk_id: string
chunk_index: number
file_name: string
content: string
page_number?: number
section_title?: string
source_url?: string
```

### 错误类别

```text
invalid_request
unauthorized
forbidden
knowledge_base_not_found
quota_exceeded
rate_limited
timeout
generation_failed
retrieval_failed
service_unavailable
```

### 验收

1. 前后端对字段、事件、错误和权限行为无“待定”。
2. 有 grounded、insufficient evidence、forbidden、timeout、mid-stream error 五组示例。
3. 契约明确浏览器不持有第三方 LLM Key。
4. 后端未实现前，L8 只能做静态 UI 与证据预览，不得标记为完成。

## 7.9 L8 知识问答页面与流式状态机

### 前置条件

L7 契约已评审通过，且后端提供可调用环境或稳定 contract mock。最终 Gate 必须用真实后端验证。

### 目标

实现与检索调优分离的普通知识问答入口，严格区分回答、拒答和系统错误。

### 状态机

```text
idle -> submitting -> streaming -> grounded
                           ├-> insufficient_evidence
                           ├-> failed
                           └-> stopped
```

### 功能任务

1. 新增 `/chat` 路由，页面层只传递 `searchParams.kb_id`。
2. 新增 `types/chat.ts`，完整定义请求、SSE 事件、Message、Citation、状态。
3. 新增 `services/knowledge/answer-stream.ts`；封装 SSE/stream 解析、AbortController 和错误转换。
4. 新增 feature hook 管理状态机，不将流式逻辑写入展示组件。
5. 页面支持：
   - KB 选择。
   - 用户消息。
   - 助手增量消息。
   - 停止生成。
   - 新建对话。
   - 基于同一问题重新生成。
6. grounded：正文与引用入口可见。
7. insufficient_evidence：显示拒答卡片和建议动作，不保留半段伪回答。
8. failed：显示错误行动，不把 error message 放入助手气泡。
9. 防止重复提交；切换 KB 时明确是否开启新对话。
10. 如第一版无会话持久化，刷新后明确说明历史仅在当前页面会话存在，不能伪装已保存。

### 建议文件

1. `admin/src/app/(admin)/chat/page.tsx`
2. `admin/src/types/chat.ts`
3. `admin/src/services/knowledge/answer-stream.ts`
4. `admin/src/services/knowledge/use-answer-stream.ts`
5. `admin/src/components/knowledge/chat-page.tsx`
6. `admin/src/components/knowledge/chat-message.tsx`
7. `admin/src/components/knowledge/refusal-card.tsx`
8. `admin/src/__tests__/chat-page.test.tsx`
9. `admin/src/__tests__/answer-stream.test.ts`

### 测试要求

1. grounded 事件序列。
2. insufficient evidence 不显示模型残留正文。
3. started 后 mid-stream error。
4. 用户 stop 触发 abort 且状态为 stopped。
5. 重复发送被阻止。
6. 401 refresh 或重登录路径。
7. 403 KB 不可访问。
8. timeout 与 retry。
9. 长回答和多 citation 渲染。

### Gate

1. 回答、拒答、错误三态视觉和数据严格分离。
2. 不在前端调用 LLM。
3. 不将检索 Chunk 拼接成回答。
4. 真后端环境完成有证据与无证据问法验证。
5. `/retrieval-lab` 不受影响。

### 回滚

隐藏 `/chat` 导航并保留 `/retrieval-lab` 作为证据验证入口；不删除 Chat 代码和测试，待契约修复后重新启用。

## 7.10 L9 引用、原文预览与 Trace 深链

### 目标

让用户能够从回答结论回到真实证据，同时保证原文请求再次鉴权。

### 功能任务

1. 新增 Citation 编号和去重纯函数，顺序与回答引用一致。
2. 新增 `CitationDrawer`：文件名、章节/页码（存在时）、Chunk、KB。
3. 点击正文 `[n]` 高亮并定位来源。
4. 缺 `page_number/section_title` 时不显示虚构占位。
5. 原文预览必须通过服务端授权接口；第一版未提供时只展示当前回答已返回的 Citation content。
6. 区分“证据片段”和“原文预览”；无原文接口时不能把 Chunk 称为完整原文。
7. “查看检索过程”带 `request_id` 跳转 `/retrieval-lab/debug` 或 Trace 路由。
8. 移动端 Citation Drawer 从右侧改为底部/全屏抽屉。

### 接口 Gate

若新增原文接口，至少冻结：

```text
GET /api/admin/kb/documents/{document_id}/preview?chunk_id=...
```

响应与错误：

```text
document_id: number
file_name: string
content: string
page_number?: number
section_title?: string
401 / 403 / 404 / 410
```

### 测试要求

1. Citation 编号稳定、重复去除。
2. 点击编号定位正确。
3. 缺页码/章节不伪造。
4. 403 不展示已有缓存原文。
5. request_id 深链正确编码。
6. 多引用和长内容无布局阻塞。

### Gate

1. 所有回答引用与 Citation 数据一一对应。
2. 原文预览无法绕过权限。
3. 用户可以从回答进入专业调试链路。

## 7.11 L10 Agent 接入契约冻结（阻塞 Gate）

### 目标

在实现向导前冻结 API Key、KB 授权、配置生成和真实测试行为，避免前端只做“看起来成功”的向导。

### 当前可复用接口

1. `/v1/api-keys` 列表、创建、更新、轮换、删除。
2. `/v1/retrieve` API Key 检索。
3. 现有接入文档示例。

### 必须确认的缺口

1. API Key 创建请求中的 `permissions` 真实类型：当前页面示例与后端模型必须一致。
2. API Key 如何绑定 `kb_ids`，更新和轮换后权限是否保持。
3. 在线测试使用哪个服务端入口，不能把 API Key 暴露给不可信第三方。
4. MCP HTTP endpoint、transport 和客户端配置字段。
5. 配置示例中 Base URL 的外部地址来源。
6. 测试返回的认证、权限、可访问 KB、`request_id` 与错误码。

### 建议连通测试契约

```json
{
  "api_key_id": 12,
  "kb_ids": [1],
  "query": "连接测试"
}
```

响应：

```json
{
  "success": true,
  "request_id": "req_xxx",
  "auth_status": "valid",
  "permission_status": "allowed",
  "accessible_kb_ids": [1],
  "latency_ms": 120,
  "error_code": "",
  "error_message": ""
}
```

### 安全要求

1. 完整 Key 仅创建或轮换成功时显示一次。
2. 前端不得把完整 Key 写入 localStorage、URL、日志、埋点或错误报告。
3. 配置复制由用户主动触发。
4. 在线测试应优先由服务端按 `api_key_id` 代理测试；若必须使用明文 Key，只允许在创建后当前内存会话内使用并立即清除。
5. 列表接口只返回 prefix。

### 验收

1. 字段、权限、一次性 Key 和测试安全行为全部冻结。
2. MCP、HTTP、Go、Python 至少各有一组经实际验证的示例。
3. 无效、过期、吊销、越权、配额和超时示例齐全。
4. 未通过 Gate 不开始 L11 真实向导。

## 7.12 L11 Agent 接入四步向导

### 前置条件

L10 已评审通过，后端接口可用。

### 目标

在一个页面内完成选择方式、选择 KB、创建 Key、复制配置和真实测试。

### 功能任务

1. 新增 `/integrations` 路由。
2. 定义步骤状态：
   - 选择接入方式。
   - 选择知识库。
   - 创建/选择 API Key。
   - 复制配置并测试。
3. 接入方式第一版：MCP、HTTP API、Go、Python；只展示已验证示例。
4. Key 创建后显示一次性安全提示和复制确认。
5. 生成配置的纯函数只消费明确输入，不包含隐藏密钥来源。
6. 在线测试显示：成功、认证失败、权限失败、配额、超时和服务错误。
7. 成功显示 `request_id` 和允许的 KB；支持跳到 Trace。
8. 保留原 `/api-keys` 和 `/docs/integration` 专业页面作为高级管理/完整参考。

### 建议文件

1. `admin/src/app/(admin)/integrations/page.tsx`
2. `admin/src/types/integration.ts`
3. `admin/src/services/integrations/keys.ts`
4. `admin/src/services/integrations/queries.ts`
5. `admin/src/services/integrations/mutations.ts`
6. `admin/src/components/integrations/integration-wizard.tsx`
7. `admin/src/components/integrations/config-preview.tsx`
8. `admin/src/components/integrations/connection-result.tsx`
9. `admin/src/components/integrations/integration.helpers.ts`
10. 对应测试。

### 测试要求

1. 未选方式不能下一步。
2. 未选 KB 不能创建授权 Key。
3. Key 明文只显示一次且不持久化。
4. 复制不同方式生成正确配置。
5. success/invalid/revoked/expired/forbidden/quota/timeout 状态。
6. 返回上一步不会意外创建第二把 Key。
7. 刷新后不恢复明文 Key。
8. Trace 深链正确。

### Gate

1. 至少一个真实 Agent 依据页面独立接入成功。
2. 安全检查确认浏览器没有持久化完整 Key。
3. 示例与真实 API/MCP 契约一致。
4. 原 API Key 管理页面不回退。

### 回滚

隐藏 `/integrations` 导航，回到 `/api-keys` + `/docs/integration` 原流程。

## 7.13 L12 响应式、新手引导与全量收口

### 目标

完成跨页面一致性、响应式、无障碍、真实 E2E、指标快照和回滚演练。

### 功能任务

1. 375px：侧边栏 Drawer、Chat Citation 底部/全屏 Drawer、知识库卡片布局。
2. 768px：双栏到单栏的合理折叠。
3. 1440px：主内容最大宽度、表格和 Citation 侧栏。
4. 键盘操作：导航、表单、Modal、Drawer、Chat 输入和引用。
5. 状态不只依赖颜色，补充文字和图标。
6. 新手引导可跳过、可重新打开，不阻断专业用户。
7. 更新登录页品牌表达和文案守卫测试。
8. 执行完整 E2E 人工/自动场景。
9. 记录 Candidate 与 Baseline：
   - 首次带引用问答完成时间。
   - 从创建 Key 到首次成功调用时间。
   - 用户可见错误类别覆盖。
   - 前端错误和中断。
10. 演练导航、Chat、Integration 三类回滚。

### 全量测试清单

1. 新用户创建 KB、上传、等待可用、问答、查看引用。
2. 无证据问题明确拒答。
3. 删除文档后不再出现旧证据（服务端联调）。
4. 越权 KB 不可选择且服务端拒绝注入请求。
5. 创建 Key、复制配置、真实 Agent 调用。
6. 吊销 Key 后调用失败。
7. Chat/Integration 深链到 Trace。
8. workspace/advanced 模式切换和刷新。
9. 原 Trace、Evaluation、Strategy、Cost、Audit 页面冒烟。
10. `npm test`、`npm run build`。

### Final Gate

满足第 5 节全部 Final Gate，并完成阶段验收记录。

---

## 8. 推荐执行节奏与合流规则

## 8.1 建议节奏

1. 第一批：`L0-L3`，完成基线、分层、导航和开始页。
2. 第二批：`L4-L6`，完成知识库和入库体验。
3. 契约批：`L7`，前后端共同评审知识问答。
4. 第三批：`L8-L9`，完成问答和引用。
5. 契约批：`L10`，前后端共同评审 Agent 接入。
6. 第四批：`L11-L12`，完成接入向导和产品收口。

## 8.2 PR 合流规则

1. 每条路线至少一个独立 PR；超大路线继续拆分，但不得跨路线混杂。
2. 公共底座 PR 先合，页面 PR 后合。
3. 类型/接口 PR 与 UI PR 分离时，契约 PR 先合。
4. 每个 PR 必须包含：范围说明、截图或交互说明、测试输出、风险和回滚。
5. 不允许为了通过测试删除用例或扩大 mock 到掩盖真实契约。
6. 合入前运行当前路线相关测试和全量 `npm test`；阶段 Gate 运行 `npm run build`。
7. 提交信息使用 Conventional Commits，例如：
   - `refactor(frontend): 收口知识库查询服务`
   - `feat(frontend): 增加知识空间导航模式`
   - `test(frontend): 补充知识问答流式状态测试`

---

## 9. AI Vibe Coding 单路线执行协议

每次让 AI 执行路线时，Prompt 至少包含：

```text
执行文档：bearDocs/前端-02-RAGDeck前端功能实现路线图.md
本次只执行：Lx <路线名称>
Baseline commit：<commit>
允许修改：<文件/目录>
禁止修改：<文件/目录>
必须运行：<测试命令>
完成后输出：变更清单、测试结果、风险、回滚、未完成项
```

AI 开始前必须：

1. 读取 `AGENTS.md`、`.claude/rules/frontend.md` 和本路线。
2. 检查 `git status`，不覆盖用户未提交变更。
3. 核实本路线依赖 Gate 已通过。
4. 列出计划修改文件；超出范围时停止并说明。

AI 实施中必须：

1. 使用 `apply_patch` 修改文件。
2. 新代码同步新增测试。
3. 不用 `any`，不忽略错误。
4. 不引入依赖，不修改 migration，不写 `.env` 密钥。
5. 不删除现有测试和专业页面。
6. 不用 mock 成功掩盖未实现接口。

AI 完成后必须输出：

1. 实际完成项。
2. 实际修改文件。
3. 测试命令与结果。
4. 未完成项与阻断原因。
5. 是否满足本路线 Gate。
6. 回滚步骤。
7. 是否建议进入下一路线。

---

## 10. 测试策略

## 10.1 单元测试

1. 导航和角色过滤。
2. Onboarding 下一步。
3. KB availability。
4. Document lifecycle。
5. 错误分类和建议动作。
6. SSE parser 与 Answer 状态机。
7. Citation 编号与去重。
8. 配置生成与敏感字段处理。

## 10.2 组件测试

1. ProductModeSwitcher。
2. HomePage 五类状态。
3. KnowledgeBaseCard 四类状态。
4. DocumentLifecycle 与 Drawer。
5. UploadDocumentWizard。
6. Chat grounded/refusal/error/stopped。
7. CitationDrawer。
8. IntegrationWizard。
9. PageState。

## 10.3 契约与集成测试

1. JWT refresh 和 401 重放。
2. Query cache 失效。
3. Answer SSE 五组事件样例。
4. Citation 缺失字段降级。
5. API Key 一次性明文。
6. KB 权限与 Agent 连接测试。

## 10.4 回归测试

1. 知识库 CRUD。
2. 上传、删除、重试、取消。
3. `/retrieval-lab`、Trace、Evaluation、Strategy、Cost。
4. API Key 管理。
5. workspace/advanced 路由与深链。

## 10.5 视觉与可访问性验证

1. 375px、768px、1440px。
2. 空、长文本、多引用、长文件名、错误详情。
3. 键盘焦点与 Modal/Drawer 焦点恢复。
4. 状态色和文字双重表达。

---

## 11. 风险与回滚矩阵

| 风险 | 预防 | 降级/回滚 |
| --- | --- | --- |
| 老用户找不到专业功能 | 高级控制台保留原路由 | 配置恢复原单模式导航 |
| Query 重构引入重复请求 | Query Key 与失效测试 | 单页回退原加载入口 |
| 开始页聚合变慢 | 并发、分区渲染、partial state | 回退现有 Dashboard |
| 状态映射错误 | 唯一映射表与契约测试 | 展示原始安全状态，不显示推导状态 |
| Chat 后端未就绪 | L7 阻塞 Gate | 隐藏 Chat，保留 Retrieve Lab |
| SSE 中途失败产生伪回答 | 状态机与 error event | 丢弃未完成回答，展示错误 |
| Citation 越权 | 服务端二次鉴权 | 仅展示已返回证据，不开放预览 |
| Key 泄露 | 一次性显示、不持久化 | 清内存并吊销 Key |
| 接入向导失败 | 保留原 Key 和文档页 | 隐藏 `/integrations` |
| 移动端布局回退 | 三宽度 Gate | 暂时限制专业表格，保留桌面路径 |

---

## 12. 角色分工建议

1. 产品/管理员：评审范围、页面职责、Gate 和非目标。
2. 前端架构：L1、L2、公共组件、Query 与状态边界。
3. 前端业务：L3-L6、L8-L9、L11-L12。
4. 后端/RAG：L7、L10 契约与服务实现，权限和引用事实。
5. QA：Baseline、契约样例、E2E、响应式和回滚演练。
6. 安全评审：原文预览、API Key、KB 授权和浏览器敏感数据。

一个人可以承担多个角色，但 L7 与 L10 不允许仅由前端单方判定通过。

---

## 13. 阶段验收模板

每条路线执行后填写：

1. 路线编号与名称：
2. Baseline commit：
3. Candidate commit：
4. 完成功能：
5. 未完成功能：
6. 修改文件：
7. 新增/更新测试：
8. 测试命令和结果：
9. 用户可见效果：
10. API/字段契约变化：
11. 权限与敏感数据检查：
12. 响应式检查：
13. 回滚方式与演练结果：
14. 遗留风险与 owner：
15. 本路线 Gate 是否通过：是 / 否。
16. 是否允许进入下一路线：是 / 否。

阶段 FE0-FE3 收尾额外填写：

1. 该批次全部路线状态。
2. 全量 `npm test` 结果。
3. `npm run build` 结果。
4. 原有专业页面冒烟结果。
5. Baseline vs Candidate 指标或体验快照。
6. 下一批启动条件。

---

## 14. 下一步交接

本文评审通过后，第一个实施任务不是直接改导航，而是执行 `L0 基线冻结与契约盘点`。

L0 交付后，管理员需要确认：

1. Baseline commit 和存量失败是否准确。
2. 四个普通入口与高级控制台分组是否冻结。
3. 不可回退页面和接口是否完整。
4. FE0 是否可以启动。

确认后，AI 才进入 `L1 分层收口与公共状态底座`。

---

## 15. 维护规则

1. 产品方案变化先更新 `前端-01`，再同步本文执行路线。
2. API 契约变化必须同步类型、服务、契约样例和测试。
3. 每完成一条路线，更新验收记录，不在正文中写模糊“基本完成”。
4. 后续发现新需求时先判断属于当前路线、后续路线还是明确非目标。
5. 路线完成不等于产品完成；必须以用户路径和 Gate 证明结果。
6. FE3 完成后，如继续建设企业前端能力，应另开路线图，不继续无限扩展本文。

---

## 16. 管理员评审清单

- [ ] 同意知识空间/高级控制台双模式。
- [ ] 同意 FE0-FE3 范围与非目标。
- [ ] 同意先完成 L1 分层底座，再开发新页面。
- [ ] 同意 `/retrieval-lab` 与 `/chat` 长期职责分离。
- [ ] 同意 L7 未通过前不实现伪知识问答。
- [ ] 同意 L10 未通过前不实现伪成功接入向导。
- [ ] 同意不新增 NPM 依赖、不改 migration、不把 Key 持久化到浏览器。
- [ ] 同意每条路线独立测试、验收和回滚。
- [ ] 同意文档评审通过后从 L0 开始执行。

> 请交管理员评审；评审通过并将文档状态更新为“管理员评审通过”后，才允许 AI 按本路线实施代码。
