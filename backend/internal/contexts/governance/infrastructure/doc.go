// 治理上下文：治理门、发布控制、实验、索引生命周期
//
// Package infrastructure 是 治理上下文：治理门、发布控制、实验、索引生命周期 上下文的基础设施层。
//
// 依赖规则：
//   - 可以依赖 GORM、Redis、Milvus SDK、外部服务
//   - 可以实现 domain 中定义的接口
//   - 禁止承载核心业务规则
//   - 禁止反向调用 HTTP Handler

package infrastructure

