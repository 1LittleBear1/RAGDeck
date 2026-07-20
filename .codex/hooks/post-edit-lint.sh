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
