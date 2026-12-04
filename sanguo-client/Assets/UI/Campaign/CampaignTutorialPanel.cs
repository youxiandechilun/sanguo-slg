using System;
using System.Collections.Generic;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.Campaign
{
    public enum CampaignTutorialKind
    {
        GuidedTen,
        Ignite
    }

    public enum CampaignTutorialPhase
    {
        Locked,
        Ready,
        Pending,
        Completed
    }

    public sealed class CampaignTutorialDrawEntry
    {
        public int GeneralId { get; set; }
        public string Name { get; set; }
        public string Detail { get; set; }
        public bool IsNew { get; set; }
    }

    public sealed class CampaignTutorialViewState
    {
        public CampaignTutorialKind Kind { get; set; }
        public CampaignTutorialPhase Phase { get; set; }
        public string ContextKey { get; set; }
        public string Title { get; set; }
        public string Details { get; set; }
        public string CostText { get; set; }
        public string StatusText { get; set; }
        public string ReceiptTitle { get; set; }
        public bool CanDismiss { get; set; }
        public IReadOnlyList<CampaignTutorialDrawEntry> DrawResults { get; set; }
    }

    public sealed class CampaignTutorialPanel : IDisposable
    {
        private const string ModalFrameName = "modalFrame";
        private const string OnboardingActionsName = "onboardingActions";

        private const string RootName = "campaignTutorialRoot";
        private const string PrimaryButtonName = "campaignTutorialPrimary";
        private const string DismissButtonName = "campaignTutorialDismiss";
        private const string ReceiptName = "campaignTutorialReceipt";

        private static readonly Color BronzeBg = new Color(0.14f, 0.11f, 0.08f, 0.94f);
        private static readonly Color BronzeBorder = new Color(0.68f, 0.50f, 0.27f, 0.90f);
        private static readonly Color ReceiptBg = new Color(0.10f, 0.08f, 0.06f, 0.88f);
        private static readonly Color ChipBg = new Color(0.20f, 0.16f, 0.11f, 0.92f);
        private static readonly Color ChipBorder = new Color(0.56f, 0.42f, 0.24f, 0.75f);

        private readonly VisualElement _root;
        private readonly Label _titleLabel;
        private readonly Label _statusLabel;
        private readonly Label _detailsLabel;
        private readonly Label _costLabel;
        private readonly VisualElement _receiptContainer;
        private readonly Label _receiptTitleLabel;
        private readonly VisualElement _receiptList;
        private readonly VisualElement _actionsRow;
        private readonly Button _primaryButton;
        private readonly Button _dismissButton;

        private bool _disposed;
        private bool _hasState;
        private bool _localPending;
        private bool _canDismiss;
        private CampaignTutorialKind _currentKind;
        private CampaignTutorialPhase _authoritativePhase;
        private CampaignTutorialPhase _effectivePhase;
        private string _currentContextKey;
        private string _authoritativeStatusText;
        private string _statusOverride;

        public event Action<CampaignTutorialKind> PrimaryRequested;
        public event Action<CampaignTutorialKind> HintDismissed;

        private CampaignTutorialPanel()
        {
            _root = new VisualElement { name = RootName };
            _root.style.display = DisplayStyle.None;
            _root.style.flexDirection = FlexDirection.Column;
            _root.style.flexShrink = 0f;
            _root.style.marginBottom = 6f;
            _root.style.paddingTop = 6f;
            _root.style.paddingBottom = 6f;
            _root.style.paddingLeft = 10f;
            _root.style.paddingRight = 10f;
            ApplyBronzeSurface(_root, BronzeBg, BronzeBorder, 4f);

            var headerRow = new VisualElement();
            headerRow.style.flexDirection = FlexDirection.Row;
            headerRow.style.justifyContent = Justify.SpaceBetween;
            headerRow.style.alignItems = Align.Center;
            headerRow.style.flexWrap = Wrap.Wrap;

            _titleLabel = CreateCaptionLabel("campaign-title");
            _titleLabel.style.marginRight = 8f;

            _statusLabel = CreateCaptionLabel("campaign-caption");
            _statusLabel.style.unityTextAlign = TextAnchor.MiddleRight;

            headerRow.Add(_titleLabel);
            headerRow.Add(_statusLabel);
            _root.Add(headerRow);

            _detailsLabel = CreateCaptionLabel("campaign-caption");
            _detailsLabel.style.marginTop = 2f;
            _root.Add(_detailsLabel);

            _costLabel = CreateCaptionLabel("campaign-caption");
            _costLabel.style.marginTop = 2f;
            _root.Add(_costLabel);

            _receiptContainer = new VisualElement { name = ReceiptName };
            _receiptContainer.style.display = DisplayStyle.None;
            _receiptContainer.style.flexDirection = FlexDirection.Column;
            _receiptContainer.style.marginTop = 4f;
            _receiptContainer.style.paddingTop = 4f;
            _receiptContainer.style.paddingBottom = 4f;
            _receiptContainer.style.paddingLeft = 6f;
            _receiptContainer.style.paddingRight = 6f;
            ApplyBronzeSurface(_receiptContainer, ReceiptBg, ChipBorder, 3f);

            _receiptTitleLabel = CreateCaptionLabel("campaign-caption");
            _receiptContainer.Add(_receiptTitleLabel);

            _receiptList = new VisualElement();
            _receiptList.style.flexDirection = FlexDirection.Row;
            _receiptList.style.flexWrap = Wrap.Wrap;
            _receiptList.style.marginTop = 2f;
            _receiptContainer.Add(_receiptList);
            _root.Add(_receiptContainer);

            _actionsRow = new VisualElement();
            _actionsRow.AddToClassList("campaign-actions");
            _actionsRow.style.flexDirection = FlexDirection.Row;
            _actionsRow.style.justifyContent = Justify.FlexEnd;
            _actionsRow.style.alignItems = Align.Center;
            _actionsRow.style.marginTop = 4f;

            _dismissButton = new Button { name = DismissButtonName };
            _dismissButton.AddToClassList("campaign-button");
            _dismissButton.clicked += OnDismissClicked;

            _primaryButton = new Button { name = PrimaryButtonName };
            _primaryButton.AddToClassList("campaign-button");
            _primaryButton.AddToClassList("campaign-primary");
            _primaryButton.style.marginLeft = 6f;
            _primaryButton.clicked += OnPrimaryClicked;

            _actionsRow.Add(_dismissButton);
            _actionsRow.Add(_primaryButton);
            _root.Add(_actionsRow);
        }

        public static CampaignTutorialPanel TryMount(VisualElement host)
        {
            if (host == null)
                return null;

            var modalFrame = host.name == ModalFrameName
                ? host
                : host.Q<VisualElement>(ModalFrameName);
            if (modalFrame == null)
                return null;

            var onboardingActions = modalFrame.Q<VisualElement>(OnboardingActionsName);
            var parent = onboardingActions?.parent;
            if (onboardingActions == null || parent == null)
                return null;

            var index = parent.IndexOf(onboardingActions);
            if (index < 0)
                return null;

            var panel = new CampaignTutorialPanel();
            parent.Insert(index, panel._root);
            return panel;
        }

        public void Show(CampaignTutorialViewState state)
        {
            if (_disposed)
                return;

            if (state == null)
            {
                Hide();
                return;
            }

            var preservePending = _hasState
                && _localPending
                && state.Phase == CampaignTutorialPhase.Ready
                && _currentKind == state.Kind
                && string.Equals(_currentContextKey, state.ContextKey, StringComparison.Ordinal);
            var preservedStatusOverride = preservePending ? _statusOverride : null;

            ClearRenderedContent();

            _hasState = true;
            _localPending = preservePending;
            _currentKind = state.Kind;
            _currentContextKey = state.ContextKey;
            _authoritativePhase = state.Phase;
            _effectivePhase = preservePending
                ? CampaignTutorialPhase.Pending
                : state.Phase;
            _authoritativeStatusText = state.StatusText;
            _statusOverride = preservedStatusOverride;
            _canDismiss = state.CanDismiss;

            SetOptionalText(_titleLabel, state.Title);
            SetOptionalText(_detailsLabel, state.Details);
            SetOptionalText(_costLabel, state.CostText);

            RenderReceipt(state.ReceiptTitle, state.DrawResults);
            RefreshInteractiveState();

            _root.style.display = DisplayStyle.Flex;
        }

        public void SetPending(bool pending, string statusText = null)
        {
            if (_disposed || !_hasState)
                return;

            if (_authoritativePhase != CampaignTutorialPhase.Ready
                && _authoritativePhase != CampaignTutorialPhase.Pending)
            {
                _localPending = false;
                _effectivePhase = _authoritativePhase;
                _statusOverride = null;
                RefreshInteractiveState();
                return;
            }

            _localPending = pending;
            if (pending)
            {
                _effectivePhase = CampaignTutorialPhase.Pending;
                _statusOverride = statusText;
            }
            else
            {
                _effectivePhase = _authoritativePhase == CampaignTutorialPhase.Pending
                    ? CampaignTutorialPhase.Ready
                    : _authoritativePhase;
                _statusOverride = statusText;
            }

            RefreshInteractiveState();
        }

        public void Hide()
        {
            if (_disposed)
                return;

            _root.style.display = DisplayStyle.None;
            _hasState = false;
            _localPending = false;
            _canDismiss = false;
            _currentContextKey = null;
            _authoritativeStatusText = null;
            _statusOverride = null;
            ClearRenderedContent();
        }

        public void Dispose()
        {
            if (_disposed)
                return;

            Hide();
            _disposed = true;
            _primaryButton.clicked -= OnPrimaryClicked;
            _dismissButton.clicked -= OnDismissClicked;
            PrimaryRequested = null;
            HintDismissed = null;
            _root.RemoveFromHierarchy();
        }

        private void OnPrimaryClicked()
        {
            if (_disposed || !_hasState || _localPending || _effectivePhase != CampaignTutorialPhase.Ready)
                return;

            var handler = PrimaryRequested;
            if (handler == null)
                return;

            var kind = _currentKind;
            _localPending = true;
            _effectivePhase = CampaignTutorialPhase.Pending;
            RefreshInteractiveState();

            handler.Invoke(kind);
        }

        private void OnDismissClicked()
        {
            if (_disposed || !_hasState || !_canDismiss || _effectivePhase == CampaignTutorialPhase.Pending)
                return;

            var kind = _currentKind;
            Hide();
            HintDismissed?.Invoke(kind);
        }

        private void RefreshInteractiveState()
        {
            var isPending = _effectivePhase == CampaignTutorialPhase.Pending;
            var showPrimary = _effectivePhase == CampaignTutorialPhase.Ready || isPending;

            var statusText = !string.IsNullOrWhiteSpace(_statusOverride)
                ? _statusOverride
                : !string.IsNullOrWhiteSpace(_authoritativeStatusText)
                    ? _authoritativeStatusText
                    : isPending
                        ? "处理中..."
                        : null;
            SetOptionalText(_statusLabel, statusText);

            _primaryButton.text = isPending
                ? "处理中..."
                : _currentKind == CampaignTutorialKind.Ignite
                    ? "本次点火"
                    : "引导十连";
            _primaryButton.style.display = showPrimary ? DisplayStyle.Flex : DisplayStyle.None;
            _primaryButton.SetEnabled(_effectivePhase == CampaignTutorialPhase.Ready && !_localPending);

            _dismissButton.text = _currentKind == CampaignTutorialKind.Ignite ? "跳过提示" : "稍后";
            _dismissButton.style.display = _canDismiss ? DisplayStyle.Flex : DisplayStyle.None;
            _dismissButton.SetEnabled(_canDismiss && !isPending);

            _actionsRow.style.display = (showPrimary || _canDismiss)
                ? DisplayStyle.Flex
                : DisplayStyle.None;
        }

        private void RenderReceipt(string receiptTitle, IReadOnlyList<CampaignTutorialDrawEntry> drawResults)
        {
            _receiptList.Clear();
            SetOptionalText(_receiptTitleLabel, receiptTitle);

            var hasItems = false;
            if (drawResults != null)
            {
                for (var i = 0; i < drawResults.Count; i++)
                {
                    var entry = drawResults[i];
                    if (entry == null)
                        continue;

                    hasItems = true;
                    _receiptList.Add(BuildDrawEntryChip(entry));
                }
            }

            var showReceipt = hasItems || !string.IsNullOrWhiteSpace(receiptTitle);
            _receiptList.style.display = hasItems ? DisplayStyle.Flex : DisplayStyle.None;
            _receiptContainer.style.display = showReceipt ? DisplayStyle.Flex : DisplayStyle.None;
        }

        private static VisualElement BuildDrawEntryChip(CampaignTutorialDrawEntry entry)
        {
            var name = !string.IsNullOrWhiteSpace(entry.Name) ? entry.Name : $"#{entry.GeneralId}";
            var text = entry.IsNew ? $"{name} [新]" : name;
            if (!string.IsNullOrWhiteSpace(entry.Detail))
                text = $"{text} · {entry.Detail}";

            var chip = new Label(text);
            chip.AddToClassList("campaign-caption");
            chip.style.whiteSpace = WhiteSpace.Normal;
            chip.style.marginRight = 4f;
            chip.style.marginBottom = 3f;
            chip.style.paddingTop = 1f;
            chip.style.paddingBottom = 1f;
            chip.style.paddingLeft = 5f;
            chip.style.paddingRight = 5f;
            ApplyBronzeSurface(chip, ChipBg, ChipBorder, 2f);
            return chip;
        }

        private void ClearRenderedContent()
        {
            SetOptionalText(_titleLabel, null);
            SetOptionalText(_statusLabel, null);
            SetOptionalText(_detailsLabel, null);
            SetOptionalText(_costLabel, null);
            SetOptionalText(_receiptTitleLabel, null);
            _receiptList.Clear();
            _receiptList.style.display = DisplayStyle.None;
            _receiptContainer.style.display = DisplayStyle.None;
            _primaryButton.style.display = DisplayStyle.None;
            _primaryButton.SetEnabled(false);
            _dismissButton.style.display = DisplayStyle.None;
            _dismissButton.SetEnabled(false);
            _actionsRow.style.display = DisplayStyle.None;
        }

        private static Label CreateCaptionLabel(string className)
        {
            var label = new Label();
            label.AddToClassList(className);
            label.style.whiteSpace = WhiteSpace.Normal;
            label.style.display = DisplayStyle.None;
            return label;
        }

        private static void SetOptionalText(Label label, string value)
        {
            var hasValue = !string.IsNullOrWhiteSpace(value);
            label.text = hasValue ? value : string.Empty;
            label.style.display = hasValue ? DisplayStyle.Flex : DisplayStyle.None;
        }

        private static void ApplyBronzeSurface(VisualElement element, Color background, Color border, float radius)
        {
            element.style.backgroundColor = background;
            element.style.borderTopColor = border;
            element.style.borderRightColor = border;
            element.style.borderBottomColor = border;
            element.style.borderLeftColor = border;
            element.style.borderTopWidth = 1f;
            element.style.borderRightWidth = 1f;
            element.style.borderBottomWidth = 1f;
            element.style.borderLeftWidth = 1f;
            element.style.borderTopLeftRadius = radius;
            element.style.borderTopRightRadius = radius;
            element.style.borderBottomLeftRadius = radius;
            element.style.borderBottomRightRadius = radius;
        }
    }
}
