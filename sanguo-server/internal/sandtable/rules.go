package sandtable

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/gamedata"
)

func dayKey(at time.Time) int {
	y, m, d := at.In(clock.Location()).Date()
	return y*10000 + int(m)*100 + d
}
func (r *Rules) Window(at time.Time) Window {
	monday := clock.WeekStart(at)
	return Window{Open: monday.Add(r.open), Close: monday.Add(r.close), Start: monday.Add(r.start), End: monday.Add(r.end), Week: dayKey(monday)}
}
func (r *Rules) phaseAt(w Window, at time.Time) Phase {
	if !at.Before(w.End) {
		return Finished
	}
	if at.Before(w.Close) {
		return Registration
	}
	if at.Before(w.Start) {
		return Preparing
	}
	return r.stage(w.Start.Unix(), at.Unix()).State
}
func (r *Rules) stage(start, at int64) stageRule {
	hour := (at - start) / 3600
	for i := len(r.stages) - 1; i >= 0; i-- {
		if hour >= int64(r.stages[i].Hour) {
			return r.stages[i]
		}
	}
	return r.stages[0]
}
func (r *Rules) abandoned(node uint8, start, at int64) bool {
	if r.Nodes[node-1].Kind != Spawn {
		return false
	}
	return at >= start+int64(r.stages[2].Hour)*3600 || (node%2 == 1 && at >= start+int64(r.stages[1].Hour)*3600)
}
func (r *Rules) weatherAt(at time.Time) string {
	period := r.config.Weather.Period * 3600
	index := (at.Unix() - clock.WeekStart(at).Unix()) / period
	return r.config.Weather.Cycle[index%int64(len(r.config.Weather.Cycle))]
}
func (r *Rules) forecast(at time.Time) []WeatherWindow {
	period := r.config.Weather.Period * 3600
	start := clock.WeekStart(at).Unix()
	first := start + ((at.Unix()-start)/period)*period
	end := at.Unix() + r.config.Weather.Forecast*3600
	result := make([]WeatherWindow, 0, r.config.Weather.Forecast/r.config.Weather.Period+1)
	for from := first; from < end; from += period {
		f := time.Unix(from, 0).In(clock.Location())
		result = append(result, WeatherWindow{From: f, Until: time.Unix(min(end, from+period), 0).In(clock.Location()), Weather: r.weatherAt(f)})
	}
	return result
}

func (r *Rules) warning(w Window, now int64) *time.Time {
	for _, row := range r.stages[1:3] {
		at := w.Start.Add(time.Duration(row.Hour) * time.Hour)
		if now >= at.Unix()-r.config.Exile.Warn*60 && now < at.Unix() {
			return &at
		}
	}
	return nil
}

func seasonalRand(server int64, week, shard int, event int64) *rand.Rand {
	return rand.New(rand.NewPCG(uint64(server)<<32^uint64(week), uint64(shard)<<32^uint64(event)))
}

func (r *Rules) aiCounts(bots int) (counts [4]int) {
	var remainder [4]int
	assigned := 0
	for i, row := range r.config.AI.Profiles {
		n := bots * row.Weight
		counts[i], remainder[i] = n/100, n%100
		assigned += counts[i]
	}
	for left := bots - assigned; left > 0; left-- {
		best := 0
		for j := 1; j < len(remainder); j++ {
			if remainder[j] > remainder[best] {
				best = j
			}
		}
		counts[best]++
		remainder[best] = -1
	}
	if cap := r.config.AI.Profiles[3].Cap; cap > 0 && counts[3] > cap {
		counts[2] += counts[3] - cap
		counts[3] = cap
	}
	return counts
}

func fighterMax(stat float64) int64 {
	if stat >= float64(math.MaxInt64) {
		return math.MaxInt64
	}
	if stat <= 0 || math.IsNaN(stat) {
		return 1
	}
	return max(1, int64(math.Round(stat)))
}
func scaledPower(power int64, factor float64) int64 { return fighterMax(float64(power) * factor) }

func (r *Rules) npcArmy(power int64, prefix string, generals map[int]gamedata.GeneralCfg) Army {
	army := Army{Units: make([]Fighter, 0, len(r.npc.Generals))}
	part := float64(power) / float64(len(r.npc.Generals))
	for i, id := range r.npc.Generals {
		g := generals[id]
		troop := r.npc.Troops[i]
		slot := r.npc.Slots[i]
		coef := r.npc.Scale[troop]
		var stats battle.StatBlock
		stats[battle.StatHP] = float64(fighterMax(part * r.npc.Budget[0] * coef[0]))
		stats[battle.StatATK] = float64(fighterMax(part * r.npc.Budget[1] * coef[1]))
		stats[battle.StatDEF] = float64(fighterMax(part * r.npc.Budget[2] * coef[2]))
		stats[battle.StatSPD] = max(1.0, g.BaseSPD)
		stats[battle.StatCritDmg] = 1.5
		army.Units = append(army.Units, Fighter{Unit: battle.SquadUnit{UnitID: fmt.Sprintf("%s:%d", prefix, i), GeneralID: id, Name: g.Name,
			Troop: troop, Row: slot / 4, Col: slot % 4, Level: 1, PassiveLevel: 1, UltLevel: 1, Stats: stats}, HP: fighterMax(stats[battle.StatHP])})
	}
	return army
}

func (r *Rules) newMap(key MapKey, w Window, tickets []Ticket, generals map[int]gamedata.GeneralCfg) *ShardState {
	state := &ShardState{Server: key.Server, Week: key.Week, Number: key.Number, Start: w.Start.Unix(), End: w.End.Unix(), Now: w.Start.Unix()}
	state.NextAI, state.NextBandits, state.NextHazard = state.Start+r.config.AI.Interval, state.Start, state.Start+60
	rng := seasonalRand(key.Server, key.Week, key.Number, 0)
	var spawns [SeatCount]uint8
	copy(spawns[:], r.Spawns)
	rng.Shuffle(len(spawns), func(i, j int) { spawns[i], spawns[j] = spawns[j], spawns[i] })
	var values [SeatCount]int64
	for i, t := range tickets {
		state.Seats[i] = Seat{Role: t.Signup.Role, Name: t.Signup.Name, Power: t.Signup.Power, Teams: t.Signup.Teams}
		values[i] = t.Signup.Power
	}
	valuesView := values[:len(tickets)]
	sort.Slice(valuesView, func(i, j int) bool { return valuesView[i] < valuesView[j] })
	middle := len(valuesView) / 2
	state.MedianPower = valuesView[middle]
	if len(valuesView)%2 == 0 {
		lo, hi := valuesView[middle-1], valuesView[middle]
		state.MedianPower = lo + (hi-lo)/2
	}
	index := len(tickets)
	for i, count := range r.aiCounts(SeatCount - len(tickets)) {
		profile := r.config.AI.Profiles[i]
		for j := 0; j < count; j++ {
			power := scaledPower(state.MedianPower, profile.Min+(profile.Max-profile.Min)*rng.Float64())
			seat := &state.Seats[index]
			seat.AI, seat.Power = uint8(i+1), power
			seat.Name = fmt.Sprintf("AI %s · %d", profile.ID, index+1)
			seat.Teams[0] = r.npcArmy(power, fmt.Sprintf("ai:%d", index+1), generals)
			index++
		}
	}
	for i := range state.Seats {
		seat := &state.Seats[i]
		seat.Base = spawns[i]
		seat.Grain, seat.LastGrain = r.config.Movement.Start, state.Start
		for j := range seat.Teams {
			if len(seat.Teams[j].Units) > 0 {
				seat.Teams[j].Position, seat.Teams[j].LastSafe, seat.Teams[j].Connected = seat.Base, seat.Base, true
				seat.Teams[j].EnteredAt = state.Start
			}
		}
		state.Nodes[seat.Base-1] = NodeState{Owner: uint8(i + 1), CapturedAt: state.Start, HoldAt: state.Start + r.config.Score.HoldSeconds}
	}
	return state
}

func standings(state *ShardState, minimum int64) []Standing {
	out := make([]Standing, 0, SeatCount)
	for _, p := range state.Seats {
		if p.AI != 0 || p.Score < minimum || p.Role.RoleID <= 0 {
			continue
		}
		out = append(out, Standing{OriginServerID: p.Role.OriginServerID, RoleID: p.Role.RoleID, Name: p.Name, Score: p.Score, ThroneSeconds: p.ThroneSeconds, Reached: p.Reached})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if a.ThroneSeconds != b.ThroneSeconds {
			return a.ThroneSeconds > b.ThroneSeconds
		}
		if a.Reached != b.Reached {
			return a.Reached < b.Reached
		}
		return a.RoleID < b.RoleID
	})
	for i := range out {
		out[i].Rank = i + 1
	}
	return out
}

func (r *Rules) rankGrants(rank int) []inventory.Delta {
	for _, row := range r.config.Score.Ranks {
		if rank >= row.Min && rank <= row.Max {
			return []inventory.Delta{{Asset: "sandtable_merit", Amount: row.Merit}, {Asset: "merit_badge", Amount: row.Badge}}
		}
	}
	return nil
}

func (r *Rules) addScore(state *ShardState, seat uint8, amount, at int64, reason string) int64 {
	if seat == 0 || amount <= 0 {
		return 0
	}
	p := &state.Seats[seat-1]
	if p.Eliminated {
		return 0
	}
	multiplier := r.stage(state.Start, at).Mult
	if multiplier <= 0 {
		return 0
	}
	amount = min(amount, math.MaxInt64/multiplier) * multiplier
	amount = min(amount, math.MaxInt64-p.Score)
	p.Score += amount
	p.Reached = at
	if state.captureWorld && amount > 0 && p.AI == 0 && p.Role.RoleID > 0 {
		state.ScoreFactSequence++
		state.worldScores = append(state.worldScores, worldScore{Seat: seat, Reason: reason, Points: amount, At: at, Sequence: state.ScoreFactSequence})
	}
	return amount
}
