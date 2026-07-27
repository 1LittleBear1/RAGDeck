// 知识库上下文：知识库管理、文档归属、集合绑定、索引注册
//
// Package infrastructure 是 知识库上下文：知识库管理、文档归属、集合绑定、索引注册 上下文的基础设施层。
//
// 依赖规则：
//   - 可以依赖 GORM、Redis、Milvus SDK、外部服务
//   - 可以实现 domain 中定义的接口
//   - 禁止承载核心业务规则
//   - 禁止反向调用 HTTP Handler

package infrastructure

