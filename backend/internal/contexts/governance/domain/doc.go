// 治理上下文：治理门、发布控制、实验、索引生命周期
//
// Package domain 是 治理上下文：治理门、发布控制、实验、索引生命周期 上下文的领域层。
//
// 依赖规则：
//   - 只依赖 Go 标准库和自身包内类型
//   - 禁止依赖 GORM、Hertz、Milvus SDK、Redis SDK
//   - 禁止依赖 application、infrastructure、interfaces、platform、adapters
//   - 不使用 ORM tag，不读取全局配置，不直接打日志

package domain

