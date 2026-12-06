package observability

import (
	"testing"
	"time"

	"interview-agents/internal/model"
)

func TestOverviewWithoutHTTP(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	logs := []*model.KBRetrieveLog{{CreatedAt: start, DurationMs: 20}, {CreatedAt: start.Add(time.Hour), DurationMs: 30}}
	counts := BuildRetrieveRequestCountSeries(logs, start, time.Hour, 2)
	if len(counts) != 2 || counts[0].Count != 1 || counts[1].Count != 1 {
		t.Fatal(counts)
	}
	report := BuildReleaseSummary(120, start, logs)
	if report.TotalRequests != 2 || report.P95DurationMs != 20 {
		t.Fatal(report)
	}
}
