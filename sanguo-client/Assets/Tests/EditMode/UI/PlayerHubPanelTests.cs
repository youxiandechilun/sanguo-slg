using System.Linq;
using NUnit.Framework;
using Sanguo.UI.PlayerHub;
using Sanguo.UI.PlayerHub.Inventory;
using Sanguo.UI.PlayerHub.Mail;
using Sanguo.UI.PlayerHub.Pve;
using Sanguo.UI.PlayerHub.Recruit;
using Sanguo.UI.PlayerHub.Tasks;
using UnityEngine.UIElements;

namespace Sanguo.Tests.UI
{
    public sealed class PlayerHubPanelTests
    {
        [Test]
        public void SharedShellImportsAndPreservesBodyDuringFailureAndPending()
        {
            var host = new VisualElement();
            var existing = new VisualElement();
            host.Add(existing);
            using var shell = PlayerHubShell.TryMount(host, "验证标题");
            Assert.That(shell, Is.Not.Null);
            Assert.That(host.Q<Label>("playerHubTitle").text, Is.EqualTo("验证标题"));
            var body = new Label("已加载内容");
            shell.Body.Add(body);

            shell.Show();
            shell.ShowError("连接失败");
            Assert.That(host.Q<Label>("playerHubStatus").text, Is.EqualTo("连接失败"));
            Assert.That(shell.Body.Contains(body), Is.True);
            shell.SetPending(true, "处理中");
            Assert.That(shell.IsPending, Is.True);
            Assert.That(shell.Body.enabledSelf, Is.False);
            shell.SetPending(false);
            Assert.That(shell.Body.enabledSelf, Is.True);
            shell.Dispose();
            Assert.That(host.childCount, Is.EqualTo(1));
            Assert.That(host[0], Is.SameAs(existing));
        }

        [Test]
        public void RecruitShowsRealResultWhileMissingPityStaysUnreported()
        {
            var host = new VisualElement();
            using var panel = RecruitPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);
            panel.Show(new RecruitViewState
            {
                Hall = RecruitHall.Normal,
                Pity = null,
                Offers = new[] { new RecruitOfferView { Count = 1, Payment = RecruitPayment.Token, CostText = "普通招募令 × 1", CanDraw = true } },
                LastDraw = new[] { new RecruitCardView { GeneralId = 3401, Name = "刘备", Quality = "蓝", IsNew = true, Star = 1 } },
            });
            Assert.That(Labels(host), Has.Some.Contains("刘备"));
            Assert.That(Labels(host), Has.None.Contains("保底：0"));
        }

        [Test]
        public void RecruitMountsBelowTopBarShowsDualPoolsOddsModalAndSummonVfx()
        {
            var host = new VisualElement();
            var topBar = new VisualElement { name = "topBar" };
            host.Add(topBar);

            using var panel = RecruitPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);

            var recruitRoot = host.Q<VisualElement>("recruitPanelRoot");
            var vfxOverlay = host.Q<VisualElement>("recruitSummonVfxOverlay");
            Assert.That(recruitRoot, Is.Not.Null);
            Assert.That(vfxOverlay, Is.Not.Null);
            Assert.That(host.IndexOf(recruitRoot), Is.LessThan(host.IndexOf(topBar)));
            Assert.That(host.IndexOf(vfxOverlay), Is.GreaterThan(host.IndexOf(topBar)));

            panel.Show(new RecruitViewState
            {
                Hall = RecruitHall.Advanced,
                NormalPity = new RecruitPityView { Blue = 3 },
                AdvancedPity = new RecruitPityView { Purple = 4, Red = 18 },
                NormalTokenCount = 12,
                AdvancedTokenCount = 25,
                VipLevel = 15,
                VipHalfPriceRemaining = 3,
                NormalOffers = new[]
                {
                    new RecruitOfferView { Count = 1, Payment = RecruitPayment.Free, CanDraw = true },
                    new RecruitOfferView { Count = 10, Payment = RecruitPayment.Token, CanDraw = true },
                },
                AdvancedOffers = new[]
                {
                    new RecruitOfferView { Count = 1, Payment = RecruitPayment.Token, CanDraw = true },
                    new RecruitOfferView { Count = 10, Payment = RecruitPayment.Token, CanDraw = true },
                },
                PlaySummonReveal = true,
                LastDraw = new[]
                {
                    new RecruitCardView { GeneralId = 5001, Name = "关羽", Quality = "红", IsNew = true, Star = 5 }
                },
            });

            Assert.That(host.Q<Label>("normalPlaqueTitle").text, Does.Contain("低"));
            Assert.That(host.Q<Label>("advancedPlaqueTitle").text, Does.Contain("高"));
            Assert.That(panel.IsSummonVfxPlaying, Is.True);
            Assert.That(panel.IsResultOverlayOpen, Is.False);

            // 按返回跳过全屏召唤特效并切入结果页
            Assert.That(panel.HandleBackNavigation(), Is.True);
            Assert.That(panel.IsSummonVfxPlaying, Is.False);
            Assert.That(panel.IsResultOverlayOpen, Is.True);
            Assert.That(Labels(host), Has.Some.Contains("关羽"));

            // 再次按返回关闭结果页回到双池首页
            Assert.That(panel.HandleBackNavigation(), Is.True);
            Assert.That(panel.IsResultOverlayOpen, Is.False);

            // 左上角问号按钮与概率说明弹窗开关验证
            var oddsBtn = host.Q<Button>("recruitOddsBtn");
            Assert.That(oddsBtn, Is.Not.Null);
            panel.OpenOddsModal();
            Assert.That(panel.IsOddsModalOpen, Is.True);
            Assert.That(Labels(host), Has.Some.Contains("邀贤概率与规则说明"));
            Assert.That(Labels(host), Has.Some.Contains("0.30%"));
            Assert.That(panel.HandleBackNavigation(), Is.True);
            Assert.That(panel.IsOddsModalOpen, Is.False);
        }

        [Test]
        public void InventoryUsesVirtualizedListForLargeItemSets()
        {
            var host = new VisualElement();
            using var panel = InventoryPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);
            var items = Enumerable.Range(1, 250).Select(index => new InventoryItemView
            {
                ItemId = $"material-{index}", Name = $"材料 {index}", Category = "材料", Quantity = index,
            }).ToArray();
            panel.Show(new InventoryViewState { Items = items, Wallet = items });
            var list = host.Q<ListView>();
            Assert.That(list, Is.Not.Null);
            Assert.That(list.itemsSource.Count, Is.EqualTo(250));
        }

        [Test]
        public void MailSelectionRemainsOnRealAwardAfterPageRefresh()
        {
            var host = new VisualElement();
            using var panel = MailPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);
            var award = new MailLetterView
            {
                MailId = "701234567890123459", Subject = "每日排名奖励", CreatedAt = "12月4日 10:00",
                Ranked = true, Rewards = new[] { new PlayerHubReward("元宝", 50) },
            };
            var notice = new MailLetterView { MailId = "701234567890123458", Subject = "开服公告" };
            panel.Show(new MailViewState { Letters = new[] { award }, SelectedMailId = award.MailId, HasMore = true });
            panel.Show(new MailViewState { Letters = new[] { award, notice }, SelectedMailId = award.MailId });
            Assert.That(host.Q<ListView>().itemsSource.Count, Is.EqualTo(2));
            Assert.That(Labels(host), Has.Some.EqualTo("每日排名奖励"));
            Assert.That(Labels(host), Has.Some.EqualTo("元宝"));
            Assert.That(Labels(host), Has.None.Contains(award.MailId));
        }

        [Test]
        public void MailShowsOptionalMetadataAndClearsItForHistoricalMail()
        {
            var host = new VisualElement();
            using var panel = MailPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);
            var recent = new MailLetterView
            {
                MailId = "701234567890123459", Subject = "战报奖励",
                CategoryLabel = "战报", ExpiresAt = "12月11日 10:00",
            };
            var historical = new MailLetterView { MailId = "701234567890123458", Subject = "旧公告" };
            var letters = new[] { recent, historical };
            panel.Show(new MailViewState { Letters = letters, SelectedMailId = recent.MailId });
            var category = host.Q<Label>("mailCategoryLabel");
            var expiry = host.Q<Label>("mailExpiresAt");
            Assert.That(category.text, Is.EqualTo("战报"));
            Assert.That(expiry.text, Does.Contain("12月11日 10:00"));

            panel.Show(new MailViewState { Letters = letters, SelectedMailId = historical.MailId });
            Assert.That(category.text, Is.Empty);
            Assert.That(expiry.text, Is.Empty);
            Assert.That(category.style.display.value, Is.EqualTo(DisplayStyle.None));
            Assert.That(expiry.style.display.value, Is.EqualTo(DisplayStyle.None));
        }

        [Test]
        public void MailOpensDetailModalAndRewardPopupOnClaim()
        {
            var host = new VisualElement();
            using var panel = MailPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);

            var rewardLetter = new MailLetterView
            {
                MailId = "701234567890123499",
                Subject = "无双之战每日排名奖励",
                CategoryLabel = "系统",
                CreatedAt = "2026-11-25",
                Rewards = new[] { new PlayerHubReward("元宝", 42) },
            };
            panel.Show(new MailViewState { Letters = new[] { rewardLetter } });
            Assert.That(panel.IsDetailModalOpen, Is.False);
            Assert.That(panel.IsRewardModalOpen, Is.False);

            panel.OpenDetailForMail(rewardLetter.MailId);
            Assert.That(panel.IsDetailModalOpen, Is.True);
            Assert.That(host.Q<VisualElement>("mailAttachmentSlots").childCount, Is.EqualTo(6));

            panel.ShowClaimedRewards(rewardLetter.Rewards, "已领取测试奖励");
            Assert.That(panel.IsRewardModalOpen, Is.True);
            Assert.That(Labels(host), Has.Some.Contains("恭喜获得"));
            Assert.That(Labels(host), Has.Some.Contains("元宝"));

            panel.CloseRewardModal();
            Assert.That(panel.IsRewardModalOpen, Is.False);
            panel.CloseDetailModal();
            Assert.That(panel.IsDetailModalOpen, Is.False);
        }

        [Test]
        public void TasksRenderDailyProgressAndActualChestReward()
        {
            var host = new VisualElement();
            using var panel = TaskPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);
            panel.Show(new TaskViewState
            {
                Tab = TaskTab.Daily, BusinessDay = 20261204, DailyPoints = 20,
                DailyTasks = new[] { new TaskRowView { Id = "daily_login", Name = "登录游戏", IsOpen = true, IsComplete = true, Progress = 1, Target = 1, Points = 5 } },
                DailyChests = new[] { new TaskRowView { Id = "20", Name = "活跃宝箱", IsOpen = true, IsComplete = true, Progress = 20, Target = 20, Rewards = new[] { new PlayerHubReward("招募令", 2) } } },
            });
            Assert.That(Labels(host), Has.Some.EqualTo("登录游戏"));
            Assert.That(Labels(host), Has.Some.Contains("招募令"));
        }

        [Test]
        public void DailyPveRendersAllTiersFromNineDungeonsAndActualDrops()
        {
            var host = new VisualElement();
            using var panel = PvePanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);
            var tiers = Enumerable.Range(1, 12).Select(tier => new DailyTierView
            {
                Tier = tier, IsOpen = tier == 1, RecommendedPower = tier * 10000,
                Drops = new[] { new PlayerHubReward("铜钱", tier * 60) },
            }).ToArray();
            var dungeons = Enumerable.Range(1, 9).Select(index => new DailyDungeonView
            {
                Key = $"daily{index}", Name = $"资源副本 {index}", Tiers = tiers, IsOpen = true, RemainingAttempts = 2,
            }).ToArray();
            panel.Show(new PveViewState
            {
                Mode = PveMode.Daily, Modes = new[] { new PveModeView { Mode = PveMode.Daily, Name = "日常副本", IsOpen = true } },
                Dungeons = dungeons, SelectedDungeonKey = dungeons[8].Key, SelectedTier = 1,
            });
            var labels = Labels(host);
            Assert.That(labels, Has.Some.Contains("铜钱"));
            Assert.That(labels, Is.SupersetOf(Enumerable.Range(1, 12).Select(tier => $"难度 {tier}")));
            Assert.That(labels, Is.SupersetOf(Enumerable.Range(1, 9).Select(index => $"资源副本 {index}")));
        }

        [Test]
        public void RankedArenaUsesActualModeAvailabilityAndKeepsPracticeSeparate()
        {
            var host = new VisualElement();
            using var panel = PvePanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);
            const string roleId = "701234567890123459";
            var actions = new[]
            {
                new PveActionView { Intent = new PveIntent(PveMode.Drill, PveAction.ArenaEnter), CanExecute = true },
                new PveActionView { Intent = new PveIntent(PveMode.Drill, PveAction.ArenaRefresh), CanExecute = true },
                new PveActionView { Intent = new PveIntent(PveMode.Drill, PveAction.ArenaChallenge, roleId), CanExecute = true },
            };
            var mode = new PveModeView { Mode = PveMode.Drill, Name = "校场演武", IsOpen = false, LockReason = "主公18级开放" };
            panel.Show(new PveViewState { Mode = PveMode.Drill, Modes = new[] { mode }, Actions = actions, CanDrill = true });
            Assert.That(host.Query<Button>().ToList().Any(button => button.enabledSelf && button.text == "排位挑战"), Is.False);
            Assert.That(host.Query<Button>().ToList().Any(button => button.text == "无排名练习"), Is.False);

            mode.IsOpen = true;
            panel.Show(new PveViewState { Mode = PveMode.Drill, Modes = new[] { mode }, Actions = actions, CanDrill = true });
            var buttons = host.Query<Button>().ToList();
            Assert.That(buttons.Where(button => button.enabledSelf).Select(button => button.text),
                Is.SupersetOf(new[] { "进入排位", "刷新对手", "排位挑战", "无排名练习" }));
            Assert.That(Labels(host), Has.None.Contains(roleId));
        }

        private static string[] Labels(VisualElement host) => host.Query<Label>().ToList().Select(label => label.text ?? string.Empty).ToArray();
    }
}
