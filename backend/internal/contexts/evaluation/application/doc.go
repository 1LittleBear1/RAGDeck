// 评估上下文：评估数据集、评估用例、评估运行、质量门
//
// Package application 是 评估上下文：评估数据集、评估用例、评估运行、质量门 上下文的应用层。
//
// 依赖规则：
//   - 可以依赖 domain 层
//   - 可以依赖 domain 定义的仓储接口
//   - 可以管理事务边界
//   - 禁止直接处理 HTTP 请求对象
//   - 禁止直接依赖 GORM、Milvus SDK、Redis SDK 实现

package application

