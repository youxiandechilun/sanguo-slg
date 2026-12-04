package imperial

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/model"
)

func (s *Service) advanceRoom(ctx context.Context, room *warRoom, now int64) error {
	if now < room.Start || room.Frozen {
		return nil
	}
	now = min(now, room.End)
	if err := s.assignCamps(room, now); err != nil {
		return err
	}
	var due []struct {
		id, at int64
		gate   bool
	}
	for id, t := range room.Teams {
		if t.RepairAt > 0 && t.RepairAt <= now {
			t.RepairAt, t.Durability, t.Uses = 0, s.rules.war.Final.Durability, 0
			room.Teams[id] = t
		}
		if t.Moving != "" && t.Arrival <= now {
			due = append(due, struct {
				id, at int64
				gate   bool
			}{id, t.Arrival, false})
		}
		if t.GateTarget != "" && t.GateAt <= now {
			due = append(due, struct {
				id, at int64
				gate   bool
			}{id, t.GateAt, true})
		}
	}
	sort.Slice(due, func(i, j int) bool {
		if due[i].at != due[j].at {
			return due[i].at < due[j].at
		}
		return due[i].id < due[j].id
	})
	for _, event := range due {
		if event.at >= room.End {
			continue
		}
		s.scoreRoom(room, event.at)
		if room.Frozen {
			return nil
		}
		team := room.Teams[event.id]
		if event.gate && team.GateTarget != "" {
			s.damageGate(room, team, event.at)
		} else if !event.gate && team.Moving != "" {
			if err := s.arrive(ctx, room, team, event.at); err != nil {
				return err
			}
		}
	}
	s.scoreRoom(room, now)
	if now >= room.End {
		room.Frozen = true
	}
	return nil
}

func (s *Service) scoreRoom(room *warRoom, at int64) {
	if room.Phase == "final" {
		hallAt := room.Start + int64((s.rules.hall-s.rules.gate)/time.Second)
		if at >= hallAt {
			all := true
			for _, hp := range room.Gates {
				all = all && hp > 0
			}
			if all {
				name := ""
				var lowest int64
				for key, hp := range room.Gates {
					if name == "" || hp < lowest || hp == lowest && key < name {
						name, lowest = key, hp
					}
				}
				room.Gates[name] = 0
			}
		}
		held := room.Nodes["hall"]
		if held.Legion <= 0 {
			return
		}
		from := max(held.Since+s.rules.war.Final.HallClaim, held.Counted)
		if at <= from {
			return
		}
		points := s.rules.war.Final.HallPoints
		score := room.Scores[held.Legion]
		seconds := min(at-from, (s.rules.war.Final.Win-score.Points+points-1)/points)
		score.Points += seconds * points
		score.HallSeconds += seconds
		room.Scores[held.Legion] = score
		held.Counted = from + seconds
		room.Nodes["hall"] = held
		for _, t := range room.Teams {
			if t.Legion == held.Legion && t.At == "hall" && t.Moving == "" && t.RespawnAt <= from {
				c := room.Contributions[t.Role.RoleID]
				was := c.Hall / s.rules.war.Final.Contribution.HallSeconds
				c.Hall += seconds
				room.Contributions[t.Role.RoleID] = c
				s.addContribution(room, t, c.Hall/s.rules.war.Final.Contribution.HallSeconds-was, held.Counted)
			}
		}
		if score.Points >= s.rules.war.Final.Win {
			room.Winner, room.Frozen = held.Legion, true
		}
		return
	}
	cfg := s.rules.war.Bracket.Score
	for node, held := range room.Nodes {
		var award int64
		switch s.rules.nodes[node] {
		case "forest":
			award = cfg.Outpost
		case "supply":
			award = cfg.Supply
		case "gate":
			award = cfg.Gate
		}
		when := max(held.Counted, held.Since)
		periods := (at - when) / cfg.Tick
		if award <= 0 || periods <= 0 {
			continue
		}
		score := room.Scores[held.Legion]
		score.Points += periods * award
		room.Scores[held.Legion] = score
		held.Counted = when + periods*cfg.Tick
		room.Nodes[node] = held
	}
}

func (s *Service) damageGate(room *warRoom, t warTeam, at int64) {
	key := t.GateTarget
	t.GateAt, t.GateTarget = 0, ""
	defer func() { room.Teams[t.Role.RoleID] = t }()
	if room.Gates[key] <= 0 || !s.connected(*room, t.Legion, t.At) {
		return
	}
	cfg := s.rules.war.Final
	factor := 1.0
	if m, ok := s.rules.machine(t.Equipment); ok && len(m.Ram) > 0 && t.Durability > 0 {
		factor = m.Ram[min(len(m.Ram), t.EquipRank)-1]
	}
	damage := int64(math.Floor(float64(cfg.GateHit) * factor * (1 + float64(t.GateBonus)/10000)))
	t.Uses++
	if t.Equipment != "" && t.Uses%cfg.Attacks == 0 {
		t.Durability = max(0, t.Durability-cfg.Wear)
	}
	applied := min(room.Gates[key], damage)
	room.Gates[key] -= applied
	score := room.Scores[t.Legion]
	score.GateDamage += applied
	room.Scores[t.Legion] = score
	c := room.Contributions[t.Role.RoleID]
	unit := max(1, cfg.GateHP*cfg.Contribution.GateFraction/10000)
	hits := (c.GateDamage+applied)/unit - c.GateDamage/unit
	c.GateDamage += applied
	room.Contributions[t.Role.RoleID] = c
	bonus := hits * cfg.Contribution.GateHit
	if room.Gates[key] == 0 {
		bonus += cfg.GateBreak
	}
	s.addContribution(room, t, bonus, at)
}

func (s *Service) addContribution(room *warRoom, t warTeam, points, at int64) {
	if points <= 0 {
		return
	}
	c := room.Contributions[t.Role.RoleID]
	c.Role = t.Role
	c.Points += points
	c.Reached = at
	room.Contributions[t.Role.RoleID] = c
}

func (s *Service) arrive(ctx context.Context, room *warRoom, t warTeam, at int64) error {
	target := t.Moving
	t.Arrival, t.Moving = 0, ""
	lost := false
	for {
		var opponent warTeam
		for _, other := range room.Teams {
			if other.At == target && other.Moving == "" && other.Legion != t.Legion && other.RespawnAt <= at && (opponent.Role.RoleID == 0 || other.Role.RoleID < opponent.Role.RoleID) {
				opponent = other
			}
		}
		if opponent.Role.RoleID == 0 {
			break
		}
		wall := s.rules.gateDefense(*room, target, opponent.Legion)
		victory, err := s.roomFight(ctx, t, opponent, at, room, target, wall)
		if err != nil {
			return err
		}
		if !victory {
			s.fall(room, &t, at)
			s.defeat(room, opponent, t, at, true)
			lost = true
			break
		}
		s.fall(room, &opponent, at)
		room.Teams[opponent.Role.RoleID] = opponent
		s.defeat(room, t, opponent, at, false)
	}
	if !lost {
		if t.At == "hall" && !s.hallOccupied(*room, t.Legion, t.Role.RoleID) {
			delete(room.Nodes, "hall")
		}
		t.At = target
		h := room.Nodes[target]
		if h.Legion != t.Legion && s.rules.nodes[target] != "camp" {
			before := s.suppliedEnemies(*room, h.Legion, target)
			room.Nodes[target] = holding{Legion: t.Legion, Since: at, Counted: at}
			if room.Phase == "final" && s.rules.nodes[target] == "supply" {
				s.creditSupplyCut(room, t, before, at, target)
			}
			if room.Phase != "final" {
				switch s.rules.nodes[target] {
				case "forest", "supply", "gate":
					key := fmt.Sprintf("%d:%s", t.Legion, target)
					if !room.First[key] {
						row := room.Scores[t.Legion]
						row.Points += s.rules.war.Bracket.Score.First
						row.Different++
						room.Scores[t.Legion] = row
						room.First[key] = true
					}
				}
			}
		}
	}
	room.Teams[t.Role.RoleID] = t
	return nil
}

func (s *Service) hallOccupied(room warRoom, legion, except int64) bool {
	for _, t := range room.Teams {
		if t.Role.RoleID != except && t.Legion == legion && t.At == "hall" && t.Moving == "" {
			return true
		}
	}
	return false
}

func (s *Service) fall(room *warRoom, t *warTeam, at int64) {
	if t.At == "hall" && !s.hallOccupied(*room, t.Legion, t.Role.RoleID) {
		delete(room.Nodes, "hall")
	}
	t.At, t.Died, t.RespawnAt = room.Camp[t.Legion], at, at+s.rules.war.Final.Respawn
	t.Moving, t.GateTarget, t.Arrival, t.GateAt = "", "", 0, 0
}

func (s *Service) defeat(room *warRoom, winner, loser warTeam, at int64, defended bool) {
	key := fmt.Sprintf("win:%d:%d", winner.Role.RoleID, loser.Role.RoleID)
	if room.Phase == "final" {
		if !defended || room.Cooldowns[key] > at {
			return
		}
		room.Cooldowns[key] = at + s.rules.war.Final.Contribution.Cooldown
		s.addContribution(room, winner, s.rules.war.Final.Contribution.Defense, at)
	} else {
		if room.Cooldowns[key] >= int64(s.rules.war.Bracket.Score.Repeat) {
			return
		}
		room.Cooldowns[key]++
		row := room.Scores[winner.Legion]
		row.Points += s.rules.war.Bracket.Score.Defeat
		room.Scores[winner.Legion] = row
	}
}

func (s *Service) suppliedEnemies(room warRoom, legion int64, target string) []warTeam {
	if room.Phase != "final" || legion == 0 || s.rules.nodes[target] != "supply" {
		return nil
	}
	var rows []warTeam
	for _, t := range room.Teams {
		if t.Legion == legion && t.At != target && t.At != room.Camp[legion] && s.connected(room, legion, t.At) {
			rows = append(rows, t)
		}
	}
	return rows
}

func (s *Service) creditSupplyCut(room *warRoom, actor warTeam, before []warTeam, at int64, target string) {
	for _, old := range before {
		if s.connected(*room, old.Legion, old.At) {
			continue
		}
		key := fmt.Sprintf("supply:%d:%d:%s", actor.Role.RoleID, old.Role.RoleID, target)
		if room.Cooldowns[key] > at {
			continue
		}
		room.Cooldowns[key] = at + s.rules.war.Final.Contribution.Cooldown
		s.addContribution(room, actor, s.rules.war.Final.Contribution.Cut, at)
	}
}

// gateDefense is the fortification surface for a troop battle. The node must
// be held by the defending legion and belong to an intact gate's frontline.
func (r *Rules) gateDefense(room warRoom, node string, defender int64) bool {
	if room.Phase != "final" || defender <= 0 || room.Nodes[node].Legion != defender {
		return false
	}
	if kind := r.nodes[node]; kind == "hall" || kind == "camp" {
		return false
	}
	if room.Gates[node] > 0 {
		return true
	}
	for gate, hp := range room.Gates {
		if hp > 0 && r.edges[[2]string{node, gate}] {
			return true
		}
	}
	return false
}

func (s *Service) roomFight(ctx context.Context, a, b warTeam, at int64, room *warRoom, node string, wall bool) (bool, error) {
	version, rules := s.source()
	if rules == nil || version != "" && (a.Version != version || b.Version != version) {
		return false, ErrConflict
	}
	attack, defense := s.rules.roomForces(a, b, wall)
	replay := battle.SimulateWithRules(battle.BattleRequest{Seed: at ^ a.Role.RoleID ^ b.Role.RoleID ^ int64(room.Index), SceneType: "imperial", Attackers: attack, Defenders: defense}, rules)
	key := fmt.Sprintf("%s:%d:%d:%d:%d:%d", room.Phase, room.Start, room.Index, at, a.Role.RoleID, b.Role.RoleID)
	id := model.EventKey("imperial.battle", key)
	if version == "" {
		version = a.Version
	}
	report := createBattleReport(a, b, room, node, version, at, attack, defense, replay)
	if err := s.repo.SaveBattleReport(ctx, id, report); err != nil {
		return false, err
	}
	if s.events != nil {
		roles, sides := [2]model.Role{a.Role, b.Role}, [2]int{0, 1}
		if a.Role.RoleID > b.Role.RoleID {
			roles[0], roles[1], sides[0], sides[1] = roles[1], roles[0], sides[1], sides[0]
		}
		for i, role := range roles {
			var facts [4]model.ActivityFact
			event := model.GameEvent{ID: id, At: time.Unix(at, 0), Activities: replay.AppendActivityFacts(facts[:0], "imperial", sides[i], true, 0)}
			if err := s.events.RecordGameEvent(ctx, role, event); err != nil {
				return false, err
			}
		}
	}
	return replay.WinnerSide == 0, nil
}

func (r *Rules) roomForces(a, b warTeam, wall bool) ([]battle.SquadUnit, []battle.SquadUnit) {
	forces := func(t warTeam, side int) []battle.SquadUnit {
		out := slices.Clone(t.Units)
		for i := range out {
			u := &out[i]
			u.Side = side
			u.UnitID = strconv.FormatInt(t.Role.RoleID, 10) + ":" + u.UnitID
			if i < len(t.Conditions) {
				u.Modifiers = t.Conditions[i]
			}
		}
		return out
	}
	attack, defense := forces(a, 0), forces(b, 1)
	m, equipped := r.machine(a.Equipment)
	if !equipped || a.Durability <= 0 || a.EquipRank <= 0 {
		return attack, defense
	}
	if len(m.Catapult) > 0 {
		factor := 1 - float64(m.Catapult[min(a.EquipRank, len(m.Catapult))-1])/10000
		for i := range defense {
			defense[i].Stats[battle.StatHP] = max(1, defense[i].Stats[battle.StatHP]*factor)
		}
	}
	if wall && len(m.Tower) > 0 {
		factor := 1 - float64(m.Tower[min(a.EquipRank, len(m.Tower))-1])/10000
		for i := range defense {
			defense[i].Stats[battle.StatDEF] *= factor
		}
	}
	if len(m.Crossbow) > 0 && (b.Equipment == "ram" || b.Equipment == "") {
		factor := float64(m.Crossbow[min(a.EquipRank, len(m.Crossbow))-1]) / 10000
		for i := range attack {
			attack[i].Stats[battle.StatATK] *= factor
		}
	}
	return attack, defense
}
