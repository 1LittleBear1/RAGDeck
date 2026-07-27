// Package queue 是入口适配层。
//
// 职责：队列适配器：消息收发和调用应用服务
//
// 依赖规则：
//   - 可以依赖 contexts/application 和 contexts/interfaces
//   - 禁止直接访问数据库
//   - 禁止直接调用 Milvus SDK
//   - 禁止承载业务规则

package queue

