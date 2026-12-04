using System.Linq;
using Sanguo.Domains.Imperial;
using Sanguo.UI.PlayerHub.Seasons;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        private static ImperialFinalRoomViewState ImperialFinalRoom(ImperialEvent war, long legionId, long viewer, long threshold)
        {
            if (war?.FinalRoom is { } result)
            {
                return new ImperialFinalRoomViewState
                {
                    Week = war.Week,
                    RoomIndex = result.Index,
                    StartRank = result.StartRank,
                    LegionCount = result.LegionCount,
                    Contribution = result.PersonalContribution,
                    ContributionThreshold = result.ContributionThreshold,
                    SettledRank = result.SettledRank,
                    AuctionEligible = result.AuctionEligible
                };
            }

            if (war?.Room is not { Phase: "final" } room) return null;
            int rank = war.Ranking.IndexOf(legionId) + 1;
            return new ImperialFinalRoomViewState
            {
                Week = war.Week,
                RoomIndex = room.Index,
                StartRank = room.StartRank,
                LegionCount = room.Members.Count,
                Contribution = room.Contributions.TryGetValue(viewer, out var points) ? points.Points : null,
                ContributionThreshold = threshold,
                SettledRank = rank > 0 ? rank : null,
                AuctionEligible = war.Auction?.Eligible.Any(role => role.Role?.RoleId == viewer)
            };
        }
    }
}
