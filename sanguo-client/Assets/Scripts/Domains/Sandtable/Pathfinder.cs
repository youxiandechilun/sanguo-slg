using System;
using Newtonsoft.Json.Linq;
using Sanguo.Config;

namespace Sanguo.Domains.Sandtable
{
    public readonly struct SandtableRoutePreview
    {
        internal SandtableRoutePreview(int nodeCount, int travelSeconds, long grainCost)
        {
            NodeCount = nodeCount;
            TravelSeconds = travelSeconds;
            GrainCost = grainCost;
        }

        public int NodeCount { get; }
        public int TravelSeconds { get; }
        public long GrainCost { get; }
    }

    internal sealed class SandtablePathfinder
    {
        private const int NodeCount = SandtableService.NodeCount;
        private const int MarchScroll = 303;
        private const int FloodScroll = 103;

        private readonly int[][] neighbors = new int[NodeCount + 1][];
        private readonly int baseSeconds;
        private readonly int minimumSeconds;
        private readonly double floodMultiplier;
        private readonly long grainPerEdge;
        private readonly int throneId;
        private readonly long throneOpensAfterSeconds;
        private readonly MarchModifier speed;
        private readonly MarchModifier costReduction;

        public SandtablePathfinder(ConfigRepository configs, JToken rules)
        {
            foreach (var entry in configs.SandtableNodes)
            {
                var adjacent = entry.Value.Neighbors;
                var ordered = new int[adjacent.Count];
                for (var index = 0; index < adjacent.Count; index++)
                    ordered[index] = adjacent[index];
                Array.Sort(ordered);
                neighbors[entry.Key] = ordered;
                if (entry.Value.Kind == "throne")
                    throneId = entry.Key;
            }

            var movement = rules["movement"];
            baseSeconds = (int)movement["base_seconds_per_edge"];
            minimumSeconds = (int)movement["min_seconds_per_edge"];
            floodMultiplier = (double)movement["flood_time_multiplier"];
            grainPerEdge = (long)movement["grain_per_edge"];
            foreach (var phase in rules["stages"])
                if ((string)phase["state"] == "throne_open_last_life")
                    throneOpensAfterSeconds = (long)phase["hour"] * 3600;

            foreach (var stratagem in configs.GetTable("stratagems"))
            {
                if ((int)stratagem["id"] != MarchScroll)
                    continue;
                foreach (var rule in stratagem["rules"])
                {
                    if ((string)rule["effect"] != "march_mod")
                        continue;
                    speed = new MarchModifier(rule["parameters"]["speed"]);
                    costReduction = new MarchModifier(rule["parameters"]["cost_reduction"]);
                }
            }
        }

        public bool Find(int from, int to, SandArmy army, SandtableSnapshot state, long nowSeconds,
            Span<byte> destination, out SandtableRoutePreview preview)
        {
            preview = default;
            if (from < 1 || from > NodeCount || to < 1 || to > NodeCount || from == to ||
                neighbors[from] == null || neighbors[to] == null)
                return false;

            var season = state.Window;
            var throneBlocked = season != null && nowSeconds < season.StartsAt.ToUnixTimeSeconds() + throneOpensAfterSeconds;
            if (throneBlocked && (from == throneId || to == throneId))
                return false;

            var marchLevel = 0;
            var avoidsFlood = false;
            if (army != null)
            {
                for (var index = 0; index < army.Units.Count; index++)
                {
                    var unit = army.Units[index];
                    if (unit.Hp <= 0 || unit.Unit == null)
                        continue;
                    if (unit.Unit.StratagemId == FloodScroll)
                        avoidsFlood = true;
                    if (unit.Unit.StratagemId == MarchScroll)
                        marchLevel = Math.Max(marchLevel, Math.Max(1, unit.Unit.StratagemLevel));
                }
            }

            var edgeSeconds = marchLevel == 0 ? baseSeconds :
                Math.Max(minimumSeconds, (int)Math.Round(baseSeconds / (1 + speed.At(marchLevel)), MidpointRounding.AwayFromZero));
            var floodSeconds = (int)Math.Ceiling(edgeSeconds * floodMultiplier);
            var grain = (long)Math.Round(grainPerEdge * (1 - costReduction.At(marchLevel)), MidpointRounding.AwayFromZero);

            Span<int> distances = stackalloc int[NodeCount + 1];
            Span<int> entryCosts = stackalloc int[NodeCount + 1];
            Span<bool> visited = stackalloc bool[NodeCount + 1];
            visited.Clear();
            distances.Fill(int.MaxValue);
            for (var node = 1; node <= NodeCount; node++)
                entryCosts[node] = !avoidsFlood && state.GetNode(node)?.FloodUntil > nowSeconds ? floodSeconds : edgeSeconds;
            if (throneBlocked)
                visited[throneId] = true;

            distances[to] = 0;
            // Reverse costs, then choose the smallest valid next node for ties.
            for (var pass = 0; pass < NodeCount; pass++)
            {
                var current = 0;
                for (var node = 1; node <= NodeCount; node++)
                    if (!visited[node] && distances[node] < distances[current])
                        current = node;
                if (current == 0 || current == from)
                    break;

                visited[current] = true;
                var candidate = distances[current] + entryCosts[current];
                foreach (var previous in neighbors[current])
                    if (!visited[previous] && candidate < distances[previous])
                        distances[previous] = candidate;
            }

            var total = distances[from];
            if (total == int.MaxValue)
                return false;

            Span<byte> route = stackalloc byte[NodeCount];
            var length = 0;
            for (var current = from; current != to;)
            {
                var next = 0;
                foreach (var adjacent in neighbors[current])
                {
                    if (distances[adjacent] == distances[current] - entryCosts[adjacent])
                    {
                        next = adjacent;
                        break;
                    }
                }
                if (next == 0 || length >= route.Length)
                    return false;

                route[length++] = (byte)next;
                current = next;
            }

            if (length > destination.Length)
                return false;

            route.Slice(0, length).CopyTo(destination);
            preview = new SandtableRoutePreview(length, total, grain * length);
            return true;
        }

        private readonly struct MarchModifier
        {
            private readonly double first;
            private readonly double maximum;

            public MarchModifier(JToken parameter)
            {
                first = (double)parameter["lv1"];
                maximum = (double)parameter["max"];
            }

            public double At(int level) => level == 0 ? 0 : first + (maximum - first) * (Math.Min(10, level) - 1) / 9;
        }
    }
}
