package graph

import (
	"testing"

	"task229-causaltrace/internal/ingest"
	"task229-causaltrace/internal/store"
)

func TestBuildNodesAndStitchCreatesParentEdge(t *testing.T) {
	st, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	const batchID = "batch-graph"
	const traceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	ing := ingest.NewService(st)
	inputs := []ingest.FragmentInput{
		{BatchID: batchID, TraceID: traceID, SpanID: "a1b2c3d4", Service: "gateway", Operation: "receive", RawTimestamp: 10},
		{BatchID: batchID, TraceID: traceID, SpanID: "e5f6a7b8", ParentSpanID: "a1b2c3d4", Service: "worker", Operation: "handle", RawTimestamp: 20},
	}
	for i, in := range inputs {
		if _, err := ing.Ingest(in); err != nil {
			t.Fatalf("ingest[%d]: %v", i, err)
		}
	}

	svc := NewService(st)
	if err := svc.BuildNodes(batchID, func(_ string, raw int64, _ bool) (int64, error) {
		return raw + 100, nil
	}); err != nil {
		t.Fatalf("build nodes: %v", err)
	}
	if err := svc.Stitch(batchID); err != nil {
		t.Fatalf("stitch: %v", err)
	}

	nodes, err := st.NewNodeStore().ListByBatch(batchID)
	if err != nil {
		t.Fatalf("list nodes: %v", err)
	}
	if len(nodes) != 2 || nodes[0].CorrectedTS != 110 || nodes[1].CorrectedTS != 120 {
		t.Fatalf("unexpected corrected nodes: %+v", nodes)
	}
	edges, err := st.NewEdgeStore().ListByBatch(batchID)
	if err != nil {
		t.Fatalf("list edges: %v", err)
	}
	if len(edges) != 1 || edges[0].EdgeType != "child" || edges[0].State != "candidate" {
		t.Fatalf("unexpected parent edge: %+v", edges)
	}
}
