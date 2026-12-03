package client

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPublicTaskClientSnapshotAndConflict(t *testing.T) {
	const id = uint64(9007199254740993)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("缺少请求凭据")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/ingest-jobs/9007199254740993":
			if _, err := w.Write([]byte(`{"code":0,"data":{"job_id":9007199254740993,"task_id":"9007199254740993","retry_count":2,"status":"completed","raw_status":"completed","finished_at":"2026-11-30T14:00:02Z"}}`)); err != nil {
				t.Error(err)
			}
		case "POST /v1/ingest-jobs/9007199254740993/cancel":
			var body struct{ Reason string }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Reason != "撤回" {
				t.Error("取消请求体有误", err)
			}
			w.WriteHeader(409)
			if _, err := w.Write([]byte(`{"message":"job cannot be canceled","data":{"error_code":"JOB_CANCEL_NOT_ALLOWED"}}`)); err != nil {
				t.Error(err)
			}
		default:
			t.Error("意外路径", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer upstream.Close()
	c, err := New(upstream.URL, "fixture", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	result, err := c.GetIngestTask(t.Context(), id)
	if err != nil || result.JobID != id || result.RetryCount != 2 || result.Status != "completed" || result.FinishedAt == nil || result.StartedAt != nil {
		t.Fatal(result, err)
	}
	_, err = c.CancelIngestTask(t.Context(), id, "撤回")
	var failure *UpstreamError
	if !errors.As(err, &failure) || failure.Code != "conflict" || failure.BusinessCode != "JOB_CANCEL_NOT_ALLOWED" || failure.Retryable {
		t.Fatal(err)
	}
}
