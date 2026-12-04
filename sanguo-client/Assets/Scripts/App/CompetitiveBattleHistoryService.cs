using System;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;
using Sanguo.Network;
using Sanguo.Pve;

namespace Sanguo.App
{
    public enum CompetitiveReportSource { Arena, Sheji, Imperial }

    public sealed class CompetitiveBattleHistoryService
    {
        private readonly RoleOperationGate _operations;

        internal CompetitiveBattleHistoryService(GameHttpClient http) => _operations = new RoleOperationGate(http);

        public Task<PveReportList> ReadReportsAsync(CompetitiveReportSource source, CancellationToken token = default) =>
            _operations.RunAsync(scope => scope.PostAsync<PveReportList>(Route(source) + ".reports", null), token);

        public Task<PveReportPlayback> ReadReportAsync(CompetitiveReportSource source, long reportId, CancellationToken token = default)
        {
            if (reportId <= 0) throw new ArgumentOutOfRangeException(nameof(reportId));
            return _operations.RunAsync(scope => scope.PostAsync<PveReportPlayback>(Route(source) + ".report", new CompetitiveReportQuery(reportId)), token);
        }

        internal void Reset() => _operations.Reset(() => { });

        private static string Route(CompetitiveReportSource source) => source switch
        {
            CompetitiveReportSource.Arena => "arena",
            CompetitiveReportSource.Sheji => "sheji",
            CompetitiveReportSource.Imperial => "imperial",
            _ => throw new ArgumentOutOfRangeException(nameof(source))
        };
    }

    internal readonly struct CompetitiveReportQuery
    {
        public CompetitiveReportQuery(long id) => Id = id;

        [JsonProperty("report_id"), JsonConverter(typeof(Int64StringConverter))]
        public long Id { get; }
    }
}
