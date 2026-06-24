---
name: layer-check
description: 分层依赖校验。调用 /layer-check 后，AI 读取 layer_rules.json，扫描当前 diff 涉及文件的 import，按分层规则检查依赖方向，输出违规报告。判断不确定时标为 needs-review，不静默放过。
---

# layer-check：分层依赖校验

## 定位
分层出口校验。AI 写完代码后，调用 `/layer-check` 检查当前改动是否违反分层规则。

## 执行流程（不可跳过，每步必须执行）

### 步骤 1：读取规则
读取同目录下的 `layer_rules.json`，加载 layers（层级映射）、allowed（允许依赖）、forbidden_cross（禁止跨层依赖）、ignore（忽略文件）。

### 步骤 2：确定检查范围
只扫描当前 diff 涉及的文件，不扫描全仓库。
获取 diff 的方式：
- 若在 git 仓库中，运行 `git diff --name-only` 获取变更文件列表
- 若开发者指定了文件，则检查指定文件

排除 ignore 列表中的文件（测试文件、node_modules、vendor 等）。

### 步骤 3：提取 import
对每个 diff 文件，提取所有 import 语句：
- Go 文件：提取 `import "..."` 和 `import ( ... )` 块中的每一行
- TypeScript/JavaScript 文件：提取 `import ... from "..."`、`require("...")`、`dynamic import("...")`

### 步骤 4：映射到层级
根据 layers 配置，将每个文件的路径映射到所属层级。
将每个 import 路径也映射到目标层级。

### 步骤 5：检查依赖方向
对每个 import，检查：
1. 目标层级是否在源层级的 allowed 列表中 → 允许
2. 目标层级是否在源层级的 forbidden_cross 列表中 → 违规（BLOCK）
3. 目标层级不在 allowed 也不在 forbidden_cross → 标记 needs-review

### 步骤 6：输出报告
按固定格式输出报告（见下方格式）。

## 报告格式（必须遵守）

```markdown
## 分层校验报告

### 检查范围
- diff 文件数：N
- 涉及层级：layer-a, layer-b

### 违规项（BLOCK）
| 文件 | 违规 import | 所属层 | 违规层 | 规则 | 严重度 |
|------|------------|--------|--------|------|--------|
| xxx.go | interview-agents/internal/repository | backend-handler | backend-repository | allowed 不含 | BLOCK |

### 需人工确认（needs-review）
| 文件 | 不确定项 | 原因 |
|------|---------|------|
| xxx.go | 路径无法映射到层级 | 动态 import 或别名 |

### 通过项
- N 个文件无违规

### 总结
- 违规：X 项（必须修复）
- 需确认：Y 项（需人工判断）
- 通过：Z 项
```

## 强制要求

- 必须读取 layer_rules.json，不得凭记忆判断
- 必须只检查 diff 文件，不检查全仓库
- 必须提取所有 import 类型（静态 + 动态）
- 判断不确定时必须标 needs-review，不得静默放过
- 报告格式必须遵守上述模板

## 演进路线

本 skill 是阶段 1（AI 读 JSON 判断）。后续演进：
- 阶段 2：Go/Node 脚本读取同一个 layer_rules.json 扫 import（更稳定）
- 阶段 3：CI 里 AST 解析（go/parser + dependency-cruiser），CI 失败为硬门禁

layer_rules.json 是三阶段共用的唯一规则源，修改规则只需改这一个文件。
