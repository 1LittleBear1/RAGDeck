// 治理上下文：治理门、发布控制、实验、索引生命周期
//
// Package application 是 治理上下文：治理门、发布控制、实验、索引生命周期 上下文的应用层。
//
// 依赖规则：
//   - 可以依赖 domain 层
//   - 可以依赖 domain 定义的仓储接口
//   - 可以管理事务边界
//   - 禁止直接处理 HTTP 请求对象
//   - 禁止直接依赖 GORM、Milvus SDK、Redis SDK 实现

package application

