// Package graph 图模块：将去重后的日志片段拼接为跨服务因果图（节点 + 边）。
package graph

import (
	"fmt"
	"time"

	"task229-causaltrace/internal/model"
	"task229-causaltrace/internal/store"
)

// Service 因果图拼接服务。
type Service struct {
	node *store.NodeStore
	edge *store.EdgeStore
	frag *store.FragmentStore
}

// NewService 构造图服务。
func NewService(s *store.Store) *Service {
	return &Service{node: s.NewNodeStore(), edge: s.NewEdgeStore(), frag: s.NewFragmentStore()}
}

// ResetBatch 清理上一次拼接尝试留下的派生节点和边，供失败后重试时从当前批次输入重新构建一致的因果图。
// 节点先于边删除：边引用节点，但此处均为按 batch_id 物理删除，顺序不影响正确性；
// 先删边再删节点可避免边短暂指向已被删除的节点（重试中间态对外不可见，仍保持一致性）。
func (svc *Service) ResetBatch(batchID string) error {
	if err := svc.edge.DeleteByBatch(batchID); err != nil {
		return err
	}
	if err := svc.node.DeleteByBatch(batchID); err != nil {
		return err
	}
	return nil
}

// BuildNodes 将某批次的有效片段构建为跨度节点，并按时钟校正后的时间戳排序。
// 重复片段（duplicate）不进入图中，保证幂等。
func (svc *Service) BuildNodes(batchID string, correct func(service string, rawTS int64, cross bool) (int64, error)) error {
	frags, err := svc.frag.ListByBatch(batchID)
	if err != nil {
		return err
	}
	for _, f := range frags {
		if f.State == model.FragmentDuplicate || f.State == model.FragmentOrphan {
			continue
		}
		cross := f.ParentSpanID != ""
		cts, err := correct(f.Service, f.RawTimestamp, cross)
		if err != nil {
			return err
		}
		node := &model.SpanNode{
			ID:          fmt.Sprintf("node_%s", f.SpanID),
			BatchID:     batchID,
			TraceID:     f.TraceID,
			SpanID:      f.SpanID,
			Service:     f.Service,
			Operation:   f.Operation,
			CorrectedTS: cts,
			IsRetry:     f.RetryOf != "",
			CreatedAt:   time.Now(),
		}
		if err := svc.node.Create(node); err != nil {
			return err
		}
	}
	return nil
}

// Stitch 基于片段的父子关系与 message_key 构建因果边。
// - 父子跨度（parent_span_id 非空）→ child 类型边。
// - 同 message_key 的跨服务片段 → message 类型边（可能为重复投递）。
// - retry_of 非空 → retry 类型边（连接重试源头）。
func (svc *Service) Stitch(batchID string) error {
	frags, err := svc.frag.ListByBatch(batchID)
	if err != nil {
		return err
	}
	// 以 span_id 为索引建立节点映射。
	nodes, err := svc.node.ListByBatch(batchID)
	if err != nil {
		return err
	}
	nodeBySpan := map[string]*model.SpanNode{}
	for _, n := range nodes {
		nodeBySpan[n.SpanID] = n
	}
	// 父子边。
	for _, f := range frags {
		if f.ParentSpanID == "" {
			continue
		}
		from, ok := nodeBySpan[f.ParentSpanID]
		to, ok2 := nodeBySpan[f.SpanID]
		if !ok || !ok2 {
			// 父或子节点缺失，标记为缺失边，稍后由 diagnosis 判定原因。
			if err := svc.edge.Create(&model.CausalEdge{
				ID:        fmt.Sprintf("edge_child_%s_%s", f.ParentSpanID, f.SpanID),
				BatchID:   batchID,
				FromNode:  f.ParentSpanID,
				ToNode:    f.SpanID,
				EdgeType:  "child",
				State:     model.EdgeMissing,
				Reason:    "parent or child node absent",
				CreatedAt: time.Now(),
			}); err != nil {
				return err
			}
			continue
		}
		if err := svc.edge.Create(&model.CausalEdge{
			ID:        fmt.Sprintf("edge_child_%s_%s", f.ParentSpanID, f.SpanID),
			BatchID:   batchID,
			FromNode:  from.ID,
			ToNode:    to.ID,
			EdgeType:  "child",
			State:     model.EdgeCandidate,
			CreatedAt: time.Now(),
		}); err != nil {
			return err
		}
	}
	// message_key 消息传递边（含重复投递检测）。
	byKey := map[string][]string{}
	for _, f := range frags {
		if f.MessageKey == "" {
			continue
		}
		if n, ok := nodeBySpan[f.SpanID]; ok {
			byKey[f.MessageKey] = append(byKey[f.MessageKey], n.ID)
		}
	}
	for key, ids := range byKey {
		for i := 1; i < len(ids); i++ {
			et := "message"
			state := model.EdgeCandidate
			reason := ""
			if i > 1 {
				// 同一 message_key 出现第 3 次以上 → 重复投递嫌疑。
				et = "retry"
				state = model.EdgeConfirmed
				reason = "duplicate delivery of same message key"
			}
			if err := svc.edge.Create(&model.CausalEdge{
				ID:         fmt.Sprintf("edge_msg_%s_%d", key, i),
				BatchID:    batchID,
				FromNode:   ids[i-1],
				ToNode:     ids[i],
				EdgeType:   et,
				MessageKey: key,
				State:      state,
				Reason:     reason,
				CreatedAt:  time.Now(),
			}); err != nil {
				return err
			}
		}
	}
	// retry_of 重试边。
	for _, f := range frags {
		if f.RetryOf == "" {
			continue
		}
		from, ok := nodeBySpan[f.RetryOf]
		to, ok2 := nodeBySpan[f.SpanID]
		if !ok || !ok2 {
			continue
		}
		if err := svc.edge.Create(&model.CausalEdge{
			ID:        fmt.Sprintf("edge_retry_%s_%s", f.RetryOf, f.SpanID),
			BatchID:   batchID,
			FromNode:  from.ID,
			ToNode:    to.ID,
			EdgeType:  "retry",
			State:     model.EdgeCandidate,
			CreatedAt: time.Now(),
		}); err != nil {
			return err
		}
	}
	return nil
}
