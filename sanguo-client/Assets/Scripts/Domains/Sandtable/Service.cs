using System;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Config;
using Sanguo.Core;
using Sanguo.Domains.SandboxShared;
using Sanguo.Network;

namespace Sanguo.Domains.Sandtable
{
    public sealed class SandtableService
    {
        public const int NodeCount = 180;
        public const int SeatCount = 100;
        public const int TeamCount = 3;

        private readonly DomainRequests requests;
        private readonly ServerClock clock;
        private readonly SandtablePathfinder pathfinder;
        private readonly long forecastHorizonMilliseconds;

        public SandtableService(GameHttpClient http, ServerClock clock, ConfigRepository configs)
        {
            requests = new DomainRequests(http, "sandtable.command");
            this.clock = clock ?? throw new ArgumentNullException(nameof(clock));
            if (configs == null)
                throw new ArgumentNullException(nameof(configs));

            var rules = configs.GetTable("sandtable_rules");
            forecastHorizonMilliseconds = (long)rules["weather"]["forecast_hours"] * 3600000;
            pathfinder = new SandtablePathfinder(configs, rules);
        }

        public SandtableStore Store { get; } = new SandtableStore();

        public Task<SandtableResult> StatusAsync(CancellationToken cancellationToken = default) =>
            Send(new SandtableCommand("status"), cancellationToken);

        public Task<SandtableResult> ForecastAsync(CancellationToken cancellationToken = default) =>
            Send(new SandtableCommand("forecast"), cancellationToken);

        public Task<SandtableResult> RankAsync(CancellationToken cancellationToken = default) =>
            Send(new SandtableCommand("rank"), cancellationToken);

        public Task<SandtableResult> RouteAsync(int team, int node, int targetSeat = 0,
            CancellationToken cancellationToken = default)
        {
            ValidateNode(node);
            ValidateTeam(team);
            ValidateSeat(targetSeat);
            return Send(new SandtableCommand("route", team: team, node: node, targetSeat: OptionalSeat(targetSeat)), cancellationToken);
        }

        public Task<SandtableResult> ReportAsync(long reportId, CancellationToken cancellationToken = default)
        {
            if (reportId <= 0)
                throw new ArgumentOutOfRangeException(nameof(reportId));
            return Send(new SandtableCommand("report", reportId: reportId), cancellationToken);
        }

        public Task<SandtableResult> ReportsAsync(long before = 0, CancellationToken cancellationToken = default)
        {
            if (before < 0)
                throw new ArgumentOutOfRangeException(nameof(before));
            return Send(new SandtableCommand("reports", reportId: before == 0 ? (long?)null : before), cancellationToken);
        }

        public Task<SandtableResult> RegisterAsync(string requestId = null, CancellationToken cancellationToken = default) =>
            Send(new SandtableCommand("register", requests.RequestId(requestId)), cancellationToken);

        public Task<SandtableResult> MarchAsync(int team, int node, int targetSeat = 0, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            ValidateNode(node);
            ValidateSeat(targetSeat);
            return Mutate("march", team, node, targetSeat, null, requestId, cancellationToken);
        }

        public Task<SandtableResult> RecallAsync(int team, string requestId = null, CancellationToken cancellationToken = default) =>
            Mutate("recall", team, null, 0, null, requestId, cancellationToken);

        public Task<SandtableResult> ScoutAsync(int team, int node, string requestId = null,
            CancellationToken cancellationToken = default) =>
            MutateAtNode("scout", team, node, requestId, cancellationToken);

        public Task<SandtableResult> BuildCampAsync(int team, int node, string requestId = null,
            CancellationToken cancellationToken = default) =>
            MutateAtNode("build_camp", team, node, requestId, cancellationToken);

        public Task<SandtableResult> AbandonCampAsync(int team, int node, string requestId = null,
            CancellationToken cancellationToken = default) =>
            MutateAtNode("abandon_camp", team, node, requestId, cancellationToken);

        public Task<SandtableResult> ResupplyAsync(int team, string requestId = null, CancellationToken cancellationToken = default) =>
            Mutate("resupply", team, null, 0, null, requestId, cancellationToken);

        public Task<SandtableResult> TacticAsync(int team, int node, SandtableTactic tactic, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            ValidateNode(node);
            var id = tactic switch
            {
                SandtableTactic.Fire => "fire",
                SandtableTactic.Flood => "flood",
                SandtableTactic.Ambush => "ambush",
                _ => throw new ArgumentOutOfRangeException(nameof(tactic))
            };
            return Mutate("tactic", team, node, 0, id, requestId, cancellationToken);
        }

        public void Reset() => requests.Reset(Store.Clear);

        public bool TryPreviewPath(int from, int destination, Span<byte> buffer, out SandtableRoutePreview preview) =>
            pathfinder.Find(from, destination, null, Store.Snapshot, clock.UnixTimeMilliseconds / 1000, buffer, out preview);

        public bool TryPreviewArmyPath(int team, int destination, Span<byte> buffer, out SandtableRoutePreview preview)
        {
            ValidateTeam(team);
            var state = Store.Snapshot;
            var army = GetArmy(state, team);
            preview = default;
            return army != null && pathfinder.Find(army.Position, destination, army, state,
                clock.UnixTimeMilliseconds / 1000, buffer, out preview);
        }

        public SandArmyTimers GetTeamTimers(int team)
        {
            ValidateTeam(team);
            var unit = GetArmy(Store.Snapshot, team);
            if (unit == null)
                return default;

            var now = clock.UnixTimeMilliseconds;
            return new SandArmyTimers(Countdown.ToSeconds(now, unit.ArrivalAt),
                Countdown.ToSeconds(now, unit.CutUntil), Countdown.ToSeconds(now, unit.RestoreAfter));
        }

        public WeatherQueueView GetWeatherQueue()
        {
            var windows = Store.Snapshot.Forecast;
            var now = clock.UnixTimeMilliseconds;
            var endAt = now + forecastHorizonMilliseconds;
            var first = 0;
            while (first < windows.Count && windows[first].Until.ToUnixTimeMilliseconds() <= now)
                first++;
            var last = first;
            while (last < windows.Count && windows[last].From.ToUnixTimeMilliseconds() < endAt)
                last++;
            return new WeatherQueueView(windows, first, last - first);
        }

        private static SandArmy GetArmy(SandtableSnapshot snapshot, int team)
        {
            var player = snapshot.Player;
            return player != null && team <= player.Teams.Count ? player.Teams[team - 1] : null;
        }

        private Task<SandtableResult> MutateAtNode(string action, int team, int node, string requestId, CancellationToken ct)
        {
            ValidateNode(node);
            return Mutate(action, team, node, 0, null, requestId, ct);
        }

        private Task<SandtableResult> Mutate(string action, int team, int? node, int seat, string tactic, string requestId,
            CancellationToken ct)
        {
            ValidateTeam(team);
            return Send(new SandtableCommand(action, requests.RequestId(requestId), team, node, OptionalSeat(seat), tactic), ct);
        }

        private Task<SandtableResult> Send(SandtableCommand command, CancellationToken ct) =>
            requests.SendAsync<SandtableResult>(command, result => Store.Apply(command.Action, result), ct);

        private static int? OptionalSeat(int seat) => seat == 0 ? (int?)null : seat;

        private static void ValidateSeat(int seat)
        {
            if (seat < 0 || seat > SeatCount)
                throw new ArgumentOutOfRangeException(nameof(seat));
        }

        private static void ValidateTeam(int team)
        {
            if (team < 1 || team > TeamCount)
                throw new ArgumentOutOfRangeException(nameof(team));
        }

        private static void ValidateNode(int node)
        {
            if (node < 1 || node > NodeCount)
                throw new ArgumentOutOfRangeException(nameof(node));
        }
    }

    public enum SandtableTactic
    {
        Fire, Flood, Ambush
    }
}
