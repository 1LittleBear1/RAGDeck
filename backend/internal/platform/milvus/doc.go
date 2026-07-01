// Package milvus 是平台层模块。
//
// 职责：Milvus 基础设施：客户端初始化、collection 操作、向量读写适配
//
// 依赖规则：
//   - 只表达技术能力，不表达业务语义
//   - 禁止依赖 contexts 层
//   - 可被 contexts/application 和 contexts/infrastructure 依赖

package milvus

