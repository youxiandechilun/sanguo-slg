using System;
using System.Collections.Generic;
using System.Collections.ObjectModel;
using Newtonsoft.Json.Linq;

namespace Sanguo.Domains.Imperial
{
    public sealed class ImperialMap
    {
        internal ImperialMap(JToken config)
        {
            Id = (string)config["map_id"];
            var kinds = new Dictionary<string, string>(StringComparer.Ordinal);
            var adjacency = new Dictionary<string, List<string>>(StringComparer.Ordinal);
            foreach (var node in config["nodes"])
            {
                var id = (string)node["id"];
                kinds.Add(id, (string)node["kind"]);
                adjacency.Add(id, new List<string>());
            }

            foreach (var edge in config["edges"])
            {
                var from = (string)edge[0];
                var to = (string)edge[1];
                adjacency[from].Add(to);
                adjacency[to].Add(from);
            }

            var nodes = new Dictionary<string, ImperialMapNode>(kinds.Count, StringComparer.Ordinal);
            foreach (var pair in kinds)
                nodes.Add(pair.Key, new ImperialMapNode(pair.Key, pair.Value, adjacency[pair.Key].AsReadOnly()));
            Nodes = new ReadOnlyDictionary<string, ImperialMapNode>(nodes);
        }

        public string Id { get; }
        public ReadOnlyDictionary<string, ImperialMapNode> Nodes { get; }

        public bool AreAdjacent(string source, string destination)
        {
            if (source == null || destination == null || !Nodes.TryGetValue(source, out var node))
                return false;

            for (var index = 0; index < node.Neighbors.Count; index++)
                if (node.Neighbors[index] == destination)
                    return true;
            return false;
        }
    }

    public sealed class ImperialMapNode
    {
        internal ImperialMapNode(string id, string kind, ReadOnlyCollection<string> neighbors)
        {
            Id = id;
            Kind = kind;
            Neighbors = neighbors;
        }

        public string Id { get; }
        public string Kind { get; }
        public ReadOnlyCollection<string> Neighbors { get; }
    }

    public readonly struct ImperialTeamTimers
    {
        internal ImperialTeamTimers(long arrival, long respawn, long repair, long nextHit, long gate)
        {
            ArrivalSeconds = arrival;
            RespawnSeconds = respawn;
            RepairSeconds = repair;
            NextHitSeconds = nextHit;
            GateSeconds = gate;
        }

        public long ArrivalSeconds { get; }
        public long RespawnSeconds { get; }
        public long RepairSeconds { get; }
        public long NextHitSeconds { get; }
        public long GateSeconds { get; }
    }
}
