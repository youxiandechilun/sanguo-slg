package imperial

import (
	"context"
	"slices"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/inventory"
)

func (s *Service) roomCommand(ctx context.Context, p account.State, w *warWeek, c Command, now time.Time) (Result, error) {
	room, err := activeRoom(w, p.LegionID, now)
	if err != nil {
		return Result{}, err
	}
	if room.Frozen {
		return Result{}, ErrLocked
	}
	e, ok := w.Entries[p.LegionID]
	if !ok || !hasParticipant(e, p.RoleID) {
		return Result{}, ErrPermission
	}
	tick := now.Unix()
	if c.Action == "camp" {
		l, roster, err := s.clan(ctx, p)
		if err != nil {
			return Result{}, err
		}
		member, ok := findMember(roster, p.RoleID)
		if !ok || member.Office < deputyRole || l.ID != p.LegionID {
			return Result{}, ErrPermission
		}
		if c.Index < 1 || s.rules.nodes[campID(c.Index)] != "camp" {
			return Result{}, ErrInvalid
		}
		if nextCamp(*room) != l.ID || occupiedCamp(*room, campID(c.Index)) {
			return Result{}, ErrConflict
		}
		room.Camp[l.ID] = campID(c.Index)
		room.PickedAt = tick
		return resultData(room.Camp)
	}
	if err := s.assignCamps(room, tick); err != nil {
		return Result{}, err
	}
	if c.Action == "deploy" {
		return s.deploy(ctx, p, room, c, tick)
	}
	team, exists := room.Teams[p.RoleID]
	if !exists {
		return Result{}, ErrLocked
	}
	cfg := s.rules.war.Final
	if c.Action == "accelerate" {
		if tick >= team.RespawnAt || team.Accelerated >= cfg.Accelerations || team.Died+cfg.Accelerated >= team.RespawnAt {
			return Result{}, ErrLocked
		}
		if err := s.move(ctx, p.Role, ledgerID("respawn", c.RequestID), "respawn", inventory.Delta{Asset: inventory.Copper, Amount: -cfg.AccelerationCost}); err != nil {
			return Result{}, err
		}
		team.RespawnAt, team.Accelerated = team.Died+cfg.Accelerated, team.Accelerated+1
		room.Teams[p.RoleID] = team
		return resultData(team)
	}
	if tick < team.RespawnAt || team.Moving != "" || team.GateTarget != "" || team.RepairAt > tick {
		return Result{}, ErrLocked
	}
	switch c.Action {
	case "march":
		if !s.rules.edges[[2]string{team.At, c.Key}] || s.rules.nodes[c.Key] == "camp" && c.Key != room.Camp[team.Legion] {
			return Result{}, ErrInvalid
		}
		if room.Phase != "final" && s.rules.nodes[c.Key] == "hall" {
			return Result{}, ErrLocked
		}
		if room.Phase == "final" {
			if s.rules.nodes[c.Key] == "gate" && room.Gates[c.Key] > 0 {
				return Result{}, ErrLocked
			}
			if c.Key == "hall" && (now.Sub(weekStart(now)) < s.rules.hall || room.Gates[team.At] > 0) {
				return Result{}, ErrLocked
			}
		}
		team.Moving, team.Arrival = c.Key, tick+cfg.Edge
		if team.At == "hall" && !s.hallOccupied(*room, team.Legion, team.Role.RoleID) {
			delete(room.Nodes, "hall")
		}
	case "equip":
		if room.Phase != "final" || team.At != room.Camp[team.Legion] || room.Tokens[team.Legion] <= 0 {
			return Result{}, ErrLocked
		}
		mach, ok := s.rules.machine(c.Key)
		if !ok {
			return Result{}, ErrInvalid
		}
		rank := 1
		if mach.ID == "ram" {
			if pos := slices.Index(room.Members, team.Legion) + room.StartRank; pos > 0 {
				for _, seed := range s.rules.war.Bracket.Seeds {
					if pos >= seed.Min && pos <= seed.Max {
						rank += seed.Ram
						break
					}
				}
			}
		}
		room.Tokens[team.Legion]--
		team.Equipment, team.EquipRank, team.Durability, team.Uses = c.Key, rank, cfg.Durability, 0
	case "hit_gate":
		if room.Phase != "final" || s.rules.nodes[c.Key] != "gate" || room.Gates[c.Key] <= 0 ||
			!s.rules.edges[[2]string{team.At, c.Key}] || !s.connected(*room, team.Legion, team.At) ||
			team.Equipment != "" && team.Durability <= 0 {
			return Result{}, ErrLocked
		}
		team.GateTarget, team.GateAt = c.Key, tick+cfg.GateAction
	case "repair":
		if team.At != room.Camp[team.Legion] || team.Equipment == "" || team.Durability >= cfg.Durability {
			return Result{}, ErrLocked
		}
		if err := s.move(ctx, p.Role, ledgerID("repair", c.RequestID), "repair", inventory.Delta{Asset: "wood", Amount: -cfg.Wood}); err != nil {
			return Result{}, err
		}
		team.RepairAt = tick + cfg.Repair
	default:
		return Result{}, ErrInvalid
	}
	room.Teams[p.RoleID] = team
	return resultData(team)
}

func (s *Service) deploy(ctx context.Context, p account.State, room *warRoom, c Command, tick int64) (Result, error) {
	camp := room.Camp[p.LegionID]
	if camp == "" {
		return Result{}, ErrLocked
	}
	if _, exists := room.Teams[p.RoleID]; exists {
		return Result{}, ErrConflict
	}
	snapshot, err := s.teams.Capture(ctx, p.Role, formation.Imperial)
	if err != nil {
		return Result{}, err
	}
	units, err := snapshot.BattleUnits(0, 0)
	if err != nil {
		return Result{}, err
	}
	research, err := load[researchState](ctx, s.repo, p.ServerID, p.LegionID, "research")
	if err != nil {
		return Result{}, err
	}
	per := make(map[string]int64)
	for _, b := range s.rules.legion.Research.Branches {
		per[b.Stat] = b.BP * int64(research[b.ID].Level)
	}
	values := make([]map[string]float64, len(units))
	for i := range units {
		units[i].Stats[battle.StatATK] *= 1 + float64(per["attack_pct"])/10000
		units[i].Stats[battle.StatDEF] *= 1 + float64(per["defense_pct"])/10000
		values[i] = units[i].Modifiers
	}
	team := warTeam{Role: p.Role, Legion: p.LegionID, Units: units, Conditions: values, Version: snapshot.Source.CatalogVersion, At: camp, GateBonus: per["gate_damage_pct"]}
	room.Teams[p.RoleID] = team
	return resultData(team)
}

func nextCamp(room warRoom) int64 {
	for _, id := range room.Members {
		if room.Camp[id] == "" {
			return id
		}
	}
	return 0
}

func occupiedCamp(room warRoom, camp string) bool {
	for _, assigned := range room.Camp {
		if assigned == camp {
			return true
		}
	}
	return false
}

func (s *Service) assignCamps(room *warRoom, now int64) error {
	timeout := s.rules.war.Qualification.CampTimeout
	for id := nextCamp(*room); id > 0 && (room.Phase != "final" || now-room.PickedAt >= timeout); id = nextCamp(*room) {
		best, spacing := "", -1
		for i := 1; i <= s.rules.war.Qualification.RoomCapacity; i++ {
			camp := campID(i)
			if occupiedCamp(*room, camp) {
				continue
			}
			nearest := len(s.rules.nodes)
			for _, other := range room.Camp {
				nearest = min(nearest, s.distance(camp, other))
			}
			if nearest > spacing {
				best, spacing = camp, nearest
			}
		}
		if best == "" {
			return ErrConflict
		}
		room.Camp[id] = best
		room.PickedAt += timeout
	}
	return nil
}

func (s *Service) distance(from, to string) int {
	d := map[string]int{from: 0}
	queue := []string{from}
	for i := 0; i < len(queue); i++ {
		x := queue[i]
		if x == to {
			return d[x]
		}
		for edge := range s.rules.edges {
			if edge[0] != x {
				continue
			}
			if _, seen := d[edge[1]]; seen {
				continue
			}
			d[edge[1]] = d[x] + 1
			queue = append(queue, edge[1])
		}
	}
	return len(s.rules.nodes)
}

func (s *Service) connected(room warRoom, legion int64, to string) bool {
	camp := room.Camp[legion]
	if to == camp {
		return true
	}
	if to == "" || camp == "" {
		return false
	}
	seen := map[string]bool{camp: true}
	queue := []string{camp}
	for i := 0; i < len(queue); i++ {
		for edge := range s.rules.edges {
			if edge[0] != queue[i] || seen[edge[1]] || room.Nodes[edge[1]].Legion != legion {
				continue
			}
			if edge[1] == to {
				return true
			}
			seen[edge[1]] = true
			queue = append(queue, edge[1])
		}
	}
	return false
}

func (r *Rules) machine(id string) (equipment, bool) {
	for _, row := range r.war.Final.Equipment {
		if row.ID == id {
			return row, true
		}
	}
	return equipment{}, false
}
