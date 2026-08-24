package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"task229-causaltrace/internal/service"
	"task229-causaltrace/internal/store"
)

func TestBug10_MissingEdgeClassificationUsesCoverageInputs(t *testing.T) {
	st, err := store.New(":memory:")
	if err != nil { t.Fatalf("open store: %v", err) }
	defer st.Close()
	ts := httptest.NewServer(NewServer(service.New(st)).Router())
	defer ts.Close()
	body, _ := json.Marshal(map[string]any{"parent_span_id":"p", "child_span_id":"c", "observed_spans":2, "expected_spans":10})
	resp, err := http.Post(ts.URL+"/api/classify-missing", "application/json", bytes.NewReader(body))
	if err != nil { t.Fatalf("classify request: %v", err) }
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	var got struct{ Kind string `json:"kind"` }
	if err := json.Unmarshal(data, &got); err != nil { t.Fatalf("decode: %v", err) }
	if got.Kind != "sampled_loss" { t.Fatalf("kind=%q want sampled_loss", got.Kind) }
}
