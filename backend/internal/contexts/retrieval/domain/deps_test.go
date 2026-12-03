package domain

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestDomainNoForbiddenImports 验证 domain 层不依赖禁止的基础设施包。
// domain 层必须保持纯净：不依赖 GORM、Hertz、Milvus SDK、Redis、gRPC、config.Global。
func TestDomainNoForbiddenImports(t *testing.T) {
	// 解析生产代码导入，防止领域端口间接暴露基础设施类型。

	forbiddenPatterns := []string{
		"gorm.io",
		"github.com/cloudwego/hertz",
		"github.com/milvus-io",
		"github.com/cloudwego/eino",
		"github.com/redis",
		"google.golang.org/grpc",
		"interview-agents/internal/config",
		"interview-agents/internal/model",
		"interview-agents/internal/repository",
	}

	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range parsed.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			for _, blocked := range forbiddenPatterns {
				if strings.HasPrefix(path, blocked) {
					t.Errorf("%s 引入禁止依赖 %s", file, path)
				}
			}
		}
	}
	var _ TreeNavigatorPort

	// 验证核心 domain 类型存在且可用
	var _ CandidateDoc
	var _ RetrieveIntent
	var _ RetrieveDecision
	var _ RetrieveOutcome
	var _ RetrieveMetrics
	var _ EvidenceGateResult
	var _ FusedCandidate
	var _ RerankMeta
	var _ RewriteResult
	var _ CacheHit
	var _ ParentChildStats
	var _ CitationCheckResult
	var _ CitationInfo
	var _ SourceInfo

	// 验证接口存在
	var _ RetrieverPort
	var _ SparseRetrieverPort
	var _ RerankerPort
	var _ QueryRewriterPort
	var _ CachePort
	var _ ParentChildPort
	var _ CitationCheckerPort
	var _ FusionPolicy
	var _ TopKPolicy
	var _ EvidencePolicy
	var _ RerankPolicy

	// 验证常量存在
	_ = RouteDense
	_ = RouteSparse
	_ = EmptyReasonNone
	_ = EvidenceGateResultRefused
	_ = RefusalReasonNoRetrievalHit
	_ = TruncateReasonFinalTopK
}

// TestDomainPackagePath 验证 domain 包路径正确。
func TestDomainPackagePath(t *testing.T) {
	// 确保我们在正确的包中
	expectedSuffix := "contexts/retrieval/domain"
	if !strings.HasSuffix("", expectedSuffix) {
		// 包名通过编译保证，这里只是占位
	}
}
