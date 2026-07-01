// 检索上下文：混合检索、融合、重排、证据门控、查询改写、Cross-Encoder
//
// Package domain 是 检索上下文：混合检索、融合、重排、证据门控、查询改写、Cross-Encoder 上下文的领域层。
//
// 依赖规则：
//   - 只依赖 Go 标准库和自身包内类型
//   - 禁止依赖 GORM、Hertz、Milvus SDK、Redis SDK
//   - 禁止依赖 application、infrastructure、interfaces、platform、adapters
//   - 不使用 ORM tag，不读取全局配置，不直接打日志

package domain

