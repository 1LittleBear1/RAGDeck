package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	einomodel "github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"interview-agents/internal/contexts/evaluation/domain"
)

// EinoJudge 复用项目已有 Eino ChatModel；模型初始化仍由应用启动层使用现有 OpenAI 兼容配置完成。
type EinoJudge struct {
	model   einomodel.BaseChatModel
	version string
}

func NewEinoJudge(model einomodel.BaseChatModel, version string) *EinoJudge {
	return &EinoJudge{model: model, version: strings.TrimSpace(version)}
}
func (j *EinoJudge) Version() string { return j.version }
func (j *EinoJudge) Evaluate(ctx context.Context, input domain.JudgeInput) (domain.JudgeVerdict, error) {
	if j.model == nil || j.version == "" {
		return domain.JudgeVerdict{}, fmt.Errorf("judge model is not configured")
	}
	prompt := fmt.Sprintf("问题：%s\n待评答案：%s\n黄金答案：%s\n仅输出 JSON：{\"score\":0到1,\"reason\":\"简短理由\"}", input.Query, input.Answer, input.GroundTruth)
	message, err := j.model.Generate(ctx, []*schema.Message{schema.SystemMessage("你是影子评测裁判，只按黄金答案判断事实一致性。"), schema.UserMessage(prompt)})
	if err != nil {
		return domain.JudgeVerdict{}, fmt.Errorf("judge generate: %w", err)
	}
	var verdict domain.JudgeVerdict
	if message == nil || json.Unmarshal([]byte(strings.TrimSpace(message.Content)), &verdict) != nil || verdict.Score < 0 || verdict.Score > 1 {
		return domain.JudgeVerdict{}, fmt.Errorf("judge returned invalid JSON verdict")
	}
	return verdict, nil
}
