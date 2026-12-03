package ingestcontrol

import (
	"interview-agents/internal/ragqueue"
)

func PauseKnowledgeIngest()         { ragqueue.PauseKnowledgeIngest() }
func ResumeKnowledgeIngest()        { ragqueue.ResumeKnowledgeIngest() }
func IsKnowledgeIngestPaused() bool { return ragqueue.IsKnowledgeIngestPaused() }
