# 项目规范（全局）

## 技术栈
- 后端：Go 1.25 + CloudWeGo Hertz + Eino + GORM + MySQL + Redis + Milvus
- 前端：Next.js 14 + React 18 + TypeScript + Ant Design 5 + Tailwind
- 部署：Docker Compose 多服务编排
- 托管：阿里云效 codeup.aliyun.com

## 通用规则
- 注释全部用中文（技术术语可保留英文，如 API、SDK、HTTP、JSON）
- 提交信息用 Conventional Commits（feat:/fix:/docs:/test:/chore:），半角冒号
- 新增代码必须配套测试（*_test.go / *.test.ts）
- error 必须检查，不得用 _ 忽略
- 不直接推 main 分支，走 MR

## 分层总则（详见 .claude/rules/ 各层规则）
- 依赖方向自上而下，禁止反向依赖
- Handler 不碰 DB，Service 不碰 HTTP，Domain 零依赖
- 每层规则在编辑对应文件时自动激活，务必遵守
- 存量违规代码已标记为技术债，新代码不得延续违规模式

## 禁止操作
- 未经确认不修改数据库表结构（migrations/）
- 不提交 .env / 密钥到 git
- 不删除已有测试用例
- 不引入新依赖前先在计划文档中说明用途
- 不在 settings.local.json 放密钥，密钥走 .env
