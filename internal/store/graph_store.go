package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"task229-causaltrace/internal/model"
)

// ClockStore 时钟偏差记录的持久化。
type ClockStore struct{ s *Store }

// NewClockStore 构造时钟存储。
func (s *Store) NewClockStore() *ClockStore { return &ClockStore{s: s} }

// Upsert 写入或更新某批次某服务的时钟偏差；declared 表示是否由上报方主动声明。
func (cs *ClockStore) Upsert(skew *model.ClockSkew) error {
	if skew.ID == "" {
		skew.ID = fmt.Sprintf("%s:%s", skew.BatchID, skew.Service)
	}
	if skew.ComputedAt.IsZero() {
		skew.ComputedAt = time.Now()
	}
	_, err := cs.s.db.Exec(
		`INSERT INTO clock_skews(id,batch_id,service,skew_ns,declared,computed_at)
		 VALUES(?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET skew_ns=excluded.skew_ns,declared=excluded.declared,computed_at=excluded.computed_at`,
		skew.ID, skew.BatchID, skew.Service, skew.SkewNS, boolToInt(skew.Declared), skew.ComputedAt.UnixNano())
	if err != nil {
		return fmt.Errorf("upsert clock skew: %w", err)
	}
	return nil
}

// Get 读取某批次某服务的时钟偏差。
func (cs *ClockStore) Get(batchID, service string) (*model.ClockSkew, error) {
	row := cs.s.db.QueryRow(
		`SELECT id,batch_id,service,skew_ns,declared,computed_at FROM clock_skews WHERE batch_id=? AND service=?`,
		batchID, service)
	sk := &model.ClockSkew{}
	var declared int
	var computedAt int64
	if err := row.Scan(&sk.ID, &sk.BatchID, &sk.Service, &sk.SkewNS, &declared, &computedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("scan clock skew: %w", err)
	}
	sk.ComputedAt = time.Unix(0, computedAt)
	sk.Declared = declared != 0
	return sk, nil
}

// ListByBatch 列出某批次全部时钟偏差记录。
func (cs *ClockStore) ListByBatch(batchID string) ([]*model.ClockSkew, error) {
	rows, err := cs.s.db.Query(
		`SELECT id,batch_id,service,skew_ns,declared,computed_at FROM clock_skews WHERE batch_id=?`, batchID)
	if err != nil {
		return nil, fmt.Errorf("list clock skews: %w", err)
	}
	defer rows.Close()
	var out []*model.ClockSkew
	for rows.Next() {
		sk := &model.ClockSkew{}
		var declared int
		if err := rows.Scan(&sk.ID, &sk.BatchID, &sk.Service, &sk.SkewNS, &declared, &sk.ComputedAt); err != nil {
			return nil, fmt.Errorf("scan clock skew row: %w", err)
		}
		sk.Declared = declared != 0
		out = append(out, sk)
	}
	return out, nil
}

// NodeStore 跨度节点的持久化。
type NodeStore struct{ s *Store }

// NewNodeStore 构造节点存储。
func (s *Store) NewNodeStore() *NodeStore { return &NodeStore{s: s} }

// Create 写入跨度节点。
func (ns *NodeStore) Create(n *model.SpanNode) error {
	if n.CreatedAt.IsZero() {
		n.CreatedAt = time.Now()
	}
	_, err := ns.s.db.Exec(
		`INSERT INTO span_nodes(id,batch_id,trace_id,span_id,service,operation,corrected_ts,is_retry,created_at)
		 VALUES(?,?,?,?,?,?,?,?,?)`,
		n.ID, n.BatchID, n.TraceID, n.SpanID, n.Service, n.Operation, n.CorrectedTS,
		boolToInt(n.IsRetry), n.CreatedAt.UnixNano())
	if err != nil {
		return fmt.Errorf("insert node: %w", err)
	}
	return nil
}

// ListByBatch 列出某批次全部节点。
func (ns *NodeStore) ListByBatch(batchID string) ([]*model.SpanNode, error) {
	rows, err := ns.s.db.Query(
		`SELECT id,batch_id,trace_id,span_id,service,operation,corrected_ts,is_retry,created_at
		 FROM span_nodes WHERE batch_id=? ORDER BY corrected_ts ASC`, batchID)
	if err != nil {
		return nil, fmt.Errorf("list nodes: %w", err)
	}
	defer rows.Close()
	var out []*model.SpanNode
	for rows.Next() {
		n := &model.SpanNode{}
		var isRetry int
		var createdAt int64
		if err := rows.Scan(&n.ID, &n.BatchID, &n.TraceID, &n.SpanID, &n.Service, &n.Operation,
			&n.CorrectedTS, &isRetry, &createdAt); err != nil {
			return nil, fmt.Errorf("scan node: %w", err)
		}
		n.IsRetry = isRetry != 0
		n.CreatedAt = time.Unix(0, createdAt)
		out = append(out, n)
	}
	return out, nil
}

// GetBySpan 按 batch+spanID 读取节点。
func (ns *NodeStore) GetBySpan(batchID, spanID string) (*model.SpanNode, error) {
	row := ns.s.db.QueryRow(
		`SELECT id,batch_id,trace_id,span_id,service,operation,corrected_ts,is_retry,created_at
		 FROM span_nodes WHERE batch_id=? AND span_id=?`, batchID, spanID)
	n := &model.SpanNode{}
	var isRetry int
	var createdAt int64
	if err := row.Scan(&n.ID, &n.BatchID, &n.TraceID, &n.SpanID, &n.Service, &n.Operation,
		&n.CorrectedTS, &isRetry, &createdAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("scan node: %w", err)
	}
	n.IsRetry = isRetry != 0
	n.CreatedAt = time.Unix(0, createdAt)
	return n, nil
}

// DeleteByBatch 删除一次拼接尝试产生的全部节点，供失败后重试时重建图。
func (ns *NodeStore) DeleteByBatch(batchID string) error {
	if _, err := ns.s.db.Exec(`DELETE FROM span_nodes WHERE batch_id=?`, batchID); err != nil {
		return fmt.Errorf("delete nodes by batch: %w", err)
	}
	return nil
}

// EdgeStore 因果边的持久化。
type EdgeStore struct{ s *Store }

// NewEdgeStore 构造边存储。
func (s *Store) NewEdgeStore() *EdgeStore { return &EdgeStore{s: s} }

// Create 写入因果边。
func (es *EdgeStore) Create(e *model.CausalEdge) error {
	if e.State == "" {
		e.State = model.EdgeCandidate
	}
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Now()
	}
	_, err := es.s.db.Exec(
		`INSERT INTO causal_edges(id,batch_id,from_node,to_node,edge_type,message_key,state,reason,created_at)
		 VALUES(?,?,?,?,?,?,?,?,?)`,
		e.ID, e.BatchID, e.FromNode, e.ToNode, e.EdgeType, nullStr(e.MessageKey), string(e.State),
		nullStr(e.Reason), e.CreatedAt.UnixNano())
	if err != nil {
		return fmt.Errorf("insert edge: %w", err)
	}
	return nil
}

// ListByBatch 列出某批次全部因果边。
func (es *EdgeStore) ListByBatch(batchID string) ([]*model.CausalEdge, error) {
	rows, err := es.s.db.Query(
		`SELECT id,batch_id,from_node,to_node,edge_type,message_key,state,reason,created_at
		 FROM causal_edges WHERE batch_id=?`, batchID)
	if err != nil {
		return nil, fmt.Errorf("list edges: %w", err)
	}
	defer rows.Close()
	var out []*model.CausalEdge
	for rows.Next() {
		e := &model.CausalEdge{}
		var msgKey, reason sql.NullString
		var pState string
		var createdAt int64
		if err := rows.Scan(&e.ID, &e.BatchID, &e.FromNode, &e.ToNode, &e.EdgeType, &msgKey, &pState, &reason, &createdAt); err != nil {
			return nil, fmt.Errorf("scan edge: %w", err)
		}
		e.MessageKey = msgKey.String
		e.Reason = reason.String
		e.State = model.EdgeState(pState)
		e.CreatedAt = time.Unix(0, createdAt)
		out = append(out, e)
	}
	return out, nil
}

// Get 按 ID 读取因果边。
func (es *EdgeStore) Get(id string) (*model.CausalEdge, error) {
	row := es.s.db.QueryRow(
		`SELECT id,batch_id,from_node,to_node,edge_type,message_key,state,reason,created_at
		 FROM causal_edges WHERE id=?`, id)
	e := &model.CausalEdge{}
	var msgKey, reason sql.NullString
	var pState string
	var createdAt int64
	if err := row.Scan(&e.ID, &e.BatchID, &e.FromNode, &e.ToNode, &e.EdgeType, &msgKey, &pState, &reason, &createdAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrEdgeNotFound
		}
		return nil, fmt.Errorf("scan edge: %w", err)
	}
	e.MessageKey = msgKey.String
	e.Reason = reason.String
	e.State = model.EdgeState(pState)
	e.CreatedAt = time.Unix(0, createdAt)
	return e, nil
}

// UpdateState 更新因果边状态（确认/冲突/缺失）。
// 终态 confirmed/conflict 不可改写，避免后到操作污染已发布诊断；
// 重复确认返回 ErrDuplicateConfirm，其余非法流转返回 ErrIllegalStateTransition。
func (es *EdgeStore) UpdateState(id string, next model.EdgeState, reason string) error {
	cur, err := es.Get(id)
	if err != nil {
		return err
	}
	if !cur.State.CanTransitionTo(next) {
		if cur.State == model.EdgeConfirmed && next == model.EdgeConfirmed {
			return model.ErrDuplicateConfirm
		}
		return fmt.Errorf("%w: %s -> %s", model.ErrIllegalStateTransition, cur.State, next)
	}
	_, err = es.s.db.Exec(
		`UPDATE causal_edges SET state=?,reason=? WHERE id=?`, string(next), nullStr(reason), id)
	if err != nil {
		return fmt.Errorf("update edge state: %w", err)
	}
	return nil
}

// DeleteByBatch 删除一次拼接尝试产生的全部边，供失败后重试时重建图。
func (es *EdgeStore) DeleteByBatch(batchID string) error {
	if _, err := es.s.db.Exec(`DELETE FROM causal_edges WHERE batch_id=?`, batchID); err != nil {
		return fmt.Errorf("delete edges by batch: %w", err)
	}
	return nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
