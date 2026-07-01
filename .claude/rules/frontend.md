---
paths:
  - admin/src/**/*.ts
  - admin/src/**/*.tsx
---

# 前端开发规则（Next.js 14 App Router）

## 分层约束
- 页面层 `src/app/`：只做路由和数据获取，调 `src/services/`
- 组件层 `src/components/`：纯展示，通过 props 接收数据
- 服务层 `src/services/`：封装 API 调用，用 TanStack Query 管理缓存
- 类型层 `src/types/`：API 契约类型定义

## 禁止
- 组件里直接调 `fetch`/`axios`——必须走 `src/services/`
- 页面里写复杂业务逻辑——抽到组件或 hook
- 用 `any`——必须定义类型

## 规范
- 用 Ant Design 5 组件，不重复造轮子
- 状态管理用 Zustand，服务端状态用 TanStack Query
- 样式用 Tailwind，不写自定义 CSS（除非必要）
- 注释用中文
