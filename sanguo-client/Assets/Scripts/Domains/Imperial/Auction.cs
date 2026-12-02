using System;
using System.Collections.Generic;
using System.Globalization;
using Newtonsoft.Json.Linq;
using Sanguo.Domains.SandboxShared;

namespace Sanguo.Domains.Imperial
{
    public enum AuctionDividendState
    {
        None, Eligible, Estimated, Settled
    }

    public readonly struct AuctionLotState
    {
        internal AuctionLotState(AuctionLot lot, bool canBid, long openingSeconds, long closingSeconds,
            long minimumBid, long buyout, AuctionDividendState dividendState, long dividend)
        {
            Lot = lot;
            CanBid = canBid;
            OpensInSeconds = openingSeconds;
            ClosesInSeconds = closingSeconds;
            MinimumBid = minimumBid;
            Buyout = buyout;
            DividendState = dividendState;
            Dividend = dividend;
        }

        public AuctionLot Lot { get; }
        public bool CanBid { get; }
        public long OpensInSeconds { get; }
        public long ClosesInSeconds { get; }
        public long MinimumBid { get; }
        public long Buyout { get; }
        public AuctionDividendState DividendState { get; }
        public long Dividend { get; }
    }

    internal sealed class ImperialAuction
    {
        private const int Basis = 10000;
        private static readonly TimeSpan ShanghaiOffset = TimeSpan.FromHours(8);
        private readonly Dictionary<string, LotProfile> profiles = new Dictionary<string, LotProfile>(StringComparer.Ordinal);
        private readonly TimeSpan opens;
        private readonly TimeSpan closes;
        private readonly int tax;
        private readonly int topContributorCount;
        private readonly int topWeight;
        private readonly int baseWeight;
        private readonly int minimumRaise;

        public ImperialAuction(JToken config)
        {
            var schedule = config["schedule"]["auction"];
            opens = ParseWeekOffset((string)schedule[0]);
            closes = ParseWeekOffset((string)schedule[1]);

            var rules = config["auction"];
            tax = (int)rules["tax_bp"];
            topContributorCount = (int)rules["top_contributor_count"];
            topWeight = (int)rules["top_weight"];
            baseWeight = (int)rules["base_weight"];
            minimumRaise = (int)rules["min_raise_bp"];
            foreach (var row in rules["lot_profiles"])
                profiles.Add((string)row["id"], new LotProfile((long)row["start_gold"], (long)row["buyout_gold"]));
        }

        public AuctionLotState GetLotState(AuctionHouse house, int index, long roleId, long now)
        {
            if (house == null || index < 1 || index > house.Lots.Count)
                return default;

            var lot = house.Lots[index - 1];
            if (lot == null || lot.Id == null || !profiles.TryGetValue(lot.Id, out var profile))
                return default;

            var local = DateTimeOffset.FromUnixTimeMilliseconds(now).ToOffset(ShanghaiOffset);
            var monday = local.Date.AddDays(-((int)local.DayOfWeek + 6) % 7);
            var start = new DateTimeOffset(monday + opens, ShanghaiOffset);
            var end = new DateTimeOffset(monday + closes, ShanghaiOffset);

            var eligible = -1;
            for (var row = 0; row < house.Eligible.Count; row++)
            {
                if (house.Eligible[row].Role?.RoleId != roleId)
                    continue;

                eligible = row;
                break;
            }

            var minimum = lot.Price == 0 ? profile.Start : NextBid(lot.Price);
            var isOpen = local >= start && local < end && !lot.Done;
            var canBid = isOpen && roleId > 0 && eligible >= 0 && lot.Price < profile.Buyout;
            var hasBuyer = lot.Price > 0 && lot.Buyer?.RoleId > 0;
            var state = eligible < 0 ? AuctionDividendState.None : lot.Done
                ? (hasBuyer ? AuctionDividendState.Settled : AuctionDividendState.None)
                : (hasBuyer ? AuctionDividendState.Estimated : AuctionDividendState.Eligible);
            var share = hasBuyer && eligible >= 0 ? CalculateDividend(lot.Price, eligible, house.Eligible.Count) : 0L;
            return new AuctionLotState(lot, canBid, Countdown.ToSeconds(now, start), Countdown.ToSeconds(now, end),
                minimum, profile.Buyout, state, share);
        }

        private long NextBid(long current)
        {
            var increment = Math.Max(1m, Math.Ceiling((decimal)current * minimumRaise / Basis));
            return (long)Math.Min(long.MaxValue, current + increment);
        }

        // Eligible rows are returned in server contribution order. Tied remainders keep that order.
        private long CalculateDividend(long price, int index, int count)
        {
            var pool = decimal.Truncate((decimal)price * (Basis - tax) / Basis);
            var top = Math.Min(count, topContributorCount);
            var sumWeights = (long)top * topWeight + (long)(count - top) * baseWeight;
            if (sumWeights <= 0)
                return 0;

            var topValue = pool * topWeight;
            var restValue = pool * baseWeight;
            var topShare = decimal.Truncate(topValue / sumWeights);
            var restShare = decimal.Truncate(restValue / sumWeights);
            var remaining = (long)(pool - topShare * top - restShare * (count - top));
            var restFirst = topValue % sumWeights < restValue % sumWeights;
            var order = !restFirst ? index : index < top ? index + count - top : index - top;
            var share = index < top ? topShare : restShare;
            return (long)share + (order < remaining ? 1L : 0L);
        }

        private static TimeSpan ParseWeekOffset(string value)
        {
            var day = value.Substring(0, 3) switch
            {
                "MON" => 0, "TUE" => 1, "WED" => 2, "THU" => 3,
                "FRI" => 4, "SAT" => 5, "SUN" => 6,
                _ => throw new FormatException("无效的皇城拍卖开放日。")
            };
            return TimeSpan.FromDays(day) + TimeSpan.ParseExact(value.Substring(4), @"hh\:mm", CultureInfo.InvariantCulture);
        }

        private readonly struct LotProfile
        {
            public LotProfile(long start, long buyout)
            {
                Start = start;
                Buyout = buyout;
            }

            public long Start { get; }
            public long Buyout { get; }
        }
    }
}
