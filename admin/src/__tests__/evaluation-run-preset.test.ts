import { describe, expect, it } from 'vitest';
import { buildCreateRunPayload } from '@/components/admin/evaluation-runs-page';

describe('evaluation run preset', () => {
  it('普通模式使用质量优先预设生成业务参数', () => {
    const payload = buildCreateRunPayload({
      dataset_id: 1,
      baseline_profile: 'dense',
      candidate_profile: 'hybrid',
      preset: 'quality_first',
      advanced: false,
      profiles_json: '',
    });
    expect(payload.profiles).toHaveLength(2);
    expect(payload.gate_thresholds?.min_recall_delta).toBe(0.03);
  });
});
