// 治理上下文：治理门、发布控制、实验、索引生命周期
//
// Package interfaces 是 治理上下文：治理门、发布控制、实验、索引生命周期 上下文的接口层。
//
// 依赖规则：
//   - 定义当前上下文对外暴露的内部接口、DTO、转换器
//   - 可以依赖 domain 层类型
//   - 禁止直接处理 HTTP 协议细节（由 adapters 负责）

package interfaces

