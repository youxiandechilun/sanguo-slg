using System;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Config;
using Sanguo.Core;
using Sanguo.Domains.SandboxShared;
using Sanguo.Network;

namespace Sanguo.Domains.Sheji
{
    public sealed class ShejiService
    {
        private readonly DomainRequests requests;
        private readonly ServerClock clock;
        private readonly long cycleHours;
        private readonly long orderIntervalSeconds;
        private readonly long coinsPerPoint;
        private readonly ConfigRepository configs;
        private readonly long mythicFatigueCap;
        private readonly long legendaryFatigueCap;

        public ShejiStore Store { get; } = new ShejiStore();

        public ShejiService(GameHttpClient http, ServerClock clock, ConfigRepository configs)
        {
            requests = new DomainRequests(http, "sheji.command");
            this.clock = clock ?? throw new ArgumentNullException(nameof(clock));
            this.configs = configs ?? throw new ArgumentNullException(nameof(configs));

            var rules = configs.GetTable("pvp_seasons")["sheji"];
            cycleHours = (long)rules["rare_drop_interval_hours"];
            orderIntervalSeconds = (long)rules["regen_order_minutes"] * 60;
            coinsPerPoint = (long)rules["score_to_sheji_coins"];
            foreach (var tier in configs.GetTable("cities_sheji"))
            {
                var id = (string)tier["tier"];
                if (id == "mythic")
                    mythicFatigueCap = FatigueCap(tier);
                else if (id == "legend")
                    legendaryFatigueCap = FatigueCap(tier);
            }
        }

        public Task<ShejiResult> ListAsync(CancellationToken cancellationToken = default) =>
            Send(new ShejiCommand("list"), cancellationToken);

        public Task<ShejiResult> CityAsync(int cityId, CancellationToken cancellationToken = default)
        {
            ValidateCity(cityId);
            return Send(new ShejiCommand("city", cityId: cityId), cancellationToken);
        }

        public Task<ShejiResult> StatusAsync(CancellationToken cancellationToken = default) =>
            Send(new ShejiCommand("status"), cancellationToken);

        public Task<ShejiResult> RankAsync(int week = 0, CancellationToken cancellationToken = default)
        {
            if (week != 0 && (!DateTime.TryParseExact(week.ToString(System.Globalization.CultureInfo.InvariantCulture),
                "yyyyMMdd", System.Globalization.CultureInfo.InvariantCulture, System.Globalization.DateTimeStyles.None, out var monday) ||
                monday.DayOfWeek != DayOfWeek.Monday))
                throw new ArgumentOutOfRangeException(nameof(week));
            return Send(new ShejiCommand("rank", week: week == 0 ? (int?)null : week), cancellationToken);
        }

        public Task<ShejiResult> ChallengeAsync(int cityId, long version, string requestId = null,
            CancellationToken cancellationToken = default) => Mutate("challenge", cityId, version, requestId, cancellationToken);

        public Task<ShejiResult> ClaimAsync(int? cityId = null, long? version = null, string requestId = null,
            CancellationToken cancellationToken = default) => Mutate("claim", cityId, version, requestId, cancellationToken);

        public Task<ShejiResult> LeaveAsync(int? cityId = null, long? version = null, string requestId = null,
            CancellationToken cancellationToken = default) => Mutate("leave", cityId, version, requestId, cancellationToken);

        public Task<ShejiResult> DefendAsync(int? cityId = null, long? version = null, string requestId = null,
            CancellationToken cancellationToken = default) => Mutate("defend", cityId, version, requestId, cancellationToken);

        public Task<ShejiResult> ReceiptAsync(string requestId, CancellationToken cancellationToken = default)
        {
            DomainRequests.RequireRequestId(requestId);
            return Send(new ShejiCommand("receipt", requestId), cancellationToken);
        }

        public void Reset() => requests.Reset(Store.Clear);

        public long NextOrderSeconds
        {
            get
            {
                var state = Store.Snapshot;
                var now = clock.UnixTimeMilliseconds;
                var gained = RestoredOrders(state, now);
                return state.Orders == null || state.Orders.ResumeAtSeconds == 0 || state.Orders.Quantity + gained >= state.OrderCap
                    ? 0 : Countdown.ToSeconds(now, state.Orders.ResumeAtSeconds + (gained + 1) * orderIntervalSeconds);
            }
        }

        public long CurrentOrderQuantity
        {
            get
            {
                var state = Store.Snapshot;
                return (state.Orders?.Quantity ?? 0) + RestoredOrders(state, clock.UnixTimeMilliseconds);
            }
        }

        private long RestoredOrders(ShejiSnapshot state, long nowMilliseconds)
        {
            var orders = state.Orders;
            if (orders == null || orders.ResumeAtSeconds <= 0 || orders.Quantity >= state.OrderCap || orderIntervalSeconds <= 0)
                return 0;
            var elapsed = Math.Max(0, nowMilliseconds / 1000 - orders.ResumeAtSeconds);
            return Math.Min(state.OrderCap - orders.Quantity, elapsed / orderIntervalSeconds);
        }

        public ShejiTimers GetTimers(ShejiCity city)
        {
            if (city == null)
                throw new ArgumentNullException(nameof(city));

            var now = clock.UnixTimeMilliseconds;
            var fatigueCap = city.Tier == "mythic" ? mythicFatigueCap : legendaryFatigueCap;
            var fatigueStacks = city.FatigueAt.HasValue
                ? Math.Max(0L, Math.Min(fatigueCap, (now - city.FatigueAt.Value.ToUnixTimeMilliseconds()) / 3600000))
                : city.FatigueStacks;
            var nextRare = 0L;
            if (city.RarePerCycle.Count > 0 && city.ShieldUntil.HasValue &&
                configs.ShejiCities.TryGetValue(city.Id, out var cityConfig))
            {
                var occupiedSeconds = city.ShieldUntil.Value.ToUnixTimeSeconds() - cityConfig.ShieldMinutes * 60L;
                var cycleSeconds = cycleHours * 3600;
                if (cycleSeconds > 0)
                {
                    var elapsed = Math.Max(0, now / 1000 - occupiedSeconds);
                    nextRare = Countdown.ToSeconds(now, occupiedSeconds + (elapsed / cycleSeconds + 1) * cycleSeconds);
                }
            }

            return new ShejiTimers(Countdown.ToSeconds(now, city.ShieldUntil), Countdown.ToSeconds(now, city.FatigueAt),
                fatigueStacks, nextRare);
        }

        // Rates in City are the current server rates. Monthly and VIP settlement stay in ClaimPreview.
        public ShejiProductionPreview GetProductionPreview(ShejiCity city)
        {
            if (city == null)
                throw new ArgumentNullException(nameof(city));

            var score = Multiply(city.ScorePerHour, cycleHours);
            return new ShejiProductionPreview(cycleHours, Multiply(city.CopperPerHour, cycleHours),
                Multiply(city.MaterialEachPerHour, cycleHours), score, Multiply(score, coinsPerPoint), city.RarePerCycle);
        }

        private static long Multiply(long value, long factor) =>
            factor > 0 && value > long.MaxValue / factor ? long.MaxValue : value * factor;

        private static long FatigueCap(Newtonsoft.Json.Linq.JToken tier)
        {
            var defense = (double)tier["fatigue_def_drop_cap"] / (double)tier["fatigue_def_drop_per_hour"];
            var reduction = (double)tier["fatigue_final_dr_drop_cap"] / (double)tier["fatigue_final_dr_drop_per_hour"];
            return (long)Math.Round(Math.Max(defense, reduction), MidpointRounding.AwayFromZero);
        }

        private Task<ShejiResult> Mutate(string action, int? cityId, long? version, string requestId, CancellationToken ct)
        {
            if (cityId.HasValue)
                ValidateCity(cityId.Value);
            if (version.HasValue && version.Value < 0)
                throw new ArgumentOutOfRangeException(nameof(version));
            return Send(new ShejiCommand(action, requests.RequestId(requestId), cityId, version), ct);
        }

        private Task<ShejiResult> Send(ShejiCommand command, CancellationToken ct) =>
            requests.SendAsync<ShejiResult>(command, result => Store.Apply(command.Action, result), ct);

        private static void ValidateCity(int city)
        {
            if (city < 1 || city > 100)
                throw new ArgumentOutOfRangeException(nameof(city));
        }
    }
}
