// Package metrics 批次级聚合指标：重试率、缺失率、重复率，用于批次间横向对比。
package metrics

import (
	"task229-causaltrace/internal/model"
)

// BatchMetrics 批次聚合指标。
type BatchMetrics struct {
	BatchID           string  `json:"batch_id"`
	FragmentCount     int     `json:"fragment_count"`
	NodeCount         int     `json:"node_count"`
	EdgeCount         int     `json:"edge_count"`
	RetryLoopCount    int     `json:"retry_loop_count"`
	MissingEdgeCount  int     `json:"missing_edge_count"`
	DuplicateMsgCount int     `json:"duplicate_msg_count"`
	RetryRate         float64 `json:"retry_rate"`
	MissingRate       float64 `json:"missing_rate"`
	DuplicateRate     float64 `json:"duplicate_rate"`
}

// Compute 基于诊断结果与规模计数计算聚合指标。
func Compute(batchID string, fragCount, nodeCount, edgeCount int, r *model.DiagnosisResult) *BatchMetrics {
	m := &BatchMetrics{
		BatchID:           batchID,
		FragmentCount:     fragCount,
		NodeCount:         nodeCount,
		EdgeCount:         edgeCount,
		RetryLoopCount:    len(r.RetryLoops),
		MissingEdgeCount:  len(r.MissingEdges),
		DuplicateMsgCount: len(r.DuplicateMsgs),
	}
	if nodeCount > 0 {
		m.RetryRate = float64(len(r.RetryLoops)) / float64(nodeCount)
	}
	if edgeCount > 0 {
		m.MissingRate = float64(len(r.MissingEdges)) / float64(edgeCount)
		m.DuplicateRate = float64(len(r.DuplicateMsgs)) / float64(edgeCount)
	}
	return m
}
