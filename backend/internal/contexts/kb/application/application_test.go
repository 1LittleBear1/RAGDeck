package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"interview-agents/internal/contexts/kb/domain"
)

// === mock 实现 ===

type mockKBRepo struct {
	getByID         func(ctx context.Context, id uint64) (*domain.KnowledgeBase, error)
	getByNameAndActor func(ctx context.Context, name string, scope domain.ActorScope) (*domain.KnowledgeBase, error)
	create          func(ctx context.Context, kb *domain.KnowledgeBase) error
	listByActor     func(ctx context.Context, scope domain.ActorScope, page, pageSize int) ([]*domain.KnowledgeBase, int64, error)
	countActiveJobs func(ctx context.Context, kbID uint64) (int64, error)
	deleteByID      func(ctx context.Context, id uint64) error
	updateCollection func(ctx context.Context, id uint64, collection string) error
}

func (m *mockKBRepo) GetByID(ctx context.Context, id uint64) (*domain.KnowledgeBase, error) {
	if m.getByID != nil {
		return m.getByID(ctx, id)
	}
	return nil, errors.New("not found")
}
func (m *mockKBRepo) GetByNameAndActor(ctx context.Context, name string, scope domain.ActorScope) (*domain.KnowledgeBase, error) {
	if m.getByNameAndActor != nil {
		return m.getByNameAndActor(ctx, name, scope)
	}
	return nil, errors.New("not found")
}
func (m *mockKBRepo) Create(ctx context.Context, kb *domain.KnowledgeBase) error {
	if m.create != nil {
		return m.create(ctx, kb)
	}
	kb.ID = 1
	return nil
}
func (m *mockKBRepo) ListByActor(ctx context.Context, scope domain.ActorScope, page, pageSize int) ([]*domain.KnowledgeBase, int64, error) {
	if m.listByActor != nil {
		return m.listByActor(ctx, scope, page, pageSize)
	}
	return nil, 0, nil
}
func (m *mockKBRepo) ListByIDs(ctx context.Context, ids []uint64) ([]*domain.KnowledgeBase, error) {
	return nil, nil
}
func (m *mockKBRepo) UpdateCollection(ctx context.Context, id uint64, collection string) error {
	if m.updateCollection != nil {
		return m.updateCollection(ctx, id, collection)
	}
	return nil
}
func (m *mockKBRepo) DeleteByID(ctx context.Context, id uint64) error {
	if m.deleteByID != nil {
		return m.deleteByID(ctx, id)
	}
	return nil
}
func (m *mockKBRepo) CountActiveJobsByKB(ctx context.Context, kbID uint64) (int64, error) {
	if m.countActiveJobs != nil {
		return m.countActiveJobs(ctx, kbID)
	}
	return 0, nil
}

type mockDocRepo struct {
	getByID      func(ctx context.Context, id uint64) (*domain.Document, error)
	getByFileHash func(ctx context.Context, kbID uint64, fileHash string) (*domain.Document, error)
	listByKbIDForDelete func(ctx context.Context, kbID uint64) ([]*domain.Document, error)
}

func (m *mockDocRepo) GetByID(ctx context.Context, id uint64) (*domain.Document, error) {
	if m.getByID != nil {
		return m.getByID(ctx, id)
	}
	return nil, errors.New("not found")
}
func (m *mockDocRepo) GetByFileHash(ctx context.Context, kbID uint64, fileHash string) (*domain.Document, error) {
	if m.getByFileHash != nil {
		return m.getByFileHash(ctx, kbID, fileHash)
	}
	return nil, errors.New("not found")
}
func (m *mockDocRepo) ListByKbID(ctx context.Context, kbID uint64, page, pageSize int) ([]*domain.Document, int64, error) {
	return nil, 0, nil
}
func (m *mockDocRepo) CreateInTx(ctx context.Context, doc *domain.Document) error {
	doc.ID = 1
	return nil
}
func (m *mockDocRepo) UpdateStatus(ctx context.Context, id uint64, status domain.DocumentStatus, errorMsg string) error {
	return nil
}
func (m *mockDocRepo) UpdateChunkCount(ctx context.Context, id uint64, chunkCount int) error {
	return nil
}
func (m *mockDocRepo) SoftDelete(ctx context.Context, id uint64) error {
	return nil
}
func (m *mockDocRepo) SoftDeleteByKBID(ctx context.Context, kbID uint64) error {
	return nil
}
func (m *mockDocRepo) ListByKbIDForDelete(ctx context.Context, kbID uint64) ([]*domain.Document, error) {
	if m.listByKbIDForDelete != nil {
		return m.listByKbIDForDelete(ctx, kbID)
	}
	return nil, nil
}

type mockJobRepo struct {
	getByID      func(ctx context.Context, id uint64) (*domain.IngestJob, error)
	markRetrying func(ctx context.Context, id uint64, operatorID uint, reason string) (bool, error)
	markCanceled func(ctx context.Context, id uint64, operatorID uint, reason string) (bool, error)
}

func (m *mockJobRepo) GetByID(ctx context.Context, id uint64) (*domain.IngestJob, error) {
	if m.getByID != nil {
		return m.getByID(ctx, id)
	}
	return nil, errors.New("not found")
}
func (m *mockJobRepo) GetLatestByDocumentID(ctx context.Context, documentID uint64) (*domain.IngestJob, error) {
	return nil, errors.New("not found")
}
func (m *mockJobRepo) ListByKbID(ctx context.Context, kbID uint64, status *domain.JobStatus, page, pageSize int) ([]*domain.IngestJob, int64, error) {
	return nil, 0, nil
}
func (m *mockJobRepo) ListByActor(ctx context.Context, scope domain.ActorScope, status *domain.JobStatus, page, pageSize int) ([]*domain.IngestJob, int64, error) {
	return nil, 0, nil
}
func (m *mockJobRepo) CreateInTx(ctx context.Context, job *domain.IngestJob) error {
	job.ID = 1
	return nil
}
func (m *mockJobRepo) MarkRetrying(ctx context.Context, id uint64, operatorID uint, reason string) (bool, error) {
	if m.markRetrying != nil {
		return m.markRetrying(ctx, id, operatorID, reason)
	}
	return true, nil
}
func (m *mockJobRepo) MarkCanceled(ctx context.Context, id uint64, operatorID uint, reason string) (bool, error) {
	if m.markCanceled != nil {
		return m.markCanceled(ctx, id, operatorID, reason)
	}
	return true, nil
}
func (m *mockJobRepo) UpdateStatusFrom(ctx context.Context, id uint64, status domain.JobStatus, errorMsg string, fromStatuses ...domain.JobStatus) (bool, error) {
	return true, nil
}
func (m *mockJobRepo) UpdateFailureState(ctx context.Context, id uint64, status domain.JobStatus, errorMsg, errorCode, errorDetail string, nextRetryAt *time.Time, incrementRetry bool) error {
	return nil
}
func (m *mockJobRepo) ListJobIDsByKb(ctx context.Context, kbID uint64) ([]uint64, error) {
	return nil, nil
}
func (m *mockJobRepo) DeleteByKBID(ctx context.Context, kbID uint64) error {
	return nil
}
func (m *mockJobRepo) DeleteOperationLogsByJobIDs(ctx context.Context, jobIDs []uint64) error {
	return nil
}

type mockPermGrant struct{}
func (m *mockPermGrant) GrantAdmin(ctx context.Context, tenantID, kbID uint64) error { return nil }

type mockAuditRecorder struct{}
func (m *mockAuditRecorder) Record(ctx context.Context, event *domain.AuditEvent) error { return nil }

type mockOpLogger struct{}
func (m *mockOpLogger) Log(ctx context.Context, log *domain.JobOperationLog) error { return nil }

type mockMilvusPort struct{ enabled bool }
func (m *mockMilvusPort) DropCollectionIfExists(ctx context.Context, collection string) error { return nil }
func (m *mockMilvusPort) DeleteDocumentVectors(ctx context.Context, collection string, documentID uint64) error { return nil }
func (m *mockMilvusPort) IsEnabled() bool { return m.enabled }

type mockFileRemover struct{}
func (m *mockFileRemover) Remove(path string) error { return nil }

type mockTxManager struct{}
func (m *mockTxManager) ExecuteInTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type mockStorage struct{}
func (m *mockStorage) PutObject(ctx context.Context, objectKey string, content []byte, contentType string) (domain.StoredFile, error) {
	return domain.StoredFile{StoragePath: "/tmp/" + objectKey}, nil
}

type mockPublisher struct{ err error }
func (m *mockPublisher) Publish(ctx context.Context, payload domain.IngestPayload) error { return m.err }

// === 测试用例 ===

func newTestCollectionBinder(kbRepo domain.KnowledgeBaseRepository) *CollectionBindingService {
	return NewCollectionBindingService(kbRepo, domain.CollectionAssignmentPolicy{
		ConfigKnowledgeCollection: "fallback_kb",
		ConfigDefaultCollection:   "fallback_default",
	})
}

func TestKBService_Create_NameExists(t *testing.T) {
	kbRepo := &mockKBRepo{
		getByNameAndActor: func(ctx context.Context, name string, scope domain.ActorScope) (*domain.KnowledgeBase, error) {
			return &domain.KnowledgeBase{ID: 1, Name: name}, nil
		},
	}
	binder := newTestCollectionBinder(kbRepo)
	svc := NewKBService(kbRepo, &mockDocRepo{}, &mockJobRepo{}, binder, &mockPermGrant{}, &mockAuditRecorder{}, &mockMilvusPort{}, &mockFileRemover{}, &mockTxManager{})

	_, err := svc.Create(context.Background(), CreateKBCommand{Name: "test", Scope: domain.ActorScope{UserID: 1}})
	if err != ErrKBNameAlreadyExists {
		t.Fatalf("expected ErrKBNameAlreadyExists, got %v", err)
	}
}

func TestKBService_Create_Success(t *testing.T) {
	kbRepo := &mockKBRepo{
		getByNameAndActor: func(ctx context.Context, name string, scope domain.ActorScope) (*domain.KnowledgeBase, error) {
			return nil, errors.New("not found")
		},
	}
	binder := newTestCollectionBinder(kbRepo)
	svc := NewKBService(kbRepo, &mockDocRepo{}, &mockJobRepo{}, binder, &mockPermGrant{}, &mockAuditRecorder{}, &mockMilvusPort{}, &mockFileRemover{}, &mockTxManager{})

	kb, err := svc.Create(context.Background(), CreateKBCommand{Name: "test", Scope: domain.ActorScope{UserID: 1, TenantID: 5}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if kb.Name != "test" {
		t.Fatalf("expected name test, got %s", kb.Name)
	}
	if kb.Status != domain.KnowledgeBaseStatusActive {
		t.Fatalf("expected status active, got %s", kb.Status)
	}
	if kb.VectorCollection == "" {
		t.Fatal("expected collection assigned")
	}
}

func TestKBService_Delete_ActiveJobs(t *testing.T) {
	kbRepo := &mockKBRepo{
		getByID: func(ctx context.Context, id uint64) (*domain.KnowledgeBase, error) {
			return &domain.KnowledgeBase{ID: id, UserID: 1, TenantID: 5, VectorCollection: "kb_1_docs"}, nil
		},
		countActiveJobs: func(ctx context.Context, kbID uint64) (int64, error) {
			return 3, nil
		},
	}
	binder := newTestCollectionBinder(kbRepo)
	svc := NewKBService(kbRepo, &mockDocRepo{}, &mockJobRepo{}, binder, &mockPermGrant{}, &mockAuditRecorder{}, &mockMilvusPort{}, &mockFileRemover{}, &mockTxManager{})

	_, err := svc.Delete(context.Background(), 1, domain.ActorScope{UserID: 1, TenantID: 5}, "test")
	if err != ErrKBHasActiveJobs {
		t.Fatalf("expected ErrKBHasActiveJobs, got %v", err)
	}
}

func TestKBService_GetForActor_NotFound(t *testing.T) {
	kbRepo := &mockKBRepo{
		getByID: func(ctx context.Context, id uint64) (*domain.KnowledgeBase, error) {
			return nil, errors.New("not found")
		},
	}
	binder := newTestCollectionBinder(kbRepo)
	svc := NewKBService(kbRepo, &mockDocRepo{}, &mockJobRepo{}, binder, &mockPermGrant{}, &mockAuditRecorder{}, &mockMilvusPort{}, &mockFileRemover{}, &mockTxManager{})

	_, err := svc.GetForActor(context.Background(), 1, domain.ActorScope{UserID: 1})
	if err != ErrKBNotFound {
		t.Fatalf("expected ErrKBNotFound, got %v", err)
	}
}

func TestKBService_GetForActor_TenantMismatch(t *testing.T) {
	kbRepo := &mockKBRepo{
		getByID: func(ctx context.Context, id uint64) (*domain.KnowledgeBase, error) {
			return &domain.KnowledgeBase{ID: id, TenantID: 10, UserID: 1}, nil
		},
	}
	binder := newTestCollectionBinder(kbRepo)
	svc := NewKBService(kbRepo, &mockDocRepo{}, &mockJobRepo{}, binder, &mockPermGrant{}, &mockAuditRecorder{}, &mockMilvusPort{}, &mockFileRemover{}, &mockTxManager{})

	_, err := svc.GetForActor(context.Background(), 1, domain.ActorScope{UserID: 99, TenantID: 20})
	if err != ErrKBNotFound {
		t.Fatalf("expected ErrKBNotFound for tenant mismatch, got %v", err)
	}
}

func TestJobService_Retry_NotFailed(t *testing.T) {
	jobRepo := &mockJobRepo{
		getByID: func(ctx context.Context, id uint64) (*domain.IngestJob, error) {
			return &domain.IngestJob{ID: id, KbID: 1, DocumentID: 1, Status: domain.JobStatusPending}, nil
		},
	}
	kbRepo := &mockKBRepo{
		getByID: func(ctx context.Context, id uint64) (*domain.KnowledgeBase, error) {
			return &domain.KnowledgeBase{ID: id, UserID: 1, VectorCollection: "kb_1_docs"}, nil
		},
	}
	binder := newTestCollectionBinder(kbRepo)
	svc := NewJobService(jobRepo, &mockDocRepo{}, kbRepo, binder, &mockPublisher{}, &mockOpLogger{})

	_, err := svc.Retry(context.Background(), 1, domain.ActorScope{UserID: 1}, "test")
	if err != ErrJobRetryNotAllowed {
		t.Fatalf("expected ErrJobRetryNotAllowed, got %v", err)
	}
}

func TestJobService_Cancel_Completed(t *testing.T) {
	jobRepo := &mockJobRepo{
		getByID: func(ctx context.Context, id uint64) (*domain.IngestJob, error) {
			return &domain.IngestJob{ID: id, KbID: 1, DocumentID: 1, Status: domain.JobStatusCompleted}, nil
		},
	}
	kbRepo := &mockKBRepo{
		getByID: func(ctx context.Context, id uint64) (*domain.KnowledgeBase, error) {
			return &domain.KnowledgeBase{ID: id, UserID: 1, VectorCollection: "kb_1_docs"}, nil
		},
	}
	binder := newTestCollectionBinder(kbRepo)
	svc := NewJobService(jobRepo, &mockDocRepo{}, kbRepo, binder, &mockPublisher{}, &mockOpLogger{})

	_, err := svc.Cancel(context.Background(), 1, domain.ActorScope{UserID: 1}, "test")
	if err != ErrJobCancelNotAllowed {
		t.Fatalf("expected ErrJobCancelNotAllowed, got %v", err)
	}
}

func TestDocumentCommandService_Upload_Reused(t *testing.T) {
	kbRepo := &mockKBRepo{
		getByID: func(ctx context.Context, id uint64) (*domain.KnowledgeBase, error) {
			return &domain.KnowledgeBase{ID: id, UserID: 1, TenantID: 0, VectorCollection: "kb_1_docs"}, nil
		},
	}
	docRepo := &mockDocRepo{
		getByFileHash: func(ctx context.Context, kbID uint64, fileHash string) (*domain.Document, error) {
			return &domain.Document{ID: 10, KbID: kbID, FileHash: fileHash, Status: domain.DocumentStatusCompleted}, nil
		},
	}
	binder := newTestCollectionBinder(kbRepo)
	svc := NewDocumentCommandService(docRepo, &mockJobRepo{}, kbRepo, binder, &mockPublisher{}, &mockStorage{}, &mockAuditRecorder{}, &mockMilvusPort{}, &mockTxManager{}, &mockFileRemover{})

	result, err := svc.Upload(context.Background(), UploadDocumentCommand{
		KBID:    1,
		FileName: "test.pdf",
		FileType: "pdf",
		Content: []byte("test"),
		Hash:    "abc123",
		Scope:   domain.ActorScope{UserID: 1},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Reused {
		t.Fatal("expected reused=true for duplicate file")
	}
	if result.DocumentID != 10 {
		t.Fatalf("expected document_id=10, got %d", result.DocumentID)
	}
}

func (m *mockDocRepo) StageUpload(context.Context, uint64, *domain.Document, *domain.IngestJob) (domain.UploadReservation, error) {
	return domain.UploadReservation{}, errors.New("未配置上传桩")
}
func (m *mockDocRepo) SetUploadState(ctx context.Context, id uint64, version uint32, status domain.DocumentStatus, detail string) error {
	return m.UpdateStatus(ctx, id, status, detail)
}

func (m *mockDocRepo) FailEnqueue(context.Context, *domain.IngestJob, domain.JobStatus, string) error {
	return nil
}

func TestConcurrentUploadObjectKeys(t *testing.T) {
	first := buildObjectKey(1, "same.txt")
	if first == buildObjectKey(1, "same.txt") {
		t.Fatalf("两次上传共享了源文件 %s", first)
	}
}
