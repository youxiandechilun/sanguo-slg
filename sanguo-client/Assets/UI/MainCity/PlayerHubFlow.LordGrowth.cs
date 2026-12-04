using System;
using System.Collections.Generic;
using System.Globalization;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using Sanguo.Domains.Growth;
using Sanguo.Network;
using Sanguo.UI.Growth.Lord;
using Sanguo.UI.PlayerHub;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        private static readonly (string Key, string Name)[] BarrackOptions =
        {
            ("spear", "枪兵"), ("cav", "骑兵"), ("archer", "弓兵"), ("shield", "盾兵")
        };

        // 主公面板包含 16 个养成板块（#20 红颜府邸已独立至主城「后宫佳丽」界面 OpenResidence）
        private static readonly (int Id, string Name)[] LordGrowthModules =
        {
            (13, "四兵营"), (14, "特种兵"), (15, "攻城军械"), (16, "军阵"),
            (17, "坐骑"), (18, "珍宝"), (19, "军师"),
            (21, "点将录"), (22, "名将列传"), (23, "官爵"), (24, "太学院科技"),
            (28, "主公装备"), (29, "军旗"), (30, "炼魂"), (31, "神器收藏"), (32, "古物收藏")
        };

        private static readonly (int Id, string Name)[] ResidenceOnlyModules =
        {
            (20, "后宫佳丽")
        };

        private static string LordModuleSummary(int moduleId, AccountGrowth account) => moduleId switch
        {
            13 => $"枪/骑/弓/盾 · 4项兵营",
            14 => "精锐特种兵进阶",
            15 => "四类攻城器械",
            16 => "古兵法军阵研习",
            17 => "常驻坐骑与马具",
            18 => "传世珍宝与收藏",
            19 => "军师拜访与出战",
            20 => "红颜亲密与委派",
            21 => "名将收集点将录",
            22 => "全局名将列传共鸣",
            23 => "官职爵位晋升",
            24 => "太学院内政军略",
            28 => "十二部位四线装备",
            29 => "汉家军令旗升星",
            30 => "将魂碎片保护熔炼",
            31 => "主公神器典藏",
            32 => "传世古物典藏",
            _ => "主公全局养成"
        };

        public void OpenResidence() => OpenLordGrowthInternal(20, standaloneResidence: true);

        public void OpenLordGrowth(int initialModule = 13)
        {
            if (initialModule == 20)
            {
                OpenResidence();
                return;
            }
            OpenLordGrowthInternal(initialModule, standaloneResidence: false);
        }

        private void OpenLordGrowthInternal(int initialModule, bool standaloneResidence)
        {
            var panel = standaloneResidence ? LordGrowthPanel.TryMountResidence(_host) : LordGrowthPanel.TryMount(_host);
            if (panel == null) { _feedback(standaloneResidence ? "后宫佳丽页面资源尚未就绪。" : "主公养成页面资源尚未就绪。"); return; }
            Attach(panel, panel.ShowError, panel.SetPending, isSubPage: true);

            var rules = new Dictionary<int, JToken>();
            foreach (var module in _app.Config.GetTable("growth_upgrades")["modules"])
            {
                int id = (int)module["module_id"];
                if (id is 13 or 14 or 15 or 16) rules.Add(id, module);
            }
            var engines = new List<(string Key, string Name)>();
            foreach (var equipment in _app.Config.GetTable("imperial_rules")["final"]["equipment"])
            {
                string id = (string)equipment["id"];
                string name = id switch { "ram" => "攻城车", "catapult" => "投石车", "siege_tower" => "云梯车", "crossbow_cart" => "弩车", _ => id };
                engines.Add((id, name));
            }
            var formations = new List<(string Key, string Name)>();
            foreach (var formation in _app.Config.GetTable("formation_rules")["formations"])
            {
                int id = (int)formation["id"];
                formations.Add((id.ToString(CultureInfo.InvariantCulture), (string)formation["name"]));
            }

            GrowthStatus status = null;
            AccountGrowth collection = null;
            GrowthOperation soulInput = null;
            GrowthReceipt soulPreview = null;
            int moduleId = initialModule;
            string optionKey = null;

            string OpeningLock(int id)
            {
                var rule = _app.Config.GrowthModules[id];
                return status.Growth.Account.ServerDay < rule.UnlockDay ? $"开服第 {rule.UnlockDay} 日开放" : null;
            }

            void Render()
            {
                if (status?.Growth?.Account == null) return;
                var account = status.Growth.Account;
                var sourceModules = standaloneResidence ? ResidenceOnlyModules : LordGrowthModules;
                var modules = new LordGrowthModuleView[sourceModules.Length];
                for (int i = 0; i < modules.Length; i++)
                {
                    var module = sourceModules[i];
                    var locked = OpeningLock(module.Id);
                    modules[i] = new LordGrowthModuleView
                    {
                        ModuleId = module.Id,
                        Name = module.Name,
                        Summary = LordModuleSummary(module.Id, account),
                        IsOpen = locked == null,
                        LockReason = locked
                    };
                }
                var view = new LordGrowthViewState { Modules = modules, SelectedModuleId = moduleId };
                if (!rules.TryGetValue(moduleId, out var table))
                {
                    optionKey = moduleId == 30 ? BindLordSoul(view, status, optionKey, OpeningLock(moduleId), soulInput, soulPreview) :
                        BindLordProgression(view, status, collection, optionKey, OpeningLock(moduleId));
                    panel.Show(view);
                    return;
                }

                IReadOnlyList<(string Key, string Name)> available = moduleId switch
                {
                    14 => LordEliteOptions(), 15 => engines, 16 => formations, _ => BarrackOptions
                };
                var ranks = moduleId switch { 14 => account.EliteRanks, 15 => account.Siege, 16 => account.Formations, _ => account.Barracks };
                int start = (int)table["start_rank"];
                int maximum = Math.Min((int)table["max_rank"], moduleId == 13 ? account.Level : int.MaxValue);
                string lockReason = OpeningLock(moduleId);
                var options = new LordGrowthOptionView[available.Count];
                int selectedIndex = 0;
                for (int i = 0; i < options.Length; i++)
                {
                    var option = available[i];
                    if (optionKey == option.Key) selectedIndex = i;
                    int rank = ranks.TryGetValue(option.Key, out int current) ? current : start;
                    options[i] = new LordGrowthOptionView
                    {
                        Key = option.Key, Name = option.Name, ProgressText = $"{rank} / {maximum}",
                        IsOpen = lockReason == null, LockReason = lockReason
                    };
                }
                view.Options = options;
                if (options.Length == 0) { panel.Show(view); return; }
                optionKey = options[selectedIndex].Key;
                int active = ranks.TryGetValue(optionKey, out int value) ? Math.Max(start, value) : start;
                var costs = new List<PlayerHubReward>();
                string reason = lockReason ?? (active >= maximum ? "已达当前上限" : null);
                if (active < maximum)
                {
                    foreach (var row in table["costs"])
                    {
                        string item = (string)row["item_id"];
                        long quantity = (long)row["quantities"][active - start];
                        if (quantity == 0) continue;
                        costs.Add(new PlayerHubReward(ItemName(item), quantity));
                        if (_app.Inventory.Store.Snapshot.QuantityOf(item) < quantity) reason ??= $"{ItemName(item)}不足";
                    }
                }
                view.SelectedKey = optionKey;
                view.Actions = new[]
                {
                    new LordGrowthActionView
                    {
                        Intent = new LordGrowthIntent(moduleId, LordGrowthAction.Upgrade, optionKey),
                        Name = "升级", CanExecute = reason == null, LockReason = reason, Costs = costs
                    }
                };
                panel.Show(view);
            }

            async Task Refresh(CancellationToken token)
            {
                status = await _app.Growth.RefreshAsync(cancellationToken: token);
                await _app.Inventory.RefreshAsync(token);
                if (moduleId == 30) await _app.Formation.RefreshOwnedAsync(token);
                if (moduleId is 21 or 22 && OpeningLock(moduleId) == null)
                {
                    var inspect = new GrowthOperation(GrowthAction.Inspect, status.Version, moduleId);
                    collection = (await _app.Growth.ApplyAsync(inspect, cancellationToken: token)).Account;
                }
                Render();
            }

            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.BlockedActionClicked += msg => _feedback(msg);
            panel.ModuleSelected += id =>
            {
                moduleId = id;
                optionKey = null;
                soulInput = null;
                soulPreview = null;
                if (id is 21 or 22 or 30) Run(Refresh);
                else Render();
            };
            panel.OptionSelected += key => { optionKey = key; soulInput = null; soulPreview = null; Render(); };
            panel.ActionRequested += intent =>
            {
                if (intent.ModuleId != moduleId || status == null) return;
                var operation = intent.Operation;
                if (operation == null && intent.Action == LordGrowthAction.Upgrade && intent.Key == optionKey)
                    operation = new GrowthOperation(GrowthAction.Upgrade, status.Version, intent.ModuleId, key: intent.Key);
                if (operation == null || operation.ExpectedVersion != status.Version) return;
                string id = _app.NewRequestId();
                Run(async token =>
                {
                    try
                    {
                        var receipt = await _app.Growth.ApplyAsync(operation, id, token);
                        if (operation.Action == GrowthAction.Preview)
                        {
                            soulInput = operation;
                            soulPreview = receipt;
                            Render();
                            return;
                        }
                        soulInput = null;
                        soulPreview = null;
                    }
                    catch (GameApiException error) when (error.Code == 42004)
                    {
                        await Refresh(token);
                        _feedback("养成已更新，请核对后再次选择。");
                        return;
                    }
                    status = _app.Growth.Store.Snapshot.Status;
                    await _app.Inventory.RefreshAsync(token);
                    Render();
                    _feedback("主公养成已生效。");
                });
            };
            panel.ShowLoading("正在读取主公养成…");
            Run(Refresh);
        }
    }
}
