using System;
using System.Collections.ObjectModel;
using Sanguo.Domains.SandboxShared;

namespace Sanguo.Domains.Sandtable
{
    public sealed class SandtableSnapshot
    {
        private readonly SandNode[] nodeById;

        internal SandtableSnapshot(SandtableResult state, int shard, int seat, long revision, bool cancelled,
            SandPlayer player, ReadOnlyCollection<SandNode> nodes, SandNode[] nodeById,
            ReadOnlyCollection<WeatherWindow> forecast, ReadOnlyCollection<SandStanding> standings,
            DateTimeOffset? evacuationAt, SandReport report, SandReportPage reportPage, SandtableResult lastResult)
        {
            State = state;
            Shard = shard;
            Seat = seat;
            Revision = revision;
            Cancelled = cancelled;
            Player = player;
            Nodes = nodes;
            this.nodeById = nodeById;
            Forecast = forecast;
            Standings = standings;
            EvacuationAt = evacuationAt;
            Report = report;
            ReportPage = reportPage;
            LastResult = lastResult;
        }

        internal static readonly SandtableSnapshot Empty = new SandtableSnapshot(null, 0, 0, 0, false, null,
            EmptyList<SandNode>.Value, new SandNode[SandtableService.NodeCount + 1], EmptyList<WeatherWindow>.Value,
            EmptyList<SandStanding>.Value, null, null, null, null);

        internal SandtableResult State { get; }
        public SandtableWindow Window => State?.Window;
        public string Phase => State?.Phase;
        public string MapId => State?.MapId;
        public bool Registered { get; internal set; }
        public int Shard { get; }
        public int Seat { get; }
        public long Revision { get; }
        public bool Cancelled { get; }
        public SandPlayer Player { get; }
        public ReadOnlyCollection<SandNode> Nodes { get; }
        public ReadOnlyCollection<WeatherWindow> Forecast { get; }
        public ReadOnlyCollection<SandStanding> Standings { get; }
        public DateTimeOffset? EvacuationAt { get; }
        public SandReport Report { get; }
        public SandReportPage ReportPage { get; }
        public SandtableResult LastResult { get; }

        public SandNode GetNode(int id) => (uint)id < (uint)nodeById.Length ? nodeById[id] : null;

        internal SandNode[] NodeIndex => nodeById;
    }

    public sealed class SandtableStore
    {
        public SandtableSnapshot Snapshot { get; private set; } = SandtableSnapshot.Empty;
        public event Action<SandtableSnapshot> Changed;

        internal void Apply(string action, SandtableResult response)
        {
            var previous = Snapshot;
            if (previous.Window != null && response.Window != null && response.Window.Week < previous.Window.Week ||
                response.Revision > 0 && response.Revision < previous.Revision &&
                response.Window?.Week == previous.Window?.Week && response.Shard == previous.Shard)
                return;
            if (previous.State?.Window?.Week != response.Window?.Week ||
                response.Shard != 0 && previous.Shard != 0 && previous.Shard != response.Shard)
                previous = SandtableSnapshot.Empty;

            var status = action == "status";
            var useNodes = status || response.Nodes.Count > 0;
            var index = useNodes ? Index(response.Nodes) : previous.NodeIndex;
            Snapshot = new SandtableSnapshot(response,
                status || response.Shard != 0 ? response.Shard : previous.Shard,
                status || response.Seat != 0 ? response.Seat : previous.Seat,
                status || response.Revision != 0 ? response.Revision : previous.Revision,
                status ? response.Cancelled : response.Cancelled || previous.Cancelled,
                status ? response.Player : response.Player ?? previous.Player,
                useNodes ? response.Nodes : previous.Nodes,
                index,
                status || action == "forecast" || response.Forecast.Count > 0 ? response.Forecast : previous.Forecast,
                status || action == "rank" || response.Standings.Count > 0 ? response.Standings : previous.Standings,
                status ? response.EvacuationAt : response.EvacuationAt ?? previous.EvacuationAt,
                response.Report ?? previous.Report,
                response.Reports ?? previous.ReportPage,
                response)
            {
                Registered = status || action == "rank" ? response.Registered : response.Registered || previous.Registered
            };
            Changed?.Invoke(Snapshot);
        }

        internal void Clear()
        {
            Snapshot = SandtableSnapshot.Empty;
            Changed?.Invoke(Snapshot);
        }

        private static SandNode[] Index(ReadOnlyCollection<SandNode> nodes)
        {
            if (nodes.Count == 0)
                return SandtableSnapshot.Empty.NodeIndex;

            var indexed = new SandNode[SandtableService.NodeCount + 1];
            foreach (var node in nodes)
            {
                if (node.Id > 0 && node.Id < indexed.Length)
                    indexed[node.Id] = node;
            }
            return indexed;
        }
    }
}
