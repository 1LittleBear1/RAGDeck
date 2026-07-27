// Package mcp 是入口适配层。
//
// 职责：MCP 协议适配器：MCP Server/Client 协议转换
//
// 依赖规则：
//   - 可以依赖 contexts/application 和 contexts/interfaces
//   - 禁止直接访问数据库
//   - 禁止直接调用 Milvus SDK
//   - 禁止承载业务规则

package mcp

