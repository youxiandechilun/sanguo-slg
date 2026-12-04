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
        private string BindLordEquipment(LordGrowthViewState view, GrowthStatus status, string selected, string opening)
        {
            var rules = LordProgressionTable("lord_equipment")["equipment"];
            var account = status.Growth.Account;
            var details = rules["slots"].ToDictionary(row => (string)row["id"]);
            var choices = new List<LordGrowthOptionView>();
            foreach (var detail in details)
            {
                account.LordEquipment.TryGetValue(detail.Key, out var item);
                string reason = EquipmentLock(account, detail.Value, opening);
                choices.Add(LordOption(detail.Key, $"{detail.Value["part"]} · {detail.Value["name"]}",
                    reason ?? $"强化 {item?.Enhance ?? 0} · 精炼 {item?.Refine ?? 0}"));
            }
            string active = SelectLordOption(view, choices, selected);
            account.LordEquipment.TryGetValue(active, out var piece);
            int enhance = piece?.Enhance ?? 0;
            int refine = piece?.Refine ?? 0;
            int gem = piece?.GemLevel ?? 0;
            int script = piece?.InscriptionLevel ?? 0;
            var caps = rules["slot_stats"];
            var gemRules = rules["gem"];
            var inscription = rules["inscription"];
            int gemOpen = (int)gemRules["open_at_enhance"];
            int scriptOpen = (int)inscription["open_at_refine"];
            string locked = EquipmentLock(account, details[active], opening);
            var actions = new List<LordGrowthActionView>();
            view.StatusText = $"{details[active]["name"]} · 强化 {enhance} · 精炼 {refine} · 宝石 {gem} · 铭文 {script}";

            void Upgrade(string key, string title, JToken path, int current, int cap, string reason, string itemId = null)
            {
                string blocked = locked ?? reason ?? (current >= cap ? "已达当前上限" : null);
                var material = current < cap ? EquipmentMaterials(account, path["cost_by_target"][current]) : Array.Empty<AssetAmount>();
                var op = new GrowthOperation(GrowthAction.Upgrade, status.Version, 28, targetRank: current + 1, key: key, slot: active, itemId: itemId);
                actions.Add(LordOperation(op, title, blocked, material));
            }

            void Socket(string key, string category, JToken path, string choiceList, string currentId, int rank, int cap, string gate)
            {
                var options = path[choiceList];
                if (string.IsNullOrEmpty(currentId))
                {
                    foreach (var choice in options)
                        Upgrade(key, $"镶嵌{choice["name"]}", path, rank, cap, gate, (string)choice["id"]);
                    return;
                }
                Upgrade(key, $"升级{category}", path, rank, cap, gate);
                foreach (var choice in options)
                {
                    string id = (string)choice["id"];
                    if (id == currentId) continue;
                    var op = new GrowthOperation(GrowthAction.Switch, status.Version, 28, key: key, slot: active, itemId: id);
                    actions.Add(LordOperation(op, $"切换为{choice["name"]}", locked ?? gate));
                }
            }

            Upgrade("strengthen", "强化主公装备", rules["strengthening"], enhance, Math.Min(account.Level, (int)caps["enhance_cap"]), null);
            Upgrade("refine", "精炼主公装备", rules["refinement"], refine, Math.Min(enhance / 5, (int)caps["refine_cap"]),
                refine >= enhance / 5 && enhance < ((int)caps["refine_cap"]) * 5 ? $"下一级需强化 {(refine + 1) * 5} 级" : null);
            Socket("gem", "宝石", gemRules, "choices", piece?.GemId, gem, Math.Min(enhance / gemOpen, (int)caps["gem_cap"]),
                enhance >= gemOpen ? null : $"强化 {gemOpen} 级后开放");
            Socket("inscription", "铭文", inscription, "scripts", piece?.InscriptionId, script, Math.Min(refine / scriptOpen, (int)caps["inscription_cap"]),
                refine >= scriptOpen ? null : $"精炼 {scriptOpen} 级后开放");
            view.Actions = actions;
            return active;
        }

        private static string EquipmentLock(AccountGrowth account, JToken row, string opening)
        {
            int level = (int)row["account_level_min"];
            int stage = (int)row["stage_first_clear"];
            return opening ?? (account.Level < level || account.ClearedStage < stage ? $"需主公 Lv.{level} 和主线通关 {stage} 关" : null);
        }

        private AssetAmount[] EquipmentMaterials(AccountGrowth account, JToken row)
        {
            var values = ((JObject)row).Properties().Where(value => value.Name != "level" && (long)value.Value > 0);
            return values.Select(value => new AssetAmount(value.Name, value.Name == "copper"
                ? DiscountEquipmentCopper(account, (long)value.Value) : (long)value.Value)).ToArray();
        }

        private long DiscountEquipmentCopper(AccountGrowth account, long copper)
        {
            var academy = LordProgressionTable("academy_rules");
            var tech = academy["technologies"].First(row => (string)row["apply"] == "equipment_price");
            var level = account.Technology.GetValueOrDefault((string)tech["id"]);
            int legacy = (int)academy["cost_formula"]["legacy_end"];
            BigInteger numerator = level;
            BigInteger denominator = 1;
            if ((string)tech["curve"] == "bounded_ratio" && level > legacy)
            {
                var n = level - legacy;
                int k = (int)tech["half_width"];
                denominator = n + k;
                numerator = legacy * denominator + n * k;
            }
            var rate = tech["legacy_rate"];
            numerator *= BigInteger.Parse((string)rate["numerator"], CultureInfo.InvariantCulture);
            denominator *= BigInteger.Parse((string)rate["denominator"], CultureInfo.InvariantCulture);
            var factor = BigInteger.Max(BigInteger.Zero, denominator - numerator);
            return Math.Max(1, (long)((copper * factor + denominator - 1) / denominator));
        }

        private string BindLordSoul(LordGrowthViewState view, GrowthStatus status, string selected, string opening,
            GrowthOperation draft, GrowthReceipt preview)
        {
            var rules = LordProgressionTable("lord_equipment")["soul"];
            var reserve = (JArray)rules["reserve"]["protected_shards_by_current_star"];
            var balance = _app.Inventory.Store.Snapshot;
            var roster = _app.Formation.Store.Snapshot.Owned.ToDictionary(hero => hero.GeneralId, hero => hero.Stars);
            var options = new List<LordGrowthOptionView>();
            var available = new Dictionary<string, (long Balance, long Free)>(StringComparer.Ordinal);
            foreach (var hero in _app.Config.Generals.Values)
            {
                string item = $"general_shard_{hero.Id}";
                long stock = balance.QuantityOf(item);
                if (stock <= 0) continue;
                int stars = roster.GetValueOrDefault(hero.Id);
                long free = Math.Max(0, stock - (long)reserve[stars]);
                options.Add(LordOption(item, hero.Name, $"{stars} 星 · 持有 {stock:N0} · 可用 {free:N0}"));
                available.Add(item, (stock, free));
            }

            int rank = status.Growth.Account.SoulLevel;
            view.StatusText = $"炼魂 Lv.{rank} · 已投入 {status.Growth.Numbers.GetValueOrDefault("30:soul_xp"):N0} 经验";
            if (options.Count == 0) { view.StatusText += " · 暂无具名武将碎片"; return null; }
            string active = SelectLordOption(view, options, selected);
            int required = (int)rules["unlock_account_level"];
            string locked = opening ?? (status.Growth.Account.Level < required ? $"主公 Lv.{required} 开放" : rank >= 100 ? "已达炼魂上限" : null);
            var stockForHero = available[active];
            var actions = new List<LordGrowthActionView>();

            void Preview(long count, bool useReserved)
            {
                var input = new GrowthIngredient(active, count, useReserved);
                var op = new GrowthOperation(GrowthAction.Preview, status.Version, 30, ingredients: new[] { input });
                var action = LordOperation(op, useReserved ? $"预览使用 {count:N0} 枚含保护量的碎片" : $"预览炼魂 {count:N0} 枚", locked);
                if (useReserved) action.DetailText = "使用保留量将延后该武将解锁或升星。";
                actions.Add(action);
            }

            foreach (long count in new[] { 1L, Math.Min(10, stockForHero.Free), stockForHero.Free }.Distinct())
                if (count > 0 && count <= stockForHero.Free) Preview(count, false);
            if (stockForHero.Free == 0) Preview(1, true);
            if (stockForHero.Balance > Math.Max(1, stockForHero.Free)) Preview(stockForHero.Balance, true);

            if (preview?.Version == status.Version && !string.IsNullOrEmpty(preview.Quote) && draft?.Ingredients[0].Asset == active)
            {
                var outcome = preview.Changes.Where(amount => amount.Quantity < 0).Select(amount => new AssetAmount(amount.ItemId, -amount.Quantity)).ToArray();
                var refine = new GrowthOperation(GrowthAction.Refine, status.Version, 30, ingredients: draft.Ingredients, quote: preview.Quote);
                var action = LordOperation(refine, "确认炼魂", locked, outcome);
                action.RequiresConfirmation = true;
                action.DetailText = $"服务端预览将升至 Lv.{preview.Account?.SoulLevel ?? rank}" +
                    (draft.Ingredients[0].UseReserved ? "，本次允许使用该武将的保护碎片。" : string.Empty);
                actions.Add(action);
            }
            view.Actions = actions;
            return active;
        }
    }
}
