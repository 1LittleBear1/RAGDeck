package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	authhandler "interview-agents/api/handler/auth"
	kbhandler "interview-agents/api/handler/kb"
	"interview-agents/api/ragrouter"
	"interview-agents/internal/alert"
	"interview-agents/internal/auth"
	"interview-agents/internal/config"
	answerapp "interview-agents/internal/contexts/answer/application"
	answerinfra "interview-agents/internal/contexts/answer/infrastructure"
	evalapp "interview-agents/internal/contexts/evaluation/application"
	evalinfra "interview-agents/internal/contexts/evaluation/infrastructure"
	evalpersistence "interview-agents/internal/contexts/evaluation/infrastructure/persistence"
	kbapp "interview-agents/internal/contexts/kb/application"
	kbinfra "interview-agents/internal/contexts/kb/infrastructure"
	gw "interview-agents/internal/contexts/modelgateway/application"
	gi "interview-agents/internal/contexts/modelgateway/infrastructure"
	appMiddleware "interview-agents/internal/middleware"
	"interview-agents/internal/milvus"
	"interview-agents/internal/milvus/retrieval"
	ragmq "interview-agents/internal/ragplatform/mq"
	"interview-agents/internal/ragqueue"
	"interview-agents/internal/repository"
	"interview-agents/internal/service"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

const (
	// ragServerReadTimeout 请求读取超时，覆盖大文件（最高 50MB）上传读取耗时。
	ragServerReadTimeout = 30 * time.Second
	// ragServerWriteTimeout 响应写出超时，保障知识问答 SSE 流式输出不中断。
	ragServerWriteTimeout = 120 * time.Second
	// ragServerMaxRequestBodySize 网关单次请求体上限（60MB），为 50MB 文档上传预留 multipart 边界开销。
	ragServerMaxRequestBodySize     = 60 * 1024 * 1024
	devBypassDefaultTenantID uint64 = 1
	devBypassDefaultUserID   uint   = 1
)

// buildDevAdminBypassIdentity 构造本地回环开发旁路的默认管理员身份，确保租户 ID 非零。
func buildDevAdminBypassIdentity() *auth.Identity {
	return &auth.Identity{
		AuthType: auth.AuthTypeDevAdminBypass,
		TenantID: devBypassDefaultTenantID,
		UserID:   devBypassDefaultUserID,
		Role:     "admin",
	}
}

func main() {
	log.Println("[RAG-Server] Starting RAG Platform server...")

	envPath := findEnvFile()
	if envPath != "" {
		if err := godotenv.Load(envPath); err != nil {
			log.Printf("[RAG-Server] 无法解析环境配置文件 %s", envPath)
		} else {
			log.Printf("[RAG-Server] Loaded .env file: %s", envPath)
		}
	}

	configPath := findConfigFile()
	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		log.Fatalf("[RAG-Server] 无法加载配置文件 %s，请检查格式及环境变量", configPath)
	}
	if err := cfg.ValidateRAGPrerequisites(); err != nil {
		log.Fatalf("[RAG-Server] Invalid RAG configuration: %v", err)
	}
	if err := cfg.ValidateAuthProductionSafety(); err != nil {
		log.Fatalf("[RAG-Server] %v", err)
	}
	log.Printf("[RAG-Server] Config loaded: env=%s rag.enabled=%t", cfg.RAG.Environment, cfg.RAG.Enabled)

	// 初始化 JWT 管理器
	jwtMgr := auth.NewJWTManager(auth.JWTConfig{
		Secret:     cfg.RAG.Auth.JWTSecret,
		AccessTTL:  cfg.RAG.Auth.GetAccessTokenTTL(),
		RefreshTTL: cfg.RAG.Auth.GetRefreshTokenTTL(),
	})

	diagnostics, err := startPprof(cfg.Observability)
	if err != nil {
		log.Fatalf("诊断服务启动失败: %v", err)
	}
	if cfg.Benchmark.StubMode {
		log.Printf("已启用查询压测桩 embed_ms=%d rerank_ms=%d", cfg.Benchmark.EmbedMS, cfg.Benchmark.RerankMS)
	}
	log.Println("[RAG-Server] Initializing database...")
	if err := repository.InitDatabaseOnly(cfg.Database); err != nil {
		log.Fatalf("[RAG-Server] Failed to init database: %v", err)
	}
	if err := repository.MigrateRAGDatabase(repository.GetDB()); err != nil {
		log.Fatalf("[RAG-Server] Failed to migrate RAG database: %v", err)
	}
	log.Println("[RAG-Server] Database initialized (RAG tables only)")

	// Bootstrap 测试管理员（在数据库初始化之后）
	if err := auth.BootstrapAdmin(cfg, repository.GetDB()); err != nil {
		log.Printf("[RAG-Server] Bootstrap admin failed: %v", err)
	}

	log.Println("[RAG-Server] Initializing Redis...")
	if err := repository.InitRedis(cfg.Redis); err != nil {
		log.Fatalf("[RAG-Server] Failed to init Redis: %v", err)
	}
	log.Println("[RAG-Server] Redis initialized")

	var messageQueue ragqueue.MessageQueue
	var consumerCtx context.Context
	var cancelConsumer context.CancelFunc

	modelCipher, err := service.NewModelCredentialCipher([]byte(os.Getenv("MODEL_CREDENTIAL_ENCRYPTION_KEY")))
	if err != nil {
		log.Fatalf("[RAG-Server] Failed to initialize model credential cipher: %v", err)
	}
	modelCenter := service.NewModelCenterService(repository.GetDB(), modelCipher)
	usageRepo := gi.UsageRepository{DB: repository.GetDB()}
	gateway := gi.NewProductionGateway(cfg, modelCenter.GetRuntimeConfigContext, usageRepo)
	authhandler.InitModelUsageHandler(&gw.UsageQueryService{Repo: usageRepo})
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := gateway.Close(flushCtx); err != nil {
			log.Printf("网关用量刷盘未完成: %v", err)
		}
	}()

	var milvusManager *milvus.MilvusManager
	if cfg.RAG.Enabled {
		log.Println("[RAG-Server] Initializing Milvus Manager...")
		milvusCtx := context.Background()
		milvusManager, err = milvus.InitMilvusManagerWithGateway(milvusCtx, cfg, gateway)
		if err != nil {
			log.Fatalf("[RAG-Server] Failed to init Milvus Manager: %v", err)
		}
		if err := milvusManager.HealthCheck(milvusCtx); err != nil {
			log.Fatalf("[RAG-Server] Milvus health check failed: %v", err)
		}
		log.Println("[RAG-Server] Milvus Manager initialized and healthy")
	} else {
		log.Println("[RAG-Server] RAG disabled, skipping Milvus initialization")
	}

	redisClient := repository.GetRedis()
	if redisClient != nil {
		log.Println("[RAG-Server] Initializing MQ...")
		streamQueue := ragqueue.NewRedisStreamQueue(redisClient, "rag-consumer-group", "")
		messageQueue = streamQueue
		ragqueue.InitMessageQueue(messageQueue)

		ragConsumer := ragmq.NewRAGConsumer(messageQueue)
		consumerCtx, cancelConsumer = context.WithCancel(context.Background())
		go ragqueue.StartRetryCompensator(consumerCtx)
		go streamQueue.StartPendingRecovery(consumerCtx)
		go func() {
			if err := ragConsumer.Start(consumerCtx); err != nil {
				log.Printf("[RAG-Server] RAG consumer stopped: %v", err)
			}
		}()
		log.Println("[RAG-Server] RAG MQ consumer started")
	} else {
		log.Println("[RAG-Server] Warning: Redis client not available, skipping MQ initialization")
	}

	// 初始化 Auth Handler 依赖
	ragrouter.InitAuthHandler(repository.GetDB(), cfg)
	ragrouter.SetJWTManager(jwtMgr)
	// 检索诊断接口的 Repository、审计适配器和应用服务只在组合根创建。
	ragrouter.InitRetrievalDiagnosisHandler(repository.GetDB())
	ragrouter.InitMCPPublicAPIHandler(repository.GetDB(), messageQueue != nil)
	// 生产适配器只在组合根创建，Handler 仅持有应用服务接口。
	trajectoryRepo := answerinfra.NewTrajectoryRepository(repository.GetDB())
	kbhandler.InitTrajectoryHandler(trajectoryRepo)
	sessions := answerapp.NewChatSessionService(answerinfra.NewSessionRepository(repository.GetDB()))
	kbhandler.InitChatSessionHandler(sessions)
	answers := answerinfra.NewProductionUseCase(answerinfra.ProductionOptions{AnswerStream: cfg.RAG.AnswerStream, Trajectories: trajectoryRepo,
		RAGEnabled:                  cfg.RAG.Enabled,
		AllowDevBypass:              cfg.RAG.Environment != "prod" && cfg.RAG.Auth.DevAdminBypassEnabled,
		UserQPSLimit:                cfg.RAG.Thresholds.UserQPSLimit,
		EnableHybridRetrieval:       cfg.RAG.FeatureFlags.EnableHybridRetrieval,
		EnableEvidenceRefusal:       cfg.RAG.FeatureFlags.EnableEvidenceRefusal,
		EvidenceMinRerankScore:      cfg.RAG.Phase3.EvidenceMinRerankScore,
		EvidenceMinDensity:          cfg.RAG.Phase3.EvidenceMinDensity,
		EvidenceMinCitationCoverage: cfg.RAG.Phase3.EvidenceMinCitationCoverage,
		KnowledgeCollection:         cfg.Milvus.GetCollection("knowledge"),
		DefaultCollection:           cfg.Milvus.CollectionName,
		LLM:                         cfg.LLM,
		Gateway:                     gateway,
		ResolveReranker: func(ctx context.Context, tenantID, userID uint64) (retrieval.Reranker, error) {
			runtimeConfig, resolveErr := modelCenter.GetRuntimeConfigContext(ctx, tenantID, userID, "knowledge_rerank")
			if errors.Is(resolveErr, service.ErrModelCenterNotFound) {
				return nil, nil
			}
			if resolveErr != nil {
				return nil, resolveErr
			}
			topN := 10
			if configured, ok := runtimeConfig.Primary.Parameters["top_n"].(float64); ok && configured > 0 {
				topN = int(configured)
			}
			return retrieval.NewGatewayReranker(gateway, topN), nil
		},
		MilvusManager: milvusManager,
	}).WithSessionStore(sessions, cfg.RAG.Share.SessionCitationPreviewMaxRunes)
	kbhandler.InitAnswerHandler(answers, cfg.RAG.Environment != "prod" && cfg.RAG.Auth.DevAdminBypassEnabled, time.Duration(cfg.RAG.AnswerStream.HeartbeatIntervalMS)*time.Millisecond)
	proxies, err := cfg.RAG.Share.TrustedProxies()
	if err != nil {
		log.Fatal(err)
	}
	kbhandler.InitKBShareHandler(kbapp.NewKBShareService(kbinfra.NewShareRepository(repository.GetDB()), kbinfra.NewShareLimiter(redisClient), answerinfra.ShareAnswerAdapter{Service: answers}, cfg.RAG.Share), proxies...)

	var cancelEvalScheduler context.CancelFunc
	if cfg.RAG.FeatureFlags.EnableScheduledEvaluation {
		runService := evalapp.NewEvalRunService(
			evalpersistence.NewEvalRunRepository(), evalpersistence.NewEvalDatasetRepository(),
			evalpersistence.NewEvalCaseRepository(), evalinfra.NewReportStore(), evalinfra.NewEvalRunExecutor(),
		)
		store := evalpersistence.NewScheduleRepository()
		scheduler := evalapp.NewScheduleService(store, evalapp.NewEvalRunScheduleStarter(runService), time.Minute)
		workerCtx, cancel := context.WithCancel(context.Background())
		cancelEvalScheduler = cancel
		owner := fmt.Sprintf("rag-eval-%s-%d", cfg.Host, os.Getpid())
		go evalapp.RunScheduleWorker(workerCtx, scheduler, owner, 30*time.Second, func(err error) {
			log.Printf("[RAG-Server] Scheduled evaluation scan failed: %v", err)
			alert.SystemException(owner, "evaluation_scheduler", err.Error())
		})
		log.Printf("[RAG-Server] Scheduled evaluation worker started: owner=%s", owner)
	}

	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	h := server.Default(
		server.WithHostPorts(addr),
		server.WithSenseClientDisconnection(true),
		server.WithReadTimeout(ragServerReadTimeout),
		server.WithWriteTimeout(ragServerWriteTimeout),
		server.WithMaxRequestBodySize(ragServerMaxRequestBodySize),
	)

	// 全局中间件：优先解析真实 JWT，注入统一身份上下文
	h.Use(func(ctx context.Context, c *app.RequestContext) {
		if string(c.Method()) == consts.MethodOptions {
			c.Next(ctx)
			return
		}

		// 尝试从 Authorization header 解析真实 JWT
		authHeader := string(c.GetHeader("Authorization"))
		if strings.HasPrefix(authHeader, "Bearer ") {
			tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
			if claims, err := jwtMgr.ValidateToken(tokenStr); err == nil && claims.TokenType == "access" {
				identity := &auth.Identity{
					AuthType: auth.AuthTypeJWT,
					UserID:   uint(claims.UserID),
					TenantID: claims.TenantID,
					Role:     claims.Role,
				}
				ctx = auth.WithIdentity(ctx, identity)
				c.Set("auth_type", "jwt")
				c.Set("user_id", claims.UserID)
				c.Set("tenant_id", claims.TenantID)
				c.Set("role", claims.Role)
				c.Next(ctx)
				return
			}
		}

		// 非 JWT 请求，回退到旧逻辑
		appMiddleware.ParseAndSetUserFromToken(c)
		c.Next(ctx)
	})

	// Admin 路由组：优先使用真实 JWT，dev 环境回退到 bypass
	adminGroup := h.Group("/api/admin")
	adminGroup.Use(func(ctx context.Context, c *app.RequestContext) {
		// 检查是否已有真实 JWT 身份
		identity := auth.GetIdentity(ctx)
		if identity.UserID > 0 && identity.AuthType == auth.AuthTypeJWT {
			c.Next(ctx)
			return
		}

		// 没有真实 JWT，检查 dev bypass
		if cfg.RAG.Environment == "prod" {
			c.JSON(401, map[string]string{"error": "Authentication required"})
			c.Abort()
			return
		}
		if !cfg.RAG.Auth.DevAdminBypassEnabled {
			c.JSON(401, map[string]string{"error": "Authentication required"})
			c.Abort()
			return
		}

		// dev bypass（仅在通过启动回环校验的非生产环境生效）
		bypassIdentity := buildDevAdminBypassIdentity()
		ctx = auth.WithIdentity(ctx, bypassIdentity)
		c.Set("user_id", uint64(bypassIdentity.UserID))
		c.Set("tenant_id", bypassIdentity.TenantID)
		c.Set("role", bypassIdentity.Role)
		c.Set("username", "admin")
		c.Set("auth_type", string(bypassIdentity.AuthType))
		c.Next(ctx)
	})

	ragrouter.Register(h, adminGroup)

	h.GET("/healthz", func(ctx context.Context, c *app.RequestContext) {
		c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})
	h.GET("/readyz", func(ctx context.Context, c *app.RequestContext) {
		status := "ready"
		if milvusManager != nil {
			if err := milvusManager.HealthCheck(ctx); err != nil {
				status = "degraded"
				log.Printf("[RAG-Server] Readyz check: Milvus unhealthy: %v", err)
			}
		}
		c.JSON(http.StatusOK, map[string]string{"status": status})
	})

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Printf("[RAG-Server] Server listening on %s", addr)
		if err := h.Run(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[RAG-Server] Failed to start server: %v", err)
		}
	}()

	<-quit
	log.Println("[RAG-Server] Shutting down...")

	if cancelConsumer != nil {
		cancelConsumer()
		log.Println("[RAG-Server] MQ consumer stopped")
	}
	if cancelEvalScheduler != nil {
		cancelEvalScheduler()
		log.Println("[RAG-Server] Scheduled evaluation worker stopped")
	}
	if messageQueue != nil {
		if err := messageQueue.Close(); err != nil {
			log.Printf("[RAG-Server] Warning: Failed to close MQ: %v", err)
		}
	}

	if milvusManager != nil {
		if err := milvusManager.Close(); err != nil {
			log.Printf("[RAG-Server] Warning: Failed to close Milvus: %v", err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if diagnostics != nil {
		if err := diagnostics.Shutdown(shutdownCtx); err != nil {
			log.Printf("诊断服务关闭失败: %v", err)
			if closeErr := diagnostics.Close(); closeErr != nil {
				log.Printf("关闭诊断连接失败: %v", closeErr)
			}
		}
	}
	if err := h.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("[RAG-Server] Server forced to shutdown: %v", err)
	}

	log.Println("[RAG-Server] Server exited")
}

func findConfigFile() string {
	if wd, err := os.Getwd(); err == nil {
		path1 := filepath.Join(wd, "config.yaml")
		if _, err := os.Stat(path1); err == nil {
			return path1
		}
		path2 := filepath.Join(wd, "..", "..", "config.yaml")
		if _, err := os.Stat(path2); err == nil {
			return path2
		}
	}

	_, currentFile, _, ok := runtime.Caller(0)
	if ok {
		serverDir := filepath.Dir(currentFile)
		cmdDir := filepath.Dir(serverDir)
		backendDir := filepath.Dir(cmdDir)
		configPath := filepath.Join(backendDir, "config.yaml")
		if _, err := os.Stat(configPath); err == nil {
			return configPath
		}
	}

	log.Println("[RAG-Server] Warning: Could not find config.yaml, defaulting to 'config.yaml'")
	return "config.yaml"
}

func findEnvFile() string {
	if wd, err := os.Getwd(); err == nil {
		candidates := []string{
			filepath.Join(wd, ".env"),
			filepath.Join(wd, "..", ".env"),
			filepath.Join(wd, "..", "..", ".env"),
		}
		for _, p := range candidates {
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}

	_, currentFile, _, ok := runtime.Caller(0)
	if ok {
		projectRoot := filepath.Clean(filepath.Join(filepath.Dir(currentFile), "..", "..", ".."))
		envPath := filepath.Join(projectRoot, ".env")
		if _, err := os.Stat(envPath); err == nil {
			return envPath
		}
	}
	return ""
}

// shutdownStep 表示关闭流程中的一个步骤（ASM-04）。
// 每个步骤有独立超时，单步失败仅记录日志不阻断后续步骤，确保资源被充分释放。
type shutdownStep struct {
	name    string
	timeout time.Duration
	fn      func(context.Context) error
}

// buildShutdownSequence 构建有序的关闭步骤序列（ASM-04）。
// 依赖反序：HTTP -> RetryCompensator -> MQ消费 -> Milvus -> DB -> Redis。
// 所有 nil 依赖步骤（除 http_shutdown 外）必须 nil-safe，不得 panic。
func buildShutdownSequence(
	h *server.Hertz,
	cancelRetry func(),
	cancelConsumer func(),
	mq ragqueue.MessageQueue,
	milvusMgr *milvus.MilvusManager,
	db *gorm.DB,
	redisClient *redis.Client,
) []shutdownStep {
	return []shutdownStep{
		{
			name:    "http_shutdown",
			timeout: 30 * time.Second,
			// 注：h 为 nil 时调用会 panic，由调用方保证 h 非 nil（参见测试注释）
			fn: func(ctx context.Context) error {
				return h.Shutdown(ctx)
			},
		},
		{
			name:    "retry_compensator_stop",
			timeout: 5 * time.Second,
			fn: func(ctx context.Context) error {
				if cancelRetry != nil {
					cancelRetry()
				}
				return nil
			},
		},
		{
			name:    "mq_consumer_stop",
			timeout: 10 * time.Second,
			fn: func(ctx context.Context) error {
				if cancelConsumer != nil {
					cancelConsumer()
				}
				if mq != nil {
					if err := mq.Close(); err != nil {
						return fmt.Errorf("关闭 MQ 失败: %w", err)
					}
				}
				return nil
			},
		},
		{
			name:    "milvus_close",
			timeout: 10 * time.Second,
			fn: func(ctx context.Context) error {
				if milvusMgr != nil {
					if err := milvusMgr.Close(); err != nil {
						return fmt.Errorf("关闭 Milvus 失败: %w", err)
					}
				}
				return nil
			},
		},
		{
			name:    "db_close",
			timeout: 10 * time.Second,
			fn: func(ctx context.Context) error {
				if db != nil {
					sqlDB, err := db.DB()
					if err != nil {
						return fmt.Errorf("获取底层 DB 句柄失败: %w", err)
					}
					if err := sqlDB.Close(); err != nil {
						return fmt.Errorf("关闭 DB 失败: %w", err)
					}
				}
				return nil
			},
		},
		{
			name:    "redis_close",
			timeout: 10 * time.Second,
			fn: func(ctx context.Context) error {
				if redisClient != nil {
					if err := redisClient.Close(); err != nil {
						return fmt.Errorf("关闭 Redis 失败: %w", err)
					}
				}
				return nil
			},
		},
	}
}

// runShutdownSequence 顺序执行关闭步骤（ASM-04）。
// 每步使用独立超时上下文；单步失败仅记录日志，不阻断后续步骤，确保后续资源仍被释放。
func runShutdownSequence(steps []shutdownStep) {
	for _, s := range steps {
		ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
		if err := s.fn(ctx); err != nil {
			log.Printf("[RAG-Server] 关闭步骤 %s 失败: %v", s.name, err)
		}
		cancel()
	}
}
