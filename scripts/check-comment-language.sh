#!/usr/bin/env bash
# 注释语言校验脚本（Linux / macOS / CI 版）。
# 扫描 .go/.ts/.tsx 文档注释的"块首行"，若不含 CJK 字符且含 >=2 个非白名单英文单词则告警。
# 告警为 warning 级别，始终返回 0（不阻断）。
# 依赖：find、grep -P（PCRE，用于 CJK 检测）、tr。若 grep 无 -P，CJK 检测可能失效。
set -uo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOTS=(backend admin)
WHITELIST='API SDK HTTP HTTPS JSON JWT BM25 RRF OAUTH URL ID UUID SQL DB REDIS MILVUS GORM CSP XSS CSRF CSS HTML JS TS TSX CPU MEM QPS TPS P99 P95 ETCD GRPC RPC TCP UDP TLS SSL CDN DNS VPN SSH RAM GC TTL LRU MRU BIO NIO IO FS OS K8S CRD CRON TOML YAML XML CSV PDF PNG JPG JPEG GIF SVG POST GET PUT DELETE PATCH REST EOF PID UID GID WAF'

has_cjk() {
  printf '%s' "$1" | grep -qP '[\x{4e00}-\x{9fff}]'
}

emit_if_english() {
  local rel="$1" text="$2"
  [ -z "$text" ] && return 0
  has_cjk "$text" && return 0
  local words
  words="$(printf '%s' "$text" | grep -oE "[A-Za-z][A-Za-z0-9'-]*")"
  [ -z "$words" ] && return 0
  local count
  count="$(printf '%s\n' "$words" | grep -c .)"
  [ "$count" -lt 2 ] && return 0
  local all_white=1
  while IFS= read -r w; do
    [ -z "$w" ] && continue
    local up
    up="$(printf '%s' "$w" | tr '[:lower:]' '[:upper:]')"
    case " $WHITELIST " in
      *" $up "*) ;;
      *) all_white=0; break ;;
    esac
  done <<< "$words"
  [ "$all_white" -eq 1 ] && return 0
  printf '  %s: %s\n' "$rel" "$text"
}

check_file() {
  local f="$1" rel="$2"
  local prev_slash=0 in_block=0
  while IFS= read -r line; do
    local t="${line#"${line%%[![:space:]]*}"}"
    if [[ "$t" == //* ]]; then
      if [ "$prev_slash" -eq 0 ]; then
        local c="${t#//}"
        c="${c# }"
        emit_if_english "$rel" "$c"
      fi
      prev_slash=1
      continue
    fi
    prev_slash=0
    if [[ "$t" == /* ]]; then
      local c="${t#/*}"
      c="${c#\*}"
      c="${c# }"
      c="${c%%\**}"
      emit_if_english "$rel" "$c"
      [[ "$t" != *\** ]] && in_block=1
      continue
    fi
    if [ "$in_block" -eq 1 ]; then
      [[ "$t" == *\** ]] && in_block=0
      continue
    fi
  done < "$f"
}

warn_count=0
tmp_out="$(mktemp)"
for root in "${ROOTS[@]}"; do
  rp="$REPO_ROOT/$root"
  [ -d "$rp" ] || continue
  while IFS= read -r -d '' f; do
    case "$f" in
      */node_modules/*|*/vendor/*|*_test.go|*.test.ts|*.test.tsx) continue ;;
    esac
    check_file "$f" "${f#$REPO_ROOT/}" >> "$tmp_out"
  done < <(find "$rp" -type f \( -name '*.go' -o -name '*.ts' -o -name '*.tsx' \) -print0)
done

if [ -s "$tmp_out" ]; then
  warn_count="$(grep -c . "$tmp_out")"
  echo "注释语言告警（warning，不阻断）：以下文档注释首行疑似为英文，建议改为中文："
  cat "$tmp_out"
  echo "共 $warn_count 条告警。"
else
  echo "注释语言校验通过。"
fi
rm -f "$tmp_out"
exit 0
