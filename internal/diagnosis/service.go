// Package diagnosis 诊断模块：识别重试环、分类缺失边、生成诊断结论。
package diagnosis

import (
	"fmt"
	"sort"
	"time"

	"task229-causaltrace/internal/model"
	"task229-causaltrace/internal/store"
)

// Service 诊断服务。
type Service struct {
	edge *store.EdgeStore
	node *store.NodeStore
}

// NewService 构造诊断服务。
func NewService(s *store.Store) *Service {
	return &Service{edge: s.NewEdgeStore(), node: s.NewNodeStore()}
}

// Analyze 对指定批次执行完整诊断：重试环 + 缺失边分类 + 重复消息统计。
// 返回结构化结果，供快照模块冻结。
func (svc *Service) Analyze(batchID string) (*model.DiagnosisResult, error) {
	edges, err := svc.edge.ListByBatch(batchID)
	if err != nil {
		return nil, err
	}
	nodes, err := svc.node.ListByBatch(batchID)
	if err != nil {
		return nil, err
	}
	nodeByID := map[string]*model.SpanNode{}
	for _, n := range nodes {
		nodeByID[n.ID] = n
	}

	result := &model.DiagnosisResult{BatchID: batchID}

	// 1. 重试环检测：在 retry 类型边上做 DFS 找环。
	adj := map[string][]string{}
	for _, e := range edges {
		if e.EdgeType == "retry" {
			adj[e.FromNode] = append(adj[e.FromNode], e.ToNode)
		}
	}
	result.RetryLoops = findCycles(adj)

	// 2. 缺失边分类：state=missing 的边，区分采样丢失与业务未发送。
	for _, e := range edges {
		if e.State != model.EdgeMissing {
			continue
		}
		// 若父与子节点均存在但无其它边连接，则倾向采样丢失；否则业务未发送。
		parentExists := nodeByID[e.FromNode] != nil || isSpanID(nodeByID, e.FromNode)
		childExists := nodeByID[e.ToNode] != nil
		kind := "business_unsent"
		note := "no observed log fragment for either endpoint"
		if parentExists && childExists {
			kind = "sampled_loss"
			note = "both endpoints observed but link dropped, likely sampling loss"
		} else if childExists {
			kind = "sampled_loss"
			note = "child observed but parent span absent, likely sampling loss"
		}
		result.MissingEdges = append(result.MissingEdges, model.MissingEdge{
			ParentSpanID: e.FromNode,
			ChildSpanID:  e.ToNode,
			Kind:         kind,
			Note:         note,
		})
	}
	sort.Slice(result.MissingEdges, func(i, j int) bool {
		return result.MissingEdges[i].ParentSpanID < result.MissingEdges[j].ParentSpanID
	})

	// 3. 重复消息：state=confirmed 且 reason 含 duplicate delivery 的边。
	for _, e := range edges {
		if e.State == model.EdgeConfirmed && e.Reason == "duplicate delivery of same message key" {
			result.DuplicateMsgs = append(result.DuplicateMsgs, e.MessageKey)
		}
		if e.State == model.EdgeConflict {
			result.ConflictEdges = append(result.ConflictEdges, e.ID)
		}
	}
	return result, nil
}

// findCycles 在邻接表上用 DFS 找出所有简单环（重试环）。
func findCycles(adj map[string][]string) [][]string {
	var cycles [][]string
	seen := map[string]bool{}
	visited := map[string]bool{}
	var path []string

	var dfs func(u string)
	dfs = func(u string) {
		path = append(path, u)
		visited[u] = true
		for _, v := range adj[u] {
			if idx := indexOf(path, v); idx >= 0 {
				// 找到环：从首次出现到末尾，再补上回边 v，保证闭合。
				cycle := append(append([]string{}, path[idx:]...), v)
				key, normalized := normalizeCycle(cycle)
				if len(cycle) >= 2 && !seen[key] {
					seen[key] = true
					cycles = append(cycles, normalized)
				}
			} else if !visited[v] {
				dfs(v)
			}
		}
		path = path[:len(path)-1]
		visited[u] = false
	}
	for start := range adj {
		if !visited[start] {
			dfs(start)
		}
	}
	return cycles
}

func normalizeCycle(cycle []string) (string, []string) {
	if len(cycle) <= 1 {
		return fmt.Sprint(cycle), cycle
	}
	core := append([]string{}, cycle[:len(cycle)-1]...)
	best := append([]string{}, core...)
	for i := 1; i < len(core); i++ {
		rotated := append(append([]string{}, core[i:]...), core[:i]...)
		if fmt.Sprint(rotated) < fmt.Sprint(best) {
			best = rotated
		}
	}
	normalized := append(best, best[0])
	return fmt.Sprint(best), normalized
}

func indexOf(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return -1
}

// isSpanID 判断 from 是否直接是某个节点的 spanID（容错：边存的是 node ID，但缺失边可能存 spanID）。
func isSpanID(m map[string]*model.SpanNode, key string) bool {
	for _, n := range m {
		if n.SpanID == key {
			return true
		}
	}
	return false
}

// BuildConclusion 根据诊断结果生成人类可读结论文本。
func BuildConclusion(r *model.DiagnosisResult) string {
	if len(r.RetryLoops) == 0 && len(r.MissingEdges) == 0 && len(r.DuplicateMsgs) == 0 {
		return "causal graph is consistent: no retry loops, missing edges or duplicate deliveries detected"
	}
	msg := fmt.Sprintf("detected %d retry loop(s), %d missing edge(s), %d duplicate message(s)",
		len(r.RetryLoops), len(r.MissingEdges), len(r.DuplicateMsgs))
	ts := time.Now().Format(time.RFC3339)
	return fmt.Sprintf("[%s] %s", ts, msg)
}
