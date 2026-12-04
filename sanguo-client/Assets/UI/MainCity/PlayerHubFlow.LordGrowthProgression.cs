using System;
using System.Collections.Generic;
using System.Globalization;
using System.Linq;
using Newtonsoft.Json.Linq;
using Sanguo.Domains.Growth;
using Sanguo.Domains.Shared;
using Sanguo.UI.Growth.Lord;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        private readonly Dictionary<string, JToken> _lordProgressionTables = new(StringComparer.Ordinal);
        private AccountGrowth _codexCollection;
        private LordCodexViewState _codex;

        private JToken LordProgressionTable(string name)
        {
            if (!_lordProgressionTables.TryGetValue(name, out var table))
                _lordProgressionTables.Add(name, table = _app.Config.GetTable(name));
            return table;
        }

        private IReadOnlyList<(string Key, string Name)> LordEliteOptions() => LordProgressionTable("growth_details")["elite_troops"]
            .Select(row => ((string)row["name"], (string)row["name"])).ToArray();

        private string BindLordProgression(LordGrowthViewState state, GrowthStatus status, AccountGrowth collection, string selectedKey, string opening)
        {
            var account = status.Growth.Account;
            var moduleId = state.SelectedModuleId;
            switch (moduleId)
            {
                case 17:
                    return BindLordMount(state, status, selectedKey, opening);
                case 18:
                    return BindLordTreasure(state, status, selectedKey, opening);
                case 19:
                    return BindLordAdvisor(state, status, selectedKey, opening);
                case 20:
                    return BindLordResidence(state, status, selectedKey, opening);
                case 21:
                    if (collection == null || opening != null) { state.StatusText = opening; return null; }
                    state.Codex = BindLordCodex(collection);
                    return null;
                case 22:
                    if (collection == null || opening != null) { state.StatusText = opening; return null; }
                    var bonds = new List<LordGrowthOptionView>();
                    foreach (var row in LordProgressionTable("growth_details")["bonds"])
                    {
                        var groups = (JArray)row["one_from_each"];
                        int met = groups.Count(group => group.Any(id => collection.OwnedStars.ContainsKey(((int)id).ToString(CultureInfo.InvariantCulture))));
                        bonds.Add(new LordGrowthOptionView { Key = (string)row["id"], Name = (string)row["name"], IsOpen = true,
                            ProgressText = $"{met}/{groups.Count} 组·{(met == groups.Count && opening == null ? "已共鸣" : "未共鸣")}", LockReason = opening });
                    }
                    state.Options = bonds;
                    state.StatusText = opening;
                    return state.SelectedKey = bonds.Any(row => row.Key == selectedKey) ? selectedKey : bonds.FirstOrDefault()?.Key;
                case 23:
                    return BindNobility(state, status, opening);
                case 24:
                    return BindLordAcademy(state, status, selectedKey, opening);
                case 28:
                    return BindLordEquipment(state, status, selectedKey, opening);
                case 29:
                    return BindBanner(state, status, opening);
                case 31:
                case 32:
                    return BindLordCollection(state, status, selectedKey, opening);
                default:
                    return null;
            }
        }

        private LordCodexViewState BindLordCodex(AccountGrowth collection)
        {
            if (ReferenceEquals(collection, _codexCollection)) return _codex;
            const int maxLevel = 100;
            const int pointsPerLevel = 100;
            var generals = _app.Config.Generals;
            var entries = new LordCodexEntryView[generals.Count];
            int index = 0;
            foreach (var entry in generals.OrderBy(entry => entry.Key))
            {
                string key = entry.Key.ToString(CultureInfo.InvariantCulture);
                bool collected = collection.OwnedStars.ContainsKey(key);
                int peak = collection.PeakAwakening.GetValueOrDefault(key);
                entries[index++] = new LordCodexEntryView(entry.Key, entry.Value.Name, collected, peak,
                    collected ? 10 + peak * 2 : 0);
            }

            int points = collection.OwnedStars.Count * 10 + collection.PeakAwakening.Values.Sum() * 2;
            int level = Math.Min(maxLevel, points / pointsPerLevel);
            int toNextLevel = level == maxLevel ? 0 : (level + 1) * pointsPerLevel - points;
            _codex = new LordCodexViewState(collection.OwnedStars.Count, generals.Count, points, level,
                maxLevel, toNextLevel, level * 150, entries);
            _codexCollection = collection;
            return _codex;
        }

        private string BindNobility(LordGrowthViewState state, GrowthStatus status, string opening)
        {
            var catalog = LordProgressionTable("nobility_catalog");
            var ranks = (JArray)catalog["regular"];
            var progression = catalog["progression"];
            var input = progression["xp_item"];
            string item = (string)input["item_id"];
            long perUnit = (long)input["xp_each"];
            int rank = status.Growth.Account.NobilityRank;
            var current = rank == 0 ? progression["unranked"] : ranks[rank - 1];
            long xp = Math.Max((long?)current["total_exp"] ?? 0, status.Growth.Numbers.GetValueOrDefault("23:nobility_xp"));
            state.StatusText = $"{current["name"]} · 功勋 {xp:N0}";
            if (rank >= ranks.Count) return null;
            var next = ranks[rank];
            long remaining = (long)next["total_exp"] - xp;
            long count = (remaining + perUnit - 1) / perUnit;
            state.Options = new[] { new LordGrowthOptionView { Key = "next", Name = (string)next["name"],
                ProgressText = $"{xp:N0}/{(long)next["total_exp"]:N0} 功勋", IsOpen = true } };
            if (count > 0)
            {
                long available = _app.Inventory.Store.Snapshot.QuantityOf(item);
                long spend = Math.Min(count, Math.Max(1, available));
                var operation = new GrowthOperation(GrowthAction.Feed, status.Version, 23,
                    ingredients: new[] { new GrowthIngredient(item, spend) });
                state.Actions = new[] { LordOperation(operation, "投入功勋章", opening, new AssetAmount(item, spend)) };
            }
            return state.SelectedKey = "next";
        }

        private string BindBanner(LordGrowthViewState state, GrowthStatus status, string opening)
        {
            var rule = LordProgressionTable("lord_equipment")["banner"];
            var ranks = (JArray)rule["stages"];
            int stars = status.Growth.Account.BannerStars;
            int maximum = (int)rule["max_stars"];
            int unlock = (int)rule["unlock_account_level"];
            state.StatusText = $"{rule["name"]} · {stars}/{maximum} 星";
            if (stars >= maximum) return null;
            var next = ranks[stars];
            string cost = (string)rule["material_id"];
            state.Options = new[] { new LordGrowthOptionView { Key = "banner", Name = (string)next["name"],
                ProgressText = $"下一星 · {stars + 1}", IsOpen = true } };
            var operation = new GrowthOperation(GrowthAction.Upgrade, status.Version, 29, targetRank: stars + 1);
            var reason = opening ?? (status.Growth.Account.Level < unlock ? $"主公 Lv.{unlock} 开放" : null);
            state.Actions = new[] { LordOperation(operation, "军旗升星", reason, new AssetAmount(cost, (long)next["cost"][cost])) };
            return state.SelectedKey = "banner";
        }

        private string BindLordCollection(LordGrowthViewState state, GrowthStatus status, string selected, string opening)
        {
            int module = state.SelectedModuleId;
            var account = status.Growth.Account;
            var catalog = LordProgressionTable("lord_collections");
            var rules = catalog["rules"];
            var family = catalog["collections"][module == 31 ? "lord_artifact" : "antique"];
            var ranks = module == 31 ? account.Artifacts : account.Antiques;
            var entries = family["entries"];
            int max = (int)rules["max_level"];
            var list = new List<LordGrowthOptionView>();
            JToken active = null;
            foreach (var row in entries)
            {
                var id = (string)row["id"];
                int rank = ranks.GetValueOrDefault(id);
                if (active == null || id == selected) active = row;
                list.Add(new LordGrowthOptionView { Key = id, Name = (string)row["name"], IsOpen = true,
                    ProgressText = rank > 0 ? $"Lv.{rank}/{max}" : "未收藏" });
            }
            state.StatusText = $"已收藏 {ranks.Count}/{list.Count} 件";
            state.Options = list;
            if (active == null) return null;
            string key = (string)active["id"];
            state.SelectedKey = key;
            int current = ranks.GetValueOrDefault(key);
            if (current >= max) return key;
            int start = (int)rules["unlock_level"];
            var cost = current == 0 ? new AssetAmount((string)active["unlock_item_id"], (long)rules["unlock_shards"]) :
                new AssetAmount((string)family["item_id"], (long)family["level_costs"][current - start]);
            var action = current == 0 ? GrowthAction.Unlock : GrowthAction.Upgrade;
            var operation = new GrowthOperation(action, status.Version, module, targetRank: current == 0 ? 0 : current + 1, key: key);
            state.Actions = new[] { LordOperation(operation, current == 0 ? "解锁藏品" : "升级藏品", opening, cost) };
            return key;
        }

        private LordGrowthActionView LordOperation(GrowthOperation operation, string label, string opening, params AssetAmount[] costs)
        {
            var missing = costs.FirstOrDefault(cost => _app.Inventory.Store.Snapshot.QuantityOf(cost.ItemId) < cost.Quantity);
            var reason = opening ?? (missing == null ? null : $"{ItemName(missing.ItemId)}不足");
            return new LordGrowthActionView
            {
                Intent = new LordGrowthIntent(operation), Name = label, LockReason = reason, CanExecute = reason == null,
                Costs = Rewards(costs), RequiresConfirmation = costs.Length > 0
            };
        }
    }
}
