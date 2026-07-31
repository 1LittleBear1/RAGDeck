package kb

import (
	"testing"
	"time"

	"interview-agents/internal/model"
	"interview-agents/internal/repository"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// openRetrieveLogTestDB 建立内存库并接管全局 DB，测试结束后恢复。
func openRetrieveLogTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.KBRetrieveLog{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	original := repository.DB
	repository.DB = db
	model.SetDBGetter(func() *gorm.DB { return repository.DB })
	t.Cleanup(func() { repository.DB = original })
	return db
}

// persistRetrieveLog 必须同步写入：函数返回后立刻按 request_id 就能查到记录，
// 否则外部 Agent 紧接 retrieve 调用诊断接口会命中 404 时序竞态。
func TestPersistRetrieveLogIsSynchronous(t *testing.T) {
	db := openRetrieveLogTestDB(t)

	persistRetrieveLog(&model.KBRetrieveLog{
		RequestID:    "req-sync-1",
		UserID:       11,
		KBIDs:        "9",
		Query:        "试用期员工如何审批？",
		ResultStatus: model.RetrieveResultStatusSuccess,
		DebugTrace:   `{"request_id":"req-sync-1","debug_available":true}`,
	})

	var row model.KBRetrieveLog
	if err := db.Where("request_id = ?", "req-sync-1").First(&row).Error; err != nil {
		t.Fatalf("retrieve log should be readable right after persist: %v", err)
	}
	if row.DebugTrace == "" {
		t.Fatal("debug_trace should be persisted together with the log row")
	}
}

// 重复写入同一 request_id 不得产生重复记录。
func TestPersistRetrieveLogDoesNotDuplicate(t *testing.T) {
	db := openRetrieveLogTestDB(t)

	entry := &model.KBRetrieveLog{
		RequestID:    "req-sync-dup",
		UserID:       11,
		KBIDs:        "9",
		Query:        "重复写入",
		ResultStatus: model.RetrieveResultStatusSuccess,
	}
	persistRetrieveLog(entry)
	persistRetrieveLog(&model.KBRetrieveLog{
		RequestID:    "req-sync-dup",
		UserID:       11,
		KBIDs:        "9",
		Query:        "重复写入",
		ResultStatus: model.RetrieveResultStatusSuccess,
	})

	var count int64
	if err := db.Model(&model.KBRetrieveLog{}).Where("request_id = ?", "req-sync-dup").Count(&count).Error; err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Fatalf("rows = %d, want 1", count)
	}
}

// 数据库卡顿时不得无限阻塞 retrieve：超时后立即返回，写入在后台继续。
// 用信号量而非睡眠时长判断，避免测试受负载影响。
func TestPersistRetrieveLogReturnsOnTimeout(t *testing.T) {
	db := openRetrieveLogTestDB(t)
	createEntered := make(chan struct{})
	release := make(chan struct{})
	if err := db.Callback().Create().Before("gorm:create").Register("kb_test_block_create", func(tx *gorm.DB) {
		close(createEntered)
		<-release
	}); err != nil {
		t.Fatalf("register callback: %v", err)
	}
	originalTimeout := retrieveLogPersistTimeout
	retrieveLogPersistTimeout = 20 * time.Millisecond
	t.Cleanup(func() { retrieveLogPersistTimeout = originalTimeout })

	returned := make(chan struct{})
	go func() {
		persistRetrieveLog(&model.KBRetrieveLog{
			RequestID:    "req-slow-db",
			UserID:       11,
			KBIDs:        "9",
			Query:        "数据库卡顿",
			ResultStatus: model.RetrieveResultStatusSuccess,
		})
		close(returned)
	}()

	select {
	case <-createEntered:
	case <-time.After(3 * time.Second):
		t.Fatal("create callback was never entered")
	}
	// 写入仍被阻塞，但 persistRetrieveLog 必须已经因超时返回。
	select {
	case <-returned:
	case <-time.After(3 * time.Second):
		t.Fatal("persistRetrieveLog did not return while the database was blocked")
	}

	close(release)
	deadline := time.Now().Add(3 * time.Second)
	for {
		var count int64
		if err := db.Model(&model.KBRetrieveLog{}).Where("request_id = ?", "req-slow-db").Count(&count).Error; err != nil {
			t.Fatalf("count: %v", err)
		}
		if count == 1 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("background write did not finish")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// 数据库不可用时不得 panic，也不得吞掉写入路径：仅跳过持久化。
func TestPersistRetrieveLogSkipsWhenDBMissing(t *testing.T) {
	original := repository.DB
	repository.DB = nil
	t.Cleanup(func() { repository.DB = original })

	persistRetrieveLog(&model.KBRetrieveLog{RequestID: "req-no-db"})
}
