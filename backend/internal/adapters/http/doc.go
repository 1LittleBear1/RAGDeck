// Package http 是入口适配层。
//
// 职责：HTTP 协议适配器：Handler 只处理请求参数、鉴权上下文、响应转换
//
// 依赖规则：
//   - 可以依赖 contexts/application 和 contexts/interfaces
//   - 禁止直接访问数据库
//   - 禁止直接调用 Milvus SDK
//   - 禁止承载业务规则

package http

