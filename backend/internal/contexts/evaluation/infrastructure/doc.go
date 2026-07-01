// 评估上下文：评估数据集、评估用例、评估运行、质量门
//
// Package infrastructure 是 评估上下文：评估数据集、评估用例、评估运行、质量门 上下文的基础设施层。
//
// 依赖规则：
//   - 可以依赖 GORM、Redis、Milvus SDK、外部服务
//   - 可以实现 domain 中定义的接口
//   - 禁止承载核心业务规则
//   - 禁止反向调用 HTTP Handler

package infrastructure

