package imperial

import (
	"slices"

	"sanguo-server/internal/account"
)

type FinalRoomView struct {
	Index                 int    `json:"index"`
	StartRank             int    `json:"start_rank"`
	LegionCount           int    `json:"legion_count"`
	PersonalContribution  *int64 `json:"personal_contribution,omitempty"`
	ContributionThreshold int64  `json:"contribution_threshold"`
	SettledRank           int    `json:"settled_rank,omitempty"`
	AuctionEligible       *bool  `json:"auction_eligible,omitempty"`
}

func (s *Service) finalRoomView(w warWeek, player account.State) *FinalRoomView {
	if player.LegionID <= 0 {
		return nil
	}
	for i := range w.Final {
		room := &w.Final[i]
		if !slices.Contains(room.Members, player.LegionID) {
			continue
		}
		view := &FinalRoomView{
			Index: room.Index, StartRank: room.StartRank, LegionCount: len(room.Members),
			ContributionThreshold: s.rules.war.Final.Contribution.Minimum,
		}
		if hasParticipant(w.Entries[player.LegionID], player.RoleID) {
			points := room.Contributions[player.RoleID].Points
			view.PersonalContribution = &points
		}
		if w.Settled {
			view.SettledRank = slices.Index(w.Ranked, player.LegionID) + 1
			if len(room.Members) > 1 {
				eligible := slices.ContainsFunc(w.Auction[player.LegionID].Eligible, func(member contribution) bool {
					return member.Role.RoleID == player.RoleID
				})
				view.AuctionEligible = &eligible
			}
		}
		return view
	}
	return nil
}
