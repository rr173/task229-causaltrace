package service

import (
	"testing"
	"task229-causaltrace/internal/store"
)

func TestBug08_DuplicateMessageDeliveryDoesNotBecomeRetryLoop(t *testing.T) {
	st, err := store.New(":memory:")
	if err != nil { t.Fatalf("open store: %v", err) }
	defer st.Close()
	svc := New(st)
	b, err := svc.CreateBatch("message-duplicate")
	if err != nil { t.Fatalf("create batch: %v", err) }
	trace := "4bf92f3577b34da6a3ce929d0e0e4736"
	for _, in := range []IngestInput{
		{BatchID: b.ID, TraceID: trace, SpanID: "a1b2c3d4", Service: "producer", Operation: "send", MessageKey: "msg-8", RawTimestamp: 10},
		{BatchID: b.ID, TraceID: trace, SpanID: "e5f6a7b8", Service: "consumer", Operation: "receive", MessageKey: "msg-8", RawTimestamp: 20},
	} {
		if _, err := svc.Ingest(in); err != nil { t.Fatalf("ingest: %v", err) }
	}
	if err := svc.Stitch(b.ID); err != nil { t.Fatalf("stitch: %v", err) }
	r, _, err := svc.Diagnose(b.ID)
	if err != nil { t.Fatalf("diagnose: %v", err) }
	if len(r.RetryLoops) != 0 { t.Fatalf("message duplicate produced retry loops: %v", r.RetryLoops) }
}
