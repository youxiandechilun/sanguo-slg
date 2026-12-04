using System;
using System.Collections.Generic;
using System.Collections.ObjectModel;
using Sanguo.BattlePlayer;
using Sanguo.Domains.SandboxShared;

namespace Sanguo.Domains.Imperial
{
    public sealed class ImperialSnapshot
    {
        public ReadOnlyCollection<Legion> Directory { get; internal set; } = EmptyList<Legion>.Value;
        public Legion Legion { get; internal set; }
        public ReadOnlyCollection<LegionMember> Members { get; internal set; } = EmptyList<LegionMember>.Value;
        public LegionInfo Info { get; internal set; }
        public JoinApplication Application { get; internal set; }
        public LegionSelf Self { get; internal set; }
        public LegionDailyStatus Daily { get; internal set; }
        public bool RequiresDailyRefresh { get; internal set; }
        public LegionApplicationsPage ApplicationPage { get; internal set; }
        public long PendingApplicationLegionId => Application?.Application ?? Self?.ApplicationLegionId ?? 0;
        public ImperialEvent Event { get; internal set; }
        public WarRegistration Registration { get; internal set; }
        public ReadOnlyDictionary<long, string> Camps { get; internal set; } = EmptyMap<long, string>.Value;
        public ReadOnlyDictionary<long, WarTeam> Teams { get; internal set; } = EmptyMap<long, WarTeam>.Value;
        public ReadOnlyDictionary<long, long> OddsBasisPoints { get; internal set; } = EmptyMap<long, long>.Value;
        public long RemainingPredictionTickets { get; internal set; }
        public AuctionHouse Auction { get; internal set; }
        public AuctionLot LastBid { get; internal set; }
        public long CheckInProgress { get; internal set; }
        public ReadOnlyDictionary<string, ResearchResult> Research { get; internal set; } = EmptyMap<string, ResearchResult>.Value;
        public LegionBossResult Boss { get; internal set; }
        public BattleReplay BossReplay { get; internal set; }
        public ReadOnlyCollection<AssetDelta> LastRewards { get; internal set; } = EmptyList<AssetDelta>.Value;

        internal ImperialSnapshot Copy() => (ImperialSnapshot)MemberwiseClone();
    }

    public sealed class ImperialStore
    {
        public ImperialSnapshot Snapshot { get; private set; } = new ImperialSnapshot();
        public event Action<ImperialSnapshot> Changed;

        internal void Update(Action<ImperialSnapshot> change)
        {
            var next = Snapshot.Copy();
            change(next);
            Snapshot = next;
            Changed?.Invoke(next);
        }

        internal void Clear() => Replace(new ImperialSnapshot());

        internal void RemoveLegion() => Replace(new ImperialSnapshot
        {
            Directory = Snapshot.Directory,
            RequiresDailyRefresh = true
        });

        internal void ApplyStatus(LegionStatus status)
        {
            var sameLegion = status.LegionId > 0 && Snapshot.Legion?.Id == status.LegionId;
            var next = sameLegion ? Snapshot.Copy() : new ImperialSnapshot { Directory = Snapshot.Directory };
            if (next.Daily != null && status.Daily != null && next.Daily.Day != status.Daily.Day)
            {
                next.Boss = null;
                next.BossReplay = null;
                next.LastRewards = EmptyList<AssetDelta>.Value;
            }

            next.Legion = status.Legion;
            next.Members = status.Members;
            next.Info = status.Info;
            next.Application = null;
            next.Self = status.Self;
            next.Daily = status.Daily;
            next.RequiresDailyRefresh = false;
            if (status.Self?.CanReviewApplications != true)
                next.ApplicationPage = null;
            if (status.Daily != null)
            {
                next.CheckInProgress = status.Daily.CheckIn?.Progress ?? 0;
                next.Research = status.Daily.Research?.Branches ?? EmptyMap<string, ResearchResult>.Value;
            }
            Replace(next);
        }

        internal void ApplyLegion(Legion legion)
        {
            if (Snapshot.Legion?.Id != legion.Id)
            {
                Replace(new ImperialSnapshot
                {
                    Directory = Snapshot.Directory,
                    Legion = legion,
                    RequiresDailyRefresh = true
                });
                return;
            }

            Update(next =>
            {
                if (next.Legion.LeaderId != legion.LeaderId)
                    next.Self = null;
                next.Legion = legion;
                next.Application = null;
                next.ApplicationPage = null;
            });
        }

        internal void SetApplication(LegionApplyResult result)
        {
            if (result.Legion != null)
                ApplyLegion(result.Legion);
            else
                Update(next => next.Application = result.Application);
        }

        internal void RemoveMember(PublicRole removed) => Update(next =>
        {
            var roster = new List<LegionMember>(next.Members.Count);
            for (var index = 0; index < next.Members.Count; index++)
                if (next.Members[index].RoleId != removed.RoleId)
                    roster.Add(next.Members[index]);
            next.Members = roster.AsReadOnly();
        });

        internal void ApplyEvent(ImperialEvent warEvent) => Update(next =>
        {
            next.Event = warEvent;
            next.Registration = warEvent.Registration;
            next.Camps = warEvent.Room?.Camps ?? EmptyMap<long, string>.Value;
            next.Teams = warEvent.Room?.Teams ?? EmptyMap<long, WarTeam>.Value;
            next.OddsBasisPoints = warEvent.OddsBasisPoints;
            next.RemainingPredictionTickets = warEvent.RemainingPredictionTickets;
            next.Auction = warEvent.Auction;
            next.LastBid = null;
        });

        internal void ApplyPrediction(PredictionResult result) => Update(next =>
        {
            next.RemainingPredictionTickets = result.RemainingTickets;
            next.OddsBasisPoints = result.OddsBasisPoints;
        });

        internal void ApplyTeam(WarTeam team) => Update(next =>
        {
            if (team.Role == null)
                return;

            var teams = new Dictionary<long, WarTeam>(next.Teams)
            {
                [team.Role.RoleId] = team
            };
            next.Teams = new ReadOnlyDictionary<long, WarTeam>(teams);
        });

        internal void ApplyBid(long legionId, int index, AuctionLot lot) => Update(next =>
        {
            next.LastBid = lot;
            var house = next.Auction;
            if (house == null || legionId != 0 && house.LegionId != legionId ||
                index > house.Lots.Count || house.Lots[index - 1].Id != lot.Id)
                return;

            var updated = new AuctionLot[house.Lots.Count];
            house.Lots.CopyTo(updated, 0);
            updated[index - 1] = lot;
            next.Auction = new AuctionHouse(house.LegionId, house.Eligible, Array.AsReadOnly(updated));
        });

        internal void SetResearch(string branch, ResearchResult value) => Update(next =>
        {
            var branches = new Dictionary<string, ResearchResult>(next.Research) { [branch] = value };
            next.Research = new ReadOnlyDictionary<string, ResearchResult>(branches);
            next.RequiresDailyRefresh = true;
        });

        private void Replace(ImperialSnapshot snapshot)
        {
            Snapshot = snapshot;
            Changed?.Invoke(snapshot);
        }
    }
}
