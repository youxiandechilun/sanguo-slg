package pve

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/inventory"
)

const (
	campaignMode       = "campaign"
	campaignStarsKey   = "stars"
	campaignAttemptKey = "tutorial_attempt"
)

type campaignDungeon struct {
	dependencies                Dependencies
	tables                      *campaignTables
	rules                       campaignMainRules
	afk                         *afkRules
	twoCasualties, threeSeconds int
	trial                       []battle.SquadUnit
	trialStage                  int
}

type campaignStarState struct {
	Stars []uint8 `json:"stars"`
}

type campaignAttempt struct {
	Reference string     `json:"reference"`
	Stage     int        `json:"stage"`
	Encounter *Encounter `json:"encounter,omitempty"`
}

type campaignAttemptStatus struct {
	Reference string `json:"reference"`
	Stage     int    `json:"stage"`
	Loan      bool   `json:"loan"`
	Ignited   bool   `json:"ignited"`
	Active    bool   `json:"active"`
}

type campaignStageView struct {
	ID               int    `json:"id"`
	Chapter          int    `json:"chapter_id"`
	Name             string `json:"name"`
	Terrain          string `json:"terrain"`
	Mechanic         string `json:"mechanic"`
	RecommendedPower int64  `json:"recommended_power"`
	Stars            uint8  `json:"stars"`
	CanEnter         bool   `json:"can_enter"`
}

type campaignBattleResult struct {
	Stage      int    `json:"stage,omitempty"`
	Outcome    string `json:"outcome"`
	Stars      int    `json:"stars,omitempty"`
	BestStars  uint8  `json:"best_stars,omitempty"`
	Stamina    int64  `json:"stamina,omitempty"`
	Experience int64  `json:"account_exp,omitempty"`
	FirstClear bool   `json:"first_clear,omitempty"`
	Trial      bool   `json:"trial,omitempty"`
}

func LoadCampaign(dir string, dep Dependencies) (DungeonMode, error) {
	tables, err := loadCampaignTables(dir)
	if err != nil {
		return nil, err
	}
	afk, err := loadAFKRules(dir)
	if err != nil {
		return nil, err
	}
	var cfg struct {
		Main campaignMainRules `json:"main_campaign"`
	}
	if err := readRoutineJSON(dir, "pve_dungeons", &cfg); err != nil {
		return nil, err
	}
	r := cfg.Main
	if r.Chapters <= 0 || r.StagesPerChapter <= 0 || r.Chapters != len(tables.Chapters) ||
		r.TotalStages != len(tables.Stages) || r.TotalStages/r.StagesPerChapter != r.Chapters ||
		r.TotalStages%r.StagesPerChapter != 0 || r.Stamina <= 0 || r.FirstStamina != 0 || r.FailedStamina != 0 ||
		r.RepeatExperience <= 0 || r.SweepStars < 1 || r.SweepStars > 3 || r.Stars.One != "win" ||
		r.Tutorial.Stage <= 0 || r.Tutorial.Stage > r.TotalStages || r.Tutorial.Stratagem <= 0 || r.Tutorial.Level <= 0 ||
		!slices.Contains(r.Tutorial.Actions, "ignite_upwind_once") || !slices.Contains(r.Tutorial.Actions, "fight_without_ignition") {
		return nil, fmt.Errorf("invalid main campaign rules")
	}
	mechanics := make(map[string]bool, len(tables.Mechanics))
	for _, row := range tables.Mechanics {
		mechanics[row.ID] = true
	}
	for i, row := range tables.Stages {
		if row.ID != i+1 || row.Chapter != i/r.StagesPerChapter+1 || row.Ordinal != i%r.StagesPerChapter+1 ||
			row.Recommend <= 0 || row.Budget <= 0 || tables.templates[row.Encounter].ID == "" || !mechanics[row.Mechanic] {
			return nil, fmt.Errorf("invalid campaign stage %d", row.ID)
		}
		for _, item := range row.Repeat {
			if item.Asset == "account_exp" {
				return nil, fmt.Errorf("duplicate repeated account experience stage %d", row.ID)
			}
		}
	}
	if tables.Stages[r.Tutorial.Stage-1].Mechanic != r.Tutorial.Mechanic {
		return nil, fmt.Errorf("campaign tutorial stage mechanic mismatch")
	}
	two, err := campaignRuleNumber(campaignTwoStars, r.Stars.Two)
	if err != nil {
		return nil, err
	}
	three, err := campaignRuleNumber(campaignThreeStars, r.Stars.Three)
	if err != nil {
		return nil, err
	}
	var home campaignHome
	if err := readRoutineJSON(dir, "account_home", &home); err != nil {
		return nil, err
	}
	trial, stage, err := campaignTrialSetup(dir, tables, home, r.StagesPerChapter)
	if err != nil {
		return nil, err
	}
	return &campaignDungeon{dependencies: dep, tables: tables, rules: r, afk: afk,
		twoCasualties: two, threeSeconds: three, trial: trial, trialStage: stage}, nil
}

func (*campaignDungeon) ID() string { return campaignMode }
func (*campaignDungeon) ReadOnly(action string) bool {
	return action == "status" || action == "list" || action == "resume"
}

func (d *campaignDungeon) Validate(ctx context.Context, p Player, c Command) error {
	switch c.Action {
	case "resume", "status", "list":
		return nil
	case "trial", "trial_skip":
		if !p.TutorialTrialPending() {
			return ErrLocked
		}
		return nil
	case "start", "ignite", "abandon":
		if c.Stage != d.rules.Tutorial.Stage || c.Stage != p.MainClears+1 {
			return ErrLocked
		}
		if c.Action != "start" && c.Reference == "" {
			return ErrInvalid
		}
		return nil
	case "fight", "sweep":
	default:
		return ErrInvalid
	}
	if c.Stage < 1 || c.Stage > len(d.tables.Stages) || c.Choice < 0 || c.Choice > 1 {
		return ErrInvalid
	}
	if c.Stage > p.MainClears+1 {
		return ErrLocked
	}
	if c.Action == "fight" {
		if c.Count < 0 || c.Count > 1 {
			return ErrInvalid
		}
		if !d.tutorialApplies(p, c.Stage) && c.Reference != "" {
			return ErrInvalid
		}
		if c.Stage <= p.MainClears {
			if err := d.dependencies.Accounts.SyncStamina(ctx, p.Role); err != nil {
				return err
			}
			balance, err := d.dependencies.Assets.Balance(ctx, p.Role, "stamina")
			if err != nil {
				return err
			}
			if balance < d.rules.Stamina {
				return inventory.ErrInsufficient
			}
		}
		return nil
	}
	if c.Reference != "" || c.Choice != 0 {
		return ErrInvalid
	}
	if c.Stage > p.MainClears {
		return ErrLocked
	}
	state, err := d.stars(ctx, p)
	if err != nil {
		return err
	}
	if int(state.Stars[c.Stage-1]) < d.rules.SweepStars {
		return ErrLocked
	}
	_, err = routineCount(c.Count)
	return err
}

func (d *campaignDungeon) tutorialApplies(p Player, stage int) bool {
	return stage == d.rules.Tutorial.Stage && stage > p.MainClears
}

func (d *campaignDungeon) stars(ctx context.Context, p Player) (campaignStarState, error) {
	state, found, err := LoadState[campaignStarState](ctx, d.dependencies.State, p.Role, campaignMode, campaignStarsKey)
	if err != nil {
		return state, err
	}
	if !found {
		state.Stars = make([]uint8, len(d.tables.Stages))
	}
	if len(state.Stars) != len(d.tables.Stages) {
		return campaignStarState{}, ErrConflict
	}
	return state, nil
}

func (d *campaignDungeon) attempt(ctx context.Context, p Player) (campaignAttempt, error) {
	attempt, _, err := LoadState[campaignAttempt](ctx, d.dependencies.State, p.Role, campaignMode, campaignAttemptKey)
	return attempt, err
}

func (d *campaignDungeon) BuildEncounter(ctx context.Context, p Player, c Command) (*Encounter, error) {
	if c.Action == "trial" {
		out, err := d.createEncounter(p, d.trialStage)
		if err != nil {
			return nil, err
		}
		out.Scene, out.Mechanic = "trial", "none"
		out.Attackers = slices.Clone(d.trial)
		out.Conditional = make(map[string]map[string]float64, len(out.Attackers))
		for _, unit := range out.Attackers {
			out.Conditional[unit.UnitID] = unit.Modifiers
		}
		return out, nil
	}
	if c.Action != "fight" {
		return nil, nil
	}
	if d.tutorialApplies(p, c.Stage) {
		// The first 1-8 encounter must already be durably started.
		// A client that goes straight into combat skips ignition, not snapshot creation.
		active, err := d.attempt(ctx, p)
		if err != nil {
			return nil, err
		}
		if active.Encounter != nil {
			if active.Stage != c.Stage || c.Reference != "" && c.Reference != active.Reference {
				return nil, ErrConflict
			}
			return active.Encounter, nil
		}
		return nil, ErrNotFound
	}
	out, err := d.createEncounter(p, c.Stage)
	if err != nil {
		return nil, err
	}
	out.Ignite = c.Choice == 1
	return out, nil
}

func (d *campaignDungeon) createEncounter(p Player, stage int) (*Encounter, error) {
	row := d.tables.Stages[stage-1]
	npcs, err := d.tables.npcs(row.Encounter, row.Chapter, row.Commander, row.Recommend, row.Budget, row.Ordinal == d.rules.StagesPerChapter)
	if err != nil {
		return nil, err
	}
	return &Encounter{Scene: "pve_main", Terrain: row.Terrain, Mechanic: row.Mechanic, Seed: p.Seed,
		Power: row.Recommend, Defenders: npcs}, nil
}

func (d *campaignDungeon) SettleRewards(ctx context.Context, p Player, c Command, outcome *Outcome) (Result, error) {
	switch c.Action {
	case "list", "status":
		return d.list(ctx, p, c)
	case "start", "resume", "ignite", "abandon":
		return d.updateAttempt(ctx, p, c)
	case "trial", "trial_skip":
		_, err := d.dependencies.Accounts.CompleteTutorialTrial(ctx, p.Role, LedgerKey(campaignMode, c.RequestID, "trial"))
		if err != nil {
			return Result{}, err
		}
		label := "skipped"
		if outcome != nil {
			label = campaignOutcome(outcome)
		}
		result, err := ResultData(campaignBattleResult{Trial: true, Outcome: label})
		attachRoutineReplay(&result, outcome)
		return result, err
	case "fight", "sweep":
		return d.settleStage(ctx, p, c, outcome)
	default:
		return Result{}, ErrInvalid
	}
}

func (d *campaignDungeon) list(ctx context.Context, p Player, c Command) (Result, error) {
	state, err := d.stars(ctx, p)
	if err != nil {
		return Result{}, err
	}
	if c.Stage < 0 || c.Stage > len(d.tables.Stages) {
		return Result{}, ErrInvalid
	}
	start, end := 0, len(d.tables.Stages)
	if c.Stage > 0 {
		start, end = c.Stage-1, c.Stage
	}
	out := make([]campaignStageView, 0, end-start)
	for i := start; i < end; i++ {
		row := d.tables.Stages[i]
		out = append(out, campaignStageView{ID: row.ID, Chapter: row.Chapter, Name: row.Name, Terrain: row.Terrain,
			Mechanic: row.Mechanic, RecommendedPower: row.Recommend, Stars: state.Stars[i], CanEnter: row.ID <= p.MainClears+1})
	}
	return ResultData(out)
}

func (d *campaignDungeon) updateAttempt(ctx context.Context, p Player, c Command) (Result, error) {
	active, err := d.attempt(ctx, p)
	if err != nil {
		return Result{}, err
	}
	if c.Action == "start" {
		if active.Encounter == nil {
			team, err := d.dependencies.Teams.Capture(ctx, p.Role)
			if err != nil {
				return Result{}, err
			}
			snapshot, err := d.createEncounter(p, c.Stage)
			if err != nil {
				return Result{}, err
			}
			snapshot.Attackers, snapshot.Conditional, snapshot.ConfigVersion = team.Units, team.Conditional, team.ConfigVersion
			snapshot.LoanStratagemID, snapshot.LoanStratagemLevel = d.rules.Tutorial.Stratagem, d.rules.Tutorial.Level
			id, err := d.dependencies.IDs.Next()
			if err != nil {
				return Result{}, err
			}
			active = campaignAttempt{Reference: strconv.FormatInt(id, 10), Stage: c.Stage, Encounter: snapshot}
			if err := SaveState(ctx, d.dependencies.State, p.Role, campaignMode, campaignAttemptKey, active); err != nil {
				return Result{}, err
			}
			_, err = d.dependencies.Accounts.RecordTutorialTerrain(ctx, p.Role, LedgerKey(campaignMode, c.RequestID, "terrain"), c.Stage)
			if err != nil {
				return Result{}, err
			}
		}
	} else if active.Encounter == nil || c.Reference != "" && c.Reference != active.Reference {
		return Result{}, ErrNotFound
	}
	switch c.Action {
	case "ignite":
		if active.Encounter.Ignite {
			return Result{}, ErrConflict
		}
		active.Encounter.Ignite = true
		if err := SaveState(ctx, d.dependencies.State, p.Role, campaignMode, campaignAttemptKey, active); err != nil {
			return Result{}, err
		}
	case "abandon":
		if err := SaveState(ctx, d.dependencies.State, p.Role, campaignMode, campaignAttemptKey, campaignAttempt{}); err != nil {
			return Result{}, err
		}
		return ResultData(campaignAttemptStatus{Reference: active.Reference, Stage: active.Stage})
	}
	return ResultData(campaignAttemptStatus{Reference: active.Reference, Stage: active.Stage,
		Loan: active.Encounter.LoanStratagemID != 0, Ignited: active.Encounter.Ignite, Active: true})
}
