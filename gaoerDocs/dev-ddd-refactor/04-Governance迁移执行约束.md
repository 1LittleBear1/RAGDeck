# Governance 迁移执行约束

> 版本：v1  
> 日期：2026-07-03  
> 状态：执行护栏  
> 适用分支：dev  
> 关联计划：[04-Governance上下文DDD迁移实施计划-codex.md](./04-Governance上下文DDD迁移实施计划-codex.md)

---

## 1. 必须遵守

1. 必须基于 `dev` 分支执行。
2. 第一轮只做 Governance Gate L1 和兼容 wrapper。
3. 保持 `/phase4/acceptance` 路由可用。
4. 保持 strategy、experiment、index-lifecycle、vector、governance 路由不变。
5. 保持 phase JSON value、YAML/env、snapshot schema 不变。
6. `phase3/phase3admin/release/experiment/indexlifecycle` 旧包必须继续可编译。
7. retrieve 主链路中的 `release.Decide`、`experiment.Decide`、strategy flag、semantic cache strategy version 不变。

---

## 2. 禁止事项

1. 禁止删除 `handler_phase4_acceptance.go` 或相关路由。
2. 禁止第一轮重命名 `phase3/phase3admin` 包。
3. 禁止修改对外 wire value，例如 `phase1`、`phase2`。
4. 禁止在 domain 中传入 `*config.Config`。
5. 禁止 domain 依赖 config.Global、GORM、Hertz、Milvus、Redis。
6. 禁止把检索策略实现、索引构建、健康检查、报表、审计采集放入 Governance。
7. 禁止暗示内存态已经解决多实例持久化问题。

---

## 3. 第一轮范围

包含：

1. GateEvaluator 纯规则。
2. no-data/partial-data/DAO-error 语义冻结。
3. GateService。
4. 旧包 wrapper / anti-corruption adapter。
5. strategy/experiment/release/index switch 的端口定义。

不包含：

1. 删除 phase4 acceptance。
2. phase3 配置结构重命名。
3. index build/health check 迁移。
4. 真正持久化重构。

---

## 4. 每步交付要求

每个阶段必须记录：

1. 路由是否变化。
2. wire value 是否变化。
3. config snapshot/digest 是否变化。
4. retrieve 主链路是否变化。
5. reconfigure 失败是否可恢复。
6. 已执行测试和结果。
