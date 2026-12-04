using System;
using System.Collections.Generic;
using Sanguo.UI.PlayerHub;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Activities
{
    /// <summary>
    /// 支持的活动模板类型，分别对应 task_ladder、online_reward、wheel、exchange_shop。
    /// </summary>
    public enum ActivityTemplateKind
    {
        TaskLadder,
        OnlineReward,
        Wheel,
        ExchangeShop
    }

    /// <summary>
    /// 活动操作类型。
    /// </summary>
    public enum ActivityHubActionKind
    {
        Claim,
        CheckIn,
        Draw,
        Exchange
    }

    /// <summary>
    /// 活动中心整体视图状态，由调用方依据真实配置、进度与回执映射提供。
    /// </summary>
    public sealed class ActivityHubViewState
    {
        public IReadOnlyList<ActivityHubEntry> Entries { get; set; }
        public string SelectedActivityId { get; set; }
        public string ProgressText { get; set; }
        public string ReceiptText { get; set; }
        public IReadOnlyList<ActivityHubRow> Rows { get; set; }
        public IReadOnlyList<ActivityHubAction> Actions { get; set; }
        public IReadOnlyList<PlayerHubReward> ReceiptRewards { get; set; }
    }

    /// <summary>
    /// 左侧活动列表条目。
    /// </summary>
    public sealed class ActivityHubEntry
    {
        public string Id { get; set; }
        public string Title { get; set; }
        public string WindowText { get; set; }
        public string StatusText { get; set; }
        public ActivityTemplateKind Template { get; set; }
        public bool CanOpen { get; set; }
        public int ClaimableCount { get; set; }
    }

    /// <summary>
    /// 右侧活动详情中的档位/奖项/商品行。
    /// </summary>
    public sealed class ActivityHubRow
    {
        public string Id { get; set; }
        public string Title { get; set; }
        public string ProgressText { get; set; }
        public string LockReason { get; set; }
        public IReadOnlyList<PlayerHubReward> Rewards { get; set; }
        public ActivityHubAction Action { get; set; }
    }

    /// <summary>
    /// 活动可执行动作描述，保留服务端原始 ActivityId 与 Key。
    /// </summary>
    public sealed class ActivityHubAction
    {
        public string ActivityId { get; set; }
        public string Key { get; set; }
        public string Label { get; set; }
        public string CostText { get; set; }
        public string LockReason { get; set; }
        public ActivityHubActionKind Kind { get; set; }
        public long Quantity { get; set; }
        public bool CanExecute { get; set; }
        public bool RequiresConfirmation { get; set; }
    }

    /// <summary>
    /// 三国 SLG 玩家中心活动列表与详情叶子面板（Unity 6000.3 UI Toolkit）。
    /// </summary>
    public sealed class ActivityHubPanel : IDisposable
    {
        private const float CompactBreakpoint = 760f;

        // 主城古风调色板：墨漆底、深檀卡片、青铜描边、鎏金高亮、朱砂行动印、宣纸文字
        private static readonly Color BgInk = new Color(0.094f, 0.078f, 0.063f, 0.96f);
        private static readonly Color BgCard = new Color(0.141f, 0.114f, 0.090f, 0.96f);
        private static readonly Color BgSubCard = new Color(0.180f, 0.145f, 0.114f, 1f);
        private static readonly Color BgSelected = new Color(0.243f, 0.184f, 0.118f, 1f);
        private static readonly Color BgConfirm = new Color(0.235f, 0.145f, 0.098f, 1f);
        private static readonly Color BgAction = new Color(0.561f, 0.176f, 0.133f, 1f);
        private static readonly Color BgActionMuted = new Color(0.251f, 0.212f, 0.176f, 1f);
        private static readonly Color BgBadgeJade = new Color(0.180f, 0.435f, 0.369f, 1f);
        private static readonly Color BorderBronze = new Color(0.431f, 0.337f, 0.212f, 1f);
        private static readonly Color BorderGold = new Color(0.831f, 0.686f, 0.416f, 1f);
        private static readonly Color TextPaper = new Color(0.949f, 0.906f, 0.827f, 1f);
        private static readonly Color TextMuted = new Color(0.722f, 0.659f, 0.557f, 1f);
        private static readonly Color TextGold = new Color(0.910f, 0.769f, 0.471f, 1f);
        private static readonly Color TextWarn = new Color(0.878f, 0.494f, 0.427f, 1f);

        private readonly PlayerHubShell _shell;
        private readonly VisualElement _root;
        private readonly VisualElement _panes;
        private readonly VisualElement _listPane;
        private readonly VisualElement _detailPane;
        private readonly ScrollView _listScroll;
        private readonly ScrollView _detailScroll;
        private readonly Button _refreshButton;
        private readonly Label _pendingBanner;
        private readonly VisualElement _confirmBar;
        private readonly Label _confirmLabel;
        private readonly Button _confirmButton;
        private readonly Button _cancelConfirmButton;
        private readonly List<(Button Button, bool BaseEnabled)> _interactiveButtons = new List<(Button, bool)>();

        private ActivityHubAction _pendingConfirmAction;
        private int _pendingConfirmGeneration;
        private int _renderGeneration;
        private bool _isPending;
        private bool _isCompact;
        private bool _disposed;

        public event Action<string> ActivitySelected;
        public event Action<ActivityHubAction> ActionRequested;
        public event Action RefreshRequested;
        public event Action CloseRequested;
        public event Action RetryRequested;

        public static ActivityHubPanel TryMount(VisualElement host)
        {
            var shell = PlayerHubShell.TryMount(host, "活动");
            return shell == null ? null : new ActivityHubPanel(shell);
        }

        private ActivityHubPanel(PlayerHubShell shell)
        {
            _shell = shell ?? throw new ArgumentNullException(nameof(shell));
            _shell.CloseRequested += OnShellCloseRequested;
            _shell.RetryRequested += OnShellRetryRequested;

            _root = new VisualElement { name = "activityHubRoot" };
            _root.style.flexGrow = 1f;
            _root.style.flexDirection = FlexDirection.Column;
            _root.style.backgroundColor = BgInk;
            _root.style.paddingLeft = 12f;
            _root.style.paddingRight = 12f;
            _root.style.paddingTop = 10f;
            _root.style.paddingBottom = 10f;
            _root.RegisterCallback<GeometryChangedEvent>(OnRootGeometryChanged);

            var toolbar = new VisualElement();
            toolbar.style.flexDirection = FlexDirection.Row;
            toolbar.style.alignItems = Align.Center;
            toolbar.style.justifyContent = Justify.SpaceBetween;
            toolbar.style.marginBottom = 8f;

            var subtitle = CreateLabel("九州盛事 · 实时配置与领奖回执", 13f, TextGold, FontStyle.Bold);
            _refreshButton = CreateButton("刷新", "activityRefresh", BgActionMuted, BorderBronze, OnRefreshClicked);
            toolbar.Add(subtitle);
            toolbar.Add(_refreshButton);
            _root.Add(toolbar);

            _pendingBanner = CreateLabel(string.Empty, 12f, TextGold, FontStyle.Bold);
            ApplyBox(_pendingBanner, BgSelected, BorderGold, 8f, 6f);
            _pendingBanner.style.marginBottom = 8f;
            _pendingBanner.style.display = DisplayStyle.None;
            _root.Add(_pendingBanner);

            _confirmBar = new VisualElement { name = "activityConfirmBar" };
            ApplyBox(_confirmBar, BgConfirm, BorderGold, 10f, 8f);
            _confirmBar.style.flexDirection = FlexDirection.Row;
            _confirmBar.style.flexWrap = Wrap.Wrap;
            _confirmBar.style.alignItems = Align.Center;
            _confirmBar.style.justifyContent = Justify.SpaceBetween;
            _confirmBar.style.marginBottom = 8f;
            _confirmBar.style.display = DisplayStyle.None;

            _confirmLabel = CreateLabel(string.Empty, 13f, TextPaper, FontStyle.Bold);
            _confirmLabel.style.flexGrow = 1f;
            _confirmLabel.style.flexShrink = 1f;
            _confirmLabel.style.marginRight = 8f;

            var confirmOps = new VisualElement();
            confirmOps.style.flexDirection = FlexDirection.Row;
            _confirmButton = CreateButton("确认执行", "activityConfirm", BgAction, BorderGold, OnConfirmClicked);
            _confirmButton.style.marginRight = 6f;
            _cancelConfirmButton = CreateButton("取消", "activityCancelConfirm", BgActionMuted, BorderBronze, OnCancelConfirmClicked);
            confirmOps.Add(_confirmButton);
            confirmOps.Add(_cancelConfirmButton);
            _confirmBar.Add(_confirmLabel);
            _confirmBar.Add(confirmOps);
            _root.Add(_confirmBar);

            _panes = new VisualElement();
            _panes.style.flexGrow = 1f;
            _panes.style.flexShrink = 1f;
            _panes.style.minHeight = 0f;

            _listPane = new VisualElement();
            ApplyBox(_listPane, BgCard, BorderBronze, 8f, 8f);
            _listPane.style.minHeight = 0f;
            _listScroll = new ScrollView(ScrollViewMode.Vertical);
            _listScroll.style.flexGrow = 1f;
            _listPane.Add(_listScroll);

            _detailPane = new VisualElement();
            ApplyBox(_detailPane, BgCard, BorderBronze, 12f, 10f);
            _detailPane.style.flexGrow = 1f;
            _detailPane.style.flexShrink = 1f;
            _detailPane.style.minWidth = 0f;
            _detailPane.style.minHeight = 0f;
            _detailScroll = new ScrollView(ScrollViewMode.Vertical);
            _detailScroll.style.flexGrow = 1f;
            _detailPane.Add(_detailScroll);

            _panes.Add(_listPane);
            _panes.Add(_detailPane);
            _root.Add(_panes);

            ApplyPaneLayout(false);
            _shell.Body.Add(_root);
        }

        public void Show(ActivityHubViewState state)
        {
            if (_disposed)
            {
                return;
            }

            _renderGeneration++;
            ClearConfirmation();
            _interactiveButtons.Clear();

            var generation = _renderGeneration;
            var selected = RenderEntryList(state, generation);
            RenderDetail(state, selected, generation);

            ApplyInteractiveState();
            _shell.Show();
        }

        public void ShowLoading(string message = null)
        {
            if (_disposed)
            {
                return;
            }

            _renderGeneration++;
            ClearConfirmation();
            SetPendingVisual(false, null);
            _shell.ShowLoading(message);
        }

        public void ShowError(string message = null)
        {
            if (_disposed)
            {
                return;
            }

            _renderGeneration++;
            ClearConfirmation();
            SetPendingVisual(false, null);
            _shell.ShowError(message);
        }

        public void SetPending(bool isPending, string message = null)
        {
            if (_disposed)
            {
                return;
            }

            if (isPending)
            {
                ClearConfirmation();
            }

            SetPendingVisual(isPending, message);
            ApplyInteractiveState();
        }

        public void Hide()
        {
            if (_disposed)
            {
                return;
            }

            _renderGeneration++;
            ClearConfirmation();
            _shell.Hide();
        }

        public void Dispose()
        {
            if (_disposed)
            {
                return;
            }

            _disposed = true;
            _renderGeneration++;
            ClearConfirmation();
            _interactiveButtons.Clear();
            _root.UnregisterCallback<GeometryChangedEvent>(OnRootGeometryChanged);
            _shell.CloseRequested -= OnShellCloseRequested;
            _shell.RetryRequested -= OnShellRetryRequested;
            _root.RemoveFromHierarchy();
            _shell.Dispose();
        }

        private ActivityHubEntry RenderEntryList(ActivityHubViewState state, int generation)
        {
            _listScroll.Clear();
            var entries = state?.Entries;
            if (entries == null || entries.Count == 0)
            {
                _listScroll.Add(CreateLabel("暂无进行中的活动。", 13f, TextMuted, FontStyle.Normal));
                return null;
            }

            ActivityHubEntry selected = null;
            var selectedId = state.SelectedActivityId;
            for (var i = 0; i < entries.Count; i++)
            {
                var entry = entries[i];
                if (entry == null)
                {
                    continue;
                }

                var isSelected = !string.IsNullOrEmpty(selectedId) &&
                                 string.Equals(entry.Id, selectedId, StringComparison.Ordinal);
                if (isSelected)
                {
                    selected = entry;
                }

                var entryId = entry.Id;
                var canOpen = entry.CanOpen && !string.IsNullOrEmpty(entryId);
                var button = new Button(() => OnEntryClicked(entryId, canOpen, generation))
                {
                    name = $"activityEntry{entryId ?? string.Empty}"
                };
                ApplyBox(button, isSelected ? BgSelected : BgSubCard, isSelected ? BorderGold : BorderBronze, 10f, 8f);
                button.style.flexDirection = FlexDirection.Column;
                button.style.alignItems = Align.Stretch;
                button.style.marginBottom = 8f;
                button.style.opacity = canOpen ? 1f : 0.55f;

                var head = new VisualElement();
                head.style.flexDirection = FlexDirection.Row;
                head.style.justifyContent = Justify.SpaceBetween;
                head.style.alignItems = Align.Center;

                var title = CreateLabel(
                    string.IsNullOrEmpty(entry.Title) ? (entryId ?? "未命名活动") : entry.Title,
                    14f,
                    isSelected ? TextGold : TextPaper,
                    FontStyle.Bold);
                title.style.flexShrink = 1f;
                head.Add(title);

                if (entry.ClaimableCount > 0)
                {
                    var badge = CreateLabel($"可领 {entry.ClaimableCount}", 11f, TextPaper, FontStyle.Bold);
                    ApplyBox(badge, BgBadgeJade, BorderGold, 6f, 2f);
                    badge.style.marginLeft = 6f;
                    head.Add(badge);
                }

                button.Add(head);

                var meta = CreateLabel(GetTemplateLabel(entry.Template), 11f, TextGold, FontStyle.Normal);
                meta.style.marginTop = 3f;
                button.Add(meta);

                if (!string.IsNullOrEmpty(entry.WindowText))
                {
                    var window = CreateLabel($"时间：{entry.WindowText}", 11f, TextMuted, FontStyle.Normal);
                    window.style.marginTop = 2f;
                    button.Add(window);
                }

                if (!string.IsNullOrEmpty(entry.StatusText))
                {
                    var status = CreateLabel(entry.StatusText, 11f, canOpen ? TextPaper : TextWarn, FontStyle.Normal);
                    status.style.marginTop = 2f;
                    button.Add(status);
                }

                RegisterInteractiveButton(button, canOpen);
                _listScroll.Add(button);
            }

            return selected;
        }

        private void RenderDetail(ActivityHubViewState state, ActivityHubEntry selected, int generation)
        {
            _detailScroll.Clear();
            if (state == null || (selected == null && string.IsNullOrEmpty(state.SelectedActivityId)))
            {
                _detailScroll.Add(CreateLabel("请从左侧选择一个活动查看详情。", 14f, TextMuted, FontStyle.Normal));
                return;
            }

            var header = new VisualElement();
            ApplyBox(header, BgSubCard, BorderGold, 12f, 10f);
            header.style.marginBottom = 10f;

            var titleRow = new VisualElement();
            titleRow.style.flexDirection = FlexDirection.Row;
            titleRow.style.flexWrap = Wrap.Wrap;
            titleRow.style.justifyContent = Justify.SpaceBetween;
            titleRow.style.alignItems = Align.Center;

            var heading = selected != null && !string.IsNullOrEmpty(selected.Title)
                ? selected.Title
                : (state.SelectedActivityId ?? "活动详情");
            titleRow.Add(CreateLabel(heading, 17f, TextGold, FontStyle.Bold));

            if (selected != null)
            {
                var tag = CreateLabel(GetTemplateLabel(selected.Template), 11f, TextPaper, FontStyle.Bold);
                ApplyBox(tag, BgSelected, BorderBronze, 8f, 3f);
                titleRow.Add(tag);
            }

            header.Add(titleRow);

            if (selected != null && !string.IsNullOrEmpty(selected.WindowText))
            {
                var window = CreateLabel($"生效时间：{selected.WindowText}", 12f, TextMuted, FontStyle.Normal);
                window.style.marginTop = 4f;
                header.Add(window);
            }

            if (selected != null && !string.IsNullOrEmpty(selected.StatusText))
            {
                var status = CreateLabel($"当前状态：{selected.StatusText}", 12f, TextPaper, FontStyle.Normal);
                status.style.marginTop = 2f;
                header.Add(status);
            }

            if (!string.IsNullOrEmpty(state.ProgressText))
            {
                var progressTitle = selected != null ? GetProgressSectionTitle(selected.Template) : "活动进度";
                var progressBox = new VisualElement();
                ApplyBox(progressBox, BgInk, BorderBronze, 8f, 6f);
                progressBox.style.marginTop = 8f;
                progressBox.Add(CreateLabel(progressTitle, 11f, TextGold, FontStyle.Bold));
                progressBox.Add(CreateLabel(state.ProgressText, 13f, TextPaper, FontStyle.Normal));
                header.Add(progressBox);
            }

            _detailScroll.Add(header);

            RenderReceipt(state);
            RenderTopActions(state.Actions, selected, generation);
            RenderRows(state.Rows, selected, generation);
        }

        private void RenderReceipt(ActivityHubViewState state)
        {
            var hasText = !string.IsNullOrEmpty(state.ReceiptText);
            var hasRewards = state.ReceiptRewards != null && state.ReceiptRewards.Count > 0;
            if (!hasText && !hasRewards)
            {
                return;
            }

            var box = new VisualElement();
            ApplyBox(box, BgSelected, BorderGold, 10f, 8f);
            box.style.marginBottom = 10f;
            box.Add(CreateLabel("最近回执", 12f, TextGold, FontStyle.Bold));

            if (hasText)
            {
                var msg = CreateLabel(state.ReceiptText, 13f, TextPaper, FontStyle.Normal);
                msg.style.marginTop = 4f;
                box.Add(msg);
            }

            if (hasRewards)
            {
                box.Add(BuildRewardStrip(state.ReceiptRewards));
            }

            _detailScroll.Add(box);
        }

        private void RenderTopActions(IReadOnlyList<ActivityHubAction> actions, ActivityHubEntry selected, int generation)
        {
            if (actions == null || actions.Count == 0)
            {
                return;
            }

            var section = new VisualElement();
            ApplyBox(section, BgSubCard, BorderBronze, 10f, 8f);
            section.style.marginBottom = 10f;
            section.Add(CreateLabel(
                selected != null ? GetActionSectionTitle(selected.Template) : "可执行操作",
                12f,
                TextGold,
                FontStyle.Bold));

            var wrap = new VisualElement();
            wrap.style.flexDirection = FlexDirection.Row;
            wrap.style.flexWrap = Wrap.Wrap;
            wrap.style.marginTop = 6f;

            for (var i = 0; i < actions.Count; i++)
            {
                var action = actions[i];
                if (action == null)
                {
                    continue;
                }

                var block = BuildActionBlock(action, generation, null);
                block.style.marginRight = 8f;
                block.style.marginBottom = 6f;
                wrap.Add(block);
            }

            section.Add(wrap);
            _detailScroll.Add(section);
        }

        private void RenderRows(IReadOnlyList<ActivityHubRow> rows, ActivityHubEntry selected, int generation)
        {
            var sectionTitle = selected != null ? GetRowsSectionTitle(selected.Template) : "活动明细";
            var heading = CreateLabel(sectionTitle, 13f, TextGold, FontStyle.Bold);
            heading.style.marginBottom = 6f;
            _detailScroll.Add(heading);

            if (rows == null || rows.Count == 0)
            {
                _detailScroll.Add(CreateLabel("暂无可展示的明细条目。", 13f, TextMuted, FontStyle.Normal));
                return;
            }

            for (var i = 0; i < rows.Count; i++)
            {
                var row = rows[i];
                if (row == null)
                {
                    continue;
                }

                var card = new VisualElement();
                ApplyBox(card, BgSubCard, BorderBronze, 10f, 8f);
                card.style.flexDirection = FlexDirection.Row;
                card.style.flexWrap = Wrap.Wrap;
                card.style.alignItems = Align.Center;
                card.style.justifyContent = Justify.SpaceBetween;
                card.style.marginBottom = 8f;

                var info = new VisualElement();
                info.style.flexGrow = 1f;
                info.style.flexShrink = 1f;
                info.style.minWidth = 180f;
                info.style.marginRight = 8f;

                info.Add(CreateLabel(
                    string.IsNullOrEmpty(row.Title) ? (row.Id ?? "档位") : row.Title,
                    14f,
                    TextPaper,
                    FontStyle.Bold));

                if (!string.IsNullOrEmpty(row.ProgressText))
                {
                    var progress = CreateLabel(row.ProgressText, 12f, TextMuted, FontStyle.Normal);
                    progress.style.marginTop = 3f;
                    info.Add(progress);
                }

                if (!string.IsNullOrEmpty(row.LockReason))
                {
                    var lockLabel = CreateLabel(row.LockReason, 12f, TextWarn, FontStyle.Normal);
                    lockLabel.style.marginTop = 2f;
                    info.Add(lockLabel);
                }

                if (row.Rewards != null && row.Rewards.Count > 0)
                {
                    info.Add(BuildRewardStrip(row.Rewards));
                }

                card.Add(info);

                if (row.Action != null)
                {
                    card.Add(BuildActionBlock(row.Action, generation, row.LockReason));
                }

                _detailScroll.Add(card);
            }
        }

        private VisualElement BuildActionBlock(ActivityHubAction action, int generation, string rowLockReason)
        {
            var container = new VisualElement();
            container.style.flexDirection = FlexDirection.Column;
            container.style.alignItems = Align.FlexEnd;
            container.style.flexShrink = 0f;

            var label = string.IsNullOrEmpty(action.Label) ? GetActionVerb(action.Kind) : action.Label;
            var buttonName = $"activityAction{action.Kind}_{action.Key ?? string.Empty}";
            var button = CreateButton(
                label,
                buttonName,
                action.CanExecute ? BgAction : BgActionMuted,
                action.CanExecute ? BorderGold : BorderBronze,
                () => OnActionClicked(action, generation));
            button.style.opacity = action.CanExecute ? 1f : 0.55f;
            RegisterInteractiveButton(button, action.CanExecute);
            container.Add(button);

            if (!string.IsNullOrEmpty(action.CostText))
            {
                var cost = CreateLabel($"消耗：{action.CostText}", 11f, TextGold, FontStyle.Normal);
                cost.style.marginTop = 3f;
                container.Add(cost);
            }

            if (!string.IsNullOrEmpty(action.LockReason) &&
                !string.Equals(action.LockReason, rowLockReason, StringComparison.Ordinal))
            {
                var reason = CreateLabel(action.LockReason, 11f, TextWarn, FontStyle.Normal);
                reason.style.marginTop = 2f;
                container.Add(reason);
            }

            return container;
        }

        private static VisualElement BuildRewardStrip(IReadOnlyList<PlayerHubReward> rewards)
        {
            var strip = new VisualElement();
            strip.style.flexDirection = FlexDirection.Row;
            strip.style.flexWrap = Wrap.Wrap;
            strip.style.marginTop = 6f;

            for (var i = 0; i < rewards.Count; i++)
            {
                var reward = rewards[i];
                var rewardName = string.IsNullOrEmpty(reward.Name) ? "奖励" : reward.Name;
                var chip = CreateLabel($"{rewardName} x{reward.Quantity}", 11f, TextPaper, FontStyle.Normal);
                ApplyBox(chip, BgInk, BorderBronze, 6f, 2f);
                chip.style.marginRight = 6f;
                chip.style.marginBottom = 4f;
                strip.Add(chip);
            }

            return strip;
        }

        private void OnEntryClicked(string entryId, bool canOpen, int generation)
        {
            if (_disposed || _isPending || generation != _renderGeneration || !canOpen || string.IsNullOrEmpty(entryId))
            {
                return;
            }

            ClearConfirmation();
            ActivitySelected?.Invoke(entryId);
        }

        private void OnActionClicked(ActivityHubAction action, int generation)
        {
            if (_disposed || _isPending || generation != _renderGeneration || action == null || !action.CanExecute)
            {
                return;
            }

            if (action.RequiresConfirmation)
            {
                _pendingConfirmAction = action;
                _pendingConfirmGeneration = generation;
                _confirmLabel.text = BuildConfirmationText(action);
                _confirmBar.style.display = DisplayStyle.Flex;
                ApplyInteractiveState();
                return;
            }

            ClearConfirmation();
            ActionRequested?.Invoke(action);
        }

        private void OnConfirmClicked()
        {
            if (_disposed ||
                _isPending ||
                _pendingConfirmAction == null ||
                _pendingConfirmGeneration != _renderGeneration ||
                !_pendingConfirmAction.CanExecute)
            {
                ClearConfirmation();
                return;
            }

            var confirmed = _pendingConfirmAction;
            ClearConfirmation();
            ActionRequested?.Invoke(confirmed);
        }

        private void OnCancelConfirmClicked()
        {
            if (_disposed)
            {
                return;
            }

            ClearConfirmation();
        }

        private void OnRefreshClicked()
        {
            if (_disposed || _isPending)
            {
                return;
            }

            ClearConfirmation();
            RefreshRequested?.Invoke();
        }

        private void OnShellCloseRequested()
        {
            if (!_disposed)
            {
                CloseRequested?.Invoke();
            }
        }

        private void OnShellRetryRequested()
        {
            if (!_disposed && !_isPending)
            {
                RetryRequested?.Invoke();
            }
        }

        private void OnRootGeometryChanged(GeometryChangedEvent evt)
        {
            if (_disposed || evt.newRect.width <= 0f)
            {
                return;
            }

            var compact = evt.newRect.width < CompactBreakpoint;
            if (compact != _isCompact)
            {
                ApplyPaneLayout(compact);
            }
        }

        private void ApplyPaneLayout(bool compact)
        {
            _isCompact = compact;
            if (compact)
            {
                _panes.style.flexDirection = FlexDirection.Column;
                _listPane.style.width = Length.Percent(100f);
                _listPane.style.minWidth = 0f;
                _listPane.style.maxWidth = StyleKeyword.None;
                _listPane.style.maxHeight = 200f;
                _listPane.style.flexShrink = 0f;
                _listPane.style.marginRight = 0f;
                _listPane.style.marginBottom = 10f;
            }
            else
            {
                _panes.style.flexDirection = FlexDirection.Row;
                _listPane.style.width = 250f;
                _listPane.style.minWidth = 220f;
                _listPane.style.maxWidth = 300f;
                _listPane.style.maxHeight = StyleKeyword.None;
                _listPane.style.flexShrink = 0f;
                _listPane.style.marginRight = 12f;
                _listPane.style.marginBottom = 0f;
            }
        }

        private void ClearConfirmation()
        {
            _pendingConfirmAction = null;
            _pendingConfirmGeneration = 0;
            _confirmLabel.text = string.Empty;
            _confirmBar.style.display = DisplayStyle.None;
            ApplyInteractiveState();
        }

        private void SetPendingVisual(bool isPending, string message)
        {
            _isPending = isPending;
            _pendingBanner.text = isPending
                ? (string.IsNullOrEmpty(message) ? "正在处理请求，请稍候..." : message)
                : string.Empty;
            _pendingBanner.style.display = isPending ? DisplayStyle.Flex : DisplayStyle.None;
        }

        private void RegisterInteractiveButton(Button button, bool baseEnabled)
        {
            _interactiveButtons.Add((button, baseEnabled));
            button.SetEnabled(!_isPending && baseEnabled);
        }

        private void ApplyInteractiveState()
        {
            _refreshButton.SetEnabled(!_isPending);
            var canConfirm = !_isPending &&
                             _pendingConfirmAction != null &&
                             _pendingConfirmGeneration == _renderGeneration &&
                             _pendingConfirmAction.CanExecute;
            _confirmButton.SetEnabled(canConfirm);
            _cancelConfirmButton.SetEnabled(!_isPending && _pendingConfirmAction != null);

            for (var i = 0; i < _interactiveButtons.Count; i++)
            {
                var item = _interactiveButtons[i];
                item.Button.SetEnabled(!_isPending && item.BaseEnabled);
            }
        }

        private static string BuildConfirmationText(ActivityHubAction action)
        {
            var title = string.IsNullOrEmpty(action.Label) ? GetActionVerb(action.Kind) : action.Label;
            var costPart = string.IsNullOrEmpty(action.CostText) ? string.Empty : $"，消耗：{action.CostText}";
            return $"确认执行「{title}」？数量：{action.Quantity}{costPart}";
        }

        private static string GetTemplateLabel(ActivityTemplateKind template)
        {
            switch (template)
            {
                case ActivityTemplateKind.TaskLadder: return "任务阶梯";
                case ActivityTemplateKind.OnlineReward: return "在线好礼";
                case ActivityTemplateKind.Wheel: return "祥瑞转盘";
                case ActivityTemplateKind.ExchangeShop: return "典藏兑换";
                default: return "活动";
            }
        }

        private static string GetProgressSectionTitle(ActivityTemplateKind template)
        {
            switch (template)
            {
                case ActivityTemplateKind.TaskLadder: return "任务与签到进度";
                case ActivityTemplateKind.OnlineReward: return "在线时长与门槛";
                case ActivityTemplateKind.Wheel: return "抽奖消耗与保底进度";
                case ActivityTemplateKind.ExchangeShop: return "兑换资格与限购说明";
                default: return "活动进度";
            }
        }

        private static string GetActionSectionTitle(ActivityTemplateKind template)
        {
            switch (template)
            {
                case ActivityTemplateKind.Wheel: return "转盘抽取";
                case ActivityTemplateKind.ExchangeShop: return "快捷兑换";
                default: return "快捷操作";
            }
        }

        private static string GetRowsSectionTitle(ActivityTemplateKind template)
        {
            switch (template)
            {
                case ActivityTemplateKind.TaskLadder: return "任务与签到档位";
                case ActivityTemplateKind.OnlineReward: return "在线时长奖励档位";
                case ActivityTemplateKind.Wheel: return "奖池与里程碑";
                case ActivityTemplateKind.ExchangeShop: return "兑换商品列表";
                default: return "活动明细";
            }
        }

        private static string GetActionVerb(ActivityHubActionKind kind)
        {
            switch (kind)
            {
                case ActivityHubActionKind.Claim: return "领取";
                case ActivityHubActionKind.CheckIn: return "签到";
                case ActivityHubActionKind.Draw: return "抽奖";
                case ActivityHubActionKind.Exchange: return "兑换";
                default: return "执行";
            }
        }

        private static Label CreateLabel(string text, float fontSize, Color color, FontStyle style)
        {
            var label = new Label(text ?? string.Empty);
            label.style.fontSize = fontSize;
            label.style.color = color;
            label.style.unityFontStyleAndWeight = style;
            label.style.whiteSpace = WhiteSpace.Normal;
            return label;
        }

        private static Button CreateButton(string text, string name, Color bg, Color border, Action clicked)
        {
            var button = new Button(clicked) { text = text, name = name };
            ApplyBox(button, bg, border, 12f, 6f);
            button.style.color = TextPaper;
            button.style.fontSize = 13f;
            button.style.unityFontStyleAndWeight = FontStyle.Bold;
            return button;
        }

        private static void ApplyBox(VisualElement element, Color bg, Color border, float padH, float padV)
        {
            element.style.backgroundColor = bg;
            element.style.borderLeftColor = border;
            element.style.borderRightColor = border;
            element.style.borderTopColor = border;
            element.style.borderBottomColor = border;
            element.style.borderLeftWidth = 1f;
            element.style.borderRightWidth = 1f;
            element.style.borderTopWidth = 1f;
            element.style.borderBottomWidth = 1f;
            element.style.borderTopLeftRadius = 4f;
            element.style.borderTopRightRadius = 4f;
            element.style.borderBottomLeftRadius = 4f;
            element.style.borderBottomRightRadius = 4f;
            element.style.paddingLeft = padH;
            element.style.paddingRight = padH;
            element.style.paddingTop = padV;
            element.style.paddingBottom = padV;
        }
    }
}
