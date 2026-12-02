package imperial

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/model"
)

type registration struct {
	Legion   int64
	Signed   int64
	Seed     int
	Roster   []model.Role
	Excluded map[int64]bool `json:",omitempty"`
}

type warScore struct {
	Points      int64
	GateDamage  int64
	Different   int
	HallSeconds int64
}

type contribution struct {
	Role       model.Role
	Points     int64
	Reached    int64
	Hall       int64
	GateDamage int64
}

type warTeam struct {
	Role        model.Role
	Legion      int64
	Units       []battle.SquadUnit
	Conditions  []map[string]float64
	Version     string
	At, Moving  string
	Arrival     int64
	RespawnAt   int64
	Died        int64
	Accelerated int
	Equipment   string
	EquipRank   int
	Durability  int
	Uses        int
	RepairAt    int64
	NextHit     int64
	GateAt      int64
	GateTarget  string
	GateBonus   int64
}

type holding struct {
	Legion  int64
	Since   int64
	Counted int64
}

type warRoom struct {
	Index, StartRank     int
	Members              []int64
	Phase                string
	Start, End, PickedAt int64
	Camp                 map[int64]string
	Teams                map[int64]warTeam
	Nodes                map[string]holding
	Scores               map[int64]warScore
	Gates                map[string]int64
	Tokens               map[int64]int
	Contributions        map[int64]contribution
	First                map[string]bool
	Cooldowns            map[string]int64
	Winner               int64
	Frozen               bool
}

type ballot struct {
	Role     model.Role
	Spent    int64
	ByLegion map[int64]int64
}

type auctionLot struct {
	ID    string
	Buyer model.Role
	Price int64
	Done  bool
}

type auctionHouse struct {
	Legion   int64
	Eligible []contribution
	Lots     []auctionLot
}

type warWeek struct {
	Week                    int
	Entries                 map[int64]registration
	Represented             map[int64]int64 `json:",omitempty"`
	Friday, Saturday, Final []warRoom
	Ranked                  []int64
	Votes                   map[int64]ballot
	Odds                    map[int64]int64
	Auction                 map[int64]auctionHouse
	Settled                 bool
	AuctionDone             bool
}

func (s *Service) loadWar(ctx context.Context, server int64, now time.Time) (warWeek, error) {
	week := gameDay(weekStart(now))
	w, err := load[warWeek](ctx, s.repo, server, 0, dayKey("war", week))
	if err != nil {
		return w, err
	}
	if w.Week == 0 {
		w = warWeek{Week: week, Entries: make(map[int64]registration), Votes: make(map[int64]ballot), Auction: make(map[int64]auctionHouse)}
	}
	return w, nil
}

func (s *Service) saveWar(ctx context.Context, server int64, w warWeek) error {
	return store(ctx, s.repo, server, 0, dayKey("war", w.Week), w)
}

func hasParticipant(entry registration, id int64) bool {
	return !entry.Excluded[id] && inRoster(entry, id)
}

func inRoster(entry registration, id int64) bool {
	return slices.ContainsFunc(entry.Roster, func(r model.Role) bool { return r.RoleID == id })
}

func createRoom(registrants []int64, index, first int, phase string, start, end int64, cfg finalRules) warRoom {
	return warRoom{Index: index, StartRank: first, Members: registrants, Phase: phase, Start: start, End: end, PickedAt: start,
		Camp: make(map[int64]string), Teams: make(map[int64]warTeam), Nodes: make(map[string]holding),
		Scores: make(map[int64]warScore), Gates: make(map[string]int64), Tokens: make(map[int64]int),
		Contributions: make(map[int64]contribution), First: make(map[string]bool), Cooldowns: make(map[string]int64)}
}

func (r *Rules) newRoom(ids []int64, index, first int, phase string, start, end int64) warRoom {
	out := createRoom(ids, index, first, phase, start, end, r.war.Final)
	if phase == "final" {
		for id, kind := range r.nodes {
			if kind == "gate" {
				out.Gates[id] = r.war.Final.GateHP
			}
		}
		for _, lid := range ids {
			tokens := r.war.Final.Tokens
			for _, band := range r.war.Bracket.Seeds {
				pos := slices.Index(ids, lid) + first
				if pos >= band.Min && pos <= band.Max {
					tokens += band.Tokens
					break
				}
			}
			out.Tokens[lid] = tokens
		}
	}
	return out
}

func seeded(w warWeek) []int64 {
	out := make([]registration, 0, len(w.Entries))
	for _, e := range w.Entries {
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b registration) int {
		if a.Signed != b.Signed {
			return compare(a.Signed, b.Signed)
		}
		return compare(a.Legion, b.Legion)
	})
	ids := make([]int64, len(out))
	for i, e := range out {
		ids[i] = e.Legion
	}
	return ids
}

func compare(a, b int64) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func seedRank(w warWeek, id int64) int {
	if e := w.Entries[id]; e.Seed > 0 {
		return e.Seed
	}
	return len(w.Entries) + 1
}

func rankRoom(w warWeek, r warRoom, final bool) []int64 {
	out := slices.Clone(r.Members)
	slices.SortFunc(out, func(a, b int64) int {
		av, bv := r.Scores[a], r.Scores[b]
		if r.Winner != 0 && (a == r.Winner || b == r.Winner) {
			if a == r.Winner {
				return -1
			}
			return 1
		}
		if av.Points != bv.Points {
			return compare(bv.Points, av.Points)
		}
		if final && av.GateDamage != bv.GateDamage {
			return compare(bv.GateDamage, av.GateDamage)
		}
		if !final && av.Different != bv.Different {
			return bv.Different - av.Different
		}
		if gap := seedRank(w, a) - seedRank(w, b); gap != 0 {
			return gap
		}
		return compare(a, b)
	})
	return out
}

func (s *Service) maybeBracket(w *warWeek, now time.Time) {
	start := weekStart(now)
	first := s.rules.windows["qualification"]
	second := s.rules.windows["semifinal"]
	offset := now.Sub(start)
	cfg := s.rules.war.Bracket
	if len(w.Entries) == 0 {
		return
	}
	build := func(ids []int64, index, firstRank int, kind string, a, b time.Duration) warRoom {
		return s.rules.newRoom(ids, index, firstRank, kind, start.Add(a).Unix(), start.Add(b).Unix())
	}
	if len(w.Friday) == 0 && offset >= first[0] {
		order := seeded(*w)
		for i, id := range order {
			x := w.Entries[id]
			x.Seed = i + 1
			w.Entries[id] = x
		}
		capacity := s.rules.war.Qualification.RoomCapacity
		rooms := make([][]int64, (len(order)+capacity-1)/capacity)
		for i, id := range order {
			at := i % len(rooms)
			if i/len(rooms)%2 != 0 {
				at = len(rooms) - 1 - at
			}
			rooms[at] = append(rooms[at], id)
		}
		for i, ids := range rooms {
			w.Friday = append(w.Friday, build(ids, i, 0, "friday", first[0], first[1]))
		}
	}
	if len(w.Saturday) == 0 && offset >= second[0] && len(w.Friday) > 0 {
		order := rankQualifier(*w)
		for i, id := range order {
			x := w.Entries[id]
			x.Seed = i + 1
			w.Entries[id] = x
		}
		if len(order) <= cfg.Final {
			w.Saturday = append(w.Saturday, build(order, 0, 0, "saturday", second[0], second[1]))
		} else {
			for i := 0; i < cfg.Final; i++ {
				members := []int64{order[i]}
				if other := cfg.Semifinal - i - 1; other < len(order) {
					members = append(members, order[other])
				}
				w.Saturday = append(w.Saturday, build(members, i, 0, "saturday", second[0], second[1]))
			}
		}
	}
	if len(w.Final) == 0 && offset >= second[1] && len(w.Saturday) > 0 {
		order := finalOrder(*w, cfg.Final, cfg.Semifinal)
		w.Ranked = slices.Clone(order)
		firstRank := 1
		for i, ids := range finalGroups(order, cfg.Final, cfg.Secondary) {
			w.Final = append(w.Final, build(ids, i, firstRank, "final", s.rules.gate, s.rules.end))
			firstRank += len(ids)
		}
	}
}

func rankQualifier(w warWeek) []int64 {
	rooms := make([][]int64, len(w.Friday))
	for i, ro := range w.Friday {
		rooms[i] = rankRoom(w, ro, false)
	}
	out := make([]int64, 0, len(w.Entries))
	for depth := 0; len(out) < len(w.Entries); depth++ {
		type candidate struct {
			id    int64
			score warScore
		}
		var band []candidate
		for i, room := range rooms {
			if depth < len(room) {
				id := room[depth]
				band = append(band, candidate{id, w.Friday[i].Scores[id]})
			}
		}
		if len(band) == 0 {
			break
		}
		slices.SortFunc(band, func(a, b candidate) int {
			if a.score.Points != b.score.Points {
				return compare(b.score.Points, a.score.Points)
			}
			if a.score.Different != b.score.Different {
				return b.score.Different - a.score.Different
			}
			return seedRank(w, a.id) - seedRank(w, b.id)
		})
		for _, row := range band {
			out = append(out, row.id)
		}
	}
	return out
}

func finalOrder(w warWeek, final, semifinal int) []int64 {
	seeds := seeded(w)
	slices.SortFunc(seeds, func(a, b int64) int { return seedRank(w, a) - seedRank(w, b) })
	if len(seeds) <= final {
		combined := w.Saturday[0]
		combined.Scores = maps.Clone(combined.Scores)
		for id, score := range w.Friday[0].Scores {
			r := combined.Scores[id]
			r.Points += score.Points
			r.Different += score.Different
			combined.Scores[id] = r
		}
		return rankRoom(w, combined, false)
	}
	winners := make([]int64, 0, final)
	losers := make([]int64, 0, final)
	for _, room := range w.Saturday {
		rank := rankRoom(w, room, false)
		if len(rank) > 0 {
			winners = append(winners, rank[0])
		}
		if len(rank) > 1 {
			losers = append(losers, rank[1])
		}
	}
	bySeed := func(a, b int64) int { return seedRank(w, a) - seedRank(w, b) }
	slices.SortFunc(winners, bySeed)
	slices.SortFunc(losers, bySeed)
	out := append(winners, losers...)
	return append(out, seeds[min(semifinal, len(seeds)):]...)
}

func finalGroups(order []int64, primary, other int) [][]int64 {
	if len(order) <= primary {
		return [][]int64{slices.Clone(order)}
	}
	out := [][]int64{slices.Clone(order[:primary])}
	order = order[primary:]
	for len(order) > 0 {
		n := min(other, len(order))
		out = append(out, slices.Clone(order[:n]))
		order = order[n:]
	}
	if len(out) > 2 && len(out[len(out)-1]) == 1 {
		a, b := len(out)-2, len(out)-1
		rows := append(slices.Clone(out[a]), out[b]...)
		cut := (len(rows) + 1) / 2
		out[a], out[b] = rows[:cut], rows[cut:]
	}
	return out
}

func activeRoom(w *warWeek, legion int64, now time.Time) (*warRoom, error) {
	for _, group := range [][]warRoom{w.Friday, w.Saturday, w.Final} {
		for i := range group {
			r := &group[i]
			if now.Unix() >= r.Start && now.Unix() < r.End && slices.Contains(r.Members, legion) {
				return r, nil
			}
		}
	}
	return nil, ErrLocked
}

func campID(n int) string { return "camp" + strconv.Itoa(n) }
