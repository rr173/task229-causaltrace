// Package model 定义分布式日志因果跨度拼接服务的核心领域实体与错误类型。
package model

import (
	"errors"
	"time"
)

// 领域错误集合。所有业务包共享，便于 service 层做统一错误映射。
var (
	// ErrTraceIDInvalid 表示 trace ID 格式不符合规范。
	ErrTraceIDInvalid = errors.New("trace id format invalid")
	// ErrClockSkewUndeclared 表示跨度声明了父依赖但未携带时钟偏差声明。
	ErrClockSkewUndeclared = errors.New("clock skew undeclared for cross-service span")
	// ErrDuplicateConfirm 表示对同一条因果边重复确认。
	ErrDuplicateConfirm = errors.New("duplicate confirmation of causal edge")
	// ErrSealedBatchMutate 表示尝试修改已封存的追踪批次。
	ErrSealedBatchMutate = errors.New("cannot mutate a sealed trace batch")
	// ErrBatchNotFound 表示追踪批次不存在。
	ErrBatchNotFound = errors.New("trace batch not found")
	// ErrEdgeNotFound 表示因果边不存在。
	ErrEdgeNotFound = errors.New("causal edge not found")
	// ErrSnapshotNotFound 表示诊断快照不存在。
	ErrSnapshotNotFound = errors.New("diagnosis snapshot not found")
	// ErrFragmentNotFound 表示日志片段不存在。
	ErrFragmentNotFound = errors.New("log fragment not found")
	// ErrIllegalStateTransition 表示状态机流转非法。
	ErrIllegalStateTransition = errors.New("illegal state transition")
	// ErrHashCollision 表示片段哈希冲突（不同内容相同哈希，极端异常）。
	ErrHashCollision = errors.New("fragment hash collision with different content")
)

// BatchState 追踪批次状态机：接收中→拼接中→待复核→已确认→封存。
type BatchState string

const (
	BatchReceiving BatchState = "receiving"
	BatchStitching BatchState = "stitching"
	BatchReviewing BatchState = "reviewing"
	BatchConfirmed BatchState = "confirmed"
	BatchSealed    BatchState = "sealed"
)

// BatchStateTransitions 定义追踪批次合法的流转边。
var BatchStateTransitions = map[BatchState][]BatchState{
	BatchReceiving: {BatchStitching},
	BatchStitching: {BatchReviewing, BatchReceiving},
	BatchReviewing: {BatchConfirmed, BatchStitching},
	BatchConfirmed: {BatchSealed},
	BatchSealed:    {},
}

// CanTransitionTo 判断状态是否可流转到目标状态。
func (s BatchState) CanTransitionTo(next BatchState) bool {
	for _, t := range BatchStateTransitions[s] {
		if t == next {
			return true
		}
	}
	return false
}

// FragmentState 日志片段状态：待解析→有效/重复/无法关联。
type FragmentState string

const (
	FragmentPending   FragmentState = "pending"
	FragmentValid     FragmentState = "valid"
	FragmentDuplicate FragmentState = "duplicate"
	FragmentOrphan    FragmentState = "orphan"
)

// EdgeState 因果边状态：候选→确认/冲突/缺失。
type EdgeState string

const (
	EdgeCandidate EdgeState = "candidate"
	EdgeConfirmed EdgeState = "confirmed"
	EdgeConflict  EdgeState = "conflict"
	EdgeMissing   EdgeState = "missing"
)

// CanTransitionTo 判断因果边是否允许从当前状态进入目标状态。
// 终态 confirmed/conflict 一经裁决即不可改写，避免后到操作污染已发布诊断；
// missing（拼接时父或子节点缺失自动标记）仍可由工程师裁决为 confirmed/conflict。
func (s EdgeState) CanTransitionTo(next EdgeState) bool {
	switch s {
	case EdgeCandidate, EdgeMissing:
		return next == EdgeConfirmed || next == EdgeConflict
	case EdgeConfirmed, EdgeConflict:
		return false
	default:
		return false
	}
}

// SnapshotState 诊断快照状态：草稿→发布/替代。
type SnapshotState string

const (
	SnapshotDraft      SnapshotState = "draft"
	SnapshotPublished  SnapshotState = "published"
	SnapshotSuperseded SnapshotState = "superseded"
)

// TraceBatch 追踪批次：一次请求诊断的聚合容器。
type TraceBatch struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	State       BatchState `json:"state"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	ConfirmedAt *time.Time `json:"confirmed_at,omitempty"`
	SealedAt    *time.Time `json:"sealed_at,omitempty"`
}

// LogFragment 日志片段：单个服务上报的一条日志/跨度原始数据。
type LogFragment struct {
	ID           string        `json:"id"`
	BatchID      string        `json:"batch_id"`
	TraceID      string        `json:"trace_id"`
	SpanID       string        `json:"span_id"`
	ParentSpanID string        `json:"parent_span_id,omitempty"`
	Service      string        `json:"service"`
	Operation    string        `json:"operation"`
	ContentHash  string        `json:"content_hash"`
	MessageKey   string        `json:"message_key,omitempty"`
	RetryOf      string        `json:"retry_of,omitempty"`
	RawTimestamp int64         `json:"raw_timestamp"`
	ClockSkewNS  int64         `json:"clock_skew_ns"`
	State        FragmentState `json:"state"`
	IngestedAt   time.Time     `json:"ingested_at"`
}

// ClockSkew 时钟偏差校正记录：服务相对基准时钟的偏移量（纳秒）。
type ClockSkew struct {
	ID         string    `json:"id"`
	BatchID    string    `json:"batch_id"`
	Service    string    `json:"service"`
	SkewNS     int64     `json:"skew_ns"`
	Declared   bool      `json:"declared"`
	ComputedAt time.Time `json:"computed_at"`
}

// SpanNode 跨度节点：因果图中去重后的节点（等价 message_key 合并）。
type SpanNode struct {
	ID          string    `json:"id"`
	BatchID     string    `json:"batch_id"`
	TraceID     string    `json:"trace_id"`
	SpanID      string    `json:"span_id"`
	Service     string    `json:"service"`
	Operation   string    `json:"operation"`
	CorrectedTS int64     `json:"corrected_ts"`
	IsRetry     bool      `json:"is_retry"`
	CreatedAt   time.Time `json:"created_at"`
}

// CausalEdge 因果边：父子跨度或消息传递关系。
type CausalEdge struct {
	ID         string    `json:"id"`
	BatchID    string    `json:"batch_id"`
	FromNode   string    `json:"from_node"`
	ToNode     string    `json:"to_node"`
	EdgeType   string    `json:"edge_type"` // child | message | retry
	MessageKey string    `json:"message_key,omitempty"`
	State      EdgeState `json:"state"`
	Reason     string    `json:"reason,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

// DiagnosisSnapshot 诊断快照：冻结的因果图与诊断结论。
type DiagnosisSnapshot struct {
	ID            string        `json:"id"`
	BatchID       string        `json:"batch_id"`
	State         SnapshotState `json:"state"`
	RetryLoops    int           `json:"retry_loops"`
	MissingEdges  int           `json:"missing_edges"`
	DuplicateMsgs int           `json:"duplicate_msgs"`
	Conclusion    string        `json:"conclusion"`
	CreatedAt     time.Time     `json:"created_at"`
	PublishedAt   *time.Time    `json:"published_at,omitempty"`
}

// DiagnosisResult 诊断分析结果（内存态，用于 API 返回与快照构建）。
type DiagnosisResult struct {
	BatchID       string        `json:"batch_id"`
	RetryLoops    [][]string    `json:"retry_loops"`
	MissingEdges  []MissingEdge `json:"missing_edges"`
	DuplicateMsgs []string      `json:"duplicate_msgs"`
	ConflictEdges []string      `json:"conflict_edges"`
}

// MissingEdge 缺失边：区分采样丢失与业务未发送。
type MissingEdge struct {
	ParentSpanID string `json:"parent_span_id"`
	ChildSpanID  string `json:"child_span_id"`
	Kind         string `json:"kind"` // sampled_loss | business_unsent
	Note         string `json:"note"`
}
