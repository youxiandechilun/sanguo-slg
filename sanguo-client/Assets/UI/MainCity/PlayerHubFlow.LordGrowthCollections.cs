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
        private string BindLordMount(LordGrowthViewState view, GrowthStatus status, string selected, string opening)
        {
            var mounts = LordProgressionTable("mount_catalog");
            var track = mounts["normal_progress"];
            var forms = (JArray)mounts["regular_forms"];
            int rank = Math.Max(status.Growth.Account.MountRank, (int)track["starting_rank"]);
            long xp = Math.Max((long)forms[rank - 1]["total_xp"], status.Growth.Numbers.GetValueOrDefault("17:mount_xp"));
            var entries = new List<LordGrowthOptionView> { LordOption("feed", (string)forms[rank - 1]["name"], $"{rank}/{forms.Count} 阶 · {xp:N0} 经验") };
            var detail = LordProgressionTable("growth_details")["mount_tack"];
            foreach (var key in mounts["legacy"]["gear"]["slot_item_ids"].Values<string>())
            {
                int current = status.Growth.Account.MountTack.GetValueOrDefault(key);
                entries.Add(LordOption(key, ItemName(key), $"Lv.{current}/{detail["max_level"]}"));
            }

            var special = new Dictionary<string, JToken>(StringComparer.Ordinal);
            foreach (var row in mounts["special_mounts"])
            {
                int id = (int)row["id"];
                var key = $"mount:{id}";
                bool owned = status.Growth.Account.Mounts.Contains(id);
                special.Add(key, row);
                entries.Add(LordOption(key, (string)row["name"], owned ? "已收藏" : "未收藏"));
            }

            string active = SelectLordOption(view, entries, selected);
            var actions = new List<LordGrowthActionView>();
            if (active == "feed" && rank < forms.Count)
            {
                long next = (long)forms[rank]["total_xp"];
                view.StatusText = $"下一形态 {forms[rank]["name"]} · 需 {next:N0} 经验";
                foreach (var material in ((JObject)track["materials_xp"]).Properties())
                    actions.Add(LordFeedAction(status, 17, material.Name, (long)material.Value, next - xp, opening, "喂养"));
            }
            else if (special.TryGetValue(active, out var mount))
            {
                string item = (string)mount["legacy_item_id"];
                view.StatusText = (string)mount["appearance"];
                if (!string.IsNullOrEmpty(item) && !status.Growth.Account.Mounts.Contains((int)mount["id"]))
                    actions.Add(LordOperation(new GrowthOperation(GrowthAction.Acquire, status.Version, 17, itemId: item), "收藏名驹", opening, new AssetAmount(item, 1)));
            }
            else if (active != "feed")
            {
                int level = status.Growth.Account.MountTack.GetValueOrDefault(active);
                if (level < (int)detail["max_level"])
                {
                    var costs = new List<AssetAmount> { new((string)detail["cost_item_id"], (long)detail["quantity_per_target_level"] * (level + 1)) };
                    if (level == 0) costs.Add(new AssetAmount(active, 1));
                    var operation = new GrowthOperation(GrowthAction.Tack, status.Version, 17, targetRank: level + 1, key: active);
                    actions.Add(LordOperation(operation, level == 0 ? "装配马具" : "升级马具", opening, costs.ToArray()));
                }
            }
            view.Actions = actions;
            return active;
        }

        private string BindLordTreasure(LordGrowthViewState view, GrowthStatus status, string selected, string opening)
        {
            var catalog = LordProgressionTable("treasure_catalog");
            var progress = catalog["progression"];
            var ranks = (JArray)catalog["regular"];
            int rank = Math.Max(status.Growth.Account.TreasureRank, (int)progress["initial_rank"]);
            long xp = Math.Max((long)ranks[rank - 1]["total_exp"], status.Growth.Numbers.GetValueOrDefault("18:treasure_xp"));
            var entries = new List<LordGrowthOptionView> { LordOption("feed", (string)ranks[rank - 1]["name"], $"{rank}/{ranks.Count} 阶 · {xp:N0} 经验") };
            var aliases = ((JObject)catalog["legacy"]["item_alias"]).Properties().ToDictionary(property => (string)property.Value, property => property.Name);
            foreach (var row in catalog["special"])
            {
                string id = (string)row["id"];
                entries.Add(LordOption(id, (string)row["name"], status.Growth.Account.Treasures.Contains(id) ? "已收藏" : "未收藏"));
            }

            string active = SelectLordOption(view, entries, selected);
            if (active == "feed" && rank < ranks.Count)
            {
                var input = progress["xp_item"];
                long next = (long)ranks[rank]["total_exp"];
                view.StatusText = $"下一阶 {ranks[rank]["name"]} · 需 {next:N0} 经验";
                view.Actions = new[] { LordFeedAction(status, 18, (string)input["item_id"], (long)input["xp_each"], next - xp, opening, "研习珍宝") };
            }
            else if (aliases.TryGetValue(active, out var asset))
            {
                var duplicate = status.Growth.Account.Treasures.Contains(active);
                view.Actions = new[] { LordOperation(new GrowthOperation(GrowthAction.Acquire, status.Version, 18, itemId: asset),
                    duplicate ? "兑换重复珍宝" : "收藏珍宝", opening, new AssetAmount(asset, 1)) };
            }
            return active;
        }

        private string BindLordAdvisor(LordGrowthViewState view, GrowthStatus status, string selected, string opening)
        {
            var catalog = LordProgressionTable("advisors_catalog");
            var acquisition = catalog["acquisition"];
            var ranks = status.Growth.Ranks;
            int activeId = status.Growth.Account.AdvisorId;
            var options = new List<LordGrowthOptionView>();
            var definitions = new Dictionary<string, JToken>();
            foreach (var row in catalog["advisors"])
            {
                int id = (int)row["id"];
                string key = id.ToString(CultureInfo.InvariantCulture);
                bool hired = ranks.TryGetValue($"19:{key}", out int level);
                string progress = id == activeId ? $"已任命 · Lv.{status.Growth.Account.AdvisorRank}" :
                    hired ? $"已拥有 · Lv.{level}" : $"拜访 {ranks.GetValueOrDefault($"advisor:visits:{key}")}/{row["source"]["required_visits"]}";
                options.Add(LordOption(key, (string)row["name"], progress));
                definitions.Add(key, row);
            }
            string active = SelectLordOption(view, options, selected);
            var option = definitions[active];
            var source = option["source"];
            var legacy = catalog["ownership"]["legacy"];
            int advisor = (int)option["id"];
            bool owns = ranks.TryGetValue($"19:{active}", out int current) || activeId == advisor;
            if (activeId == advisor) current = Math.Max(current, status.Growth.Account.AdvisorRank);
            var actions = new List<LordGrowthActionView>();
            var table = LordProgressionTable("growth_upgrades")["modules"].First(value => (int)value["module_id"] == 19);
            if (owns)
            {
                int cap = (int)table["max_rank"];
                if (current < cap)
                {
                    var expenses = LordRankCosts(table, current);
                    actions.Add(LordOperation(new GrowthOperation(GrowthAction.Upgrade, status.Version, 19, targetRank: current + 1, key: active),
                        "升级军师", opening, expenses));
                }
                if (activeId != advisor)
                    actions.Add(LordOperation(new GrowthOperation(GrowthAction.Appoint, status.Version, 19, key: active), "任命军师", opening));
            }
            else
            {
                int batch = (int)source["batch"];
                var window = acquisition["batches"].First(value => (int)value["id"] == batch);
                int day = (int)window["server_day"];
                int stage = (int)window["clear_stage_id"];
                long used = status.Growth.Numbers.GetValueOrDefault("advisor:visit_day") == _app.Clock.BusinessDay
                    ? status.Growth.Numbers.GetValueOrDefault("advisor:visit_count") : 0;
                long remaining = Math.Max(0, (long)acquisition["free_visits_per_day"] - used);
                var reason = opening ?? (status.Growth.Account.ServerDay < day || status.Growth.Account.ClearedStage < stage
                    ? $"开服第 {day} 日且主线通关 {stage} 关开放" : remaining <= 0 ? "今日拜访次数已用完" : null);
                actions.Add(LordOperation(new GrowthOperation(GrowthAction.Consult, status.Version, 19, key: active), "拜访军师", reason));
                view.StatusText = $"今日拜访剩余 {remaining:N0} 次";
                if (legacy["ids"].Values<int>().Contains(advisor))
                {
                    var cost = legacy["unlock_cost"];
                    actions.Add(LordOperation(new GrowthOperation(GrowthAction.Unlock, status.Version, 19, key: active), "聘请军师", opening,
                        new AssetAmount((string)cost["item_id"], (long)cost["quantity"])));
                }
            }
            var item = (string)source["item_id"];
            if (!string.IsNullOrEmpty(item))
                actions.Add(LordOperation(new GrowthOperation(GrowthAction.Acquire, status.Version, 19, key: active), owns ? "兑换重复信物" : "使用军师信物", opening,
                    new AssetAmount(item, 1)));
            view.Actions = actions;
            return active;
        }

        private LordGrowthActionView LordFeedAction(GrowthStatus status, int module, string item, long unit, long needed, string opening, string name)
        {
            long units = Math.Max(1, (needed + unit - 1) / unit);
            long count = Math.Min(units, Math.Max(1, _app.Inventory.Store.Snapshot.QuantityOf(item)));
            var action = new GrowthOperation(GrowthAction.Feed, status.Version, module, ingredients: new[] { new GrowthIngredient(item, count) });
            return LordOperation(action, $"{name} {ItemName(item)}", opening, new AssetAmount(item, count));
        }

        private static AssetAmount[] LordRankCosts(JToken table, int rank)
        {
            int index = Math.Max(0, rank - (int)table["start_rank"]);
            return table["costs"].Select(row => new AssetAmount((string)row["item_id"], (long)row["quantities"][index]))
                .Where(cost => cost.Quantity > 0).ToArray();
        }

        private static LordGrowthOptionView LordOption(string key, string name, string progress) => new LordGrowthOptionView
        {
            Key = key, Name = name, ProgressText = progress, IsOpen = true
        };

        private static string SelectLordOption(LordGrowthViewState view, List<LordGrowthOptionView> options, string key)
        {
            view.Options = options;
            return view.SelectedKey = options.Any(row => row.Key == key) ? key : options[0].Key;
        }
    }
}
