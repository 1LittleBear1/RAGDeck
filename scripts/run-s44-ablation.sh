#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../backend"
config=config.yaml;output=runtime/s44/report;envfile=../.env.lite;dataset='';url='';dry=0
while (($#)); do
    case "$1" in
        --dry-run) dry=1;shift;;
        --config) config=$2;shift 2;; --output) output=$2;shift 2;;
        --env-file) envfile=$2;shift 2;; --mapped-dataset) dataset=$2;shift 2;;
        --import-url) url=$2;shift 2;; *) echo "未知选项 $1" >&2; exit 2;;
    esac
done
dir=scripts/evaluation/s44_public_corpus
check=(go run ./cmd/eval-dataset-check -corpus-dir "$dir" -dataset "$dir/dataset_s44_public_50.json")
"${check[@]}"
if ((dry)); then
    go test -count=1 ./cmd/retrieval-eval -run '^TestS44PublicCorpusAndReports$'
    echo '校验完成。未访问模型或写入知识库。'; exit 0
fi
if [[ -f $envfile ]]; then
    while IFS= read -r line || [[ -n $line ]]; do
        line=${line%$'\r'}
        if [[ $line =~ ^([A-Z_0-9]+)=(.*)$ ]]; then
            key=${BASH_REMATCH[1]};value=${BASH_REMATCH[2]}; [[ -n ${!key:-} ]] || export "$key=$value"
        fi
    done < "$envfile"
fi
export DB_HOST=${DB_HOST:-127.0.0.1} DB_PORT=${DB_PORT:-${LITE_MYSQL_PORT:-3308}} DB_NAME=${DB_NAME:-ragdeck} DB_USER=${DB_USER:-root} MILVUS_ADDRESS=${MILVUS_ADDRESS:-127.0.0.1:${LITE_MILVUS_PORT:-19531}}
mkdir -p "$(dirname "$output")"
if [[ -z $dataset ]]; then
    url=${url:-http://127.0.0.1:${LITE_RAG_PORT:-8899}}
    for i in 1 2 3; do for key in TENANT_ID KB_ID API_KEY COLLECTION; do
        src=S44_${i}_$key; [[ -n ${!src:-} ]] || { echo "缺少 $src，请参见语料 README" >&2; exit 1; }
        export "S24_${i}_$key=${!src}"
    done; done
    dataset="$output.mapped.json"
    "${check[@]}" -import-demo "$url" -mapped "$dataset" -config "$config"
fi
go run ./cmd/retrieval-eval -s44 -dataset "$dataset" -config "$config" -output "$output"
