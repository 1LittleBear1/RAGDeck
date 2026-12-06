import { describe, expect, it } from 'vitest';
import fs from 'node:fs';
import path from 'node:path';

const ROOT = path.resolve(process.cwd(), 'src', 'components', 'admin');
const SOURCE_ROOT = path.resolve(process.cwd(), 'src');
const TARGET_FILES = [
  'admin-shell.tsx',
  'dashboard-page.tsx',
  'knowledge-bases-page.tsx',
  'knowledge-base-detail-page.tsx',
  'create-knowledge-base-modal.tsx',
  'retrieval-lab-page.tsx',
  'retrieval-debug-page.tsx',
  'retrieval-logs-page.tsx',
  'ingest-logs-page.tsx',
  'quality-monitor-page.tsx',
  'evaluation-datasets-page.tsx',
  'evaluation-runs-page.tsx',
  'evaluation-report-page.tsx',
  'strategy-center-page.tsx',
  'cost-ops-cost-page.tsx',
  'audit-page.tsx',
  'alerts-page.tsx',
  'weekly-reports-page.tsx',
];

const FORBIDDEN_PATTERNS = [
  /Phase 3/i,
  /Phase 4/i,
  /\bP3\b/,
  /\bP4\b/,
  /Feature Flags/,
  /Contract gap/,
  /阻塞验收/,
];

const MISLEADING_PATTERNS = [
  /上传成功(?:，|,|后)?(?:即可|就能|已)?(?:完成|可提问|可问答)/,
  /(?:检索片段|召回片段)(?:就是|等于|即为)(?:最终)?答案/,
  /(?:API Key|完整 Key|密钥)(?:会|将|已)?(?:永久|持久化)?保存到(?:本地|浏览器|localStorage|sessionStorage)/i,
  /(?:刷新|离开页面|下次登录)后(?:仍可|可以)(?:查看|恢复)(?:完整 )?(?:API Key|Key|密钥)/i,
];

/** 日常用户侧页面禁止回流旧版 GPT 官话与开发自白文案。 */
const DAILY_JARGON_PATTERNS = [
  /RetrievalOps/,
  /后端会继续校验密码强度/,
  /这一步不会把 token 或 API Key 写入页面 URL/,
  /按四步完成知识库准备；当前只标记真实完成状态/,
  /第一版不会持久化对话/,
];

const COPY_GUARD_PATHS = [
  path.join(SOURCE_ROOT, 'components', 'auth'),
  path.join(SOURCE_ROOT, 'components', 'workspace'),
  path.join(SOURCE_ROOT, 'components', 'knowledge'),
  path.join(SOURCE_ROOT, 'components', 'integrations'),
  path.join(SOURCE_ROOT, 'components', 'settings'),
  path.join(SOURCE_ROOT, 'components', 'share'),
  path.join(SOURCE_ROOT, 'components', 'theme'),
  path.join(SOURCE_ROOT, 'app', '(auth)'),
];

function collectSourceFiles(targetPath: string): string[] {
  return fs.readdirSync(targetPath, { withFileTypes: true }).flatMap((entry) => {
    const absolutePath = path.join(targetPath, entry.name);
    if (entry.isDirectory()) {
      return collectSourceFiles(absolutePath);
    }
    return /\.(?:ts|tsx)$/.test(entry.name) ? [absolutePath] : [];
  });
}

function readTargetFiles() {
  return TARGET_FILES.map((fileName) => {
    const absolutePath = path.join(ROOT, fileName);
    return {
      fileName,
      content: fs.readFileSync(absolutePath, 'utf8'),
    };
  });
}

describe('admin UI copy guard', () => {
  it('does not expose internal stage or acceptance vocabulary in key admin pages', () => {
    const violations = readTargetFiles().flatMap(({ fileName, content }) =>
      FORBIDDEN_PATTERNS.filter((pattern) => pattern.test(content)).map((pattern) => ({
        fileName,
        pattern: pattern.toString(),
      }))
    );

    expect(violations).toEqual([]);
  });

  it('does not regress to misleading ingestion, answer, or API Key copy', () => {
    const violations = COPY_GUARD_PATHS.flatMap(collectSourceFiles).flatMap((absolutePath) => {
      const content = fs.readFileSync(absolutePath, 'utf8');
      return MISLEADING_PATTERNS.filter((pattern) => pattern.test(content)).map((pattern) => ({
        fileName: path.relative(SOURCE_ROOT, absolutePath),
        pattern: pattern.toString(),
      }));
    });

    expect(violations).toEqual([]);
  });

  it('does not regress to developer jargon or GPT boilerplate in daily user-facing pages', () => {
    const violations = COPY_GUARD_PATHS.flatMap(collectSourceFiles).flatMap((absolutePath) => {
      const content = fs.readFileSync(absolutePath, 'utf8');
      return DAILY_JARGON_PATTERNS.filter((pattern) => pattern.test(content)).map((pattern) => ({
        fileName: path.relative(SOURCE_ROOT, absolutePath),
        pattern: pattern.toString(),
      }));
    });

    expect(violations).toEqual([]);
  });
});
