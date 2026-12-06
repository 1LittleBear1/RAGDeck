package access

import (
	kbdomain "interview-agents/internal/contexts/kb/domain"
	"interview-agents/internal/contexts/kb/infrastructure/lookup"
	myerrors "interview-agents/internal/errors"
	"interview-agents/internal/model"
)

func MustKnowledgeBaseExist(kbID uint64) (*model.KBKnowledgeBase, error) {
	kb, err := lookup.KnowledgeBase(kbID)
	if err != nil {
		if lookup.Missing(err) {
			return nil, myerrors.NewNotFoundError("knowledge base")
		}
		return nil, myerrors.NewDBError("failed to get knowledge base", err)
	}
	return kb, nil
}

func MustKnowledgeBaseExistForActor(actor kbdomain.ActorScope, kbID uint64) (*model.KBKnowledgeBase, error) {
	kb, err := MustKnowledgeBaseExist(kbID)
	if err != nil {
		return nil, err
	}
	if kb == nil || !kbdomain.IsKnowledgeBaseAccessibleToActor(&kbdomain.KnowledgeBase{TenantID: kb.TenantID, UserID: kb.UserID, Status: kbdomain.KnowledgeBaseStatus(kb.Status)}, actor) {
		return nil, myerrors.NewNotFoundError("knowledge base")
	}
	return kb, nil
}

func MustDocumentExistForActor(actor kbdomain.ActorScope, documentID uint64) (*model.KBDocument, error) {
	doc, err := lookup.Document(documentID)
	if err != nil {
		if lookup.Missing(err) {
			return nil, myerrors.NewNotFoundError("document")
		}
		return nil, myerrors.NewDBError("failed to get document", err)
	}
	if _, err := MustKnowledgeBaseExistForActor(actor, doc.KbID); err != nil {
		return nil, err
	}
	return doc, nil
}

func MustJobExistForActor(actor kbdomain.ActorScope, jobID uint64) (*model.KBIngestJob, error) {
	job, err := lookup.Job(jobID)
	if err != nil {
		if lookup.Missing(err) {
			return nil, myerrors.NewNotFoundError("job")
		}
		return nil, myerrors.NewDBError("failed to get job", err)
	}
	if _, err := MustKnowledgeBaseExistForActor(actor, job.KbID); err != nil {
		return nil, err
	}
	return job, nil
}
func IsKnowledgeBaseAccessibleToActor(kb *model.KBKnowledgeBase, tenantID uint64, userID uint) bool {
	if kb == nil {
		return false
	}
	return kbdomain.IsKnowledgeBaseAccessibleToActor(&kbdomain.KnowledgeBase{TenantID: kb.TenantID, UserID: kb.UserID}, kbdomain.ActorScope{TenantID: tenantID, UserID: userID})
}
