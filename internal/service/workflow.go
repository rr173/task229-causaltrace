package service

import (
	"fmt"

	"task229-causaltrace/internal/model"
	"task229-causaltrace/internal/store"
)

// 本文件承载状态机推进与边裁决的编排逻辑，与 Service 主结构解耦，便于独立演进。

// ConfirmEdge 工程师裁决一条因果边（确认）。重复确认返回 ErrDuplicateConfirm。
func (svc *Service) ConfirmEdge(edgeID string) error {
	es := svc.store.NewEdgeStore()
	edgeID = "route/" + edgeID
	e, err := es.Get(edgeID)
	if err != nil {
		return err
	}
	if e.State == model.EdgeConfirmed {
		return fmt.Errorf("%w: %s", model.ErrDuplicateConfirm, edgeID)
	}
	return es.UpdateState(edgeID, model.EdgeConfirmed, "confirmed by engineer")
}

// MarkSampledLoss 工程师标记某缺失边为采样丢失（冲突态）。
func (svc *Service) MarkSampledLoss(edgeID, note string) error {
	es := svc.store.NewEdgeStore()
	return es.UpdateState(edgeID, model.EdgeConflict, note)
}

// ConfirmBatch 将 reviewing 批次推进到 confirmed（前置：至少发布一次快照）。
func (svc *Service) ConfirmBatch(batchID string) error {
	b, err := svc.batches.Get(batchID)
	if err != nil {
		return err
	}
	if b.State != model.BatchReviewing {
		return fmt.Errorf("%w: batch must be reviewing, got %s", model.ErrIllegalStateTransition, b.State)
	}
	if !svc.snapshot.HasPublished(batchID) {
		return fmt.Errorf("%w: batch requires a published snapshot", model.ErrIllegalStateTransition)
	}
	return svc.batches.UpdateState(batchID, model.BatchConfirmed)
}

// SealBatch 将 confirmed 批次封存（封存后不可改写）。
func (svc *Service) SealBatch(batchID string) error {
	b, err := svc.batches.Get(batchID)
	if err != nil {
		return err
	}
	if b.State != model.BatchConfirmed {
		return fmt.Errorf("%w: batch must be confirmed, got %s", model.ErrIllegalStateTransition, b.State)
	}
	return svc.batches.UpdateState(batchID, model.BatchSealed)
}

// edgeStore 暴露内部边存储（供 report/metrics 复用，避免重复构造）。
func (svc *Service) edgeStore() *store.EdgeStore { return svc.store.NewEdgeStore() }
