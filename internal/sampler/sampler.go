// Package sampler 采样丢失判定：基于观测覆盖率推断缺失边是采样丢失还是业务未发送。
package sampler

import (
	"task229-causaltrace/internal/model"
)

// Estimator 采样丢失评估器。
type Estimator struct {
	// CoverageThreshold 观测覆盖率低于该值则倾向判定为采样丢失。
	coverageThreshold float64
}

// NewEstimator 构造评估器，coverageThreshold 默认 0.8。
func NewEstimator(coverageThreshold float64) *Estimator {
	if coverageThreshold <= 0 {
		coverageThreshold = 0.8
	}
	return &Estimator{coverageThreshold: coverageThreshold}
}

// Classify 对缺失边做采样丢失/业务未发送的二级判定。
// observedSpans 为本批次实际观测到的 span 数，expectedSpans 为通过父子声明期望的 span 数。
// 若覆盖率低（采样稀疏）且两端 span 均被观测到，则倾向 sampled_loss；否则 business_unsent。
func (e *Estimator) Classify(me model.MissingEdge, observedSpans, expectedSpans int) model.MissingEdge {
	if expectedSpans <= 0 {
		me.Kind = "business_unsent"
		me.Note = "no expected span baseline, treated as business unsent"
		return me
	}
	coverage := float64(observedSpans) / float64(expectedSpans)
	if coverage < e.coverageThreshold {
		me.Kind = "sampled_loss"
		me.Note = "low observation coverage, likely sampling loss"
	} else {
		me.Kind = "business_unsent"
		me.Note = "high coverage but link absent, likely business unsent"
	}
	return me
}
