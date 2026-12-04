using System;
using System.Collections.Generic;
using System.Globalization;
using System.Linq;
using System.Numerics;
using Newtonsoft.Json.Linq;
using Sanguo.Domains.Growth;
using Sanguo.Domains.Shared;
using Sanguo.UI.Growth.Lord;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        private string BindLordAcademy(LordGrowthViewState view, GrowthStatus status, string selected, string opening)
        {
            var catalog = LordProgressionTable("academy_rules");
            var levels = status.Growth.Account.Technology;
            var keys = catalog["technologies"].ToDictionary(technology => (string)technology["id"]);
            var options = new List<LordGrowthOptionView>();
            foreach (var item in keys)
                options.Add(LordOption(item.Key, (string)item.Value["name"], $"Lv.{levels.GetValueOrDefault(item.Key):N0}"));
            string active = SelectLordOption(view, options, selected);
            var rule = keys[active];
            var target = levels.GetValueOrDefault(active) + BigInteger.One;
            var previous = (string)rule["prerequisite"];
            int required = (int)rule["prerequisite_level"];
            string restriction = opening;
            if (!string.IsNullOrEmpty(previous) && levels.GetValueOrDefault(previous) < required)
                restriction ??= $"需先将 {keys[previous]["name"]} 研究至 Lv.{required}";

            status.Growth.AcademyProjects.TryGetValue(active, out var project);
            int lastLegacyTier = (int)catalog["cost_formula"]["legacy_end"];
            var materials = new List<AssetAmount>();
            var detail = new List<string>();
            foreach (var row in catalog["costs"])
            {
                var key = (string)row["item_id"];
                var quoted = project == null ? AcademyCost(row, target, lastLegacyTier) : project.Quoted.GetValueOrDefault(key);
                var paid = project?.Paid.GetValueOrDefault(key) ?? BigInteger.Zero;
                var shortage = BigInteger.Max(BigInteger.Zero, quoted - paid);
                long available = _app.Inventory.Store.Snapshot.QuantityOf(key);
                long count = (long)BigInteger.Min(shortage, available);
                if (count > 0) materials.Add(new AssetAmount(key, count));
                detail.Add($"{ItemName(key)} {paid:N0}/{quoted:N0}");
            }
            view.StatusText = $"研究目标 Lv.{target:N0} · {string.Join(" · ", detail)}";
            if (materials.Count > 0)
            {
                var ingredients = materials.Select(material => new GrowthIngredient(material.ItemId, material.Quantity));
                var operation = new GrowthOperation(GrowthAction.Deposit, status.Version, 24, key: active, ingredients: ingredients);
                view.Actions = new[] { LordOperation(operation, "投入研究材料", restriction, materials.ToArray()) };
            }
            else view.StatusText += " · 无可投入材料";
            return active;
        }

        private static BigInteger AcademyCost(JToken row, BigInteger target, int legacyEnd)
        {
            var legacy = row["legacy_target_1_to_20"];
            if (target <= legacyEnd) return BigInteger.Parse((string)legacy[(int)target - 1], CultureInfo.InvariantCulture);
            var n = target - legacyEnd;
            var last = BigInteger.Parse((string)legacy[legacyEnd - 1], CultureInfo.InvariantCulture);
            var delta = BigInteger.Parse((string)row["legacy_terminal_increment"], CultureInfo.InvariantCulture);
            var acceleration = BigInteger.Parse((string)row["increment_acceleration"], CultureInfo.InvariantCulture);
            return last + delta * n + acceleration * n * (n + 1) / 2;
        }

        private string BindLordResidence(LordGrowthViewState view, GrowthStatus status, string selected, string opening)
        {
            var catalog = LordProgressionTable("residence_catalog");
            var acquisition = catalog["acquisition"];
            var commissioning = catalog["commissions"];
            var snapshot = status.Growth.Residence;
            var rows = new List<LordGrowthOptionView>();
            var indexed = new Dictionary<string, JToken>();
            foreach (var row in catalog["characters"])
            {
                string id = ((int)row["id"]).ToString(CultureInfo.InvariantCulture);
                bool owned = status.Growth.Account.Residence.TryGetValue(id, out int affinity);
                string shards = (string)row["shard_item_id"];
                long has = _app.Inventory.Store.Snapshot.QuantityOf(shards);
                rows.Add(LordOption(id, (string)row["name"], owned ? $"亲密 {affinity}" : $"碎片 {has:N0}/{acquisition["synthesis"]["required_shards"]}"));
                indexed.Add(id, row);
            }
            string active = SelectLordOption(view, rows, selected);
            var character = indexed[active];
            var actions = new List<LordGrowthActionView>();
            bool haveCharacter = status.Growth.Account.Residence.TryGetValue(active, out int current);
            int visits = (int)acquisition["daily_free_visits"] + (snapshot?.BonusVisitsClaimed ?? 0) - (snapshot?.VisitsUsed ?? 0);
            int starts = (int)commissioning["account_daily_starts"] - (snapshot?.CommissionsStarted ?? 0);
            int slots = (int)commissioning["slots"] - (snapshot?.Commissions.Count ?? 0);
            view.StatusText = $"今日剩余 {Math.Max(0, visits)} 次拜访 · {Math.Max(0, starts)} 次委派 · {Math.Max(0, slots)} 个空闲委派位";
            var shard = (string)character["shard_item_id"];
            long required = (long)acquisition["synthesis"]["required_shards"];
            if (!haveCharacter)
            {
                var release = acquisition["release_batches"].First(row => (int)row["id"] == (int)character["source"]["batch"]);
                int minDay = (int)release["server_day"];
                int minStage = (int)release["clear_stage_id"];
                var reason = opening ?? (status.Growth.Account.ServerDay < minDay || status.Growth.Account.ClearedStage < minStage
                    ? $"开服第 {minDay} 日且通关 {minStage} 关开放" : visits <= 0 ? "今日拜访次数已用完" :
                    _app.Inventory.Store.Snapshot.QuantityOf(shard) >= required ? "碎片已足，可合成" : null);
                actions.Add(LordOperation(new GrowthOperation(GrowthAction.Visit, status.Version, 20, key: active), "拜访", reason));
                actions.Add(LordOperation(new GrowthOperation(GrowthAction.Synthesize, status.Version, 20, key: active), "解锁府邸成员", opening,
                    new AssetAmount(shard, required)));
            }
            else
            {
                var levelRules = LordProgressionTable("growth_upgrades")["modules"].First(row => (int)row["module_id"] == 20);
                if (current < (int)levelRules["max_rank"])
                    actions.Add(LordOperation(new GrowthOperation(GrowthAction.Upgrade, status.Version, 20, targetRank: current + 1, key: active),
                        "提高亲密", opening, LordRankCosts(levelRules, current)));
                int id = (int)character["id"];
                int minAffinity = (int)commissioning["start_affinity"];
                bool occupied = snapshot?.Commissions.Values.Any(project => project.CharacterId == id) == true;
                var commissionLock = opening ?? (current < minAffinity ? $"需亲密 {minAffinity}" : occupied ? "该成员正在委派" :
                    slots <= 0 || starts <= 0 ? "委派位或今日次数已用完" : null);
                string office = (string)character["office"];
                foreach (string key in commissioning["offices"][office]["projects"].Values<string>())
                {
                    var project = commissioning["projects"][key];
                    var action = LordOperation(new GrowthOperation(GrowthAction.CommissionStart, status.Version, 20, key: active, projectId: key),
                        $"委派 {project["name"]}", commissionLock);
                    action.DetailText = $"基础耗时 {project["duration_minutes"]} 分钟 · {ItemName((string)project["reward"]["item_id"])} ×{project["reward"]["quantity"]}";
                    action.RequiresConfirmation = true;
                    actions.Add(action);
                }
            }
            if (snapshot?.CommissionCompletedToday == true && snapshot.BonusVisitsClaimed < (int)acquisition["bonus_visits_per_day"])
                actions.Add(LordOperation(new GrowthOperation(GrowthAction.VisitBonus, status.Version, 20), "领取今日加赠拜访", opening));
            if (snapshot != null)
                foreach (var job in snapshot.Commissions)
                {
                    var project = commissioning["projects"][job.Value.ProjectId];
                    var until = DateTimeOffset.FromUnixTimeSeconds(job.Value.CompletesAt);
                    var reason = opening ?? (_app.Clock.ShanghaiNow < until ? $"{BeijingTime(until)} 完成" : null);
                    actions.Add(LordOperation(new GrowthOperation(GrowthAction.CommissionClaim, status.Version, 20, key: job.Key),
                        $"领取委派奖励 · {project?["name"]}", reason));
                }
            view.Actions = actions;
            return active;
        }
    }
}
