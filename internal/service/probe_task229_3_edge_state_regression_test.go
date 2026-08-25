package service

import (
	"errors"
	"testing"

	"task229-causaltrace/internal/model"
	"task229-causaltrace/internal/store"
)

func TestBug03_TerminalEdgeStateCannotBeRewritten(t *testing.T) {
	st, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	if err := st.NewEdgeStore().Create(&model.CausalEdge{ID: "edge-3", BatchID: "batch-3", FromNode: "a", ToNode: "b", EdgeType: "child"}); err != nil {
		t.Fatalf("create edge: %v", err)
	}
	svc := New(st)
	if err := svc.ConfirmEdge("edge-3"); err != nil {
		t.Fatalf("first confirmation: %v", err)
	}
	if err := svc.ConfirmEdge("edge-3"); !errors.Is(err, model.ErrDuplicateConfirm) {
		t.Fatalf("second confirmation should be rejected, got %v", err)
	}
	if err := svc.MarkSampledLoss("edge-3", "late sampling review"); err == nil {
		t.Fatal("confirmed edge must not be rewritten as sampled loss")
	}
	edge, err := st.NewEdgeStore().Get("edge-3")
	if err != nil {
		t.Fatalf("get edge: %v", err)
	}
	if edge.State != model.EdgeConfirmed {
		t.Fatalf("terminal state changed unexpectedly: %s", edge.State)
	}
}
