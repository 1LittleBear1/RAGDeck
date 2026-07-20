// ESLint 配置（Next.js 14 + TypeScript + Ant Design）
// DOC-01：含 jsdoc/require-jsdoc（warn 级别，对导出函数/组件强制 JSDoc）
//
// jsdoc 规则启用策略（探测式）：
//   - 通过 require.resolve 探测 eslint-plugin-jsdoc 是否已安装：
//     * 已安装 -> 启用 'jsdoc' 插件 + jsdoc/require-jsdoc 规则（warn 级别，publicOnly）
//     * 未安装 -> 跳过该规则，需 `npm install -D eslint-plugin-jsdoc` 后再生效
//   - 采用探测式是为了在依赖未安装时仍能正常加载本配置，避免 next lint / next build 失败。

// 探测 eslint-plugin-jsdoc 是否已安装（require.resolve 找不到会抛错，此处仅用于探测，忽略错误）
let jsdocPluginInstalled = false;
try {
  require.resolve('eslint-plugin-jsdoc');
  jsdocPluginInstalled = true;
} catch (err) {
  // 探测失败：插件未安装，跳过 jsdoc 规则
  jsdocPluginInstalled = false;
}

// 动态构建 plugins 数组（仅在插件安装时加入 'jsdoc'）
const plugins = ['@typescript-eslint', 'prettier'];
if (jsdocPluginInstalled) {
  plugins.push('jsdoc');
}

// 动态构建 rules 对象（仅在插件安装时加入 jsdoc/require-jsdoc）
const rules = {
  'prettier/prettier': 'warn',
  '@typescript-eslint/no-explicit-any': 'off',
  '@typescript-eslint/no-unused-vars': 'off',
  'no-constant-condition': 'off',
  'no-empty': 'off',
  'react/no-unescaped-entities': 'off',
};

if (jsdocPluginInstalled) {
  // 仅对导出（public）的函数声明/函数表达式/箭头函数强制 JSDoc，warn 级别不阻断 build
  rules['jsdoc/require-jsdoc'] = [
    'warn',
    {
      contexts: ['FunctionDeclaration', 'FunctionExpression', 'ArrowFunctionExpression'],
      publicOnly: true,
    },
  ];
}

module.exports = {
  root: true,
  extends: [
    'next/core-web-vitals',
    'eslint:recommended',
    'plugin:@typescript-eslint/recommended',
    'plugin:prettier/recommended',
  ],
  plugins,
  parser: '@typescript-eslint/parser',
  rules,
};
