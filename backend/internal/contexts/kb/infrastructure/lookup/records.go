package lookup

import (
	"errors"

	"interview-agents/internal/model"

	"gorm.io/gorm"
)

func Missing(err error) bool { return errors.Is(err, gorm.ErrRecordNotFound) }
func KnowledgeBase(id uint64) (*model.KBKnowledgeBase, error) {
	return model.KBKnowledgeBaseDao.GetByID(id)
}
func Document(id uint64) (*model.KBDocument, error) { return model.KBDocumentDao.GetByID(id) }
func Job(id uint64) (*model.KBIngestJob, error)     { return model.KBIngestJobDao.GetByID(id) }
