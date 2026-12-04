package sandtable

import (
	"context"
	"fmt"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

func (s *Service) contest(ctx context.Context, state *ShardState, att uint8, a *Army, def, dest uint8, at int64) (bool, bool, error) {
	defender := &state.Seats[def-1]
	fought := false
	for i := range defender.Teams {
		d := &defender.Teams[i]
		ambusher := state.Nodes[dest-1].AmbushBy == def && state.Nodes[dest-1].AmbushTeam == uint8(i+1) && state.Nodes[dest-1].AmbushUntil > at
		if d.Position != dest || (!ambusher && d.Arrival != 0 && !d.PendingCamp && !d.Occupying) || !armyAlive(d) {
			continue
		}
		s.cancelCamp(state, defender, d)
		report, err := s.fight(ctx, state, att, a, def, d, dest, 0, at)
		if err != nil {
			return false, true, err
		}
		fought = true
		if report.Replay.WinnerSide == 0 {
			if err := s.defeatHighlight(ctx, state, att, def, dest, at); err != nil {
				return false, true, err
			}
			report.Score = s.defeatScore(state, att, def, at)
			s.defeatedArmy(defender, d, at)
		} else if report.Replay.WinnerSide == 1 && !armyAlive(a) {
			if err := s.defeatHighlight(ctx, state, def, att, dest, at); err != nil {
				return false, true, err
			}
			report.Score = s.defeatScore(state, def, att, at)
			s.defeatedArmy(&state.Seats[att-1], a, at)
		}
		if err := s.repo.SaveReport(ctx, state, &report); err != nil {
			return false, true, err
		}
		if report.Replay.WinnerSide != 0 {
			return false, true, nil
		}
	}
	return true, fought, nil
}

func (s *Service) banditBattle(ctx context.Context, state *ShardState, att uint8, a *Army, dest uint8, at int64) (bool, error) {
	tile := &state.Nodes[dest-1]
	tier := tile.Bandit
	profile := s.rules.config.Bandits.Profiles[tier-1]
	var enemy Army
	if len(tile.BanditCarry) > 0 {
		enemy = Army{Units: tile.BanditCarry}
	} else {
		_, roster := s.catalog()
		enemy = s.rules.npcArmy(scaledPower(state.MedianPower, profile.Power), fmt.Sprintf("bandit:%d:%d", dest, tier), roster)
	}
	report, err := s.fight(ctx, state, att, a, 0, &enemy, dest, tier, at)
	if err != nil {
		return false, err
	}
	p := &state.Seats[att-1]
	if report.Replay.WinnerSide == 0 {
		tile.Bandit, tile.BanditCarry = 0, nil
		s.refreshGrain(p, at)
		before := p.Grain
		p.Grain = min(s.rules.config.Movement.Cap, p.Grain+profile.Grain)
		report.Grain = p.Grain - before
		report.Score = s.rules.addScore(state, att, profile.Score, min(at, state.End-1), "bandit_defeat")
		day := dayKey(time.Unix(at, 0))
		if p.BanditDay != day {
			p.BanditDay, p.RewardedBandits = day, 0
		}
		if p.RewardedBandits < s.rules.config.Bandits.Daily {
			p.RewardedBandits++
			report.Tokens = profile.Tokens
			extra := s.rules.config.Bandits.Extra
			bonus := s.rules.scroll(extra.Stratagem, extra.Effect, "chance_bonus", scrollLevel(a, extra.Stratagem))
			if rng := seasonalRand(state.Server, state.Week, state.Number, state.Sequence); rng.Float64() < min(1, max(0, extra.Base+bonus)) {
				report.Tokens += extra.Qty
			}
			p.Tokens += report.Tokens
			if p.AI == 0 {
				report.Merit = s.rules.config.Score.BanditMerit
				delivery := Delivery{MapID: state.ID, Role: p.Role, Key: fmt.Sprintf("sandtable:map:%d:bandit:%d", state.ID, state.Sequence),
					Grants: []inventory.Delta{{Asset: "sandtable_merit", Amount: report.Merit}}}
				if err := s.repo.Enqueue(ctx, delivery); err != nil {
					return false, err
				}
			}
		}
	} else {
		tile.BanditCarry = enemy.Units
		if !armyAlive(a) {
			s.defeatedArmy(p, a, at)
		}
	}
	if err := s.repo.SaveReport(ctx, state, &report); err != nil {
		return false, err
	}
	return report.Replay.WinnerSide == 0, nil
}

func (s *Service) fight(ctx context.Context, state *ShardState, att uint8, a *Army, def uint8, d *Army, node, bandit uint8, at int64) (Report, error) {
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	state.Sequence++
	weather := s.rules.weatherAt(time.Unix(at, 0))
	terrain := ""
	tile := &state.Nodes[node-1]
	kind := s.rules.Nodes[node-1].Kind
	if tile.BurnUntil > at {
		terrain = "fire"
	}
	if tile.FloodUntil > at {
		terrain = "flood"
	}
	var ambush, cut *int
	if tile.AmbushUntil > at && tile.AmbushBy != 0 {
		side := -1
		if tile.AmbushBy == att {
			side = 0
		}
		if tile.AmbushBy == def {
			side = 1
		}
		if side >= 0 {
			ambush = &side
			if side == 1 {
				s.assist(state, def, att, 3, at)
			} else if def != 0 {
				s.assist(state, att, def, 3, at)
			}
			tile.AmbushUntil, tile.AmbushBy, tile.AmbushTeam = 0, 0, 0
		}
	}
	if a.CutUntil > at {
		side := 0
		cut = &side
	}
	if d.CutUntil > at {
		side := 1
		cut = &side
	}
	attackers, defenders := battleUnits(a), battleUnits(d)
	if terrain == "fire" && tile.BurnPower > 0 {
		if tile.BurnBy == att {
			attackers = worldModifier(attackers, "fire_power", float64(tile.BurnPower)/10000)
		}
		if tile.BurnBy == def {
			defenders = worldModifier(defenders, "fire_power", float64(tile.BurnPower)/10000)
		}
	}
	tables, _ := s.catalog()
	if tables.Rules == nil {
		return Report{}, ErrLocked
	}
	seed := int64(seasonalRand(state.Server, state.Week, state.Number, state.Sequence).Uint64())
	request := battle.BattleRequest{Seed: seed, SceneType: "sandtable", Terrain: terrain, Weather: weather,
		AmbushSide: ambush, SupplyCutSide: cut, Attackers: attackers, Defenders: defenders}
	replay := battle.SimulateWithScenario(request, tables.Rules,
		battle.Scenario{SupplyCutBoth: a.CutUntil > at && d.CutUntil > at, FreshAmbush: ambush != nil,
			BanditEncounter: bandit != 0, SupplyNode: kind == Supply, Forest: kind == Forest})
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	if err := s.recordBattleActivities(ctx, state, att, def, at, replay, attackers, defenders); err != nil {
		return Report{}, err
	}
	carry(a, replay, 0)
	carry(d, replay, 1)
	return Report{At: at, Node: node, Attacker: att, Defender: def, Bandit: bandit,
		Replay: replay, Presentation: request.Presentation(tables.Version)}, ctx.Err()
}

func (s *Service) recordBattleActivities(ctx context.Context, state *ShardState, att, def uint8, at int64,
	replay battle.BattleReplay, attackers, defenders []battle.SquadUnit,
) error {
	if s.events == nil {
		return nil
	}
	type participant struct {
		role    model.Role
		side    int
		enemies []battle.SquadUnit
	}
	var players [2]participant
	if seat := &state.Seats[att-1]; seat.AI == 0 && seat.Role.RoleID > 0 {
		players[0] = participant{seat.Role, 0, defenders}
	}
	if def > 0 {
		if seat := &state.Seats[def-1]; seat.AI == 0 && seat.Role.RoleID > 0 {
			players[1] = participant{seat.Role, 1, attackers}
		}
	}
	pvp := players[0].role.RoleID > 0 && players[1].role.RoleID > 0
	if players[1].role.RoleID < players[0].role.RoleID {
		players[0], players[1] = players[1], players[0]
	}
	key := fmt.Sprintf("%d:%d", state.ID, state.Sequence)
	for _, player := range players {
		if player.role.RoleID == 0 {
			continue
		}
		var deadOnArrival int64
		for _, enemy := range player.enemies {
			if enemy.Carry != nil && enemy.Carry.HP <= 0 {
				deadOnArrival++
			}
		}
		var facts [4]model.ActivityFact
		event := model.GameEvent{ID: model.EventKey("sandtable.battle", key), At: time.Unix(at, 0),
			Activities: replay.AppendActivityFacts(facts[:0], "sandtable", player.side, pvp, deadOnArrival)}
		if def == 0 && replay.WinnerSide == 0 {
			event.ID = model.EventKey("sandtable.bandit", key)
			event.Progress = []model.ProgressFact{{Metric: "bandit_clear", Amount: 1}}
		}
		if err := s.events.RecordGameEvent(ctx, player.role, event); err != nil {
			return err
		}
	}
	return nil
}

func battleUnits(a *Army) []battle.SquadUnit {
	units := make([]battle.SquadUnit, 0, len(a.Units))
	for _, f := range a.Units {
		u := f.Unit
		u.Modifiers = f.Modifiers
		u.Carry = &battle.CarryState{HP: f.HP, Rage: f.Rage}
		units = append(units, u)
	}
	return units
}

func worldModifier(units []battle.SquadUnit, key string, value float64) []battle.SquadUnit {
	for i := range units {
		if units[i].Carry.HP <= 0 {
			continue
		}
		other := units[i].Modifiers
		units[i].Modifiers = make(map[string]float64, len(other)+1)
		for k, v := range other {
			units[i].Modifiers[k] = v
		}
		units[i].Modifiers[key] = max(value, units[i].Modifiers[key])
		break
	}
	return units
}

func carry(a *Army, replay battle.BattleReplay, side int) {
	for i := range a.Units {
		for _, v := range replay.FinalUnits {
			if v.Side == side && v.UnitID == a.Units[i].Unit.UnitID {
				a.Units[i].HP, a.Units[i].Rage = v.HP, v.Rage
				break
			}
		}
	}
}

func (s *Service) defeatScore(state *ShardState, winner, victim uint8, at int64) int64 {
	p := &state.Seats[winner-1]
	day := dayKey(time.Unix(at, 0))
	if p.DefeatDay != day || len(p.Defeats) != SeatCount {
		p.DefeatDay, p.Defeats = day, make([]uint8, SeatCount)
	}
	cfg := s.rules.config.Score.Defeat
	if p.Defeats[victim-1] >= cfg.Limit {
		return 0
	}
	p.Defeats[victim-1]++
	amount := cfg.Human
	reason := "player_defeat"
	if state.Seats[victim-1].AI != 0 {
		amount = cfg.AI
		reason = "ai_defeat"
	}
	return s.rules.addScore(state, winner, amount, min(at, state.End-1), reason)
}
