// Package clock 时钟模块：校正跨服务时钟偏差，将原始时间戳对齐到基准时钟。
package clock

import (
	"fmt"
	"sort"
	"time"

	"task229-causaltrace/internal/model"
	"task229-causaltrace/internal/store"
)

// Service 时钟校正服务。
type Service struct {
	cs *store.ClockStore
}

// NewService 构造时钟服务。
func NewService(s *store.Store) *Service {
	return &Service{cs: s.NewClockStore()}
}

// Declare 由上报方主动声明某服务的时钟偏差（纳秒）。声明值优先于估算值。
func (svc *Service) Declare(batchID, service string, skewNS int64) error {
	if batchID == "" || service == "" {
		return fmt.Errorf("batch_id/service required")
	}
	return svc.cs.Upsert(&model.ClockSkew{
		BatchID:    batchID,
		Service:    service,
		SkewNS:     skewNS,
		Declared:   true,
		ComputedAt: time.Now(),
	})
}

// Estimate 基于同批次多个服务的原始时间戳相对关系估算偏差。
// 以最早出现的服务为基准（skew=0），其余服务相对其偏移。要求至少两个服务。
func (svc *Service) Estimate(batchID string, samples map[string]int64) error {
	if len(samples) < 2 {
		return fmt.Errorf("need at least two services to estimate skew")
	}
	// 找出基准服务（最早时间戳）。
	type svcTS struct {
		svc string
		ts  int64
	}
	var list []svcTS
	for s, ts := range samples {
		list = append(list, svcTS{s, ts})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ts < list[j].ts })
	base := list[0].ts
	for _, item := range list {
		declared := false
		if existing, _ := svc.cs.Get(batchID, item.svc); existing != nil {
			declared = existing.Declared
		}
		if err := svc.cs.Upsert(&model.ClockSkew{
			BatchID:    batchID,
			Service:    item.svc,
			SkewNS:     item.ts - base,
			Declared:   declared,
			ComputedAt: time.Now(),
		}); err != nil {
			return err
		}
	}
	return nil
}

// Correct 将某服务的原始时间戳校正到基准时钟。
// 若跨服务（parent 属于不同服务）但未声明偏差，返回 ErrClockSkewUndeclared。
func (svc *Service) Correct(batchID, service string, rawTS int64, crossService bool) (int64, error) {
	sk, err := svc.cs.Get(batchID, service)
	if err != nil {
		return 0, err
	}
	if crossService && (sk == nil || !sk.Declared) {
		return 0, fmt.Errorf("%w: service=%s", model.ErrClockSkewUndeclared, service)
	}
	if sk == nil {
		return rawTS, nil
	}
	delta := sk.SkewNS
	if !sk.Declared {
		delta = 0
	}
	return rawTS - delta, nil
}
