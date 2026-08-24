package service

import (
	"testing"
	"task229-causaltrace/internal/store"
)

func TestBug09_DeclaredClockSkewIsAppliedOnceDuringStitch(t *testing.T) {
	st, err := store.New(":memory:")
	if err != nil { t.Fatalf("open store: %v", err) }
	defer st.Close()
	svc := New(st)
	b, err := svc.CreateBatch("clock-correction")
	if err != nil { t.Fatalf("create batch: %v", err) }
	if err := svc.DeclareClock(b.ID, "worker", 100); err != nil { t.Fatalf("declare clock: %v", err) }
	trace := "4bf92f3577b34da6a3ce929d0e0e4736"
	for _, in := range []IngestInput{
		{BatchID: b.ID, TraceID: trace, SpanID: "a1b2c3d4", Service: "gateway", Operation: "send", RawTimestamp: 1000},
		{BatchID: b.ID, TraceID: trace, SpanID: "e5f6a7b8", ParentSpanID: "a1b2c3d4", Service: "worker", Operation: "handle", RawTimestamp: 2000, ClockSkewNS: 100},
	} {
		if _, err := svc.Ingest(in); err != nil { t.Fatalf("ingest: %v", err) }
	}
	if err := svc.Stitch(b.ID); err != nil { t.Fatalf("stitch: %v", err) }
	nodes, err := svc.ListNodes(b.ID)
	if err != nil { t.Fatalf("list nodes: %v", err) }
	found := false
	for _, n := range nodes {
		if n.SpanID == "e5f6a7b8" {
			found = true
			if n.CorrectedTS != 1900 { t.Fatalf("worker corrected timestamp=%d want=1900", n.CorrectedTS) }
		}
	}
	if !found { t.Fatal("worker node not found") }
}
