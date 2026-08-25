package service

import (
	"testing"
	"task229-causaltrace/internal/model"
	"task229-causaltrace/internal/store"
)

func TestBug07_SelfCheckCountsDerivedDataAcrossAllBatches(t *testing.T) {
	st, err := store.New(":memory:")
	if err != nil { t.Fatalf("open store: %v", err) }
	defer st.Close()
	svc := New(st)
	first, err := svc.CreateBatch("with-data")
	if err != nil { t.Fatalf("create first batch: %v", err) }
	if err := st.NewNodeStore().Create(&model.SpanNode{ID: "node-7", BatchID: first.ID, SpanID: "a1b2c3d4", TraceID: "4bf92f3577b34da6a3ce929d0e0e4736", Service: "gateway", Operation: "receive"}); err != nil { t.Fatalf("create node: %v", err) }
	if _, err := svc.CreateBatch("empty"); err != nil { t.Fatalf("create second batch: %v", err) }
	rep := svc.SelfCheck()
	if rep.BatchCount != 2 { t.Fatalf("batch count=%d want=2", rep.BatchCount) }
	if rep.NodeCount != 1 { t.Fatalf("node count=%d want=1", rep.NodeCount) }
}
