package service

import (
	"errors"
	"testing"

	"task229-causaltrace/internal/model"
	"task229-causaltrace/internal/store"
)

func TestBug05_PublishedSnapshotCannotBePublishedAgain(t *testing.T) {
	st, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	svc := New(st)
	id, err := svc.FreezeSnapshot("batch-5", &model.DiagnosisResult{BatchID: "batch-5"}, "stable")
	if err != nil {
		t.Fatalf("freeze: %v", err)
	}
	if err := svc.PublishSnapshot(id); err != nil {
		t.Fatalf("first publish: %v", err)
	}
	if err := svc.PublishSnapshot(id); !errors.Is(err, model.ErrIllegalStateTransition) {
		t.Fatalf("second publish should be rejected, got %v", err)
	}
	snap, err := svc.GetSnapshot(id)
	if err != nil {
		t.Fatalf("get snapshot: %v", err)
	}
	if snap.State != model.SnapshotPublished {
		t.Fatalf("published snapshot changed state: %s", snap.State)
	}
}
