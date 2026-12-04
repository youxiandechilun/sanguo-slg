using System.Linq;
using NUnit.Framework;
using Sanguo.UI.Growth.Hero;
using Sanguo.UI.PlayerHub;
using UnityEngine.UIElements;

namespace Sanguo.Tests.UI
{
    public sealed class HeroGrowthDetailViewTests
    {
        [Test]
        public void GrowthLeafUsesSuppliedSlotsCostsAndKeepsTheHostIntact()
        {
            var host = new VisualElement();
            var existing = new Label("已有武将详情");
            host.Add(existing);
            using var view = HeroGrowthDetailView.TryMount(host);
            Assert.That(view, Is.Not.Null);
            view.Show(new HeroGrowthDetailState
            {
                Title = "自带战装",
                Section = HeroGrowthSection.Equipment,
                SelectedSlot = 1,
                Slots = new[]
                {
                    new HeroGrowthSlotView { Slot = 1, Name = "武器", ProgressText = "1 阶 9 级", IsAvailable = true },
                    new HeroGrowthSlotView { Slot = 2, Name = "头盔", ProgressText = "暂未提升", LockReason = "主公10级开放" },
                },
                Actions = new[]
                {
                    new HeroGrowthActionView
                    {
                        Intent = new HeroGrowthIntent(7, HeroGrowthAction.Upgrade, 1, "", 1),
                        Name = "强化", CanExecute = true, Costs = new[] { new PlayerHubReward("玄铁", 4) },
                    },
                },
            });

            Assert.That(Labels(host), Has.Some.Contains("1 阶 9 级"));
            Assert.That(Labels(host), Has.Some.Contains("主公10级开放"));
            Assert.That(Labels(host), Has.Some.Contains("玄铁"));
            view.SetPending(true);
            Assert.That(ButtonFor(host, "强化").enabledInHierarchy, Is.False);
            view.Dispose();
            Assert.That(host.childCount, Is.EqualTo(1));
            Assert.That(host[0], Is.SameAs(existing));
        }

        [Test]
        public void RebirthRequiresFreshServerPreviewAndShowsReturnedAssets()
        {
            var host = new VisualElement();
            using var view = HeroGrowthDetailView.TryMount(host);
            Assert.That(view, Is.Not.Null);
            var preview = new HeroGrowthPreviewView
            {
                Title = "重生预览", CanConfirm = true,
                Refunds = new[] { new PlayerHubReward("铜钱", 420) },
                DetachedStratagems = new[] { "先声夺人" },
            };
            var state = new HeroGrowthDetailState
            {
                Section = HeroGrowthSection.Rebirth, Title = "重生",
                Actions = new[]
                {
                    new HeroGrowthActionView
                    {
                        Intent = new HeroGrowthIntent(0, HeroGrowthAction.PreviewRebirth, 0, "", 1),
                        Name = "预览重生", CanExecute = true,
                    },
                    new HeroGrowthActionView
                    {
                        Intent = new HeroGrowthIntent(0, HeroGrowthAction.Rebirth, 0, "", 1),
                        Name = "确认重生", CanExecute = true,
                    },
                },
            };
            view.Show(state);
            Assert.That(ButtonFor(host, "确认重生").enabledInHierarchy, Is.False);
            Assert.That(ButtonFor(host, "预览重生").enabledInHierarchy, Is.True);

            state.Preview = preview;
            view.Show(state);
            Assert.That(Labels(host), Has.Some.Contains("铜钱"));
            Assert.That(Labels(host), Has.Some.Contains("先声夺人"));
            Assert.That(ButtonFor(host, "确认重生").enabledInHierarchy, Is.True);

            preview.CanConfirm = false;
            preview.LockReason = "养成状态已变化，请重新预览。";
            view.Show(state);
            Assert.That(ButtonFor(host, "确认重生").enabledInHierarchy, Is.False);
            Assert.That(Labels(host), Has.Some.Contains("重新预览"));
        }

        private static Button ButtonFor(VisualElement host, string text) =>
            host.Query<Button>().ToList().First(button => button.text == text);

        private static string[] Labels(VisualElement host) =>
            host.Query<Label>().ToList().Select(label => label.text ?? string.Empty).ToArray();
    }
}
