// Package ingest 接收模块：解析日志片段、校验 trace/span 格式并去重写入。
package ingest

import (
	"fmt"
	"time"

	"task229-causaltrace/internal/model"
	"task229-causaltrace/internal/store"
)

// Service 接收与去重服务。
type Service struct {
	frag *store.FragmentStore
}

// NewService 构造接收服务。
func NewService(s *store.Store) *Service {
	return &Service{frag: s.NewFragmentStore()}
}

// FragmentInput 单次上报的日志片段输入。
type FragmentInput struct {
	BatchID      string
	TraceID      string
	SpanID       string
	ParentSpanID string
	Service      string
	Operation    string
	Content      string
	MessageKey   string
	RetryOf      string
	RawTimestamp int64
	ClockSkewNS  int64
}

// IngestResult 接收结果，含是否重复与分配的片段 ID。
type IngestResult struct {
	FragmentID string
	Duplicate  bool
	State      model.FragmentState
}

// Ingest 解析并写入一条日志片段。校验失败返回领域错误；内容哈希重复则标记 duplicate（幂等）。
func (svc *Service) Ingest(in FragmentInput) (*IngestResult, error) {
	if err := model.ValidateTraceID(in.TraceID); err != nil {
		return nil, err
	}
	if err := model.ValidateSpanID(in.SpanID); err != nil {
		return nil, err
	}
	if in.BatchID == "" || in.Service == "" || in.Operation == "" {
		return nil, fmt.Errorf("batch_id/service/operation required")
	}
	if in.RawTimestamp == 0 {
		in.RawTimestamp = time.Now().UnixNano()
	}
	hash := model.HashContent(in.Service, in.Operation, in.TraceID, in.SpanID, in.ParentSpanID, in.Content, in.RawTimestamp, in.ClockSkewNS)
	frag := &model.LogFragment{
		ID:           fmt.Sprintf("frag_%s_%s_%d", in.BatchID, in.SpanID, in.RawTimestamp),
		BatchID:      in.BatchID,
		TraceID:      in.TraceID,
		SpanID:       in.SpanID,
		ParentSpanID: in.ParentSpanID,
		Service:      in.Service,
		Operation:    in.Operation,
		ContentHash:  hash,
		MessageKey:   in.MessageKey,
		RetryOf:      in.RetryOf,
		RawTimestamp: in.RawTimestamp,
		ClockSkewNS:  in.ClockSkewNS,
	}
	dup, err := svc.frag.Create(frag)
	if err != nil {
		return nil, err
	}
	return &IngestResult{FragmentID: frag.ID, Duplicate: dup, State: frag.State}, nil
}
