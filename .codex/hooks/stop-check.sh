#!/usr/bin/env bash
# 结束前检查：确认 AI 跑过编译和测试
# 提醒而非阻塞，输出到 stderr 让 AI 看到

set -uo pipefail

echo "--- 任务完成前检查清单 ---" >&2
echo "请确认已完成以下项（若未完成请继续执行）：" >&2
echo "1. 后端改动：已运行 go build ./... 确认编译通过" >&2
echo "2. 后端改动：已运行 go test ./... 确认相关测试通过" >&2
echo "3. 前端改动：已运行 cd admin && npm run build 确认构建通过" >&2
echo "4. 前端改动：已运行 cd admin && npm test 确认相关测试通过" >&2
echo "5. 新增代码已配套测试用例" >&2
echo "6. 分层依赖方向符合 .claude/rules/ 规则" >&2
echo "--- 若以上有未完成项，请继续执行而非结束 ---" >&2

exit 0
