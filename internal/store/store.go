// Package store 实现基于 modernc.org/sqlite 的持久化层：建表迁移与 CRUD。
// 所有写操作在事务内完成，保证跨服务并行上报合并到单追踪图时的原子性。
package store

import (
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

// Store 封装数据库连接与迁移。
type Store struct {
	db *sql.DB
}

// New 打开 SQLite 数据库并执行建表迁移。若文件不存在则创建。
func New(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %q: %w", path, err)
	}
	db.SetMaxOpenConns(1) // 单写连接，避免并发写竞争；读可用独立连接池另行扩展。
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		return nil, err
	}
	return s, nil
}

// DB 返回底层连接，供事务使用。
func (s *Store) DB() *sql.DB { return s.db }

// Close 关闭连接。
func (s *Store) Close() error { return s.db.Close() }

// migrate 执行建表 DDL。所有表均带 batch_id 索引以支持按批次恢复。
func (s *Store) migrate() error {
	ddls := []string{
		`CREATE TABLE IF NOT EXISTS trace_batches (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			state TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			confirmed_at INTEGER,
			sealed_at INTEGER
		)`,
		`CREATE TABLE IF NOT EXISTS log_fragments (
			id TEXT PRIMARY KEY,
			batch_id TEXT NOT NULL,
			trace_id TEXT NOT NULL,
			span_id TEXT NOT NULL,
			parent_span_id TEXT,
			service TEXT NOT NULL,
			operation TEXT NOT NULL,
			content_hash TEXT NOT NULL,
			message_key TEXT,
			retry_of TEXT,
			raw_timestamp INTEGER NOT NULL,
			clock_skew_ns INTEGER NOT NULL,
			state TEXT NOT NULL,
			ingested_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_frag_batch ON log_fragments(batch_id)`,
		`CREATE INDEX IF NOT EXISTS idx_frag_hash ON log_fragments(content_hash)`,
		`CREATE INDEX IF NOT EXISTS idx_frag_msgkey ON log_fragments(message_key)`,
		`CREATE TABLE IF NOT EXISTS clock_skews (
			id TEXT PRIMARY KEY,
			batch_id TEXT NOT NULL,
			service TEXT NOT NULL,
			skew_ns INTEGER NOT NULL,
			declared INTEGER NOT NULL,
			computed_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_skew_batch ON clock_skews(batch_id, service)`,
		`CREATE TABLE IF NOT EXISTS span_nodes (
			id TEXT PRIMARY KEY,
			batch_id TEXT NOT NULL,
			trace_id TEXT NOT NULL,
			span_id TEXT NOT NULL,
			service TEXT NOT NULL,
			operation TEXT NOT NULL,
			corrected_ts INTEGER NOT NULL,
			is_retry INTEGER NOT NULL,
			created_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_node_batch ON span_nodes(batch_id)`,
		`CREATE INDEX IF NOT EXISTS idx_node_span ON span_nodes(batch_id, span_id)`,
		`CREATE TABLE IF NOT EXISTS causal_edges (
			id TEXT PRIMARY KEY,
			batch_id TEXT NOT NULL,
			from_node TEXT NOT NULL,
			to_node TEXT NOT NULL,
			edge_type TEXT NOT NULL,
			message_key TEXT,
			state TEXT NOT NULL,
			reason TEXT,
			created_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_edge_batch ON causal_edges(batch_id)`,
		`CREATE TABLE IF NOT EXISTS diagnosis_snapshots (
			id TEXT PRIMARY KEY,
			batch_id TEXT NOT NULL,
			state TEXT NOT NULL,
			retry_loops INTEGER NOT NULL,
			missing_edges INTEGER NOT NULL,
			duplicate_msgs INTEGER NOT NULL,
			conclusion TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			published_at INTEGER
		)`,
		`CREATE INDEX IF NOT EXISTS idx_snap_batch ON diagnosis_snapshots(batch_id)`,
	}
	for _, ddl := range ddls {
		if _, err := s.db.Exec(ddl); err != nil {
			return fmt.Errorf("migrate exec: %w", err)
		}
	}
	return nil
}

// nowNS 返回当前 Unix 纳秒，统一时间编码。
func nowNS() int64 { return time.Now().UnixNano() }
