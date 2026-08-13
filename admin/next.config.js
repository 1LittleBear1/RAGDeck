// FE-05：Content-Security-Policy 及基础安全响应头配置
//
// 灰度策略：
//   - 当前为基础 CSP（enforce 模式），限制各类资源来源，允许 self + 必要来源。
//   - Next.js 运行时（hydration 内联脚本）与 AntD 内联样式需要 'unsafe-inline'；
//     开发模式 HMR 需要 'unsafe-eval'。后续生产环境可引入 nonce 收紧 script-src，
//     移除 'unsafe-inline' / 'unsafe-eval'，并叠加 Reporting-API 上报违规。
//   - 改动前先在预发环境验证不阻断页面渲染与 API 调用。
const cspDirectives = [
  "default-src 'self'",
  // Next.js 内联脚本 + AntD 内联样式需 'unsafe-inline'；dev HMR 需 'unsafe-eval'
  "script-src 'self' 'unsafe-inline' 'unsafe-eval'",
  "style-src 'self' 'unsafe-inline'",
  // 图片允许 self / data URI / https（覆盖头像、图表等远程图）
  "img-src 'self' data: https:",
  "font-src 'self' data:",
  // API 走 Next.js /api 代理（见 rewrites），同源即可
  "connect-src 'self'",
  "media-src 'self'",
  "object-src 'none'",
  "frame-ancestors 'self'",
  "base-uri 'self'",
  "form-action 'self'",
  "frame-src 'self'",
].join('; ');

module.exports = {
  // DOC-01：构建时启用 ESLint，不忽略，使违规在 build 阶段可见
  // jsdoc/require-jsdoc 规则说明：.eslintrc.js 通过 require.resolve 探测 eslint-plugin-jsdoc，
  //   - 插件已安装：启用 jsdoc/require-jsdoc（warn 级别，publicOnly，不阻断 next build）
  //   - 插件未安装：跳过该规则（需 `cd admin && npm install -D eslint-plugin-jsdoc`）
  // 灰度策略：待存量导出函数/组件补齐 JSDoc 后，可将该规则升级为 error，届时违规会阻断 build。
  eslint: {
    // false = 构建时执行 lint；若存量告警过多影响发版，可临时置 true 跳过，但不应长期开启
    ignoreDuringBuilds: false,
  },
  async rewrites() {
    const apiBase = (
      process.env.API_PROXY_TARGET ||
      process.env.NEXT_PUBLIC_API_BASE_URL ||
      'http://rag-server:8899'
    )
      .replace(/\/api\/?$/, '')
      .replace(/\/$/, '');

    return [
      {
        source: '/api/v1/auth/:path*',
        destination: `${apiBase}/v1/auth/:path*`,
      },
      {
        source: '/api/v1/api-keys/:path*',
        destination: `${apiBase}/v1/api-keys/:path*`,
      },
      {
        source: '/api/v1/tenant/:path*',
        destination: `${apiBase}/v1/tenant/:path*`,
      },
      {
        source: '/api/v1/me/:path*',
        destination: `${apiBase}/v1/me/:path*`,
      },
      {
        source: '/api/v1/retrieve',
        destination: `${apiBase}/v1/retrieve`,
      },
      {
        source: '/api/admin/:path*',
        destination: `${apiBase}/api/admin/:path*`,
      },
      {
        source: '/api/kb/:path*',
        destination: `${apiBase}/api/kb/:path*`,
      },
      {
        source: '/api/:path*',
        destination: `${apiBase}/api/:path*`,
      },
    ];
  },
  async headers() {
    return [
      {
        // 对所有路由下发 CSP 及基础安全响应头
        source: '/:path*',
        headers: [
          {
            key: 'Content-Security-Policy',
            value: cspDirectives,
          },
          {
            key: 'X-Content-Type-Options',
            value: 'nosniff',
          },
          {
            key: 'X-Frame-Options',
            value: 'SAMEORIGIN',
          },
          {
            key: 'Referrer-Policy',
            value: 'strict-origin-when-cross-origin',
          },
        ],
      },
    ];
  },
};
