using System;
using System.Collections.Generic;
using System.Collections.ObjectModel;
using System.IO;
using System.Security.Cryptography;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Newtonsoft.Json.Linq;

namespace Sanguo.Config
{
    public sealed class ConfigRepository
    {
        public static IReadOnlyList<string> FileNames { get; } = Array.AsReadOnly(new[]
        {
            "academy_rules.json", "account_home.json", "activities.json", "advisors_catalog.json",
            "campaign.json", "cities_sheji.json", "combat_rules.json", "economy.json", "formation_rules.json",
            "gacha_pools.json", "gem_catalog.json", "general_skills.json", "generals.json", "growth_details.json",
            "growth_system.json", "growth_upgrades.json", "hero_growth.json", "imperial_rules.json", "items.json",
            "legion_operations.json", "liveops_events.json", "lord_collections.json", "lord_equipment.json",
            "mount_catalog.json", "nobility_catalog.json", "pve_dungeons.json", "pvp_seasons.json",
            "residence_catalog.json", "sandtable_map.json", "sandtable_rules.json", "shops.json", "stratagems.json",
            "tasks_rewards.json", "treasure_catalog.json", "vip_commercial.json"
        });

        private readonly Dictionary<string, JToken> _tables;

        private ConfigRepository(Dictionary<string, JToken> tables, List<ConfigDigest> digests, string digest)
        {
            _tables = tables;
            Digests = digests.AsReadOnly();
            BundleSha256 = digest;
            Generals = Index(tables["generals.json"], row => new GeneralConfig(row), entry => entry.Id);
            Items = Index(tables["items.json"]["items"], row => new ItemConfig(row), entry => entry.Id);
            Stratagems = Index(tables["stratagems.json"], row => new StratagemConfig(row), entry => entry.Id);
            GrowthModules = Index(tables["growth_system.json"]["modules"], row => new GrowthModuleConfig(row), entry => entry.Id);
            HeroQualities = new List<string>(((JObject)tables["growth_system.json"]["permanent_quality_caps"])
                .ToObject<Dictionary<string, JToken>>().Keys).AsReadOnly();
            MainStages = Index(tables["campaign.json"]["stages"], row => new StageConfig(row), entry => entry.Id);
            EliteStages = Index(tables["campaign.json"]["elite"], row => new StageConfig(row), entry => entry.Id);
            ShejiCities = BuildCities(tables["cities_sheji.json"]);
            SandtableNodes = BuildMap(tables["sandtable_map.json"]);
            Pve = new PveConfig(tables["pve_dungeons.json"]);
        }

        public IReadOnlyList<ConfigDigest> Digests { get; }
        public string BundleSha256 { get; }
        public IReadOnlyList<string> HeroQualities { get; }
        public IReadOnlyDictionary<int, GeneralConfig> Generals { get; }
        public IReadOnlyDictionary<string, ItemConfig> Items { get; }
        public IReadOnlyDictionary<int, StratagemConfig> Stratagems { get; }
        public IReadOnlyDictionary<int, GrowthModuleConfig> GrowthModules { get; }
        public IReadOnlyDictionary<int, StageConfig> MainStages { get; }
        public IReadOnlyDictionary<int, StageConfig> EliteStages { get; }
        public IReadOnlyDictionary<int, ShejiCityConfig> ShejiCities { get; }
        public IReadOnlyDictionary<int, SandtableNode> SandtableNodes { get; }
        public PveConfig Pve { get; }

        public JToken GetTable(string name)
        {
            if (!name.EndsWith(".json", StringComparison.Ordinal))
                name += ".json";
            return _tables[name].DeepClone();
        }

        public static Task<ConfigRepository> LoadAsync(IConfigSource source, CancellationToken cancellationToken = default) =>
            LoadAsync(source, null, cancellationToken);

        public static async Task<ConfigRepository> LoadAsync(IConfigSource source, string expectedDigest,
            CancellationToken cancellationToken = default)
        {
            if (source == null) throw new ArgumentNullException(nameof(source));

            var tables = new Dictionary<string, JToken>(FileNames.Count, StringComparer.Ordinal);
            var digests = new List<ConfigDigest>(FileNames.Count);
            var digestContent = new StringBuilder(FileNames.Count * 90);
            using var sha256 = SHA256.Create();
            foreach (string name in FileNames)
            {
                cancellationToken.ThrowIfCancellationRequested();
                byte[] bytes = await source.ReadAsync(name, cancellationToken);
                string sha = Hash(sha256, bytes);
                using var stream = new MemoryStream(bytes, false);
                using var text = new StreamReader(stream, new UTF8Encoding(false, true));
                using var json = new JsonTextReader(text) { DateParseHandling = DateParseHandling.None, MaxDepth = 64 };
                var table = JToken.Load(json, new JsonLoadSettings { DuplicatePropertyNameHandling = DuplicatePropertyNameHandling.Error });
                if (!(table is JObject || table is JArray) || json.Read())
                    throw new InvalidDataException("配置表格式错误：" + name);
                tables.Add(name, table);
                digests.Add(new ConfigDigest(name, table is JObject ? (string)table["version"] : null, sha));
                digestContent.Append(name).Append(':').Append(sha).Append('\n');
            }

            string digest = Hash(sha256, Encoding.UTF8.GetBytes(digestContent.ToString()));
            if (expectedDigest != null && !string.Equals(expectedDigest, digest, StringComparison.OrdinalIgnoreCase))
                throw new InvalidDataException("共享配置版本摘要不匹配。");
            cancellationToken.ThrowIfCancellationRequested();
            return new ConfigRepository(tables, digests, digest);
        }

        private static string Hash(SHA256 algorithm, byte[] bytes) =>
            BitConverter.ToString(algorithm.ComputeHash(bytes)).Replace("-", "").ToLowerInvariant();

        private static IReadOnlyDictionary<TKey, TValue> Index<TKey, TValue>(
            IEnumerable<JToken> rows, Func<JToken, TValue> convert, Func<TValue, TKey> key)
        {
            var values = new Dictionary<TKey, TValue>();
            foreach (var row in rows)
            {
                var entry = convert(row);
                values.Add(key(entry), entry);
            }
            return new ReadOnlyDictionary<TKey, TValue>(values);
        }

        private static IReadOnlyDictionary<int, ShejiCityConfig> BuildCities(JToken table)
        {
            var cities = new Dictionary<int, ShejiCityConfig>();
            foreach (var row in table)
            {
                int id = (int)row["id_start"];
                foreach (var name in row["names_by_id"])
                {
                    cities.Add(id, new ShejiCityConfig(id, (string)name, row));
                    id++;
                }
                if (id - 1 != (int)row["id_end"])
                    throw new InvalidDataException("社稷城市编号与名称数量不匹配。");
            }
            return new ReadOnlyDictionary<int, ShejiCityConfig>(cities);
        }

        private static IReadOnlyDictionary<int, SandtableNode> BuildMap(JToken table)
        {
            var neighbors = new Dictionary<int, List<int>>();
            foreach (var row in table["nodes"])
                neighbors.Add((int)row["id"], new List<int>());
            foreach (var edge in table["undirected_edges"])
            {
                int a = (int)edge[0];
                int b = (int)edge[1];
                if (a == b || !neighbors.TryGetValue(a, out var from) || !neighbors.TryGetValue(b, out var to) ||
                    from.Contains(b))
                    throw new InvalidDataException("九州地图有无效或重复的边。");
                from.Add(b);
                to.Add(a);
            }
            return Index(table["nodes"], row => new SandtableNode(row, neighbors[(int)row["id"]]), entry => entry.Id);
        }
    }
}
