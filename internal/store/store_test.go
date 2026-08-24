package store

import (
	"path/filepath"
	"testing"

	"task229-causaltrace/internal/model"
)

func TestBatchAndEdgeSurviveDatabaseReopen(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "causaltrace.db")
	st, err := New(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	batch := &model.TraceBatch{ID: "batch-restart", Name: "restart-check", State: model.BatchReceiving}
	if err := st.NewBatchStore().Create(batch); err != nil {
		t.Fatalf("create batch: %v", err)
	}
	if err := st.NewEdgeStore().Create(&model.CausalEdge{
		ID:       "edge-restart",
		BatchID:  batch.ID,
		FromNode: "node-a",
		ToNode:   "node-b",
		EdgeType: "child",
		State:    model.EdgeCandidate,
	}); err != nil {
		t.Fatalf("create edge: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	reopened, err := New(dbPath)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer reopened.Close()
	gotBatch, err := reopened.NewBatchStore().Get(batch.ID)
	if err != nil {
		t.Fatalf("get reopened batch: %v", err)
	}
	if gotBatch.Name != batch.Name || gotBatch.State != model.BatchReceiving {
		t.Fatalf("reopened batch mismatch: %+v", gotBatch)
	}
	gotEdge, err := reopened.NewEdgeStore().Get("edge-restart")
	if err != nil {
		t.Fatalf("get reopened edge: %v", err)
	}
	if gotEdge.BatchID != batch.ID || gotEdge.EdgeType != "child" || gotEdge.State != model.EdgeCandidate {
		t.Fatalf("reopened edge mismatch: %+v", gotEdge)
	}
}
