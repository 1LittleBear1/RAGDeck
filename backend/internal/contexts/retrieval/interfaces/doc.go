// 检索上下文：混合检索、融合、重排、证据门控、查询改写、Cross-Encoder
//
// Package interfaces 是 检索上下文：混合检索、融合、重排、证据门控、查询改写、Cross-Encoder 上下文的接口层。
//
// 依赖规则：
//   - 定义当前上下文对外暴露的内部接口、DTO、转换器
//   - 可以依赖 domain 层类型
//   - 禁止直接处理 HTTP 协议细节（由 adapters 负责）

package interfaces

