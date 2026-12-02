package pve

import (
	"context"
	"math"
	"strings"

	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
)

func campaignOutcome(outcome *Outcome) string {
	if outcome.Won {
		return "win"
	}
	if strings.HasPrefix(outcome.Replay.ResultReason, "timeout") {
		return "timeout"
	}
	return "loss"
}

func (d *campaignDungeon) rate(outcome *Outcome) (int, error) {
	if !outcome.Won {
		return 0, nil
	}
	casualties, participants := 0, 0
	for _, unit := range outcome.Replay.FinalUnits {
		if unit.Side != 0 {
			continue
		}
		participants++
		if unit.CarryState.HP <= 0 {
			casualties++
		}
	}
	if outcome.Replay.TickRateHz <= 0 || participants == 0 || outcome.Replay.TotalTicks < 0 {
		return 0, ErrConflict
	}
	if casualties == 0 && int64(outcome.Replay.TotalTicks) <= int64(outcome.Replay.TickRateHz)*int64(d.threeSeconds) {
		return 3, nil
	}
	if casualties <= d.twoCasualties {
		return 2, nil
	}
	return 1, nil
}

func (d *campaignDungeon) settleStage(ctx context.Context, p Player, c Command, outcome *Outcome) (Result, error) {
	if c.Stage < 1 || c.Stage > len(d.tables.Stages) {
		return Result{}, ErrInvalid
	}
	if c.Action == "fight" && outcome == nil {
		return Result{}, ErrConflict
	}
	stage := d.tables.Stages[c.Stage-1]
	row := campaignBattleResult{Stage: stage.ID, Outcome: "sweep"}
	stars, err := d.stars(ctx, p)
	if err != nil {
		return Result{}, err
	}
	row.BestStars = stars.Stars[c.Stage-1]
	if outcome != nil {
		row.Outcome = campaignOutcome(outcome)
		row.Stars, err = d.rate(outcome)
		if err != nil {
			return Result{}, err
		}
		if err := d.closeTutorial(ctx, p, c); err != nil {
			return Result{}, err
		}
		if !outcome.Won {
			out, err := ResultData(row)
			attachRoutineReplay(&out, outcome)
			out.recordProgress("formation_battle", 1)
			return out, err
		}
	}
	baseRewards := stage.Repeat
	mode := account.MainRepeat
	count := 1
	if c.Action == "sweep" {
		count, err = routineCount(c.Count)
		if err != nil {
			return Result{}, err
		}
	}
	if c.Stage == p.MainClears+1 && c.Action == "fight" {
		row.FirstClear = true
		baseRewards = stage.First
		mode = account.MainFirst
	} else {
		if int64(count) > math.MaxInt64/d.rules.Stamina {
			return Result{}, ErrInvalid
		}
		row.Stamina = d.rules.Stamina * int64(count)
		if row.Stamina > math.MaxInt64/d.rules.RepeatExperience {
			return Result{}, ErrInvalid
		}
		row.Experience = row.Stamina * d.rules.RepeatExperience
	}
	var xp int64
	rewards := make([]inventory.Delta, 0, len(baseRewards))
	for _, delta := range baseRewards {
		if delta.Asset == "account_exp" {
			if !row.FirstClear || delta.Amount < 0 || xp > math.MaxInt64-delta.Amount {
				return Result{}, ErrInvalid
			}
			xp += delta.Amount
			continue
		}
		rewards, err = routineRewards(rewards, []inventory.Delta{delta}, int64(count))
		if err != nil {
			return Result{}, err
		}
	}
	settlement := account.PVESettlement{Mode: mode, StaminaSpent: row.Stamina}
	if row.FirstClear {
		row.Experience = xp
		settlement.MainStage, settlement.Experience = c.Stage, xp
		if err := d.afk.switchStage(ctx, d.dependencies, p, c.Stage); err != nil {
			return Result{}, err
		}
	}
	if _, err = d.dependencies.Accounts.SettlePVE(ctx, p.Role, LedgerKey(campaignMode, c.RequestID, "progress"), settlement); err != nil {
		return Result{}, err
	}
	if row.Stars > int(row.BestStars) {
		row.BestStars = uint8(row.Stars)
		stars.Stars[c.Stage-1] = row.BestStars
		if err := SaveState(ctx, d.dependencies.State, p.Role, campaignMode, campaignStarsKey, stars); err != nil {
			return Result{}, err
		}
	}
	if len(rewards) > 0 {
		if err := d.dependencies.Assets.ApplyWithReason(ctx, p.Role, LedgerKey(campaignMode, c.RequestID, "rewards"), "pve.campaign."+c.Action, rewards); err != nil {
			return Result{}, err
		}
	}
	out, err := ResultData(row)
	out.Rewards = rewards
	attachRoutineReplay(&out, outcome)
	if c.Action == "sweep" {
		out.recordProgress("main_sweep", int64(count))
	} else {
		out.recordProgress("main_clear", 1)
		out.recordProgress("formation_battle", 1)
	}
	return out, err
}

func (d *campaignDungeon) closeTutorial(ctx context.Context, p Player, c Command) error {
	if !d.tutorialApplies(p, c.Stage) {
		return nil
	}
	active, err := d.attempt(ctx, p)
	if err != nil {
		return err
	}
	if active.Encounter == nil {
		return ErrNotFound
	}
	return SaveState(ctx, d.dependencies.State, p.Role, campaignMode, campaignAttemptKey, campaignAttempt{})
}
