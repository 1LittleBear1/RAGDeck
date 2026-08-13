package service

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"interview-agents/internal/model"
)

func newSnapshotTestService(t *testing.T) *AgentDiagnosisSnapshotService {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	if err := db.AutoMigrate(&model.AgentDiagnosisSnapshot{}); err != nil {
		t.Fatalf("迁移测试表失败: %v", err)
	}
	return NewAgentDiagnosisSnapshotService(db)
}

func TestAgentDiagnosisSnapshotLifecycleAndIsolation(t *testing.T) {
	service := newSnapshotTestService(t)
	created, err := service.Create(1, 2, CreateAgentDiagnosisSnapshotInput{KBID: 3, RequestID: "req-1", Question: "测试问题", Reliability: "reliable", SnapshotJSON: `{"requestId":"req-1"}`})
	if err != nil {
		t.Fatalf("创建快照失败: %v", err)
	}
	items, err := service.List(1, 2, 50)
	if err != nil || len(items) != 1 {
		t.Fatalf("历史列表不正确: items=%v err=%v", items, err)
	}
	if items[0].SnapshotJSON != "" {
		t.Fatal("历史列表不应返回完整快照")
	}
	detail, err := service.Get(1, 2, created.ID)
	if err != nil || detail.SnapshotJSON == "" {
		t.Fatalf("读取快照失败: detail=%v err=%v", detail, err)
	}
	if _, err := service.Get(1, 99, created.ID); err != ErrAgentDiagnosisSnapshotNotFound {
		t.Fatalf("其他用户不应读取快照: %v", err)
	}
	if err := service.Delete(1, 99, created.ID); err != ErrAgentDiagnosisSnapshotNotFound {
		t.Fatalf("其他用户不应删除快照: %v", err)
	}
	if err := service.Delete(1, 2, created.ID); err != nil {
		t.Fatalf("删除快照失败: %v", err)
	}
}
