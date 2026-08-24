package diagnosis

import "testing"

func TestFindCycles(t *testing.T) {
	// a -> b -> c -> a 形成一个环。
	adj := map[string][]string{
		"a": {"b"},
		"b": {"c"},
		"c": {"a"},
	}
	cycles := findCycles(adj)
	if len(cycles) == 0 {
		t.Fatal("expected at least one cycle")
	}
	// 验证环闭合。
	found := false
	for _, cyc := range cycles {
		if cyc[0] == cyc[len(cyc)-1] {
			found = true
		}
	}
	if !found {
		t.Fatal("cycle should be closed (start == end)")
	}
}

func TestFindCyclesNoLoop(t *testing.T) {
	adj := map[string][]string{
		"a": {"b"},
		"b": {"c"},
	}
	if cycles := findCycles(adj); len(cycles) != 0 {
		t.Fatalf("expected no cycles, got %d", len(cycles))
	}
}
