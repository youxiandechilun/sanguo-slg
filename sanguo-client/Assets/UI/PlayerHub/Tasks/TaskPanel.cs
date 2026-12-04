using System;
using System.Collections.Generic;
using System.Globalization;
using Sanguo.UI.PlayerHub;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Tasks
{
    public enum TaskTab
    {
        Daily,
        Opening,
        Achievements
    }

    public enum TaskClaimScope
    {
        DailyChest,
        OpeningTask,
        OpeningMilestone,
        Achievement
    }

    public readonly struct TaskClaimIntent
    {
        public TaskClaimScope Scope { get; }
        public string Key { get; }
        public int? BusinessDay { get; }

        public TaskClaimIntent(TaskClaimScope scope, string key, int? businessDay)
        {
            Scope = scope;
            Key = key ?? string.Empty;
            BusinessDay = businessDay;
        }
    }

    public class TaskViewState
    {
        public int BusinessDay { get; set; }
        public int DailyPoints { get; set; }
        public int OpeningDay { get; set; }
        public string OpeningEndsAt { get; set; }
        public bool OpeningClosed { get; set; }
        public TaskTab Tab { get; set; }
        public IReadOnlyList<TaskRowView> DailyTasks { get; set; }
        public IReadOnlyList<TaskRowView> DailyChests { get; set; }
        public IReadOnlyList<TaskRowView> OpeningTasks { get; set; }
        public IReadOnlyList<TaskRowView> OpeningMilestones { get; set; }
        public IReadOnlyList<TaskRowView> Achievements { get; set; }
    }

    public class TaskRowView
    {
        public string Id { get; set; }
        public string Name { get; set; }
        public long Progress { get; set; }
        public long Target { get; set; }
        public int Points { get; set; }
        public int OpensDay { get; set; }
        public bool IsComplete { get; set; }
        public bool IsOpen { get; set; }
        public bool IsClaimed { get; set; }
        public IReadOnlyList<PlayerHubReward> Rewards { get; set; }
    }

    /// <summary>
    /// 任务与成就精工面板（参考图 1）：
    /// 左侧佳人引导立绘占位框 + 右侧日常/开服/成就页签与古风奖励任务卡 + 底部活跃度黄金宝箱进度栏。
    /// 严格保留 taskTab* / taskSummaryTitle / taskRow-{section}-{id} / taskRowClaim / taskRowState 全部测试契约。
    /// </summary>
    public sealed class TaskPanel : IDisposable
    {
        private const string StyleSheetResourcePath = "SanguoTaskPanel";

        private enum SectionKind
        {
            DailyChest,
            DailyTask,
            OpeningMilestone,
            OpeningTask,
            Achievement
        }

        private sealed class RenderedEntry
        {
            public readonly SectionKind Section;
            public readonly TaskClaimScope? ClaimScope;
            public readonly TaskRowView Row;
            public Button ClaimButton;

            public RenderedEntry(SectionKind section, TaskClaimScope? claimScope, TaskRowView row)
            {
                Section = section;
                ClaimScope = claimScope;
                Row = row;
            }
        }

        private readonly PlayerHubShell _shell;
        private readonly VisualElement _root;
        private readonly Dictionary<TaskTab, Button> _tabButtons = new Dictionary<TaskTab, Button>(3);
        private readonly Dictionary<TaskTab, VisualElement> _tabDots = new Dictionary<TaskTab, VisualElement>(3);
        private readonly List<RenderedEntry> _entries = new List<RenderedEntry>();

        private readonly Label _helpTipLabel;
        private readonly ScrollView _listScroll;
        private readonly Label _emptyLabel;
        private readonly VisualElement _chestFooter;
        private readonly Label _summaryPrimaryLabel;
        private readonly Label _summaryMetaLabel;
        private readonly VisualElement _chestStrip;

        private TaskViewState _state;
        private bool _helpVisible;
        private bool _disposed;

        public event Action CloseRequested;
        public event Action RetryRequested;
        public event Action<TaskTab> TabSelected;
        public event Action<TaskClaimIntent> ClaimRequested;

        public static TaskPanel TryMount(VisualElement host)
        {
            PlayerHubShell shell = PlayerHubShell.TryMount(host, "军务任务");
            return shell != null ? new TaskPanel(shell) : null;
        }

        private TaskPanel(PlayerHubShell shell)
        {
            _shell = shell;
            _shell.CloseRequested += OnShellCloseRequested;
            _shell.RetryRequested += OnShellRetryRequested;

            VisualElement body = _shell.Body;
            body.Clear();

            _root = new VisualElement { name = "taskRoot" };
            _root.AddToClassList("task-root");
            var styleSheet = Sanguo.App.HotUpdate.HotUpdateAssetProvider.LoadStyleSheet(StyleSheetResourcePath);
            if (styleSheet != null) _root.styleSheets.Add(styleSheet);

            var mainRow = new VisualElement();
            mainRow.AddToClassList("task-main-row");

            // 1. 左侧：引导佳人立绘占位框 + ? 提示
            var leftBox = new VisualElement();
            leftBox.AddToClassList("task-left-portrait");
            var guideArt = new VisualElement { pickingMode = PickingMode.Ignore };
            guideArt.AddToClassList("task-guide-art");
            guideArt.AddToClassList("task-ic-guide");
            leftBox.Add(guideArt);

            var helpBtn = new Button(OnToggleHelp) { name = "taskHelpBtn", text = "?" };
            helpBtn.AddToClassList("task-help-btn");
            leftBox.Add(helpBtn);

            _helpTipLabel = new Label("完成日常任务自动累计活跃度，活跃度达标即可点击下方黄金宝箱领奖！");
            _helpTipLabel.AddToClassList("task-help-tip");
            _helpTipLabel.style.display = DisplayStyle.None;
            leftBox.Add(_helpTipLabel);
            mainRow.Add(leftBox);

            // 2. 右侧：页签栏 + 隐形滚动任务卡片列表
            var rightCol = new VisualElement();
            rightCol.AddToClassList("task-right-col");

            var tabsBar = new VisualElement();
            tabsBar.AddToClassList("task-tabs-bar");
            AddTabButton(tabsBar, TaskTab.Daily, "日常");
            AddTabButton(tabsBar, TaskTab.Opening, "开服");
            AddTabButton(tabsBar, TaskTab.Achievements, "成就");
            rightCol.Add(tabsBar);

            _listScroll = new ScrollView(ScrollViewMode.Vertical)
            {
                name = "taskListScroll",
                verticalScrollerVisibility = ScrollerVisibility.Hidden,
                horizontalScrollerVisibility = ScrollerVisibility.Hidden
            };
            _listScroll.AddToClassList("task-list-scroll");
            _emptyLabel = new Label("暂无任务条目。") { name = "taskEmptyLabel" };
            _emptyLabel.AddToClassList("player-hub-empty");
            _emptyLabel.style.display = DisplayStyle.None;
            rightCol.Add(_listScroll);
            rightCol.Add(_emptyLabel);
            mainRow.Add(rightCol);
            _root.Add(mainRow);

            // 3. 底部：每日活跃度积分 + 阶梯黄金宝箱进度栏（复刻图 1）
            _chestFooter = new VisualElement { name = "taskChestFooter" };
            _chestFooter.AddToClassList("task-chest-footer");

            var summaryCol = new VisualElement();
            summaryCol.AddToClassList("task-chest-summary");
            _summaryPrimaryLabel = new Label { name = "taskSummaryTitle" };
            _summaryPrimaryLabel.AddToClassList("task-chest-title");
            _summaryMetaLabel = new Label { name = "taskSummaryMeta" };
            _summaryMetaLabel.AddToClassList("task-chest-meta");
            summaryCol.Add(_summaryPrimaryLabel);
            summaryCol.Add(_summaryMetaLabel);
            _chestFooter.Add(summaryCol);

            _chestStrip = new VisualElement { name = "taskChestStrip" };
            _chestStrip.AddToClassList("task-chest-strip");
            _chestFooter.Add(_chestStrip);
            _root.Add(_chestFooter);

            body.Add(_root);
        }

        public void Show(TaskViewState state)
        {
            if (_disposed) return;
            if (state == null)
            {
                ShowError("任务数据为空，请重试。");
                return;
            }

            _state = state;
            RenderTabs(state);
            RenderSummary(state);
            RenderListAndChests(state);
            RefreshInteractivity();
            _shell.Show();
        }

        public void ShowLoading(string message)
        {
            if (!_disposed) _shell.ShowLoading(message);
        }

        public void ShowError(string message)
        {
            if (!_disposed) _shell.ShowError(message);
        }

        public void SetPending(bool pending, string message = null)
        {
            if (_disposed) return;
            _shell.SetPending(pending, message);
            RefreshInteractivity();
        }

        public void Hide()
        {
            if (!_disposed) _shell.Hide();
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;
            _shell.CloseRequested -= OnShellCloseRequested;
            _shell.RetryRequested -= OnShellRetryRequested;
            CloseRequested = null;
            RetryRequested = null;
            TabSelected = null;
            ClaimRequested = null;
            _entries.Clear();
            _state = null;
            _shell.Dispose();
        }

        private void OnShellCloseRequested() { if (!_disposed) CloseRequested?.Invoke(); }
        private void OnShellRetryRequested() { if (!_disposed) RetryRequested?.Invoke(); }

        private void OnToggleHelp()
        {
            _helpVisible = !_helpVisible;
            _helpTipLabel.style.display = _helpVisible ? DisplayStyle.Flex : DisplayStyle.None;
        }

        private void AddTabButton(VisualElement parent, TaskTab tab, string title)
        {
            var button = new Button(() => OnTabClicked(tab))
            {
                name = $"taskTab{tab}",
                text = title,
                enableRichText = false
            };
            button.AddToClassList("player-hub-tab");
            button.AddToClassList("task-tab-btn");

            var dot = new VisualElement { pickingMode = PickingMode.Ignore };
            dot.AddToClassList("task-tab-dot");
            dot.style.display = DisplayStyle.None;
            button.Add(dot);

            parent.Add(button);
            _tabButtons[tab] = button;
            _tabDots[tab] = dot;
        }

        private void OnTabClicked(TaskTab tab)
        {
            if (_disposed || _shell.IsPending) return;
            if (_state != null && _state.Tab == tab) return;
            TabSelected?.Invoke(tab);
        }

        private void RenderTabs(TaskViewState state)
        {
            foreach (var pair in _tabButtons)
                pair.Value.EnableInClassList("player-hub-tab--active", pair.Key == state.Tab);

            _tabDots[TaskTab.Daily].style.display = HasClaimable(state.DailyChests) ? DisplayStyle.Flex : DisplayStyle.None;
            _tabDots[TaskTab.Opening].style.display = (HasClaimable(state.OpeningTasks) || HasClaimable(state.OpeningMilestones)) ? DisplayStyle.Flex : DisplayStyle.None;
            _tabDots[TaskTab.Achievements].style.display = HasClaimable(state.Achievements) ? DisplayStyle.Flex : DisplayStyle.None;
        }

        private static bool HasClaimable(IReadOnlyList<TaskRowView> rows)
        {
            if (rows == null) return false;
            for (int i = 0; i < rows.Count; i++)
            {
                var r = rows[i];
                if (r != null && r.IsOpen && r.IsComplete && !r.IsClaimed) return true;
            }
            return false;
        }

        private void RenderSummary(TaskViewState state)
        {
            switch (state.Tab)
            {
                case TaskTab.Daily:
                    _summaryPrimaryLabel.text = $"每日活跃度：{Math.Max(0, state.DailyPoints).ToString(CultureInfo.InvariantCulture)}";
                    _summaryMetaLabel.text = state.BusinessDay > 0 ? $"业务日：{state.BusinessDay}" : "每日活跃度宝箱";
                    break;
                case TaskTab.Opening:
                    _summaryPrimaryLabel.text = state.OpeningClosed
                        ? "开服活动已结束"
                        : (state.OpeningDay > 0 ? $"开服第 {state.OpeningDay} 日" : "开服活动");
                    _summaryMetaLabel.text = !string.IsNullOrWhiteSpace(state.OpeningEndsAt) ? $"截止：{state.OpeningEndsAt}" : "阶段里程碑宝箱";
                    break;
                default:
                    _summaryPrimaryLabel.text = "功勋成就";
                    _summaryMetaLabel.text = "达成成就直接点击领取";
                    break;
            }
        }

        private void RenderListAndChests(TaskViewState state)
        {
            _listScroll.Clear();
            _chestStrip.Clear();
            _entries.Clear();

            IReadOnlyList<TaskRowView> mainRows;
            SectionKind mainSection;
            TaskClaimScope? mainScope;
            string tagLabel;

            IReadOnlyList<TaskRowView> chestRows = null;
            SectionKind chestSection = SectionKind.DailyChest;
            TaskClaimScope chestScope = TaskClaimScope.DailyChest;

            switch (state.Tab)
            {
                case TaskTab.Daily:
                    mainRows = state.DailyTasks;
                    mainSection = SectionKind.DailyTask;
                    mainScope = null;
                    tagLabel = "日常";
                    chestRows = state.DailyChests;
                    chestSection = SectionKind.DailyChest;
                    chestScope = TaskClaimScope.DailyChest;
                    break;
                case TaskTab.Opening:
                    mainRows = state.OpeningTasks;
                    mainSection = SectionKind.OpeningTask;
                    mainScope = TaskClaimScope.OpeningTask;
                    tagLabel = "开服";
                    chestRows = state.OpeningMilestones;
                    chestSection = SectionKind.OpeningMilestone;
                    chestScope = TaskClaimScope.OpeningMilestone;
                    break;
                default:
                    mainRows = state.Achievements;
                    mainSection = SectionKind.Achievement;
                    mainScope = TaskClaimScope.Achievement;
                    tagLabel = "成就";
                    break;
            }

            // 1. 渲染中部任务卡片
            int rowCount = 0;
            if (mainRows != null)
            {
                for (int i = 0; i < mainRows.Count; i++)
                {
                    var row = mainRows[i];
                    if (row == null) continue;
                    var entry = new RenderedEntry(mainSection, mainScope, row);
                    _listScroll.Add(BuildTaskCard(entry, tagLabel));
                    _entries.Add(entry);
                    rowCount++;
                }
            }

            _emptyLabel.style.display = rowCount == 0 ? DisplayStyle.Flex : DisplayStyle.None;
            _listScroll.style.display = rowCount == 0 ? DisplayStyle.None : DisplayStyle.Flex;

            // 2. 渲染底部活跃度/里程碑黄金宝箱栏（保持 taskRow-DailyChest-{id} 与 taskRowClaim 契约）
            if (chestRows != null && chestRows.Count > 0)
            {
                _chestStrip.style.display = DisplayStyle.Flex;
                for (int i = 0; i < chestRows.Count; i++)
                {
                    var row = chestRows[i];
                    if (row == null) continue;
                    var entry = new RenderedEntry(chestSection, chestScope, row);
                    _chestStrip.Add(BuildChestNode(entry));
                    _entries.Add(entry);
                }
            }
            else
            {
                _chestStrip.style.display = DisplayStyle.None;
            }
        }

        private VisualElement BuildTaskCard(RenderedEntry entry, string ribbonText)
        {
            var row = entry.Row;
            var card = new VisualElement { name = $"taskRow-{entry.Section}-{row.Id ?? string.Empty}" };
            card.AddToClassList("task-card");

            var top = new VisualElement();
            top.AddToClassList("task-card-top");

            var titleWrap = new VisualElement();
            titleWrap.AddToClassList("task-card-title-wrap");
            var nameLbl = new Label(string.IsNullOrWhiteSpace(row.Name) ? "未命名任务" : row.Name);
            nameLbl.AddToClassList("task-card-name");
            string progressLine = row.Target > 0
                ? $"◆ 进度 {Math.Max(0, row.Progress):N0}/{row.Target:N0}" + (row.Points > 0 ? $" · 活跃 +{row.Points}" : string.Empty)
                : (row.Points > 0 ? $"◆ 活跃度 +{row.Points}" : "◆ 完成目标即可获奖励");
            var descLbl = new Label(progressLine);
            descLbl.AddToClassList("task-card-desc");
            titleWrap.Add(nameLbl);
            titleWrap.Add(descLbl);
            top.Add(titleWrap);

            string statusText = GetRowStateText(entry);
            var statusPill = new Label(statusText) { name = "taskRowState" };
            statusPill.AddToClassList("task-card-status-pill");
            if (row.IsClaimed) statusPill.AddToClassList("task-card-status-pill--done");
            top.Add(statusPill);
            card.Add(top);

            var body = new VisualElement();
            body.AddToClassList("task-card-body");

            var left = new VisualElement();
            left.AddToClassList("task-card-left");

            var thumb = new VisualElement();
            thumb.AddToClassList("task-scene-thumb");
            var sceneArt = new VisualElement { pickingMode = PickingMode.Ignore };
            sceneArt.AddToClassList("task-scene-art");
            sceneArt.AddToClassList("task-ic-scene");
            var ribbon = new Label(ribbonText) { pickingMode = PickingMode.Ignore };
            ribbon.AddToClassList("task-scene-ribbon");
            thumb.Add(sceneArt);
            thumb.Add(ribbon);
            left.Add(thumb);

            var rewardLbl = new Label("奖\n励");
            rewardLbl.AddToClassList("task-reward-label");
            left.Add(rewardLbl);

            var rewardIcons = new VisualElement();
            rewardIcons.AddToClassList("task-reward-icons");
            if (row.Rewards != null && row.Rewards.Count > 0)
            {
                for (int i = 0; i < row.Rewards.Count; i++)
                    rewardIcons.Add(BuildRewardSlot(row.Rewards[i]));
            }
            else if (row.Points > 0)
            {
                rewardIcons.Add(BuildRewardSlot(new PlayerHubReward("活跃", row.Points)));
            }
            left.Add(rewardIcons);
            body.Add(left);

            bool canClaim = CanClaim(entry);
            string btnText = row.IsClaimed
                ? "已领取"
                : (entry.ClaimScope == null ? (row.IsComplete ? "已达成" : "进行中") : (canClaim ? "领取" : "未达成"));
            var claimBtn = new Button(() => OnClaimClicked(entry))
            {
                name = "taskRowClaim",
                text = btnText
            };
            claimBtn.AddToClassList("task-claim-btn");
            if (!canClaim) claimBtn.AddToClassList("task-claim-btn--muted");
            entry.ClaimButton = claimBtn;
            body.Add(claimBtn);

            card.Add(body);
            return card;
        }

        private VisualElement BuildChestNode(RenderedEntry entry)
        {
            var row = entry.Row;
            bool canClaim = CanClaim(entry);
            var node = new VisualElement { name = $"taskRow-{entry.Section}-{row.Id ?? string.Empty}" };
            node.AddToClassList("task-chest-node");
            if (canClaim) node.AddToClassList("task-chest-node--ready");

            var ic = new VisualElement { pickingMode = PickingMode.Ignore };
            ic.AddToClassList("task-chest-icon");
            ic.AddToClassList("task-ic-chest");
            node.Add(ic);

            string targetLabel = row.Target > 0 ? $"{row.Target} 活跃" : (row.Name ?? "宝箱");
            var titleLbl = new Label(targetLabel);
            titleLbl.AddToClassList("task-chest-status");
            node.Add(titleLbl);

            if (row.Rewards != null && row.Rewards.Count > 0)
            {
                var r0 = row.Rewards[0];
                var rewardTip = new Label($"{r0.Name} x{r0.Quantity:N0}");
                rewardTip.AddToClassList("task-chest-status");
                node.Add(rewardTip);
            }

            var stateLbl = new Label(GetRowStateText(entry)) { name = "taskRowState" };
            stateLbl.AddToClassList("task-chest-status");
            node.Add(stateLbl);

            var btn = new Button(() => OnClaimClicked(entry))
            {
                name = "taskRowClaim",
                text = row.IsClaimed ? "已领取" : (canClaim ? "领取" : "未达标")
            };
            btn.AddToClassList("task-chest-btn");
            entry.ClaimButton = btn;
            node.Add(btn);
            return node;
        }

        private static VisualElement BuildRewardSlot(PlayerHubReward reward)
        {
            var wrap = new VisualElement { style = { flexDirection = FlexDirection.Row, alignItems = Align.Center } };
            var slot = new VisualElement();
            slot.AddToClassList("task-reward-slot");

            var ic = new VisualElement { pickingMode = PickingMode.Ignore };
            ic.AddToClassList("task-reward-slot-ic");
            ic.AddToClassList(GetRewardIconClass(reward.Name));
            slot.Add(ic);

            var qty = new Label(reward.Quantity.ToString(CultureInfo.InvariantCulture)) { pickingMode = PickingMode.Ignore };
            qty.AddToClassList("task-reward-slot-qty");
            slot.Add(qty);
            wrap.Add(slot);

            var nameTip = new Label($"{reward.Name} x{reward.Quantity:N0}");
            nameTip.AddToClassList("task-reward-name-chip");
            wrap.Add(nameTip);
            return wrap;
        }

        private static string GetRewardIconClass(string name)
        {
            if (string.IsNullOrWhiteSpace(name)) return "task-ic-reward-default";
            if (name.IndexOf("元宝", StringComparison.Ordinal) >= 0) return "task-ic-reward-ingot";
            if (name.IndexOf("铜", StringComparison.Ordinal) >= 0) return "task-ic-reward-coin";
            if (name.IndexOf("经验", StringComparison.Ordinal) >= 0 || name.IndexOf("活跃", StringComparison.Ordinal) >= 0) return "task-ic-reward-exp";
            return "task-ic-reward-default";
        }

        private static bool CanClaim(RenderedEntry entry)
        {
            if (entry?.Row == null || !entry.ClaimScope.HasValue) return false;
            return entry.Row.IsOpen && entry.Row.IsComplete && !entry.Row.IsClaimed;
        }

        private static string GetRowStateText(RenderedEntry entry)
        {
            var row = entry.Row;
            if (row == null) return "未开启";
            if (row.IsClaimed) return "已领取";
            if (!row.IsOpen) return row.OpensDay > 0 ? $"第{row.OpensDay}日开启" : "未开启";
            if (row.IsComplete) return entry.ClaimScope.HasValue ? "已完成" : "已完成";
            return row.Target > 0 ? $"{Math.Max(0, row.Progress)}/{row.Target}" : "进行中";
        }

        private void OnClaimClicked(RenderedEntry entry)
        {
            if (_disposed || _shell.IsPending || !CanClaim(entry)) return;
            int? businessDay = entry.ClaimScope == TaskClaimScope.DailyChest && _state != null && _state.BusinessDay > 0
                ? _state.BusinessDay
                : (int?)null;
            ClaimRequested?.Invoke(new TaskClaimIntent(entry.ClaimScope.Value, entry.Row.Id, businessDay));
        }

        private void RefreshInteractivity()
        {
            bool busy = _shell.IsPending;
            foreach (var pair in _tabButtons) pair.Value.SetEnabled(!busy);
            for (int i = 0; i < _entries.Count; i++)
            {
                var entry = _entries[i];
                if (entry.ClaimButton != null)
                    entry.ClaimButton.SetEnabled(!busy && CanClaim(entry));
            }
        }
    }
}
