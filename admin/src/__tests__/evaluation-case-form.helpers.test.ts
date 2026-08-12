import { describe, expect, it } from 'vitest';
import { buildCreateEvalCasePayload } from '@/components/admin/evaluation-case-form.helpers';

describe('buildCreateEvalCasePayload', () => {
  it('将普通用户填写的业务字段转换为冻结的样本契约', () => {
    expect(
      buildCreateEvalCasePayload({
        case_key: ' faq-login-001 ',
        query: ' 如何登录？ ',
        top_k: 5,
        query_type: 'factual',
        tags_text: '核心, 登录',
        relevant_ids_text: 'doc-1\nchunk-2',
        citation_targets: [{ file_name: ' login.md ', document_id: 12, chunk_id: ' chunk-1 ' }, {}],
      })
    ).toEqual({
      case_key: 'faq-login-001',
      query: '如何登录？',
      top_k: 5,
      relevant_ids: ['doc-1', 'chunk-2'],
      citation_targets: [{ file_name: 'login.md', document_id: 12, chunk_id: 'chunk-1' }],
      query_type: 'factual',
      tags: ['核心', '登录'],
      kb_ids: [],
      collection: undefined,
      notes: undefined,
    });
  });

  it('保留高级 JSON 入口并与结构化引用来源合并', () => {
    const payload = buildCreateEvalCasePayload({
      case_key: 'case-2',
      query: '退款规则',
      top_k: 3,
      kb_ids_text: '1, 2',
      collection: ' refund_docs ',
      citation_targets: [{ file_name: 'refund.md' }],
      citation_targets_json: '[{"document_id":8,"chunk_id":"chunk-8"}]',
    });

    expect(payload.kb_ids).toEqual([1, 2]);
    expect(payload.collection).toBe('refund_docs');
    expect(payload.citation_targets).toEqual([
      { file_name: 'refund.md' },
      { document_id: 8, chunk_id: 'chunk-8' },
    ]);
  });

  it('拒绝高级入口中的非法 JSON', () => {
    expect(() =>
      buildCreateEvalCasePayload({
        case_key: 'case-3',
        query: '测试',
        top_k: 5,
        citation_targets_json: '{invalid}',
      })
    ).toThrow('Citation Targets JSON 解析失败');
  });
});
