package model

import (
	"os"
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// 用 MySQL 方言核对自动建表表达式，避免 SQLite 的时间默认值掩盖迁移差异。
func TestOutlineMySQLSchema(t *testing.T) {
	db, err := gorm.Open(mysql.New(mysql.Config{SkipInitializeWithVersion: true}), &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	stmt := &gorm.Statement{DB: db}
	if err := stmt.Parse(&KBDocumentOutlineNode{}); err != nil {
		t.Fatal(err)
	}
	if stmt.Table != "kb_document_outline_node" {
		t.Fatal(stmt.Table)
	}
	for name, prefix := range map[string]string{"SummaryStatus": "varchar(16)", "SectionHash": "varchar(64)", "SummaryError": "varchar(255)", "SummaryUpdatedAt": "datetime(3)"} {
		field := stmt.Schema.LookUpField(name)
		if field == nil || !strings.HasPrefix(strings.ToLower(db.Migrator().FullDataTypeOf(field).SQL), prefix) {
			t.Fatal(name)
		}
	}
	field := stmt.Schema.LookUpField("CreatedAt")
	typ := strings.ToLower(db.Migrator().FullDataTypeOf(field).SQL)
	if !strings.Contains(typ, "datetime(3)") || !strings.Contains(typ, "default current_timestamp(3)") {
		t.Fatal(typ)
	}
	for index, want := range map[string]string{"idx_kb_ver_summary_status": "kb_id,document_id,version,summary_status", "uk_doc_ver_node_key": "document_id,version,node_key", "idx_doc_ver_order": "document_id,version,sort_order", "idx_kb_doc_ver": "kb_id,document_id,version"} {
		idx := stmt.Schema.LookIndex(index)
		if idx == nil {
			t.Fatal(index)
		}
		var fields []string
		for _, f := range idx.Fields {
			fields = append(fields, f.DBName)
		}
		if strings.Join(fields, ",") != want || (index == "uk_doc_ver_node_key" && idx.Class != "UNIQUE") {
			t.Fatal(index, fields, idx.Class)
		}
	}
}

func TestOutlineSummaryMigration(t *testing.T) {
	states := []string{OutlineSummaryStatusPending, OutlineSummaryStatusReady, OutlineSummaryStatusFailed, OutlineSummaryStatusSkipped}
	if strings.Join(states, ",") != "pending,ready,failed,skipped" {
		t.Fatal(states)
	}
	for _, dir := range []string{"up", "down"} {
		sql, err := os.ReadFile("../../migrations/013_add_outline_pageindex_summary." + dir + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{OutlineFieldSummaryStatus, OutlineFieldSectionHash, OutlineFieldSummaryError, OutlineFieldSummaryUpdatedAt, "idx_kb_ver_summary_status"} {
			if !strings.Contains(string(sql), name) {
				t.Fatal(dir, name)
			}
		}
	}
}
