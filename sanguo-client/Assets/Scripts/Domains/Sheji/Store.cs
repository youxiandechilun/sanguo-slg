using System;
using System.Collections.ObjectModel;
using Sanguo.Domains.SandboxShared;

namespace Sanguo.Domains.Sheji
{
    public sealed class ShejiSnapshot
    {
        internal ShejiSnapshot(int currentWeek, ReadOnlyCollection<ShejiCity> cities, ShejiCity selectedCity,
            ShejiCity ownedCity, ShejiOrders orders, long orderCap, ReadOnlyCollection<AssetDelta> claimPreview,
            int rankingWeek, ReadOnlyCollection<ShejiStanding> rankings, ShejiStanding mine, ShejiResult lastResult)
        {
            CurrentWeek = currentWeek;
            Cities = cities;
            SelectedCity = selectedCity;
            OwnedCity = ownedCity;
            Orders = orders;
            OrderCap = orderCap;
            ClaimPreview = claimPreview;
            RankingWeek = rankingWeek;
            Rankings = rankings;
            Mine = mine;
            LastResult = lastResult;
        }

        internal static readonly ShejiSnapshot Empty = new ShejiSnapshot(0, EmptyList<ShejiCity>.Value,
            null, null, null, 0, EmptyList<AssetDelta>.Value, 0, EmptyList<ShejiStanding>.Value, null, null);

        public int CurrentWeek { get; }
        public ReadOnlyCollection<ShejiCity> Cities { get; }
        public ShejiCity SelectedCity { get; }
        public ShejiCity OwnedCity { get; }
        public ShejiOrders Orders { get; }
        public long OrderCap { get; }
        public ReadOnlyCollection<AssetDelta> ClaimPreview { get; }
        public int RankingWeek { get; }
        public ReadOnlyCollection<ShejiStanding> Rankings { get; }
        public ShejiStanding Mine { get; }
        public ShejiResult LastResult { get; }
    }

    public sealed class ShejiStore
    {
        public ShejiSnapshot Snapshot { get; private set; } = ShejiSnapshot.Empty;
        public event Action<ShejiSnapshot> Changed;

        internal void Apply(string action, ShejiResult result)
        {
            var current = Snapshot;
            var isRank = action == "rank";
            if (!isRank && result.Week < current.CurrentWeek)
                return;
            if (!isRank && current.CurrentWeek != 0 && result.Week != current.CurrentWeek)
                current = ShejiSnapshot.Empty;

            var cities = action == "list" ? result.Cities : ReplaceCity(current.Cities, result.City, action == "receipt");
            var owned = current.OwnedCity;
            var rewards = current.ClaimPreview;
            if (action == "status" || action == "city" && result.Orders != null)
            {
                owned = result.City;
                rewards = result.Rewards;
            }
            else if (action != "receipt")
            {
                switch (result.Outcome)
                {
                    case "win":
                    case "claim":
                    case "defend":
                        owned = result.City ?? owned;
                        rewards = EmptyList<AssetDelta>.Value;
                        break;
                    case "leave":
                        owned = null;
                        rewards = EmptyList<AssetDelta>.Value;
                        break;
                }
            }

            Snapshot = new ShejiSnapshot(isRank ? current.CurrentWeek : result.Week, cities,
                action == "city" ? result.City : ReplaceSelected(current.SelectedCity, result.City), owned,
                action != "receipt" ? result.Orders ?? current.Orders : current.Orders,
                action != "receipt" && result.Orders != null ? result.OrderCap : current.OrderCap,
                rewards, isRank ? result.Week : current.RankingWeek, isRank ? result.Rankings : current.Rankings,
                isRank ? result.Mine : current.Mine, result);
            Changed?.Invoke(Snapshot);
        }

        internal void Clear()
        {
            Snapshot = ShejiSnapshot.Empty;
            Changed?.Invoke(Snapshot);
        }

        private static ShejiCity ReplaceSelected(ShejiCity selected, ShejiCity updated) =>
            selected != null && updated?.Id == selected.Id && updated.Version >= selected.Version ? updated : selected;

        private static ReadOnlyCollection<ShejiCity> ReplaceCity(ReadOnlyCollection<ShejiCity> cities, ShejiCity city, bool historical)
        {
            if (city == null)
                return cities;
            for (var index = 0; index < cities.Count; index++)
            {
                if (cities[index].Id != city.Id)
                    continue;
                if (historical && city.Version <= cities[index].Version)
                    return cities;

                var entries = new ShejiCity[cities.Count];
                cities.CopyTo(entries, 0);
                entries[index] = city;
                return Array.AsReadOnly(entries);
            }
            return cities;
        }
    }
}
