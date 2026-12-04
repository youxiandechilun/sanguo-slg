using System;
using System.Collections.Generic;
using Sanguo.UI.PlayerHub;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.Growth.Hero
{
    public sealed class HeroGrowthDetailView : IDisposable
    {
        private const string StyleSheetResourcePath = "SanguoHeroGrowthDetail";

        private const string ClassRoot = "hero-growth";
        private const string ClassHeading = "hero-growth-heading";
        private const string ClassStatus = "hero-growth-status";
        private const string ClassSlots = "hero-growth-slots";
        private const string ClassSlot = "hero-growth-slot";
        private const string ClassSlotSelected = "hero-growth-slot--selected";
        private const string ClassIcon = "hero-growth-icon";
        private const string ClassLabel = "hero-growth-label";
        private const string ClassMeta = "hero-growth-meta";
        private const string ClassActionRow = "hero-growth-action-row";
        private const string ClassButton = "hero-growth-button";
        private const string ClassPrimary = "hero-growth-primary";
        private const string ClassPreview = "hero-growth-preview";
        private const string ClassConfirm = "hero-growth-confirm";

        private const string NameSlots = "heroGrowthSlots";
        private const string NameActions = "heroGrowthActions";
        private const string NamePreview = "heroGrowthPreview";

        private enum ViewMode
        {
            Hidden,
            Loading,
            Error,
            Content
        }

        private readonly List<Button> _slotButtons = new List<Button>();
        private readonly List<(Button Button, bool CanInteract)> _actionButtons = new List<(Button, bool)>();

        private VisualElement _host;
        private readonly VisualElement _root;
        private readonly Label _headingLabel;
        private readonly Label _statusLabel;
        private readonly VisualElement _errorContainer;
        private readonly Button _retryButton;
        private readonly ScrollView _slotsScroll;
        private readonly VisualElement _actionsContainer;
        private readonly VisualElement _confirmContainer;
        private readonly VisualElement _previewContainer;

        private HeroGrowthDetailState _currentState;
        private HeroGrowthActionView _pendingConfirmAction;
        private ViewMode _mode = ViewMode.Hidden;
        private bool _hasContentContext;
        private HeroGrowthSection _lastSection;
        private bool _isPending;
        private string _pendingMessage;
        private bool _disposed;

        public event Action<HeroGrowthIntent> ActionRequested;
        public event Action<int, string> SlotSelected;
        public event Action RetryRequested;
        public event Action<string> BlockedActionClicked;

        private HeroGrowthDetailView(VisualElement host)
        {
            _host = host;

            _root = new VisualElement();
            _root.AddToClassList(ClassRoot);
            _root.style.display = DisplayStyle.None;

            StyleSheet styleSheet = Resources.Load<StyleSheet>(StyleSheetResourcePath);
            if (styleSheet != null)
            {
                _root.styleSheets.Add(styleSheet);
            }

            _headingLabel = new Label();
            _headingLabel.AddToClassList(ClassHeading);
            _root.Add(_headingLabel);

            _statusLabel = new Label();
            _statusLabel.AddToClassList(ClassStatus);
            _root.Add(_statusLabel);

            _errorContainer = new VisualElement();
            _errorContainer.style.display = DisplayStyle.None;
            _errorContainer.style.flexShrink = 0f;

            _retryButton = new Button(OnRetryClicked)
            {
                text = "重试"
            };
            _retryButton.AddToClassList(ClassButton);
            _retryButton.AddToClassList(ClassPrimary);
            _errorContainer.Add(_retryButton);
            _root.Add(_errorContainer);

            _slotsScroll = new ScrollView(ScrollViewMode.Vertical)
            {
                name = NameSlots,
                verticalScrollerVisibility = ScrollerVisibility.Hidden,
                horizontalScrollerVisibility = ScrollerVisibility.Hidden,
                touchScrollBehavior = ScrollView.TouchScrollBehavior.Elastic
            };
            _slotsScroll.AddToClassList(ClassSlots);
            _slotsScroll.style.flexGrow = 1f;
            _slotsScroll.style.flexShrink = 1f;
            _slotsScroll.style.minHeight = 0f;
            _root.Add(_slotsScroll);

            _actionsContainer = new VisualElement
            {
                name = NameActions
            };
            _actionsContainer.style.flexShrink = 0f;
            _root.Add(_actionsContainer);

            _confirmContainer = new VisualElement();
            _confirmContainer.AddToClassList(ClassConfirm);
            _confirmContainer.style.display = DisplayStyle.None;
            _confirmContainer.style.flexShrink = 0f;
            _root.Add(_confirmContainer);

            _previewContainer = new VisualElement
            {
                name = NamePreview
            };
            _previewContainer.AddToClassList(ClassPreview);
            _previewContainer.style.display = DisplayStyle.None;
            _previewContainer.style.flexShrink = 0f;
            _root.Add(_previewContainer);

            _host.Add(_root);
        }

        public static HeroGrowthDetailView TryMount(VisualElement host)
        {
            if (host == null)
            {
                return null;
            }

            return new HeroGrowthDetailView(host);
        }

        public void Show(HeroGrowthDetailState state)
        {
            if (_disposed)
            {
                return;
            }

            ClearConfirmation();
            EnsureRootAttachedAndVisible();

            bool preserveScroll = _mode == ViewMode.Content
                && _hasContentContext
                && state != null
                && state.Section == _lastSection;
            Vector2 savedScroll = preserveScroll ? _slotsScroll.scrollOffset : Vector2.zero;

            _mode = ViewMode.Content;
            _currentState = state;
            _errorContainer.style.display = DisplayStyle.None;

            if (state == null)
            {
                _hasContentContext = false;
                _headingLabel.text = "武将养成";
                ClearContentVisuals();
                _slotsScroll.style.display = DisplayStyle.None;
                _actionsContainer.style.display = DisplayStyle.None;
                _previewContainer.style.display = DisplayStyle.None;
                UpdateStatusText();
                return;
            }

            _hasContentContext = true;
            _lastSection = state.Section;

            _headingLabel.text = string.IsNullOrWhiteSpace(state.Title)
                ? GetDefaultSectionTitle(state.Section)
                : state.Title;

            RenderSlots(state);
            RenderActions(state);
            RenderPreview(state.Preview);
            UpdateStatusText();
            UpdateInteractivity();

            _slotsScroll.scrollOffset = preserveScroll
                ? new Vector2(Mathf.Max(0f, savedScroll.x), Mathf.Max(0f, savedScroll.y))
                : Vector2.zero;
        }

        public void ShowLoading(string message = null)
        {
            if (_disposed)
            {
                return;
            }

            ClearConfirmation();
            EnsureRootAttachedAndVisible();

            _mode = ViewMode.Loading;
            _currentState = null;
            _hasContentContext = false;

            if (string.IsNullOrWhiteSpace(_headingLabel.text))
            {
                _headingLabel.text = "武将养成";
            }

            ClearContentVisuals();
            _errorContainer.style.display = DisplayStyle.None;
            _slotsScroll.style.display = DisplayStyle.None;
            _actionsContainer.style.display = DisplayStyle.None;
            _previewContainer.style.display = DisplayStyle.None;

            SetStatusLabel(string.IsNullOrWhiteSpace(message) ? "正在加载养成数据…" : message);
        }

        public void ShowError(string message = null)
        {
            if (_disposed)
            {
                return;
            }

            ClearConfirmation();
            EnsureRootAttachedAndVisible();

            _mode = ViewMode.Error;
            _currentState = null;
            _hasContentContext = false;

            if (string.IsNullOrWhiteSpace(_headingLabel.text))
            {
                _headingLabel.text = "武将养成";
            }

            ClearContentVisuals();
            _slotsScroll.style.display = DisplayStyle.None;
            _actionsContainer.style.display = DisplayStyle.None;
            _previewContainer.style.display = DisplayStyle.None;
            _errorContainer.style.display = DisplayStyle.Flex;

            SetStatusLabel(string.IsNullOrWhiteSpace(message) ? "养成数据加载失败，请重试。" : message);
            UpdateInteractivity();
        }

        public void SetPending(bool isPending, string message = null)
        {
            if (_disposed)
            {
                return;
            }

            string normalizedMessage = isPending ? message : null;
            bool changed = _isPending != isPending
                || !string.Equals(_pendingMessage, normalizedMessage, StringComparison.Ordinal);

            _isPending = isPending;
            _pendingMessage = normalizedMessage;

            if (changed || isPending)
            {
                ClearConfirmation();
            }

            if (_mode == ViewMode.Content)
            {
                UpdateStatusText();
            }

            UpdateInteractivity();
        }

        public void Hide()
        {
            if (_disposed)
            {
                return;
            }

            ClearConfirmation();
            _mode = ViewMode.Hidden;
            _root.style.display = DisplayStyle.None;
        }

        public void Dispose()
        {
            if (_disposed)
            {
                return;
            }

            _disposed = true;
            ClearConfirmation();
            ClearContentVisuals();

            _retryButton.clicked -= OnRetryClicked;
            ActionRequested = null;
            SlotSelected = null;
            RetryRequested = null;
            BlockedActionClicked = null;

            _currentState = null;
            _mode = ViewMode.Hidden;
            _root.RemoveFromHierarchy();
            _host = null;
        }

        private void EnsureRootAttachedAndVisible()
        {
            if (_host != null && _root.parent != _host)
            {
                _host.Add(_root);
            }

            _root.style.display = DisplayStyle.Flex;
        }

        private void ClearContentVisuals()
        {
            _slotButtons.Clear();
            _actionButtons.Clear();
            _slotsScroll.Clear();
            _actionsContainer.Clear();
            _previewContainer.Clear();
        }

        private void RenderSlots(HeroGrowthDetailState state)
        {
            _slotButtons.Clear();
            _slotsScroll.Clear();

            IReadOnlyList<HeroGrowthSlotView> slots = state.Slots;
            if (slots == null || slots.Count == 0)
            {
                _slotsScroll.style.display = DisplayStyle.Flex;
                Label emptyLabel = new Label("暂无可选择的养成槽位。");
                emptyLabel.AddToClassList(ClassMeta);
                _slotsScroll.Add(emptyLabel);
                return;
            }

            _slotsScroll.style.display = DisplayStyle.Flex;

            for (int i = 0; i < slots.Count; i++)
            {
                HeroGrowthSlotView slot = slots[i];
                if (slot == null)
                {
                    continue;
                }

                int capturedSlot = slot.Slot;
                string capturedKey = slot.Key;

                Button slotButton = new Button(() => OnSlotClicked(capturedSlot, capturedKey));
                slotButton.AddToClassList(ClassSlot);

                if (IsSlotSelected(state, slot))
                {
                    slotButton.AddToClassList(ClassSlotSelected);
                }

                if (slot.Icon != null)
                {
                    VisualElement iconElement = new VisualElement();
                    iconElement.AddToClassList(ClassIcon);
                    iconElement.style.backgroundImage = new StyleBackground(slot.Icon);
                    slotButton.Add(iconElement);
                }

                VisualElement textGroup = new VisualElement();

                string displayName = !string.IsNullOrWhiteSpace(slot.Name)
                    ? slot.Name
                    : (!string.IsNullOrWhiteSpace(slot.Key) ? slot.Key : $"槽位 {slot.Slot}");
                Label nameLabel = new Label(displayName);
                nameLabel.AddToClassList(ClassLabel);
                textGroup.Add(nameLabel);

                if (!string.IsNullOrWhiteSpace(slot.ProgressText))
                {
                    Label progressLabel = new Label(slot.ProgressText);
                    progressLabel.AddToClassList(ClassMeta);
                    textGroup.Add(progressLabel);
                }

                if (!slot.IsAvailable || !string.IsNullOrWhiteSpace(slot.LockReason))
                {
                    string lockText = !string.IsNullOrWhiteSpace(slot.LockReason)
                        ? slot.LockReason
                        : "未解锁";
                    Label lockLabel = new Label(lockText);
                    lockLabel.AddToClassList(ClassMeta);
                    textGroup.Add(lockLabel);
                }

                slotButton.Add(textGroup);
                _slotButtons.Add(slotButton);
                _slotsScroll.Add(slotButton);
            }
        }

        private void RenderActions(HeroGrowthDetailState state)
        {
            _actionButtons.Clear();
            _actionsContainer.Clear();

            IReadOnlyList<HeroGrowthActionView> actions = state.Actions;
            if (actions == null || actions.Count == 0)
            {
                _actionsContainer.style.display = DisplayStyle.None;
                return;
            }

            bool hasVisibleAction = false;

            for (int i = 0; i < actions.Count; i++)
            {
                HeroGrowthActionView actionView = actions[i];
                if (actionView == null)
                {
                    continue;
                }

                hasVisibleAction = true;

                VisualElement row = new VisualElement();
                row.AddToClassList(ClassActionRow);

                bool canExecute = EvaluateActionExecutable(actionView, state.Preview, out string unavailableReason);
                bool isShortage = !canExecute && IsResourceShortage(unavailableReason);

                HeroGrowthActionView capturedAction = actionView;
                Button button = new Button(() => OnActionClicked(capturedAction))
                {
                    name = $"heroGrowthAction{actionView.Intent.Action}",
                    text = GetActionDisplayName(actionView)
                };
                button.AddToClassList(ClassButton);
                if (IsPrimaryAction(actionView.Intent.Action))
                {
                    button.AddToClassList(ClassPrimary);
                }

                bool clickable = canExecute || isShortage;
                button.SetEnabled(clickable && !_isPending);
                _actionButtons.Add((button, clickable));
                row.Add(button);

                if (actionView.Costs != null && actionView.Costs.Count > 0)
                {
                    string costText = FormatRewardList(actionView.Costs);
                    if (!string.IsNullOrEmpty(costText))
                    {
                        Label costLabel = new Label($"消耗：{costText}");
                        costLabel.AddToClassList(ClassMeta);
                        row.Add(costLabel);
                    }
                }

                if (!string.IsNullOrWhiteSpace(unavailableReason))
                {
                    Label reasonLabel = new Label(unavailableReason);
                    reasonLabel.AddToClassList(ClassMeta);
                    row.Add(reasonLabel);
                }

                _actionsContainer.Add(row);
            }

            _actionsContainer.style.display = hasVisibleAction ? DisplayStyle.Flex : DisplayStyle.None;
        }

        private void RenderPreview(HeroGrowthPreviewView preview)
        {
            _previewContainer.Clear();

            if (preview == null)
            {
                _previewContainer.style.display = DisplayStyle.None;
                return;
            }

            _previewContainer.style.display = DisplayStyle.Flex;

            Label titleLabel = new Label(string.IsNullOrWhiteSpace(preview.Title) ? "效果预览" : preview.Title);
            titleLabel.AddToClassList(ClassLabel);
            _previewContainer.Add(titleLabel);

            if (!string.IsNullOrWhiteSpace(preview.Description))
            {
                Label descLabel = new Label(preview.Description);
                descLabel.AddToClassList(ClassMeta);
                _previewContainer.Add(descLabel);
            }

            if (!preview.CanConfirm || !string.IsNullOrWhiteSpace(preview.LockReason))
            {
                string previewStatus;
                if (!string.IsNullOrWhiteSpace(preview.LockReason))
                {
                    previewStatus = !preview.CanConfirm && preview.LockReason.IndexOf("重新预览", StringComparison.Ordinal) < 0
                        ? $"{preview.LockReason}（请重新预览）"
                        : preview.LockReason;
                }
                else
                {
                    previewStatus = "当前预览已过期或不可确认，请重新预览。";
                }

                Label lockLabel = new Label(previewStatus);
                lockLabel.AddToClassList(ClassMeta);
                _previewContainer.Add(lockLabel);
            }

            if (preview.Changes != null && preview.Changes.Count > 0)
            {
                bool addedHeader = false;
                for (int i = 0; i < preview.Changes.Count; i++)
                {
                    HeroGrowthChangeView change = preview.Changes[i];
                    if (change == null)
                    {
                        continue;
                    }

                    if (!addedHeader)
                    {
                        Label sectionLabel = new Label("属性变化");
                        sectionLabel.AddToClassList(ClassLabel);
                        _previewContainer.Add(sectionLabel);
                        addedHeader = true;
                    }

                    string labelText = string.IsNullOrWhiteSpace(change.Label) ? "数值" : change.Label;
                    string beforeText = string.IsNullOrWhiteSpace(change.Before) ? "-" : change.Before;
                    string afterText = string.IsNullOrWhiteSpace(change.After) ? "-" : change.After;

                    Label changeLabel = new Label($"{labelText}：{beforeText} → {afterText}");
                    changeLabel.AddToClassList(ClassMeta);
                    _previewContainer.Add(changeLabel);
                }
            }

            if (preview.Refunds != null && preview.Refunds.Count > 0)
            {
                bool addedHeader = false;
                for (int i = 0; i < preview.Refunds.Count; i++)
                {
                    PlayerHubReward refund = preview.Refunds[i];
                    if (ReferenceEquals(refund, null))
                    {
                        continue;
                    }

                    if (!addedHeader)
                    {
                        Label sectionLabel = new Label("预计返还");
                        sectionLabel.AddToClassList(ClassLabel);
                        _previewContainer.Add(sectionLabel);
                        addedHeader = true;
                    }

                    Label refundLabel = new Label(FormatReward(refund));
                    refundLabel.AddToClassList(ClassMeta);
                    _previewContainer.Add(refundLabel);
                }
            }

            if (preview.DetachedStratagems != null && preview.DetachedStratagems.Count > 0)
            {
                bool addedHeader = false;
                for (int i = 0; i < preview.DetachedStratagems.Count; i++)
                {
                    string stratagem = preview.DetachedStratagems[i];
                    if (string.IsNullOrWhiteSpace(stratagem))
                    {
                        continue;
                    }

                    if (!addedHeader)
                    {
                        Label sectionLabel = new Label("将卸下战法");
                        sectionLabel.AddToClassList(ClassLabel);
                        _previewContainer.Add(sectionLabel);
                        addedHeader = true;
                    }

                    Label stratagemLabel = new Label(stratagem);
                    stratagemLabel.AddToClassList(ClassMeta);
                    _previewContainer.Add(stratagemLabel);
                }
            }
        }

        private void ShowConfirmation(HeroGrowthActionView actionView)
        {
            if (_disposed || actionView == null || _isPending || _mode != ViewMode.Content)
            {
                return;
            }

            _pendingConfirmAction = actionView;
            _confirmContainer.Clear();

            string actionName = GetActionDisplayName(actionView);
            Label titleLabel = new Label($"二次确认：{actionName}");
            titleLabel.AddToClassList(ClassLabel);
            _confirmContainer.Add(titleLabel);

            if (actionView.Costs != null && actionView.Costs.Count > 0)
            {
                string costText = FormatRewardList(actionView.Costs);
                if (!string.IsNullOrEmpty(costText))
                {
                    Label costLabel = new Label($"本次消耗：{costText}");
                    costLabel.AddToClassList(ClassMeta);
                    _confirmContainer.Add(costLabel);
                }
            }

            bool canConfirmNow = EvaluateActionExecutable(actionView, _currentState?.Preview, out string reason);
            if (!canConfirmNow && !string.IsNullOrWhiteSpace(reason))
            {
                Label warningLabel = new Label(reason);
                warningLabel.AddToClassList(ClassMeta);
                _confirmContainer.Add(warningLabel);
            }

            VisualElement buttonRow = new VisualElement();
            buttonRow.AddToClassList(ClassActionRow);

            Button confirmButton = new Button(OnConfirmClicked)
            {
                name = "heroGrowthConfirm",
                text = $"确认{actionName}"
            };
            confirmButton.AddToClassList(ClassButton);
            confirmButton.AddToClassList(ClassPrimary);
            confirmButton.SetEnabled(canConfirmNow && !_isPending);
            buttonRow.Add(confirmButton);

            Button cancelButton = new Button(ClearConfirmation)
            {
                text = "取消"
            };
            cancelButton.AddToClassList(ClassButton);
            cancelButton.SetEnabled(!_isPending);
            buttonRow.Add(cancelButton);

            _confirmContainer.Add(buttonRow);
            _confirmContainer.style.display = DisplayStyle.Flex;
        }

        private void ClearConfirmation()
        {
            _pendingConfirmAction = null;
            _confirmContainer.Clear();
            _confirmContainer.style.display = DisplayStyle.None;
        }

        private void UpdateStatusText()
        {
            if (_isPending)
            {
                SetStatusLabel(string.IsNullOrWhiteSpace(_pendingMessage) ? "正在提交请求，请稍候…" : _pendingMessage);
                return;
            }

            if (_currentState == null)
            {
                SetStatusLabel("暂无养成数据。");
                return;
            }

            if (!string.IsNullOrWhiteSpace(_currentState.StatusText))
            {
                SetStatusLabel(_currentState.StatusText);
                return;
            }

            bool hasSlots = _currentState.Slots != null && _currentState.Slots.Count > 0;
            bool hasActions = _currentState.Actions != null && _currentState.Actions.Count > 0;
            bool hasPreview = _currentState.Preview != null;

            SetStatusLabel(!hasSlots && !hasActions && !hasPreview ? "当前模块暂无养成数据。" : string.Empty);
        }

        private void SetStatusLabel(string text)
        {
            if (string.IsNullOrWhiteSpace(text))
            {
                _statusLabel.text = string.Empty;
                _statusLabel.style.display = DisplayStyle.None;
                return;
            }

            _statusLabel.text = text;
            _statusLabel.style.display = DisplayStyle.Flex;
        }

        private void UpdateInteractivity()
        {
            bool allowInput = !_isPending;

            _retryButton.SetEnabled(allowInput && _mode == ViewMode.Error);

            for (int i = 0; i < _slotButtons.Count; i++)
            {
                _slotButtons[i].SetEnabled(allowInput);
            }

            for (int i = 0; i < _actionButtons.Count; i++)
            {
                (Button button, bool canInteract) = _actionButtons[i];
                button.SetEnabled(allowInput && canInteract);
            }
        }

        private void OnSlotClicked(int slot, string key)
        {
            if (_disposed || _isPending || _mode != ViewMode.Content)
            {
                return;
            }

            ClearConfirmation();
            SlotSelected?.Invoke(slot, key);
        }

        private void OnActionClicked(HeroGrowthActionView actionView)
        {
            if (_disposed || _isPending || _mode != ViewMode.Content || actionView == null)
            {
                return;
            }

            if (!EvaluateActionExecutable(actionView, _currentState?.Preview, out string unavailableReason))
            {
                if (!string.IsNullOrWhiteSpace(unavailableReason))
                {
                    BlockedActionClicked?.Invoke(unavailableReason);
                }
                return;
            }

            if (RequiresActionConfirmation(actionView))
            {
                ShowConfirmation(actionView);
                return;
            }

            ClearConfirmation();
            ActionRequested?.Invoke(actionView.Intent);
        }

        private void OnConfirmClicked()
        {
            if (_disposed || _isPending || _mode != ViewMode.Content || _pendingConfirmAction == null)
            {
                return;
            }

            HeroGrowthActionView actionView = _pendingConfirmAction;
            if (!EvaluateActionExecutable(actionView, _currentState?.Preview, out _))
            {
                ClearConfirmation();
                return;
            }

            HeroGrowthIntent intent = actionView.Intent;
            ClearConfirmation();
            ActionRequested?.Invoke(intent);
        }

        private void OnRetryClicked()
        {
            if (_disposed || _isPending || _mode != ViewMode.Error)
            {
                return;
            }

            RetryRequested?.Invoke();
        }

        private static bool IsResourceShortage(string reason)
        {
            return !string.IsNullOrWhiteSpace(reason)
                && (reason.IndexOf("不足", StringComparison.Ordinal) >= 0
                    || reason.IndexOf("缺少", StringComparison.Ordinal) >= 0);
        }

        private static bool IsSlotSelected(HeroGrowthDetailState state, HeroGrowthSlotView slot)
        {
            bool hasSlot = state.SelectedSlot.HasValue;
            bool hasKey = !string.IsNullOrEmpty(state.SelectedKey);

            if (!hasSlot && !hasKey)
            {
                return false;
            }

            if (hasSlot && hasKey)
            {
                return slot.Slot == state.SelectedSlot.Value
                    && string.Equals(slot.Key, state.SelectedKey, StringComparison.Ordinal);
            }

            if (hasSlot)
            {
                return slot.Slot == state.SelectedSlot.Value;
            }

            return string.Equals(slot.Key, state.SelectedKey, StringComparison.Ordinal);
        }

        private static bool RequiresActionConfirmation(HeroGrowthActionView actionView)
        {
            return actionView.RequiresConfirmation
                || actionView.Intent.Action == HeroGrowthAction.Inherit;
        }

        private static bool RequiresValidPreview(HeroGrowthAction action)
        {
            return action == HeroGrowthAction.Rebirth
                || action == HeroGrowthAction.Accept
                || action == HeroGrowthAction.Inherit;
        }

        private static bool EvaluateActionExecutable(
            HeroGrowthActionView actionView,
            HeroGrowthPreviewView preview,
            out string reason)
        {
            if (RequiresValidPreview(actionView.Intent.Action))
            {
                if (preview == null || !preview.CanConfirm)
                {
                    if (preview != null && !string.IsNullOrWhiteSpace(preview.LockReason))
                    {
                        reason = preview.LockReason.IndexOf("重新预览", StringComparison.Ordinal) >= 0
                            ? preview.LockReason
                            : $"{preview.LockReason}（请重新预览）";
                    }
                    else if (!string.IsNullOrWhiteSpace(actionView.LockReason))
                    {
                        reason = actionView.LockReason.IndexOf("重新预览", StringComparison.Ordinal) >= 0
                            ? actionView.LockReason
                            : $"{actionView.LockReason}（请重新预览）";
                    }
                    else
                    {
                        reason = "当前预览已失效或未就绪，请重新预览。";
                    }

                    return false;
                }
            }

            if (actionView.Intent.Action == HeroGrowthAction.Inherit)
            {
                if (actionView.Intent.TargetGeneralId <= 0)
                {
                    reason = string.IsNullOrWhiteSpace(actionView.LockReason)
                        ? "当前传承目标无效，请先选择目标武将。"
                        : actionView.LockReason;
                    return false;
                }

                if (preview.TargetGeneralId != actionView.Intent.TargetGeneralId
                    || !preview.ExpectedVersion.HasValue
                    || preview.ExpectedVersion.Value != actionView.Intent.ExpectedVersion)
                {
                    if (!string.IsNullOrWhiteSpace(preview.LockReason))
                    {
                        reason = preview.LockReason.IndexOf("重新预览", StringComparison.Ordinal) >= 0
                            ? preview.LockReason
                            : $"{preview.LockReason}（请重新预览）";
                    }
                    else if (!string.IsNullOrWhiteSpace(actionView.LockReason))
                    {
                        reason = actionView.LockReason.IndexOf("重新预览", StringComparison.Ordinal) >= 0
                            ? actionView.LockReason
                            : $"{actionView.LockReason}（请重新预览）";
                    }
                    else
                    {
                        reason = "当前传承预览已过期或与目标不匹配，请重新预览。";
                    }

                    return false;
                }
            }

            if (!actionView.CanExecute)
            {
                reason = string.IsNullOrWhiteSpace(actionView.LockReason)
                    ? "当前不可执行。"
                    : actionView.LockReason;
                return false;
            }

            reason = string.IsNullOrWhiteSpace(actionView.LockReason) ? null : actionView.LockReason;
            return true;
        }

        private static bool IsPrimaryAction(HeroGrowthAction action)
        {
            switch (action)
            {
                case HeroGrowthAction.Upgrade:
                case HeroGrowthAction.Promote:
                case HeroGrowthAction.Wash:
                case HeroGrowthAction.Accept:
                case HeroGrowthAction.PreviewRebirth:
                case HeroGrowthAction.Rebirth:
                case HeroGrowthAction.Synthesize:
                case HeroGrowthAction.Materialize:
                case HeroGrowthAction.Equip:
                case HeroGrowthAction.PreviewInheritance:
                case HeroGrowthAction.Inherit:
                    return true;
                default:
                    return false;
            }
        }

        private static string GetDefaultSectionTitle(HeroGrowthSection section)
        {
            switch (section)
            {
                case HeroGrowthSection.Equipment:
                    return "装备养成";
                case HeroGrowthSection.Jade:
                    return "玉石养成";
                case HeroGrowthSection.Seal:
                    return "兵符养成";
                case HeroGrowthSection.Rebirth:
                    return "武将重生";
                case HeroGrowthSection.Potential:
                    return "潜能养成";
                case HeroGrowthSection.Talent:
                    return "天赋养成";
                case HeroGrowthSection.Stratagem:
                    return "计策养成";
                case HeroGrowthSection.Inheritance:
                    return "武将传承";
                default:
                    return "武将养成";
            }
        }

        private static string GetActionDisplayName(HeroGrowthActionView actionView)
        {
            if (!string.IsNullOrWhiteSpace(actionView.Name))
            {
                return actionView.Name;
            }

            switch (actionView.Intent.Action)
            {
                case HeroGrowthAction.Upgrade:
                    return "强化";
                case HeroGrowthAction.Promote:
                    return "进阶";
                case HeroGrowthAction.Wash:
                    return "洗炼";
                case HeroGrowthAction.Accept:
                    return "应用结果";
                case HeroGrowthAction.Discard:
                    return "放弃结果";
                case HeroGrowthAction.Switch:
                    return "切换";
                case HeroGrowthAction.PreviewRebirth:
                    return "预览重生";
                case HeroGrowthAction.Rebirth:
                    return "重生";
                case HeroGrowthAction.Synthesize:
                    return "合成";
                case HeroGrowthAction.Materialize:
                    return "转化";
                case HeroGrowthAction.Equip:
                    return "装备";
                case HeroGrowthAction.Unequip:
                    return "卸下";
                case HeroGrowthAction.LoadMore:
                    return "加载更多";
                case HeroGrowthAction.PreviewInheritance:
                    return "预览传承";
                case HeroGrowthAction.Inherit:
                    return "传承";
                default:
                    return "执行";
            }
        }

        private static string FormatRewardList(IReadOnlyList<PlayerHubReward> rewards)
        {
            if (rewards == null || rewards.Count == 0)
            {
                return string.Empty;
            }

            List<string> items = new List<string>(rewards.Count);
            for (int i = 0; i < rewards.Count; i++)
            {
                PlayerHubReward reward = rewards[i];
                if (ReferenceEquals(reward, null))
                {
                    continue;
                }

                items.Add(FormatReward(reward));
            }

            return items.Count > 0 ? string.Join("、", items) : string.Empty;
        }

        private static string FormatReward(PlayerHubReward reward)
        {
            string name = string.IsNullOrWhiteSpace(reward.Name) ? "未知资源" : reward.Name;
            return $"{name} × {reward.Quantity}";
        }
    }
}
