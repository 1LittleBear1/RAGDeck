// Package persistence 是平台层模块。
//
// 职责：通用持久化能力：数据库连接、通用 GORM 辅助、事务管理
//
// 依赖规则：
//   - 只表达技术能力，不表达业务语义
//   - 禁止依赖 contexts 层
//   - 可被 contexts/application 和 contexts/infrastructure 依赖

package persistence

