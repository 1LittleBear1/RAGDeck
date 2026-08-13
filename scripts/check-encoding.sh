#!/usr/bin/env bash
# 编码校验脚本（Linux / macOS / CI 版）。
# 检查 backend 与 admin 下的 .go/.ts/.tsx 文件是否为 UTF-8 编码。
# 非 UTF-8 文件以错误列出并返回非零退出码，防止乱码回退。
# 依赖：find、iconv、head、od（通常为 GNU coreutils 自带）。
set -uo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOTS=(backend admin)
exit_code=0
total=0
bad=()

check_utf8() {
  local f="$1"
  # 若存在 UTF-8 BOM，先剥离前 3 字节再校验
  if head -c 3 "$f" 2>/dev/null | od -An -tx1 2>/dev/null | tr -d ' \n' | grep -qi '^efbbbf'; then
    local tmp
    tmp="$(mktemp)"
    tail -c +4 "$f" > "$tmp" 2>/dev/null
    iconv -f UTF-8 -t UTF-8 "$tmp" >/dev/null 2>&1
    local rc=$?
    rm -f "$tmp"
    return $rc
  else
    iconv -f UTF-8 -t UTF-8 "$f" >/dev/null 2>&1
    return $?
  fi
}

for root in "${ROOTS[@]}"; do
  root_path="$REPO_ROOT/$root"
  [ -d "$root_path" ] || continue
  while IFS= read -r -d '' f; do
    case "$f" in
      */node_modules/*|*/vendor/*|*_test.go|*.test.ts|*.test.tsx) continue ;;
    esac
    total=$((total + 1))
    if ! check_utf8 "$f"; then
      bad+=("${f#$REPO_ROOT/}")
      exit_code=1
    fi
  done < <(find "$root_path" -type f \( -name '*.go' -o -name '*.ts' -o -name '*.tsx' \) -print0)
done

if [ ${#bad[@]} -gt 0 ]; then
  echo "编码校验失败：以下 ${#bad[@]} 个文件不是 UTF-8 编码："
  printf '  %s\n' "${bad[@]}"
else
  echo "编码校验通过：$total 个文件均为 UTF-8。"
fi
exit $exit_code
