package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"task229-causaltrace/internal/service"
	"task229-causaltrace/internal/store"
)

func TestRouterRunsBatchThroughStitchPublishAndSeal(t *testing.T) {
	st, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	ts := httptest.NewServer(NewServer(service.New(st)).Router())
	defer ts.Close()

	var batch struct {
		ID string `json:"id"`
	}
	postJSON(t, ts.URL+"/api/batches", map[string]string{"name": "http-e2e"}, http.StatusCreated, &batch)
	if batch.ID == "" {
		t.Fatal("create batch returned empty id")
	}

	postJSON(t, ts.URL+"/api/clock", map[string]interface{}{
		"batch_id": batch.ID,
		"service":  "worker",
		"skew_ns":  0,
	}, http.StatusOK, nil)
	trace := "4bf92f3577b34da6a3ce929d0e0e4736"
	postJSON(t, ts.URL+"/api/ingest", map[string]interface{}{
		"batch_id": batch.ID, "trace_id": trace, "span_id": "a1b2c3d4",
		"service": "gateway", "operation": "receive", "raw_timestamp": 10,
	}, http.StatusCreated, nil)
	postJSON(t, ts.URL+"/api/ingest", map[string]interface{}{
		"batch_id": batch.ID, "trace_id": trace, "span_id": "e5f6a7b8",
		"parent_span_id": "a1b2c3d4", "service": "worker", "operation": "handle", "raw_timestamp": 20,
	}, http.StatusCreated, nil)

	postJSON(t, ts.URL+fmt.Sprintf("/api/batches/%s/stitch", batch.ID), nil, http.StatusOK, nil)
	var diagnosis struct {
		SnapshotID string `json:"snapshot_id"`
	}
	postJSON(t, ts.URL+"/api/diagnose", map[string]string{"batch_id": batch.ID}, http.StatusOK, &diagnosis)
	if diagnosis.SnapshotID == "" {
		t.Fatal("diagnose returned empty snapshot id")
	}
	postJSON(t, ts.URL+fmt.Sprintf("/api/snapshots/%s/publish", diagnosis.SnapshotID), nil, http.StatusOK, nil)
	postJSON(t, ts.URL+fmt.Sprintf("/api/batches/%s/confirm", batch.ID), nil, http.StatusOK, nil)
	postJSON(t, ts.URL+fmt.Sprintf("/api/batches/%s/seal", batch.ID), nil, http.StatusOK, nil)
}

func postJSON(t *testing.T, url string, body interface{}, wantStatus int, out interface{}) {
	t.Helper()
	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		payload = bytes.NewReader(data)
	}
	req, err := http.NewRequest(http.MethodPost, url, payload)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request %s: %v", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		data, _ := io.ReadAll(resp.Body)
		t.Fatalf("%s: status=%d want=%d body=%s", url, resp.StatusCode, wantStatus, data)
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatalf("decode %s: %v", url, err)
		}
	}
}
