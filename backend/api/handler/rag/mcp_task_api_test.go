package rag

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	kb "interview-agents/internal/contexts/kb/application"
	"interview-agents/internal/contexts/kb/domain"
)

type taskFixture struct {
	job       domain.IngestJob
	cancels   int
	reason    string
	cancelErr error
}

func (f *taskFixture) GetForActor(_ context.Context, id uint64, scope domain.ActorScope) (*domain.IngestJob, error) {
	if id != f.job.ID || scope.TenantID != f.job.TenantID || !scope.APIKey || scope.UserID != 11 {
		return nil, kb.ErrJobNotFound
	}
	return &f.job, nil
}
func (f *taskFixture) Cancel(ctx context.Context, id uint64, scope domain.ActorScope, reason string) (kb.CancelJobResult, error) {
	f.cancels++
	job, err := f.GetForActor(ctx, id, scope)
	if err != nil {
		return kb.CancelJobResult{}, err
	}
	if f.cancelErr != nil {
		return kb.CancelJobResult{}, f.cancelErr
	}
	if !domain.CancelAllowedFrom(job.Status) {
		return kb.CancelJobResult{}, kb.ErrJobCancelNotAllowed
	}
	f.reason = reason
	job.Status = domain.JobStatusCanceled
	return kb.CancelJobResult{Job: job}, nil
}
func TestPublicTaskAuthorizationAndTransitions(t *testing.T) {
	f := newPublicFixture(t)
	f.h.GET("/v1/ingest-jobs/:job_id", GetIngestJob)
	f.h.POST("/v1/ingest-jobs/:job_id/cancel", CancelIngestJob)
	stamp := time.Now().UTC()
	jobs := &taskFixture{job: domain.IngestJob{ID: 512, TenantID: 7, KbID: 1, DocumentID: 108, SnapshotVersion: 2, Status: domain.JobStatusProcessing, CreatedAt: stamp, StartedAt: &stamp, UpdatedAt: stamp}}
	InitMCPPublicTaskHandler(jobs)
	const path = "/v1/ingest-jobs/512"
	const cancel = path + "/cancel"
	snapshot := func(body string, status string, poll int) {
		t.Helper()
		var data map[string]json.RawMessage
		if err := json.Unmarshal([]byte(body), &data); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"retry_count", "error_code", "error_message", "created_at", "started_at", "finished_at", "updated_at"} {
			if _, ok := data[key]; !ok {
				t.Fatalf("缺少快照字段 %s", key)
			}
		}
		var interval int
		if err := json.Unmarshal(data["poll_interval_ms"], &interval); err != nil {
			t.Fatal(err)
		}
		if interval != poll || string(data["status"]) != `"`+status+`"` || string(data["raw_status"]) != `"`+string(jobs.job.Status)+`"` || string(data["job_id"]) != "512" || string(data["task_id"]) != `"512"` || string(data["document_id"]) != "108" || string(data["kb_id"]) != "1" || string(data["snapshot_version"]) != "2" {
			t.Fatal(body)
		}
	}
	snapshot(f.request(t, path, f.readKey, "", 200), "working", 2000)
	jobs.job.Status = domain.JobStatusFailed
	jobs.job.ErrorMsg = "dial tcp internal-db:3306"
	body := f.request(t, path, f.key, "", 200)
	snapshot(body, "failed", 0)
	if strings.Contains(body, "internal-db") {
		t.Fatal(body)
	}
	jobs.job.Status = domain.JobStatusPending
	f.request(t, cancel, f.readKey, "", 403)
	jobs.job.KbID = 2
	f.request(t, path, f.key, "", 403)
	f.request(t, cancel, f.key, "", 403)
	jobs.job.KbID = 1
	jobs.job.TenantID = 8
	f.request(t, path, f.key, "", 404)
	f.request(t, cancel, f.key, "", 404)
	jobs.job.TenantID = 7
	f.request(t, "/v1/ingest-jobs/300", f.key, "", 404)
	for _, id := range []string{"0", "-1", "wrong", "18446744073709551616"} {
		f.request(t, "/v1/ingest-jobs/"+id, f.key, "", 400)
		f.request(t, "/v1/ingest-jobs/"+id+"/cancel", f.key, "", 400)
	}
	for _, invalid := range []string{"{", "null", "[]", `{"reason":"` + strings.Repeat("错", 201) + `"}`} {
		f.request(t, cancel, f.key, invalid, 400)
	}
	if jobs.cancels != 0 || jobs.job.Status != domain.JobStatusPending {
		t.Fatal("越权或非法请求触发了取消")
	}
	snapshot(f.request(t, cancel, f.key, "", 200), "cancelled", 0)
	jobs.job.Status = domain.JobStatusProcessing
	reason := strings.Repeat("撤", 200)
	snapshot(f.request(t, cancel, f.key, `{"reason":"`+reason+`"}`, 200), "cancelled", 0)
	if jobs.reason != reason || jobs.cancels != 2 {
		t.Fatal(jobs)
	}
	for _, status := range []domain.JobStatus{domain.JobStatusCanceled, domain.JobStatusCompleted} {
		jobs.job.Status = status
		if !strings.Contains(f.request(t, cancel, f.key, "{}", 409), "JOB_CANCEL_NOT_ALLOWED") {
			t.Fatal(status)
		}
	}
	jobs.job.Status = domain.JobStatusProcessing
	jobs.cancelErr = kb.ErrJobTransitionInvalid
	f.request(t, cancel, f.key, "{}", 409)
}
