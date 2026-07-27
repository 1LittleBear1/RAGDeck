# 第 3 节：Skills 打包方案（gen-plan + layer-check）

> 本文档是「AI 辅助开发企业级质量保障工作流设计方案」第 3 节的详细设计。
> 父文档：`gaoerDocs/19-AI辅助开发企业级质量保障工作流设计方案.md`

---

## 一、设计原则

> **rules 管长期硬约束，hooks/CI 管机器校验，skills 管标准工作流。**

三者边界：
- rules：编辑某层文件时自动加载的分层约束（不许做什么）
- hooks/CI：生命周期事件触发的机器校验（格式/lint/编译）
- skills：用户显式调用的标准工作流（怎么做一件事）

## 二、MVP 收敛

### 第一阶段（本次实施）
| Skill | 命令 | 定位 | 优先级 |
|-------|------|------|--------|
| `gen-plan` | `/gen-plan` | 开发入口闸门：口述需求 → 生成可评审的开发契约 | P0 |
| `layer-check` | `/layer-check` | 分层出口校验：检查 diff 是否违反分层规则 | P0 |

### 第二阶段（后续）
| Skill | 命令 | 定位 |
|-------|------|------|
| `self-review` | `/self-review` | 项目自审（非通用 code-review），审项目自有约束 |
| `test-gen` | `/test-gen` | 依赖计划文档的测试要求生成测试，不凭空想 |

### 第三阶段（演进）
- layer-check 接入 hook 或 CI，变成真正硬门禁
- 升级为 AST 解析（Go 用 go/parser，TS 用 dependency-cruiser/ts-morph）

## 三、Skill 1：gen-plan（生成标准化计划文档）

### 3.1 定位
开发入口闸门。口述需求 → AI 生成格式统一、内嵌约束、业务合理的计划文档 → 管理员评审 → 通过才执行。

### 3.2 四块强制字段（用户确认 + 增强）

1. **分层落点**
   - 涉及文件清单
   - 允许依赖
   - 禁止依赖
2. **接口契约**
   - 入参/出参/错误码
3. **测试要求**
   - 正常/边界/异常用例清单
4. **验收清单**
   - 勾选项
   - 风险点
   - 回滚方式
   - 是否涉及 DB/migration/env

### 3.3 目录结构
```
.claude/skills/gen-plan/
├── SKILL.md              # 核心指令：如何生成计划文档
├── template.md           # 计划文档模板（强制四块字段）
└── examples/
    └── example-feature.md # 示例：一个完整的功能计划文档
```

## 四、Skill 2：layer-check（分层校验）

### 4.1 三阶段演进路线

| 阶段 | 实现 | 特点 |
|------|------|------|
| 阶段 1（本次） | A+结构化规则：AI 读 layer_rules.json 判断 | AI 可执行、规则机器可读、报告格式稳定 |
| 阶段 2 | 轻量脚本兜底：Go/Node 扫 import 字符串 | 比纯 AI 稳很多，只检查 diff 文件 |
| 阶段 3 | CI 里 AST 化：go/parser + dependency-cruiser | CI 失败才是真正硬门禁 |

### 4.2 关键设计：layer_rules.json 作为唯一规则源

layer_rules.json 是机器可读的分层规则矩阵，三个阶段共用：
- 阶段 1：AI 读取它做判断
- 阶段 2：Go/Node 脚本读取它扫 import
- 阶段 3：AST 工具读取它做精确校验

### 4.3 layer_rules.json 结构

统一了第 1 节的分层规则 + 现有 rag-boundary-rules.md 的 RAG/业务边界：

```json
{
  "layers": {
    "backend-handler": ["backend/api/handler/**"],
    "backend-service": ["backend/internal/service/**", "backend/internal/ragplatform/application/**"],
    "backend-repository": ["backend/internal/repository/**", "backend/internal/ragplatform/repository/**"],
    "backend-domain": ["backend/internal/ragplatform/domain/**"],
    "backend-model": ["backend/internal/model/**"],
    "backend-milvus": ["backend/internal/milvus/**"],
    "backend-rag": ["backend/internal/rag/**"],
    "backend-business": ["backend/internal/agents/**", "backend/internal/service/interview/**"],
    "admin-page": ["admin/src/app/**"],
    "admin-component": ["admin/src/components/**"],
    "admin-service": ["admin/src/services/**"]
  },
  "allowed": {
    "backend-handler": ["backend-service", "backend-domain", "backend-model"],
    "backend-service": ["backend-repository", "backend-domain", "backend-model"],
    "backend-repository": ["backend-model"],
    "backend-domain": [],
    "backend-milvus": [],
    "backend-rag": ["backend-milvus"],
    "admin-page": ["admin-component", "admin-service"],
    "admin-component": ["admin-service"]
  },
  "forbidden_cross": {
    "backend-milvus": ["backend-handler", "backend-service", "backend-business"],
    "backend-rag": ["backend-handler", "backend-business"],
    "backend-business": ["backend-milvus", "backend-rag"]
  },
  "ignore": [
    "**/*_test.go",
    "**/*.test.ts",
    "**/*.test.tsx",
    "**/node_modules/**",
    "**/vendor/**"
  ]
}
```

### 4.4 SKILL.md 的 AI 执行流程

`/layer-check` 触发时，AI 必须执行以下步骤（不可跳过）：
1. 读取 layer_rules.json
2. 只扫描当前 diff 涉及文件
3. 提取 import / require / dynamic import
4. 按路径规则映射到 layer
5. 检查是否在 allowed 列表内
6. 检查是否命中 forbidden_cross
7. 输出违规报告和建议修复方向
8. 如果判断不确定，必须标成 needs-review，不能静默放过

### 4.5 报告输出格式

```markdown
## 分层校验报告

### 检查范围
- diff 文件数：N
- 涉及层级：backend-handler, backend-service

### 违规项
| 文件 | 违规 import | 所属层 | 违规层 | 规则 | 严重度 |
|------|------------|--------|--------|------|--------|
| handler_alerts.go | internal/repository | backend-handler | backend-repository | allowed 不含 | BLOCK |

### 需人工确认（needs-review）
| 文件 | 不确定项 | 原因 |
|------|---------|------|
| xxx.go | 路径无法映射 | 动态 import |

### 通过项
- N 个文件无违规
```

### 4.6 与现有边界检查的关系

项目已有 `backend/scripts/check_rag_boundaries.*` 和 `backend/docs/rag/rag-boundary-rules.md`，定义了 RAG vs 业务的边界。layer_rules.json 的 `forbidden_cross` 字段把这些规则统一收纳，未来 check_rag_boundaries 脚本也可以改为读取 layer_rules.json，实现**唯一规则源**。

## 五、实施清单

### gen-plan
- [ ] `.claude/skills/gen-plan/SKILL.md`
- [ ] `.claude/skills/gen-plan/template.md`
- [ ] `.claude/skills/gen-plan/examples/example-feature.md`

### layer-check
- [ ] `.claude/skills/layer-check/SKILL.md`
- [ ] `.claude/skills/layer-check/layer_rules.json`

---

> 文档版本：v1.0
> 创建日期：2026-06-23
> 状态：设计中，待写入文件
