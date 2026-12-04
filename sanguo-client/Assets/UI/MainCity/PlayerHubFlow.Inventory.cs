using System;
using System.Collections.Generic;
using System.Globalization;
using Newtonsoft.Json.Linq;
using Sanguo.Domains.Inventory;
using Sanguo.UI.PlayerHub;
using Sanguo.UI.PlayerHub.Inventory;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        private static readonly Dictionary<string, string> ItemKinds = new Dictionary<string, string>(StringComparer.Ordinal)
        {
            ["currency"] = "货币", ["progress"] = "进度", ["bundle"] = "礼包", ["select_one"] = "自选箱",
            ["general_star_select"] = "武将自选", ["stratagem_select"] = "锦囊自选", ["stratagem"] = "锦囊",
            ["equipment"] = "装备", ["material"] = "材料", ["shard"] = "碎片", ["token"] = "招募令"
        };

        public void OpenInventory()
        {
            var panel = InventoryPanel.TryMount(_host);
            if (panel == null)
            {
                _feedback("背包页面资源尚未就绪。");
                return;
            }
            Attach(panel, panel.ShowError, panel.SetPending);

            JToken itemTable = _app.Config.GetTable("items");
            JToken catalog = itemTable["items"];
            JToken salvageRules = itemTable["equipment_salvage"];
            var items = new Dictionary<string, JToken>(StringComparer.Ordinal);
            foreach (var row in catalog) items.Add((string)row["item_id"], row);
            JToken exchangeRules = _app.Config.GetTable("economy")["currency_exchange"];
            void Render(InventorySnapshot snapshot)
            {
                var wallet = new List<InventoryItemView>();
                var bag = new List<InventoryItemView>();
                foreach (var pair in snapshot.Quantities)
                {
                    if (pair.Value <= 0) continue;
                    items.TryGetValue(pair.Key, out var item);
                    string kind = (string)item?["kind"] ?? string.Empty;
                    bool isWallet = kind == "currency" || pair.Key == "stamina";
                    var choices = ItemChoices(item, kind, items);
                    var salvage = SalvageRewards(item, kind, salvageRules);
                    var view = new InventoryItemView
                    {
                        ItemId = pair.Key, Name = ItemName(pair.Key), Quantity = pair.Value,
                        Category = ItemKinds.TryGetValue(kind, out var category) ? category : "道具",
                        Description = (string)item?["description"],
                        Choices = choices, CanOpen = kind == "bundle" || choices.Count > 0,
                        MaxOpenQuantity = kind == "general_star_select" ? 1 : pair.Value,
                        CanSalvage = salvage.Count > 0, SalvagePerItem = salvage
                    };
                    (isWallet ? wallet : bag).Add(view);
                }
                var parcels = new InventoryParcelView[snapshot.OverflowMail.Count];
                var now = DateTimeOffset.FromUnixTimeMilliseconds(_app.Clock.UnixTimeMilliseconds);
                for (int i = 0; i < parcels.Length; i++)
                {
                    var parcel = snapshot.OverflowMail[i];
                    parcels[i] = new InventoryParcelView
                    {
                        ParcelId = parcel.ParcelId.ToString(CultureInfo.InvariantCulture),
                        Name = ItemName(parcel.ItemId), Quantity = parcel.Quantity,
                        Expiry = BeijingTime(parcel.ExpiresAt), CanClaim = parcel.ExpiresAt > now && parcel.Quantity > 0
                    };
                }
                panel.Show(new InventoryViewState
                {
                    Wallet = wallet, Items = bag, Overflow = parcels, HasMoreOverflow = snapshot.NextOverflow > 0,
                    Exchanges = WalletExchanges(exchangeRules, snapshot)
                });
            }

            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.InstanceSalvageOpenRequested += () => OpenEquipmentInstanceSalvage(items);
            panel.OpenRequested += intent =>
            {
                string id = _app.NewRequestId();
                Run(async token => Render(await _app.Inventory.OpenAsync(intent.ItemId, intent.Quantity, intent.Choice, id, token)));
            };
            panel.ExchangeRequested += intent =>
            {
                string id = _app.NewRequestId();
                Run(async token => Render(await _app.Inventory.ExchangeAsync(intent.From, intent.To, intent.Quantity, id, token)));
            };
            panel.SalvageRequested += intent =>
            {
                string id = _app.NewRequestId();
                Run(async token =>
                {
                    Render(await _app.Inventory.SalvageAsync(intent.ItemId, intent.Quantity, id, token));
                    _feedback("熔炼材料已入账。");
                });
            };
            panel.ClaimOverflowRequested += parcel =>
            {
                string id = _app.NewRequestId();
                Run(async token =>
                {
                    Render(await _app.Inventory.ClaimOverflowAsync(ParseIdentity(parcel), id, token));
                    await _app.Tasks.RefreshRedPointsAsync(token);
                });
            };
            panel.LoadMoreOverflowRequested += () => Run(async token => Render(await _app.Inventory.LoadMoreOverflowAsync(token)));
            panel.ShowLoading("正在读取背包资产…");
            Run(async token => Render(await _app.Inventory.RefreshAsync(token)));
        }

        private IReadOnlyList<PlayerHubReward> SalvageRewards(JToken item, string kind, JToken rules)
        {
            if (kind != "equipment") return Array.Empty<PlayerHubReward>();
            string tier = (string)item?["tier"];
            if (string.IsNullOrEmpty(tier) || rules?[tier] is not JArray rows)
                return Array.Empty<PlayerHubReward>();

            var awards = new List<PlayerHubReward>(rows.Count);
            foreach (var row in rows)
            {
                string id = (string)row["item_id"];
                long amount = (long?)row["quantity"] ?? 0;
                if (!string.IsNullOrEmpty(id) && amount > 0) awards.Add(new PlayerHubReward(ItemName(id), amount));
            }
            return awards;
        }

        private IReadOnlyList<InventoryChoiceView> ItemChoices(JToken row, string kind, Dictionary<string, JToken> items)
        {
            if (row == null) return Array.Empty<InventoryChoiceView>();
            var choices = new List<InventoryChoiceView>();
            if (kind == "select_one")
            {
                var allowed = new HashSet<string>(StringComparer.Ordinal);
                if (row["quality_filter"]?["allowed"] is JArray rows)
                    foreach (var quality in rows) allowed.Add((string)quality);
                foreach (var choice in row["choices"])
                {
                    string id = (string)choice;
                    if (items.TryGetValue(id, out var item) && (allowed.Count == 0 || allowed.Contains((string)item["quality"])))
                        choices.Add(new InventoryChoiceView { Id = id, Name = ItemName(id) });
                }
            }
            else if (kind == "stratagem_select")
            {
                foreach (var option in row["stratagem_ids"])
                {
                    int id = (int)option;
                    string asset = $"stratagem_{id}";
                    choices.Add(new InventoryChoiceView { Id = asset, Name = ItemName(asset) });
                }
            }
            else if (kind == "general_star_select")
            {
                string quality = (string)row["eligible_quality"];
                foreach (var entry in items)
                    if ((string)entry.Value["kind"] == "general" && (string)entry.Value["quality"] == quality)
                        choices.Add(new InventoryChoiceView { Id = entry.Key, Name = ItemName(entry.Key) });
            }
            return choices;
        }

        private IReadOnlyList<InventoryExchangeView> WalletExchanges(JToken rules, InventorySnapshot snapshot)
        {
            var exchanges = new List<InventoryExchangeView>();
            foreach (var rule in rules)
            {
                var cost = rule["cost"][0];
                var grant = rule["grants"][0];
                string from = (string)cost["item_id"];
                string to = (string)grant["item_id"];
                long price = (long)cost["quantity"];
                long amount = (long)grant["quantity"];
                long limit = snapshot.QuantityOf(from) / price;
                exchanges.Add(new InventoryExchangeView
                {
                    From = from, To = to, Name = $"兑换{ItemName(to)}",
                    CostText = $"{price} {ItemName(from)}兑换 {amount} {ItemName(to)}", MaxQuantity = limit, CanExchange = limit > 0
                });
            }
            return exchanges;
        }
    }
}
