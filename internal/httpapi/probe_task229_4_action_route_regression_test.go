package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"task229-causaltrace/internal/service"
	"task229-causaltrace/internal/store"
)

func TestBug04_ActionRoutesPreserveResourceIDs(t *testing.T) {
	st, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	svc := service.New(st)
	b, err := svc.CreateBatch("route-id")
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}
	ts := httptest.NewServer(NewServer(svc).Router())
	defer ts.Close()
	resp, err := http.Post(ts.URL+fmt.Sprintf("/api/batches/%s/stitch", b.ID), "application/json", nil)
	if err != nil {
		t.Fatalf("stitch request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stitch route status=%d want=%d", resp.StatusCode, http.StatusOK)
	}
}
