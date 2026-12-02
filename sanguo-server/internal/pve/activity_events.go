package pve

import "sanguo-server/internal/model"

func (r *Result) recordProgress(metric string, quantity int64) {
	if quantity > 0 {
		r.progress = append(r.progress, model.ProgressFact{Metric: metric, Amount: quantity})
	}
}
