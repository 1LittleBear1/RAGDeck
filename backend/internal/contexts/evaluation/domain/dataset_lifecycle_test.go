package domain

import "testing"

func TestEvalDatasetEditableOnlyBeforeReady(t *testing.T) {
	for _, item := range []struct {
		status   string
		editable bool
	}{{EvalDatasetStatusDraft, true}, {EvalDatasetStatusInvalid, true}, {EvalDatasetStatusReady, false}, {EvalDatasetStatusArchived, false}} {
		if got := (&EvalDataset{Status: item.status}).Editable(); got != item.editable {
			t.Fatalf("status %s editable=%v", item.status, got)
		}
	}
}
