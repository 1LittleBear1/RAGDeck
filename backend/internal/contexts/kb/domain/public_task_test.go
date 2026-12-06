package domain

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPublicTaskStatus(t *testing.T) {
	for _, tc := range []struct {
		raw  JobStatus
		want string
		poll int
	}{
		{JobStatusPending, "working", 2000}, {JobStatusProcessing, "working", 2000}, {JobStatusRetrying, "working", 2000}, {JobStatusCompleted, "completed", 0}, {JobStatusFailed, "failed", 0}, {JobStatusDead, "failed", 0}, {JobStatusCanceled, "cancelled", 0}, {"new", "working", 2000},
	} {
		status, poll := MapJobStatusToPublicTask(tc.raw)
		if status != tc.want || poll != tc.poll {
			t.Fatal(tc, status, poll)
		}
	}
}
func TestPublicTaskErrorContainsOnlyBusinessInformation(t *testing.T) {
	for _, raw := range []string{`C:\local\data`, "/var/log/job", "SELECT * FROM secret", "panic: goroutine", "dial tcp 10.0.0.1:3306", "Bearer secret", "https://user:pass@host", "ordinary prefix " + strings.Repeat("中", 220)} {
		got := SanitizePublicTaskError("parse_error", raw)
		if got == "" || strings.Contains(got, raw) || utf8.RuneCountInString(got) > 200 {
			t.Fatal(got)
		}
	}
	if got := SanitizePublicTaskError("", ErrURLFetchFailed.Error()+": dial tcp 10.0.0.1"); got != ErrURLFetchFailed.Error() {
		t.Fatal(got)
	}
	for _, raw := range []string{"", "网页抓取超时", "unsupported file type"} {
		if got := SanitizePublicTaskError("", raw); got != raw {
			t.Fatal(got)
		}
	}
	if PublicTaskErrorCode("user:password") != "ingest_error" || PublicTaskErrorCode("parse_error") != "parse_error" {
		t.Fatal("错误码脱敏有误")
	}
}
