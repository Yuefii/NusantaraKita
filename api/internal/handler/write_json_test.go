package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// headerCapture records whether WriteHeader ran before the first Write,
// and what status was committed.
type headerCapture struct {
	http.ResponseWriter
	headerWritten bool
	status        int
	wroteBefore   bool
}

func (h *headerCapture) WriteHeader(status int) {
	h.headerWritten = true
	h.status = status
	h.ResponseWriter.WriteHeader(status)
}

func (h *headerCapture) Write(b []byte) (int, error) {
	if !h.headerWritten {
		h.wroteBefore = true
	}
	return h.ResponseWriter.Write(b)
}

func TestWriteJSONBuffersBeforeWriteHeader(t *testing.T) {
	t.Run("successful encode writes status after marshal", func(t *testing.T) {
		rec := httptest.NewRecorder()
		cap := &headerCapture{ResponseWriter: rec}

		writeJSON(cap, http.StatusCreated, map[string]string{"ok": "yes"})

		if cap.wroteBefore {
			t.Fatal("body was written before WriteHeader")
		}
		if !cap.headerWritten {
			t.Fatal("expected WriteHeader to be called")
		}
		if cap.status != http.StatusCreated {
			t.Fatalf("expected status %d, got %d", http.StatusCreated, cap.status)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("expected Content-Type application/json, got %q", ct)
		}

		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if body["ok"] != "yes" {
			t.Errorf("unexpected body: %s", rec.Body.String())
		}
		if !strings.HasSuffix(rec.Body.String(), "\n") {
			t.Errorf("expected trailing newline like Encoder.Encode, got %q", rec.Body.String())
		}
	})

	t.Run("marshal failure does not commit the original status", func(t *testing.T) {
		rec := httptest.NewRecorder()
		cap := &headerCapture{ResponseWriter: rec}

		// channels cannot be JSON-encoded
		writeJSON(cap, http.StatusOK, make(chan int))

		if !cap.headerWritten {
			t.Fatal("expected WriteHeader after buffering marshal failure")
		}
		if cap.status == http.StatusOK {
			t.Fatal("WriteHeader committed 200 before encode; marshal must run first")
		}
		if cap.status != http.StatusInternalServerError {
			t.Fatalf("expected status %d, got %d", http.StatusInternalServerError, cap.status)
		}

		var errResp errorResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if errResp.Error.Code != codeInternalError {
			t.Errorf("expected code %q, got %q", codeInternalError, errResp.Error.Code)
		}
	})
}
