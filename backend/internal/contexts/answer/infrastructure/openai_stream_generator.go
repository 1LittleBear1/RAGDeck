package infrastructure

import (
	"context"
	authpkg "interview-agents/internal/auth"
	"interview-agents/internal/config"
	answerapp "interview-agents/internal/contexts/answer/application"
	d "interview-agents/internal/contexts/answer/domain"
	gw "interview-agents/internal/contexts/modelgateway/application"
	gd "interview-agents/internal/contexts/modelgateway/domain"
	gi "interview-agents/internal/contexts/modelgateway/infrastructure"
	"strings"
)

type answerOpenAIGenerator struct {
	gateway      gw.Gateway
	summaryLimit int
	config       config.LLMConfig
	resolve      func(context.Context, uint64, uint64) (config.LLMConfig, error)
}

func (g *answerOpenAIGenerator) Stream(ctx context.Context, req answerapp.GenerationRequest) (answerapp.StreamReader, error) {
	snippets := make([]d.EvidenceSnippet, len(req.Citations))
	for i, c := range req.Citations {
		snippets[i] = d.EvidenceSnippet{Content: c.Content}
	}
	assembled := (d.ContextAssembler{KBSummaryMaxRunes: g.summaryLimit}).Assemble(d.AssembleInput{StrategyProfile: req.StrategyProfile, KBContextSummaries: req.KBContextSummaries, Citations: snippets, Query: req.Query, MaxEvidenceRunes: answerEvidenceRuneLimit})

	id := authpkg.GetIdentity(ctx)
	messages := make([]gw.Message, len(assembled.Messages))
	for i, m := range assembled.Messages {
		messages[i] = gw.Message(m)
	}
	temperature := 0.1
	request := gw.ChatRequest{Scope: gw.Scope{TenantID: id.TenantID, UserID: uint64(id.UserID), Scene: "knowledge_answer", RequestID: req.RequestID}, Messages: messages, Temperature: &temperature, MaxCompletionTokens: 1024}
	if g.gateway != nil {
		if id.TenantID == 0 || id.UserID == 0 {
			return nil, answerapp.NewAnswerError(answerapp.ErrorCodeUnauthorized, "无法解析知识问答模型所属用户", nil)
		}
		stream, err := g.gateway.ChatStream(ctx, request)
		if err != nil {
			return nil, answerapp.NewAnswerError(answerapp.ErrorCodeGenerationFailed, "知识问答模型请求失败", err)
		}
		return &gatewayAnswerReader{ChatStream: stream, prefix: assembled.StaticPrefixEstTokens}, nil
	}
	// 兼容独立构造的生成器，保留调用方在 Next 中接收首帧错误的约定。
	runtimeConfig := g.config
	if g.resolve != nil {
		identity := authpkg.GetIdentity(ctx)
		if identity == nil || identity.TenantID == 0 || identity.UserID == 0 {
			return nil, answerapp.NewAnswerError(answerapp.ErrorCodeUnauthorized, "无法解析知识问答模型所属用户", nil)
		}
		resolved, err := g.resolve(ctx, identity.TenantID, uint64(identity.UserID))
		if err != nil {
			return nil, answerapp.NewAnswerError(answerapp.ErrorCodeServiceUnavailable, "读取知识问答模型配置失败", err)
		}
		runtimeConfig = resolved
	}
	provider := strings.ToLower(strings.TrimSpace(runtimeConfig.ProviderName))
	if provider != "" && provider != "openai" && provider != "openai-compatible" && provider != "openai_compatible" {
		return nil, answerapp.NewAnswerError(answerapp.ErrorCodeServiceUnavailable, "当前 LLM provider 暂不支持知识问答", nil)
	}
	if strings.TrimSpace(runtimeConfig.APIKey) == "" || strings.TrimSpace(runtimeConfig.ModelName) == "" {
		return nil, answerapp.NewAnswerError(answerapp.ErrorCodeServiceUnavailable, "知识问答 LLM 尚未配置", nil)
	}

	base := strings.TrimRight(strings.TrimSpace(runtimeConfig.BaseURL), "/")
	if base == "" {
		base = "https://api.openai.com/v1"
	}
	streamCtx, cancel := context.WithTimeout(ctx, answerGenerationTimeout)
	stream, err := (gi.OpenAITransport{}).ChatStream(streamCtx, gd.Endpoint{APIKey: runtimeConfig.APIKey, ModelID: runtimeConfig.ModelName, BaseURL: base}, request)
	if err != nil {
		cancel()
		return nil, err
	}
	return &gatewayAnswerReader{ChatStream: stream, prefix: assembled.StaticPrefixEstTokens, cancel: cancel}, nil
}

type gatewayAnswerReader struct {
	gw.ChatStream
	prefix int
	cancel context.CancelFunc
}

func (r *gatewayAnswerReader) Next() (string, error) {
	for {
		v, err := r.ChatStream.Next()
		if v != "" || err != nil {
			return v, err
		}
	}
}
func (r *gatewayAnswerReader) Close() error {
	if r.cancel != nil {
		r.cancel()
	}
	return r.ChatStream.Close()
}
func (r *gatewayAnswerReader) Usage() d.TokenUsage {
	u := r.ChatStream.Usage()
	return d.TokenUsage{PromptTokens: u.PromptTokens, CompletionTokens: u.CompletionTokens, CachedTokens: u.CachedTokens, TotalTokens: u.TotalTokens}
}
func (r *gatewayAnswerReader) StaticPrefixEstTokens() int { return r.prefix }
