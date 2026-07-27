// 文档上下文：文档解析、切分策略、chunk 元数据、数据清洗
//
// Package infrastructure 是 文档上下文：文档解析、切分策略、chunk 元数据、数据清洗 上下文的基础设施层。
//
// 依赖规则：
//   - 可以依赖 GORM、Redis、Milvus SDK、外部服务
//   - 可以实现 domain 中定义的接口
//   - 禁止承载核心业务规则
//   - 禁止反向调用 HTTP Handler

package infrastructure

