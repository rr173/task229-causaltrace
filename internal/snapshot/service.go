// Package snapshot 快照模块：将诊断结果冻结为不可变诊断快照，支持发布与替代。
package snapshot

import (
	"fmt"

	"task229-causaltrace/internal/model"
	"task229-causaltrace/internal/store"
)

// Service 快照服务。
type Service struct {
	snap *store.SnapshotStore
}

// NewService 构造快照服务。
func NewService(s *store.Store) *Service {
	return &Service{snap: s.NewSnapshotStore()}
}

// Freeze 将诊断结果冻结为草稿快照，返回快照 ID。
func (svc *Service) Freeze(batchID string, r *model.DiagnosisResult, conclusion string) (string, error) {
	id := fmt.Sprintf("snap_%s_%d", batchID, len(r.DuplicateMsgs)+len(r.MissingEdges)+len(r.RetryLoops))
	snap := &model.DiagnosisSnapshot{
		ID:            id,
		BatchID:       batchID,
		State:         model.SnapshotDraft,
		RetryLoops:    len(r.RetryLoops),
		MissingEdges:  len(r.MissingEdges),
		DuplicateMsgs: len(r.DuplicateMsgs),
		Conclusion:    conclusion,
	}
	if err := svc.snap.Create(snap); err != nil {
		return "", err
	}
	return id, nil
}

// Publish 发布草稿快照，旧发布快照自动置为 superseded（封存不可改写）。
func (svc *Service) Publish(snapshotID string) error {
	if snap, err := svc.snap.Get(snapshotID); err == nil && snap.State == model.SnapshotPublished {
		return nil
	}
	return svc.snap.Publish(snapshotID)
}

// Get 读取快照。
func (svc *Service) Get(id string) (*model.DiagnosisSnapshot, error) {
	return svc.snap.Get(id)
}

// List 列出批次快照。
func (svc *Service) List(batchID string) ([]*model.DiagnosisSnapshot, error) {
	return svc.snap.ListByBatch(batchID)
}

// HasPublished 判断批次是否已有可作为确认依据的已发布快照。
func (svc *Service) HasPublished(batchID string) bool {
	return svc.snap.HasPublished(batchID)
}
