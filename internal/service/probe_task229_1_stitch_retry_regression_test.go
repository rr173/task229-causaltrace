package service

import "testing"

func TestBug01_StitchRetryRebuildsPartialGraph(t *testing.T) {
	svc := newSvc(t)
	batch, err := svc.CreateBatch("retry-stitch")
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}
	const trace = "4bf92f3577b34da6a3ce929d0e0e4736"
	for i, in := range []IngestInput{
		{BatchID: batch.ID, TraceID: trace, SpanID: "a1b2c3d4", Service: "gateway", Operation: "receive", RawTimestamp: 10},
		{BatchID: batch.ID, TraceID: trace, SpanID: "e5f6a7b8", ParentSpanID: "a1b2c3d4", Service: "worker", Operation: "handle", RawTimestamp: 20},
	} {
		if _, err := svc.Ingest(in); err != nil {
			t.Fatalf("ingest[%d]: %v", i, err)
		}
	}
	if err := svc.Stitch(batch.ID); err == nil {
		t.Fatal("first stitch should wait for the worker clock declaration")
	}
	if err := svc.DeclareClock(batch.ID, "worker", 0); err != nil {
		t.Fatalf("declare worker clock: %v", err)
	}
	if err := svc.Stitch(batch.ID); err != nil {
		t.Fatalf("retry stitch: %v", err)
	}
	nodes, err := svc.ListNodes(batch.ID)
	if err != nil {
		t.Fatalf("list nodes: %v", err)
	}
	edges, err := svc.ListEdges(batch.ID)
	if err != nil {
		t.Fatalf("list edges: %v", err)
	}
	if len(nodes) != 2 || len(edges) != 1 {
		t.Fatalf("retry must rebuild one graph, got nodes=%d edges=%d", len(nodes), len(edges))
	}
	b, err := svc.GetBatch(batch.ID)
	if err != nil || b.State != "reviewing" {
		t.Fatalf("retry should finish reviewing, batch=%+v err=%v", b, err)
	}
}
