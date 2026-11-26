package dto

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWriteErrorUnifiedFormat(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteError(rec, http.StatusInternalServerError, "TASK_ALREADY_CLAIMED", "任务已经被其他 Agent 领取")

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}

	var body ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if body.Success {
		t.Fatal("success should be false on error")
	}
	if body.Error.Code != "TASK_ALREADY_CLAIMED" {
		t.Fatalf("code = %q, want TASK_ALREADY_CLAIMED", body.Error.Code)
	}
	if body.Error.Message == "" {
		t.Fatal("message should not be empty")
	}
}
