using System.Linq;
using NUnit.Framework;
using Sanguo.UI.PlayerHub.BattleHistory;
using Sanguo.UI.PlayerHub.Pve;
using UnityEngine.UIElements;

namespace Sanguo.Tests.UI
{
    public sealed class BattleHistoryPanelTests
    {
        [Test]
        public void ReportListUsesSuppliedLimitsAndKeepsRowsOnFailure()
        {
            var host = new VisualElement();
            using var panel = BattleHistoryPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);
            var rows = Enumerable.Range(1, 50).Select(index => new BattleHistoryRow
            {
                Id = (701234567890123450L + index).ToString(),
                ModeName = "主线",
                TimeText = $"12月4日 14:{index:00}",
                OutcomeText = index % 2 == 0 ? "胜利" : "战败",
            }).ToArray();
            panel.Show(new BattleHistoryViewState { Reports = rows, RetentionDays = 7, Limit = 50 });
            var list = host.Q<ListView>("battleHistoryList");
            Assert.That(list.itemsSource.Count, Is.EqualTo(50));
            Assert.That(host.Q<Label>("battleHistoryRetention").text, Does.Contain("7"));
            Assert.That(host.Q<Label>("battleHistoryRetention").text, Does.Contain("50"));
            Assert.That(host.Q<Label>("battleHistoryEmpty").style.display.value, Is.EqualTo(DisplayStyle.None));

            panel.ShowError("战报读取失败");
            Assert.That(list.itemsSource.Count, Is.EqualTo(50));
            panel.SetPending(true);
            Assert.That(list.enabledInHierarchy, Is.False);
            panel.SetPending(false);
            Assert.That(list.enabledInHierarchy, Is.True);
        }

        [Test]
        public void PveShowsBattleHistoryOnlyWhenCallerSuppliesAccess()
        {
            var host = new VisualElement();
            using var panel = PvePanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);
            panel.Show(new PveViewState { CanOpenBattleHistory = false });
            var entry = host.Q<Button>("battleHistoryButton");
            Assert.That(entry.style.display.value, Is.EqualTo(DisplayStyle.None));

            panel.Show(new PveViewState { CanOpenBattleHistory = true });
            Assert.That(entry.style.display.value, Is.Not.EqualTo(DisplayStyle.None));
            Assert.That(entry.enabledInHierarchy, Is.True);
            panel.SetPending(true);
            Assert.That(entry.enabledInHierarchy, Is.False);
            panel.Hide();
            panel.Show(new PveViewState { CanOpenBattleHistory = true });
            Assert.That(entry.enabledInHierarchy, Is.True);
        }
    }
}
