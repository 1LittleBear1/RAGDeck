import { describe, expect, it } from 'vitest';
import { formatGateCheckStatus } from '@/components/admin/evaluation-report-page';
import type { EvalGateCheck } from '@/types/kb';

function buildCheck(overrides: Partial<EvalGateCheck>): EvalGateCheck {
  return {
    name: 'recall_at_k_delta',
    actual: 0.1,
    expected: 0.08,
    passed: true,
    message: 'ok',
    ...overrides,
  };
}

describe('evaluation report metric semantics', () => {
  it('renders skipped checks as not applicable', () => {
    expect(formatGateCheckStatus(buildCheck({ status: 'skipped' }))).toEqual({
      color: 'default',
      label: '不适用',
    });
  });

  it('keeps backward compatibility when status is absent', () => {
    expect(formatGateCheckStatus(buildCheck({ passed: false }))).toEqual({
      color: 'error',
      label: '未通过',
    });
  });
});
