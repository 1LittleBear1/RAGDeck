package config

import "testing"

func TestScheduledEvaluationEnvOverride(t *testing.T) {
	t.Setenv("RAG_ENABLE_SCHEDULED_EVALUATION", "true")
	cfg := &Config{}
	if err := cfg.applyRAGEnvOverrides(); err != nil {
		t.Fatal(err)
	}
	if !cfg.RAG.FeatureFlags.EnableScheduledEvaluation {
		t.Fatal("scheduled evaluation flag was not enabled")
	}
}
