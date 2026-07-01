// Package config 是平台层模块。
//
// 职责：配置平台：配置加载与全局配置管理
//
// 依赖规则：
//   - 只表达技术能力，不表达业务语义
//   - 禁止依赖 contexts 层
//   - 可被 contexts/application 和 contexts/infrastructure 依赖

package config

