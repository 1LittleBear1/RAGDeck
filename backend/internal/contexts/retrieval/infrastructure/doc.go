// 检索上下文：混合检索、融合、重排、证据门控、查询改写、Cross-Encoder
//
// Package infrastructure 是 检索上下文：混合检索、融合、重排、证据门控、查询改写、Cross-Encoder 上下文的基础设施层。
//
// 依赖规则：
//   - 可以依赖 GORM、Redis、Milvus SDK、外部服务
//   - 可以实现 domain 中定义的接口
//   - 禁止承载核心业务规则
//   - 禁止反向调用 HTTP Handler

package infrastructure

