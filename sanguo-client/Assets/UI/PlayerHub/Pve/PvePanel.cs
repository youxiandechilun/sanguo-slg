using System;
using System.Collections.Generic;
using UnityEngine.UIElements;
using Sanguo.UI.PlayerHub;

namespace Sanguo.UI.PlayerHub.Pve
{
    public enum PveMode
    {
        Daily,
        Elite,
        Tower,
        Afk,
        Drill,
        DemonHunt,
        BaguaMaze
    }

    public enum PveAction
    {
        Challenge,
        Sweep,
        Buy,
        SweepAll,
        Reset,
        Claim,
        Quick,
        ArenaEnter,
        ArenaRefresh,
        ArenaChallenge
    }

    public readonly struct PveIntent
    {
        public PveMode Mode { get; }
        public PveAction Action { get; }
        public string Key { get; }
        public int? Difficulty { get; }
        public int? Stage { get; }
        public int? Count { get; }

        public PveIntent(
            PveMode mode,
            PveAction action,
            string key = null,
            int? difficulty = null,
            int? stage = null,
            int? count = null)
        {
            Mode = mode;
            Action = action;
            Key = key;
            Difficulty = difficulty;
            Stage = stage;
            Count = count;
        }
    }

    public class PveViewState
    {
        public PveMode Mode { get; set; }
        public IReadOnlyList<PveModeView> Modes { get; set; }
        public IReadOnlyList<DailyDungeonView> Dungeons { get; set; }
        public string SelectedDungeonKey { get; set; }
        public int? SelectedTier { get; set; }
        public IReadOnlyList<PveActionView> Actions { get; set; }
        public string Header { get; set; }
        public string Details { get; set; }
        public bool CanDrill { get; set; }
        public bool CanOpenBattleHistory { get; set; }
    }

    public class PveModeView
    {
        public PveMode Mode { get; set; }
        public string Name { get; set; }
        public string Description { get; set; }
        public bool IsOpen { get; set; }
        public string LockReason { get; set; }
    }

    public class DailyDungeonView
    {
        public string Key { get; set; }
        public string Name { get; set; }
        public string LockReason { get; set; }
        public int UnlockLevel { get; set; }
        public int UnlockDay { get; set; }
        public int RemainingAttempts { get; set; }
        public int PurchasesRemaining { get; set; }
        public bool IsOpen { get; set; }
        public long? NextPrice { get; set; }
        public IReadOnlyList<DailyTierView> Tiers { get; set; }
    }

    public class DailyTierView
    {
        public int Tier { get; set; }
        public int UnlockLevel { get; set; }
        public long RecommendedPower { get; set; }
        public bool IsOpen { get; set; }
        public bool IsCleared { get; set; }
        public IReadOnlyList<PlayerHubReward> Drops { get; set; }
    }

    public class PveActionView
    {
        public PveIntent Intent { get; set; }
        public string Name { get; set; }
        public string CostText { get; set; }
        public string UnavailableReason { get; set; }
        public bool CanExecute { get; set; }
    }

    public sealed class PvePanel : IDisposable
    {
        private readonly PlayerHubShell _shell;
        private readonly VisualElement _topNavRow;
        private readonly VisualElement _tabsContainer;
        private readonly Button _battleHistoryButton;
        private readonly VisualElement _splitContainer;
        private readonly ScrollView _leftScroll;
        private readonly ScrollView _rightScroll;

        private bool _disposed;
        private bool _canOpenBattleHistory;
        private bool _hasRendered;
        private PveMode _lastMode;
        private string _lastSelectedDungeonKey;
        private int? _lastSelectedTier;

        public event Action CloseRequested;
        public event Action RetryRequested;
        public event Action<PveMode> ModeSelected;
        public event Action<string> DungeonSelected;
        public event Action<int> DifficultySelected;
        public event Action<PveIntent> ActionRequested;
        public event Action DrillRequested;
        public event Action BattleHistoryRequested;

        private PvePanel(PlayerHubShell shell)
        {
            _shell = shell;
            _shell.CloseRequested += OnShellCloseRequested;
            _shell.RetryRequested += OnShellRetryRequested;

            _topNavRow = new VisualElement();
            _topNavRow.style.flexDirection = FlexDirection.Row;
            _topNavRow.style.alignItems = Align.Center;
            _topNavRow.style.justifyContent = Justify.SpaceBetween;
            _topNavRow.style.flexShrink = 0;

            _tabsContainer = new VisualElement();
            _tabsContainer.AddToClassList("player-hub-tabs");
            _tabsContainer.style.flexWrap = Wrap.Wrap;
            _tabsContainer.style.flexGrow = 1;
            _tabsContainer.style.flexShrink = 1;
            _tabsContainer.style.minWidth = 0;

            _battleHistoryButton = new Button();
            _battleHistoryButton.name = "battleHistoryButton";
            _battleHistoryButton.text = "战报";
            _battleHistoryButton.AddToClassList("player-hub-button");
            _battleHistoryButton.style.flexShrink = 0;
            _battleHistoryButton.style.marginLeft = StyleKeyword.Auto;
            _battleHistoryButton.clicked += OnBattleHistoryClicked;
            UpdateBattleHistoryButton();

            _topNavRow.Add(_tabsContainer);
            _topNavRow.Add(_battleHistoryButton);

            _splitContainer = new VisualElement();
            _splitContainer.AddToClassList("player-hub-split");
            _splitContainer.style.flexGrow = 1;
            _splitContainer.style.minHeight = 0;

            _leftScroll = new ScrollView(ScrollViewMode.Vertical);
            _leftScroll.AddToClassList("player-hub-list");
            _leftScroll.style.minHeight = 0;

            _rightScroll = new ScrollView(ScrollViewMode.Vertical);
            _rightScroll.AddToClassList("player-hub-detail");
            _rightScroll.style.flexGrow = 1;
            _rightScroll.style.minHeight = 0;

            _splitContainer.Add(_leftScroll);
            _splitContainer.Add(_rightScroll);

            _shell.Body.Add(_topNavRow);
            _shell.Body.Add(_splitContainer);
        }

        public static PvePanel TryMount(VisualElement host)
        {
            if (host == null)
            {
                return null;
            }

            PlayerHubShell shell = PlayerHubShell.TryMount(host, "征战演武", PlayerHubPresentation.SubPage);
            return shell == null ? null : new PvePanel(shell);
        }

        public void Show(PveViewState state)
        {
            if (_disposed)
            {
                return;
            }

            state = state ?? new PveViewState();

            bool sameMode = _hasRendered && _lastMode == state.Mode;
            float savedLeftScroll = sameMode ? GetVerticalScroll(_leftScroll) : 0f;
            float savedRightScroll = sameMode ? GetVerticalScroll(_rightScroll) : 0f;

            PveModeView activeMode = FindMode(state.Modes, state.Mode);
            DailyDungeonView selectedDungeon = ResolveSelectedDungeon(state.Dungeons, state.SelectedDungeonKey);
            string selectedDungeonKey = selectedDungeon != null ? selectedDungeon.Key : null;
            bool sameDungeon = sameMode && string.Equals(_lastSelectedDungeonKey, selectedDungeonKey, StringComparison.Ordinal);
            if (!sameDungeon)
            {
                savedRightScroll = 0f;
            }

            DailyTierView selectedTier = ResolveSelectedTier(
                selectedDungeon != null ? selectedDungeon.Tiers : null,
                state.SelectedTier,
                sameDungeon ? _lastSelectedTier : null);

            _hasRendered = true;
            _lastMode = state.Mode;
            _lastSelectedDungeonKey = selectedDungeonKey;
            _lastSelectedTier = selectedTier != null ? (int?)selectedTier.Tier : null;

            _canOpenBattleHistory = state.CanOpenBattleHistory;
            UpdateBattleHistoryButton();

            RenderTabs(state.Modes, state.Mode);
            RenderLeftPane(state, activeMode, selectedDungeonKey);
            RenderRightPane(state, activeMode, selectedDungeon, selectedTier);

            RestoreVerticalScroll(_leftScroll, savedLeftScroll);
            RestoreVerticalScroll(_rightScroll, savedRightScroll);

            _shell.Show();
        }

        public void ShowLoading(string message)
        {
            if (!_disposed)
            {
                _shell.ShowLoading(message);
            }
        }

        public void ShowError(string message)
        {
            if (!_disposed)
            {
                _shell.ShowError(message);
            }
        }

        public void SetPending(bool pending, string message = null)
        {
            if (!_disposed)
            {
                _shell.SetPending(pending, message);
                UpdateBattleHistoryButton();
            }
        }

        public void Hide()
        {
            if (!_disposed)
            {
                _shell.Hide();
                UpdateBattleHistoryButton();
            }
        }

        public void Dispose()
        {
            if (_disposed)
            {
                return;
            }

            _disposed = true;
            _shell.CloseRequested -= OnShellCloseRequested;
            _shell.RetryRequested -= OnShellRetryRequested;
            _battleHistoryButton.clicked -= OnBattleHistoryClicked;

            CloseRequested = null;
            RetryRequested = null;
            ModeSelected = null;
            DungeonSelected = null;
            DifficultySelected = null;
            ActionRequested = null;
            DrillRequested = null;
            BattleHistoryRequested = null;

            _topNavRow.RemoveFromHierarchy();
            _tabsContainer.RemoveFromHierarchy();
            _battleHistoryButton.RemoveFromHierarchy();
            _splitContainer.RemoveFromHierarchy();
            _shell.Dispose();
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
            if (!_disposed)
            {
                RetryRequested?.Invoke();
            }
        }

        private void OnBattleHistoryClicked()
        {
            if (!_disposed && !_shell.IsPending && _canOpenBattleHistory)
            {
                BattleHistoryRequested?.Invoke();
            }
        }

        private void UpdateBattleHistoryButton()
        {
            _battleHistoryButton.style.display = _canOpenBattleHistory ? DisplayStyle.Flex : DisplayStyle.None;
            _battleHistoryButton.SetEnabled(_canOpenBattleHistory && !_shell.IsPending);
        }

        private void RenderTabs(IReadOnlyList<PveModeView> modes, PveMode activeMode)
        {
            _tabsContainer.Clear();

            if (modes == null || modes.Count == 0)
            {
                _tabsContainer.AddToClassList("player-hub-hidden");
                return;
            }

            _tabsContainer.RemoveFromClassList("player-hub-hidden");

            for (int i = 0; i < modes.Count; i++)
            {
                PveModeView modeView = modes[i];
                if (modeView == null)
                {
                    continue;
                }

                string label = string.IsNullOrWhiteSpace(modeView.Name)
                    ? GetModeFallbackName(modeView.Mode)
                    : modeView.Name;

                if (!modeView.IsOpen)
                {
                    string reason = string.IsNullOrWhiteSpace(modeView.LockReason) ? "未开启" : modeView.LockReason;
                    label = label + "（" + reason + "）";
                }

                PveMode capturedMode = modeView.Mode;
                bool isOpen = modeView.IsOpen;
                var tabButton = new Button(() =>
                {
                    if (_disposed || _shell.IsPending || !isOpen)
                    {
                        return;
                    }

                    ModeSelected?.Invoke(capturedMode);
                })
                {
                    text = label,
                    tooltip = !isOpen && !string.IsNullOrWhiteSpace(modeView.LockReason)
                        ? modeView.LockReason
                        : (modeView.Description ?? string.Empty)
                };

                tabButton.AddToClassList("player-hub-tab");
                if (modeView.Mode == activeMode)
                {
                    tabButton.AddToClassList("player-hub-tab--active");
                }

                tabButton.SetEnabled(isOpen);
                _tabsContainer.Add(tabButton);
            }
        }

        private void RenderLeftPane(PveViewState state, PveModeView activeMode, string selectedDungeonKey)
        {
            _leftScroll.Clear();

            IReadOnlyList<DailyDungeonView> dungeons = state.Dungeons;
            if (dungeons != null && dungeons.Count > 0)
            {
                RenderDungeonList(dungeons, selectedDungeonKey);
                return;
            }

            RenderModeSummary(state, activeMode);
        }

        private void RenderDungeonList(IReadOnlyList<DailyDungeonView> dungeons, string selectedDungeonKey)
        {
            bool hasAny = false;
            for (int i = 0; i < dungeons.Count; i++)
            {
                DailyDungeonView dungeon = dungeons[i];
                if (dungeon == null)
                {
                    continue;
                }

                hasAny = true;
                bool isSelected = !string.IsNullOrEmpty(dungeon.Key) &&
                                  string.Equals(dungeon.Key, selectedDungeonKey, StringComparison.Ordinal);
                bool isOpen = dungeon.IsOpen && !string.IsNullOrEmpty(dungeon.Key);
                string capturedKey = dungeon.Key;

                var item = new Button(() =>
                {
                    if (_disposed || _shell.IsPending || !isOpen)
                    {
                        return;
                    }

                    _lastSelectedDungeonKey = capturedKey;
                    DungeonSelected?.Invoke(capturedKey);
                });

                item.AddToClassList("player-hub-row");
                if (isSelected)
                {
                    item.AddToClassList("player-hub-tab--active");
                }

                item.style.flexDirection = FlexDirection.Column;
                item.style.alignItems = Align.Stretch;
                item.SetEnabled(isOpen);

                var headerRow = new VisualElement();
                headerRow.style.flexDirection = FlexDirection.Row;
                headerRow.style.justifyContent = Justify.SpaceBetween;
                headerRow.style.alignItems = Align.Center;
                headerRow.style.flexWrap = Wrap.Wrap;

                var nameLabel = CreateLabel(
                    string.IsNullOrWhiteSpace(dungeon.Name) ? "未命名副本" : dungeon.Name,
                    "player-hub-heading");
                headerRow.Add(nameLabel);

                var statusBadge = CreateLabel(
                    dungeon.IsOpen ? (isSelected ? "已选" : "已开放") : "未开启",
                    "player-hub-badge");
                headerRow.Add(statusBadge);
                item.Add(headerRow);

                if (!dungeon.IsOpen)
                {
                    string lockText = BuildDungeonLockText(dungeon);
                    item.Add(CreateLabel(lockText, "player-hub-caption"));
                    item.tooltip = lockText;
                }
                else
                {
                    string meta = "剩余次数：" + dungeon.RemainingAttempts + "  可购次数：" + dungeon.PurchasesRemaining;
                    if (dungeon.NextPrice.HasValue)
                    {
                        meta += "  下次购买：" + dungeon.NextPrice.Value;
                    }

                    item.Add(CreateLabel(meta, "player-hub-caption"));
                }

                _leftScroll.Add(item);
            }

            if (!hasAny)
            {
                _leftScroll.Add(CreateLabel("暂无可用副本数据", "player-hub-empty"));
            }
        }

        private void RenderModeSummary(PveViewState state, PveModeView activeMode)
        {
            var card = new VisualElement();
            card.AddToClassList("player-hub-row");
            card.style.flexDirection = FlexDirection.Column;
            card.style.alignItems = Align.Stretch;

            string title = activeMode != null && !string.IsNullOrWhiteSpace(activeMode.Name)
                ? activeMode.Name
                : (!string.IsNullOrWhiteSpace(state.Header) ? state.Header : GetModeFallbackName(state.Mode));

            var titleRow = new VisualElement();
            titleRow.style.flexDirection = FlexDirection.Row;
            titleRow.style.justifyContent = Justify.SpaceBetween;
            titleRow.style.alignItems = Align.Center;
            titleRow.style.flexWrap = Wrap.Wrap;
            titleRow.Add(CreateLabel(title, "player-hub-heading"));

            if (activeMode != null)
            {
                titleRow.Add(CreateLabel(activeMode.IsOpen ? "已开放" : "未开启", "player-hub-badge"));
            }

            card.Add(titleRow);

            if (activeMode != null && !activeMode.IsOpen)
            {
                string lockReason = string.IsNullOrWhiteSpace(activeMode.LockReason) ? "当前玩法尚未开启" : activeMode.LockReason;
                card.Add(CreateLabel("开启条件：" + lockReason, "player-hub-caption"));
            }

            if (activeMode != null && !string.IsNullOrWhiteSpace(activeMode.Description))
            {
                card.Add(CreateLabel(activeMode.Description, "player-hub-caption"));
            }
            else if (string.IsNullOrWhiteSpace(state.Header) && string.IsNullOrWhiteSpace(state.Details))
            {
                card.Add(CreateLabel("暂无玩法摘要信息", "player-hub-empty"));
            }

            _leftScroll.Add(card);
        }

        private void RenderRightPane(
            PveViewState state,
            PveModeView activeMode,
            DailyDungeonView selectedDungeon,
            DailyTierView selectedTier)
        {
            _rightScroll.Clear();

            if (selectedDungeon != null)
            {
                RenderDungeonDetail(state, selectedDungeon, selectedTier);
            }
            else
            {
                RenderModeDetail(state, activeMode);
            }

            RenderActions(state, activeMode);
        }

        private void RenderDungeonDetail(PveViewState state, DailyDungeonView dungeon, DailyTierView selectedTier)
        {
            var headerBlock = new VisualElement();
            headerBlock.AddToClassList("player-hub-row");
            headerBlock.style.flexDirection = FlexDirection.Column;
            headerBlock.style.alignItems = Align.Stretch;

            var titleRow = new VisualElement();
            titleRow.style.flexDirection = FlexDirection.Row;
            titleRow.style.justifyContent = Justify.SpaceBetween;
            titleRow.style.alignItems = Align.Center;
            titleRow.style.flexWrap = Wrap.Wrap;

            string heading = string.IsNullOrWhiteSpace(dungeon.Name) ? "副本详情" : dungeon.Name;
            titleRow.Add(CreateLabel(heading, "player-hub-heading"));
            titleRow.Add(CreateLabel(dungeon.IsOpen ? "已开放" : "未开启", "player-hub-badge"));
            headerBlock.Add(titleRow);

            if (!dungeon.IsOpen)
            {
                headerBlock.Add(CreateLabel(BuildDungeonLockText(dungeon), "player-hub-caption"));
            }

            string attemptInfo = "剩余挑战次数：" + dungeon.RemainingAttempts +
                                 "  |  剩余购买次数：" + dungeon.PurchasesRemaining;
            if (dungeon.NextPrice.HasValue)
            {
                attemptInfo += "  |  下次购买价格：" + dungeon.NextPrice.Value;
            }

            headerBlock.Add(CreateLabel(attemptInfo, "player-hub-caption"));

            if (!string.IsNullOrWhiteSpace(state.Header) &&
                !string.Equals(state.Header, dungeon.Name, StringComparison.Ordinal))
            {
                headerBlock.Add(CreateLabel(state.Header, "player-hub-caption"));
            }

            if (!string.IsNullOrWhiteSpace(state.Details))
            {
                headerBlock.Add(CreateLabel(state.Details, "player-hub-caption"));
            }

            _rightScroll.Add(headerBlock);

            RenderTierList(dungeon.Tiers, selectedTier);
            RenderDrops(selectedTier);
        }

        private void RenderModeDetail(PveViewState state, PveModeView activeMode)
        {
            var block = new VisualElement();
            block.AddToClassList("player-hub-row");
            block.style.flexDirection = FlexDirection.Column;
            block.style.alignItems = Align.Stretch;

            string heading = !string.IsNullOrWhiteSpace(state.Header)
                ? state.Header
                : (activeMode != null && !string.IsNullOrWhiteSpace(activeMode.Name)
                    ? activeMode.Name
                    : GetModeFallbackName(state.Mode));

            block.Add(CreateLabel(heading, "player-hub-heading"));

            if (activeMode != null && !activeMode.IsOpen)
            {
                string lockReason = string.IsNullOrWhiteSpace(activeMode.LockReason) ? "当前模式未开启" : activeMode.LockReason;
                block.Add(CreateLabel("未开启原因：" + lockReason, "player-hub-caption"));
            }

            if (!string.IsNullOrWhiteSpace(state.Details))
            {
                block.Add(CreateLabel(state.Details, "player-hub-caption"));
            }
            else if (activeMode == null || string.IsNullOrWhiteSpace(activeMode.Description))
            {
                block.Add(CreateLabel("暂无详情信息", "player-hub-empty"));
            }

            _rightScroll.Add(block);
        }

        private void RenderTierList(IReadOnlyList<DailyTierView> tiers, DailyTierView selectedTier)
        {
            _rightScroll.Add(CreateLabel("难度档位", "player-hub-heading"));

            if (tiers == null || tiers.Count == 0)
            {
                _rightScroll.Add(CreateLabel("暂无难度档位数据", "player-hub-empty"));
                return;
            }

            int renderedCount = 0;
            for (int i = 0; i < tiers.Count; i++)
            {
                DailyTierView tier = tiers[i];
                if (tier == null)
                {
                    continue;
                }

                renderedCount++;
                bool isSelected = selectedTier != null && tier.Tier == selectedTier.Tier;
                bool isOpen = tier.IsOpen;
                int capturedTier = tier.Tier;

                var tierButton = new Button(() =>
                {
                    if (_disposed || _shell.IsPending || !isOpen)
                    {
                        return;
                    }

                    _lastSelectedTier = capturedTier;
                    DifficultySelected?.Invoke(capturedTier);
                });

                tierButton.AddToClassList("player-hub-row");
                if (isSelected)
                {
                    tierButton.AddToClassList("player-hub-tab--active");
                }

                tierButton.style.flexDirection = FlexDirection.Row;
                tierButton.style.justifyContent = Justify.SpaceBetween;
                tierButton.style.alignItems = Align.Center;
                tierButton.style.flexWrap = Wrap.Wrap;
                tierButton.SetEnabled(isOpen);

                var leftInfo = new VisualElement();
                leftInfo.style.flexDirection = FlexDirection.Column;
                leftInfo.style.flexGrow = 1;
                leftInfo.style.flexShrink = 1;

                leftInfo.Add(CreateLabel("难度 " + tier.Tier, "player-hub-heading"));

                string sub = "推荐战力：" + tier.RecommendedPower.ToString("N0");
                if (!tier.IsOpen && tier.UnlockLevel > 0)
                {
                    sub += "  |  需主公 " + tier.UnlockLevel + " 级开启";
                }
                else if (tier.UnlockLevel > 0)
                {
                    sub += "  |  开启等级：" + tier.UnlockLevel;
                }

                leftInfo.Add(CreateLabel(sub, "player-hub-caption"));
                tierButton.Add(leftInfo);

                string statusText = !tier.IsOpen
                    ? "未开启"
                    : (tier.IsCleared ? "已通关" : "可挑战");
                if (isSelected)
                {
                    statusText = "已选 · " + statusText;
                }

                tierButton.Add(CreateLabel(statusText, "player-hub-badge"));
                _rightScroll.Add(tierButton);
            }

            if (renderedCount == 0)
            {
                _rightScroll.Add(CreateLabel("暂无难度档位数据", "player-hub-empty"));
            }
        }

        private void RenderDrops(DailyTierView selectedTier)
        {
            string title = selectedTier != null
                ? "难度 " + selectedTier.Tier + " 掉落预览"
                : "掉落预览";
            _rightScroll.Add(CreateLabel(title, "player-hub-heading"));

            IReadOnlyList<PlayerHubReward> drops = selectedTier != null ? selectedTier.Drops : null;
            if (drops == null || drops.Count == 0)
            {
                _rightScroll.Add(CreateLabel("暂无掉落信息", "player-hub-empty"));
                return;
            }

            bool hasAny = false;
            for (int i = 0; i < drops.Count; i++)
            {
                PlayerHubReward reward = drops[i];
                if (string.IsNullOrWhiteSpace(reward.Name))
                {
                    continue;
                }

                hasAny = true;
                var row = new VisualElement();
                row.AddToClassList("player-hub-result-row");
                row.style.flexDirection = FlexDirection.Row;
                row.style.justifyContent = Justify.SpaceBetween;
                row.style.alignItems = Align.Center;

                row.Add(CreateLabel(string.IsNullOrWhiteSpace(reward.Name) ? "未知奖励" : reward.Name, "player-hub-caption"));
                row.Add(CreateLabel("×" + reward.Quantity.ToString("N0"), "player-hub-badge"));
                _rightScroll.Add(row);
            }

            if (!hasAny)
            {
                _rightScroll.Add(CreateLabel("暂无掉落信息", "player-hub-empty"));
            }
        }

        private void RenderActions(PveViewState state, PveModeView activeMode)
        {
            var actionsBar = new VisualElement();
            actionsBar.AddToClassList("player-hub-actions");
            actionsBar.style.flexWrap = Wrap.Wrap;

            var reasons = new List<string>();
            int renderedActions = 0;

            IReadOnlyList<PveActionView> actions = state.Actions;
            if (actions != null)
            {
                for (int i = 0; i < actions.Count; i++)
                {
                    PveActionView actionView = actions[i];
                    if (actionView == null)
                    {
                        continue;
                    }

                    renderedActions++;
                    PveIntent capturedIntent = actionView.Intent;
                    bool canExecute = actionView.CanExecute;
                    if (IsArenaAction(capturedIntent.Action))
                    {
                        bool isArenaOpen = state.Mode == PveMode.Drill &&
                                           capturedIntent.Mode == PveMode.Drill &&
                                           activeMode != null &&
                                           activeMode.IsOpen;
                        bool hasValidKey = capturedIntent.Action != PveAction.ArenaChallenge ||
                                           !string.IsNullOrWhiteSpace(capturedIntent.Key);
                        canExecute = canExecute && isArenaOpen && hasValidKey;
                    }

                    string buttonText = string.IsNullOrWhiteSpace(actionView.Name)
                        ? GetActionFallbackName(actionView.Intent.Action)
                        : actionView.Name;

                    if (!string.IsNullOrWhiteSpace(actionView.CostText))
                    {
                        buttonText += "（" + actionView.CostText + "）";
                    }

                    var button = new Button(() =>
                    {
                        if (_disposed || _shell.IsPending || !canExecute)
                        {
                            return;
                        }

                        ActionRequested?.Invoke(capturedIntent);
                    })
                    {
                        text = buttonText,
                        tooltip = !canExecute && !string.IsNullOrWhiteSpace(actionView.UnavailableReason)
                            ? actionView.UnavailableReason
                            : string.Empty
                    };

                    button.AddToClassList("player-hub-button");
                    if (canExecute && IsPrimaryAction(actionView.Intent.Action))
                    {
                        button.AddToClassList("player-hub-button--primary");
                    }

                    button.SetEnabled(canExecute);
                    actionsBar.Add(button);

                    if (!canExecute && !string.IsNullOrWhiteSpace(actionView.UnavailableReason))
                    {
                        reasons.Add((string.IsNullOrWhiteSpace(actionView.Name)
                            ? GetActionFallbackName(actionView.Intent.Action)
                            : actionView.Name) + "：" + actionView.UnavailableReason);
                    }
                }
            }

            bool isDrillOpen = state.Mode == PveMode.Drill && activeMode != null && activeMode.IsOpen && state.CanDrill;
            if (isDrillOpen)
            {
                renderedActions++;
                var drillButton = new Button(() =>
                {
                    if (_disposed || _shell.IsPending)
                    {
                        return;
                    }

                    DrillRequested?.Invoke();
                })
                {
                    text = "无排名练习"
                };

                drillButton.AddToClassList("player-hub-button");
                drillButton.AddToClassList("player-hub-button--primary");
                actionsBar.Add(drillButton);
            }

            if (renderedActions > 0)
            {
                _rightScroll.Add(actionsBar);
            }
            else
            {
                string emptyHint = activeMode != null && !activeMode.IsOpen && !string.IsNullOrWhiteSpace(activeMode.LockReason)
                    ? activeMode.LockReason
                    : "当前暂无可执行操作";
                _rightScroll.Add(CreateLabel(emptyHint, "player-hub-empty"));
            }

            for (int i = 0; i < reasons.Count; i++)
            {
                _rightScroll.Add(CreateLabel(reasons[i], "player-hub-caption"));
            }
        }

        private DailyDungeonView ResolveSelectedDungeon(IReadOnlyList<DailyDungeonView> dungeons, string requestedKey)
        {
            if (dungeons == null || dungeons.Count == 0)
            {
                return null;
            }

            if (!string.IsNullOrEmpty(requestedKey))
            {
                DailyDungeonView byRequest = FindDungeonByKey(dungeons, requestedKey);
                if (byRequest != null)
                {
                    return byRequest;
                }
            }

            if (!string.IsNullOrEmpty(_lastSelectedDungeonKey))
            {
                DailyDungeonView byPrevious = FindDungeonByKey(dungeons, _lastSelectedDungeonKey);
                if (byPrevious != null)
                {
                    return byPrevious;
                }
            }

            DailyDungeonView firstNonNull = null;
            for (int i = 0; i < dungeons.Count; i++)
            {
                DailyDungeonView item = dungeons[i];
                if (item == null)
                {
                    continue;
                }

                if (firstNonNull == null)
                {
                    firstNonNull = item;
                }

                if (item.IsOpen)
                {
                    return item;
                }
            }

            return firstNonNull;
        }

        private static DailyDungeonView FindDungeonByKey(IReadOnlyList<DailyDungeonView> dungeons, string key)
        {
            for (int i = 0; i < dungeons.Count; i++)
            {
                DailyDungeonView item = dungeons[i];
                if (item != null && string.Equals(item.Key, key, StringComparison.Ordinal))
                {
                    return item;
                }
            }

            return null;
        }

        private static DailyTierView ResolveSelectedTier(
            IReadOnlyList<DailyTierView> tiers,
            int? requestedTier,
            int? previousTier)
        {
            if (tiers == null || tiers.Count == 0)
            {
                return null;
            }

            if (requestedTier.HasValue)
            {
                DailyTierView byRequest = FindTier(tiers, requestedTier.Value);
                if (byRequest != null)
                {
                    return byRequest;
                }
            }

            if (previousTier.HasValue)
            {
                DailyTierView byPrevious = FindTier(tiers, previousTier.Value);
                if (byPrevious != null)
                {
                    return byPrevious;
                }
            }

            DailyTierView firstNonNull = null;
            for (int i = 0; i < tiers.Count; i++)
            {
                DailyTierView tier = tiers[i];
                if (tier == null)
                {
                    continue;
                }

                if (firstNonNull == null)
                {
                    firstNonNull = tier;
                }

                if (tier.IsOpen)
                {
                    return tier;
                }
            }

            return firstNonNull;
        }

        private static DailyTierView FindTier(IReadOnlyList<DailyTierView> tiers, int tierNumber)
        {
            for (int i = 0; i < tiers.Count; i++)
            {
                DailyTierView tier = tiers[i];
                if (tier != null && tier.Tier == tierNumber)
                {
                    return tier;
                }
            }

            return null;
        }

        private static PveModeView FindMode(IReadOnlyList<PveModeView> modes, PveMode mode)
        {
            if (modes == null)
            {
                return null;
            }

            for (int i = 0; i < modes.Count; i++)
            {
                PveModeView item = modes[i];
                if (item != null && item.Mode == mode)
                {
                    return item;
                }
            }

            return null;
        }

        private static string BuildDungeonLockText(DailyDungeonView dungeon)
        {
            if (!string.IsNullOrWhiteSpace(dungeon.LockReason))
            {
                return dungeon.LockReason;
            }

            var parts = new List<string>(2);
            if (dungeon.UnlockLevel > 0)
            {
                parts.Add("主公 " + dungeon.UnlockLevel + " 级开启");
            }

            if (dungeon.UnlockDay > 0)
            {
                parts.Add("开服第 " + dungeon.UnlockDay + " 天开启");
            }

            return parts.Count > 0 ? string.Join("，", parts) : "当前尚未开启";
        }

        private static bool IsArenaAction(PveAction action)
        {
            return action == PveAction.ArenaEnter ||
                   action == PveAction.ArenaRefresh ||
                   action == PveAction.ArenaChallenge;
        }

        private static bool IsPrimaryAction(PveAction action)
        {
            return action == PveAction.Challenge ||
                   action == PveAction.Claim ||
                   action == PveAction.SweepAll ||
                   action == PveAction.ArenaEnter ||
                   action == PveAction.ArenaChallenge;
        }

        private static string GetModeFallbackName(PveMode mode)
        {
            switch (mode)
            {
                case PveMode.Daily: return "日常副本";
                case PveMode.Elite: return "精英征讨";
                case PveMode.Tower: return "过关斩将";
                case PveMode.Afk: return "挂机巡营";
                case PveMode.Drill: return "沙场演武";
                case PveMode.DemonHunt: return "魔将讨伐";
                case PveMode.BaguaMaze: return "八卦奇门";
                default: return "征战";
            }
        }

        private static string GetActionFallbackName(PveAction action)
        {
            switch (action)
            {
                case PveAction.Challenge: return "出征挑战";
                case PveAction.Sweep: return "扫荡";
                case PveAction.Buy: return "购买次数";
                case PveAction.SweepAll: return "一键扫荡";
                case PveAction.Reset: return "重置进度";
                case PveAction.Claim: return "领取收益";
                case PveAction.Quick: return "快速巡营";
                case PveAction.ArenaEnter: return "进入排位";
                case PveAction.ArenaRefresh: return "刷新对手";
                case PveAction.ArenaChallenge: return "排位挑战";
                default: return "执行";
            }
        }

        private static Label CreateLabel(string text, string className)
        {
            var label = new Label(text ?? string.Empty);
            label.AddToClassList(className);
            label.style.whiteSpace = WhiteSpace.Normal;
            return label;
        }

        private static float GetVerticalScroll(ScrollView scrollView)
        {
            return scrollView != null && scrollView.verticalScroller != null
                ? scrollView.verticalScroller.value
                : 0f;
        }

        private void RestoreVerticalScroll(ScrollView scrollView, float value)
        {
            if (scrollView == null || scrollView.verticalScroller == null)
            {
                return;
            }

            scrollView.verticalScroller.value = value;
            scrollView.schedule.Execute(() =>
            {
                if (!_disposed && scrollView.verticalScroller != null)
                {
                    scrollView.verticalScroller.value = value;
                }
            });
        }
    }
}
