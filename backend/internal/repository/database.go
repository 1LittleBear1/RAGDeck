package repository

import (
	"log"
	"time"

	"interview-agents/internal/config"
	"interview-agents/internal/model"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// DB is the shared database handle for the RAG platform services.
var DB *gorm.DB

// InitDatabaseOnly initializes the database connection without auto-migrating.
// RAG services can decide explicitly when to run the narrowed RAG migration set.
func InitDatabaseOnly(dbConfig config.DatabaseConfig) error {
	logLevel := logger.Info

	db, err := gorm.Open(mysql.Open(dbConfig.DSN), &gorm.Config{
		Logger: logger.Default.LogMode(logLevel),
	})
	if err != nil {
		return err
	}

	sqlDB, err := db.DB()
	if err != nil {
		return err
	}

	sqlDB.SetMaxIdleConns(dbConfig.MaxIdleConns)
	sqlDB.SetMaxOpenConns(dbConfig.MaxOpenConns)
	if dbConfig.ConnMaxLifetime != "" {
		connMaxLifetime, err := time.ParseDuration(dbConfig.ConnMaxLifetime)
		if err == nil {
			sqlDB.SetConnMaxLifetime(connMaxLifetime)
		}
	}

	DB = db
	model.SetDBGetter(GetDB)

	log.Println("database initialized without auto-migration")
	return nil
}

// MigrateRAGDatabase migrates only the tables required by the RAG admin platform.
func MigrateRAGDatabase(db *gorm.DB) error {
	// RAG 账号、租户与 API Key 表
	if err := db.AutoMigrate(&model.RAGTenant{}, &model.RAGUser{}, &model.RAGAPIKey{}, &model.RAGTenantKBPermission{}, &model.RAGModelProvider{}, &model.RAGUserModel{}, &model.RAGModelBinding{}, &model.AgentDiagnosisSnapshot{}); err != nil {
		log.Printf("[RAG-Server] Warning: RAG tenant/user/apikey auto migrate failed: %v", err)
	}

	return db.AutoMigrate(
		&model.KBKnowledgeBase{},
		&model.KBDocument{},
		&model.KBDocumentVersion{}, &model.KBDocumentChunkSnapshot{},
		&model.KBDocumentOutlineNode{},
		&model.KBIngestJob{},
		&model.KBJobOperationLog{},
		&model.KBIndexRegistry{},
		&model.KBIndexOperationLog{},
		&model.KBRetrieveLog{},
		&model.KBCostTrace{},
		&model.KBAuditEvent{},
		&model.KBEvalDataset{},
		&model.KBEvalCase{},
		&model.KBEvalRun{},
		&model.KBQualityFeedback{},
		&model.KBQualityIssue{},
		&model.KBQualityStatusHistory{},
		&model.KBReleaseRequest{},
		&model.KBReleaseOperation{},
		&model.KBReleaseObservation{},
		&evalScheduleMigration{},
		&evalQualityAlertMigration{},
	)
}

type evalScheduleMigration struct {
	ID              uint64     `gorm:"primaryKey;autoIncrement"`
	TenantID        uint64     `gorm:"index;not null"`
	DatasetID       uint64     `gorm:"index;not null"`
	Status          string     `gorm:"size:20;index;not null"`
	IntervalSeconds int        `gorm:"not null"`
	MaxRetries      int        `gorm:"not null;default:3"`
	RetryCount      int        `gorm:"not null;default:0"`
	NextRunAt       time.Time  `gorm:"index;not null"`
	LeaseOwner      string     `gorm:"size:128"`
	LeaseUntil      *time.Time `gorm:"index"`
	LastRunID       string     `gorm:"size:64"`
	LastError       string     `gorm:"size:2000"`
	CreatedAt       time.Time  `gorm:"autoCreateTime:milli"`
	UpdatedAt       time.Time  `gorm:"autoUpdateTime:milli"`
}

func (evalScheduleMigration) TableName() string { return "kb_eval_schedule" }

type evalQualityAlertMigration struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement"`
	TenantID  uint64    `gorm:"index;not null"`
	DedupeKey string    `gorm:"size:255;uniqueIndex;not null"`
	RunID     string    `gorm:"size:64;index;not null"`
	Severity  string    `gorm:"size:20;not null"`
	Status    string    `gorm:"size:20;index;not null"`
	Summary   string    `gorm:"size:2000"`
	CreatedAt time.Time `gorm:"autoCreateTime:milli"`
	UpdatedAt time.Time `gorm:"autoUpdateTime:milli"`
}

func (evalQualityAlertMigration) TableName() string { return "kb_eval_quality_alert" }

// GetDB returns the shared database instance.
func GetDB() *gorm.DB {
	return DB
}
