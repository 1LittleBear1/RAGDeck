package model

import (
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"testing"
	"time"
)

func TestExpiredLeaseTakeover(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	old := getDB
	SetDBGetter(func() *gorm.DB { return db })
	t.Cleanup(func() { SetDBGetter(old) })
	if err := db.AutoMigrate(&KBIngestJob{}); err != nil {
		t.Fatal(err)
	}
	j := KBIngestJob{Status: KBIngestJobStatusPending}
	if err := db.Create(&j).Error; err != nil {
		t.Fatal(err)
	}
	lease, err := KBIngestJobDao.ClaimForProcessingWithLease(j.ID, time.Minute)
	if err != nil || lease == nil {
		t.Fatal(lease, err)
	}
	if other, e := KBIngestJobDao.ClaimForProcessingWithLease(j.ID, time.Minute); e != nil || other != nil {
		t.Fatal(other, e)
	}
	if err := db.Model(&j).Update("lease_until", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if other, e := KBIngestJobDao.ClaimForProcessingWithLease(j.ID, time.Minute); e != nil || other == nil {
		t.Fatal(other, e)
	}
}
