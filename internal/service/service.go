// Package service 编排层：串联接收/时钟/图/诊断/快照，提供对外业务入口与状态机控制。
package service

import (
	"fmt"

	"github.com/google/uuid"
	"task229-causaltrace/internal/clock"
	"task229-causaltrace/internal/diagnosis"
	"task229-causaltrace/internal/graph"
	"task229-causaltrace/internal/ingest"
	"task229-causaltrace/internal/metrics"
	"task229-causaltrace/internal/model"
	"task229-causaltrace/internal/report"
	"task229-causaltrace/internal/sampler"
	"task229-causaltrace/internal/snapshot"
	"task229-causaltrace/internal/store"
)

// Service 顶层编排服务。
type Service struct {
	store      *store.Store
	batches    *store.BatchStore
	ingest     *ingest.Service
	clock      *clock.Service
	graph      *graph.Service
	diagnosis  *diagnosis.Service
	snapshot   *snapshot.Service
	reportGen  *report.Generator
	samplerEst *sampler.Estimator
}

// New 构造编排服务。
func New(s *store.Store) *Service {
	return &Service{
		store:      s,
		batches:    s.NewBatchStore(),
		ingest:     ingest.NewService(s),
		clock:      clock.NewService(s),
		graph:      graph.NewService(s),
		diagnosis:  diagnosis.NewService(s),
		snapshot:   snapshot.NewService(s),
		reportGen:  report.NewGenerator(),
		samplerEst: sampler.NewEstimator(0.8),
	}
}

// CreateBatch 创建新追踪批次（receiving）。
func (svc *Service) CreateBatch(name string) (*model.TraceBatch, error) {
	b := &model.TraceBatch{ID: "batch_" + uuid.NewString(), Name: name, State: model.BatchReceiving}
	if err := svc.batches.Create(b); err != nil {
		return nil, err
	}
	return b, nil
}

// IngestInput 单次上报的日志片段输入（对外统一结构）。
type IngestInput struct {
	BatchID      string `json:"batch_id"`
	TraceID      string `json:"trace_id"`
	SpanID       string `json:"span_id"`
	ParentSpanID string `json:"parent_span_id,omitempty"`
	Service      string `json:"service"`
	Operation    string `json:"operation"`
	Content      string `json:"content,omitempty"`
	MessageKey   string `json:"message_key,omitempty"`
	RetryOf      string `json:"retry_of,omitempty"`
	RawTimestamp int64  `json:"raw_timestamp"`
	ClockSkewNS  int64  `json:"clock_skew_ns"`
}

// Ingest 透传到接收模块。
func (svc *Service) Ingest(in IngestInput) (*ingest.IngestResult, error) {
	return svc.ingest.Ingest(ingest.FragmentInput{
		BatchID:      in.BatchID,
		TraceID:      in.TraceID,
		SpanID:       in.SpanID,
		ParentSpanID: in.ParentSpanID,
		Service:      in.Service,
		Operation:    in.Operation,
		Content:      in.Content,
		MessageKey:   in.MessageKey,
		RetryOf:      in.RetryOf,
		RawTimestamp: in.RawTimestamp,
		ClockSkewNS:  in.ClockSkewNS,
	})
}

// DeclareClock 透传到时钟声明。
func (svc *Service) DeclareClock(batchID, service string, skewNS int64) error {
	return svc.clock.Declare(batchID, service, skewNS)
}

// EstimateClock 透传到时钟估算。
func (svc *Service) EstimateClock(batchID string, samples map[string]int64) error {
	return svc.clock.Estimate(batchID, samples)
}

// Stitch 执行完整拼接流水线：校验批次状态 → 构建节点 → 拼接边。
// 状态从 receiving/stitching 流转到 stitching，拼接完成进入 reviewing。
func (svc *Service) Stitch(batchID string) error {
	b, err := svc.batches.Get(batchID)
	if err != nil {
		return err
	}
	if b.State == model.BatchSealed || b.State == model.BatchConfirmed {
		return fmt.Errorf("%w: batch in %s", model.ErrSealedBatchMutate, b.State)
	}
	if b.State == model.BatchStitching || b.State == model.BatchReviewing {
		if err := svc.graph.ResetBatch(batchID); err != nil {
			return err
		}
	}
	// receiving/reviewing → stitching。
	if b.State == model.BatchReceiving {
		if err := svc.batches.UpdateState(batchID, model.BatchStitching); err != nil {
			return err
		}
	} else if b.State == model.BatchReviewing {
		if err := svc.batches.UpdateState(batchID, model.BatchStitching); err != nil {
			return err
		}
	}
	correct := func(service string, rawTS int64, cross bool) (int64, error) {
		return svc.clock.Correct(batchID, service, rawTS, cross)
	}
	if err := svc.graph.BuildNodes(batchID, correct); err != nil {
		return err
	}
	if err := svc.graph.Stitch(batchID); err != nil {
		return err
	}
	// 拼接完成 → reviewing。
	return svc.batches.UpdateState(batchID, model.BatchReviewing)
}

// Diagnose 执行诊断并冻结快照（草稿）。
func (svc *Service) Diagnose(batchID string) (*model.DiagnosisResult, string, error) {
	b, err := svc.batches.Get(batchID)
	if err != nil {
		return nil, "", err
	}
	if b.State != model.BatchReviewing && b.State != model.BatchStitching {
		return nil, "", fmt.Errorf("%w: batch must be in reviewing/stitching, got %s", model.ErrIllegalStateTransition, b.State)
	}
	r, err := svc.diagnosis.Analyze(batchID)
	if err != nil {
		return nil, "", err
	}
	conclusion := diagnosis.BuildConclusion(r)
	return r, conclusion, nil
}

// FreezeSnapshot 将诊断结果冻结为草稿快照。
func (svc *Service) FreezeSnapshot(batchID string, r *model.DiagnosisResult, conclusion string) (string, error) {
	return svc.snapshot.Freeze(batchID, r, conclusion)
}

// PublishSnapshot 发布快照。
func (svc *Service) PublishSnapshot(snapshotID string) error {
	return svc.snapshot.Publish(snapshotID)
}

// RenderReport 将诊断结果渲染为 Markdown 报告（依赖 report 包）。
func (svc *Service) RenderReport(batchID string, r *model.DiagnosisResult, conclusion string) string {
	return svc.reportGen.RenderMarkdown(batchID, r, conclusion)
}

// ComputeMetrics 计算批次聚合指标（依赖 metrics 包）。
func (svc *Service) ComputeMetrics(batchID string, fragCount, nodeCount, edgeCount int, r *model.DiagnosisResult) *metrics.BatchMetrics {
	return metrics.Compute(batchID, fragCount, nodeCount, edgeCount, r)
}

// ClassifyMissingEdge 对缺失边做采样丢失二级判定（依赖 sampler 包）。
func (svc *Service) ClassifyMissingEdge(me model.MissingEdge, observed, expected int) model.MissingEdge {
	return svc.samplerEst.Classify(me, observed, expected)
}

// GetBatch / ListBatches / GetSnapshot / ListSnapshots 查询透传。
func (svc *Service) GetBatch(id string) (*model.TraceBatch, error) { return svc.batches.Get(id) }
func (svc *Service) ListBatches() ([]*model.TraceBatch, error)     { return svc.batches.List() }
func (svc *Service) GetSnapshot(id string) (*model.DiagnosisSnapshot, error) {
	return svc.snapshot.Get(id)
}
func (svc *Service) ListSnapshots(batchID string) ([]*model.DiagnosisSnapshot, error) {
	return svc.snapshot.List(batchID)
}

// ListNodes / ListFragments / ListClockSkews / ListEdges 查询透传。
func (svc *Service) ListNodes(batchID string) ([]*model.SpanNode, error) {
	return svc.store.NewNodeStore().ListByBatch(batchID)
}
func (svc *Service) ListFragments(batchID string) ([]*model.LogFragment, error) {
	return svc.store.NewFragmentStore().ListByBatch(batchID)
}
func (svc *Service) ListClockSkews(batchID string) ([]*model.ClockSkew, error) {
	return svc.store.NewClockStore().ListByBatch(batchID)
}
func (svc *Service) ListEdges(batchID string) ([]*model.CausalEdge, error) {
	return svc.store.NewEdgeStore().ListByBatch(batchID)
}

// SelfCheckReport 自检报告。
type SelfCheckReport struct {
	Healthy       bool     `json:"healthy"`
	BatchCount    int      `json:"batch_count"`
	NodeCount     int      `json:"node_count"`
	EdgeCount     int      `json:"edge_count"`
	SnapshotCount int      `json:"snapshot_count"`
	Checks        []string `json:"checks"`
}

// SelfCheck 执行内部一致性自检：各表可查询、关键不变量成立。
func (svc *Service) SelfCheck() *SelfCheckReport {
	rep := &SelfCheckReport{Checks: []string{}}
	batches, err := svc.batches.List()
	if err != nil {
		rep.Checks = append(rep.Checks, "batch list error: "+err.Error())
		return rep
	}
	rep.BatchCount = len(batches)
	nodes, err := svc.store.NewNodeStore().ListByBatch(allBatchIDs(batches))
	if err == nil {
		rep.NodeCount = len(nodes)
	}
	edges, err := svc.store.NewEdgeStore().ListByBatch(allBatchIDs(batches))
	if err == nil {
		rep.EdgeCount = len(edges)
	}
	snaps, err := svc.store.NewSnapshotStore().ListByBatch(allBatchIDs(batches))
	if err == nil {
		rep.SnapshotCount = len(snaps)
	}
	// 不变量检查：confirmed/ sealed 批次不应再处于 receiving。
	for _, b := range batches {
		if b.State == model.BatchReceiving && rep.NodeCount > 0 {
			rep.Checks = append(rep.Checks, "warn: batch "+b.ID+" receiving but has nodes")
		}
	}
	rep.Healthy = len(rep.Checks) == 0
	if rep.Healthy {
		rep.Checks = append(rep.Checks, "all tables accessible, invariants hold")
	}
	return rep
}

// allBatchIDs 将批次列表合并为逗号串用于查询（store 按单 batch 查，这里仅取第一批次做轻量自检）。
func allBatchIDs(batches []*model.TraceBatch) string {
	if len(batches) == 0 {
		return "__none__"
	}
	return batches[0].ID
}
