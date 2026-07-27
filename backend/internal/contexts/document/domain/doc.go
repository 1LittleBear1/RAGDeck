// 文档上下文：文档解析、切分策略、chunk 元数据、数据清洗
//
// Package domain 是 文档上下文：文档解析、切分策略、chunk 元数据、数据清洗 上下文的领域层。
//
// 依赖规则：
//   - 只依赖 Go 标准库和自身包内类型
//   - 禁止依赖 GORM、Hertz、Milvus SDK、Redis SDK
//   - 禁止依赖 application、infrastructure、interfaces、platform、adapters
//   - 不使用 ORM tag，不读取全局配置，不直接打日志

package domain

