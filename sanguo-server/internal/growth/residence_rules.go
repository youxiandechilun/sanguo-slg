package growth

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
)

type residenceBatch struct {
	ID      int
	Day     int `json:"server_day"`
	Cleared int `json:"clear_stage_id"`
}

type residenceCharacter struct {
	ID      int
	Office  string
	Shard   string `json:"shard_item_id"`
	Project string `json:"specialty_project"`
	Source  struct{ Batch int }
	Trait   struct {
		TimeAffinity   int   `json:"unlock_affinity"`
		TimeBP         int64 `json:"time_reduction_bp"`
		RewardAffinity int   `json:"extra_reward_unlock_affinity"`
		RewardBP       int64 `json:"specialty_quantity_bonus_bp"`
	} `json:"dispatch_trait"`
}

type residenceProject struct {
	Office  string
	Minutes int64 `json:"duration_minutes"`
	Reward  opCost
}

type ResidenceProgress struct {
	Day         int64                          `json:"day"`
	Visits      int                            `json:"visits_used"`
	BonusVisits int                            `json:"bonus_visits_claimed"`
	Starts      int                            `json:"commissions_started"`
	Completed   bool                           `json:"commission_completed_today"`
	Commissions map[string]ResidenceCommission `json:"commissions,omitempty"`
	Remainders  map[int]int64                  `json:"reward_remainders,omitempty"`
}

type ResidenceCommission struct {
	Character   int             `json:"character_id"`
	Project     string          `json:"project_id"`
	Version     string          `json:"rules_version"`
	Affinity    int             `json:"affinity"`
	StartedAt   int64           `json:"started_at"`
	CompletesAt int64           `json:"completes_at"`
	Reward      inventory.Delta `json:"reward"`
	Remainder   int64           `json:"reward_remainder,omitempty"`
	Specialty   bool            `json:"specialty_reward,omitempty"`
}

func residenceDay(at time.Time) int64 {
	y, m, d := at.In(clock.Location()).Date()
	return int64(y)*10000 + int64(m)*100 + int64(d)
}

func (p *ResidenceProgress) refresh(at time.Time) {
	if day := residenceDay(at); p.Day < day {
		p.Day, p.Visits, p.BonusVisits, p.Starts, p.Completed = day, 0, 0, 0, false
	}
	for _, project := range p.Commissions {
		if project.CompletesAt <= at.Unix() && residenceDay(time.Unix(project.CompletesAt, 0)) == p.Day {
			p.Completed = true
			break
		}
	}
}

func residenceProgress(s *OperationState) (*ResidenceProgress, error) {
	if s.Now.IsZero() {
		return nil, ErrOperationInvalid
	}
	if s.Residence == nil {
		s.Residence = &ResidenceProgress{}
	}
	if s.Residence.Day > residenceDay(s.Now) {
		return nil, ErrOperationConflict
	}
	s.Residence.refresh(s.Now)
	return s.Residence, nil
}

func (r *OperationRules) residenceVisit(s *OperationState, character residenceCharacter, owned bool) (OperationPlan, error) {
	a := r.residences.Acquisition
	i := slices.IndexFunc(a.Batches, func(row residenceBatch) bool { return row.ID == character.Source.Batch })
	if i < 0 || s.Account.ServerDay < a.Batches[i].Day || s.Account.ClearedStage < a.Batches[i].Cleared {
		return OperationPlan{}, ErrOperationLocked
	}
	if owned || s.Balances[character.Shard] >= a.Synthesis.Shards {
		return OperationPlan{}, ErrOperationConflict
	}
	p, err := residenceProgress(s)
	if err != nil {
		return OperationPlan{}, err
	}
	if p.Visits >= a.FreeVisits+p.BonusVisits {
		return OperationPlan{}, ErrOperationLocked
	}
	p.Visits++
	return OperationPlan{MetadataOnly: true, Costs: []inventory.Delta{{Asset: character.Shard, Amount: a.VisitShards}}}, nil
}

func (r *OperationRules) residenceStart(s *OperationState, projectID string, character residenceCharacter, affinity int, owned bool) (OperationPlan, error) {
	cfg := r.residences.Commissions
	project, found := cfg.Projects[projectID]
	if !found || project.Office != character.Office || s.NewInstanceID == "" {
		return OperationPlan{}, ErrOperationInvalid
	}
	if !owned || affinity < cfg.StartAffinity {
		return OperationPlan{}, ErrOperationLocked
	}
	p, err := residenceProgress(s)
	if err != nil {
		return OperationPlan{}, err
	}
	if len(p.Commissions) >= cfg.Slots || p.Starts >= cfg.DailyStarts {
		return OperationPlan{}, ErrOperationLocked
	}
	for _, active := range p.Commissions {
		if active.Character == character.ID {
			return OperationPlan{}, ErrOperationConflict
		}
	}
	duration, quantity := project.Minutes, project.Reward.Amount
	var remainder int64
	specialty := projectID == character.Project
	if specialty && affinity >= character.Trait.TimeAffinity {
		duration = (duration*(10000-character.Trait.TimeBP) + 9999) / 10000
	}
	bonusReward := specialty && affinity >= character.Trait.RewardAffinity
	if bonusReward {
		numerator := quantity*(10000+character.Trait.RewardBP) + p.Remainders[character.ID]
		quantity, remainder = numerator/10000, numerator%10000
	}
	start := s.Now.Unix()
	opMap(&p.Commissions)[s.NewInstanceID] = ResidenceCommission{Character: character.ID, Project: projectID,
		Version: r.residences.Version, Affinity: affinity, StartedAt: start, CompletesAt: start + duration*60,
		Reward: inventory.Delta{Asset: project.Reward.Asset, Amount: quantity}, Remainder: remainder, Specialty: bonusReward}
	p.Starts++
	return OperationPlan{MetadataOnly: true}, nil
}

func (r *OperationRules) residenceClaim(s *OperationState, req OperationRequest) (OperationPlan, error) {
	p, err := residenceProgress(s)
	if err != nil {
		return OperationPlan{}, err
	}
	if req.Action == "visit_bonus" {
		if req.Key != "" || !p.Completed || p.BonusVisits >= r.residences.Acquisition.BonusVisits {
			return OperationPlan{}, ErrOperationLocked
		}
		p.BonusVisits++
		return OperationPlan{MetadataOnly: true}, nil
	}
	id, err := strconv.ParseInt(req.Key, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != req.Key {
		return OperationPlan{}, ErrOperationInvalid
	}
	commission, found := p.Commissions[req.Key]
	if !found {
		return OperationPlan{}, ErrOperationConflict
	}
	if s.Now.Unix() < commission.CompletesAt {
		return OperationPlan{}, ErrOperationLocked
	}
	if commission.Specialty {
		opMap(&p.Remainders)[commission.Character] = commission.Remainder
	}
	delete(p.Commissions, req.Key)
	return OperationPlan{MetadataOnly: true, Costs: []inventory.Delta{commission.Reward}}, nil
}

func (r *OperationRules) validateResidence() error {
	cfg := r.residences
	if cfg.Version == "" || cfg.Acquisition.FreeVisits <= 0 || cfg.Acquisition.BonusVisits != 1 ||
		cfg.Acquisition.VisitShards <= 0 || cfg.Acquisition.Synthesis.Shards <= 0 ||
		cfg.Commissions.Slots <= 0 || cfg.Commissions.DailyStarts <= 0 || cfg.Commissions.StartAffinity <= 0 {
		return fmt.Errorf("invalid residence visit or commission limits")
	}
	batches := make(map[int]bool, len(cfg.Acquisition.Batches))
	for _, row := range cfg.Acquisition.Batches {
		if row.ID <= 0 || row.Day <= 0 || row.Cleared <= 0 || batches[row.ID] {
			return fmt.Errorf("invalid residence batch %d", row.ID)
		}
		batches[row.ID] = true
	}
	for id, row := range cfg.Commissions.Projects {
		if id == "" || row.Office == "" || row.Minutes <= 0 || row.Minutes > 1<<30 || row.Reward.Amount <= 0 ||
			row.Reward.Amount > 1<<30 || r.items[row.Reward.Asset].ID == "" {
			return fmt.Errorf("invalid residence commission %q", id)
		}
	}
	seen := make(map[int]bool, len(cfg.Characters))
	for _, row := range cfg.Characters {
		if row.ID <= 0 || seen[row.ID] || !batches[row.Source.Batch] || r.items[row.Shard].ID == "" || row.Office == "" ||
			cfg.Commissions.Projects[row.Project].Office != row.Office || row.Trait.TimeAffinity < 0 ||
			row.Trait.RewardAffinity < 0 || row.Trait.TimeBP < 0 || row.Trait.TimeBP >= 10000 ||
			row.Trait.RewardBP < 0 || row.Trait.RewardBP > 10000 {
			return fmt.Errorf("invalid residence character %d", row.ID)
		}
		seen[row.ID] = true
	}
	return nil
}
