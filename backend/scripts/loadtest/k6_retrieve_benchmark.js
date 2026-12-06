import http from 'k6/http';
import { check } from 'k6';
import { Rate, Trend } from 'k6/metrics';

const failures = new Rate('retrieve_failures');
const timing = {};
for (const key of ['auth_ms', 'embed_ms', 'dense_ms', 'sparse_ms', 'rerank_ms', 'total_ms']) {
  timing[key] = new Trend('retrieve_' + key, true);
}
const base = (__ENV.RAG_URL || 'http://127.0.0.1:8899').replace(/\/$/, '');
const key = __ENV.RAG_API_KEY;
const kbIDs = (__ENV.KB_IDS || '').split(',').map(Number);
if (!key || !kbIDs.every(id => Number.isSafeInteger(id) && id > 0)) {
  throw new Error('需要 RAG_API_KEY 和逗号分隔的 KB_IDS');
}
const payload = JSON.stringify({
  query: __ENV.QUERY || '查询电池保修期限',
  kb_ids: kbIDs,
  strategy_profile: __ENV.STRATEGY_PROFILE || 'standard',
});
const scenarios = {};
const thresholds = {};
let offset = 0;
function phase(name, spec, measured) {
  const match = /^(\d+):(\d+)(s|m)$/.exec(spec.trim());
  if (!match) throw new Error('阶梯应为 并发:时长，例如 10:2m');
  const vus = Number(match[1]);
  const seconds = Number(match[2]) * (match[3] === 'm' ? 60 : 1);
  if (vus < 1 || vus > 256 || seconds < 1) throw new Error('阶梯超出范围');
  scenarios[name] = { executor: 'constant-vus', vus, duration: seconds + 's',
    startTime: offset + 's', gracefulStop: '10s' };
  if (measured) {
    thresholds['http_req_duration{scenario:' + name + '}'] = [
      'p(95)<' + (__ENV.P95_MS || 650), 'p(99)<' + (__ENV.P99_MS || 1200),
    ];
    thresholds['retrieve_failures{scenario:' + name + '}'] = ['rate<=' + (__ENV.MAX_ERROR_RATE || '0.005')];
  }
  // 留出请求排空时间，防止上一档在下一档继续施压。
  offset += seconds + 10;
}
phase('warmup', __ENV.WARMUP || '5:30s', false);
(__ENV.STAGES || '10:2m,25:2m,50:2m,80:30s').split(',').forEach((s, i) => phase('steady_' + i, s, true));
export const options = { scenarios, thresholds, summaryTrendStats: ['avg', 'p(50)', 'p(95)', 'p(99)'] };

export default function () {
  const res = http.post(base + '/v1/retrieve', payload, { redirects: 0, timeout: '10s',
    headers: { Authorization: 'Bearer ' + key, 'Content-Type': 'application/json', 'X-RAG-Timing': '1' } });
  const ok = check(res, { '成功返回分段耗时': r => {
    if (r.status !== 200) return false;
    try {
      const body = r.json();
      if (body.code !== 200) return false;
      const values = body.data.meta.stage_latencies_ms;
      if (!Object.keys(timing).every(k => Number.isFinite(values[k]) && values[k] >= 0)) return false;
      for (const k of Object.keys(timing)) timing[k].add(values[k]);
      return true;
    }
    catch { return false; }
  } });
  failures.add(!ok);
}
export function handleSummary(data) {
  const path = __ENV.SUMMARY_JSON || 'k6-retrieve-summary.json';
  return { [path]: JSON.stringify(data, null, 2), stdout: '汇总已保存到 ' + path + '\n' };
}
