package imperial

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

func (s *Service) warCommand(ctx context.Context, p account.State, c Command, now time.Time) (Result, error) {
	w, err := s.loadWar(ctx, p.ServerID, now)
	if err != nil {
		return Result{}, err
	}
	if err := s.advanceWar(ctx, p.ServerID, &w, now); err != nil {
		return Result{}, err
	}
	var out Result
	roomAction := false
	switch c.Action {
	case "register":
		out, err = s.register(ctx, p, &w, c, now)
	case "prediction":
		out, err = s.vote(p, &w, c, now)
	case "bid":
		out, err = s.bid(ctx, p, &w, c, now)
	default:
		roomAction = true
		if c.Action == "place" {
			c.Action = "march"
		}
		out, err = s.roomCommand(ctx, p, &w, c, now)
	}
	if err != nil {
		return Result{}, err
	}
	if err := s.saveWar(ctx, p.ServerID, w); err != nil {
		return Result{}, err
	}
	if s.events != nil && roomAction {
		if room, roomErr := activeRoom(&w, p.LegionID, now); roomErr == nil && room.Phase == "final" {
			event := model.GameEvent{ID: model.EventKey("imperial.final.action", c.RequestID), At: now, Progress: []model.ProgressFact{{Metric: "imperial_action", Amount: 1}}}
			if err := s.events.RecordGameEvent(ctx, p.Role, event); err != nil {
				return Result{}, err
			}
		}
	}
	return out, nil
}

func (s *Service) register(ctx context.Context, p account.State, w *warWeek, c Command, now time.Time) (Result, error) {
	if !s.rules.during(now, "registration") {
		return Result{}, ErrLocked
	}
	l, roster, err := s.clan(ctx, p)
	if err != nil {
		return Result{}, err
	}
	me, ok := findMember(roster, p.RoleID)
	if !ok || me.Office < deputyRole {
		return Result{}, ErrPermission
	}
	if len(c.Members) < s.rules.war.Bracket.Members || len(c.Members) > len(roster) {
		return Result{}, ErrLocked
	}
	selected := make([]model.Role, 0, len(c.Members))
	if w.Represented == nil {
		w.Represented = make(map[int64]int64)
	}
	for _, id := range c.Members {
		m, ok := findMember(roster, id)
		if !ok {
			return Result{}, ErrPermission
		}
		if slices.ContainsFunc(selected, func(r model.Role) bool { return r.RoleID == id }) {
			return Result{}, ErrInvalid
		}
		if former := w.Represented[id]; former != 0 && former != l.ID {
			return Result{}, ErrConflict
		}
		for group, prior := range w.Entries {
			if group != l.ID && inRoster(prior, id) {
				return Result{}, ErrConflict
			}
		}
		selected = append(selected, m.Role)
		w.Represented[id] = l.ID
	}
	entry := w.Entries[l.ID]
	if entry.Signed == 0 {
		entry.Signed = now.UnixMicro()
	}
	entry.Legion, entry.Roster = l.ID, selected
	w.Entries[l.ID] = entry
	return resultData(entry)
}

func (s *Service) advanceWar(ctx context.Context, server int64, w *warWeek, now time.Time) error {
	advance := func(rooms []warRoom) error {
		for at := range rooms {
			if err := s.advanceRoom(ctx, &rooms[at], now.Unix()); err != nil {
				return err
			}
		}
		return nil
	}
	s.maybeBracket(w, now)
	if err := advance(w.Friday); err != nil {
		return err
	}
	s.maybeBracket(w, now)
	if err := advance(w.Saturday); err != nil {
		return err
	}
	s.maybeBracket(w, now)
	if err := advance(w.Final); err != nil {
		return err
	}
	offset := now.Sub(weekStart(now))
	if offset >= s.rules.windows["prediction"][1] && w.Odds == nil && len(w.Final) > 0 {
		w.Odds = s.predictOdds(*w)
	}
	if offset >= s.rules.end && !w.Settled && len(w.Final) > 0 {
		if err := s.settleWar(ctx, server, w, now); err != nil {
			return err
		}
	}
	if w.Settled && !w.AuctionDone && offset >= s.rules.windows["auction"][1] {
		for id, house := range w.Auction {
			for i, lot := range house.Lots {
				if lot.Done {
					continue
				}
				if err := s.closeLot(ctx, *w, house, i, lot, now); err != nil {
					return err
				}
				lot.Done = true
				house.Lots[i] = lot
			}
			w.Auction[id] = house
		}
		w.AuctionDone = true
	}
	return nil
}

type eventView struct {
	Week         int             `json:"week"`
	Registration *registration   `json:"registration,omitempty"`
	Room         *warRoom        `json:"room,omitempty"`
	FinalRoom    *FinalRoomView  `json:"final_room,omitempty"`
	Ranking      []int64         `json:"ranking,omitempty"`
	Regent       int64           `json:"regent,string,omitempty"`
	Auction      *auctionHouse   `json:"auction,omitempty"`
	Odds         map[int64]int64 `json:"odds_bp,omitempty"`
	Tickets      int64           `json:"remaining_prediction_tickets"`
}

func (s *Service) eventStatus(ctx context.Context, p account.State, now time.Time) (Result, error) {
	w, err := s.loadWar(ctx, p.ServerID, now)
	if err != nil {
		return Result{}, err
	}
	info := eventView{Week: w.Week, Ranking: w.Ranked, Odds: w.Odds, Tickets: s.rules.war.Settlement.Prediction.Tickets - w.Votes[p.RoleID].Spent}
	if e, ok := w.Entries[p.LegionID]; ok {
		info.Registration = &e
	}
	if room, err := activeRoom(&w, p.LegionID, now); err == nil {
		info.Room = room
	}
	info.FinalRoom = s.finalRoomView(w, p)
	if house, ok := w.Auction[p.LegionID]; ok {
		info.Auction = &house
	}
	if info.Odds == nil {
		info.Odds = s.predictOdds(w)
	}
	if w.Settled && len(w.Entries) >= s.rules.war.Bracket.Legions && len(w.Ranked) > 0 {
		info.Regent = w.Ranked[0]
	}
	return resultData(info)
}

func (s *Service) vote(p account.State, w *warWeek, c Command, now time.Time) (Result, error) {
	cfg := s.rules.war.Settlement.Prediction
	if !s.rules.during(now, "prediction") || len(w.Final) == 0 || len(w.Final[0].Members) < s.rules.war.Bracket.Legions {
		return Result{}, ErrLocked
	}
	if c.Amount <= 0 || c.Amount > cfg.Cap || !slices.Contains(w.Final[0].Members, c.Legion) {
		return Result{}, ErrInvalid
	}
	vote := w.Votes[p.RoleID]
	if c.Amount > cfg.Tickets-vote.Spent {
		return Result{}, ErrConflict
	}
	if vote.ByLegion == nil {
		vote.ByLegion = make(map[int64]int64)
	}
	vote.Role = p.Role
	vote.Spent += c.Amount
	vote.ByLegion[c.Legion] += c.Amount
	w.Votes[p.RoleID] = vote
	return resultData(struct {
		Remaining int64           `json:"remaining_tickets"`
		Odds      map[int64]int64 `json:"odds_bp"`
	}{cfg.Tickets - vote.Spent, s.predictOdds(*w)})
}

func (s *Service) predictOdds(w warWeek) map[int64]int64 {
	if len(w.Final) == 0 || len(w.Final[0].Members) < s.rules.war.Bracket.Legions {
		return nil
	}
	cfg := s.rules.war.Settlement.Prediction
	all := make(map[int64]int64, len(w.Final[0].Members))
	var total int64
	for _, id := range w.Final[0].Members {
		all[id] = cfg.Virtual
		total += cfg.Virtual
	}
	for _, vote := range w.Votes {
		for id, num := range vote.ByLegion {
			all[id] += num
			total += num
		}
	}
	for id, n := range all {
		if n > 0 {
			all[id] = max(cfg.Low, min(cfg.High, multiplyQuotient(total, 10000, n)))
		}
	}
	return all
}

func (r *Rules) prize(rank int) (rankReward, bool) {
	for _, reward := range r.war.Settlement.Rewards {
		if rank >= reward.Min && (reward.Max == 0 || rank <= reward.Max) {
			return reward, true
		}
	}
	return rankReward{}, false
}

func (s *Service) settleWar(ctx context.Context, server int64, w *warWeek, at time.Time) error {
	w.Settled = true
	if len(w.Entries) < s.rules.war.Bracket.Legions {
		return nil
	}
	var ranks []int64
	for _, room := range w.Final {
		if s.events != nil {
			if err := s.recordFinalParticipation(ctx, w.Week, room); err != nil {
				return err
			}
		}
		order := rankRoom(*w, room, true)
		ranks = append(ranks, order...)
		for i, id := range order {
			row, ok := s.rules.prize(room.StartRank + i)
			if !ok {
				return ErrConflict
			}
			eligible := make([]contribution, 0, len(room.Contributions))
			var awardedPoints int64
			for _, c := range room.Contributions {
				if c.Points >= s.rules.war.Final.Contribution.Minimum && inRoster(w.Entries[id], c.Role.RoleID) {
					eligible = append(eligible, c)
					awardedPoints += c.Points
				}
			}
			if s.worldAnalytics != nil {
				division := "tertiary"
				switch room.Index {
				case 0:
					division = "top"
				case 1:
					division = "secondary"
				}
				fact := model.ImperialPlacement{Season: w.Week, LegionID: id, Division: division, Rank: room.StartRank + i, Contribution: awardedPoints}
				key := model.EventKey("imperial.rank.settle", ledgerID(strconv.Itoa(w.Week), strconv.FormatInt(id, 10)))
				if err := s.worldAnalytics.RecordWorldFact(ctx, model.WorldFact{ID: key, Role: model.Role{ServerID: server}, At: at, Payload: fact}); err != nil {
					return err
				}
			}
			if len(eligible) == 0 {
				continue
			}
			sortContributions(eligible)
			for _, entry := range eligible {
				grants := []inventory.Delta{{Asset: inventory.ImperialSeal, Amount: row.Seal}, {Asset: inventory.Gold, Amount: row.Gold}, {Asset: "merit_badge", Amount: row.Merit}}
				req := ledgerID("war.rank", strconv.Itoa(w.Week))
				if err := s.mail.EnqueueRanked(ctx, entry.Role, req, "皇城军团名次奖励", grants); err != nil {
					return err
				}
			}
			if len(room.Members) > 1 {
				house := auctionHouse{Legion: id, Eligible: eligible}
				for _, lot := range s.rules.war.Auction.ByGroup[row.ID] {
					house.Lots = append(house.Lots, auctionLot{ID: lot})
				}
				w.Auction[id] = house
			}
		}
	}
	w.Ranked = ranks
	if len(ranks) == 0 {
		return nil
	}
	cfg := s.rules.war.Settlement.Prediction
	for _, vote := range w.Votes {
		count := vote.ByLegion[ranks[0]]
		if count == 0 {
			continue
		}
		total := multiplyQuotient(count, w.Odds[ranks[0]]*cfg.Numerator, 10000*cfg.Denominator)
		if total <= 0 {
			continue
		}
		key := ledgerID("war.prediction", strconv.Itoa(w.Week))
		if err := s.mail.Enqueue(ctx, vote.Role, key, "皇城冠军竞猜奖励", []inventory.Delta{{Asset: inventory.ImperialSeal, Amount: total}}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Tick(ctx context.Context, server int64, now time.Time) error {
	if server <= 0 {
		return ErrInvalid
	}
	if err := s.repo.Within(ctx, func(ctx context.Context) error {
		if err := s.repo.Lock(ctx, server, "war"); err != nil {
			return err
		}
		w, err := s.loadWar(ctx, server, now)
		if err != nil {
			return err
		}
		if len(w.Entries) == 0 {
			return nil
		}
		if err := s.advanceWar(ctx, server, &w, now); err != nil {
			return err
		}
		return s.saveWar(ctx, server, w)
	}); err != nil {
		return err
	}
	return s.repo.Within(ctx, func(ctx context.Context) error {
		if err := s.repo.Lock(ctx, server, "daily"); err != nil {
			return err
		}
		if err := s.repo.Lock(ctx, server, "legion"); err != nil {
			return err
		}
		last, err := load[int64](ctx, s.repo, server, 0, "maintenance")
		if err != nil {
			return err
		}
		hour := now.Truncate(time.Hour).Unix()
		if last >= hour {
			return nil
		}
		var after int64
		for {
			rows, err := s.repo.Legions(ctx, server, after, 64)
			if err != nil {
				return err
			}
			for _, l := range rows {
				if err := s.settleOneLegion(ctx, l, now); err != nil {
					return fmt.Errorf("maintain legion %d: %w", l.ID, err)
				}
				after = l.ID
			}
			if len(rows) < 64 {
				break
			}
		}
		return store(ctx, s.repo, server, 0, "maintenance", hour)
	})
}
