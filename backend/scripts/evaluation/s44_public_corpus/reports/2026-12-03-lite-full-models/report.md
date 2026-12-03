# L7 Retrieval Regression Report

- Run ID: ``
- Generated At: `2026-12-03 21:50:36`
- Dataset Size: `50`
- Dataset Version: `s44-public-v1`
- Profile Version: `s44-public-v1`
- Baseline: `L0_dense_only`
- Candidate: `L4_agentic_loop`

- Report Fusion Strategy: `rrf_v1`

## Conclusion

- Summary: 候选策略未通过离线质量门，不建议发布。
- Release Decision: `rejected`
- Regressions: `p95_latency_regression_ratio, refusal_false_positive_rate`
- Next: 优先查看退化 Gate 项
- Next: 下钻失败样本与对应 Trace

## Metrics

| Strategy | Fusion | Recall@K | MRR | nDCG | Citation Target Recall | Chunk Purity | Self-contained | Parent Fill | Context Gain | P50(ms) | P95(ms) | Refusal Accuracy | False Refusal Rate |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| L0_dense_only | n/a | 0.9750 | 0.9583 | 0.9385 | 0.9750 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 130.27 | 226.57 | 0.0000 | 0.0000 |
| L1_hybrid_bm25 | rrf_v1(k=60) | 0.9750 | 0.9583 | 0.9385 | 0.9750 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 9.18 | 13.52 | 0.0000 | 0.0000 |
| L2_hybrid_rerank_profile | rrf_v1(k=60) | 1.0000 | 0.9625 | 0.9632 | 1.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 290.85 | 412.51 | 1.0000 | 0.8250 |
| L3_pageindex_window | rrf_v1(k=60) | 1.0000 | 0.9625 | 0.9632 | 1.0000 | 0.0000 | 0.0000 | 0.0063 | 0.0000 | 3518.72 | 4525.98 | 1.0000 | 0.2250 |
| L4_agentic_loop | rrf_v1(k=60) | 0.9875 | 0.9625 | 0.9516 | 0.9875 | 0.0000 | 0.0000 | 0.0063 | 0.0000 | 7823.89 | 12286.76 | 1.0000 | 0.2750 |

## Chunking Stats

| Strategy | Avg Embedding Len | P95 Embedding Len | Avg Chunks/Doc | P95 Chunks/Doc | Ingest P95(ms) |
| --- | ---: | ---: | ---: | ---: | ---: |
| L0_dense_only | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 |
| L1_hybrid_bm25 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 |
| L2_hybrid_rerank_profile | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 |
| L3_pageindex_window | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 |
| L4_agentic_loop | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 |

## Baseline vs Candidate

- Fusion Strategy: `` -> `rrf_v1`
- Recall@K Delta: `0.0125`
- MRR Delta: `0.0042`
- nDCG Delta: `0.0131`
- Citation Target Recall Delta: `0.0125`
- Citation Precision Delta: `0.0075`
- Parent Fill Gain Delta: `0.0063`
- Contextual Recall Gain Delta: `0.0000`
- Chunk Purity Delta: `0.0000`
- Chunk Self-contained Rate Delta: `0.0000`
- Rewrite Gain Delta: `0.0000`
- Dense Hit Rate Delta: `0.0000`
- Sparse Hit Rate Delta: `1.0000`
- Dense Participation Delta: `0.0000`
- Sparse Participation Delta: `1.0000`
- Primary Dense Rate Delta: `-0.1360`
- Primary Sparse Rate Delta: `0.0000`
- Empty Rate Delta: `0.0000`
- Dense Route Contribution Delta: `0.0000`
- Sparse Route Contribution Delta: `0.0000`
- Refusal False Positive Rate: `0.2750`
- Ingest P95 Delta: `0.00 ms` (`0.00%`)
- Avg Embedding Text Length Delta: `0.00`
- P95 Embedding Text Length Delta: `0.00`
- Avg Chunks Per Document Delta: `0.00`
- P95 Chunks Per Document Delta: `0.00`
- P95 Latency Delta: `12060.19 ms` (`5322.85%`)

## Contribution

- `L1_hybrid_bm25` (rrf_v1) vs `L0_dense_only` (n/a): Recall `0.0000`, MRR `0.0000`, nDCG `0.0000`, Citation Target Recall `0.0000`, Chunk Purity `0.0000`, Self-contained `0.0000`, Dense/Sparse Hit `0.0000 / 1.0000`, Dense/Sparse Part. `0.0000 / 0.9800`, Primary Sparse `0.0000`, Empty `0.0000`, Ingest P95 `0.00 ms`, Query P95 `-213.06 ms`
- `L2_hybrid_rerank_profile` (rrf_v1) vs `L1_hybrid_bm25` (rrf_v1): Recall `0.0250`, MRR `0.0042`, nDCG `0.0247`, Citation Target Recall `0.0250`, Chunk Purity `0.0000`, Self-contained `0.0000`, Dense/Sparse Hit `0.0000 / 0.0000`, Dense/Sparse Part. `0.0000 / 0.0200`, Primary Sparse `0.0360`, Empty `0.0000`, Ingest P95 `0.00 ms`, Query P95 `398.99 ms`
- `L3_pageindex_window` (rrf_v1) vs `L2_hybrid_rerank_profile` (rrf_v1): Recall `0.0000`, MRR `0.0000`, nDCG `0.0000`, Citation Target Recall `0.0000`, Chunk Purity `0.0000`, Self-contained `0.0000`, Dense/Sparse Hit `0.0000 / 0.0000`, Dense/Sparse Part. `0.0000 / 0.0000`, Primary Sparse `-0.0360`, Empty `0.0000`, Ingest P95 `0.00 ms`, Query P95 `4113.47 ms`
- `L4_agentic_loop` (rrf_v1) vs `L3_pageindex_window` (rrf_v1): Recall `-0.0125`, MRR `0.0000`, nDCG `-0.0117`, Citation Target Recall `-0.0125`, Chunk Purity `0.0000`, Self-contained `0.0000`, Dense/Sparse Hit `0.0000 / 0.0000`, Dense/Sparse Part. `0.0000 / 0.0000`, Primary Sparse `0.0000`, Empty `0.0000`, Ingest P95 `0.00 ms`, Query P95 `7760.79 ms`

## Bucket Breakdown（五桶消融明细）

| Bucket | Strategy | Case Count | Recall@K | MRR | nDCG | Refusal Acc | False Refusal | Metadata Violation | P95(ms) |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| exact_term | L0_dense_only | 10 | 1.0000 | 1.0000 | 1.0000 | — | 0.0000 | — | 213.51 |
| semantic_paraphrase | L0_dense_only | 10 | 1.0000 | 0.8333 | 0.8762 | — | 0.0000 | — | 226.57 |
| cross_section_exception | L0_dense_only | 10 | 0.9500 | 1.0000 | 0.9490 | — | 0.0000 | — | 235.30 |
| multi_doc_compare | L0_dense_only | 10 | 0.9500 | 1.0000 | 0.9287 | — | 0.0000 | — | 195.68 |
| out_of_domain_refusal | L0_dense_only | 10 | — | — | — | 0.0000 | — | — | 248.04 |
| exact_term | L1_hybrid_bm25 | 10 | 1.0000 | 1.0000 | 1.0000 | — | 0.0000 | — | 13.52 |
| semantic_paraphrase | L1_hybrid_bm25 | 10 | 1.0000 | 0.8333 | 0.8762 | — | 0.0000 | — | 15.12 |
| cross_section_exception | L1_hybrid_bm25 | 10 | 0.9500 | 1.0000 | 0.9490 | — | 0.0000 | — | 22.05 |
| multi_doc_compare | L1_hybrid_bm25 | 10 | 0.9500 | 1.0000 | 0.9287 | — | 0.0000 | — | 13.01 |
| out_of_domain_refusal | L1_hybrid_bm25 | 10 | — | — | — | 0.0000 | — | — | 11.30 |
| exact_term | L2_hybrid_rerank_profile | 10 | 1.0000 | 1.0000 | 1.0000 | — | 1.0000 | — | 366.91 |
| semantic_paraphrase | L2_hybrid_rerank_profile | 10 | 1.0000 | 0.8500 | 0.8893 | — | 0.9000 | — | 425.84 |
| cross_section_exception | L2_hybrid_rerank_profile | 10 | 1.0000 | 1.0000 | 1.0000 | — | 0.7000 | — | 493.32 |
| multi_doc_compare | L2_hybrid_rerank_profile | 10 | 1.0000 | 1.0000 | 0.9636 | — | 0.7000 | — | 299.69 |
| out_of_domain_refusal | L2_hybrid_rerank_profile | 10 | — | — | — | 1.0000 | — | — | 394.93 |
| exact_term | L3_pageindex_window | 10 | 1.0000 | 1.0000 | 1.0000 | — | 0.0000 | — | 4459.82 |
| semantic_paraphrase | L3_pageindex_window | 10 | 1.0000 | 0.8500 | 0.8893 | — | 0.3000 | — | 4480.93 |
| cross_section_exception | L3_pageindex_window | 10 | 1.0000 | 1.0000 | 1.0000 | — | 0.3000 | — | 4525.98 |
| multi_doc_compare | L3_pageindex_window | 10 | 1.0000 | 1.0000 | 0.9636 | — | 0.3000 | — | 4614.49 |
| out_of_domain_refusal | L3_pageindex_window | 10 | — | — | — | 1.0000 | — | — | 3518.72 |
| exact_term | L4_agentic_loop | 10 | 1.0000 | 1.0000 | 1.0000 | — | 0.1000 | — | 4519.23 |
| semantic_paraphrase | L4_agentic_loop | 10 | 1.0000 | 0.8500 | 0.8893 | — | 0.3000 | — | 12672.66 |
| cross_section_exception | L4_agentic_loop | 10 | 1.0000 | 1.0000 | 0.9920 | — | 0.4000 | — | 11083.34 |
| multi_doc_compare | L4_agentic_loop | 10 | 0.9500 | 1.0000 | 0.9250 | — | 0.3000 | — | 12551.33 |
| out_of_domain_refusal | L4_agentic_loop | 10 | — | — | — | 1.0000 | — | — | 11131.25 |

## Cross-Chunk Window Expansion（跨切片窗口扩读对照）

| Strategy | Case Count | 单切片 TopK | 前后各一片 | 平均新增字符 |
|---|---:|---:|---:|---:|
| L0_dense_only | 0 | 0.0000 | 0.0000 | 0.0 |
| L1_hybrid_bm25 | 0 | 0.0000 | 0.0000 | 0.0 |
| L2_hybrid_rerank_profile | 0 | 0.0000 | 0.0000 | 0.0 |
| L3_pageindex_window | 10 | 1.0000 | 1.0000 | 22.9 |
| L4_agentic_loop | 10 | 1.0000 | 1.0000 | 19.4 |

## Gate

- Passed: `false`
- [PASS] recall_at_k_delta: actual=`0.0125` expected=`-0.0100` candidate recall gain must stay above threshold
- [PASS] mrr_delta: actual=`0.0042` expected=`0.0000` candidate MRR must not regress below threshold
- [PASS] ndcg_delta: actual=`0.0131` expected=`0.0000` candidate nDCG must not regress below threshold
- [PASS] citation_precision_delta: actual=`0.0075` expected=`0.0000` candidate citation precision must not regress below threshold
- [PASS] citation_recall_delta: actual=`0.0125` expected=`0.0000` candidate citation target recall must not regress below threshold
- [PASS] contextual_recall_gain_delta: actual=`0.0000` expected=`0.0000` candidate contextual recall gain must not regress below threshold
- [PASS] chunk_purity_delta: actual=`0.0000` expected=`0.0000` candidate chunk purity must not regress below threshold
- [PASS] chunk_self_contained_rate_delta: actual=`0.0000` expected=`0.0000` candidate chunk self-contained rate must not regress below threshold
- [PASS] parent_fill_gain_delta: actual=`0.0063` expected=`0.0000` candidate parent fill gain must not regress below threshold
- [FAIL] p95_latency_regression_ratio: actual=`53.2285` expected=`0.2000` candidate P95 regression ratio must stay within threshold
- [FAIL] refusal_false_positive_rate: actual=`0.2750` expected=`0.0500` candidate refusal false positive rate must stay within threshold
