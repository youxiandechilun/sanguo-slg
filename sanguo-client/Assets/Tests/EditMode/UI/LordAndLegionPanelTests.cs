using System;
using System.Linq;
using System.Reflection;
using NUnit.Framework;
using Sanguo.UI.Growth.Lord;
using Sanguo.UI.PlayerHub;
using Sanguo.UI.PlayerHub.Commerce;
using Sanguo.UI.PlayerHub.Formation;
using Sanguo.UI.PlayerHub.Leaderboard;
using Sanguo.UI.PlayerHub.Legion;
using Sanguo.UI.PlayerHub.Tasks;
using UnityEngine.UIElements;

namespace Sanguo.Tests.UI
{
    public sealed class LordAndLegionPanelTests
    {
        [Test]
        public void LordGrowthShowsActualOptionsAndCostsWhileHonoringLockedModules()
        {
            var host = new VisualElement();
            using var panel = LordGrowthPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);
            var state = new LordGrowthViewState
            {
                SelectedModuleId = 13, SelectedKey = "spear",
                Modules = new[]
                {
                    new LordGrowthModuleView { ModuleId = 13, Name = "兵营", IsOpen = true },
                    new LordGrowthModuleView { ModuleId = 16, Name = "阵法", LockReason = "主公15级开放" },
                },
                Options = new[]
                {
                    new LordGrowthOptionView { Key = "spear", Name = "枪兵营", ProgressText = "第 2 级", IsOpen = true },
                },
                Actions = new[]
                {
                    new LordGrowthActionView
                    {
                        Intent = new LordGrowthIntent(13, LordGrowthAction.Upgrade, "spear"),
                        Name = "升级", CanExecute = true, Costs = new[] { new PlayerHubReward("铜钱", 200) },
                    },
                },
            };
            panel.Show(state);
            Assert.That(Texts(host), Has.Some.Contains("枪兵营"));
            Assert.That(Texts(host), Has.Some.Contains("主公15级开放"));
            Assert.That(Texts(host), Has.Some.Contains("铜钱"));
            Assert.That(host.Q<Button>("lordGrowthModule_16").text, Does.Contain("主公15级开放"));
            panel.SetPending(true);
            Assert.That(host.Query<Button>().ToList().First(button => button.text == "升级").enabledInHierarchy, Is.False);
            panel.SetPending(false);
            state.SelectedModuleId = 16;
            panel.Show(state);
            Assert.That(host.Query<Button>().ToList().Any(button => button.text == "升级" && button.enabledInHierarchy), Is.False);
        }

        [Test]
        public void LordGrowthOverviewModalListsAll16ModulesAndSupportsConfirmPopup()
        {
            var host = new VisualElement();
            using var panel = LordGrowthPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);

            int[] allIds = { 13, 14, 15, 16, 17, 18, 19, 21, 22, 23, 24, 28, 29, 30, 31, 32 };
            var modules = allIds.Select(id => new LordGrowthModuleView
            {
                ModuleId = id,
                Name = $"模块{id}",
                Summary = $"摘要{id}",
                IsOpen = true
            }).ToArray();

            int selectedModule = -1;
            LordGrowthIntent? confirmedIntent = null;
            panel.ModuleSelected += id => selectedModule = id;
            panel.ActionRequested += intent => confirmedIntent = intent;

            panel.Show(new LordGrowthViewState
            {
                Modules = modules,
                SelectedModuleId = 18,
                SelectedKey = "regular",
                Options = new[]
                {
                    new LordGrowthOptionView { Key = "regular", Name = "传世珍宝", ProgressText = "465 / 1600", IsOpen = true }
                },
                Actions = new[]
                {
                    new LordGrowthActionView
                    {
                        Intent = new LordGrowthIntent(18, LordGrowthAction.Upgrade, "regular"),
                        Name = "强化一次",
                        CanExecute = true,
                        RequiresConfirmation = true,
                        Costs = new[] { new PlayerHubReward("珍宝研习符", 15) }
                    }
                }
            });

            // 点击「显示全部」按钮打开 16 板块总览弹窗并验证全部 16 张卡片存在（不含已独立的红颜 #20）
            var toggleBtn = host.Q<Button>("lordGrowthToggleAll");
            Assert.That(toggleBtn, Is.Not.Null);
            Assert.That(toggleBtn.text, Does.Contain("16"));
            InvokeButton(toggleBtn);
            var mask = host.Q<VisualElement>("lordGrowthOverviewMask");
            Assert.That(panel.IsOverviewOpen, Is.True);
            Assert.That(mask.style.display.value, Is.EqualTo(DisplayStyle.Flex));
            foreach (var id in allIds)
            {
                Assert.That(host.Q<Button>($"lordGrowthOverviewCard_{id}"), Is.Not.Null, $"总览弹窗缺少模块 {id}");
            }
            Assert.That(host.Q<Button>("lordGrowthOverviewCard_20"), Is.Null, "主公总览不应再包含独立的红颜模块");

            // 点击总览中 #28 主公装备卡片应触发 ModuleSelected(28) 并关闭弹窗
            var equipCard = host.Q<Button>("lordGrowthOverviewCard_28");
            InvokeButton(equipCard);
            Assert.That(selectedModule, Is.EqualTo(28));
            Assert.That(panel.IsOverviewOpen, Is.False);
            Assert.That(mask.style.display.value, Is.EqualTo(DisplayStyle.None));

            // 验证需要二次确认的操作弹出居中浮层确认窗并可确认提交
            var actionBtn = host.Q<Button>("lordGrowthAction_Upgrade");
            InvokeButton(actionBtn);
            var confirmBtn = host.Q<Button>("lordGrowthConfirm");
            Assert.That(confirmBtn, Is.Not.Null);
            InvokeButton(confirmBtn);
            Assert.That(confirmedIntent.HasValue, Is.True);
            Assert.That(confirmedIntent.Value.ModuleId, Is.EqualTo(18));
        }

        private static void InvokeButton(Button button)
        {
            Assert.That(button, Is.Not.Null);
            var field = typeof(Clickable).GetField("clicked", BindingFlags.Instance | BindingFlags.NonPublic);
            var handler = field?.GetValue(button.clickable) as Action;
            Assert.That(handler, Is.Not.Null, $"按钮 {button.name} 未绑定 clicked 回调");
            handler.Invoke();
        }

        [Test]
        public void ResidenceViewShowsScrollGalleryAndDetailWithoutTalentHeroOrOffspring()
        {
            var host = new VisualElement();
            using var panel = LordGrowthPanel.TryMountResidence(host);
            Assert.That(panel, Is.Not.Null);
            Assert.That(host.Q<VisualElement>("lordGrowthNavCol").style.display.value, Is.EqualTo(DisplayStyle.None));

            string pickedBeauty = null;
            panel.OptionSelected += key => pickedBeauty = key;

            panel.Show(new LordGrowthViewState
            {
                SelectedModuleId = 20,
                SelectedKey = "1",
                StatusText = "今日剩余 3 次拜访 · 2 次委派",
                Modules = new[]
                {
                    new LordGrowthModuleView { ModuleId = 20, Name = "红颜府邸", IsOpen = true }
                },
                Options = new[]
                {
                    new LordGrowthOptionView { Key = "1", Name = "香香", ProgressText = "亲密 25", IsOpen = true },
                    new LordGrowthOptionView { Key = "2", Name = "汝南", ProgressText = "亲密 39", IsOpen = true },
                    new LordGrowthOptionView { Key = "3", Name = "吕绮妤", ProgressText = "碎片 0/100", IsOpen = true }
                },
                Actions = new[]
                {
                    new LordGrowthActionView
                    {
                        Intent = new LordGrowthIntent(20, LordGrowthAction.Upgrade, "1"),
                        Name = "提高亲密",
                        CanExecute = true,
                        Costs = new[] { new PlayerHubReward("玉佩", 10) }
                    }
                }
            });

            Assert.That(host.Q<VisualElement>("lordResidenceView").style.display.value, Is.EqualTo(DisplayStyle.Flex));
            Assert.That(host.Q<Button>("lordResidenceScroll_1"), Is.Not.Null);
            Assert.That(Texts(host), Has.None.Contains("天赋武将"));
            Assert.That(Texts(host), Has.None.Contains("孕育"));

            InvokeButton(host.Q<Button>("lordResidenceScroll_2"));
            Assert.That(pickedBeauty, Is.EqualTo("2"));
            Assert.That(host.Q<VisualElement>("lordResidenceDetail").style.display.value, Is.EqualTo(DisplayStyle.Flex));
            Assert.That(Texts(host), Has.None.Contains("天赋武将"));
            Assert.That(Texts(host), Has.None.Contains("子嗣"));
        }

        [Test]
        public void CommercialPanelRendersShopShelfCardsAndConfirmationFlow()
        {
            var host = new VisualElement();
            using var panel = CommercialPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);

            CommercialActionView confirmed = null;
            panel.ActionRequested += act => confirmed = act;

            var buyAction = new CommercialActionView
            {
                Kind = "shop_buy",
                Key = "offer_1",
                Label = "购买",
                CostText = "30 元宝",
                Count = 1,
                CanExecute = true,
                RequiresConfirmation = true
            };
            panel.Show(new CommercialViewState
            {
                Section = CommercialSection.Products,
                WalletText = "总元宝: 28万",
                VipText = "VIP 15",
                SelectedId = "offer_1",
                Rows = new[]
                {
                    new CommercialRow
                    {
                        Id = "offer_1",
                        Name = "灵丹",
                        PriceText = "30 元宝",
                        Status = "限购: 30",
                        Rewards = new[] { new PlayerHubReward("灵丹", 1) },
                        Actions = new[] { buyAction }
                    }
                }
            });

            Assert.That(host.Q<Button>("commercialSectionProducts"), Is.Not.Null);
            Assert.That(host.Q<Button>("commercialRowoffer_1"), Is.Not.Null);
            InvokeButton(host.Q<Button>("commercialActionshop_buy"));
            InvokeButton(host.Q<Button>("commercialConfirm"));
            Assert.That(confirmed, Is.Not.Null);
            Assert.That(confirmed.Key, Is.EqualTo("offer_1"));
        }

        [Test]
        public void FormationRosterPanelRendersGridSlotsTroopFiltersAndActionButtons()
        {
            var host = new VisualElement();
            using var panel = FormationRosterPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);

            bool saved = false;
            panel.SaveRequested += () => saved = true;

            panel.Show(new FormationRosterViewState
            {
                SelectedSquad = 0,
                SquadCount = 1,
                CanEdit = true,
                CanSave = true,
                Heroes = new[]
                {
                    new FormationRosterHero { InstanceId = 1001L, GeneralId = 101, Name = "关羽", Troop = "枪兵", Level = 55, Stars = 5, CanPlace = true },
                    new FormationRosterHero { InstanceId = 1002L, GeneralId = 102, Name = "曹操", Troop = "骑兵", Level = 55, Stars = 5, CanPlace = true }
                }
            });

            Assert.That(host.Q<VisualElement>("formationTroopBar").childCount, Is.EqualTo(5));
            Assert.That(host.Q<Button>("formationAutoDeploy"), Is.Not.Null);
            var deployBtn = host.Q<Button>("formationSave");
            Assert.That(deployBtn.text, Is.EqualTo("出征"));
            InvokeButton(deployBtn);
            Assert.That(saved, Is.True);
        }

        [Test]
        public void TaskPanelRendersDailyTasksAndActiveChestsClaim()
        {
            var host = new VisualElement();
            using var panel = TaskPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);

            TaskClaimIntent? claimed = null;
            panel.ClaimRequested += intent => claimed = intent;

            panel.Show(new TaskViewState
            {
                Tab = TaskTab.Daily,
                BusinessDay = 20261204,
                DailyPoints = 100,
                DailyTasks = new[]
                {
                    new TaskRowView { Id = "t1", Name = "武将邀贤", Progress = 3, Target = 3, Points = 10, IsOpen = true, IsComplete = true }
                },
                DailyChests = new[]
                {
                    new TaskRowView
                    {
                        Id = "100", Name = "活跃宝箱", Progress = 100, Target = 100, IsOpen = true, IsComplete = true,
                        Rewards = new[] { new PlayerHubReward("元宝", 100) }
                    }
                }
            });

            Assert.That(host.Q<Label>("taskSummaryTitle").text, Is.EqualTo("每日活跃度：100"));
            var chestNode = host.Q<VisualElement>("taskRow-DailyChest-100");
            Assert.That(chestNode, Is.Not.Null);
            InvokeButton(chestNode.Q<Button>("taskRowClaim"));
            Assert.That(claimed.HasValue, Is.True);
            Assert.That(claimed.Value.Key, Is.EqualTo("100"));
        }

        [Test]
        public void LeaderboardOpensRoleModalAndThirdLevelHeroModal()
        {
            var host = new VisualElement();
            using var panel = LeaderboardPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);

            var topRole = new LeaderboardRow
            {
                SubjectId = "10001",
                Name = "剑道尘心",
                Detail = "无军团",
                Position = 1,
                Value = 1386080000L
            };
            panel.Show(new LeaderboardViewState
            {
                Kind = LeaderboardKind.Power,
                ValueLabel = "最强战力",
                Rows = new[] { topRole },
                CurrentRow = topRole
            });

            Assert.That(panel.IsRoleModalOpen, Is.False);
            Assert.That(panel.IsHeroModalOpen, Is.False);

            // 点击榜单角色打开二级「主公与最强武将」弹窗
            panel.OpenRoleModal(topRole);
            Assert.That(panel.IsRoleModalOpen, Is.True);
            Assert.That(host.Q<VisualElement>("leaderboardRoleHeroes").childCount, Is.EqualTo(10));

            // 点击最强武将头像再打开三级「武将信息详情」弹窗
            var firstHeroBtn = host.Q<Button>("leaderboardRoleHero_0");
            Assert.That(firstHeroBtn, Is.Not.Null);
            InvokeButton(firstHeroBtn);
            Assert.That(panel.IsHeroModalOpen, Is.True);

            // 关闭三级窗回二级窗，再关闭二级窗
            InvokeButton(host.Q<Button>("leaderboardHeroClose"));
            Assert.That(panel.IsHeroModalOpen, Is.False);
            Assert.That(panel.IsRoleModalOpen, Is.True);
            InvokeButton(host.Q<Button>("leaderboardRoleClose"));
            Assert.That(panel.IsRoleModalOpen, Is.False);
        }

        [Test]
        public void LegionDirectoryAndCurrentClanDependOnCallerState()
        {
            var host = new VisualElement();
            using var panel = LegionPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);
            var directory = Enumerable.Range(1, 100).Select(index => new LegionDirectoryRow
            {
                Id = (701234567890123400L + index).ToString(),
                Name = $"军团 {index}", CanApply = true, OccupancyText = "5/50",
            }).ToArray();
            panel.Show(new LegionViewState
            {
                Directory = directory,
                PendingApplicationText = "申请待审核",
                CreateLockReason = "创建条件未满足",
            });
            Assert.That(host.Q<ListView>().itemsSource.Count, Is.EqualTo(100));
            Assert.That(Texts(host), Has.Some.Contains("申请待审核"));
            Assert.That(Texts(host), Has.None.Contains(directory[0].Id));

            panel.Show(new LegionViewState
            {
                Current = new LegionSummaryView
                {
                    Id = directory[0].Id, Name = "义军营", OccupancyText = "2/50",
                    Announcement = "严守粮道，明日演武。",
                },
                Members = new[] { new LegionMemberView { Name = "刘备", OfficeLabel = "军团长", Level = 17 } },
            });
            Assert.That(Texts(host), Has.Some.Contains("义军营"));
            Assert.That(Texts(host), Has.Some.Contains("严守粮道"));
        }

        private static string[] Texts(VisualElement host) =>
            host.Query<TextElement>().ToList().Select(element => element.text ?? string.Empty).ToArray();
    }
}
