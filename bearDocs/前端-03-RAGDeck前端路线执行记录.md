# RAGDeck 前端路线执行记录

> 执行路线：`bearDocs/前端-02-RAGDeck前端功能实现路线图.md`
> 管理员授权：2026-07-16 用户 `/goal` 指令
> Baseline 分支：`LittleBear`
> Baseline commit：`00b8f1f718cbed870c6d3911c969122a17aca548`
> 执行时区：Asia/Hong_Kong

---

## L0 基线冻结与契约盘点

### 1. 执行结论

- Gate：通过。
- 允许进入：L1 分层收口与公共状态底座。
- 基线代码未修改；两份 `bearDocs/前端-*` 文档是执行前已有的未跟踪文件。
- 视觉基线暂以路由、构建产物和页面结构冻结；最终候选版本统一在 Docker 环境使用内置浏览器完成 375px、768px、1440px 验收。

### 2. Baseline 命令与结果

| 命令 | 结果 | 说明 |
| --- | --- | --- |
| `npm ci` | 失败（环境/锁文件问题） | `package-lock.json` 与 `package.json` 不同步，缺少 `@emnapi/*` 条目；未修改锁文件 |
| `npm install --package-lock=false --no-audit --no-fund` | 通过 | 仅恢复本地 `node_modules`，未修改受版本控制文件 |
| `npm test` | 通过 | 11 个测试文件、48 个测试全部通过，耗时约 22.68 秒 |
| `npm run build` | 通过 | Next.js 14 生产构建、类型检查、30 个静态/动态路由生成全部通过，耗时约 65.3 秒 |

构建存在大量存量 CRLF/Prettier warning；没有编译错误或类型错误。当前依赖安装还提示 Next.js 14.0.4 已有公开安全更新，升级不属于本路线范围。

### 3. 路由与导航基线

App Router 共 29 个业务页面路由：根路由 1 个、认证路由 2 个、Admin 路由 26 个（其中 `/trace-logs`、`/evaluation` 为重定向入口）。

| 类别 | 路由 |
| --- | --- |
| 系统与认证 | `/`、`/login`、`/register` |
| 普通任务入口 | `/dashboard`、`/knowledge-bases`、`/knowledge-bases/[kbId]` |
| 检索与链路 | `/retrieval-lab`、`/retrieval-lab/debug`、`/trace-logs/retrieval`、`/trace-logs/ingest` |
| 接入与密钥 | `/api-keys`、`/docs/integration` |
| 评测与策略 | `/evaluation/datasets`、`/evaluation/runs`、`/evaluation/reports/[runId]`、`/quality-monitor`、`/strategy-center` |
| 运营与治理 | `/tenant/settings`、`/tenant/usage`、`/cost-ops/cost`、`/cost-ops/vector-db`、`/audit`、`/alerts`、`/reports/weekly` |
| 缓存与向量 | `/semantic-cache`、`/embedding-cache`、`/vector-ops` |

当前导航、选中态、展开态和角色过滤集中在 `admin/src/components/admin/admin-shell.tsx`。owner 拥有全部入口；admin/member 无组织设置；viewer 还隐藏 API Key 与组织用量。受限页面本身仍有 Forbidden 防护，导航隐藏不是最终授权判断。

已确认的存量缺陷：`/vector-ops` 路由存在但没有侧栏入口，选中态和面包屑错误回落到 `/dashboard` 与“工作台”。L2 必须用配置和测试修复。

### 4. 不可回退路径

以下能力已冻结，后续路线必须保留：

1. 登录、注册、会话恢复与 `next` 深链。
2. 知识库创建、列表、详情和删除。
3. 文档上传、删除，入库任务重试和取消。
4. `/retrieval-lab` 检索证据、保存评测样本和 `request_id` 深链。
5. 检索 Trace、入库 Trace、评测、策略、成本、审计等专业页面。
6. API Key 创建、更新、轮换、吊销、一次性明文显示。

### 5. 真实接口矩阵

| 领域 | 真实接口 | 当前前端状态 | 结论 |
| --- | --- | --- | --- |
| 知识库 | `POST/GET /api/admin/kb/bases`；`DELETE /api/admin/kb/bases/:kb_id` | `KnowledgeBaseProvider` 直接调用 | 已有可调用；没有单独 detail GET；前端 DTO 缺 `tenant_id/user_id` |
| 文档 | `POST /api/admin/kb/documents/upload`；`GET /api/admin/kb/documents`；`DELETE /api/admin/kb/documents/:document_id` | 详情组件直接调用 | 已有可调用；后端单文件，前端当前伪批量；真实限制为 20MB 和 `pdf/txt/md/markdown/docx/html/htm` |
| 入库任务 | `GET /api/admin/kb/jobs`、`GET /jobs/:job_id`、`POST /jobs/:job_id/retry|cancel` | 详情组件直接调用 | 已有可调用；前端缺重试时间、清洗报告、质量等级等真实字段 |
| 管理检索 | `POST /api/admin/kb/retrieve` | Retrieval Lab 直接调用 | 已有同步 JSON 证据检索；前端类型漏 `evidence_gate_result/citation_check/refusal` |
| 公共检索 | `POST /v1/retrieve` | 仅接入文档使用 | 已有可调用；运行时返回 KB retrieve 响应，声明的 `strategy_version/request_cost` 未实际组装 |
| API Key | `GET/POST /v1/api-keys`；`PUT/DELETE /:id`；`POST /:id/rotate` | API Key 页面直接调用 | CRUD/轮换已存在；列表只返回 prefix，创建/轮换一次返回明文 |

所有成功响应采用 `{code,message,data}`，现有 `apiClient` 负责解包。L1 继续复用这一唯一 HTTP Client，不创建第二套 Client。

### 6. 已有、缺口与候选能力

#### 已存在且可调用

- 知识库、文档、入库任务、管理检索、公共检索。
- API Key CRUD 与轮换。
- MCP Streamable HTTP 服务，默认 `:8898/mcp`，Bearer 透传上游。

#### 已存在但字段或行为有缺口

- KB、文档、任务的前端 DTO 不完整。
- 文档上传前端多文件与后端单文件契约冲突。
- Retrieve 的 evidence/refusal/citation-check 字段未进入前端类型。
- 公共 Retrieve 的声明 DTO 与运行时响应不一致。
- API Key `permissions` 只是字符串数组，检索链路尚未强制 `retrieve` 权限。

#### 尚不存在，仅为候选契约

- `/chat` Answer、SSE、Conversation、`answer_status`。
- Citation 原文预览接口。
- API Key 与 `kb_ids` 的绑定和管理接口。
- 服务端 Agent 连通测试接口。
- 接入向导的外部 Base URL 与配置生成契约。

### 7. L7 与 L10 前置 Gate 状态

| Gate | 当前状态 | 阻塞原因 |
| --- | --- | --- |
| L7 知识问答契约 | 阻塞 | 没有 Answer endpoint、SSE 事件、Conversation/幂等/重连契约；现有接口只有检索证据；Citation 缺原文预览契约 |
| L10 Agent 接入契约 | 阻塞 | Key 无 `kb_ids`，权限未强制；无服务端连通测试；检索日配额未接线；MCP 外部地址与客户端模板未冻结 |

这两个阻塞不影响 L1-L6；进入 L8 或 L11 前必须分别通过契约和真实实现 Gate，禁止用前端假成功绕过。

### 8. 分层与测试风险

1. TanStack Query 已安装但完全未接入，没有 QueryClientProvider、query key 或 mutation。
2. L1-L6 触达的 Dashboard、KB Provider、KB 详情、Retrieval Lab、API Key 页面均存在组件直接调用 `apiClient`。
3. 当前详情页用三秒 `setTimeout` 轮询，并根据错误文本推测处理阶段；后续必须改为真实状态与 Query `refetchInterval`。
4. L3-L6 的列表、生命周期、上传行为测试基本缺失。
5. `admin/src/services/api/errors.ts` 含存量 `any`；新代码不得延续。

### 9. L0 回滚

L0 仅新增执行记录并更新路线图评审状态。回滚时删除本记录、恢复路线图状态即可；不涉及产品代码、数据库、环境变量或公开 API。

---

## L1 分层收口与公共状态底座

### 1. 执行结论

- Gate：通过。
- 允许进入：L2 导航配置与产品模式。
- 未新增依赖、未修改 migration、未改公开 API。
- 新增业务组件没有直接调用 `apiClient`；KB、文档、任务请求已提供服务层入口。

### 2. 完成功能

1. 在 Admin Layout 接入唯一 `QueryClientProvider`，浏览器会话内保持单一 QueryClient。
2. 建立 `workspaceKeys`、`knowledgeBaseKeys`、`documentKeys`、`ingestJobKeys`，并预留 `conversationKeys`、`integrationKeys`。
3. 建立 KB、文档、任务 query/mutation；任务只在 pending/processing/retrying 时轮询，进入终态后停止。
4. Mutation 只失效当前 KB 对应的文档、任务或 KB 缓存。
5. 将 `KnowledgeBaseProvider` 从组件直调 API 迁移为 Query 兼容层，保留当前 KB 的 localStorage 偏好和原 Context API。
6. 新增 `PageState` 与 `InlineErrorAction`，覆盖 initial/loading/empty/partial/error/forbidden；partial 保留可用内容。
7. 新增 KB availability、文档生命周期、错误分类和 Onboarding 下一步纯函数。
8. 错误分类覆盖 400、401、403、404、409、422、429、500、timeout、network，并区分 quota 与 rate limit。

### 3. 修改文件

- `admin/src/app/(admin)/layout.tsx`
- `admin/src/components/admin/knowledge-base-provider.tsx`
- `admin/src/components/ui/page-state.tsx`
- `admin/src/components/ui/inline-error-action.tsx`
- `admin/src/services/query-client.tsx`
- `admin/src/services/knowledge-bases/{index,keys,queries,mutations}.ts`
- `admin/src/services/workspace/workspace.helpers.ts`
- `admin/src/types/workspace.ts`
- `admin/src/__tests__/knowledge-base-provider.test.tsx`
- `admin/src/__tests__/knowledge-base-services.test.tsx`
- `admin/src/__tests__/page-state.test.tsx`
- `admin/src/__tests__/workspace-helpers.test.ts`

### 4. 测试结果

| 命令 | 结果 |
| --- | --- |
| L1 定向测试 | 5 个文件、48 个测试通过 |
| `npm test` | 15 个测试文件、93 个测试全部通过 |
| 新文件定向 ESLint | 0 error；命令通配符同时命中一个存量 CRLF 测试文件，产生 60 个存量 warning |
| `npm run build` | 通过；首次发现并修复 KB Provider 的 `implicit any` 后复验通过 |

401 refresh、API 错误和鉴权会话既有测试继续通过。构建仍有 L0 已记录的存量 CRLF/Prettier warning。

### 5. 风险与回滚

- 风险：现有专业页面尚未迁移 Query，仍是路线图明确保留的渐进技术债。
- 风险：KB Context 为兼容旧页面保留；L3-L6 新页面应优先直接消费 feature query/hook。
- 回滚：从 Admin Layout 移除 Query Provider，并把 `KnowledgeBaseProvider` 恢复为原加载函数；新增服务与公共组件可保留，不影响旧页面。

---

## L2 导航配置与产品模式

### 1. 执行结论

- Gate：通过。
- 允许进入：L3 任务型开始页。
- workspace 默认只显示开始、知识库、知识问答、Agent 接入四项；advanced 保留原专业导航。
- `/chat` 与 `/integrations` 已提供真实 Gate 说明页及可用替代路径，不是 404，也不伪造成功能力。

### 2. 完成功能

1. 从 `AdminShell` 提取导航、角色过滤、选中态、展开态、专业深链和面包屑纯配置。
2. 新增 `ProductMode` Zustand Store；默认 workspace，只在 localStorage 保存非敏感模式偏好。
3. 顶部加入知识空间/高级控制台切换；专业深链强制以 advanced 展示，切回 workspace 返回 `/dashboard`。
4. 当前知识库 Context 位于模式切换外层，切换时不清空当前 KB。
5. 补齐 `/vector-ops` 侧栏入口、选中态和面包屑。
6. 保留语义缓存/Embedding 缓存同组展开和原角色过滤。
7. Chat、Agent 接入受控入口明确标示 L7/L10 Gate 未通过，分别导向 Retrieval Lab、API Key 和接入文档。

### 3. 主要修改文件

- `admin/src/config/navigation.tsx`
- `admin/src/services/workspace/mode-store.ts`
- `admin/src/components/workspace/product-mode-switcher.tsx`
- `admin/src/components/admin/admin-shell.tsx`
- `admin/src/app/(admin)/chat/page.tsx`
- `admin/src/app/(admin)/integrations/page.tsx`
- `admin/src/components/knowledge/chat-contract-pending.tsx`
- `admin/src/components/integrations/integration-contract-pending.tsx`
- `admin/src/__tests__/navigation.test.tsx`
- `admin/src/__tests__/product-mode-switcher.test.tsx`
- `admin/src/__tests__/admin-shell-navigation.test.tsx`
- `admin/src/__tests__/contract-pending-pages.test.tsx`

### 4. 测试结果

| 命令 | 结果 |
| --- | --- |
| L2 定向测试 | 4 个文件、18 个测试通过 |
| L2 新文件 ESLint | 0 error / 0 warning |
| `npm test` | 19 个测试文件、111 个测试全部通过 |
| `npm run build` | 通过；静态路由由 30 个增至 32 个，新增 `/chat`、`/integrations` |

### 5. 风险与回滚

- 风险：桌面 Header 内容较多，移动端 Drawer 与压缩布局在 L12 统一处理。
- 回滚：AdminShell 可切回原单模式导航；新增路由和配置可保留但从菜单隐藏，所有原专业路由仍在。

---

## L3 任务型开始页

### 1. 执行结论

- Gate：通过。
- 允许进入：L4 知识库列表体验。
- workspace 的 `/dashboard` 已变为任务型开始页；advanced 的 `/dashboard` 继续渲染原专业 Dashboard。
- 无假最近问答、假处理百分比或全零指标看板。

### 2. 完成功能

1. 新增四步 Onboarding、唯一主要行动、最近更新 KB 和失败/进行中任务待办。
2. 下一步严格按无 KB、无文档、失败任务、进行中任务、可用文档、Agent 接入、继续 KB 的优先级计算。
3. 开始页读取真实 Dashboard Stats、当前 KB 文档和任务 Query；局部失败保留可用区域并显示 partial。
4. 无 KB 时主 CTA 直接打开创建弹窗，登录后不需要先进入列表页。
5. Chat Gate 未通过时，“开始提问”降级为带 `kb_id` 的 Retrieval Lab“证据预览”，不称为回答。
6. 最近知识库只使用真实 `name/description/updated_at`；任务只展示真实状态，不推算进度。
7. 原 `DashboardPage` 未删除，advanced 模式继续完整承接。

### 3. 主要修改文件

- `admin/src/app/(admin)/dashboard/page.tsx`
- `admin/src/components/workspace/dashboard-mode-page.tsx`
- `admin/src/components/workspace/workspace-home-container.tsx`
- `admin/src/components/workspace/home-page.tsx`
- `admin/src/components/workspace/onboarding-steps.tsx`
- `admin/src/components/workspace/next-action-card.tsx`
- `admin/src/components/workspace/home.helpers.ts`
- `admin/src/services/workspace/queries.ts`
- `admin/src/types/workspace.ts`
- `admin/src/services/knowledge-bases/keys.ts`
- `admin/src/__tests__/dashboard-mode-page.test.tsx`
- `admin/src/__tests__/home-page.test.tsx`
- `admin/src/__tests__/workspace-home-container.test.tsx`
- `admin/src/__tests__/workspace-queries.test.tsx`

### 4. 测试结果

| 命令 | 结果 |
| --- | --- |
| L3 定向测试 | 4 个文件、16 个测试通过 |
| L3 新文件 ESLint | 0 error / 0 warning |
| `npm test` | 23 个测试文件、127 个测试全部通过 |
| `npm run build` | 通过；workspace 与 advanced Dashboard 均完成类型检查 |

测试输出存在 Ant Design 对存量 `CreateKnowledgeBaseModal.destroyOnClose` 的弃用提示，不影响构建；在 L12 依当前锁定版本统一收口。

### 5. 风险与回滚

- 风险：当前问答与 Agent Gate 尚未通过，Onboarding 对应步骤不会伪造完成。
- 风险：开始页当前围绕“当前 KB”读取文档与任务；跨 KB 汇总继续使用服务端 Dashboard Stats。
- 回滚：Dashboard Route 可直接恢复渲染原 `DashboardPage`；workspace 新组件和 Query 不影响专业页。

---

## L4 知识库列表体验

### 1. 执行结论

- Gate：通过。
- 允许进入：L5 文档生命周期与任务反馈。
- workspace 使用新的任务型知识库卡片列表；advanced 继续保留原管理页。

### 2. 完成功能

1. 对每个 KB 独立查询真实文档与入库任务，计算 `empty/processing/ready/needs_attention`。
2. 卡片展示名称、说明、真实文档总数、可确认的进行中/失败任务数和更新时间。
3. 支持名称搜索（trim、忽略大小写）、四状态筛选和最近更新时间排序。
4. 四种状态都有明确主要行动；Chat 未开放时 ready 进入带 `kb_id` 的“查看证据”。
5. 创建、详情、删除与角色权限继续保留；删除提示明确知识库资料不再参与后续检索与问答。
6. 单个 KB 汇总失败时保留其他已加载卡片并显示 partial，不用空值伪造统计。
7. `/vector-ops` 等专业页面和原高级 KB 管理页不受影响。

### 3. 主要修改文件

- `admin/src/app/(admin)/knowledge-bases/page.tsx`
- `admin/src/components/workspace/knowledge-base-list-container.tsx`
- `admin/src/components/workspace/knowledge-base-list-mode-page.tsx`
- `admin/src/components/workspace/knowledge-base-list-page.tsx`
- `admin/src/components/workspace/knowledge-base-card.tsx`
- `admin/src/components/workspace/knowledge-base.helpers.ts`
- `admin/src/services/knowledge-bases/summary-queries.ts`
- `admin/src/services/knowledge-bases/keys.ts`
- `admin/src/services/knowledge-bases/index.ts`
- `admin/src/__tests__/knowledge-bases-page.test.tsx`
- `admin/src/__tests__/knowledge-base-summary-queries.test.tsx`
- `admin/src/__tests__/knowledge-base-list-mode-page.test.tsx`
- `admin/src/__tests__/knowledge-base-list-container.test.tsx`

### 4. 测试结果

| 命令 | 结果 |
| --- | --- |
| L4 定向测试 | 4 个文件、15 个测试通过 |
| L4 新文件 ESLint | 0 error / 0 warning |
| `npm test` | 27 个测试文件、142 个测试全部通过 |
| `npm run build` | 通过 |

### 5. 风险与回滚

- 风险：当前每 KB 最多读取 100 条文档与任务事实；文档总数使用服务端 `total`，任务分类数只展示本次真实返回结果，不生成估算值。
- 风险：单个 KB 汇总失败时该卡片不展示，页面会明确进入 partial，避免错误判定其 availability。
- 回滚：知识库 Route 可恢复渲染原 `KnowledgeBasesPage`；Query 与新卡片不影响 advanced 原流程。

---

## L5 文档生命周期与任务反馈

### 1. 执行结论

- Gate：通过。
- 允许进入：L6 上传闭环。
- workspace 使用任务型知识库详情；advanced 保留原详情和上传入口。

### 2. 完成功能

1. 文档与最新真实任务映射为等待处理、正在处理、可以提问、处理失败、已取消。
2. 缺少 `stage/progress` 时不显示阶段名或百分比。
3. 状态 Drawer 展示用户状态、原始文档/任务状态、真实时间、公开错误标识、失败分类和建议动作。
4. 默认不展示堆栈、存储路径、`last_error_detail` 等内部诊断。
5. 文档缺少 `last_ingest_job_id` 时按 `document_id` 关联最近真实任务。
6. 删除、重试、取消已接入 L1 mutation，并用确认框保护；删除提示明确资料不再参与后续检索与问答。
7. TanStack Query 只在存在进行中任务时轮询，终态自动停止。
8. 返回列表和带 `kb_id` 的证据预览路径保留。

### 3. 主要修改文件

- `admin/src/app/(admin)/knowledge-bases/[kbId]/page.tsx`
- `admin/src/components/workspace/knowledge-base-detail-mode-page.tsx`
- `admin/src/components/workspace/knowledge-base-detail-workspace-container.tsx`
- `admin/src/components/workspace/knowledge-base-detail-workspace-page.tsx`
- `admin/src/components/workspace/document-lifecycle.tsx`
- `admin/src/components/workspace/document-status-drawer.tsx`
- `admin/src/components/workspace/document-lifecycle.helpers.ts`
- `admin/src/__tests__/knowledge-base-detail-mode-page.test.tsx`
- `admin/src/__tests__/knowledge-base-detail-workspace-container.test.tsx`
- `admin/src/__tests__/knowledge-base-detail-workspace-page.test.tsx`
- `admin/src/__tests__/document-lifecycle.test.tsx`

### 4. 测试结果

| 命令 | 结果 |
| --- | --- |
| L5 定向测试 | 4 个文件、26 个测试通过 |
| L5 新文件 ESLint | 0 error / 0 warning |
| `npm test` | 31 个测试文件、168 个测试全部通过 |
| `npm run build` | 通过 |

### 5. 风险与回滚

- 风险：L6 前 workspace 上传按钮临时切换到 advanced 原上传入口；上传向导将在下一路线替换。
- 风险：列表 API 单页读取 100 条事实，轮询与操作均按当前返回的真实任务执行。
- 回滚：详情 Route 可恢复原 `KnowledgeBaseDetailPage`；新生命周期组件和 mutation 不影响 advanced 页面。

---

## L6 上传闭环

### 1. 执行结论

- Gate：通过。
- 允许进入：L7 知识问答契约冻结 Gate。
- workspace 已使用真实单文件上传向导，不再需要切换到 advanced 上传。

### 2. 完成功能

1. 统一维护后端真实格式：PDF、TXT、MD、MARKDOWN、DOCX、HTML、HTM；大小上限 20MB。
2. 后端只接受单个 `FormFile("file")`，因此前端明确 `multiple=false/maxCount=1`，不再伪装批量上传。
3. 选择文件与提交前均校验扩展名、大小和是否已选择。
4. 待上传文件只展示文件名与校验结果，不读取或记录文件内容。
5. 上传 mutation 使用真实 FormData，并在成功后只刷新当前 KB 的文档与任务 Query。
6. 成功文案固定为“已提交处理/文件正在处理”，不称为“已可提问”。
7. API 失败保留当前文件并允许重试；错误区不展示原始异常、堆栈或文件内容。
8. 处理完成前继续由 L5 生命周期展示真实状态；Chat 未开放时只引导证据预览。

### 3. 主要修改文件

- `admin/src/components/workspace/upload-document-wizard.tsx`
- `admin/src/components/workspace/upload.helpers.ts`
- `admin/src/components/workspace/knowledge-base-detail-workspace-container.tsx`
- `admin/src/__tests__/upload-document-wizard.test.tsx`
- `admin/src/__tests__/knowledge-base-detail-workspace-container.test.tsx`

### 4. 测试结果

| 命令 | 结果 |
| --- | --- |
| L6 定向测试 | 3 个文件、20 个测试通过 |
| L6 新文件 ESLint | 0 error / 0 warning |
| `npm test` | 32 个测试文件、全量测试通过（183 项） |
| `npm run build` | 通过 |

### 5. 风险与回滚

- 风险：20MB 与格式列表来自当前后端常量；后端契约变化时必须同步 helper 和测试。
- 风险：上传成功只代表任务已受理，最终可用性依赖异步入库链路。
- 回滚：workspace 详情可隐藏新向导并恢复 advanced 原上传入口；后端 API 和 FormData 字段没有变化。

---

## L7 知识问答契约冻结与后端落地

### 1. 执行结论

- Gate：通过。
- 允许进入：L8 知识问答页面与流式状态机。
- 契约、application 编排、真实 Admin 路由、Eino OpenAI-compatible 生成适配器和 SSE Handler 已落地；Docker 代理逐帧验真保留到 L12 总验收重复执行。

### 2. 已冻结并实现的契约

1. Endpoint 固定为 `POST /api/admin/kb/answers/stream`，仅接受真实 JWT access token。
2. `query` trim 后 1 至 4000 字符；`kb_ids` 为 1 至 10 个正整数并由服务端去重；`conversation_id` 可选且不超过 128 字符。
3. v1 不持久化 Conversation；刷新后不承诺恢复历史。
4. 每个 KB 必须由服务端按当前 JWT 身份重新授权：当前租户下缺失返回 `404`，存在但无读取权限返回 `403`，多 KB 请求采用全有或全无。
5. 首帧前的参数、认证、授权、配额或服务错误使用 HTTP JSON；发送 `answer.started` 后只允许通过 `answer.error` 表达系统失败。
6. Grounded 顺序为 `started -> delta* -> citations -> completed`；证据不足为 `started -> completed`，无正文和引用；中途失败为 `started -> delta* -> error`。
7. `answer.completed` 与 `answer.error` 互斥；同一流统一使用一个 `request_id` 和一个 `message_id`，并贯穿检索、生成与 Trace。
8. SSE 响应冻结 `no-cache`、`keep-alive`、`X-Accel-Buffering: no`，每帧立即 flush；全局流处理超时冻结为 120 秒。
9. 客户端断开或 abort 必须取消下游检索和生成；v1 不支持 SSE resume；重复提交属于新请求、非幂等。
10. 浏览器不持有第三方 LLM Key；证据不足、系统失败和 grounded 回答必须严格分离。

完整字段、事件、错误码、五组示例与验收清单见 `bearDocs/前端-04-知识问答SSE契约.md`。

### 3. 主要修改文件

- `backend/internal/contexts/answer/application/answer_service.go`
- `backend/internal/contexts/answer/application/answer_service_test.go`
- `backend/api/handler/kb/answer.go`
- `backend/api/handler/kb/answer_test.go`
- `backend/api/ragrouter/register.go`
- `backend/api/ragrouter/register_answer_test.go`
- `backend/api/response/response.go`
- `backend/cmd/rag-server/main.go`
- `backend/cmd/rag-server/main_test.go`
- `backend/config.yaml`
- `bearDocs/前端-04-知识问答SSE契约.md`

### 4. 测试结果

| 命令 | 结果 |
| --- | --- |
| Answer application 定向测试 | grounded、insufficient、forbidden、timeout、mid-stream error、cancel、输入约束、`request_id` 一致性通过 |
| Answer Handler/路由定向测试 | SSE 顺序、JSON/SSE 错误边界、租户归属、Admin-only 路由通过 |
| `go vet`（L7 涉及包） | 通过 |
| `go test ./...` | 除 `cmd/rag-mcp-server` 一个进程超时用例在全量并发下首轮输出为空外其余通过；该失败用例单独重跑通过 |
| `git diff --check` | 通过，仅存量 CRLF 提示 |

### 5. 风险与回滚

- 风险：Answer 使用返回值式检索执行器，不调用原 HTTP Handler；现有 `/kb/retrieve` 的大 Handler 仍是后续可继续拆分的技术债。
- 风险：RAG Server WriteTimeout 已从 3 秒调整为 120 秒；Next rewrite 与 Docker 网络是否逐帧转发仍需在 L12 真环境复验。
- 风险：Docker `config.yaml` 已加入 `${LLM_*}` 映射；未配置 Key 时 grounded 请求会明确返回 `service_unavailable`，浏览器不会得到 Key。
- 风险：v1 仅以受控 Prompt 和真实 Citation 约束生成，尚未声称具备逐 claim 的生成后事实校验。
- 回滚：若真实流式验收回归，则隐藏 `/chat` 导航并恢复受控不可用页，保留 Retrieval Lab 证据预览入口和 L7 契约实现。

---

## L8-L9 知识问答、引用与 Trace

### 1. 执行结论

- L8 知识问答页面与流式状态机：完成。
- L9 引用、原文证据片段与 Trace 深链：完成。
- L8-L9 使用 L7 已冻结的真实 SSE Endpoint；没有浏览器侧假回答、第三方 LLM Key 或伪持久化会话。
- 允许继续评审 L10；L10 是否通过仍取决于独立的 Agent 接入代码和真实环境验证。

### 2. L8 完成功能

1. 新增 `AnswerRequest`、SSE event union、`ChatMessage`、`Citation`、`ChatStatus` 和统一错误类型。
2. `streamAnswer` 使用真实 `POST /api/admin/kb/answers/stream`，支持 JWT、401 refresh、SSE 增量解析、AbortSignal、协议校验和 HTTP 错误映射。
3. `useAnswerStream` 实现 `idle -> submitting -> streaming -> grounded/insufficient_evidence/failed/stopped` 状态机。
4. `answer.error` 和传输失败不进入助手气泡；证据不足与失败会清除不可信的半截助手正文。
5. 支持停止、同问题重试、新建会话/reset、重复发送保护和组件卸载 abort。
6. `/chat` 提供真实 KB 多选、问题输入、流式消息、停止、重试、证据不足和失败 UI。
7. 页面明确 v1 历史只存在当前内存会话，刷新或离页不恢复。

### 3. L9 完成功能

1. Citation 按 `document_id + chunk_id` 稳定去重和编号。
2. 回答中的 `[n]` 仅在存在对应 Citation 时可交互，不把未知编号伪装为引用。
3. Citation Drawer 展示文件名、KB、文档、Chunk、可选页码/章节和本次返回的证据 content。
4. 桌面端 Drawer 从右侧打开；移动端使用底部抽屉。
5. 第一版没有原文授权 Endpoint，因此只展示本次回答已返回片段，不伪装完整原文预览。
6. 助手消息使用服务端 `request_id` 生成 Retrieval Lab Trace 深链，不自行生成替代 ID。

### 4. 主要修改文件

- `admin/src/types/chat.ts`
- `admin/src/services/knowledge/answer-stream.ts`
- `admin/src/services/knowledge/use-answer-stream.ts`
- `admin/src/app/(admin)/chat/page.tsx`
- `admin/src/components/knowledge/chat-page.tsx`
- `admin/src/components/knowledge/chat-message.tsx`
- `admin/src/components/knowledge/refusal-card.tsx`
- `admin/src/components/knowledge/citation.helpers.ts`
- `admin/src/components/knowledge/citation-drawer.tsx`
- `admin/src/__tests__/answer-stream.test.ts`
- `admin/src/__tests__/use-answer-stream.test.tsx`
- `admin/src/__tests__/chat-page.test.tsx`
- `admin/src/__tests__/citation-drawer.test.tsx`

### 5. 测试结果

| 命令 | 结果 |
| --- | --- |
| L8-L9 定向测试 | 5 个文件、35 个测试通过 |
| L8 Hook 目标 ESLint 与 `git diff --check` | 通过 |
| `npm test` | 36 个测试文件、216 个测试通过 |
| `npm run build` | 通过；仅存量 CRLF/Prettier warning |

### 6. 风险与回滚

- 风险：Docker/Next 代理的逐帧传输仍要在 L12 浏览器总验收中重复验证。
- 风险：Trace 深链依赖 Retrieval Lab 对 `request_id` query 的消费；真实页面联动需在 Docker 验收确认。
- 风险：当前 Citation Drawer 仅展示回答返回的片段，这是明确的安全降级，不是完整原文能力。
- 回滚：隐藏 `/chat` 导航并恢复 Contract Pending 页面；保留 L7 后端和 SSE 契约，不影响知识库、检索实验室与入库链路。

---

## L10 Agent 接入契约与授权 Gate

### 1. 执行结论

- Gate：通过。
- 允许进入：L11 Agent 接入向导。
- API Key KB scope、稳定认证错误、配额接线、四类模板和安全连接测试均已落地；Docker/MCP 外部地址复验保留到 L12。

### 2. 已冻结并实现

1. API Key create/list/update/rotate 增加 `kb_ids`，去重后 1 至 10 个正整数。
2. `permissions` 固定为 `string[]`，v1 只允许 `retrieve`。
3. 完整 Key 只在创建或轮换成功时返回一次；列表永远只返回 prefix 和授权事实。
4. Key 只能访问绑定 KB；旧 Key 没有 scope 时 fail closed，固定 `403`。
5. 无效、过期、吊销或 inactive Key 为 `401`；越权 `403`；日配额为 `429`；客户端超时独立表达。
6. L11 在线测试不新增可反推出明文或服务端代持 Key 的 Endpoint，只使用创建/轮换后当前内存 Key 调用自有 `/v1/retrieve`，完成或离页立即清除。
7. 选择已有但无明文的 Key 时必须轮换或新建，不把 prefix 当完整 Key。
8. MCP Streamable HTTP `/mcp` 将入站 Bearer 原样、逐请求透传 `/v1/retrieve`；HTTP Public Base URL 与 MCP URL 分别显式配置。
9. MCP、HTTP、Go、Python 模板及 `request_id/accessible_kb_ids` 映射已经冻结为目标协议。

完整字段、错误映射、五类中文示例和验收清单见 `bearDocs/前端-05-Agent接入契约.md`。

### 3. 主要修改文件

- `backend/internal/auth/apikey.go`
- `backend/internal/auth/apikey_test.go`
- `backend/internal/auth/contract.go`
- `backend/api/handler/auth/apikey.go`
- `backend/api/handler/auth/apikey_test.go`
- `backend/api/handler/rag/retrieve.go`
- `backend/api/handler/rag/retrieve_test.go`
- `admin/src/types/integration.ts`
- `admin/src/services/integrations/keys.ts`
- `admin/src/services/integrations/connection.ts`
- `admin/src/services/integrations/config.ts`
- `admin/src/__tests__/integration-keys.test.ts`
- `admin/src/__tests__/integration-connection.test.ts`
- `admin/src/__tests__/integration-config.test.ts`

### 4. 测试结果

| 命令 | 结果 |
| --- | --- |
| L10 后端定向测试 | `internal/auth`、`api/handler/auth`、`api/handler/rag` 全部通过 |
| L10 后端 `go vet` | 通过 |
| L10/L11 前端 foundation | 3 个文件、17 个测试通过 |
| API Key advanced scope 测试 | 2 个测试通过 |

### 5. 风险与回滚

- 风险：旧无 scope Key 按安全默认拒绝，需要管理员绑定 KB 后再使用。
- 风险：日配额依赖 Redis；Redis 不可用时沿用当前可观测降级，不伪造已计数结果。
- 回滚：隐藏 `/integrations`，保留 `/api-keys` 与接入文档；不回滚 Key scope 服务端强制授权。

---

## L11 Agent 接入四步向导

### 1. 执行结论

- 功能 Gate：通过。
- 允许进入：L12 响应式、引导与全量收口。
- 向导只展示真实创建/轮换结果和真实 `/v1/retrieve` 结果，不存在前端假成功。

### 2. 完成功能

1. `/integrations` 已替换为四步向导：选择 MCP/HTTP/Go/Python、选择 1 至 10 个 KB、创建或确认轮换 Key、复制配置并真实测试。
2. 默认创建 scoped Key；只有 active 且 scope 完全一致的已有 Key 可在风险确认后轮换。
3. 完整 Key 只保存在当前 React state；reset、离页和组件卸载会清除引用并中止进行中测试。
4. 同步 ref 阻止重复创建，返回上一步不会创建第二把 Key，迟到响应不会把已清理 Key 写回 UI。
5. HTTP 与 MCP 外部地址来自显式部署配置或用户输入；在线测试固定走当前 RAGDeck 同源代理。
6. MCP、HTTP cURL、Go、Python 配置由纯函数生成，复制由用户主动触发。
7. 连接结果区分 success/invalid/revoked/expired/forbidden/quota/timeout/service_error，并仅在成功时显示 `accessible_kb_ids`。
8. 成功结果展示真实 `request_id` 和 Trace 深链；失败不伪造 ID 或已授权 KB。

### 3. 主要修改文件

- `admin/src/app/(admin)/integrations/page.tsx`
- `admin/src/components/integrations/integration-wizard.tsx`
- `admin/src/components/integrations/config-preview.tsx`
- `admin/src/components/integrations/connection-result.tsx`
- `admin/src/components/integrations/integration.helpers.ts`
- `admin/src/types/api-key.ts`
- `admin/src/components/admin/api-keys-page.tsx`
- `admin/src/__tests__/integration-wizard.test.tsx`
- `admin/src/__tests__/config-preview.test.tsx`
- `admin/src/__tests__/api-key-scope.test.tsx`

### 4. 测试结果

| 命令 | 结果 |
| --- | --- |
| L10-L11 前端定向测试 | 7 个文件、40 个测试通过 |
| L10-L11 目标 ESLint | 0 error / 0 warning |

### 5. 风险与回滚

- 风险：MCP 与 Public HTTP 外部地址必须由部署环境显式提供；本地 Compose 使用可覆盖的 localhost 默认值。
- 风险：真实 Agent 与吊销后调用将在 L12 Docker 总验收执行。
- 回滚：恢复 Integration Contract Pending 页面或隐藏 workspace 入口；高级 API Key 与接入文档保留。

---

## L12 响应式、新手引导与全量收口

### 1. 当前结论

- 功能实现：完成。
- 自动化、生产构建与 Docker 契约验收：通过。
- Final Gate：待内置浏览器复验，不提前标记为通过。
- 阻塞原因：Codex 内置浏览器依赖的 Node REPL 在执行任何 JavaScript 前均返回 `failed to write kernel assets: 系统找不到指定的路径 (os error 3)`；重置内核、补齐临时目录及重启工具进程后仍复现。

### 2. 响应式、品牌与引导收口

1. AdminShell 在小于 1024px 时使用移动导航 Drawer，桌面 Sider 不占用移动宽度；导航点击和关闭操作都会收起 Drawer。
2. Header 在 375px 使用纵向紧凑布局，768px 支持换行，知识库选择器不溢出；内容区按 375/768/1440 使用分档间距并限制最大宽度。
3. 增加 Skip Link、`main` 锚点和可聚焦主要内容入口，保留导航、表单标签与键盘操作语义。
4. 登录/注册页明确 RAGDeck 是“知识资产工作台 + RetrievalOps”，不使用未经确认的指标或能力承诺。
5. Workspace 首次进入展示可跳过的新手引导，覆盖创建 KB、上传、等待可用、问答引用和 Agent 接入；只在 localStorage 保存 `dismissed/version`，并可随时重新打开。
6. 文案守卫防止“上传成功即完成入库”“检索片段等于答案”“完整 Key 可持久化或恢复”等误导回归。

### 3. Docker 真环境发现并修复

1. `backend/Dockerfile.rag` 从 Go 1.24 对齐到项目 Go 1.25.1，RAG Server 与 MCP 镜像均完成重新构建。
2. 修复 KB Repository 创建后未把 GORM 生成的 ID、collection 与时间回填到 domain 的问题；Docker 复验创建响应返回 `id=8`、`kb_8_docs` 和真实时间。
3. 修复 Next 未把 `/api/v1/retrieve` 转发到后端 `/v1/retrieve` 的问题；Agent 向导同源在线测试不再固定 404。
4. 修复 MCP `structuredContent` 缺少 `accessible_kb_ids` 的问题；真实 MCP 调用返回服务端 `request_id` 与 `[8]` 授权范围。
5. 本机没有有效 Embedding/LLM 凭据：真实 Embedding 探测返回 401。为验证路由、授权、SSE 与 MCP 契约，Docker 网络仅对 Embedding 使用固定 1024 维协议 mock；不生成答案、不生成引用，也不作为检索质量验收。

### 4. Docker 与契约验收结果

| 验收项 | 结果 |
| --- | --- |
| `rag-admin` | `http://localhost:3003/login` 返回 200，容器 healthy |
| `rag-server` | `http://localhost:8899/healthz` 返回 `{"status":"ok"}`，容器 healthy |
| `rag-mcp-server` | `http://localhost:8898/healthz` 返回 200，容器 healthy |
| MySQL / Redis / Milvus | 容器全部 healthy |
| KB 创建响应 | ID、collection、创建时间真实回填 |
| 空 KB Answer SSE | `answer.started -> answer.completed`，`answer_status=insufficient_evidence` |
| scoped Key HTTP Retrieve | 通过 Admin 同源代理返回 200 与真实 `request_id` |
| Key 吊销后 Retrieve | 返回 401 |
| MCP `retrieve_knowledge` | 1 个 Tool；成功；真实 `request_id`；`accessible_kb_ids=[8]` |

### 5. 自动化验证

| 命令 | 结果 |
| --- | --- |
| `npm test` | 44 个测试文件、266 个测试通过 |
| `npm run build` | 32 条路由生成成功；仅存量 CRLF/Prettier warning |
| `go test ./...` | 全部包通过 |
| `go vet ./...` | 通过 |
| Docker build | `rag-admin`、`rag-server`、`rag-mcp-server` 全部通过 |
| `git diff --check` / `gofmt` | 通过 |

### 6. 分层校验报告

#### 检查范围

- 当前 diff 与未跟踪候选文件：134 个；按规则排除测试后扫描 91 个。
- 涉及层级：backend-handler、backend-service、admin-page、admin-component、admin-service，以及规则尚未映射的 `internal/contexts/**`、`internal/mcp/**`、`backend/cmd/**`。

#### 违规项（BLOCK）

| 文件 | 违规 import | 所属层 | 违规层 | 规则 | 严重度 |
| --- | --- | --- | --- | --- | --- |
| `backend/api/handler/auth/apikey.go` | `internal/repository` | backend-handler | backend-repository | allowed 不含 | 存量 BLOCK |
| `backend/api/handler/rag/retrieve.go` | `internal/repository` | backend-handler | backend-repository | allowed 不含 | 存量 BLOCK |

两项 import 在本路线开始前已存在，本次没有新增或扩大；新增 API Key scope 与配额逻辑均已下沉 Service。新建 Answer Handler 已移除 DB、Milvus、model、OpenAI/Eino 和 UUID 生产依赖。

#### 需人工确认（needs-review）

| 文件/路径 | 不确定项 | 原因 |
| --- | --- | --- |
| `backend/internal/contexts/answer/**` | application / infrastructure 依赖 | `layer_rules.json` 未映射 contexts 架构 |
| `backend/internal/contexts/kb/infrastructure/**` | domain / model / repository 适配 | `layer_rules.json` 未映射 contexts 架构 |
| `backend/internal/mcp/**` | handler / client / transport 依赖 | `layer_rules.json` 未映射 MCP 架构 |
| `backend/cmd/rag-server/main.go` | composition root | `backend/cmd/**` 未映射 |

#### 总结

- 新增违规：0 项。
- 存量违规：2 项，已作为后端 Handler 技术债保留。
- needs-review：4 组，人工复核依赖方向均符合“接口层 -> application/service -> infrastructure”的设计意图。

### 7. 待完成 Gate 与回滚

- 待完成：Codex 内置浏览器恢复后，按 375/768/1440 复验登录、开始页、知识库列表/详情/上传、Chat、Citation Drawer、Agent 接入、移动导航与高级控制台深链。
- 待完成：具备有效 Embedding 与 LLM 凭据后，复验真实 grounded 回答、引用与逐帧生成；当前只证明证据不足与错误边界。
- 安全风险：Docker 构建的 `npm audit` 报告 12 个存量依赖漏洞（2 moderate、8 high、2 critical）；本路线未新增依赖，升级需独立评审。
- 回滚：隐藏 Workspace 新入口或恢复 Contract Pending 页面；保留后端权限、SSE 与 API Key scope 安全约束。KB 创建回填、Next retrieve rewrite 和 MCP 授权范围修复不建议回滚。
