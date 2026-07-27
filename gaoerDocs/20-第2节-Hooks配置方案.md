# 第 2 节：Hooks 配置方案（PostToolUse 自动 lint）

> 本文档是「AI 辅助开发企业级质量保障工作流设计方案」第 2 节的详细设计。
> 父文档：`gaoerDocs/19-AI辅助开发企业级质量保障工作流设计方案.md`

---

## 一、Hooks 机制原理

Hooks 在 `.claude/settings.json` 的 `hooks` 字段配置，在 Claude Code 的 9 个生命周期事件上自动触发。每个 hook 支持两种类型：

| 类型 | 作用 | 超时 | 适用场景 |
|------|------|------|---------|
| `command` | 执行 shell 脚本 | 60 秒 | 确定性检查（gofmt/lint/编译） |
| `prompt` | 让 LLM 做判断 | 30 秒 | 语义判断（是否破坏契约） |

本方案用到的 4 个事件：

| 事件 | 触发时机 | 用途 |
|------|---------|------|
| `PreToolUse` | AI 执行 Edit/Write 前 | 拦截危险操作（改 migrations/.env） |
| `PostToolUse` | AI 执行 Edit/Write 后 | **自动格式化 + 快速 lint**（核心） |
| `Stop` | AI 准备结束任务时 | 检查是否跑了测试/编译 |
| `UserPromptSubmit` | 用户提交 prompt 时 | 注入项目上下文提醒 |

**核心思路**：`PostToolUse` 是最重要的事件——AI 每次改完文件，立刻自动跑格式化和 lint，不达标当场反馈给 AI 让它自己改。这把"可读性差/风格不一致"扼杀在生成瞬间。

## 二、matcher 语法

```
"Write"              -- 精确匹配 Write 工具（新建文件）
"Edit"               -- 精确匹配 Edit 工具（修改文件）
"Write|Edit"         -- 匹配两者
"*"                  -- 匹配所有工具
"mcp__.*__delete.*"  -- 正则匹配所有 MCP 删除操作
```

本方案主要监听 `Write|Edit`——AI 每次写/改文件后触发检查。

## 三、settings.json 配置

写入 `.claude/settings.json`（团队共享，纳入 git）：

```json
{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Write|Edit",
        "hooks": [
          {
            "type": "command",
            "command": "bash .claude/hooks/pre-edit-guard.sh"
          }
        ]
      }
    ],
    "PostToolUse": [
      {
        "matcher": "Write|Edit",
        "hooks": [
          {
            "type": "command",
            "command": "bash .claude/hooks/post-edit-lint.sh"
          }
        ]
      }
    ],
    "Stop": [
      {
        "matcher": "*",
        "hooks": [
          {
            "type": "command",
            "command": "bash .claude/hooks/stop-check.sh"
          }
        ]
      }
    ],
    "UserPromptSubmit": [
      {
        "matcher": "*",
        "hooks": [
          {
            "type": "prompt",
            "prompt": "项目使用 Go(Hertz) + Next.js 双栈。修改后端代码前确认遵守 .claude/rules/handler.md 等分层规则；修改前端前确认遵守 .claude/rules/frontend.md。新代码必须配套测试，注释用中文。"
          }
        ]
      }
    ]
  }
}
```

## 四、三个 hook 脚本

### 脚本 1：`.claude/hooks/pre-edit-guard.sh`（前置守卫）

**职责**：拦截危险文件修改——不许动 migrations、.env、settings.local.json。

```bash
#!/usr/bin/env bash
# 前置守卫：拦截对敏感文件的修改
# Claude Code 通过 stdin 传入工具调用的 JSON，含 file_path 字段

set -euo pipefail

# 读取 stdin（Claude Code 传入的工具调用信息）
INPUT=$(cat)
FILE_PATH=$(echo "$INPUT" | grep -o '"file_path"[[:space:]]*:[[:space:]]*"[^"]*"' | head -1 | sed 's/.*"file_path"[[:space:]]*:[[:space:]]*"//;s/"$//')

# 未取到路径则放行
[ -z "$FILE_PATH" ] && exit 0

# 禁止修改的文件模式
FORBIDDEN_PATTERNS=(
  "migrations/"
  ".env"
  ".env.local"
  ".env.production"
  "settings.local.json"
)

for pattern in "${FORBIDDEN_PATTERNS[@]}"; do
  if [[ "$FILE_PATH" == *"$pattern"* ]]; then
    echo "BLOCKED: 禁止修改 $FILE_PATH（匹配敏感模式: $pattern）" >&2
    echo "如需修改 migrations 或环境配置，请先在计划文档中说明并获得管理员确认。" >&2
    exit 2  # 退出码 2 表示阻止操作
  fi
done

exit 0
```

### 脚本 2：`.claude/hooks/post-edit-lint.sh`（核心：编辑后自动 lint）

**职责**：AI 每次改完文件，按文件类型自动跑格式化 + 快速 lint。失败时输出到 stderr，Claude Code 会把错误反馈给 AI 让它自己修。

```bash
#!/usr/bin/env bash
# 编辑后自动 lint：按文件类型执行格式化和检查
# 失败时输出到 stderr，Claude Code 会反馈给 AI 自动修复

set -uo pipefail

INPUT=$(cat)
FILE_PATH=$(echo "$INPUT" | grep -o '"file_path"[[:space:]]*:[[:space:]]*"[^"]*"' | head -1 | sed 's/.*"file_path"[[:space:]]*:[[:space:]]*"//;s/"$//')

[ -z "$FILE_PATH" ] && exit 0
[ ! -f "$FILE_PATH" ] && exit 0

HAS_ERROR=0

# ---------- Go 文件 ----------
if [[ "$FILE_PATH" == *.go ]]; then
  # gofmt 检查（不自动改，只报错让 AI 自己改）
  if ! gofmt -l "$FILE_PATH" 2>/dev/null | grep -q .; then
    : # 格式正确
  else
    echo "gofmt: $FILE_PATH 格式不规范，请运行 gofmt -w 修复" >&2
    HAS_ERROR=1
  fi

  # goimports 检查（import 分组规范）
  if command -v goimports &>/dev/null; then
    if ! goimports -l "$FILE_PATH" 2>/dev/null | grep -q .; then
      :
    else
      echo "goimports: $FILE_PATH import 分组不规范，请运行 goimports -w 修复" >&2
      HAS_ERROR=1
    fi
  fi

  # go vet 快速检查（编译级问题）
  DIR=$(dirname "$FILE_PATH")
  if ! (cd "$DIR" && go vet ./... 2>&1 | grep -v "^#" | head -20) >&2; then
    HAS_ERROR=1
  fi
fi

# ---------- TypeScript/JavaScript 文件 ----------
if [[ "$FILE_PATH" == *.ts ]] || [[ "$FILE_PATH" == *.tsx ]] || [[ "$FILE_PATH" == *.js ]] || [[ "$FILE_PATH" == *.jsx ]]; then
  # 只处理 admin/ 下的前端文件
  if [[ "$FILE_PATH" == *"admin/"* ]]; then
    ADMIN_ROOT=$(echo "$FILE_PATH" | sed 's|\(.*admin/\).*|\1|')
    if [ -f "${ADMIN_ROOT}package.json" ]; then
      # prettier 检查
      if command -v npx &>/dev/null; then
        (cd "$ADMIN_ROOT" && npx prettier --check "$FILE_PATH" 2>&1 | head -10) >&2 || HAS_ERROR=1
      fi
      # eslint 检查（只查单个文件，快速）
      if [ -f "${ADMIN_ROOT}.eslintrc.js" ]; then
        (cd "$ADMIN_ROOT" && npx eslint "$FILE_PATH" --no-error-on-unmatched-pattern 2>&1 | head -20) >&2 || HAS_ERROR=1
      fi
    fi
  fi
fi

# ---------- Markdown 文件（文档规范） ----------
if [[ "$FILE_PATH" == *.md ]]; then
  # 检查是否有标题
  if ! grep -q "^#" "$FILE_PATH" 2>/dev/null; then
    echo "文档规范: $FILE_PATH 缺少标题（# 开头）" >&2
    HAS_ERROR=1
  fi
fi

exit $HAS_ERROR
```

### 脚本 3：`.claude/hooks/stop-check.sh`（结束前检查）

**职责**：AI 宣称完成任务前，提醒检查编译和测试。

```bash
#!/usr/bin/env bash
# 结束前检查：确认 AI 跑过编译和测试
# 提醒而非阻塞，输出到 stderr 让 AI 看到

set -uo pipefail

echo "--- 任务完成前检查清单 ---" >&2
echo "请确认已完成以下项（若未完成请继续执行）：" >&2
echo "1. 后端改动：已运行 go build ./... 确认编译通过" >&2
echo "2. 后端改动：已运行 go test ./... 确认相关测试通过" >&2
echo "3. 前端改动：已运行 cd admin && npm run build 确认构建通过" >&2
echo "4. 前端改动：已运行 cd admin && npm test 确认相关测试通过" >&2
echo "5. 新增代码已配套测试用例" >&2
echo "6. 分层依赖方向符合 .claude/rules/ 规则" >&2
echo "--- 若以上有未完成项，请继续执行而非结束 ---" >&2

exit 0
```

## 五、关键设计决策

### 5.1 为什么 PostToolUse 用 `command` 而非 `prompt`？
格式化/lint 是确定性检查，shell 脚本秒级完成且零误报。`prompt` 类型要调 LLM 慢且贵，留给真正需要语义判断的场景（如 UserPromptSubmit）。

### 5.2 为什么 gofmt 只报错不自动修复？
如果脚本自动 `gofmt -w`，AI 不知道发生了什么改动，可能产生混乱。报错让 AI 自己运行 `gofmt -w`，它能看到改动并理解。这是社区实践验证的模式。

### 5.3 为什么 Stop 事件用提醒而非阻塞？
`exit 0` 是提醒，AI 看到清单后会自行判断；`exit 2` 会强制阻塞可能导致 AI 卡住。社区经验是 Stop 事件用软提醒效果更好。

### 5.4 为什么 PreToolUse 拦截 migrations？
CLAUDE.md 已规定"未经确认不修改数据库表结构"，hook 把这条规则从"文字约定"变成"硬拦截"。

### 5.5 UserPromptSubmit 用 prompt 类型的成本
每次用户提交 prompt 都会注入一段上下文提醒，消耗少量 token。收益是每次对话开始都强化规范意识，防止 AI 在长对话中"遗忘"分层规则。可接受。

## 六、Windows 环境适配

开发环境是 Windows（PowerShell），hook 脚本用 bash 写。采用 **Git Bash 方案**：

- Windows 开发者基本都装了 Git，自带 bash
- Mac/Linux 同事直接跑
- 脚本是纯 shell，无外部依赖
- hook 命令统一用 `bash .claude/hooks/xxx.sh`

前提：团队成员都安装了 Git for Windows（包含 Git Bash）。

## 七、与云效流水线的关系

hooks 是"开发阶段的第一道闸"，不是唯一闸：

| 闸门 | 位置 | 特点 |
|------|------|------|
| hooks | 本地开发阶段 | 快但可被绕过 |
| 云效流水线 | MR 阶段 | 不可绕过，兜底 |

- hooks 把 80% 的低级问题挡在本地
- 流水线兜底剩下的 20%（全量 golangci-lint、分层校验、安全扫描）
- 两者规则保持一致：hooks 跑的 gofmt/vet，流水线也跑

## 八、生效验证方式

配置完成后验证：
1. 让 AI 在 `backend/api/handler/kb/` 下新建一个故意 import repository 的 handler → PostToolUse 应触发 go vet 报错
2. 让 AI 尝试修改 `migrations/001_xxx.sql` → PreToolUse 应拦截
3. AI 完成任务时 → Stop 事件输出检查清单

---

> 文档版本：v1.0
> 创建日期：2026-06-23
> 状态：已实施，待验证
