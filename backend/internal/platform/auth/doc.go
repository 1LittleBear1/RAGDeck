// Package auth 是平台层模块。
//
// 职责：认证平台：通用认证上下文、JWT、RBAC 基础能力
//
// 依赖规则：
//   - 只表达技术能力，不表达业务语义
//   - 禁止依赖 contexts 层
//   - 可被 contexts/application 和 contexts/infrastructure 依赖

package auth

