#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
skip=0
case "${1:-}" in '') ;; --skip-ingest) skip=1;; *) echo '参数无效' >&2; exit 2;; esac
# 只读取所需键值，避免把配置文件当作脚本执行。
setting() { local k=$1 v; v=$(sed -n "s/^$k=//p" .env.lite | tr -d '\r'); printf %s "${!k:-${v:-${2:-}}}"; }
rag="http://127.0.0.1:$(setting LITE_RAG_PORT 8899)"
mcp="http://127.0.0.1:$(setting LITE_MCP_PORT 8898)"
admin="http://127.0.0.1:$(setting LITE_ADMIN_PORT 3003)"
timeout=${LITE_TIMEOUT_SEC:-180}
step=0
states=(未执行 未执行 未执行 未执行 未执行)
names=(健康 认证 入库 溯源 MCP)
summary() { local rc=$? i; if ((rc)); then states[$step]=FAIL; fi; for i in 0 1 2 3 4; do printf '[%s] %s\n' "${states[$i]}" "${names[$i]}"; done; }
trap summary EXIT
command -v jq >/dev/null || { echo '请安装 jq' >&2; exit 1; }
end=$((SECONDS+timeout))
for url in "$rag/healthz" "$mcp/healthz" "$admin"; do
    until curl -fsSL --max-time 3 "$url" >/dev/null 2>&1; do
        ((SECONDS<end)) || exit 1; echo "等待 $url"; sleep 2
    done
done
states[0]=PASS;step=1
auth=()
api() { local route=$1; shift; curl -fsS --max-time 15 "${auth[@]}" "$rag$route" "$@" | jq -ce 'if .code==200 then .data else error("管理接口失败") end'; }
payload=$(jq -nc --arg email "$(setting BOOTSTRAP_ADMIN_EMAIL)" --arg password "$(setting BOOTSTRAP_ADMIN_PASSWORD)" '{$email,$password}')
token=$(printf %s "$payload" | api /v1/auth/login -H 'Content-Type: application/json' --data-binary @- | jq -er '.access_token|select(length>0)')
auth=(-H "Authorization: Bearer $token")
api /v1/auth/me >/dev/null
states[1]=PASS
if ((skip)); then states[2]=SKIP;states[3]=SKIP
else
    step=2; page=1; kb=''
    while :; do
        list=$(api "/api/admin/kb/bases?page=$page&page_size=100")
        kb=$(jq -r '[.items[]?|select(.name=="RAGDeck-Lite-Smoke")|.id][0] // empty' <<<"$list")
        [[ -z $kb ]] && ((page*100 < $(jq -r '.total' <<<"$list"))) || break
        page=$((page+1))
    done
    if [[ -z $kb ]]; then kb=$(api /api/admin/kb/bases -H 'Content-Type: application/json' -d '{"name":"RAGDeck-Lite-Smoke"}' | jq -er '.id'); fi
    doc=$(api /api/admin/kb/documents/upload -F "kb_id=$kb" -F 'file=@backend/scripts/evaluation/s44_public_corpus/docs/入驻与签收.md' | jq -er '.document_id')
    end=$((SECONDS+timeout))
    while :; do
        state=$(api "/api/admin/kb/documents?kb_id=$kb&page_size=100" | jq -r --arg id "$doc" '[.items[]?|select((.id|tostring)==$id)|.status][0] // ""')
        [[ $state == completed ]] && break
        [[ $state != failed ]] && ((SECONDS<end)) || exit 1; sleep 2
    done
    states[2]=PASS;step=3
    # 已完成入库的集合在重建后可能仍在加载，只重试无写入副作用的检索请求。
    api /api/admin/kb/retrieve --retry 4 --retry-delay 2 --retry-max-time 20 -H 'Content-Type: application/json' -d "$(jq -nc --argjson k "$kb" '{query:"签收凭单 RC-17 要保留多久？",kb_ids:[$k],top_k:5,strategy_profile:"deep_study",retrieval_mode:"fast",enable_tree_navigation:false}')" | jq -e --argjson d "$doc" --argjson k "$kb" 'any(.items[]?; (.content|length)>0 and (.citation.chunk_id|length)>0 and .citation.document_id==$d and .citation.kb_id==$k)' >/dev/null
    states[3]=PASS
fi
step=4
rpc() { curl -fsS --max-time 10 "${auth[@]}" -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' "$mcp/mcp" --data-binary "$1"; }
version=$(rpc '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"lite-smoke","version":"1"}}}' | jq -er 'select(.id==1)|.result.protocolVersion')
auth+=(-H "MCP-Protocol-Version: $version")
rpc '{"jsonrpc":"2.0","method":"notifications/initialized"}' >/dev/null
rpc '{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}' | jq -e 'select(.id==2)|[.result.tools[].name] as $t | (["list_knowledge_bases","retrieve_knowledge","get_document_outline","read_chunk_context","ingest_note_or_url"] - $t)==[]' >/dev/null
states[4]=PASS
