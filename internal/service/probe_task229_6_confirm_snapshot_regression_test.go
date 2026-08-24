package service

import (
	"errors"
	"testing"

	"task229-causaltrace/internal/model"
	"task229-causaltrace/internal/store"
)

func TestBug06_BatchCannotConfirmBeforeSnapshotPublication(t *testing.T) {
	st, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	svc := New(st)
	b, err := svc.CreateBatch("publish-gate")
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}
	if err := svc.Stitch(b.ID); err != nil {
		t.Fatalf("stitch: %v", err)
	}
	if err := svc.ConfirmBatch(b.ID); !errors.Is(err, model.ErrIllegalStateTransition) {
		t.Fatalf("confirm without published snapshot should fail, got %v", err)
	}
	got, err := svc.GetBatch(b.ID)
	if err != nil {
		t.Fatalf("get batch: %v", err)
	}
	if got.State != model.BatchReviewing {
		t.Fatalf("batch advanced unexpectedly: %s", got.State)
	}
}
