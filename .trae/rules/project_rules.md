# 项目规则

## 文档产出约定

- 本项目新增说明文档、使用手册、Wiki、方案、教程、报告类 Markdown 文档时，默认放在 `gaoerDocs/` 目录下（相对于项目根目录）。
- 若用户指定其他路径，则按用户要求存放。
- 若 `gaoerDocs/` 目录不存在，系统将自动创建。

## 文档语言要求

- 文档内容（包括标题、正文、图表说明、注释等）必须使用中文。
- 技术术语可保留英文原词，但需提供中文解释或标注。

## 代码注释规范

- 所有代码注释必须使用中文（包括行内注释、块注释、文档注释等）。
- 英文专业名词（如 API、SDK、HTTP、JSON 等）可保留原词，但需确保上下文清晰。
- 注释应简洁明了，说明代码功能、逻辑或注意事项。

## 文档命名规则

- 格式：`序号-文档名.md`（或 `.docx` 等相应扩展名）。
- 序号规则：
  - 若目标目录中无符合规范的带序号文件，则新文档序号从 `00` 开始。
  - 若目标目录中已有符合规范的带序号文件，则新文档序号为现有最大序号 + 1。
- 符合规范的文件名示例：`00-项目总览.md`、`01-环境配置.md`、`02-部署指南.md`。
- 不符合规范的文件名（如 `README.md`、`项目说明.md`）不计入序号递增逻辑。

## 执行说明

- 系统在创建文档时将自动检查目标目录，按上述规则确定序号。
- 若用户指定完整文件名（如 `自定义名称.md`），则按用户指定名称创建，不强制添加序号。
- 本规范自发布之日起生效，适用于项目所有新增文档。

## 技术栈

- 后端：Go 1.25 + CloudWeGo Hertz + Eino + GORM + MySQL + Redis + Milvus
- 前端：Next.js 14 + React 18 + TypeScript + Ant Design 5 + Tailwind
- 部署：Docker Compose 多服务编排
- 托管：阿里云效 codeup.aliyun.com

## 通用编码规则

- 提交信息用 Conventional Commits（feat:/fix:/docs:/test:/chore:），半角冒号
- 新增代码必须配套测试（*_test.go / *.test.ts）
- error 必须检查，不得用 _ 忽略
- 不直接推 main 分支，走 MR

## 分层总则（详见 .trae/rules/ 各层规则）

- 依赖方向自上而下，禁止反向依赖
- Handler 不碰 DB，Service 不碰 HTTP，Domain 零依赖
- 基础设施层（config/errors/cache/observability/storage/alert/auth/middleware 等）不反向依赖业务层（service/handler/repository/milvus）
- layer-check 聚焦核心 DDD 分层校验（handler/service/repository/milvus），基础设施层依赖走 needs-review 不 BLOCK
- 每层规则在编辑对应文件时自动激活，务必遵守
- 存量违规代码已标记为技术债，新代码不得延续违规模式

## 禁止操作

- 未经确认不修改数据库表结构（migrations/）
- 不提交 .env / 密钥到 git
- 不删除已有测试用例
- 不引入新依赖前先在计划文档中说明用途
- 不在 settings.local.json 放密钥，密钥走 .env
