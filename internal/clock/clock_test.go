package clock

import (
	"testing"

	"task229-causaltrace/internal/store"
)

func newStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestDeclareAndCorrect(t *testing.T) {
	svc := NewService(newStore(t))
	const batch = "b1"
	if err := svc.Declare(batch, "serviceA", 50_000_000); err != nil {
		t.Fatalf("declare: %v", err)
	}
	// 跨服务请求应成功（已声明）。
	cts, err := svc.Correct(batch, "serviceA", 1_000_000_000, true)
	if err != nil {
		t.Fatalf("correct declared: %v", err)
	}
	if cts != 950_000_000 {
		t.Fatalf("expected 950000000, got %d", cts)
	}
}

func TestCorrectUndeclaredCrossService(t *testing.T) {
	svc := NewService(newStore(t))
	const batch = "b1"
	// serviceB 未声明偏差，跨服务请求应被拒。
	if _, err := svc.Correct(batch, "serviceB", 1_000_000_000, true); err == nil {
		t.Fatal("undeclared cross-service skew should be rejected")
	}
}

func TestEstimate(t *testing.T) {
	svc := NewService(newStore(t))
	const batch = "b1"
	if err := svc.Estimate(batch, map[string]int64{
		"gateway":   1000,
		"serviceA":  1050,
		"serviceB":  980,
	}); err != nil {
		t.Fatalf("estimate: %v", err)
	}
	// 基准是 serviceB=980（最早），gateway=1000 相对基准偏移 20。
	sk, err := svc.cs.Get(batch, "gateway")
	if err != nil || sk == nil {
		t.Fatalf("get gateway skew: %v", err)
	}
	if sk.SkewNS != 20 {
		t.Fatalf("gateway should be 20 relative to baseline, got %d", sk.SkewNS)
	}
}
