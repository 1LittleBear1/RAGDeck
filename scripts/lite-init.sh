#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
case "${1:-}" in ''|--force) ;; *) echo '用法：bash scripts/lite-init.sh [--force]' >&2; exit 2;; esac
if [[ -e .env.lite && ${1:-} != --force ]]; then echo '保留已有 .env.lite'; exit 0; fi
umask 077
tmp=$(mktemp .env.lite.tmp.XXXXXXXX)
trap 'rm -f -- "$tmp"' EXIT
while IFS= read -r line || [[ -n $line ]]; do
  line=${line%$'\r'}
  case "$line" in
    MODEL_CREDENTIAL_ENCRYPTION_KEY=) value=$(openssl rand -hex 16); line+="$value";;
    BOOTSTRAP_ADMIN_PASSWORD=) value=$(openssl rand -hex 24); line+="Aa9$value";;
    JWT_SECRET=|RAG_ACCESS_TOKEN=|DB_PASSWORD=|REDIS_PASSWORD=) value=$(openssl rand -hex 32); line+="$value";;
  esac
  printf '%s\n' "$line"
done < .env.lite.example > "$tmp"
if [[ ${1:-} == --force ]]; then mv -f "$tmp" .env.lite; else ln "$tmp" .env.lite; fi
echo '请在 .env.lite 填写两组模型凭证，然后执行 docker compose --env-file .env.lite -f docker-compose.lite.yml up -d --build。'
