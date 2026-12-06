package infrastructure

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	d "interview-agents/internal/contexts/evaluation/domain"
	"testing"
)

func TestReadActiveScopedVersion(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := sqlDB.Close(); err != nil {
			t.Error(err)
		}
	}()
	for _, stmt := range []string{
		"CREATE TABLE kb_document(id integer,tenant_id integer,kb_id integer,active_version integer,deleted integer,file_name text)",
		"CREATE TABLE kb_document_chunk_snapshot(document_id integer,tenant_id integer,kb_id integer,version integer,milvus_id text,chunk_index integer,chunk_id text,content text,section_path text)",
		"INSERT INTO kb_document VALUES (1,7,9,2,0,'手册'),(2,8,10,1,0,'手册')",
		"INSERT INTO kb_document_chunk_snapshot VALUES (1,7,9,1,'old',0,'v1','旧条款','期限'),(1,7,9,2,'old',0,'v2','新条款','期限'),(2,8,10,1,'other',0,'other','新条款','期限')",
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	a := d.AnchorTarget{FileName: "手册", Quote: "新条款"}
	c := d.DatasetCase{TenantID: 7, KBIDs: []uint64{9}, AnchorQuotes: []d.AnchorTarget{a}}
	snap, err := LoadActiveSnapshot(context.Background(), db, []d.DatasetCase{c})
	if err != nil {
		t.Fatal(err)
	}
	ids, err := snap.Match(c, a)
	if err != nil || len(ids) != 1 || ids[0] != "v2" || snap.CurrentID("old") != "v2" {
		t.Fatal(ids, err)
	}
	if _, err = snap.Text("other"); err == nil {
		t.Fatal("读到范围外切片")
	}
}
