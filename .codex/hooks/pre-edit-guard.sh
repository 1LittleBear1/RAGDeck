#!/usr/bin/env bash
# 前置守卫：拦截对敏感文件的修改
# Claude Code 通过 stdin 传入工具调用的 JSON，含 file_path 字段

set -euo pipefail

# 读取 stdin（Claude Code 传入的工具调用信息）
INPUT=$(cat)
FILE_PATH=$(echo "$INPUT" | grep -o '"file_path"[[:space:]]*:[[:space:]]*"[^"]*"' | head -1 | sed 's/.*"file_path"[[:space:]]*:[[:space:]]*"//;s/"$//')

# 未取到路径则放行
[ -z "$FILE_PATH" ] && exit 0

# 禁止修改的文件模式（按需扩展）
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
