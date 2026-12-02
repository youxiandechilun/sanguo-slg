package growth

import (
	"slices"
	"strconv"

	"sanguo-server/internal/pkg/clock"
)

type advisorOption struct {
	ID     int
	Source struct {
		Batch  int
		Route  string
		Item   string `json:"item_id"`
		Visits int    `json:"required_visits"`
	}
}

type advisorBatch struct {
	ID    int
	Day   int `json:"server_day"`
	Stage int `json:"clear_stage_id"`
	First int `json:"first_id"`
	Last  int `json:"last_id"`
}

func (r *OperationRules) consultAdvisor(s *OperationState, option advisorOption, key string) (OperationPlan, error) {
	batch := slices.IndexFunc(r.advisors.Acquisition.Batches, func(x advisorBatch) bool { return x.ID == option.Source.Batch })
	cfg := r.advisors.Acquisition
	if batch < 0 || option.Source.Route != cfg.Route || option.Source.Visits <= 0 || cfg.Free <= 0 ||
		cfg.Timezone != clock.Location().String() || cfg.Reset != "00:00" || s.Now.IsZero() {
		return OperationPlan{}, ErrOperationInvalid
	}
	gate := cfg.Batches[batch]
	if option.ID < gate.First || option.ID > gate.Last {
		return OperationPlan{}, ErrOperationInvalid
	}
	if s.Account.ServerDay < gate.Day || s.Account.ClearedStage < gate.Stage {
		return OperationPlan{}, ErrOperationLocked
	}
	year, month, day := s.Now.In(clock.Location()).Date()
	today := int64(year*10000 + int(month)*100 + day)
	const dayKey = "advisor:visit_day"
	const usedKey = "advisor:visit_count"
	last := s.Numbers[dayKey]
	if last > today {
		return OperationPlan{}, ErrOperationConflict
	}
	var used int64
	if last == today {
		used = s.Numbers[usedKey]
	}
	if used >= int64(cfg.Free) {
		return OperationPlan{}, ErrOperationLocked
	}
	progressKey := "advisor:visits:" + strconv.Itoa(option.ID)
	current := s.Ranks[progressKey]
	if current < 0 || current >= option.Source.Visits {
		return OperationPlan{}, ErrOperationConflict
	}
	numbers := opMap(&s.Numbers)
	ranks := opMap(&s.Ranks)
	numbers[dayKey], numbers[usedKey] = today, used+1
	ranks[progressKey] = current + 1
	if current+1 == option.Source.Visits {
		// Presence proves ownership even though consultation unlocks at rank zero.
		ranks[key] = 0
	}
	return OperationPlan{}, nil
}
