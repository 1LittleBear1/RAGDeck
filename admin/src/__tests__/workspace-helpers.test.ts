import { describe, expect, it } from 'vitest';
import {
  calculateNextWorkspaceAction,
  classifyActionableError,
  mapDocumentLifecycleStatus,
  mapKnowledgeBaseAvailability,
} from '@/services/workspace/workspace.helpers';

describe('知识空间状态映射', () => {
  it('优先采用服务端知识库聚合状态', () => {
    expect(
      mapKnowledgeBaseAvailability({
        serverAvailability: 'ready',
        documents: [{ status: 'failed', chunkCount: 0 }],
        jobStatuses: ['dead'],
      })
    ).toBe('ready');
  });

  it.each([
    [{ documents: [], jobStatuses: [] }, 'empty'],
    [{ documents: [{ status: 'pending', chunkCount: 0 }], jobStatuses: ['pending'] }, 'processing'],
    [{ documents: [{ status: 'completed', chunkCount: 12 }], jobStatuses: ['completed'] }, 'ready'],
    [
      { documents: [{ status: 'completed', chunkCount: 12 }], jobStatuses: ['failed'] },
      'needs_attention',
    ],
  ] as const)('映射知识库事实 %#', (input, expected) => {
    expect(mapKnowledgeBaseAvailability(input)).toBe(expected);
  });

  it.each([
    [{ documentStatus: 'pending', chunkCount: 0 }, 'pending'],
    [{ documentStatus: 'processing', chunkCount: 0 }, 'processing'],
    [{ documentStatus: 'completed', chunkCount: 3 }, 'ready'],
    [{ documentStatus: 'failed', chunkCount: 0 }, 'failed'],
    [{ documentStatus: 'completed', chunkCount: 0 }, 'failed'],
    [{ documentStatus: 'completed', chunkCount: 3, jobStatus: 'retrying' }, 'processing'],
    [{ documentStatus: 'processing', chunkCount: 0, jobStatus: 'dead' }, 'failed'],
    [{ documentStatus: 'processing', chunkCount: 0, jobStatus: 'canceled' }, 'canceled'],
  ] as const)('映射文档生命周期 %#', (input, expected) => {
    expect(mapDocumentLifecycleStatus(input)).toBe(expected);
  });
});

describe('可行动错误分类', () => {
  it.each([
    [400, 'invalid_request', false],
    [401, 'unauthorized', false],
    [403, 'forbidden', false],
    [404, 'not_found', false],
    [409, 'conflict', true],
    [422, 'invalid_request', false],
    [429, 'rate_limited', true],
    [500, 'server_error', true],
  ] as const)('分类 HTTP %i 错误', (status, category, retryable) => {
    const result = classifyActionableError({
      response: { status, data: { message: `HTTP ${status}`, request_id: 'req-1' } },
    });

    expect(result).toMatchObject({ category, status, retryable, requestId: 'req-1' });
    expect(result.title).not.toBe('');
    expect(result.message).toBe(`HTTP ${status}`);
  });

  it('区分配额耗尽和普通限流', () => {
    expect(
      classifyActionableError({
        response: { status: 429, data: { message: 'quota exceeded' } },
      })
    ).toMatchObject({ category: 'quota_exceeded', retryable: false });
  });

  it('识别超时错误', () => {
    expect(classifyActionableError({ code: 'ECONNABORTED', message: 'timeout' })).toMatchObject({
      category: 'timeout',
      retryable: true,
    });
  });

  it('识别断网错误', () => {
    expect(
      classifyActionableError({ code: 'ERR_NETWORK', message: 'Network Error' })
    ).toMatchObject({
      category: 'network',
      retryable: true,
    });
  });
});

describe('知识空间下一步行动', () => {
  const readyFacts = {
    knowledgeBaseCount: 1,
    documentCount: 1,
    failedJobCount: 0,
    activeJobCount: 0,
    readyDocumentCount: 1,
    chatAvailable: true,
    hasCompletedQuestion: false,
    hasAgentKey: false,
  };

  it.each([
    [{ ...readyFacts, knowledgeBaseCount: 0 }, 'create_knowledge_base'],
    [{ ...readyFacts, documentCount: 0 }, 'upload_document'],
    [{ ...readyFacts, failedJobCount: 1, activeJobCount: 1 }, 'resolve_failed_job'],
    [{ ...readyFacts, activeJobCount: 1 }, 'view_processing'],
    [readyFacts, 'start_question'],
    [{ ...readyFacts, hasCompletedQuestion: true }, 'connect_agent'],
    [{ ...readyFacts, hasCompletedQuestion: true, hasAgentKey: true }, 'continue_knowledge_base'],
  ] as const)('按优先级计算唯一行动 %#', (facts, expected) => {
    expect(calculateNextWorkspaceAction(facts)).toBe(expected);
  });
});
