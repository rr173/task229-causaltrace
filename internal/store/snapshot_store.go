package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"task229-causaltrace/internal/model"
)

// SnapshotStore 诊断快照的持久化。
type SnapshotStore struct{ s *Store }

// NewSnapshotStore 构造快照存储。
func (s *Store) NewSnapshotStore() *SnapshotStore { return &SnapshotStore{s: s} }

// Create 写入诊断快照（默认 draft 状态）。
func (ss *SnapshotStore) Create(snap *model.DiagnosisSnapshot) error {
	if snap.State == "" {
		snap.State = model.SnapshotDraft
	}
	if snap.CreatedAt.IsZero() {
		snap.CreatedAt = time.Now()
	}
	_, err := ss.s.db.Exec(
		`INSERT INTO diagnosis_snapshots(id,batch_id,state,retry_loops,missing_edges,duplicate_msgs,conclusion,created_at,published_at)
		 VALUES(?,?,?,?,?,?,?,?,?)`,
		snap.ID, snap.BatchID, string(snap.State), snap.RetryLoops, snap.MissingEdges,
		snap.DuplicateMsgs, snap.Conclusion, snap.CreatedAt.UnixNano(), nilOrNS(snap.PublishedAt))
	if err != nil {
		return fmt.Errorf("insert snapshot: %w", err)
	}
	return nil
}

// Get 按 ID 读取快照。
func (ss *SnapshotStore) Get(id string) (*model.DiagnosisSnapshot, error) {
	row := ss.s.db.QueryRow(
		`SELECT id,batch_id,state,retry_loops,missing_edges,duplicate_msgs,conclusion,created_at,published_at
		 FROM diagnosis_snapshots WHERE id=?`, id)
	snap := &model.DiagnosisSnapshot{}
	var pState string
	var pub *int64
	var createdAt int64
	if err := row.Scan(&snap.ID, &snap.BatchID, &pState, &snap.RetryLoops, &snap.MissingEdges,
		&snap.DuplicateMsgs, &snap.Conclusion, &createdAt, &pub); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrSnapshotNotFound
		}
		return nil, fmt.Errorf("scan snapshot: %w", err)
	}
	snap.State = model.SnapshotState(pState)
	snap.CreatedAt = time.Unix(0, createdAt)
	snap.PublishedAt = nsOrNil(pub)
	return snap, nil
}

// ListByBatch 列出某批次全部快照（按创建时间倒序）。
func (ss *SnapshotStore) ListByBatch(batchID string) ([]*model.DiagnosisSnapshot, error) {
	if batchID == "" {
		return nil, nil
	}
	rows, err := ss.s.db.Query(
		`SELECT id,batch_id,state,retry_loops,missing_edges,duplicate_msgs,conclusion,created_at,published_at
		 FROM diagnosis_snapshots WHERE batch_id=? ORDER BY created_at DESC`, batchID)
	if err != nil {
		return nil, fmt.Errorf("list snapshots: %w", err)
	}
	defer rows.Close()
	var out []*model.DiagnosisSnapshot
	for rows.Next() {
		snap := &model.DiagnosisSnapshot{}
		var pState string
		var pub *int64
		var createdAt int64
		if err := rows.Scan(&snap.ID, &snap.BatchID, &pState, &snap.RetryLoops, &snap.MissingEdges,
			&snap.DuplicateMsgs, &snap.Conclusion, &createdAt, &pub); err != nil {
			return nil, fmt.Errorf("scan snapshot row: %w", err)
		}
		snap.State = model.SnapshotState(pState)
		snap.CreatedAt = time.Unix(0, createdAt)
		snap.PublishedAt = nsOrNil(pub)
		out = append(out, snap)
	}
	return out, nil
}

// HasPublished 判断批次是否已有已发布快照。
func (ss *SnapshotStore) HasPublished(batchID string) bool {
	var n int
	if err := ss.s.db.QueryRow(`SELECT COUNT(1) FROM diagnosis_snapshots WHERE batch_id=? AND state=?`, batchID, string(model.SnapshotPublished)).Scan(&n); err != nil {
		return false
	}
	return n > 0
}

// Publish 将快照发布，并原子地将同批次其它已发布快照置为 superseded（封存不可改写保证）。
func (ss *SnapshotStore) Publish(id string) error {
	snap, err := ss.Get(id)
	if err != nil {
		return err
	}
	if snap.State != model.SnapshotDraft {
		return fmt.Errorf("%w: snapshot %s is already %s", model.ErrIllegalStateTransition, id, snap.State)
	}
	now := time.Now()
	tx, err := ss.s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(
		`UPDATE diagnosis_snapshots SET state=?,published_at=? WHERE id=?`,
		string(model.SnapshotPublished), now.UnixNano(), id); err != nil {
		return fmt.Errorf("publish snapshot: %w", err)
	}
	if _, err := tx.Exec(
		`UPDATE diagnosis_snapshots SET state=? WHERE batch_id=? AND id<>? AND state=?`,
		string(model.SnapshotSuperseded), snap.BatchID, id, string(model.SnapshotPublished)); err != nil {
		return fmt.Errorf("supersede old snapshots: %w", err)
	}
	return tx.Commit()
}
