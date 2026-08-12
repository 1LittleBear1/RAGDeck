#!/usr/bin/env bash
# lint-all.sh：统一 lint 串联脚本（Linux / macOS / CI 版）。
#
# 串联检查项（DOC-01 / ARCH-03 / ARCH-05 配套）：
#   1. go vet ./...                      后端基础静态检查（Go 工具链自带）
#   2. revive -config revive.toml ./...   后端导出符号 / package 注释 lint（DOC-01）
#   3. next lint / npx eslint             前端 ESLint（含 jsdoc/require-jsdoc，DOC-01）
#   4. check-comment-language.sh          注释语言校验（中文，DOC-01）
#   5. check-utf8.sh                      UTF-8 编码校验（防乱码，DOC-01）
#
# 灰度策略（重要）：
#   - 默认灰度模式（不带 --strict）：go vet / revive / eslint / 注释语言 项的失败
#     仅输出告警，不阻断（exit 0）；仅 UTF-8 编码失败视为硬错误并 exit 1
#     （乱码必须阻断，防止历史 config.go 类问题回退）。
#   - --strict 模式：任一 lint 项失败都 exit 1，用于存量清理完成后转为 CI 硬门禁。
#   - 工具未安装（go / revive / npx）时跳过对应步骤并提示，不视为失败。
#
# 转为 CI 硬门禁的步骤：
#   1. 待存量注释补齐后，将 revive.toml 的 severity 由 warning 调为 error、warningCode 设非零；
#   2. 将 .eslintrc.js 的 jsdoc/require-jsdoc 由 warn 调为 error；
#   3. CI 中以 `bash scripts/lint-all.sh --strict` 调用，使违规以非零退出码阻断合入。
#
# 用法：
#   bash scripts/lint-all.sh           # 灰度模式（默认）
#   bash scripts/lint-all.sh --strict  # 严格模式（任一项失败即阻断）
set -uo pipefail

STRICT=0
if [ "${1:-}" = "--strict" ]; then
  STRICT=1
fi

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SCRIPTS_DIR="$REPO_ROOT/scripts"
BACKEND_DIR="$REPO_ROOT/backend"
ADMIN_DIR="$REPO_ROOT/admin"

# 各步骤失败计数（不含 UTF-8，UTF-8 单独处理）
lint_failures=0
utf8_failed=0
skipped=()

run_step() {
  # run_step "<步骤名>" -- 透传后续命令
  local name="$1"; shift
  echo "=============================="
  echo "[lint-all] 步骤：$name"
  echo "=============================="
  "$@"
  local rc=$?
  if [ $rc -ne 0 ]; then
    echo "[lint-all] ⚠ 步骤 [$name] 返回非零退出码 $rc"
  fi
  return $rc
}

# ---------- 步骤 1：go vet ----------
if command -v go >/dev/null 2>&1 && [ -d "$BACKEND_DIR" ]; then
  if (cd "$BACKEND_DIR" && run_step "go vet" go vet ./...); then
    echo "[lint-all] go vet 通过"
  else
    lint_failures=$((lint_failures + 1))
  fi
else
  skipped+=("go vet（未安装 go 或无 backend 目录）")
fi

# ---------- 步骤 2：revive ----------
if command -v revive >/dev/null 2>&1 && [ -f "$BACKEND_DIR/revive.toml" ]; then
  if (cd "$BACKEND_DIR" && run_step "revive" revive -config revive.toml ./...); then
    echo "[lint-all] revive 通过"
  else
    lint_failures=$((lint_failures + 1))
  fi
else
  skipped+=("revive（未安装 revive 或无 revive.toml；安装：go install github.com/mgechev/revive@latest）")
fi

# ---------- 步骤 3：ESLint（next lint） ----------
if [ -d "$ADMIN_DIR/node_modules" ] && command -v npx >/dev/null 2>&1; then
  if (cd "$ADMIN_DIR" && run_step "eslint (next lint)" npx --no-install next lint); then
    echo "[lint-all] ESLint 通过"
  else
    lint_failures=$((lint_failures + 1))
  fi
else
  skipped+=("eslint（admin 依赖未安装或无 npx；安装：cd admin && npm install）")
fi

# ---------- 步骤 4：注释语言校验 ----------
if [ -f "$SCRIPTS_DIR/check-comment-language.sh" ]; then
  # 注释语言脚本始终 exit 0（warning 不阻断），此处仅展示输出
  run_step "注释语言校验" bash "$SCRIPTS_DIR/check-comment-language.sh"
  echo "[lint-all] 注释语言校验完成（warning 不阻断）"
else
  skipped+=("注释语言校验（缺 scripts/check-comment-language.sh）")
fi

# ---------- 步骤 5：UTF-8 编码校验 ----------
if [ -f "$SCRIPTS_DIR/check-utf8.sh" ]; then
  if run_step "UTF-8 编码校验" bash "$SCRIPTS_DIR/check-utf8.sh"; then
    echo "[lint-all] UTF-8 编码校验通过"
  else
    utf8_failed=1
  fi
else
  skipped+=("UTF-8 编码校验（缺 scripts/check-utf8.sh）")
fi

# ---------- 汇总 ----------
echo
echo "=============================="
echo "[lint-all] 汇总"
echo "=============================="
if [ ${#skipped[@]} -gt 0 ]; then
  echo "跳过的步骤："
  printf '  - %s\n' "${skipped[@]}"
fi
echo "lint 项失败数（go vet/revive/eslint）：$lint_failures"
echo "UTF-8 编码失败：$utf8_failed"

if [ "$utf8_failed" -eq 1 ]; then
  echo "[lint-all] ✘ UTF-8 编码校验失败，视为硬错误，exit 1（即使灰度模式也阻断）"
  exit 1
fi

if [ "$STRICT" -eq 1 ] && [ "$lint_failures" -gt 0 ]; then
  echo "[lint-all] ✘ 严格模式下 lint 项失败 $lint_failures 个，exit 1"
  exit 1
fi

if [ "$STRICT" -eq 0 ] && [ "$lint_failures" -gt 0 ]; then
  echo "[lint-all] ⚠ 灰度模式：lint 项存在失败但不阻断（待存量清理后改 --strict 转硬门禁）"
else
  echo "[lint-all] ✓ 全部通过"
fi
exit 0
