package service

import (
	"testing"

	"task229-causaltrace/internal/store"
)

func newSvc(t *testing.T) *Service {
	t.Helper()
	st, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return New(st)
}

func TestEndToEndRetryLoop(t *testing.T) {
	svc := newSvc(t)
	batch, err := svc.CreateBatch("e2e")
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}
	id := batch.ID
	if err := svc.DeclareClock(id, "serviceA", 0); err != nil {
		t.Fatalf("declare: %v", err)
	}
	if err := svc.DeclareClock(id, "serviceB", 0); err != nil {
		t.Fatalf("declare: %v", err)
	}
	const trace = "4bf92f3577b34da6a3ce929d0e0e4736"
	// 构造重试环：op1 由 s2/s4/s6 三个 span 执行，互相 RetryOf 指向，形成 s2->s6->s4->s2 环。
	inputs := []IngestInput{
		{BatchID: id, TraceID: trace, SpanID: "a1b2c3d4", Service: "gateway", Operation: "recv", RawTimestamp: 100},
		{BatchID: id, TraceID: trace, SpanID: "e5f6a7b8", ParentSpanID: "a1b2c3d4", Service: "serviceA", Operation: "op1", RawTimestamp: 110, MessageKey: trace + "/e5f6a7b8/op1", RetryOf: "f6e5d4c3"},
		{BatchID: id, TraceID: trace, SpanID: "c9d0e1f2", ParentSpanID: "e5f6a7b8", Service: "serviceB", Operation: "op2", RawTimestamp: 120, MessageKey: trace + "/c9d0e1f2/op2"},
		{BatchID: id, TraceID: trace, SpanID: "a3b4c5d6", ParentSpanID: "e5f6a7b8", Service: "serviceA", Operation: "op1", RawTimestamp: 130, MessageKey: trace + "/a3b4c5d6/op1", RetryOf: "e5f6a7b8"},
		{BatchID: id, TraceID: trace, SpanID: "f6e5d4c3", ParentSpanID: "e5f6a7b8", Service: "serviceA", Operation: "op1", RawTimestamp: 140, MessageKey: trace + "/f6e5d4c3/op1", RetryOf: "a3b4c5d6"},
	}
	for i, in := range inputs {
		if _, err := svc.Ingest(in); err != nil {
			t.Fatalf("ingest[%d]: %v", i, err)
		}
	}
	if err := svc.Stitch(id); err != nil {
		t.Fatalf("stitch: %v", err)
	}
	r, _, err := svc.Diagnose(id)
	if err != nil {
		t.Fatalf("diagnose: %v", err)
	}
	if len(r.RetryLoops) == 0 {
		t.Fatal("expected a retry loop from RetryOf edge")
	}
	snapID, err := svc.FreezeSnapshot(id, r, "conclusion")
	if err != nil {
		t.Fatalf("freeze: %v", err)
	}
	if err := svc.ConfirmBatch(id); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if err := svc.PublishSnapshot(snapID); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if err := svc.SealBatch(id); err != nil {
		t.Fatalf("seal: %v", err)
	}
	// 封存后不可再 stitch。
	if err := svc.Stitch(id); err == nil {
		t.Fatal("sealed batch should reject re-stitch")
	}
}

func TestIdempotentIngest(t *testing.T) {
	svc := newSvc(t)
	batch, _ := svc.CreateBatch("dedup")
	id := batch.ID
	in := IngestInput{BatchID: id, TraceID: "4bf92f3577b34da6a3ce929d0e0e4736", SpanID: "a1b2c3d4", Service: "gateway", Operation: "recv", RawTimestamp: 100}
	r1, err := svc.Ingest(in)
	if err != nil {
		t.Fatalf("ingest1: %v", err)
	}
	r2, err := svc.Ingest(in)
	if err != nil {
		t.Fatalf("ingest2: %v", err)
	}
	if !r2.Duplicate {
		t.Fatal("second identical ingest should be marked duplicate")
	}
	if r1.Duplicate {
		t.Fatal("first ingest should not be duplicate")
	}
}
