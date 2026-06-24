# 告警列表查询功能开发计划

> 生成时间：2026-06-23
> 生成者：AI（gen-plan skill）
> 状态：待管理员评审

## 一、需求概述

实现知识库告警列表的分页查询接口，支持按状态、严重度筛选，返回告警详情。

## 二、分层落点

### 涉及文件
- `backend/api/handler/kb/handler_alerts.go`：HTTP Handler，解析请求参数、调用 Service、组装响应
- `backend/internal/service/kb_alert_service.go`：业务服务，处理筛选逻辑、调用 Repository
- `backend/internal/repository/kb_alert_repository.go`：数据访问，GORM 查询

### 允许依赖
- `api/response`：统一响应封装（Handler 层）
- `internal/errors`：错误封装（Service 层）
- `gorm.io/gorm`：ORM（Repository 层）

### 禁止依赖（引用 .claude/rules/ 规则）
- `internal/repository`：Handler 不得直接依赖——引用 handler.md 规则"禁止依赖 repository"
- `internal/model`：Handler 不得直接依赖——引用 handler.md 规则"禁止依赖 model"
- `api/handler`：Service 不得依赖——引用 service.md 规则"禁止依赖 api"

## 三、接口契约

### 请求参数
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| page | int | 否 | 页码，默认 1 |
| page_size | int | 否 | 每页条数，默认 20 |
| status | string | 否 | 状态筛选：active/acknowledged/resolved |
| severity | string | 否 | 严重度筛选：low/medium/high/critical |

### 响应数据
| 字段 | 类型 | 说明 |
|------|------|------|
| items | AlertItem[] | 告警列表 |
| total | int | 总数 |
| page | int | 当前页 |
| page_size | int | 每页条数 |

### 错误码
| 错误码 | 含义 | 触发条件 |
|--------|------|---------|
| 400 | 参数错误 | page/page_size 非法 |
| 500 | 内部错误 | 数据库查询失败 |

## 四、测试要求

### 正常用例
- [ ] 无筛选条件查询第一页，返回 20 条
- [ ] 按 status=active 筛选，只返回 active 告警
- [ ] 按 severity=critical 筛选，只返回 critical 告警

### 边界用例
- [ ] page=0 时使用默认值 1
- [ ] page_size=0 时使用默认值 20
- [ ] page 超过总页数，返回空列表
- [ ] 无数据时返回空列表和 total=0

### 异常用例
- [ ] 数据库连接失败，返回 500 错误
- [ ] status 传入非法值，返回 400 错误

## 五、验收清单

- [ ] 代码编译通过（go build ./...）
- [ ] 所有测试用例通过
- [ ] 分层依赖符合 .claude/rules/ 规则
- [ ] 注释用中文
- [ ] 新增代码已配套测试

### 风险点
- 告警表数据量大时分页性能（后续可加索引优化）

### 回滚方式
- revert 该次提交，无 DB 变更，无副作用

### 涉及基础设施变更
- [ ] 涉及 DB 表结构变更（migration）
- [ ] 涉及环境变量变更（.env）
- [ ] 涉及配置项变更
- [x] 均不涉及
