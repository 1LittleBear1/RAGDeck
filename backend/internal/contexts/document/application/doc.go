// 文档上下文：文档解析、切分策略、chunk 元数据、数据清洗
//
// Package application 是 文档上下文：文档解析、切分策略、chunk 元数据、数据清洗 上下文的应用层。
//
// 依赖规则：
//   - 可以依赖 domain 层
//   - 可以依赖 domain 定义的仓储接口
//   - 可以管理事务边界
//   - 禁止直接处理 HTTP 请求对象
//   - 禁止直接依赖 GORM、Milvus SDK、Redis SDK 实现

package application

