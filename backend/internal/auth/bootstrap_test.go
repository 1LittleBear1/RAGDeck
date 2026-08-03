package auth

import (
	"testing"

	"interview-agents/internal/config"
	"interview-agents/internal/model"
	"interview-agents/internal/repository"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// setupBootstrapTestDB 创建内存 SQLite 数据库用于 BootstrapAdmin 测试
func setupBootstrapTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test database: %v", err)
	}
	if err := db.AutoMigrate(&model.RAGTenant{}, &model.RAGUser{}); err != nil {
		t.Fatalf("failed to migrate test database: %v", err)
	}
	return db
}

// TestBootstrapAdmin_CreatesUserWhenNotExists 验证当用户不存在时 BootstrapAdmin 正确创建管理员
// 这是回归测试：修复前 GetByEmail 返回非 nil 指针导致 bootstrap 永远跳过创建
func TestBootstrapAdmin_CreatesUserWhenNotExists(t *testing.T) {
	db := setupBootstrapTestDB(t)

	cfg := &config.Config{
		RAG: config.RAGConfig{
			Environment: "dev",
			Auth: config.AuthConfig{
				BootstrapEnabled:       true,
				BootstrapAdminEmail:    "admin@example.com",
				BootstrapAdminPassword: "Admin@123456",
				BootstrapAdminName:     "Admin",
				BootstrapTenantName:    "Default",
			},
		},
	}

	if err := BootstrapAdmin(cfg, db); err != nil {
		t.Fatalf("BootstrapAdmin failed: %v", err)
	}

	// 验证用户已创建
	userRepo := repository.NewRAGUserRepository(db)
	user, err := userRepo.GetByEmail("admin@example.com")
	if err != nil {
		t.Fatalf("expected user to be created, but GetByEmail returned error: %v", err)
	}
	if user.ID == 0 {
		t.Fatal("expected user ID > 0, got 0 — user was not created")
	}
	if user.Email != "admin@example.com" {
		t.Errorf("expected email=admin@example.com, got %s", user.Email)
	}
	if user.Role != RoleOwner {
		t.Errorf("expected role=%s, got %s", RoleOwner, user.Role)
	}
	if user.Status != "active" {
		t.Errorf("expected status=active, got %s", user.Status)
	}

	// 验证密码可校验
	if !CheckPassword("Admin@123456", user.PasswordHash) {
		t.Error("CheckPassword should return true for the bootstrap password")
	}
}

// TestBootstrapAdmin_SkipsWhenUserExists 验证当用户已存在时 BootstrapAdmin 跳过创建（幂等）
func TestBootstrapAdmin_SkipsWhenUserExists(t *testing.T) {
	db := setupBootstrapTestDB(t)

	cfg := &config.Config{
		RAG: config.RAGConfig{
			Environment: "dev",
			Auth: config.AuthConfig{
				BootstrapEnabled:       true,
				BootstrapAdminEmail:    "admin@example.com",
				BootstrapAdminPassword: "Admin@123456",
				BootstrapAdminName:     "Admin",
				BootstrapTenantName:    "Default",
			},
		},
	}

	// 第一次调用：创建用户
	if err := BootstrapAdmin(cfg, db); err != nil {
		t.Fatalf("first BootstrapAdmin call failed: %v", err)
	}

	userRepo := repository.NewRAGUserRepository(db)
	user1, _ := userRepo.GetByEmail("admin@example.com")
	if user1.ID == 0 {
		t.Fatal("first call should have created the user")
	}

	// 第二次调用：应跳过创建
	if err := BootstrapAdmin(cfg, db); err != nil {
		t.Fatalf("second BootstrapAdmin call failed: %v", err)
	}

	// 验证没有创建重复用户
	var count int64
	db.Model(&model.RAGUser{}).Where("email = ?", "admin@example.com").Count(&count)
	if count != 1 {
		t.Errorf("expected 1 user with admin@example.com, got %d", count)
	}
}

// TestBootstrapAdmin_UpdatesPasswordWhenMismatch 验证当用户已存在但密码不匹配时，
// BootstrapAdmin 会更新密码为当前配置的值（修复 401 问题）
func TestBootstrapAdmin_UpdatesPasswordWhenMismatch(t *testing.T) {
	db := setupBootstrapTestDB(t)

	// 第一次用密码 A 创建用户
	cfgA := &config.Config{
		RAG: config.RAGConfig{
			Environment: "dev",
			Auth: config.AuthConfig{
				BootstrapEnabled:       true,
				BootstrapAdminEmail:    "admin@example.com",
				BootstrapAdminPassword: "Admin@123456",
				BootstrapAdminName:     "Admin",
				BootstrapTenantName:    "Default",
			},
		},
	}
	if err := BootstrapAdmin(cfgA, db); err != nil {
		t.Fatalf("first BootstrapAdmin call failed: %v", err)
	}

	// 验证密码 A 可用
	userRepo := repository.NewRAGUserRepository(db)
	user, _ := userRepo.GetByEmail("admin@example.com")
	if !CheckPassword("Admin@123456", user.PasswordHash) {
		t.Fatal("password A should work after initial bootstrap")
	}

	// 第二次用密码 B 调用（模拟 config.yaml 修改了密码）
	cfgB := &config.Config{
		RAG: config.RAGConfig{
			Environment: "dev",
			Auth: config.AuthConfig{
				BootstrapEnabled:       true,
				BootstrapAdminEmail:    "admin@example.com",
				BootstrapAdminPassword: "NewPass@123456",
				BootstrapAdminName:     "Admin",
				BootstrapTenantName:    "Default",
			},
		},
	}
	if err := BootstrapAdmin(cfgB, db); err != nil {
		t.Fatalf("second BootstrapAdmin call failed: %v", err)
	}

	// 验证密码已更新为 B
	user2, _ := userRepo.GetByEmail("admin@example.com")
	if !CheckPassword("NewPass@123456", user2.PasswordHash) {
		t.Error("password should be updated to new value after bootstrap with mismatched password")
	}
	// 旧密码应失效
	if CheckPassword("Admin@123456", user2.PasswordHash) {
		t.Error("old password should no longer work after update")
	}
	// 仍是同一个用户
	if user.ID != user2.ID {
		t.Errorf("user ID should not change, got %d vs %d", user.ID, user2.ID)
	}
}
