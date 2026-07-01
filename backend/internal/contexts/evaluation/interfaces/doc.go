// 评估上下文：评估数据集、评估用例、评估运行、质量门
//
// Package interfaces 是 评估上下文：评估数据集、评估用例、评估运行、质量门 上下文的接口层。
//
// 依赖规则：
//   - 定义当前上下文对外暴露的内部接口、DTO、转换器
//   - 可以依赖 domain 层类型
//   - 禁止直接处理 HTTP 协议细节（由 adapters 负责）

package interfaces

