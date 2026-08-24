package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"task229-causaltrace/internal/model"
)

// FragmentStore 日志片段的持久化操作，含幂等去重（按 content_hash）。
type FragmentStore struct{ s *Store }

// NewFragmentStore 构造片段存储。
func (s *Store) NewFragmentStore() *FragmentStore { return &FragmentStore{s: s} }

// ExistsByHash 判断某批次内是否已存在相同内容哈希的片段。
func (fs *FragmentStore) ExistsByHash(batchID, hash string) (bool, error) {
	var n int
	err := fs.s.db.QueryRow(
		`SELECT COUNT(1) FROM log_fragments WHERE batch_id=? AND content_hash=?`, batchID, hash).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("count fragment by hash: %w", err)
	}
	return n > 0, nil
}

// Create 写入片段；若同批次已存在相同 content_hash，则标记重复并返回 ErrDuplicate（幂等）。
func (fs *FragmentStore) Create(f *model.LogFragment) (bool, error) {
	if f.State == "" {
		f.State = model.FragmentPending
	}
	if f.IngestedAt.IsZero() {
		f.IngestedAt = time.Now()
	}
	dup, err := fs.ExistsByHash(f.BatchID, f.ContentHash)
	if err != nil {
		return false, err
	}
	if dup {
		// 幂等：不插入新行，将已存在行标记为重复（若尚未标记）。
		f.State = model.FragmentDuplicate
		if _, err := fs.s.db.Exec(
			`UPDATE log_fragments SET state=? WHERE batch_id=? AND content_hash=? AND state<>?`,
			string(model.FragmentDuplicate), f.BatchID, f.ContentHash, string(model.FragmentDuplicate)); err != nil {
			return false, fmt.Errorf("mark duplicate: %w", err)
		}
		return true, nil
	}
	_, err = fs.s.db.Exec(
		`INSERT INTO log_fragments(id,batch_id,trace_id,span_id,parent_span_id,service,operation,
			content_hash,message_key,retry_of,raw_timestamp,clock_skew_ns,state,ingested_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		f.ID, f.BatchID, f.TraceID, f.SpanID, nullStr(f.ParentSpanID), f.Service, f.Operation,
		f.ContentHash, nullStr(f.MessageKey), nullStr(f.RetryOf), f.RawTimestamp, f.ClockSkewNS,
		string(f.State), f.IngestedAt.UnixNano())
	if err != nil {
		return false, fmt.Errorf("insert fragment: %w", err)
	}
	return false, nil
}

// ListByBatch 列出某批次全部片段（按时间戳排序）。
func (fs *FragmentStore) ListByBatch(batchID string) ([]*model.LogFragment, error) {
	rows, err := fs.s.db.Query(
		`SELECT id,batch_id,trace_id,span_id,parent_span_id,service,operation,content_hash,
			message_key,retry_of,raw_timestamp,clock_skew_ns,state,ingested_at
		 FROM log_fragments WHERE batch_id=? ORDER BY raw_timestamp ASC`, batchID)
	if err != nil {
		return nil, fmt.Errorf("list fragments: %w", err)
	}
	defer rows.Close()
	var out []*model.LogFragment
	for rows.Next() {
		f := &model.LogFragment{}
		var parent, msgKey, retryOf sql.NullString
		var pState string
		var ing int64
		if err := rows.Scan(&f.ID, &f.BatchID, &f.TraceID, &f.SpanID, &parent, &f.Service, &f.Operation,
			&f.ContentHash, &msgKey, &retryOf, &f.RawTimestamp, &f.ClockSkewNS, &pState, &ing); err != nil {
			return nil, fmt.Errorf("scan fragment: %w", err)
		}
		f.ParentSpanID = parent.String
		f.MessageKey = msgKey.String
		f.RetryOf = retryOf.String
		f.State = model.FragmentState(pState)
		f.IngestedAt = time.Unix(0, ing)
		out = append(out, f)
	}
	return out, nil
}

// CountByBatch 统计某批次片段数（按状态分组由调用方自行处理）。
func (fs *FragmentStore) CountByBatch(batchID string) (int, error) {
	var n int
	if err := fs.s.db.QueryRow(`SELECT COUNT(1) FROM log_fragments WHERE batch_id=?`, batchID).Scan(&n); err != nil {
		return 0, fmt.Errorf("count fragments: %w", err)
	}
	return n, nil
}

// Get 按 ID 读取片段。
func (fs *FragmentStore) Get(id string) (*model.LogFragment, error) {
	row := fs.s.db.QueryRow(
		`SELECT id,batch_id,trace_id,span_id,parent_span_id,service,operation,content_hash,
			message_key,retry_of,raw_timestamp,clock_skew_ns,state,ingested_at
		 FROM log_fragments WHERE id=?`, id)
	f := &model.LogFragment{}
	var parent, msgKey, retryOf sql.NullString
	var pState string
	var ing int64
	if err := row.Scan(&f.ID, &f.BatchID, &f.TraceID, &f.SpanID, &parent, &f.Service, &f.Operation,
		&f.ContentHash, &msgKey, &retryOf, &f.RawTimestamp, &f.ClockSkewNS, &pState, &ing); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrFragmentNotFound
		}
		return nil, fmt.Errorf("scan fragment: %w", err)
	}
	f.ParentSpanID = parent.String
	f.MessageKey = msgKey.String
	f.RetryOf = retryOf.String
	f.State = model.FragmentState(pState)
	f.IngestedAt = time.Unix(0, ing)
	return f, nil
}

func nullStr(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}
