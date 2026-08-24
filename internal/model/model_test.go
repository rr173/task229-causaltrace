package model

import "testing"

func TestValidateTraceID(t *testing.T) {
	if err := ValidateTraceID("4bf92f3577b34da6a3ce929d0e0e4736"); err != nil {
		t.Fatalf("valid trace id rejected: %v", err)
	}
	if err := ValidateTraceID("abc123"); err == nil {
		t.Fatal("short trace id should be rejected")
	}
	if err := ValidateTraceID(""); err == nil {
		t.Fatal("empty trace id should be rejected")
	}
}

func TestValidateSpanID(t *testing.T) {
	if err := ValidateSpanID("a1b2c3d4"); err != nil {
		t.Fatalf("valid span id rejected: %v", err)
	}
	if err := ValidateSpanID("zzzz"); err == nil {
		t.Fatal("invalid span id should be rejected")
	}
	if err := ValidateSpanID(""); err != nil {
		t.Fatal("empty span id should be allowed")
	}
}

func TestBatchStateTransitions(t *testing.T) {
	if !BatchReceiving.CanTransitionTo(BatchStitching) {
		t.Fatal("receiving -> stitching should be allowed")
	}
	if BatchReceiving.CanTransitionTo(BatchSealed) {
		t.Fatal("receiving -> sealed should be disallowed")
	}
	if BatchSealed.CanTransitionTo(BatchConfirmed) {
		t.Fatal("sealed -> confirmed should be disallowed")
	}
}

func TestHashContentDeterministic(t *testing.T) {
	a := HashContent("svc", "op", "t", "s", "p", "c", 1, 2)
	b := HashContent("svc", "op", "t", "s", "p", "c", 1, 2)
	if a != b {
		t.Fatal("same input should produce same hash")
	}
	c := HashContent("svc", "op", "t", "s", "p", "c", 1, 3)
	if a == c {
		t.Fatal("different skew should produce different hash")
	}
}
