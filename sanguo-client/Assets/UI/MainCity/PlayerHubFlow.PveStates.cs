using System;
using System.Collections.Generic;
using System.Globalization;
using Sanguo.Pve;
using Sanguo.UI.PlayerHub.Pve;
using HubMode = Sanguo.UI.PlayerHub.Pve.PveMode;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        private PveViewState MakeDailies(string key, int? difficulty)
        {
            var source = _app.Pve.Store.Current.DailyDungeons;
            var dungeons = new DailyDungeonView[source.Count];
            DailyDungeon active = null;
            for (int i = 0; i < dungeons.Length; i++)
            {
                var dungeon = source[i];
                if (dungeon.Id == key || (key == null && active == null)) active = dungeon;
                var tiers = new DailyTierView[dungeon.Tiers.Count];
                for (int j = 0; j < tiers.Length; j++)
                {
                    var tier = dungeon.Tiers[j];
                    tiers[j] = new DailyTierView
                    {
                        Tier = tier.Tier, UnlockLevel = tier.UnlockLevel, RecommendedPower = tier.RecommendedPower,
                        IsOpen = tier.Unlocked, IsCleared = tier.Cleared, Drops = Rewards(tier.Drops)
                    };
                }
                dungeons[i] = new DailyDungeonView
                {
                    Key = dungeon.Id, Name = dungeon.Name, IsOpen = dungeon.Unlocked,
                    UnlockDay = dungeon.UnlockDay, UnlockLevel = dungeon.UnlockLevel, RemainingAttempts = dungeon.RemainingAttempts,
                    PurchasesRemaining = dungeon.PurchasesRemaining, NextPrice = dungeon.NextPrice, Tiers = tiers,
                    LockReason = dungeon.Unlocked ? null : $"主公 Lv.{dungeon.UnlockLevel}，开服第 {dungeon.UnlockDay} 日开放"
                };
            }

            var view = NewPveView(HubMode.Daily, "日常副本");
            view.Dungeons = dungeons;
            if (active == null) return view;

            DailyTier current = null;
            foreach (var tier in active.Tiers)
                if (tier.Tier == difficulty.GetValueOrDefault(1)) { current = tier; break; }
            view.SelectedDungeonKey = active.Id;
            view.SelectedTier = current?.Tier;
            view.Details = $"今日剩余 {active.RemainingAttempts} 次";
            bool canFight = active.Unlocked && current?.Unlocked == true && active.RemainingAttempts > 0;
            int? targetTier = current?.Tier;
            var actions = new List<PveActionView>(4)
            {
                PveActionItem(HubMode.Daily, PveAction.Challenge, "挑战", canFight, key: active.Id, difficulty: targetTier),
                PveActionItem(HubMode.Daily, PveAction.Sweep, "扫荡", canFight && current.Cleared,
                    key: active.Id, difficulty: targetTier)
            };
            if (active.NextPrice.HasValue && active.PurchasesRemaining > 0)
                actions.Add(PveActionItem(HubMode.Daily, PveAction.Buy, "购买次数",
                    active.Unlocked && _app.Inventory.Store.Snapshot.QuantityOf("gold") >= active.NextPrice.Value,
                    $"{active.NextPrice.Value} 元宝", active.Id));
            if (HasDailyBatchSweep())
            {
                bool sweepable = false;
                foreach (var dungeon in source)
                    if (dungeon.Unlocked && dungeon.RemainingAttempts > 0 && dungeon.HighestClearedTier > 0)
                    { sweepable = true; break; }
                actions.Add(PveActionItem(HubMode.Daily, PveAction.SweepAll, "一键扫荡", sweepable));
            }
            view.Actions = actions;
            return view;
        }

        private bool? _sweepDailies;
        private int _sweepDailiesVip = -1;
        private bool HasDailyBatchSweep()
        {
            int vip = _app.Account.Store.Snapshot.Status?.VipLevel ?? 0;
            if (_sweepDailiesVip == vip && _sweepDailies.HasValue) return _sweepDailies.Value;
            _sweepDailiesVip = vip;
            _sweepDailies = false;
            foreach (var level in _app.Config.GetTable("vip_commercial")["vip_levels"])
            {
                if ((int)level["vip"] <= vip && (bool?)level["unlocks"]?["dungeon_batch_sweep"] == true)
                {
                    _sweepDailies = true;
                    break;
                }
            }
            return _sweepDailies.Value;
        }

        private PveViewState MakeElite(string key)
        {
            var bosses = _app.Pve.Store.Current.EliteBosses;
            var rows = new DailyDungeonView[bosses.Count];
            EliteBoss current = null;
            for (int i = 0; i < rows.Length; i++)
            {
                var boss = bosses[i];
                string id = boss.Id.ToString();
                if (id == key || (key == null && current == null)) current = boss;
                rows[i] = new DailyDungeonView
                {
                    Key = id, Name = boss.Name, RemainingAttempts = boss.RemainingAttempts, IsOpen = boss.Unlocked,
                    LockReason = boss.Unlocked ? null : $"主线第 {boss.UnlockStage} 关通关后开放"
                };
            }
            var view = NewPveView(HubMode.Elite, "精英征讨");
            view.Dungeons = rows;
            if (current == null) return view;

            view.SelectedDungeonKey = current.Id.ToString();
            view.Details = $"推荐战力 {current.RecommendedPower:N0} · {current.Stars}/3 星";
            var actions = new List<PveActionView>(3);
            bool canFight = current.Unlocked && current.RemainingAttempts > 0;
            actions.Add(PveActionItem(HubMode.Elite, PveAction.Challenge, "挑战", canFight, "胜利消耗体力", stage: current.Id));
            actions.Add(PveActionItem(HubMode.Elite, PveAction.Sweep, "三星扫荡", canFight && current.Stars == 3,
                stage: current.Id));
            if (current.VipFreeResetsRemaining > 0 || current.PaidResets < 2)
            {
                long price = current.VipFreeResetsRemaining > 0 ? 0 : current.PaidResets == 0 ? 50 : 100;
                actions.Add(PveActionItem(HubMode.Elite, PveAction.Reset, "重置挑战次数",
                    current.Unlocked && _app.Inventory.Store.Snapshot.QuantityOf("gold") >= price,
                    price > 0 ? $"{price} 元宝" : "免费", stage: current.Id));
            }
            view.Actions = actions;
            return view;
        }

        private PveViewState MakeTower()
        {
            var view = NewPveView(HubMode.Tower, "过关斩将");
            var status = _app.Pve.Store.Current.Tower;
            if (status?.Unlocked != true)
            {
                view.Details = "主公 Lv.20 开放";
                return view;
            }
            view.Details = $"最高第 {status.HighestFloor} 层 · 扫荡至第 {status.SweepTarget} 层";
            view.Actions = new[]
            {
                PveActionItem(HubMode.Tower, PveAction.Challenge, $"挑战第 {status.NextFloor} 层",
                    status.NextFloor > 0, stage: status.NextFloor),
                PveActionItem(HubMode.Tower, PveAction.Sweep, "今日扫荡", status.SweepTarget > 0 && status.SweepRemaining > 0)
            };
            return view;
        }

        private PveViewState MakeAfk()
        {
            var view = NewPveView(HubMode.Afk, "挂机巡营");
            var status = _app.Pve.Store.Current.Afk;
            if (status == null)
            {
                view.Details = "主线首次地形教学完成后开放";
                return view;
            }
            var span = TimeSpan.FromSeconds(status.Seconds);
            view.Details = $"已累积 {(int)span.TotalHours} 小时 {span.Minutes} 分钟 · 今日快速挂机 {status.QuickUsed}/{status.QuickLimit}";
            view.Actions = new[]
            {
                PveActionItem(HubMode.Afk, PveAction.Claim, "领取离线收益", status.Available.Count > 0),
                PveActionItem(HubMode.Afk, PveAction.Quick, "快速挂机", status.QuickUsed < status.QuickLimit &&
                    _app.Inventory.Store.Snapshot.QuantityOf("gold") >= status.NextGold,
                    status.NextGold == 0 ? "免费" : $"{status.NextGold} 元宝")
            };
            return view;
        }

        private PveViewState MakeDrill()
        {
            var view = NewPveView(HubMode.Drill, "校场演武");
            var status = _app.Arena.Store.Current;
            view.CanDrill = _app.Account.Store.Snapshot.Status?.Level >= 18;
            if (!view.CanDrill)
            {
                view.Details = "主公 Lv.18 开放";
                return view;
            }

            view.Details = status.Seat != null ? $"当前排名 {status.Seat.Rank} · 剩余 {status.RemainingAttempts} 次"
                : "可使用当前编队进行练习";
            var actions = new List<PveActionView>(2 + status.Candidates.Count)
            {
                PveActionItem(HubMode.Drill, PveAction.ArenaEnter, "配置防守阵容并登记", true)
            };
            if (status.Seat != null)
            {
                actions.Add(PveActionItem(HubMode.Drill, PveAction.ArenaRefresh, "刷新对手", _app.Arena.RefreshRemainingMilliseconds == 0));
                foreach (var candidate in status.Candidates)
                {
                    actions.Add(PveActionItem(HubMode.Drill, PveAction.ArenaChallenge, $"挑战第 {candidate.Rank} 名",
                        status.RemainingAttempts > 0, key: candidate.RoleId.ToString(CultureInfo.InvariantCulture)));
                }
            }
            view.Actions = actions;
            return view;
        }

        private PveViewState NewPveView(HubMode mode, string name)
        {
            var snapshot = _app.Account.Store.Snapshot;
            var role = snapshot.Status;
            var pve = _app.Config.Pve;
            int level = role?.Level ?? 0;
            int day = 0;
            foreach (var region in snapshot.Servers)
            {
                if (region.ServerId != snapshot.Session?.Role.OriginServerId || region.OpenedAt == default) continue;
                day = (_app.Clock.ShanghaiNow.Date - region.OpenedAt.ToOffset(TimeSpan.FromHours(8)).Date).Days + 1;
                break;
            }
            return new PveViewState
            {
                Mode = mode, Header = name, CanOpenBattleHistory = true,
                Modes = new[]
                {
                    new PveModeView { Mode = HubMode.Daily, Name = "日常副本", IsOpen = true },
                    new PveModeView { Mode = HubMode.Elite, Name = "精英征讨", IsOpen = true },
                    new PveModeView
                    {
                        Mode = HubMode.Tower, Name = "过关斩将", IsOpen = role?.Level >= 20,
                        LockReason = "主公 Lv.20 开放"
                    },
                    new PveModeView
                    {
                        Mode = HubMode.Afk, Name = "挂机巡营", IsOpen = role?.MainClears >= _app.Config.Pve.CampaignTutorialStage,
                        LockReason = "主线地形教学关通关后开放"
                    },
                    new PveModeView
                    {
                        Mode = HubMode.Drill, Name = "校场演武", IsOpen = role?.Level >= 18,
                        LockReason = "主公 Lv.18 开放"
                    },
                    SpecialMode(HubMode.DemonHunt, "魔将讨伐", level, day, pve.DemonUnlockLevel, pve.DemonUnlockDay),
                    SpecialMode(HubMode.BaguaMaze, "八卦奇门", level, day, pve.BaguaUnlockLevel, pve.BaguaUnlockDay)
                }
            };
        }

        private static PveModeView SpecialMode(HubMode mode, string name, int level, int day, int minLevel, int minDay) =>
            new PveModeView
            {
                Mode = mode, Name = name, IsOpen = level >= minLevel && (day == 0 || day >= minDay),
                LockReason = $"主公 Lv.{minLevel}，开服第 {minDay} 日开放"
            };

        private static PveActionView PveActionItem(HubMode mode, PveAction action, string title, bool available,
            string cost = null, string key = null, int? stage = null, int? difficulty = null) =>
            new PveActionView
            {
                Name = title, Intent = new PveIntent(mode, action, key, difficulty, stage), CanExecute = available,
                CostText = cost, UnavailableReason = available ? null : "当前条件未满足"
            };
    }
}
