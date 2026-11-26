package application

import (
	"context"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"interview-agents/internal/cache/semantic"
	"interview-agents/internal/contexts/kb/domain"
	"testing"
)

func TestDeleteOperationsRefreshOnlyAffectedKB(t *testing.T) {
	ctx := context.Background()
	client := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	store := semantic.NewStore(client)
	previous := semantic.DefaultStore()
	semantic.SetDefaultStore(store)
	t.Cleanup(func() { semantic.SetDefaultStore(previous) })
	version := func(kb uint64) string {
		v, err := store.CollectionVersion(ctx, 5, []uint64{kb}, "collection")
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	kb := &mockKBRepo{getByID: func(context.Context, uint64) (*domain.KnowledgeBase, error) {
		return &domain.KnowledgeBase{TenantID: 5, ID: 1, UserID: 1, VectorCollection: "kb_1"}, nil
	}}
	doc := &mockDocRepo{getByID: func(context.Context, uint64) (*domain.Document, error) { return &domain.Document{ID: 2, KbID: 1}, nil }}
	actor := domain.ActorScope{TenantID: 5, UserID: 1}
	binder := newTestCollectionBinder(kb)
	jobs := &mockJobRepo{}
	audit := &mockAuditRecorder{}
	milvus := &mockMilvusPort{}
	tx := &mockTxManager{}
	files := &mockFileRemover{}
	documents := NewDocumentCommandService(doc, jobs, kb, binder, nil, nil, audit, milvus, tx, files)
	bases := NewKBService(kb, doc, jobs, binder, &mockPermGrant{}, audit, milvus, files, tx)
	other := version(8)
	old := version(1)
	if err := documents.Delete(ctx, 2, actor, "删除文档"); err != nil {
		t.Fatal(err)
	}
	afterDoc := version(1)
	if afterDoc == old {
		t.Fatal("删除文档未使原版本失效")
	}
	if _, err := bases.Delete(ctx, 1, actor, "删除知识库"); err != nil {
		t.Fatal(err)
	}
	if version(1) == afterDoc || version(8) != other {
		t.Fatal("知识库删除的失效范围错误")
	}
}
