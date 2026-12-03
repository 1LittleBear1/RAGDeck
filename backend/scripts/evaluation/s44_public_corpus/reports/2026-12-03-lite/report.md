# L7 Retrieval Regression Report

- Run ID: ``
- Generated At: `2026-12-03 21:11:53`
- Dataset Size: `50`
- Dataset Version: `s44-public-v1`
- Profile Version: `s44-public-v1`
- Baseline: `L0_dense_only`
- Candidate: `L4_agentic_loop`

- Report Fusion Strategy: `rrf_v1`

## Conclusion

- Summary: 候选策略未通过离线质量门，不建议发布。
- Release Decision: `rejected`
- Regressions: `recall_at_k_delta, mrr_delta, ndcg_delta, citation_precision_delta, citation_recall_delta, p95_latency_regression_ratio, refusal_false_positive_rate`
- Next: 优先查看退化 Gate 项
- Next: 下钻失败样本与对应 Trace

## Metrics

| Strategy | Fusion | Recall@K | MRR | nDCG | Citation Target Recall | Chunk Purity | Self-contained | Parent Fill | Context Gain | P50(ms) | P95(ms) | Refusal Accuracy | False Refusal Rate |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| L0_dense_only | n/a | 0.9750 | 0.9458 | 0.9293 | 0.9750 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 113.97 | 156.42 | 0.0000 | 0.0000 |
| L1_hybrid_bm25 | rrf_v1(k=60) | 0.9750 | 0.9458 | 0.9293 | 0.9750 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 7.86 | 10.71 | 0.0000 | 0.0000 |
| L2_hybrid_rerank_profile | rrf_v1(k=60) | 0.9500 | 0.8750 | 0.8773 | 0.9500 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 258.42 | 260.89 | 1.0000 | 1.0000 |
| L3_pageindex_window | rrf_v1(k=60) | 0.9500 | 0.8750 | 0.8773 | 0.9500 | 0.0000 | 0.0000 | 0.0617 | 0.0000 | 280.86 | 292.91 | 1.0000 | 1.0000 |
| L4_agentic_loop | rrf_v1(k=60) | 0.9375 | 0.9208 | 0.9038 | 0.9375 | 0.0000 | 0.0000 | 0.0465 | 0.0000 | 1172.11 | 1343.87 | 0.9000 | 0.2000 |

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
- Recall@K Delta: `-0.0375`
- MRR Delta: `-0.0250`
- nDCG Delta: `-0.0255`
- Citation Target Recall Delta: `-0.0375`
- Citation Precision Delta: `-0.0100`
- Parent Fill Gain Delta: `0.0465`
- Contextual Recall Gain Delta: `0.0000`
- Chunk Purity Delta: `0.0000`
- Chunk Self-contained Rate Delta: `0.0000`
- Rewrite Gain Delta: `0.0000`
- Dense Hit Rate Delta: `0.0000`
- Sparse Hit Rate Delta: `1.0000`
- Dense Participation Delta: `0.0000`
- Sparse Participation Delta: `1.0000`
- Primary Dense Rate Delta: `-0.0160`
- Primary Sparse Rate Delta: `0.0160`
- Empty Rate Delta: `0.0000`
- Dense Route Contribution Delta: `-0.0309`
- Sparse Route Contribution Delta: `0.0309`
- Refusal False Positive Rate: `0.2000`
- Ingest P95 Delta: `0.00 ms` (`0.00%`)
- Avg Embedding Text Length Delta: `0.00`
- P95 Embedding Text Length Delta: `0.00`
- Avg Chunks Per Document Delta: `0.00`
- P95 Chunks Per Document Delta: `0.00`
- P95 Latency Delta: `1187.44 ms` (`759.12%`)

## Contribution

- `L1_hybrid_bm25` (rrf_v1) vs `L0_dense_only` (n/a): Recall `0.0000`, MRR `0.0000`, nDCG `0.0000`, Citation Target Recall `0.0000`, Chunk Purity `0.0000`, Self-contained `0.0000`, Dense/Sparse Hit `0.0000 / 1.0000`, Dense/Sparse Part. `0.0000 / 0.9800`, Primary Sparse `0.0000`, Empty `0.0000`, Ingest P95 `0.00 ms`, Query P95 `-145.71 ms`
- `L2_hybrid_rerank_profile` (rrf_v1) vs `L1_hybrid_bm25` (rrf_v1): Recall `-0.0250`, MRR `-0.0708`, nDCG `-0.0520`, Citation Target Recall `-0.0250`, Chunk Purity `0.0000`, Self-contained `0.0000`, Dense/Sparse Hit `0.0000 / 0.0000`, Dense/Sparse Part. `0.0000 / 0.0200`, Primary Sparse `0.1040`, Empty `0.0000`, Ingest P95 `0.00 ms`, Query P95 `250.18 ms`
- `L3_pageindex_window` (rrf_v1) vs `L2_hybrid_rerank_profile` (rrf_v1): Recall `0.0000`, MRR `0.0000`, nDCG `0.0000`, Citation Target Recall `0.0000`, Chunk Purity `0.0000`, Self-contained `0.0000`, Dense/Sparse Hit `0.0000 / 0.0000`, Dense/Sparse Part. `0.0000 / 0.0000`, Primary Sparse `-0.0680`, Empty `0.0000`, Ingest P95 `0.00 ms`, Query P95 `32.02 ms`
- `L4_agentic_loop` (rrf_v1) vs `L3_pageindex_window` (rrf_v1): Recall `-0.0125`, MRR `0.0458`, nDCG `0.0265`, Citation Target Recall `-0.0125`, Chunk Purity `0.0000`, Self-contained `0.0000`, Dense/Sparse Hit `0.0000 / 0.0000`, Dense/Sparse Part. `0.0000 / 0.0000`, Primary Sparse `-0.0200`, Empty `0.0000`, Ingest P95 `0.00 ms`, Query P95 `1050.95 ms`

## Bucket Breakdown（五桶消融明细）

| Bucket | Strategy | Case Count | Recall@K | MRR | nDCG | Refusal Acc | False Refusal | Metadata Violation | P95(ms) |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| exact_term | L0_dense_only | 10 | 1.0000 | 1.0000 | 1.0000 | — | 0.0000 | — | 155.38 |
| semantic_paraphrase | L0_dense_only | 10 | 1.0000 | 0.7833 | 0.8393 | — | 0.0000 | — | 145.47 |
| cross_section_exception | L0_dense_only | 10 | 0.9500 | 1.0000 | 0.9490 | — | 0.0000 | — | 159.13 |
| multi_doc_compare | L0_dense_only | 10 | 0.9500 | 1.0000 | 0.9287 | — | 0.0000 | — | 151.46 |
| out_of_domain_refusal | L0_dense_only | 10 | — | — | — | 0.0000 | — | — | 167.56 |
| exact_term | L1_hybrid_bm25 | 10 | 1.0000 | 1.0000 | 1.0000 | — | 0.0000 | — | 9.80 |
| semantic_paraphrase | L1_hybrid_bm25 | 10 | 1.0000 | 0.7833 | 0.8393 | — | 0.0000 | — | 9.07 |
| cross_section_exception | L1_hybrid_bm25 | 10 | 0.9500 | 1.0000 | 0.9490 | — | 0.0000 | — | 9.11 |
| multi_doc_compare | L1_hybrid_bm25 | 10 | 0.9500 | 1.0000 | 0.9287 | — | 0.0000 | — | 25.03 |
| out_of_domain_refusal | L1_hybrid_bm25 | 10 | — | — | — | 0.0000 | — | — | 10.26 |
| exact_term | L2_hybrid_rerank_profile | 10 | 1.0000 | 0.8833 | 0.9131 | — | 1.0000 | — | 260.62 |
| semantic_paraphrase | L2_hybrid_rerank_profile | 10 | 0.9000 | 0.7167 | 0.7631 | — | 1.0000 | — | 262.24 |
| cross_section_exception | L2_hybrid_rerank_profile | 10 | 0.9500 | 0.9500 | 0.9226 | — | 1.0000 | — | 260.61 |
| multi_doc_compare | L2_hybrid_rerank_profile | 10 | 0.9500 | 0.9500 | 0.9104 | — | 1.0000 | — | 265.64 |
| out_of_domain_refusal | L2_hybrid_rerank_profile | 10 | — | — | — | 1.0000 | — | — | 260.32 |
| exact_term | L3_pageindex_window | 10 | 1.0000 | 0.8833 | 0.9131 | — | 1.0000 | — | 301.25 |
| semantic_paraphrase | L3_pageindex_window | 10 | 0.9000 | 0.7167 | 0.7631 | — | 1.0000 | — | 286.43 |
| cross_section_exception | L3_pageindex_window | 10 | 0.9500 | 0.9500 | 0.9226 | — | 1.0000 | — | 287.14 |
| multi_doc_compare | L3_pageindex_window | 10 | 0.9500 | 0.9500 | 0.9104 | — | 1.0000 | — | 299.48 |
| out_of_domain_refusal | L3_pageindex_window | 10 | — | — | — | 1.0000 | — | — | 286.72 |
| exact_term | L4_agentic_loop | 10 | 1.0000 | 0.9333 | 0.9500 | — | 0.0000 | — | 1293.69 |
| semantic_paraphrase | L4_agentic_loop | 10 | 0.9000 | 0.7500 | 0.7893 | — | 0.3000 | — | 1323.17 |
| cross_section_exception | L4_agentic_loop | 10 | 0.9500 | 1.0000 | 0.9613 | — | 0.2000 | — | 1343.87 |
| multi_doc_compare | L4_agentic_loop | 10 | 0.9000 | 1.0000 | 0.9146 | — | 0.3000 | — | 1477.77 |
| out_of_domain_refusal | L4_agentic_loop | 10 | — | — | — | 0.9000 | — | — | 1377.59 |

## Cross-Chunk Window Expansion（跨切片窗口扩读对照）

| Strategy | Case Count | 单切片 TopK | 前后各一片 | 平均新增字符 |
|---|---:|---:|---:|---:|
| L0_dense_only | 0 | 0.0000 | 0.0000 | 0.0 |
| L1_hybrid_bm25 | 0 | 0.0000 | 0.0000 | 0.0 |
| L2_hybrid_rerank_profile | 0 | 0.0000 | 0.0000 | 0.0 |
| L3_pageindex_window | 10 | 0.9500 | 0.9500 | 25.5 |
| L4_agentic_loop | 10 | 0.9500 | 0.9500 | 19.1 |

## Gate

- Passed: `false`
- [FAIL] recall_at_k_delta: actual=`-0.0375` expected=`-0.0100` candidate recall gain must stay above threshold
- [FAIL] mrr_delta: actual=`-0.0250` expected=`0.0000` candidate MRR must not regress below threshold
- [FAIL] ndcg_delta: actual=`-0.0255` expected=`0.0000` candidate nDCG must not regress below threshold
- [FAIL] citation_precision_delta: actual=`-0.0100` expected=`0.0000` candidate citation precision must not regress below threshold
- [FAIL] citation_recall_delta: actual=`-0.0375` expected=`0.0000` candidate citation target recall must not regress below threshold
- [PASS] contextual_recall_gain_delta: actual=`0.0000` expected=`0.0000` candidate contextual recall gain must not regress below threshold
- [PASS] chunk_purity_delta: actual=`0.0000` expected=`0.0000` candidate chunk purity must not regress below threshold
- [PASS] chunk_self_contained_rate_delta: actual=`0.0000` expected=`0.0000` candidate chunk self-contained rate must not regress below threshold
- [PASS] parent_fill_gain_delta: actual=`0.0465` expected=`0.0000` candidate parent fill gain must not regress below threshold
- [FAIL] p95_latency_regression_ratio: actual=`7.5912` expected=`0.2000` candidate P95 regression ratio must stay within threshold
- [FAIL] refusal_false_positive_rate: actual=`0.2000` expected=`0.0500` candidate refusal false positive rate must stay within threshold
