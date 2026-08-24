package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"task229-causaltrace/internal/model"
)

// BatchStore 追踪批次的持久化操作。
type BatchStore struct{ s *Store }

// NewBatchStore 构造批次存储。
func (s *Store) NewBatchStore() *BatchStore { return &BatchStore{s: s} }

// Create 写入新追踪批次（receiving 状态）。
func (bs *BatchStore) Create(b *model.TraceBatch) error {
	if b.State == "" {
		b.State = model.BatchReceiving
	}
	if b.CreatedAt.IsZero() {
		b.CreatedAt = time.Now()
	}
	b.UpdatedAt = b.CreatedAt
	_, err := bs.s.db.Exec(
		`INSERT OR REPLACE INTO trace_batches(id,name,state,created_at,updated_at,confirmed_at,sealed_at)
		 VALUES(?,?,?,?,?,?,?)`,
		b.ID, b.Name, string(b.State), b.CreatedAt.UnixNano(), b.UpdatedAt.UnixNano(),
		nilOrNS(b.ConfirmedAt), nilOrNS(b.SealedAt))
	if err != nil {
		return fmt.Errorf("insert batch: %w", err)
	}
	return nil
}

// Get 按 ID 读取批次。
func (bs *BatchStore) Get(id string) (*model.TraceBatch, error) {
	row := bs.s.db.QueryRow(
		`SELECT id,name,state,created_at,updated_at,confirmed_at,sealed_at FROM trace_batches WHERE id=?`, id)
	b := &model.TraceBatch{}
	var cA, sA *int64
	var createdAt, updatedAt int64
	if err := row.Scan(&b.ID, &b.Name, &b.State, &createdAt, &updatedAt, &cA, &sA); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrBatchNotFound
		}
		return nil, fmt.Errorf("scan batch: %w", err)
	}
	b.CreatedAt = time.Unix(0, createdAt)
	b.UpdatedAt = time.Unix(0, updatedAt)
	b.ConfirmedAt = nsOrNil(cA)
	b.SealedAt = nsOrNil(sA)
	return b, nil
}

// UpdateState 原子更新批次状态，校验合法流转。
func (bs *BatchStore) UpdateState(id string, next model.BatchState) error {
	cur, err := bs.Get(id)
	if err != nil {
		return err
	}
	if !cur.State.CanTransitionTo(next) {
		return fmt.Errorf("%w: %s -> %s", model.ErrIllegalStateTransition, cur.State, next)
	}
	var (
		confirmedAt, sealedAt *time.Time
		cA, sA                *int64
	)
	switch next {
	case model.BatchConfirmed:
		t := time.Now()
		confirmedAt = &t
	case model.BatchSealed:
		t := time.Now()
		sealedAt = &t
	}
	if confirmedAt != nil {
		cA = &[]int64{confirmedAt.UnixNano()}[0]
	}
	if sealedAt != nil {
		sA = &[]int64{sealedAt.UnixNano()}[0]
	}
	_, err = bs.s.db.Exec(
		`UPDATE trace_batches SET state=?,updated_at=?,confirmed_at=COALESCE(?,confirmed_at),sealed_at=COALESCE(?,sealed_at) WHERE id=?`,
		string(next), time.Now().UnixNano(), cA, sA, id)
	if err != nil {
		return fmt.Errorf("update batch state: %w", err)
	}
	return nil
}

// List 返回全部批次（按创建时间倒序）。
func (bs *BatchStore) List() ([]*model.TraceBatch, error) {
	rows, err := bs.s.db.Query(
		`SELECT id,name,state,created_at,updated_at,confirmed_at,sealed_at FROM trace_batches ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("list batches: %w", err)
	}
	defer rows.Close()
	var out []*model.TraceBatch
	for rows.Next() {
		b := &model.TraceBatch{}
		var cA, sA *int64
		var createdAt, updatedAt int64
		if err := rows.Scan(&b.ID, &b.Name, &b.State, &createdAt, &updatedAt, &cA, &sA); err != nil {
			return nil, fmt.Errorf("scan batch row: %w", err)
		}
		b.CreatedAt = time.Unix(0, createdAt)
		b.UpdatedAt = time.Unix(0, updatedAt)
		b.ConfirmedAt = nsOrNil(cA)
		b.SealedAt = nsOrNil(sA)
		out = append(out, b)
	}
	return out, nil
}

// --- 工具函数 ---

func nilOrNS(t *time.Time) interface{} {
	if t == nil {
		return nil
	}
	return t.UnixNano()
}

func nsOrNil(ns *int64) *time.Time {
	if ns == nil {
		return nil
	}
	t := time.Unix(0, *ns)
	return &t
}

// MarshalMeta 将任意结构体序列化为 JSON 字符串（供 conclusion 等字段扩展）。
func MarshalMeta(v interface{}) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
