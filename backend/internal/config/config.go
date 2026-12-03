package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	govdomain "interview-agents/internal/contexts/governance/domain"

	"gopkg.in/yaml.v3"
)

// Config 应用程序全局配置结构，聚合数据库、Redis、Hertz、Eino、RAG、支付等各子系统配置。
type Config struct {
	ModelGateway     ModelGatewayConfig  `yaml:"model_gateway"`
	Observability    ObservabilityConfig `yaml:"observability"`
	Benchmark        BenchmarkConfig     `yaml:"benchmark"`
	Host             string              `yaml:"host"`
	Port             int                 `yaml:"port"`
	Database         DatabaseConfig      `yaml:"database"`
	Redis            RedisConfig         `yaml:"redis"`
	Hertz            HertzConfig         `yaml:"hertz"`
	Eino             EinoConfig          `yaml:"eino"`
	Interview        InterviewConfig     `yaml:"interview"`
	Security         SecurityConfig      `yaml:"security"`
	GoogleSearch     GoogleConfig        `yaml:"google_search"`
	OpenAI           OpenAIConfig        `yaml:"openai"`
	LLM              LLMConfig           `yaml:"llm"`
	RAG              RAGConfig           `yaml:"rag"`
	Embedding        EmbeddingConfig     `yaml:"Embedding"`
	Milvus           MilvusConfig        `yaml:"Milvus"`
	DocumentSplitter SplitterConfig      `yaml:"DocumentSplitter"`
	Wechat           WechatConfig        `yaml:"wechat"`       // 微信配置
	GitHub           GitHubConfig        `yaml:"github"`       // GitHub OAuth 配置
	GoogleOAuth      GoogleOAuthConfig   `yaml:"google_oauth"` // Google OAuth 配置（邮箱登录）
	Feishu           FeishuConfig        `yaml:"feishu"`       // 飞书配置
	Email            EmailConfig         `yaml:"email"`        // 邮件配置
	RateLimit        LLMRateLimitConfig  `yaml:"rate_limit"`   // LLM API 限流配置
	Payment          PaymentConfig       `yaml:"payment"`
	RAGPlatform      RAGPlatformConfig   `yaml:"rag_platform"` // RAG Platform client config
	ConfigVersion    string              `yaml:"-"`
}

// RAGPlatformConfig RAG Platform client config
type RAGPlatformConfig struct {
	Enabled      bool     `yaml:"enabled"`        // enable RAG Platform calls
	BaseURL      string   `yaml:"base_url"`       // RAG Platform address
	APIKey       string   `yaml:"api_key"`        // API Key
	AppID        string   `yaml:"app_id"`         // client app ID
	DefaultKBIDs []uint64 `yaml:"default_kb_ids"` // default knowledge base IDs
}

// PaymentConfig 支付配置，包含 Stripe 和 PayPal 的密钥与 Webhook 设置。
type PaymentConfig struct {
	Stripe            StripeConfig `yaml:"stripe"`
	PayPal            PayPalConfig `yaml:"paypal"`
	WebhookTimeout    string       `yaml:"webhook_timeout"`     // Webhook 事件时间窗口，如 "5m"
	AllowedReturnURLs []string     `yaml:"allowed_return_urls"` // 成功/取消回调 URL 白名单
}

// StripeConfig Stripe 支付配置
type StripeConfig struct {
	SecretKey      string `yaml:"secret_key"`
	WebhookSecret  string `yaml:"webhook_secret"`
	PublishableKey string `yaml:"publishable_key"`
}

// PayPalConfig PayPal 支付配置
type PayPalConfig struct {
	ClientID     string `yaml:"client_id"`
	ClientSecret string `yaml:"client_secret"`
	WebhookID    string `yaml:"webhook_id"`
	Sandbox      bool   `yaml:"sandbox"`
}

// GitHubConfig GitHub OAuth 配置
type GitHubConfig struct {
	ClientID     string `yaml:"client_id"`
	ClientSecret string `yaml:"client_secret"`
	RedirectURL  string `yaml:"redirect_url"`
}

// GoogleOAuthConfig Google OAuth 配置（邮箱登录）
type GoogleOAuthConfig struct {
	ClientID     string `yaml:"client_id"`
	ClientSecret string `yaml:"client_secret"`
	RedirectURL  string `yaml:"redirect_url"`
}

// EmailConfig 邮件配置
type EmailConfig struct {
	SMTPHost  string `yaml:"smtp_host"`
	SMTPPort  int    `yaml:"smtp_port"`
	SMTPUser  string `yaml:"smtp_user"`
	SMTPPass  string `yaml:"smtp_pass"`
	FromEmail string `yaml:"from_email"`
}

// WechatConfig 微信配置
type WechatConfig struct {
	AppID       string `yaml:"app_id"`
	AppSecret   string `yaml:"app_secret"`
	RedirectURL string `yaml:"redirect_url"`
}

// FeishuConfig 飞书配置
type FeishuConfig struct {
	WebhookURL string `yaml:"webhook_url"` // 飞书机器人 Webhook URL
	Enabled    bool   `yaml:"enabled"`     // 是否启用飞书告警
}

// CORSConfig CORS 跨域配置
type CORSConfig struct {
	AllowOrigins     []string `yaml:"allow_origins"`
	AllowMethods     []string `yaml:"allow_methods"`
	AllowHeaders     []string `yaml:"allow_headers"`
	ExposeHeaders    []string `yaml:"expose_headers"`
	AllowCredentials bool     `yaml:"allow_credentials"`
}

// DatabaseConfig 数据库配置
type DatabaseConfig struct {
	Driver          string `yaml:"driver"`
	DSN             string `yaml:"dsn"`
	MaxOpenConns    int    `yaml:"max_open_conns"`
	MaxIdleConns    int    `yaml:"max_idle_conns"`
	ConnMaxLifetime string `yaml:"conn_max_lifetime"`
}

// RedisConfig Redis 配置
type RedisConfig struct {
	Addr         string `yaml:"addr"`
	Password     string `yaml:"password"`
	DB           int    `yaml:"db"`
	DialTimeout  string `yaml:"dial_timeout"`
	ReadTimeout  string `yaml:"read_timeout"`
	WriteTimeout string `yaml:"write_timeout"`
	PoolSize     int    `yaml:"pool_size"`
	MinIdleConns int    `yaml:"min_idle_conns"`
}

// HertzConfig Hertz 框架配置（含高并发相关设置）
type HertzConfig struct {
	LogLevel     string          `yaml:"log_level"`
	LogPath      string          `yaml:"log_path"`
	ReadTimeout  string          `yaml:"read_timeout"`
	WriteTimeout string          `yaml:"write_timeout"`
	IdleTimeout  string          `yaml:"idle_timeout"`
	KeepAlive    bool            `yaml:"keep_alive"` // 连接池：是否开启 KeepAlive
	GOMAXPROCS   int             `yaml:"gomaxprocs"` // 协程模型：GOMAXPROCS 数量，0 表示不设置（使用默认值）
	RateLimit    RateLimitConfig `yaml:"rate_limit"` // 限流配置：支持分布式 Redis 限流
}

// RateLimitConfig 限流配置
type RateLimitConfig struct {
	RPS            int    `yaml:"rps"`              // 每秒请求数
	Burst          int    `yaml:"burst"`            // 突发容量
	UseRedis       bool   `yaml:"use_redis"`        // 是否使用 Redis 分布式限流
	RedisKeyPrefix string `yaml:"redis_key_prefix"` // Redis 键前缀，空则用 "rl:"
}

// EinoConfig Eino 框架配置
type EinoConfig struct {
	Model       string  `yaml:"model"`
	APIKey      string  `yaml:"api_key"`
	BaseURL     string  `yaml:"base_url"`
	MaxTokens   int     `yaml:"max_tokens"`
	Temperature float64 `yaml:"temperature"`
	RetryCount  int     `yaml:"retry_count"`
	RetryDelay  string  `yaml:"retry_delay"`
	// 推理成本控制：每用户每日 Token 配额（含 Reasoning Model R1/o3 等），0 表示不限制
	TokenQuotaPerUserPerDay int `yaml:"token_quota_per_user_per_day"`
}

// InterviewConfig 面试系统配置
type InterviewConfig struct {
	MaxDuration     string `yaml:"max_duration"`
	QuestionTimeout string `yaml:"question_timeout"`
	MaxQuestions    int    `yaml:"max_questions"`
	MinQuestions    int    `yaml:"min_questions"`
}

// SecurityConfig 安全性配置
type SecurityConfig struct {
	JWTSecret     string     `yaml:"jwt_secret"`
	JWTExpiration string     `yaml:"jwt_expiration"`
	CORS          CORSConfig `yaml:"cors"`
}

// GoogleConfig Google 搜索配置
type GoogleConfig struct {
	APIKey         string `yaml:"api_key"`
	SearchEngineID string `yaml:"search_engine_id"`
}

// OpenAIConfig OpenAI 配置
type OpenAIConfig struct {
	APIKey    string `yaml:"api_key"`
	ModelName string `yaml:"model_name"`
	BaseURL   string `yaml:"base_url"`
}

// LLMConfig LLM 大模型配置（全局统一使用）
type LLMConfig struct {
	APIKey       string `yaml:"api_key"`
	BaseURL      string `yaml:"base_url"`
	ModelName    string `yaml:"model_name"`
	ProviderName string `yaml:"provider_name"`
}

// AuthConfig 认证配置
type AuthConfig struct {
	DevAdminBypassEnabled  bool   `yaml:"dev_admin_bypass_enabled" env:"RAG_DEV_ADMIN_BYPASS_ENABLED"`
	JWTSecret              string `yaml:"jwt_secret" env:"JWT_SECRET"`
	AccessTokenTTL         string `yaml:"access_token_ttl" env:"ACCESS_TOKEN_TTL"`   // e.g. "2h"
	RefreshTokenTTL        string `yaml:"refresh_token_ttl" env:"REFRESH_TOKEN_TTL"` // e.g. "168h"
	BootstrapEnabled       bool   `yaml:"bootstrap_enabled" env:"BOOTSTRAP_ENABLED"`
	BootstrapAdminEmail    string `yaml:"bootstrap_admin_email" env:"BOOTSTRAP_ADMIN_EMAIL"`
	BootstrapAdminPassword string `yaml:"bootstrap_admin_password" env:"BOOTSTRAP_ADMIN_PASSWORD"`
	BootstrapAdminName     string `yaml:"bootstrap_admin_name" env:"BOOTSTRAP_ADMIN_NAME"`
	BootstrapTenantName    string `yaml:"bootstrap_tenant_name" env:"BOOTSTRAP_TENANT_NAME"`
}

// RAGConfig RAG 能力总开关
type RAGConfig struct {
	Share          ShareConfig            `yaml:"share"`
	AnswerStream   AnswerStreamConfig     `yaml:"answer_stream"`
	Agentic        AgenticRetrievalConfig `yaml:"agentic"`
	PageIndex      PageIndexConfig        `yaml:"pageindex"`
	Enabled        bool                   `yaml:"enabled"`
	Environment    string                 `yaml:"environment"`
	Auth           AuthConfig             `yaml:"auth"`
	DocumentParser DocumentParserConfig   `yaml:"document_parser"`
	FeatureFlags   RAGFeatureFlags        `yaml:"feature_flags"`
	Thresholds     RAGThresholds          `yaml:"thresholds"`
	SemanticCache  RAGSemanticCacheConfig `yaml:"semantic_cache"`
	Phase2         RAGPhase2Config        `yaml:"phase2"`
	Phase3         RAGPhase3Config        `yaml:"phase3"`
	Release        RAGReleaseConfig       `yaml:"release"`
	Cleaner        CleanerConfig          `yaml:"cleaner"`
}

// CleanerConfig cleaning pipeline config
type CleanerConfig struct {
	RemoveHeaderFooter       bool    `yaml:"remove_header_footer"`
	MergeBrokenLines         bool    `yaml:"merge_broken_lines"`
	StripHTML                bool    `yaml:"strip_html"`
	StripFrontMatter         bool    `yaml:"strip_front_matter"`
	MaxConsecutiveBlankLines int     `yaml:"max_consecutive_blank_lines"`
	MinValidCharRatio        float64 `yaml:"min_valid_char_ratio"`
	EnableDedup              bool    `yaml:"enable_dedup"`
	SimHashThreshold         int     `yaml:"simhash_threshold"`
	EnablePIIRedaction       bool    `yaml:"enable_pii_redaction"`
	Verbose                  bool    `yaml:"verbose"`
}

// DocumentParserConfig 文档解析器配置（支持多种解析引擎与 OCR 集成）
type DocumentParserConfig struct {
	Provider    string    `yaml:"provider" env:"DOCUMENT_PARSER_PROVIDER"`
	Engine      string    `yaml:"engine" env:"DOCUMENT_PARSER_ENGINE"`
	Endpoint    string    `yaml:"endpoint" env:"DOCUMENT_PARSER_ENDPOINT"`
	TimeoutMS   int       `yaml:"timeout_ms" env:"DOCUMENT_PARSER_TIMEOUT_MS"`
	StrictMode  bool      `yaml:"strict_mode" env:"DOCUMENT_PARSER_STRICT_MODE"`
	SaveSidecar bool      `yaml:"save_sidecar" env:"DOCUMENT_PARSER_SAVE_SIDECAR"`
	OCR         OCRConfig `yaml:"ocr"`
}

// OCRConfig OCR 光学字符识别配置
type OCRConfig struct {
	Provider  string `yaml:"provider" env:"OCR_PROVIDER"`
	Endpoint  string `yaml:"endpoint" env:"OCR_ENDPOINT"`
	TimeoutMS int    `yaml:"timeout_ms" env:"OCR_TIMEOUT_MS"`
}

// RAGFeatureFlags RAG 功能特性开关集合，控制各阶段策略与治理能力的启用状态
type RAGFeatureFlags struct {
	EnableProdGuard             bool `yaml:"enable_prod_guard"`
	EnableIngestRetry           bool `yaml:"enable_ingest_retry"`
	EnableRetrieveAudit         bool `yaml:"enable_retrieve_audit"`
	EnableHybridRetrieval       bool `yaml:"enable_hybrid_retrieval"`
	EnableQueryRewrite          bool `yaml:"enable_query_rewrite"`
	EnableDynamicTopK           bool `yaml:"enable_dynamic_topk"`
	EnableAdvancedRerank        bool `yaml:"enable_advanced_rerank"`
	EnableParentChildRetrieval  bool `yaml:"enable_parent_child_retrieval"`
	EnableStrategicTopK         bool `yaml:"enable_strategic_topk"`
	EnableEvidenceRefusal       bool `yaml:"enable_evidence_refusal"`
	EnableCitationConsistency   bool `yaml:"enable_citation_consistency"`
	EnableDomainTerms           bool `yaml:"enable_domain_terms"`
	EnableRouteSpecificRewrite  bool `yaml:"enable_route_specific_rewrite"`
	EnableModelAssistedRewrite  bool `yaml:"enable_model_assisted_rewrite"`
	EnableExperimentPlatform    bool `yaml:"enable_experiment_platform"`
	EnableIndexLifecycle        bool `yaml:"enable_index_lifecycle"`
	EnableCostDashboard         bool `yaml:"enable_cost_dashboard"`
	EnableComplianceAudit       bool `yaml:"enable_compliance_audit"`
	EnableWeeklyReport          bool `yaml:"enable_weekly_report"`
	EnableMilvusOpsTooling      bool `yaml:"enable_milvus_ops_tooling"`
	EnableCollectionSwitchGuard bool `yaml:"enable_collection_switch_guard"`
	EnableCostGovernance        bool `yaml:"enable_cost_governance"`
	EnableAuditCenter           bool `yaml:"enable_audit_center"`
	EnableVectorOps             bool `yaml:"enable_vector_ops"`
	EnableGovernanceAlerts      bool `yaml:"enable_governance_alerts"`
	EnableScheduledEvaluation   bool `yaml:"enable_scheduled_evaluation"`
	EnableSemanticCache         bool `yaml:"enable_semantic_cache"`
	EnableCleaning              bool `yaml:"enable_cleaning"`
	CleanerShadowMode           bool `yaml:"cleaner_shadow_mode"`
}

// RAGSemanticCacheConfig 语义缓存配置，用于缓存相似查询的检索结果以降低延迟
// RAGSemanticCacheConfig 保留旧配置名，C0 精确命中不使用相似度或候选数。
type RAGSemanticCacheConfig struct {
	SimilarityThreshold float64 `yaml:"similarity_threshold"`
	TTLSeconds          int     `yaml:"ttl_seconds"`
	MaxCandidates       int     `yaml:"max_candidates"`
	MaxEntriesPerScope  int     `yaml:"max_entries_per_scope"`
}

// RAGSemanticCacheContract 语义缓存契约定义，描述缓存作用域、绕过条件和返回策略
type RAGSemanticCacheContract struct {
	ScopeDimensions []string `json:"scope_dimensions"`
	BypassReasons   []string `json:"bypass_reasons"`
	ResultPayload   string   `json:"result_payload"`
	TopKPolicy      string   `json:"topk_policy"`
}

// Phase3StrategyFlags 返回 Phase 3 策略开关映射表，用于快速查询各策略的启用状态
func (f RAGFeatureFlags) Phase3StrategyFlags() map[string]bool {
	return map[string]bool{
		govdomain.FlagParentChildRetrieval: f.EnableParentChildRetrieval,
		govdomain.FlagStrategicTopK:        f.EnableStrategicTopK,
		govdomain.FlagEvidenceRefusal:      f.EnableEvidenceRefusal,
		govdomain.FlagCitationConsistency:  f.EnableCitationConsistency,
		govdomain.FlagDomainTerms:          f.EnableDomainTerms,
		govdomain.FlagRouteSpecificRewrite: f.EnableRouteSpecificRewrite,
		govdomain.FlagModelAssistedRewrite: f.EnableModelAssistedRewrite,
	}
}

// GetPhase3StrategyFlag 根据 flagKey 查询单个 Phase 3 策略开关的启用状态
func (f RAGFeatureFlags) GetPhase3StrategyFlag(flagKey string) (bool, bool) {
	switch flagKey {
	case govdomain.FlagParentChildRetrieval:
		return f.EnableParentChildRetrieval, true
	case govdomain.FlagStrategicTopK:
		return f.EnableStrategicTopK, true
	case govdomain.FlagEvidenceRefusal:
		return f.EnableEvidenceRefusal, true
	case govdomain.FlagCitationConsistency:
		return f.EnableCitationConsistency, true
	case govdomain.FlagDomainTerms:
		return f.EnableDomainTerms, true
	case govdomain.FlagRouteSpecificRewrite:
		return f.EnableRouteSpecificRewrite, true
	case govdomain.FlagModelAssistedRewrite:
		return f.EnableModelAssistedRewrite, true
	default:
		return false, false
	}
}

func (f *RAGFeatureFlags) normalizePhase4Aliases() {
	if f == nil {
		return
	}

	if f.EnableCostGovernance {
		f.EnableCostDashboard = true
	}
	if f.EnableCostDashboard {
		f.EnableCostGovernance = true
	}

	if f.EnableAuditCenter {
		f.EnableComplianceAudit = true
	}
	if f.EnableComplianceAudit {
		f.EnableAuditCenter = true
	}

	if f.EnableVectorOps {
		f.EnableMilvusOpsTooling = true
		f.EnableIndexLifecycle = true
		f.EnableCollectionSwitchGuard = true
	}
	if f.EnableMilvusOpsTooling || f.EnableIndexLifecycle || f.EnableCollectionSwitchGuard {
		f.EnableVectorOps = true
	}

	if f.EnableGovernanceAlerts {
		f.EnableExperimentPlatform = true
	}
	if f.EnableExperimentPlatform {
		f.EnableGovernanceAlerts = true
	}
}

// SetPhase3StrategyFlag 设置单个 Phase 3 策略开关，若 flagKey 无效则返回 false
func (f *RAGFeatureFlags) SetPhase3StrategyFlag(flagKey string, enabled bool) bool {
	if f == nil {
		return false
	}
	switch flagKey {
	case govdomain.FlagParentChildRetrieval:
		f.EnableParentChildRetrieval = enabled
	case govdomain.FlagStrategicTopK:
		f.EnableStrategicTopK = enabled
	case govdomain.FlagEvidenceRefusal:
		f.EnableEvidenceRefusal = enabled
	case govdomain.FlagCitationConsistency:
		f.EnableCitationConsistency = enabled
	case govdomain.FlagDomainTerms:
		f.EnableDomainTerms = enabled
	case govdomain.FlagRouteSpecificRewrite:
		f.EnableRouteSpecificRewrite = enabled
	case govdomain.FlagModelAssistedRewrite:
		f.EnableModelAssistedRewrite = enabled
	default:
		return false
	}
	return true
}

// RAGThresholds RAG 检索阈值配置，控制重试、超时和限流等运行时参数
type RAGThresholds struct {
	MaxRetryCount     int `yaml:"max_retry_count"`
	RetryBackoffMS    int `yaml:"retry_backoff_ms"`
	RetrieveTimeoutMS int `yaml:"retrieve_timeout_ms"`
	UserQPSLimit      int `yaml:"user_qps_limit"`
}

// RAGPhase2Config Phase 2 混合检索与重排配置，包含融合策略、TopK 参数和模型重排设置
type RAGPhase2Config struct {
	HybridDenseWeight    float64 `yaml:"hybrid_dense_weight"`
	HybridSparseWeight   float64 `yaml:"hybrid_sparse_weight"`
	FusionStrategy       string  `yaml:"fusion_strategy"`
	RRFK                 int     `yaml:"rrf_k"`
	RRFDenseWeight       float64 `yaml:"rrf_dense_weight"`
	RRFSparseWeight      float64 `yaml:"rrf_sparse_weight"`
	CandidateTopK        int     `yaml:"candidate_topk"`
	MinTopK              int     `yaml:"min_topk"`
	MaxTopK              int     `yaml:"max_topk"`
	TokenBudget          int     `yaml:"token_budget"`
	MinAnswerChunks      int     `yaml:"min_answer_chunks"`
	RewriteTimeoutMS     int     `yaml:"rewrite_timeout_ms"`
	RewriteMaxExpansions int     `yaml:"rewrite_max_expansions"`
	RerankTimeoutMS      int     `yaml:"rerank_timeout_ms"`
	RerankModel          string  `yaml:"rerank_model"`
	RerankAPIURL         string  `yaml:"rerank_api_url"`
	RerankAPIKey         string  `yaml:"-"`
}

// RAGPhase3Config Phase 3 高级检索策略配置，包含父子检索、策略 TopK、证据拒绝和引用一致性检查
type RAGPhase3Config struct {
	ParentChildFillStrategy     string  `yaml:"parent_child_fill_strategy"`
	ParentChildWindowSize       int     `yaml:"parent_child_window_size"`
	ParentChildMaxTokens        int     `yaml:"parent_child_max_tokens"`
	StrategicTopKMinK           int     `yaml:"strategic_topk_min_k"`
	StrategicTopKMaxK           int     `yaml:"strategic_topk_max_k"`
	StrategicTopKBudgetRatio    float64 `yaml:"strategic_topk_budget_ratio"`
	EvidenceMinRerankScore      float64 `yaml:"evidence_min_rerank_score"`
	EvidenceMinDensity          float64 `yaml:"evidence_min_density"`
	EvidenceMinCitationCoverage float64 `yaml:"evidence_min_citation_coverage"`
	CitationCheckThreshold      float64 `yaml:"citation_check_threshold"`
	CitationCheckVersion        string  `yaml:"citation_check_version"`
	DomainTermTimeoutMS         int     `yaml:"domain_term_timeout_ms"`
	ModelRewriteTimeoutMS       int     `yaml:"model_rewrite_timeout_ms"`
	ModelRewriteShadowRatio     float64 `yaml:"model_rewrite_shadow_ratio"`
}

// RAGReleaseConfig 灰度发布配置，控制分阶段放量策略与用户白名单
type RAGReleaseConfig struct {
	Enabled       bool     `yaml:"enabled"`
	Stage         string   `yaml:"stage"`
	InternalRoles []string `yaml:"internal_roles"`
	CanaryPercent int      `yaml:"canary_percent"`
	BatchPercent  int      `yaml:"batch_percent"`
	UserAllowlist []uint   `yaml:"user_allowlist"`
}

// RateLimitModelConfig 单个模型的限流配置
type RateLimitModelConfig struct {
	RPM int `yaml:"rpm"` // 每分钟最大请求数
	TPM int `yaml:"tpm"` // 每分钟最大 Token 数
}

// LLMRateLimitConfig LLM API 限流配置（与 Hertz 的 RateLimitConfig 区分）
type LLMRateLimitConfig struct {
	Enabled    bool                            `yaml:"enabled"`
	DefaultRPM int                             `yaml:"default_rpm"` // 默认 RPM 限制
	DefaultTPM int                             `yaml:"default_tpm"` // 默认 TPM 限制
	Models     map[string]RateLimitModelConfig `yaml:"models"`      // 按模型自定义限制
}

// Global 全局配置实例
//
// Deprecated: 直接读取 Global 存在数据竞争风险，新代码请改用 GetGlobal()
// 获取原子快照。保留该变量仅为向后兼容存量 config.Global.X 读取路径。
var Global Config

// globalPtr 全局配置的原子快照指针，配合 GetGlobal/SetGlobal 提供原子读写。
// 未导出（小写），同包测试可通过 Load()/Store() 保存与恢复状态。
var globalPtr atomic.Pointer[Config]

// GetGlobal 返回当前全局配置快照指针。
// 优先返回 atomic.Pointer 中已设置的快照；若未通过 SetGlobal 设置过，
// 则回退返回 &Global 以兼容存量读取路径。
func GetGlobal() *Config {
	if p := globalPtr.Load(); p != nil {
		return p
	}
	return &Global
}

// SetGlobal 原子替换全局配置快照。
// 若 c 为 nil 则直接返回（noop，不清空已有快照），避免误操作导致后续
// GetGlobal 回退到 &Global 造成读取到陈旧数据。
func SetGlobal(c *Config) {
	if c == nil {
		return
	}
	globalPtr.Store(c)
}

// LoadConfig 从文件加载配置
// 先对 YAML 原文做环境变量替换（${VAR} / $VAR），再反序列化到结构体。
// 这样所有配置字段自动支持环境变量注入，无需在 ExpandEnv 中逐字段维护。
func LoadConfig(configPath string) (*Config, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, err
	}

	expanded := expandEnvInBytes(data)

	cfg := Config{Milvus: MilvusConfig{BM25: DefaultBM25Config()}, RAG: RAGConfig{Share: DefaultShareConfig(), AnswerStream: DefaultAnswerStreamConfig(), Agentic: DefaultAgenticRetrievalConfig(), PageIndex: DefaultPageIndexConfig()}, Benchmark: BenchmarkConfig{EmbedMS: 25, RerankMS: 40}}
	if err = yaml.Unmarshal(expanded, &cfg); err != nil {
		return nil, err
	}

	env := normalizeRAGEnv(strings.TrimSpace(os.Getenv("APP_ENV")))
	if env == "" {
		env = normalizeRAGEnv(strings.TrimSpace(os.Getenv("RAG_ENV")))
	}
	if env == "" {
		env = normalizeRAGEnv(strings.TrimSpace(cfg.RAG.Environment))
	}
	if env == "" {
		env = "dev"
	}
	cfg.RAG.Environment = env

	loadedPaths := []string{configPath}
	for _, overlayPath := range buildConfigOverlayPaths(configPath, env) {
		overlayData, readErr := os.ReadFile(overlayPath)
		if readErr != nil {
			if os.IsNotExist(readErr) {
				continue
			}
			return nil, fmt.Errorf("failed to read overlay config %s: %w", overlayPath, readErr)
		}
		overlayExpanded := expandEnvInBytes(overlayData)
		if err = yaml.Unmarshal(overlayExpanded, &cfg); err != nil {
			return nil, fmt.Errorf("failed to parse overlay config %s: %w", overlayPath, err)
		}
		loadedPaths = append(loadedPaths, overlayPath)
	}
	cfg.RAG.Environment = env

	if err := cfg.applyRAGEnvOverrides(); err != nil {
		return nil, err
	}
	if err := cfg.configureDiagnostics(); err != nil {
		return nil, err
	}
	cfg.applyEmbeddingEnvOverrides()
	cfg.RAG.FeatureFlags.normalizePhase4Aliases()
	cfg.applyRAGDefaults()
	if err := cfg.Milvus.BM25.Validate(); err != nil {
		return nil, err
	}
	if err := cfg.RAG.Share.validate(); err != nil {
		return nil, err
	}
	if err := cfg.RAG.AnswerStream.validate(); err != nil {
		return nil, err
	}
	if err := cfg.RAG.Agentic.validate(); err != nil {
		return nil, err
	}
	if err := cfg.RAG.PageIndex.validate(); err != nil {
		return nil, err
	}
	if err := cfg.applyDocumentParserEnvOverrides(); err != nil {
		return nil, err
	}
	cfg.ConfigVersion = cfg.buildConfigVersion()
	if err := cfg.writePhase1BaselineSnapshot(configPath); err != nil {
		return nil, err
	}
	if err := cfg.writePhase2BaselineSnapshot(configPath); err != nil {
		return nil, err
	}
	if err := cfg.writePhase3BaselineSnapshot(configPath); err != nil {
		return nil, err
	}
	if err := cfg.writePhase3ChunkingBaselineSnapshot(configPath); err != nil {
		return nil, err
	}

	Global = cfg
	// 同步设置原子快照，确保通过 GetGlobal 读取的路径拿到最新配置
	SetGlobal(&cfg)
	log.Printf("配置加载成功 env=%s files=%s version=%s", cfg.RAG.Environment, strings.Join(loadedPaths, ","), cfg.ConfigVersion)
	cfg.LogRAGSnapshot()
	return &cfg, nil
}

// ValidateRAGPrerequisites 校验 RAG 启用时的最小必填项
func (c *Config) ValidateRAGPrerequisites() error {
	if c == nil {
		return fmt.Errorf("config is nil")
	}
	if !c.RAG.Enabled {
		return nil
	}

	if c.RAG.Share != (ShareConfig{}) {
		if err := c.RAG.Share.validate(); err != nil {
			return err
		}
	}
	if c.RAG.AnswerStream != (AnswerStreamConfig{}) {
		if err := c.RAG.AnswerStream.validate(); err != nil {
			return err
		}
	}
	if c.RAG.Agentic != (AgenticRetrievalConfig{}) {
		if err := c.RAG.Agentic.validate(); err != nil {
			return err
		}
	}
	if c.RAG.PageIndex != (PageIndexConfig{}) {
		if err := c.RAG.PageIndex.validate(); err != nil {
			return err
		}
	}
	if !isValidRAGEnv(c.RAG.Environment) {
		return fmt.Errorf("rag environment must be one of dev/staging/prod, got: %q", c.RAG.Environment)
	}

	if strings.TrimSpace(c.Milvus.Address) == "" {
		return fmt.Errorf("rag enabled but Milvus.Address is empty")
	}
	if strings.TrimSpace(c.Milvus.CollectionName) == "" {
		return fmt.Errorf("rag enabled but Milvus.CollectionName is empty")
	}
	if strings.TrimSpace(c.Embedding.Model) == "" {
		return fmt.Errorf("rag enabled but Embedding.Model is empty")
	}
	if strings.TrimSpace(c.Embedding.BaseURL) == "" {
		return fmt.Errorf("rag enabled but Embedding.BaseURL is empty")
	}
	if strings.TrimSpace(c.Embedding.APIKey) == "" &&
		(strings.TrimSpace(c.Embedding.AccessKey) == "" || strings.TrimSpace(c.Embedding.SecretKey) == "") {
		return fmt.Errorf("rag enabled but Embedding credential is missing: provide APIKey or AccessKey+SecretKey")
	}
	if c.Embedding.Dimensions <= 0 {
		return fmt.Errorf("rag enabled but Embedding.Dimensions must be > 0")
	}
	if c.Embedding.EnableCache {
		if c.Embedding.CacheTTLSeconds <= 0 {
			return fmt.Errorf("rag enabled but Embedding.CacheTTLSeconds must be > 0 when Embedding.EnableCache=true")
		}
		if c.Embedding.CacheMaxEntries <= 0 {
			return fmt.Errorf("rag enabled but Embedding.CacheMaxEntries must be > 0 when Embedding.EnableCache=true")
		}
	}

	if c.RAG.FeatureFlags.EnableProdGuard {
		if c.RAG.Thresholds.MaxRetryCount <= 0 {
			return fmt.Errorf("rag prod guard enabled but rag.thresholds.max_retry_count must be > 0")
		}
		if c.RAG.Thresholds.RetryBackoffMS <= 0 {
			return fmt.Errorf("rag prod guard enabled but rag.thresholds.retry_backoff_ms must be > 0")
		}
		if c.RAG.Thresholds.RetrieveTimeoutMS <= 0 {
			return fmt.Errorf("rag prod guard enabled but rag.thresholds.retrieve_timeout_ms must be > 0")
		}
		if c.RAG.Thresholds.UserQPSLimit <= 0 {
			return fmt.Errorf("rag prod guard enabled but rag.thresholds.user_qps_limit must be > 0")
		}
	}
	if c.RAG.FeatureFlags.EnableHybridRetrieval {
		if c.RAG.Phase2.HybridDenseWeight <= 0 {
			return fmt.Errorf("rag phase2 hybrid enabled but rag.phase2.hybrid_dense_weight must be > 0")
		}
		if c.RAG.Phase2.HybridSparseWeight <= 0 {
			return fmt.Errorf("rag phase2 hybrid enabled but rag.phase2.hybrid_sparse_weight must be > 0")
		}
		weightSum := c.RAG.Phase2.HybridDenseWeight + c.RAG.Phase2.HybridSparseWeight
		if weightSum < 0.999 || weightSum > 1.001 {
			return fmt.Errorf("rag phase2 hybrid enabled but dense+sparse weight must be 1.0, got %.4f", weightSum)
		}
		if c.RAG.Phase2.CandidateTopK <= 0 {
			return fmt.Errorf("rag phase2 hybrid enabled but rag.phase2.candidate_topk must be > 0")
		}
	}
	if c.RAG.FeatureFlags.EnableDynamicTopK {
		if c.RAG.Phase2.MinTopK <= 0 {
			return fmt.Errorf("rag dynamic topk enabled but rag.phase2.min_topk must be > 0")
		}
		if c.RAG.Phase2.MaxTopK <= 0 {
			return fmt.Errorf("rag dynamic topk enabled but rag.phase2.max_topk must be > 0")
		}
		if c.RAG.Phase2.MinTopK > c.RAG.Phase2.MaxTopK {
			return fmt.Errorf("rag dynamic topk enabled but rag.phase2.min_topk (%d) > rag.phase2.max_topk (%d)", c.RAG.Phase2.MinTopK, c.RAG.Phase2.MaxTopK)
		}
		if c.RAG.Phase2.CandidateTopK < c.RAG.Phase2.MaxTopK {
			return fmt.Errorf("rag dynamic topk enabled but rag.phase2.candidate_topk (%d) < rag.phase2.max_topk (%d)", c.RAG.Phase2.CandidateTopK, c.RAG.Phase2.MaxTopK)
		}
		if c.RAG.Phase2.TokenBudget < 0 {
			return fmt.Errorf("rag dynamic topk enabled but rag.phase2.token_budget must be >= 0")
		}
		if c.RAG.Phase2.MinAnswerChunks <= 0 {
			return fmt.Errorf("rag dynamic topk enabled but rag.phase2.min_answer_chunks must be > 0")
		}
	}
	if c.RAG.FeatureFlags.EnableQueryRewrite {
		if c.RAG.Phase2.RewriteTimeoutMS <= 0 {
			return fmt.Errorf("rag query rewrite enabled but rag.phase2.rewrite_timeout_ms must be > 0")
		}
		if c.RAG.Phase2.RewriteMaxExpansions <= 0 {
			return fmt.Errorf("rag query rewrite enabled but rag.phase2.rewrite_max_expansions must be > 0")
		}
	}
	if c.RAG.FeatureFlags.EnableAdvancedRerank {
		if c.RAG.Phase2.RerankTimeoutMS <= 0 {
			return fmt.Errorf("rag advanced rerank enabled but rag.phase2.rerank_timeout_ms must be > 0")
		}
		if strings.TrimSpace(c.RAG.Phase2.RerankModel) == "" {
			return fmt.Errorf("rag advanced rerank enabled but rag.phase2.rerank_model is empty")
		}
		if strings.TrimSpace(c.RAG.Phase2.RerankAPIURL) == "" {
			return fmt.Errorf("rag advanced rerank enabled but rag.phase2.rerank_api_url is empty")
		}
		if strings.TrimSpace(c.RAG.Phase2.RerankAPIKey) == "" {
			return fmt.Errorf("rag advanced rerank enabled but RAG_RERANK_API_KEY is empty")
		}
	}
	if c.RAG.FeatureFlags.EnableParentChildRetrieval {
		if !isValidParentChildFillStrategy(c.RAG.Phase3.ParentChildFillStrategy) {
			return fmt.Errorf("rag parent-child retrieval enabled but rag.phase3.parent_child_fill_strategy must be one of parent_only/sibling_window/section_window/child_first_with_parent_summary, got %q", c.RAG.Phase3.ParentChildFillStrategy)
		}
		if c.RAG.Phase3.ParentChildWindowSize < 0 {
			return fmt.Errorf("rag parent-child retrieval enabled but rag.phase3.parent_child_window_size must be >= 0")
		}
		if c.RAG.Phase3.ParentChildMaxTokens <= 0 {
			return fmt.Errorf("rag parent-child retrieval enabled but rag.phase3.parent_child_max_tokens must be > 0")
		}
	}
	if c.RAG.FeatureFlags.EnableStrategicTopK {
		if c.RAG.Phase3.StrategicTopKMinK <= 0 {
			return fmt.Errorf("rag strategic topk enabled but rag.phase3.strategic_topk_min_k must be > 0")
		}
		if c.RAG.Phase3.StrategicTopKMaxK <= 0 {
			return fmt.Errorf("rag strategic topk enabled but rag.phase3.strategic_topk_max_k must be > 0")
		}
		if c.RAG.Phase3.StrategicTopKMinK > c.RAG.Phase3.StrategicTopKMaxK {
			return fmt.Errorf("rag strategic topk enabled but rag.phase3.strategic_topk_min_k (%d) > rag.phase3.strategic_topk_max_k (%d)", c.RAG.Phase3.StrategicTopKMinK, c.RAG.Phase3.StrategicTopKMaxK)
		}
		if c.RAG.Phase3.StrategicTopKBudgetRatio <= 0 || c.RAG.Phase3.StrategicTopKBudgetRatio > 1 {
			return fmt.Errorf("rag strategic topk enabled but rag.phase3.strategic_topk_budget_ratio must be within (0,1], got %.4f", c.RAG.Phase3.StrategicTopKBudgetRatio)
		}
	}
	if c.RAG.FeatureFlags.EnableEvidenceRefusal {
		if !isNormalizedRatio(c.RAG.Phase3.EvidenceMinRerankScore) {
			return fmt.Errorf("rag evidence refusal enabled but rag.phase3.evidence_min_rerank_score must be within [0,1], got %.4f", c.RAG.Phase3.EvidenceMinRerankScore)
		}
		if !isNormalizedRatio(c.RAG.Phase3.EvidenceMinDensity) {
			return fmt.Errorf("rag evidence refusal enabled but rag.phase3.evidence_min_density must be within [0,1], got %.4f", c.RAG.Phase3.EvidenceMinDensity)
		}
		if !isNormalizedRatio(c.RAG.Phase3.EvidenceMinCitationCoverage) {
			return fmt.Errorf("rag evidence refusal enabled but rag.phase3.evidence_min_citation_coverage must be within [0,1], got %.4f", c.RAG.Phase3.EvidenceMinCitationCoverage)
		}
	}
	if c.RAG.FeatureFlags.EnableCitationConsistency {
		if !isNormalizedRatio(c.RAG.Phase3.CitationCheckThreshold) {
			return fmt.Errorf("rag citation consistency enabled but rag.phase3.citation_check_threshold must be within [0,1], got %.4f", c.RAG.Phase3.CitationCheckThreshold)
		}
		if strings.TrimSpace(c.RAG.Phase3.CitationCheckVersion) == "" {
			return fmt.Errorf("rag citation consistency enabled but rag.phase3.citation_check_version is empty")
		}
	}
	if c.RAG.FeatureFlags.EnableDomainTerms {
		if c.RAG.Phase3.DomainTermTimeoutMS <= 0 {
			return fmt.Errorf("rag domain terms enabled but rag.phase3.domain_term_timeout_ms must be > 0")
		}
	}
	if c.RAG.FeatureFlags.EnableModelAssistedRewrite {
		if c.RAG.Phase3.ModelRewriteTimeoutMS <= 0 {
			return fmt.Errorf("rag model-assisted rewrite enabled but rag.phase3.model_rewrite_timeout_ms must be > 0")
		}
		if c.RAG.Phase3.ModelRewriteShadowRatio < 0 || c.RAG.Phase3.ModelRewriteShadowRatio > 1 {
			return fmt.Errorf("rag model-assisted rewrite enabled but rag.phase3.model_rewrite_shadow_ratio must be within [0,1], got %.4f", c.RAG.Phase3.ModelRewriteShadowRatio)
		}
	}
	if c.RAG.FeatureFlags.EnableSemanticCache {
		if strings.TrimSpace(c.Redis.Addr) == "" {
			return fmt.Errorf("rag semantic cache enabled but redis.addr is empty")
		}
		if c.RAG.SemanticCache.SimilarityThreshold <= 0 || c.RAG.SemanticCache.SimilarityThreshold > 1 {
			return fmt.Errorf("rag semantic cache enabled but rag.semantic_cache.similarity_threshold must be within (0,1], got %.4f", c.RAG.SemanticCache.SimilarityThreshold)
		}
		if c.RAG.SemanticCache.TTLSeconds <= 0 {
			return fmt.Errorf("rag semantic cache enabled but rag.semantic_cache.ttl_seconds must be > 0")
		}
		if c.RAG.SemanticCache.MaxCandidates <= 0 {
			return fmt.Errorf("rag semantic cache enabled but rag.semantic_cache.max_candidates must be > 0")
		}
		if c.RAG.SemanticCache.MaxEntriesPerScope <= 0 {
			return fmt.Errorf("rag semantic cache enabled but rag.semantic_cache.max_entries_per_scope must be > 0")
		}
	}
	if c.RAG.Release.Enabled {
		if !isValidRAGReleaseStage(c.RAG.Release.Stage) {
			return fmt.Errorf("rag release enabled but rag.release.stage must be one of phase1/internal/small_flow/batch/full, got %q", c.RAG.Release.Stage)
		}
		if c.RAG.Release.CanaryPercent < 0 || c.RAG.Release.CanaryPercent > 100 {
			return fmt.Errorf("rag release enabled but rag.release.canary_percent must be within [0,100], got %d", c.RAG.Release.CanaryPercent)
		}
		if c.RAG.Release.BatchPercent < 0 || c.RAG.Release.BatchPercent > 100 {
			return fmt.Errorf("rag release enabled but rag.release.batch_percent must be within [0,100], got %d", c.RAG.Release.BatchPercent)
		}
		if normalizeRAGReleaseStage(c.RAG.Release.Stage) == "small_flow" && c.RAG.Release.CanaryPercent <= 0 {
			return fmt.Errorf("rag release enabled but rag.release.canary_percent must be > 0 when stage=small_flow")
		}
		if normalizeRAGReleaseStage(c.RAG.Release.Stage) == "batch" && c.RAG.Release.BatchPercent <= 0 {
			return fmt.Errorf("rag release enabled but rag.release.batch_percent must be > 0 when stage=batch")
		}
	}

	return nil
}

func (c *Config) applyRAGDefaults() {
	if c == nil {
		return
	}
	if c.Embedding.EnableCache {
		if c.Embedding.CacheTTLSeconds == 0 {
			c.Embedding.CacheTTLSeconds = 1800
		}
		if c.Embedding.CacheMaxEntries == 0 {
			c.Embedding.CacheMaxEntries = 2000
		}
	}
	if strings.TrimSpace(c.RAG.Environment) == "" {
		c.RAG.Environment = "dev"
	}
	if strings.TrimSpace(c.RAG.DocumentParser.Provider) == "" {
		c.RAG.DocumentParser.Provider = "http"
	}
	if strings.TrimSpace(c.RAG.DocumentParser.Engine) == "" {
		c.RAG.DocumentParser.Engine = "docling"
	}
	if c.RAG.DocumentParser.TimeoutMS <= 0 {
		c.RAG.DocumentParser.TimeoutMS = 60000
	}
	c.RAG.DocumentParser.StrictMode = true
	c.RAG.DocumentParser.SaveSidecar = true
	if strings.TrimSpace(c.RAG.DocumentParser.OCR.Provider) == "" {
		c.RAG.DocumentParser.OCR.Provider = "http"
	}
	if c.RAG.DocumentParser.OCR.TimeoutMS <= 0 {
		c.RAG.DocumentParser.OCR.TimeoutMS = 30000
	}
	if !c.RAG.FeatureFlags.EnableProdGuard || c.RAG.Environment != "prod" {
		if c.RAG.Thresholds.MaxRetryCount <= 0 {
			c.RAG.Thresholds.MaxRetryCount = 3
		}
		if c.RAG.Thresholds.RetryBackoffMS <= 0 {
			c.RAG.Thresholds.RetryBackoffMS = 500
		}
		if c.RAG.Thresholds.RetrieveTimeoutMS <= 0 {
			c.RAG.Thresholds.RetrieveTimeoutMS = 3000
		}
		if c.RAG.Thresholds.UserQPSLimit <= 0 {
			c.RAG.Thresholds.UserQPSLimit = 20
		}
	}
	if c.RAG.Phase2.HybridDenseWeight <= 0 {
		c.RAG.Phase2.HybridDenseWeight = 0.7
	}
	if c.RAG.Phase2.HybridSparseWeight <= 0 {
		c.RAG.Phase2.HybridSparseWeight = 0.3
	}
	if strings.TrimSpace(c.RAG.Phase2.FusionStrategy) == "" {
		c.RAG.Phase2.FusionStrategy = "minmax_v1"
	}
	if c.RAG.Phase2.RRFK <= 0 {
		c.RAG.Phase2.RRFK = 60
	}
	if c.RAG.Phase2.RRFDenseWeight <= 0 {
		c.RAG.Phase2.RRFDenseWeight = 1.0
	}
	if c.RAG.Phase2.RRFSparseWeight <= 0 {
		c.RAG.Phase2.RRFSparseWeight = 1.0
	}
	if c.RAG.Phase2.CandidateTopK <= 0 {
		c.RAG.Phase2.CandidateTopK = 10
	}
	if c.RAG.Phase2.MinTopK <= 0 {
		c.RAG.Phase2.MinTopK = 3
	}
	if c.RAG.Phase2.MaxTopK <= 0 {
		c.RAG.Phase2.MaxTopK = 8
	}
	if c.RAG.Phase2.TokenBudget < 0 {
		c.RAG.Phase2.TokenBudget = 0
	}
	if c.RAG.Phase2.MinAnswerChunks <= 0 {
		c.RAG.Phase2.MinAnswerChunks = 2
	}
	if c.RAG.Phase2.RewriteTimeoutMS <= 0 {
		c.RAG.Phase2.RewriteTimeoutMS = 120
	}
	if c.RAG.Phase2.RewriteMaxExpansions <= 0 {
		c.RAG.Phase2.RewriteMaxExpansions = 3
	}
	if c.RAG.Phase2.RerankTimeoutMS <= 0 {
		c.RAG.Phase2.RerankTimeoutMS = 250
	}
	if strings.TrimSpace(c.RAG.Phase2.RerankModel) == "" {
		c.RAG.Phase2.RerankModel = "jaccard-v1"
	}
	if c.RAG.SemanticCache.SimilarityThreshold <= 0 {
		c.RAG.SemanticCache.SimilarityThreshold = 0.92
	}
	if c.RAG.SemanticCache.TTLSeconds <= 0 {
		c.RAG.SemanticCache.TTLSeconds = 900
	}
	if c.RAG.SemanticCache.MaxCandidates <= 0 {
		c.RAG.SemanticCache.MaxCandidates = 20
	}
	if c.RAG.SemanticCache.MaxEntriesPerScope <= 0 {
		c.RAG.SemanticCache.MaxEntriesPerScope = 200
	}
	if strings.TrimSpace(c.RAG.Phase2.FusionStrategy) == "" {
		c.RAG.Phase2.FusionStrategy = "minmax_v1"
	}
	if c.RAG.Phase2.RRFK <= 0 {
		c.RAG.Phase2.RRFK = 60
	}
	if c.RAG.Phase2.RRFDenseWeight <= 0 {
		c.RAG.Phase2.RRFDenseWeight = c.RAG.Phase2.HybridDenseWeight
	}
	if c.RAG.Phase2.RRFSparseWeight <= 0 {
		c.RAG.Phase2.RRFSparseWeight = c.RAG.Phase2.HybridSparseWeight
	}
	if strings.TrimSpace(c.RAG.Release.Stage) == "" {
		c.RAG.Release.Stage = "full"
	}
	if len(c.RAG.Release.InternalRoles) == 0 {
		c.RAG.Release.InternalRoles = []string{"admin"}
	}
	if c.RAG.Release.CanaryPercent <= 0 {
		c.RAG.Release.CanaryPercent = 5
	}
	if c.RAG.Release.BatchPercent <= 0 {
		c.RAG.Release.BatchPercent = 25
	}
	if strings.TrimSpace(c.RAG.Phase3.ParentChildFillStrategy) == "" {
		c.RAG.Phase3.ParentChildFillStrategy = "section_window"
	}
	if c.RAG.Phase3.ParentChildWindowSize < 0 {
		c.RAG.Phase3.ParentChildWindowSize = 0
	}
	if c.RAG.Phase3.ParentChildMaxTokens <= 0 {
		c.RAG.Phase3.ParentChildMaxTokens = 1200
	}
	if c.RAG.Phase3.StrategicTopKMinK <= 0 {
		c.RAG.Phase3.StrategicTopKMinK = 2
	}
	if c.RAG.Phase3.StrategicTopKMaxK <= 0 {
		c.RAG.Phase3.StrategicTopKMaxK = 8
	}
	if c.RAG.Phase3.StrategicTopKBudgetRatio <= 0 {
		c.RAG.Phase3.StrategicTopKBudgetRatio = 0.6
	}
	if c.RAG.Phase3.EvidenceMinRerankScore <= 0 {
		c.RAG.Phase3.EvidenceMinRerankScore = 0.55
	}
	if c.RAG.Phase3.EvidenceMinDensity <= 0 {
		c.RAG.Phase3.EvidenceMinDensity = 0.2
	}
	if c.RAG.Phase3.EvidenceMinCitationCoverage <= 0 {
		c.RAG.Phase3.EvidenceMinCitationCoverage = 0.5
	}
	if c.RAG.Phase3.CitationCheckThreshold <= 0 {
		c.RAG.Phase3.CitationCheckThreshold = 0.7
	}
	if strings.TrimSpace(c.RAG.Phase3.CitationCheckVersion) == "" {
		c.RAG.Phase3.CitationCheckVersion = "phase3-citation-v1"
	}
	// Auth TTL defaults
	if strings.TrimSpace(c.RAG.Auth.AccessTokenTTL) == "" {
		c.RAG.Auth.AccessTokenTTL = "2h"
	}
	if strings.TrimSpace(c.RAG.Auth.RefreshTokenTTL) == "" {
		c.RAG.Auth.RefreshTokenTTL = "168h"
	}
	if c.RAG.Phase3.DomainTermTimeoutMS <= 0 {
		c.RAG.Phase3.DomainTermTimeoutMS = 80
	}
	if c.RAG.Phase3.ModelRewriteTimeoutMS <= 0 {
		c.RAG.Phase3.ModelRewriteTimeoutMS = 150
	}
	if c.RAG.Phase3.ModelRewriteShadowRatio <= 0 {
		c.RAG.Phase3.ModelRewriteShadowRatio = 0.1
	}
	if strings.TrimSpace(c.DocumentSplitter.ContextualEmbeddingStrategy) == "" {
		c.DocumentSplitter.ContextualEmbeddingStrategy = "title_section_v1"
	}
	if c.DocumentSplitter.ContextualEmbeddingMaxPrefixChars <= 0 {
		c.DocumentSplitter.ContextualEmbeddingMaxPrefixChars = 400
	}
	if c.DocumentSplitter.ContextualEmbeddingMaxContentChars <= 0 {
		c.DocumentSplitter.ContextualEmbeddingMaxContentChars = 3000
	}
	if c.DocumentSplitter.EmbeddingContentMaxLength <= 0 {
		c.DocumentSplitter.EmbeddingContentMaxLength = 1200
	}
	if c.DocumentSplitter.SemanticMinBlockSize <= 0 {
		c.DocumentSplitter.SemanticMinBlockSize = 1200
	}
	if c.DocumentSplitter.SemanticTargetChunkSize <= 0 {
		c.DocumentSplitter.SemanticTargetChunkSize = 1000
	}
	if c.DocumentSplitter.SemanticMaxChunkSize <= 0 {
		c.DocumentSplitter.SemanticMaxChunkSize = 1400
	}
	if c.DocumentSplitter.SemanticBreakpointPercentile <= 0 {
		c.DocumentSplitter.SemanticBreakpointPercentile = 20
	}
	if c.DocumentSplitter.SemanticMinSentencesPerChunk <= 0 {
		c.DocumentSplitter.SemanticMinSentencesPerChunk = 2
	}
	if strings.TrimSpace(c.DocumentSplitter.AgenticChunkingMode) == "" {
		c.DocumentSplitter.AgenticChunkingMode = "shadow"
	}
	if c.DocumentSplitter.AgenticChunkingMaxDocumentChars <= 0 {
		c.DocumentSplitter.AgenticChunkingMaxDocumentChars = 30000
	}
}

func (c *Config) applyRAGEnvOverrides() error {
	if host := strings.TrimSpace(os.Getenv("RAG_LISTEN_HOST")); host != "" {
		c.Host = host
	}
	if c == nil {
		return fmt.Errorf("config is nil")
	}
	if value, ok, err := readEnvBool("RAG_ENABLED"); err != nil {
		return err
	} else if ok {
		c.RAG.Enabled = value
	}
	if value, ok, err := readEnvBool("RAG_ENABLE_PROD_GUARD"); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableProdGuard = value
	}
	if value, ok, err := readEnvBool("RAG_ENABLE_INGEST_RETRY"); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableIngestRetry = value
	}
	if value, ok, err := readEnvBool("RAG_ENABLE_RETRIEVE_AUDIT"); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableRetrieveAudit = value
	}
	if value, ok, err := readEnvBool("RAG_ENABLE_HYBRID_RETRIEVAL"); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableHybridRetrieval = value
	}
	if value, ok, err := readEnvBool("RAG_ENABLE_QUERY_REWRITE"); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableQueryRewrite = value
	}
	if value, ok, err := readEnvBool("RAG_ENABLE_DYNAMIC_TOPK"); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableDynamicTopK = value
	}
	if value, ok, err := readEnvBool("RAG_ENABLE_ADVANCED_RERANK"); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableAdvancedRerank = value
	}
	if value, ok, err := readEnvBool("RAG_ENABLE_PARENT_CHILD_RETRIEVAL"); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableParentChildRetrieval = value
	}
	if value, ok, err := readEnvBool("RAG_ENABLE_STRATEGIC_TOPK"); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableStrategicTopK = value
	}
	if value, ok, err := readEnvBool("RAG_ENABLE_EVIDENCE_REFUSAL"); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableEvidenceRefusal = value
	}
	if value, ok, err := readEnvBool("RAG_ENABLE_CITATION_CONSISTENCY"); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableCitationConsistency = value
	}
	if value, ok, err := readEnvBool("RAG_ENABLE_DOMAIN_TERMS"); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableDomainTerms = value
	}
	if value, ok, err := readEnvBool("RAG_ENABLE_ROUTE_SPECIFIC_REWRITE"); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableRouteSpecificRewrite = value
	}
	if value, ok, err := readEnvBool("RAG_ENABLE_MODEL_ASSISTED_REWRITE"); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableModelAssistedRewrite = value
	}
	if value, ok, err := readEnvBoolAny(govdomain.FlagGovernanceAlerts, govdomain.FlagExperimentPlatform); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableExperimentPlatform = value
		c.RAG.FeatureFlags.EnableGovernanceAlerts = value
	}
	if value, ok, err := readEnvBoolAny(govdomain.FlagVectorOps, govdomain.FlagIndexLifecycle); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableIndexLifecycle = value
		c.RAG.FeatureFlags.EnableVectorOps = value
	}
	if value, ok, err := readEnvBoolAny(govdomain.FlagCostGovernance, govdomain.FlagCostDashboard); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableCostDashboard = value
		c.RAG.FeatureFlags.EnableCostGovernance = value
	}
	if value, ok, err := readEnvBoolAny(govdomain.FlagAuditCenter, govdomain.FlagComplianceAudit); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableComplianceAudit = value
		c.RAG.FeatureFlags.EnableAuditCenter = value
	}
	if value, ok, err := readEnvBool(govdomain.FlagWeeklyReport); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableWeeklyReport = value
	}
	if value, ok, err := readEnvBoolAny(govdomain.FlagVectorOps, govdomain.FlagMilvusOpsTooling); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableMilvusOpsTooling = value
		c.RAG.FeatureFlags.EnableVectorOps = value
	}
	if value, ok, err := readEnvBoolAny(govdomain.FlagVectorOps, govdomain.FlagCollectionSwitchGuard); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableCollectionSwitchGuard = value
		c.RAG.FeatureFlags.EnableVectorOps = value
	}
	if value, ok, err := readEnvBool("RAG_ENABLE_SCHEDULED_EVALUATION"); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableScheduledEvaluation = value
	}
	if value, ok, err := readEnvBool("RAG_ENABLE_SEMANTIC_CACHE"); err != nil {
		return err
	} else if ok {
		c.RAG.FeatureFlags.EnableSemanticCache = value
	}
	if value, ok, err := readEnvInt("RAG_MAX_RETRY_COUNT"); err != nil {
		return err
	} else if ok {
		c.RAG.Thresholds.MaxRetryCount = value
	}
	if value, ok, err := readEnvInt("RAG_RETRY_BACKOFF_MS"); err != nil {
		return err
	} else if ok {
		c.RAG.Thresholds.RetryBackoffMS = value
	}
	if value, ok, err := readEnvInt("RAG_RETRIEVE_TIMEOUT_MS"); err != nil {
		return err
	} else if ok {
		c.RAG.Thresholds.RetrieveTimeoutMS = value
	}
	if value, ok, err := readEnvInt("RAG_USER_QPS_LIMIT"); err != nil {
		return err
	} else if ok {
		c.RAG.Thresholds.UserQPSLimit = value
	}
	if value, ok, err := readEnvFloat64("RAG_SEMANTIC_CACHE_SIMILARITY_THRESHOLD"); err != nil {
		return err
	} else if ok {
		c.RAG.SemanticCache.SimilarityThreshold = value
	}
	if value, ok, err := readEnvInt("RAG_SEMANTIC_CACHE_TTL_SECONDS"); err != nil {
		return err
	} else if ok {
		c.RAG.SemanticCache.TTLSeconds = value
	}
	if value, ok, err := readEnvInt("RAG_SEMANTIC_CACHE_MAX_CANDIDATES"); err != nil {
		return err
	} else if ok {
		c.RAG.SemanticCache.MaxCandidates = value
	}
	if value, ok, err := readEnvInt("RAG_SEMANTIC_CACHE_MAX_ENTRIES_PER_SCOPE"); err != nil {
		return err
	} else if ok {
		c.RAG.SemanticCache.MaxEntriesPerScope = value
	}
	if value, ok, err := readEnvBool("EMBEDDING_ENABLE_CACHE"); err != nil {
		return err
	} else if ok {
		c.Embedding.EnableCache = value
	}
	if value, ok, err := readEnvInt("EMBEDDING_CACHE_TTL_SECONDS"); err != nil {
		return err
	} else if ok {
		c.Embedding.CacheTTLSeconds = value
	}
	if value, ok, err := readEnvInt("EMBEDDING_CACHE_MAX_ENTRIES"); err != nil {
		return err
	} else if ok {
		c.Embedding.CacheMaxEntries = value
	}
	if value, ok := os.LookupEnv("RAG_FUSION_STRATEGY"); ok {
		c.RAG.Phase2.FusionStrategy = normalizeFusionStrategy(value)
	}
	if value, ok, err := readEnvInt("RAG_RRF_K"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase2.RRFK = value
	}
	if value, ok, err := readEnvFloat64("RAG_RRF_DENSE_WEIGHT"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase2.RRFDenseWeight = value
	}
	if value, ok, err := readEnvFloat64("RAG_RRF_SPARSE_WEIGHT"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase2.RRFSparseWeight = value
	}
	if value, ok, err := readEnvFloat64("RAG_HYBRID_DENSE_WEIGHT"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase2.HybridDenseWeight = value
	}
	if value, ok, err := readEnvFloat64("RAG_HYBRID_SPARSE_WEIGHT"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase2.HybridSparseWeight = value
	}
	if value, ok, err := readEnvInt("RAG_CANDIDATE_TOPK"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase2.CandidateTopK = value
	}
	if value, ok, err := readEnvInt("RAG_MIN_TOPK"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase2.MinTopK = value
	}
	if value, ok, err := readEnvInt("RAG_MAX_TOPK"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase2.MaxTopK = value
	}
	if value, ok, err := readEnvInt("RAG_TOKEN_BUDGET"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase2.TokenBudget = value
	}
	if value, ok, err := readEnvInt("RAG_MIN_ANSWER_CHUNKS"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase2.MinAnswerChunks = value
	}
	if value, ok, err := readEnvInt("RAG_REWRITE_TIMEOUT_MS"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase2.RewriteTimeoutMS = value
	}
	if value, ok, err := readEnvInt("RAG_REWRITE_MAX_EXPANSIONS"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase2.RewriteMaxExpansions = value
	}
	if value, ok, err := readEnvInt("RAG_RERANK_TIMEOUT_MS"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase2.RerankTimeoutMS = value
	}
	if value, ok := os.LookupEnv("RAG_RERANK_MODEL"); ok {
		c.RAG.Phase2.RerankModel = strings.TrimSpace(value)
	}
	if value, ok := os.LookupEnv("RAG_RERANK_API_URL"); ok {
		c.RAG.Phase2.RerankAPIURL = strings.TrimSpace(value)
	}
	if value, ok := os.LookupEnv("RAG_RERANK_API_KEY"); ok {
		c.RAG.Phase2.RerankAPIKey = strings.TrimSpace(value)
	}
	if value, ok := os.LookupEnv("RAG_PARENT_CHILD_FILL_STRATEGY"); ok {
		c.RAG.Phase3.ParentChildFillStrategy = strings.TrimSpace(value)
	}
	if value, ok, err := readEnvInt("RAG_PARENT_CHILD_WINDOW_SIZE"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase3.ParentChildWindowSize = value
	}
	if value, ok, err := readEnvInt("RAG_PARENT_CHILD_MAX_TOKENS"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase3.ParentChildMaxTokens = value
	}
	if value, ok, err := readEnvInt("RAG_STRATEGIC_TOPK_MIN_K"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase3.StrategicTopKMinK = value
	}
	if value, ok, err := readEnvInt("RAG_STRATEGIC_TOPK_MAX_K"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase3.StrategicTopKMaxK = value
	}
	if value, ok, err := readEnvFloat64("RAG_STRATEGIC_TOPK_BUDGET_RATIO"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase3.StrategicTopKBudgetRatio = value
	}
	if value, ok, err := readEnvFloat64("RAG_EVIDENCE_MIN_RERANK_SCORE"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase3.EvidenceMinRerankScore = value
	}
	if value, ok, err := readEnvFloat64("RAG_EVIDENCE_MIN_DENSITY"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase3.EvidenceMinDensity = value
	}
	if value, ok, err := readEnvFloat64("RAG_EVIDENCE_MIN_CITATION_COVERAGE"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase3.EvidenceMinCitationCoverage = value
	}
	if value, ok, err := readEnvFloat64("RAG_CITATION_CHECK_THRESHOLD"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase3.CitationCheckThreshold = value
	}
	if value, ok := os.LookupEnv("RAG_CITATION_CHECK_VERSION"); ok {
		c.RAG.Phase3.CitationCheckVersion = strings.TrimSpace(value)
	}
	if value, ok, err := readEnvInt("RAG_DOMAIN_TERM_TIMEOUT_MS"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase3.DomainTermTimeoutMS = value
	}
	if value, ok, err := readEnvInt("RAG_MODEL_REWRITE_TIMEOUT_MS"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase3.ModelRewriteTimeoutMS = value
	}
	if value, ok, err := readEnvFloat64("RAG_MODEL_REWRITE_SHADOW_RATIO"); err != nil {
		return err
	} else if ok {
		c.RAG.Phase3.ModelRewriteShadowRatio = value
	}
	if value, ok, err := readEnvBool("RAG_RELEASE_ENABLED"); err != nil {
		return err
	} else if ok {
		c.RAG.Release.Enabled = value
	}
	if value, ok := os.LookupEnv("RAG_RELEASE_STAGE"); ok {
		c.RAG.Release.Stage = strings.TrimSpace(value)
	}
	if value, ok, err := readEnvInt("RAG_RELEASE_CANARY_PERCENT"); err != nil {
		return err
	} else if ok {
		c.RAG.Release.CanaryPercent = value
	}
	if value, ok, err := readEnvInt("RAG_RELEASE_BATCH_PERCENT"); err != nil {
		return err
	} else if ok {
		c.RAG.Release.BatchPercent = value
	}
	if value, ok := os.LookupEnv("RAG_RELEASE_INTERNAL_ROLES"); ok {
		c.RAG.Release.InternalRoles = readEnvCSVStrings(value)
	}
	if values, ok, err := readEnvUintSlice("RAG_RELEASE_USER_ALLOWLIST"); err != nil {
		return err
	} else if ok {
		c.RAG.Release.UserAllowlist = values
	}
	// Auth env overrides
	if value, ok, err := readEnvBool("RAG_DEV_ADMIN_BYPASS_ENABLED"); err != nil {
		return err
	} else if ok {
		c.RAG.Auth.DevAdminBypassEnabled = value
	}
	if value, ok := os.LookupEnv("JWT_SECRET"); ok {
		c.RAG.Auth.JWTSecret = strings.TrimSpace(value)
		c.Security.JWTSecret = c.RAG.Auth.JWTSecret
	}
	if value, ok := os.LookupEnv("ACCESS_TOKEN_TTL"); ok {
		c.RAG.Auth.AccessTokenTTL = strings.TrimSpace(value)
	}
	if value, ok := os.LookupEnv("REFRESH_TOKEN_TTL"); ok {
		c.RAG.Auth.RefreshTokenTTL = strings.TrimSpace(value)
	}
	if value, ok, err := readEnvBool("BOOTSTRAP_ENABLED"); err != nil {
		return err
	} else if ok {
		c.RAG.Auth.BootstrapEnabled = value
	}
	if value, ok := os.LookupEnv("BOOTSTRAP_ADMIN_EMAIL"); ok {
		c.RAG.Auth.BootstrapAdminEmail = strings.TrimSpace(value)
	}
	if value, ok := os.LookupEnv("BOOTSTRAP_ADMIN_PASSWORD"); ok {
		c.RAG.Auth.BootstrapAdminPassword = strings.TrimSpace(value)
	}
	if value, ok := os.LookupEnv("BOOTSTRAP_ADMIN_NAME"); ok {
		c.RAG.Auth.BootstrapAdminName = strings.TrimSpace(value)
	}
	if value, ok := os.LookupEnv("BOOTSTRAP_TENANT_NAME"); ok {
		c.RAG.Auth.BootstrapTenantName = strings.TrimSpace(value)
	}
	return nil
}

func (c *Config) applyDocumentParserEnvOverrides() error {
	if c == nil {
		return fmt.Errorf("config is nil")
	}
	if value, ok := os.LookupEnv("DOCUMENT_PARSER_PROVIDER"); ok {
		c.RAG.DocumentParser.Provider = strings.TrimSpace(value)
	}
	if value, ok := os.LookupEnv("DOCUMENT_PARSER_ENGINE"); ok {
		c.RAG.DocumentParser.Engine = strings.TrimSpace(value)
	}
	if value, ok := os.LookupEnv("DOCUMENT_PARSER_ENDPOINT"); ok {
		c.RAG.DocumentParser.Endpoint = strings.TrimSpace(value)
	}
	if value, ok, err := readEnvInt("DOCUMENT_PARSER_TIMEOUT_MS"); err != nil {
		return err
	} else if ok {
		c.RAG.DocumentParser.TimeoutMS = value
	}
	if value, ok, err := readEnvBool("DOCUMENT_PARSER_STRICT_MODE"); err != nil {
		return err
	} else if ok {
		c.RAG.DocumentParser.StrictMode = value
	}
	if value, ok, err := readEnvBool("DOCUMENT_PARSER_SAVE_SIDECAR"); err != nil {
		return err
	} else if ok {
		c.RAG.DocumentParser.SaveSidecar = value
	}
	if value, ok := os.LookupEnv("OCR_PROVIDER"); ok {
		c.RAG.DocumentParser.OCR.Provider = strings.TrimSpace(value)
	}
	if value, ok := os.LookupEnv("OCR_ENDPOINT"); ok {
		c.RAG.DocumentParser.OCR.Endpoint = strings.TrimSpace(value)
	}
	if value, ok, err := readEnvInt("OCR_TIMEOUT_MS"); err != nil {
		return err
	} else if ok {
		c.RAG.DocumentParser.OCR.TimeoutMS = value
	}
	return nil
}

func (c *Config) applyEmbeddingEnvOverrides() {
	if c == nil {
		return
	}
	provider := strings.ToLower(strings.TrimSpace(c.Embedding.Provider))
	if provider != "ark" {
		return
	}
	if !isUnsetEnvPlaceholder(c.Embedding.ArkAPIType) {
		return
	}
	if value := strings.TrimSpace(os.Getenv("ARK_EMBEDDING_API_TYPE")); value != "" {
		c.Embedding.ArkAPIType = value
	}
}

func isUnsetEnvPlaceholder(value string) bool {
	trimmed := strings.TrimSpace(value)
	return trimmed == "" || strings.Contains(trimmed, "$")
}

// GetAccessTokenTTL 解析 access token TTL 配置，返回 time.Duration
func (c *AuthConfig) GetAccessTokenTTL() time.Duration {
	ttl := strings.TrimSpace(c.AccessTokenTTL)
	if ttl == "" {
		ttl = "2h"
	}
	d, err := time.ParseDuration(ttl)
	if err != nil {
		return 2 * time.Hour
	}
	return d
}

// GetRefreshTokenTTL 解析 refresh token TTL 配置，返回 time.Duration
func (c *AuthConfig) GetRefreshTokenTTL() time.Duration {
	ttl := strings.TrimSpace(c.RefreshTokenTTL)
	if ttl == "" {
		ttl = "168h"
	}
	d, err := time.ParseDuration(ttl)
	if err != nil {
		return 168 * time.Hour
	}
	return d
}

// ValidateAuthProductionSafety 生产环境认证安全检查
func (c *Config) ValidateAuthProductionSafety() error {
	if c == nil {
		return fmt.Errorf("config is nil")
	}
	prod := normalizeRAGEnv(c.RAG.Environment) == "prod"
	host := strings.TrimSpace(c.Host)
	if c.RAG.Auth.DevAdminBypassEnabled && (prod || !(strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback())) {
		return fmt.Errorf("开发旁路仅允许非生产环境的回环监听")
	}
	if c.RAG.Auth.BootstrapEnabled {
		if prod {
			return fmt.Errorf("生产环境禁止 bootstrap")
		}
		password := strings.TrimSpace(c.RAG.Auth.BootstrapAdminPassword)
		classes := 0
		for _, match := range []func(rune) bool{unicode.IsUpper, unicode.IsLower, unicode.IsDigit, func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }} {
			if strings.IndexFunc(password, match) >= 0 {
				classes++
			}
		}
		if len(password) < 12 || len(password) > 72 || classes < 3 || strings.Contains(strings.ToLower(password), "password") || strings.EqualFold(password, "Admin@123456") {
			return fmt.Errorf("bootstrap 需要 12 至 72 字节且至少含三类字符的独立强口令")
		}
	}
	if len(strings.TrimSpace(c.RAG.Auth.JWTSecret)) < 32 {
		return fmt.Errorf("JWT 签名密钥须至少 32 字节")
	}
	return nil
}

func (c *Config) buildConfigVersion() string {
	data, err := yaml.Marshal(c)
	if err != nil {
		return "unknown"
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

// LogRAGSnapshot 输出 RAG 全量配置快照日志，用于启动时配置审计和问题排查
func (c *Config) LogRAGSnapshot() {
	if c == nil {
		return
	}
	semanticCacheContract := c.SemanticCacheContract()
	log.Printf(
		"[RAG:L0] snapshot version=%s strategy_digest=%s env=%s enabled=%t flags={prod_guard:%t ingest_retry:%t retrieve_audit:%t hybrid:%t rewrite:%t dynamic_topk:%t adv_rerank:%t parent_child:%t strategic_topk:%t evidence_refusal:%t citation_consistency:%t domain_terms:%t route_specific_rewrite:%t model_assisted_rewrite:%t experiment_platform:%t index_lifecycle:%t cost_dashboard:%t compliance_audit:%t weekly_report:%t milvus_ops_tooling:%t collection_switch_guard:%t cost_governance:%t audit_center:%t vector_ops:%t governance_alerts:%t semantic_cache:%t} thresholds={max_retry_count:%d retry_backoff_ms:%d retrieve_timeout_ms:%d user_qps_limit:%d} semantic_cache={threshold:%.3f ttl_seconds:%d max_candidates:%d max_entries_per_scope:%d scope:%s bypass:%s payload:%s topk:%s} phase2={fusion_strategy:%s rrf_k:%d rrf_dense_weight:%.3f rrf_sparse_weight:%.3f hybrid_dense_weight:%.3f hybrid_sparse_weight:%.3f candidate_topk:%d min_topk:%d max_topk:%d token_budget:%d min_answer_chunks:%d rewrite_timeout_ms:%d rewrite_max_expansions:%d rerank_timeout_ms:%d rerank_model:%s} phase3={parent_child_fill_strategy:%s parent_child_window_size:%d parent_child_max_tokens:%d strategic_topk_min_k:%d strategic_topk_max_k:%d strategic_topk_budget_ratio:%.3f evidence_min_rerank_score:%.3f evidence_min_density:%.3f evidence_min_citation_coverage:%.3f citation_check_threshold:%.3f citation_check_version:%s domain_term_timeout_ms:%d model_rewrite_timeout_ms:%d model_rewrite_shadow_ratio:%.3f} release={enabled:%t stage:%s internal_roles:%s canary_percent:%d batch_percent:%d allowlist_count:%d} phase4_metrics=%s milvus={address:%s database:%s collection:%s}",
		c.ConfigVersion,
		c.buildRAGStrategyDigest(),
		c.RAG.Environment,
		c.RAG.Enabled,
		c.RAG.FeatureFlags.EnableProdGuard,
		c.RAG.FeatureFlags.EnableIngestRetry,
		c.RAG.FeatureFlags.EnableRetrieveAudit,
		c.RAG.FeatureFlags.EnableHybridRetrieval,
		c.RAG.FeatureFlags.EnableQueryRewrite,
		c.RAG.FeatureFlags.EnableDynamicTopK,
		c.RAG.FeatureFlags.EnableAdvancedRerank,
		c.RAG.FeatureFlags.EnableParentChildRetrieval,
		c.RAG.FeatureFlags.EnableStrategicTopK,
		c.RAG.FeatureFlags.EnableEvidenceRefusal,
		c.RAG.FeatureFlags.EnableCitationConsistency,
		c.RAG.FeatureFlags.EnableDomainTerms,
		c.RAG.FeatureFlags.EnableRouteSpecificRewrite,
		c.RAG.FeatureFlags.EnableModelAssistedRewrite,
		c.RAG.FeatureFlags.EnableExperimentPlatform,
		c.RAG.FeatureFlags.EnableIndexLifecycle,
		c.RAG.FeatureFlags.EnableCostDashboard,
		c.RAG.FeatureFlags.EnableComplianceAudit,
		c.RAG.FeatureFlags.EnableWeeklyReport,
		c.RAG.FeatureFlags.EnableMilvusOpsTooling,
		c.RAG.FeatureFlags.EnableCollectionSwitchGuard,
		c.RAG.FeatureFlags.EnableCostGovernance,
		c.RAG.FeatureFlags.EnableAuditCenter,
		c.RAG.FeatureFlags.EnableVectorOps,
		c.RAG.FeatureFlags.EnableGovernanceAlerts,
		c.RAG.FeatureFlags.EnableSemanticCache,
		c.RAG.Thresholds.MaxRetryCount,
		c.RAG.Thresholds.RetryBackoffMS,
		c.RAG.Thresholds.RetrieveTimeoutMS,
		c.RAG.Thresholds.UserQPSLimit,
		c.RAG.SemanticCache.SimilarityThreshold,
		c.RAG.SemanticCache.TTLSeconds,
		c.RAG.SemanticCache.MaxCandidates,
		c.RAG.SemanticCache.MaxEntriesPerScope,
		strings.Join(semanticCacheContract.ScopeDimensions, ","),
		strings.Join(semanticCacheContract.BypassReasons, ","),
		semanticCacheContract.ResultPayload,
		semanticCacheContract.TopKPolicy,
		c.RAG.Phase2.FusionStrategy,
		c.RAG.Phase2.RRFK,
		c.RAG.Phase2.RRFDenseWeight,
		c.RAG.Phase2.RRFSparseWeight,
		c.RAG.Phase2.HybridDenseWeight,
		c.RAG.Phase2.HybridSparseWeight,
		c.RAG.Phase2.CandidateTopK,
		c.RAG.Phase2.MinTopK,
		c.RAG.Phase2.MaxTopK,
		c.RAG.Phase2.TokenBudget,
		c.RAG.Phase2.MinAnswerChunks,
		c.RAG.Phase2.RewriteTimeoutMS,
		c.RAG.Phase2.RewriteMaxExpansions,
		c.RAG.Phase2.RerankTimeoutMS,
		c.RAG.Phase2.RerankModel,
		c.RAG.Phase3.ParentChildFillStrategy,
		c.RAG.Phase3.ParentChildWindowSize,
		c.RAG.Phase3.ParentChildMaxTokens,
		c.RAG.Phase3.StrategicTopKMinK,
		c.RAG.Phase3.StrategicTopKMaxK,
		c.RAG.Phase3.StrategicTopKBudgetRatio,
		c.RAG.Phase3.EvidenceMinRerankScore,
		c.RAG.Phase3.EvidenceMinDensity,
		c.RAG.Phase3.EvidenceMinCitationCoverage,
		c.RAG.Phase3.CitationCheckThreshold,
		c.RAG.Phase3.CitationCheckVersion,
		c.RAG.Phase3.DomainTermTimeoutMS,
		c.RAG.Phase3.ModelRewriteTimeoutMS,
		c.RAG.Phase3.ModelRewriteShadowRatio,
		c.RAG.Release.Enabled,
		normalizeRAGReleaseStage(c.RAG.Release.Stage),
		strings.Join(c.RAG.Release.InternalRoles, ","),
		c.RAG.Release.CanaryPercent,
		c.RAG.Release.BatchPercent,
		len(c.RAG.Release.UserAllowlist),
		strings.Join(govdomain.MetricKeys(), ","),
		maskAddress(c.Milvus.Address),
		c.Milvus.DatabaseName,
		c.Milvus.CollectionName,
	)
}

func buildConfigOverlayPaths(baseConfigPath, env string) []string {
	if env == "" {
		return nil
	}
	baseDir := filepath.Dir(baseConfigPath)
	return []string{
		filepath.Join(baseDir, fmt.Sprintf("config.%s.yaml", env)),
		filepath.Join(baseDir, fmt.Sprintf("config.%s.local.yaml", env)),
	}
}

func readEnvBool(key string) (bool, bool, error) {
	raw, ok := os.LookupEnv(key)
	if !ok {
		return false, false, nil
	}
	value, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		return false, true, fmt.Errorf("invalid bool env %s=%q: %w", key, raw, err)
	}
	return value, true, nil
}

func readEnvBoolAny(keys ...string) (bool, bool, error) {
	for _, key := range keys {
		if value, ok, err := readEnvBool(key); err != nil {
			return false, false, err
		} else if ok {
			return value, true, nil
		}
	}
	return false, false, nil
}

func readEnvInt(key string) (int, bool, error) {
	raw, ok := os.LookupEnv(key)
	if !ok {
		return 0, false, nil
	}
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0, true, fmt.Errorf("invalid int env %s=%q: %w", key, raw, err)
	}
	return value, true, nil
}

func readEnvFloat64(key string) (float64, bool, error) {
	raw, ok := os.LookupEnv(key)
	if !ok {
		return 0, false, nil
	}
	value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return 0, true, fmt.Errorf("invalid float env %s=%q: %w", key, raw, err)
	}
	return value, true, nil
}

func readEnvUintSlice(key string) ([]uint, bool, error) {
	raw, ok := os.LookupEnv(key)
	if !ok {
		return nil, false, nil
	}
	values := readEnvCSVStrings(raw)
	if len(values) == 0 {
		return []uint{}, true, nil
	}
	result := make([]uint, 0, len(values))
	for _, value := range values {
		parsed, err := strconv.ParseUint(value, 10, 64)
		if err != nil {
			return nil, true, fmt.Errorf("invalid uint list env %s=%q: %w", key, raw, err)
		}
		result = append(result, uint(parsed))
	}
	return result, true, nil
}

func readEnvCSVStrings(raw string) []string {
	parts := strings.Split(raw, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		value := strings.TrimSpace(part)
		if value != "" {
			result = append(result, value)
		}
	}
	return result
}

func (c *Config) buildRAGStrategyDigest() string {
	if c == nil {
		return "unknown"
	}
	payload := map[string]interface{}{
		"enabled":    c.RAG.Enabled,
		"env":        c.RAG.Environment,
		"flags":      c.RAG.FeatureFlags,
		"thresholds": c.RAG.Thresholds,
		"embedding_cache": map[string]interface{}{
			"enabled":     c.Embedding.EnableCache,
			"ttl_seconds": c.Embedding.CacheTTLSeconds,
			"max_entries": c.Embedding.CacheMaxEntries,
		},
		"semantic_cache": c.RAG.SemanticCache,
		"phase2":         c.RAG.Phase2,
		"phase3":         c.RAG.Phase3,
		"phase4": map[string]interface{}{
			"experiment_platform":     c.RAG.FeatureFlags.EnableExperimentPlatform,
			"index_lifecycle":         c.RAG.FeatureFlags.EnableIndexLifecycle,
			"cost_dashboard":          c.RAG.FeatureFlags.EnableCostDashboard,
			"compliance_audit":        c.RAG.FeatureFlags.EnableComplianceAudit,
			"weekly_report":           c.RAG.FeatureFlags.EnableWeeklyReport,
			"milvus_ops_tooling":      c.RAG.FeatureFlags.EnableMilvusOpsTooling,
			"collection_switch_guard": c.RAG.FeatureFlags.EnableCollectionSwitchGuard,
			"cost_governance":         c.RAG.FeatureFlags.EnableCostGovernance,
			"audit_center":            c.RAG.FeatureFlags.EnableAuditCenter,
			"vector_ops":              c.RAG.FeatureFlags.EnableVectorOps,
			"governance_alerts":       c.RAG.FeatureFlags.EnableGovernanceAlerts,
			"metric_keys":             govdomain.MetricKeys(),
		},
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return "unknown"
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

// SemanticCacheContract 返回语义缓存的默认契约定义
func (c *Config) SemanticCacheContract() RAGSemanticCacheContract {
	return RAGSemanticCacheContract{
		ScopeDimensions: []string{"tenant_id", "kb_ids", "strategy_version", "query_type", "collection_version", "strategy_profile", "metadata_filter_digest", "permission_digest"},
		BypassReasons:   []string{"empty_query", "debug_request", "authorization_abnormal", "high_risk_experiment"},
		ResultPayload:   "retrieve_result_only",
		TopKPolicy:      "exact_topk_only",
	}
}

// writePhase1BaselineSnapshot 固定 Phase 1 基线快照（配置 + 指标 + 评测报告占位）。
// 首次启动时落盘，后续启动不会覆盖，避免基线在开发过程中被误修改。
func (c *Config) writePhase1BaselineSnapshot(configPath string) error {
	if c == nil {
		return fmt.Errorf("config is nil")
	}
	baseDir := filepath.Dir(configPath)
	snapshotDir := filepath.Join(baseDir, "docs", "baseline", "phase1")
	if err := os.MkdirAll(snapshotDir, 0755); err != nil {
		return fmt.Errorf("failed to create phase1 baseline dir: %w", err)
	}
	snapshotPath := filepath.Join(snapshotDir, "baseline_snapshot.json")
	if _, err := os.Stat(snapshotPath); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("failed to check phase1 baseline snapshot: %w", err)
	}

	payload := map[string]interface{}{
		"snapshot_type":   "phase1_baseline",
		"generated_at":    time.Now().UTC().Format(time.RFC3339),
		"config_version":  c.ConfigVersion,
		"strategy_digest": c.buildRAGStrategyDigest(),
		"rag": map[string]interface{}{
			"enabled":       c.RAG.Enabled,
			"environment":   c.RAG.Environment,
			"feature_flags": c.RAG.FeatureFlags,
			"thresholds":    c.RAG.Thresholds,
			"phase2":        c.RAG.Phase2,
			"release":       c.RAG.Release,
		},
		"metrics_snapshot": map[string]interface{}{
			"recall_at_10":       nil,
			"mrr":                nil,
			"ndcg":               nil,
			"citation_accuracy":  nil,
			"retrieval_p95_ms":   nil,
			"context_avg_tokens": nil,
			"notes":              "请在完成 Phase 1 基线评测后补齐该节",
		},
		"evaluation_report": map[string]interface{}{
			"dataset_version": "",
			"report_path":     "",
			"summary":         "请在完成离线评测后补齐该节",
		},
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal phase1 baseline snapshot: %w", err)
	}
	if err := os.WriteFile(snapshotPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write phase1 baseline snapshot: %w", err)
	}
	log.Printf("[RAG:L0] phase1 baseline snapshot created: %s", snapshotPath)
	return nil
}

func (c *Config) writePhase2BaselineSnapshot(configPath string) error {
	if c == nil {
		return fmt.Errorf("config is nil")
	}
	baseDir := filepath.Dir(configPath)
	snapshotDir := filepath.Join(baseDir, "docs", "baseline", "phase2")
	if err := os.MkdirAll(snapshotDir, 0755); err != nil {
		return fmt.Errorf("failed to create phase2 baseline dir: %w", err)
	}
	snapshotPath := filepath.Join(snapshotDir, "baseline_snapshot.json")
	if _, err := os.Stat(snapshotPath); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("failed to check phase2 baseline snapshot: %w", err)
	}

	payload := map[string]interface{}{
		"snapshot_type":   "phase2_baseline",
		"generated_at":    time.Now().UTC().Format(time.RFC3339),
		"config_version":  c.ConfigVersion,
		"strategy_digest": c.buildRAGStrategyDigest(),
		"rag": map[string]interface{}{
			"enabled":       c.RAG.Enabled,
			"environment":   c.RAG.Environment,
			"feature_flags": c.RAG.FeatureFlags,
			"thresholds":    c.RAG.Thresholds,
			"phase2":        c.RAG.Phase2,
			"phase3":        c.RAG.Phase3,
			"release":       c.RAG.Release,
		},
		"evaluation_baseline": map[string]interface{}{
			"dataset_path":      "scripts/evaluation/dataset.json",
			"profile_path":      "scripts/evaluation/retrieval_strategy_profiles.example.json",
			"baseline_profile":  "phase2_baseline",
			"candidate_profile": "parent_child+advanced_rewrite",
			"experiment_groups": []string{
				"phase2_baseline",
				"parent_child",
				"parent_child+strategic_topk",
				"parent_child+refusal",
				"parent_child+advanced_rewrite",
			},
		},
		"metrics_snapshot": map[string]interface{}{
			"recall_at_k":        nil,
			"mrr":                nil,
			"ndcg":               nil,
			"citation_precision": nil,
			"retrieval_p95_ms":   nil,
			"context_avg_tokens": nil,
			"notes":              "Fill in after the frozen Phase 2 regression run completes.",
		},
		"rollback_contract": map[string]interface{}{
			"phase2_main_path_unchanged": true,
			"phase3_flags_independent":   true,
			"rollback_target":            "phase2_baseline",
		},
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal phase2 baseline snapshot: %w", err)
	}
	if err := os.WriteFile(snapshotPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write phase2 baseline snapshot: %w", err)
	}
	log.Printf("[RAG:L0] phase2 baseline snapshot created: %s", snapshotPath)
	return nil
}

func (c *Config) writePhase3BaselineSnapshot(configPath string) error {
	if c == nil {
		return fmt.Errorf("config is nil")
	}
	baseDir := filepath.Dir(configPath)
	snapshotDir := filepath.Join(baseDir, "docs", "baseline", "phase3")
	if err := os.MkdirAll(snapshotDir, 0755); err != nil {
		return fmt.Errorf("failed to create phase3 baseline dir: %w", err)
	}
	snapshotPath := filepath.Join(snapshotDir, "baseline_snapshot.json")
	if _, err := os.Stat(snapshotPath); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("failed to check phase3 baseline snapshot: %w", err)
	}

	payload := map[string]interface{}{
		"snapshot_type":   "phase3_baseline",
		"generated_at":    time.Now().UTC().Format(time.RFC3339),
		"config_version":  c.ConfigVersion,
		"strategy_digest": c.buildRAGStrategyDigest(),
		"rag": map[string]interface{}{
			"enabled":       c.RAG.Enabled,
			"environment":   c.RAG.Environment,
			"feature_flags": c.RAG.FeatureFlags,
			"thresholds":    c.RAG.Thresholds,
			"phase2":        c.RAG.Phase2,
			"phase3":        c.RAG.Phase3,
			"release":       c.RAG.Release,
		},
		"phase4_governance": map[string]interface{}{
			"feature_flags": govdomain.FeatureFlagKeys(),
			"metric_keys":   govdomain.MetricKeys(),
			"trace_fields": []string{
				"experiment_id",
				"strategy_version",
				"index_version",
				"collection_version",
				"cost_trace_id",
				"audit_trace_id",
				"release_id",
			},
			"degrade_contract": []string{
				"governance collection failures do not block retrieval",
				"audit persistence failures emit alert and enter compensation queue",
				"cost collection failures affect dashboard only",
				"collection switch guard failures must block switching",
			},
		},
		"metrics_snapshot": map[string]interface{}{
			"recall_at_k":              nil,
			"mrr":                      nil,
			"ndcg":                     nil,
			"citation_precision":       nil,
			"citation_support_score":   nil,
			"retrieval_p95_ms":         nil,
			"avg_context_tokens":       nil,
			"quality_score":            nil,
			"cost_per_1k_queries":      nil,
			"strategy_regression_rate": nil,
			"rollback_success_rate":    nil,
			"audit_coverage_rate":      nil,
			"collection_health_score":  nil,
			"notes":                    "Fill in after the frozen Phase 3 regression run completes.",
		},
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal phase3 baseline snapshot: %w", err)
	}
	if err := os.WriteFile(snapshotPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write phase3 baseline snapshot: %w", err)
	}
	log.Printf("[RAG:L0] phase3 baseline snapshot created: %s", snapshotPath)
	return nil
}

func (c *Config) writePhase3ChunkingBaselineSnapshot(configPath string) error {
	if c == nil {
		return fmt.Errorf("config is nil")
	}
	baseDir := filepath.Dir(configPath)
	snapshotDir := filepath.Join(baseDir, "docs", "baseline", "phase3")
	if err := os.MkdirAll(snapshotDir, 0755); err != nil {
		return fmt.Errorf("failed to create phase3 chunking baseline dir: %w", err)
	}
	snapshotPath := filepath.Join(snapshotDir, "chunking_baseline_snapshot.json")
	if _, err := os.Stat(snapshotPath); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("failed to check phase3 chunking baseline snapshot: %w", err)
	}

	payload := map[string]interface{}{
		"snapshot_type":   "phase3_chunking_l0_baseline",
		"generated_at":    time.Now().UTC().Format(time.RFC3339),
		"config_version":  c.ConfigVersion,
		"strategy_digest": c.buildRAGStrategyDigest(),
		"document_splitter": map[string]interface{}{
			"chunk_size":    c.DocumentSplitter.ChunkSize,
			"overlap_size":  c.DocumentSplitter.OverlapSize,
			"separators":    c.DocumentSplitter.Separators,
			"keep_type":     c.DocumentSplitter.KeepType,
			"source":        "DocumentSplitter",
			"roadmap_stage": "L0",
		},
		"retrieval_baseline": map[string]interface{}{
			"enable_parent_child_retrieval": c.RAG.FeatureFlags.EnableParentChildRetrieval,
			"parent_child_fill_strategy":    c.RAG.Phase3.ParentChildFillStrategy,
			"parent_child_window_size":      c.RAG.Phase3.ParentChildWindowSize,
			"parent_child_max_tokens":       c.RAG.Phase3.ParentChildMaxTokens,
			"milvus_topk":                   c.Milvus.TopK,
		},
		"evaluation_baseline": map[string]interface{}{
			"dataset_path":      "scripts/evaluation/chunking_dataset.example.json",
			"profile_path":      "scripts/evaluation/chunking_strategy_profiles.example.json",
			"gate_path":         "scripts/evaluation/chunking_gate_thresholds.example.json",
			"baseline_profile":  "baseline_recursive",
			"candidate_profile": "parent_child_enabled",
			"experiment_groups": []string{
				"baseline_recursive",
				"markdown_structure",
				"contextual_embedding",
				"parent_child_enabled",
				"semantic_resplit",
				"agentic_shadow",
			},
		},
		"metrics_snapshot": map[string]interface{}{
			"recall_at_k":               nil,
			"mrr":                       nil,
			"ndcg":                      nil,
			"citation_precision":        nil,
			"parent_fill_gain":          nil,
			"contextual_recall_gain":    nil,
			"chunk_purity":              nil,
			"chunk_self_contained_rate": nil,
			"ingest_p95_ms":             nil,
			"avg_embedding_text_length": nil,
			"p95_embedding_text_length": nil,
			"avg_chunks_per_document":   nil,
			"p95_chunks_per_document":   nil,
			"notes":                     "Fill in after the frozen chunking regression run completes.",
		},
		"rollback_contract": map[string]interface{}{
			"independent_switches_required": true,
			"rollback_order": []string{
				"AgenticChunkingEnabled",
				"SemanticSecondarySplitEnabled",
				"ContextualEmbeddingEnabled",
				"enable_parent_child_retrieval",
				"markdown_structure_route",
			},
			"safe_fallback": "recursive splitter + raw content embedding",
		},
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal phase3 chunking baseline snapshot: %w", err)
	}
	if err := os.WriteFile(snapshotPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write phase3 chunking baseline snapshot: %w", err)
	}
	log.Printf("[RAG:L0] phase3 chunking baseline snapshot created: %s", snapshotPath)
	return nil
}

func isValidParentChildFillStrategy(strategy string) bool {
	switch strings.TrimSpace(strategy) {
	case "parent_only", "sibling_window", "section_window", "child_first_with_parent_summary":
		return true
	default:
		return false
	}
}

func isNormalizedRatio(value float64) bool {
	return value >= 0 && value <= 1
}

func normalizeRAGEnv(env string) string {
	normalized := strings.ToLower(strings.TrimSpace(env))
	switch normalized {
	case "prod", "production":
		return "prod"
	case "staging", "stage":
		return "staging"
	case "dev", "development", "local":
		return "dev"
	case "":
		return ""
	default:
		return normalized
	}
}

func isValidRAGEnv(env string) bool {
	switch normalizeRAGEnv(env) {
	case "dev", "staging", "prod":
		return true
	default:
		return false
	}
}

func normalizeRAGReleaseStage(stage string) string {
	switch strings.ToLower(strings.TrimSpace(stage)) {
	case "", "full", "all":
		return "full"
	case "phase1", "rollback", "off":
		return "phase1"
	case "internal":
		return "internal"
	case "small_flow", "small-flow", "canary":
		return "small_flow"
	case "batch", "batch_flow", "batch-flow":
		return "batch"
	default:
		return strings.ToLower(strings.TrimSpace(stage))
	}
}

func isValidRAGReleaseStage(stage string) bool {
	switch normalizeRAGReleaseStage(stage) {
	case "phase1", "internal", "small_flow", "batch", "full":
		return true
	default:
		return false
	}
}

func normalizeFusionStrategy(strategy string) string {
	switch strings.ToLower(strings.TrimSpace(strategy)) {
	case "minmax_v1", "minmax", "min-max", "min-max-v1":
		return "minmax_v1"
	case "rrf", "rrf_v1":
		return "rrf_v1"
	case "weighted", "weighted_sum", "weighted-v1":
		return "weighted_v1"
	default:
		return "minmax_v1"
	}
}

func maskAddress(addr string) string {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		return ""
	}
	if len(trimmed) <= 6 {
		return "***"
	}
	return trimmed[:3] + "***" + trimmed[len(trimmed)-3:]
}

// expandEnvInBytes 对字节切片中的 ${VAR_NAME} / $VAR_NAME 做环境变量替换
func expandEnvInBytes(data []byte) []byte {
	re := regexp.MustCompile(`\$\{([^}]+)\}|\$([A-Za-z_][A-Za-z0-9_]*)`)
	result := re.ReplaceAllFunc(data, func(match []byte) []byte {
		varName := ""
		if bytes.HasPrefix(match, []byte("${")) {
			varName = string(match[2 : len(match)-1])
		} else {
			varName = string(match[1:])
		}
		if val, ok := os.LookupEnv(varName); ok {
			return []byte(val)
		}
		return match
	})
	return result
}

// EmbeddingConfig Embedding 服务配置
type EmbeddingConfig struct {
	EnableCache     bool `yaml:"EnableCache"`     // query embedding process-local cache switch
	CacheTTLSeconds int  `yaml:"CacheTTLSeconds"` // query embedding cache TTL in seconds
	CacheMaxEntries int  `yaml:"CacheMaxEntries"` // max query embedding cache entries per process
	// 认证配置（二选一）
	APIKey    string `yaml:"APIKey"`    // 使用 API Key 认证
	AccessKey string `yaml:"AccessKey"` // 使用 AK 认证 (ark 专用)
	SecretKey string `yaml:"SecretKey"` // 使用 SK 认证 (ark 专用)

	// 服务配置
	Provider   string `yaml:"Provider"`   // 向量模型提供商: ark, openai, ollama (默认 ark)
	Model      string `yaml:"Model"`      // 模型 ID
	ArkAPIType string `yaml:"ArkAPIType"` // Ark API 类型: text_api, multi_modal_api
	BaseURL    string `yaml:"BaseURL"`    // API 基础 URL
	Region     string `yaml:"Region"`     // 服务区域 (ark 专用)

	// 高级配置
	Timeout    time.Duration `yaml:"Timeout"`    // 请求超时时间
	RetryTimes int           `yaml:"RetryTimes"` // 重试次数
	Dimensions int           `yaml:"Dimensions"` // 输出向量维度
	BatchSize  int           `yaml:"BatchSize"`  // 单次 embedding 请求最大文本数，0=使用默认策略
	User       string        `yaml:"User"`       // 用户标识
}

// BM25Config 控制新集合的索引、旧集合的回退和写后可见性。
type BM25Config struct {
	Enabled               bool    `yaml:"enabled"`
	FallbackToLegacyLike  bool    `yaml:"fallback_to_legacy_like"`
	AnalyzerType          string  `yaml:"analyzer_type"`
	K1                    float64 `yaml:"k1"`
	B                     float64 `yaml:"b"`
	DropRatioBuild        float64 `yaml:"drop_ratio_build"`
	DropRatioSearch       float64 `yaml:"drop_ratio_search"`
	CapabilityCacheTTLSec int     `yaml:"capability_cache_ttl_sec"`
	ContentMaxLength      int     `yaml:"content_max_length"`
	FlushAfterWrite       bool    `yaml:"flush_after_write"`
}

func (cfg BM25Config) Validate() error {
	if !(cfg.K1 > 0 && cfg.K1 <= 3 && cfg.B >= 0 && cfg.B <= 1 && cfg.DropRatioBuild >= 0 && cfg.DropRatioBuild < 1 && cfg.DropRatioSearch >= 0 && cfg.DropRatioSearch < 1) {
		return fmt.Errorf("BM25 参数越界，k1 应在 (0,3]，b 在 [0,1]，裁剪比例在 [0,1)")
	}
	if cfg.CapabilityCacheTTLSec <= 0 || cfg.ContentMaxLength <= 0 || cfg.ContentMaxLength > 65535 {
		return fmt.Errorf("集合缓存时间或正文字节上限无效")
	}
	switch cfg.AnalyzerType {
	case "jieba_lowercase", "chinese", "standard":
		return nil
	default:
		return fmt.Errorf("未知分词配置 %q", cfg.AnalyzerType)
	}
}

func DefaultBM25Config() BM25Config {
	return BM25Config{Enabled: true, FallbackToLegacyLike: true, AnalyzerType: "jieba_lowercase", K1: 1.2, B: 0.75, CapabilityCacheTTLSec: 300, ContentMaxLength: 65535, FlushAfterWrite: true}
}

// MilvusConfig Milvus 向量数据库配置
type MilvusConfig struct {
	BM25 BM25Config `yaml:"bm25"`
	// 连接配置
	Address        string `yaml:"Address"`        // Milvus 服务地址
	Username       string `yaml:"Username"`       // 用户名（可选）
	Password       string `yaml:"Password"`       // 密码（可选）
	DatabaseName   string `yaml:"DatabaseName"`   // 数据库名称
	CollectionName string `yaml:"CollectionName"` // 默认集合名称

	// 多集合配置
	Collections map[string]string `yaml:"Collections"` // 多个集合的命名映射

	// 检索配置
	TopK       int    `yaml:"TopK"`       // 返回的最相似文档数量
	MetricType string `yaml:"MetricType"` // 距离度量类型: L2, IP, COSINE

	// 超时配置
	ConnectTimeout time.Duration `yaml:"ConnectTimeout"` // 连接超时
	SearchTimeout  time.Duration `yaml:"SearchTimeout"`  // 搜索超时
}

// GetCollection 获取指定名称的集合，如果不存在则返回默认集合
func (c *MilvusConfig) GetCollection(name string) string {
	if c.Collections != nil {
		if col, ok := c.Collections[name]; ok {
			return col
		}
	}
	return c.CollectionName
}

// SplitterConfig 文档分割器配置
type SplitterConfig struct {
	ChunkSize                          int      `yaml:"ChunkSize"`   // 目标片段大小（字符数）
	OverlapSize                        int      `yaml:"OverlapSize"` // 片段重叠大小（字符数）
	Separators                         []string `yaml:"Separators"`  // 分隔符列表
	KeepType                           int      `yaml:"KeepType"`    // 分隔符保留策略：0=不保留 1=保留在开头 2=保留在结尾
	ContextualEmbeddingEnabled         bool     `yaml:"ContextualEmbeddingEnabled"`
	ContextualEmbeddingStrategy        string   `yaml:"ContextualEmbeddingStrategy"`
	ContextualEmbeddingMaxPrefixChars  int      `yaml:"ContextualEmbeddingMaxPrefixChars"`
	ContextualEmbeddingMaxContentChars int      `yaml:"ContextualEmbeddingMaxContentChars"`
	SaveEmbeddingContentForDebug       bool     `yaml:"SaveEmbeddingContentForDebug"`
	EmbeddingContentMaxLength          int      `yaml:"EmbeddingContentMaxLength"`
	SemanticSecondarySplitEnabled      bool     `yaml:"SemanticSecondarySplitEnabled"`
	SemanticMinBlockSize               int      `yaml:"SemanticMinBlockSize"`
	SemanticTargetChunkSize            int      `yaml:"SemanticTargetChunkSize"`
	SemanticMaxChunkSize               int      `yaml:"SemanticMaxChunkSize"`
	SemanticBreakpointPercentile       int      `yaml:"SemanticBreakpointPercentile"`
	SemanticMinSentencesPerChunk       int      `yaml:"SemanticMinSentencesPerChunk"`
	AgenticChunkingEnabled             bool     `yaml:"AgenticChunkingEnabled"`
	AgenticChunkingMode                string   `yaml:"AgenticChunkingMode"`
	AgenticChunkingMaxDocumentChars    int      `yaml:"AgenticChunkingMaxDocumentChars"`
	AgenticChunkingAllowedKBIDs        []uint64 `yaml:"AgenticChunkingAllowedKBIDs"`
}

// ExpandEnv 展开配置中的环境变量引用
// 支持 ${VAR_NAME} 和 $VAR_NAME 两种语法
func (c *Config) ExpandEnv() {
	// 展开 Embedding 配置
	c.Embedding.APIKey = expandEnvVar(c.Embedding.APIKey)
	c.Embedding.AccessKey = expandEnvVar(c.Embedding.AccessKey)
	c.Embedding.SecretKey = expandEnvVar(c.Embedding.SecretKey)
	c.Embedding.Provider = expandEnvVar(c.Embedding.Provider)
	c.Embedding.Model = expandEnvVar(c.Embedding.Model)
	c.Embedding.ArkAPIType = expandEnvVar(c.Embedding.ArkAPIType)
	c.Embedding.BaseURL = expandEnvVar(c.Embedding.BaseURL)
	c.Embedding.Region = expandEnvVar(c.Embedding.Region)
	c.Embedding.User = expandEnvVar(c.Embedding.User)

	// 展开 Database 配置
	c.Database.DSN = expandEnvVar(c.Database.DSN)
	c.Database.Driver = expandEnvVar(c.Database.Driver)

	// 展开 Redis 配置
	c.Redis.Addr = expandEnvVar(c.Redis.Addr)
	c.Redis.Password = expandEnvVar(c.Redis.Password)

	// 展开 Security 配置
	c.Security.JWTSecret = expandEnvVar(c.Security.JWTSecret)

	// 展开 OpenAI 配置
	c.OpenAI.APIKey = expandEnvVar(c.OpenAI.APIKey)
	c.OpenAI.BaseURL = expandEnvVar(c.OpenAI.BaseURL)
	c.OpenAI.ModelName = expandEnvVar(c.OpenAI.ModelName)

	// 展开 LLM 配置
	c.LLM.APIKey = expandEnvVar(c.LLM.APIKey)
	c.LLM.BaseURL = expandEnvVar(c.LLM.BaseURL)
	c.LLM.ModelName = expandEnvVar(c.LLM.ModelName)
	c.LLM.ProviderName = expandEnvVar(c.LLM.ProviderName)

	// 展开 Google 配置
	c.GoogleSearch.APIKey = expandEnvVar(c.GoogleSearch.APIKey)
	c.GoogleSearch.SearchEngineID = expandEnvVar(c.GoogleSearch.SearchEngineID)

	// 展开 Milvus 配置
	c.Milvus.Address = expandEnvVar(c.Milvus.Address)
	c.Milvus.Username = expandEnvVar(c.Milvus.Username)
	c.Milvus.Password = expandEnvVar(c.Milvus.Password)
	c.Milvus.DatabaseName = expandEnvVar(c.Milvus.DatabaseName)
	c.Milvus.CollectionName = expandEnvVar(c.Milvus.CollectionName)
	c.Milvus.MetricType = expandEnvVar(c.Milvus.MetricType)

	// 展开 Feishu 配置
	c.Feishu.WebhookURL = expandEnvVar(c.Feishu.WebhookURL)

	// 展开 GitHub 配置
	c.GitHub.ClientID = expandEnvVar(c.GitHub.ClientID)
	c.GitHub.ClientSecret = expandEnvVar(c.GitHub.ClientSecret)
	c.GitHub.RedirectURL = expandEnvVar(c.GitHub.RedirectURL)

	// 展开 Payment 配置
	c.Payment.Stripe.SecretKey = expandEnvVar(c.Payment.Stripe.SecretKey)
	c.Payment.Stripe.WebhookSecret = expandEnvVar(c.Payment.Stripe.WebhookSecret)
	c.Payment.Stripe.PublishableKey = expandEnvVar(c.Payment.Stripe.PublishableKey)
	c.Payment.PayPal.ClientID = expandEnvVar(c.Payment.PayPal.ClientID)
	c.Payment.PayPal.ClientSecret = expandEnvVar(c.Payment.PayPal.ClientSecret)
	c.Payment.PayPal.WebhookID = expandEnvVar(c.Payment.PayPal.WebhookID)
	// 展开 Google OAuth 配置
	c.GoogleOAuth.ClientID = expandEnvVar(c.GoogleOAuth.ClientID)
	c.GoogleOAuth.ClientSecret = expandEnvVar(c.GoogleOAuth.ClientSecret)
	c.GoogleOAuth.RedirectURL = expandEnvVar(c.GoogleOAuth.RedirectURL)
}

// expandEnvVar 展开字符串中的环境变量引用
// 支持 ${VAR_NAME} 和 $VAR_NAME 两种语法
func expandEnvVar(s string) string {
	if s == "" {
		return s
	}

	// 匹配 ${VAR_NAME} 或 $VAR_NAME
	re := regexp.MustCompile(`\$\{([^}]+)\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

	result := re.ReplaceAllStringFunc(s, func(match string) string {
		// 提取变量名
		varName := ""
		if strings.HasPrefix(match, "${") {
			// ${VAR_NAME} 格式
			varName = match[2 : len(match)-1]
		} else {
			// $VAR_NAME 格式
			varName = match[1:]
		}

		// 获取环境变量值
		value := os.Getenv(varName)
		if value != "" {
			return value
		}

		// 如果环境变量不存在，保持原样
		return match
	})

	return result
}
