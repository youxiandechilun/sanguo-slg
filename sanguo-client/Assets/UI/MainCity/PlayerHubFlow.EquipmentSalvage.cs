using System.Collections.Generic;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using Sanguo.Domains.Growth;
using Sanguo.Network;
using Sanguo.UI.PlayerHub.Inventory;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        private void OpenEquipmentInstanceSalvage(IReadOnlyDictionary<string, JToken> templates)
        {
            var panel = InventoryInstanceSalvagePanel.TryMount(_host);
            if (panel == null) { _feedback("装备实例熔炼界面尚未就绪。"); return; }
            Attach(panel, panel.ShowError, panel.SetPending);

            void Render(GrowthSnapshot snapshot)
            {
                var items = new List<InventoryInstanceSalvageRow>();
                foreach (var item in snapshot.Items)
                {
                    if (item?.Kind != "equipment" || string.IsNullOrEmpty(item.ItemId) || string.IsNullOrEmpty(item.Id))
                        continue;
                    templates.TryGetValue(item.ItemId, out var template);
                    bool equipped = item.GeneralId > 0 || item.BoundGeneralId > 0 || !string.IsNullOrEmpty(item.Slot);
                    string lockReason = equipped ? "装备仍在使用中" :
                        template == null || item.Piece == null ? "缺少装备实例资料" : null;
                    items.Add(new InventoryInstanceSalvageRow
                    {
                        InstanceId = item.Id,
                        ItemId = item.ItemId,
                        Name = ItemName(item.ItemId),
                        SlotLabel = EquipmentSlotName((string)template?["slot"]),
                        QualityLabel = EquipmentQualityName(item.Piece?.Quality ?? (string)template?["tier"]),
                        Enhance = item.Piece?.Enhance ?? 0,
                        Refine = item.Piece?.Refine ?? 0,
                        SourceText = "独立装备实例",
                        CanSalvage = lockReason == null,
                        LockReason = lockReason
                    });
                }
                panel.Show(new InventoryInstanceSalvageViewState { Items = items, HasMore = snapshot.NextAfterId > 0 });
            }

            async Task Refresh(CancellationToken token) => Render(await _app.Growth.RefreshItemsAsync(token));

            panel.CloseRequested += OpenInventory;
            panel.RetryRequested += Retry;
            panel.LoadMoreRequested += () => Run(async token => Render(await _app.Growth.LoadMoreItemsAsync(token)));
            panel.SalvageRequested += instanceId =>
            {
                string request = _app.NewRequestId();
                Run(async token =>
                {
                    try
                    {
                        var receipt = await _app.Inventory.SalvageInstanceAsync(instanceId, request, token);
                        await Refresh(token);
                        panel.ShowReceipt(new InventoryInstanceSalvageReceipt
                        {
                            InstanceId = receipt.InstanceId,
                            ItemId = receipt.ItemId,
                            Name = ItemName(receipt.ItemId),
                            BaseRewards = Rewards(receipt.BaseRewards),
                            RefundedMaterials = Rewards(receipt.RefundedMaterials)
                        });
                    }
                    catch (GameApiException error) when (error.Code is 40441 or 40943 or 40944)
                    {
                        _retry = Refresh;
                        throw;
                    }
                });
            };
            panel.ShowLoading("正在读取装备实例…");
            Run(Refresh);
        }

        private static string EquipmentSlotName(string slot) => slot switch
        {
            "weapon" => "武器",
            "helm" => "头盔",
            "armor" => "铠甲",
            "boots" => "战靴",
            _ => string.Empty
        };

        private static string EquipmentQualityName(string quality) => quality switch
        {
            "white" => "白品",
            "green" => "绿品",
            "blue" => "蓝品",
            "purple" => "紫品",
            "orange" => "橙品",
            "red" => "红品",
            "gold" => "金品",
            _ => string.Empty
        };
    }
}
