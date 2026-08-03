#!/usr/bin/env bash
# UTF-8 编码校验入口脚本（Linux / macOS / CI 版）。
#
# 用途：任务包要求 scripts/check-utf8.sh 命名入口；实际校验逻辑复用同目录
#       check-encoding.sh，避免重复实现与维护两份代码。
# 行为：检查 backend 与 admin 下的 .go/.ts/.tsx 文件是否为 UTF-8 编码，
#       非 UTF-8 文件以错误列出并返回非零退出码（防止乱码文件回退，
#       如历史 config.go 乱码问题）。
# 依赖：find、iconv、head、od（详见 check-encoding.sh）。
# 用法：bash scripts/check-utf8.sh
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ENCODING_SCRIPT="$SCRIPT_DIR/check-encoding.sh"

if [ ! -f "$ENCODING_SCRIPT" ]; then
  echo "错误：未找到编码校验实现 $ENCODING_SCRIPT" >&2
  exit 2
fi

# 透传所有参数（当前 check-encoding.sh 不接受参数，预留扩展）
exec bash "$ENCODING_SCRIPT" "$@"
