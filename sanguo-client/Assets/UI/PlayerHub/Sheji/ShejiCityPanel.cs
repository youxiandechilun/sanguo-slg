using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Sheji
{
    public sealed class ShejiCityRow
    {
        public int Id { get; set; }
        public long Version { get; set; }
        public string Name { get; set; }
        public string TierName { get; set; }
        public string OwnerName { get; set; }
        public long DefensePower { get; set; }
        public bool IsOwned { get; set; }
    }

    public sealed class ShejiRankRow
    {
        public int Rank { get; set; }
        public string RoleName { get; set; }
        public long Score { get; set; }
        public bool IsMine { get; set; }
    }

    public sealed class ShejiCityViewState
    {
        public IReadOnlyList<ShejiCityRow> Cities { get; set; }
        public ShejiCityRow SelectedCity { get; set; }
        public ShejiCityRow OwnedCity { get; set; }
        public long OrderQuantity { get; set; }
        public long OrderCap { get; set; }
        public string OrderRecoveryText { get; set; }
        public string ShieldText { get; set; }
        public string FatigueText { get; set; }
        public string ProductionText { get; set; }
        public string RareCycleText { get; set; }
        public bool CanChallenge { get; set; }
        public bool CanClaim { get; set; }
        public bool CanDefend { get; set; }
        public bool CanLeave { get; set; }
        public string ChallengeLockReason { get; set; }
        public IReadOnlyList<PlayerHubReward> ClaimPreview { get; set; }
        public string RankingWeek { get; set; }
        public bool RankingLoaded { get; set; }
        public IReadOnlyList<ShejiRankRow> Rankings { get; set; }
        public string LatestOutcome { get; set; }
        public IReadOnlyList<PlayerHubReward> LatestRewards { get; set; }
        public bool CanReplay { get; set; }
    }

    public sealed class ShejiCityPanel : IDisposable
    {
        private static readonly Color SandBg = new Color(0.11f, 0.095f, 0.075f, 1f);
        private static readonly Color CardBg = new Color(0.16f, 0.135f, 0.105f, 1f);
        private static readonly Color RowBg = new Color(0.14f, 0.12f, 0.095f, 1f);
        private static readonly Color RowSelBg = new Color(0.28f, 0.22f, 0.13f, 1f);
        private static readonly Color BronzeBorder = new Color(0.55f, 0.43f, 0.25f, 0.85f);
        private static readonly Color GoldBorder = new Color(0.84f, 0.67f, 0.34f, 1f);
        private static readonly Color TextMain = new Color(0.94f, 0.90f, 0.81f, 1f);
        private static readonly Color TextMuted = new Color(0.75f, 0.68f, 0.56f, 1f);
        private static readonly Color TextWarn = new Color(0.95f, 0.62f, 0.42f, 1f);
        private static readonly Color DangerBg = new Color(0.42f, 0.16f, 0.14f, 1f);
        private static readonly Color PrimaryBg = new Color(0.45f, 0.33f, 0.16f, 1f);

        private readonly PlayerHubShell _shell;
        private readonly List<ShejiCityRow> _cities = new List<ShejiCityRow>(100);
        private readonly List<CityRowSlot> _rowSlots = new List<CityRowSlot>(32);

        private readonly VisualElement _root;
        private readonly Label _cityCountLabel;
        private readonly Button _ownedBtn;
        private readonly ListView _cityList;
        private readonly Button _cityTabBtn;
        private readonly Button _rankTabBtn;
        private readonly ScrollView _detailScroll;
        private readonly VisualElement _cityPane;
        private readonly VisualElement _rankPane;

        private readonly Label _orderLabel;
        private readonly Label _statusMetaLabel;
        private readonly Label _cityTitleLabel;
        private readonly Label _cityOwnerLabel;
        private readonly Label _cityDefenseLabel;
        private readonly Label _productionLabel;
        private readonly Label _claimPreviewLabel;
        private readonly Label _lockReasonLabel;

        private readonly Button _challengeBtn;
        private readonly Button _claimBtn;
        private readonly Button _defendBtn;
        private readonly Button _formationBtn;
        private readonly Button _leaveBtn;
        private readonly VisualElement _leaveConfirmBox;
        private readonly Label _leaveConfirmLabel;
        private readonly Button _confirmLeaveBtn;
        private readonly Button _cancelLeaveBtn;

        private readonly Label _latestOutcomeLabel;
        private readonly Label _latestRewardsLabel;
        private readonly Button _replayBtn;

        private readonly Label _rankWeekLabel;
        private readonly Label _rankHintLabel;
        private readonly VisualElement _rankRowsRoot;

        private ShejiCityViewState _state;
        private bool _showingRank;
        private bool _leaveConfirmOpen;
        private int _leaveConfirmCityId;
        private bool _ready;
        private bool _disposed;

        public event Action CloseRequested;
        public event Action RetryRequested;
        public event Action RankRequested;
        public event Action FormationRequested;
        public event Action ReplayRequested;
        public event Action<int> CitySelected;
        public event Action<int, long> ChallengeRequested;
        public event Action<int, long> ClaimRequested;
        public event Action<int, long> DefendRequested;
        public event Action<int, long> LeaveRequested;

        public static ShejiCityPanel TryMount(VisualElement host)
        {
            if (host == null) return null;
            var shell = PlayerHubShell.TryMount(host, "社稷百城");
            return shell == null ? null : new ShejiCityPanel(shell);
        }

        private ShejiCityPanel(PlayerHubShell shell)
        {
            _shell = shell;
            _shell.CloseRequested += OnShellClose;
            _shell.RetryRequested += OnShellRetry;

            _root = new VisualElement { name = "shejiRoot" };
            _root.AddToClassList("player-hub-panel");
            _root.style.flexDirection = FlexDirection.Row;
            _root.style.flexGrow = 1f;
            _root.style.minHeight = 0f;
            _root.style.backgroundColor = SandBg;
            _root.style.paddingLeft = 8f;
            _root.style.paddingRight = 8f;
            _root.style.paddingTop = 8f;
            _root.style.paddingBottom = 8f;

            var leftCol = new VisualElement { name = "shejiLeftColumn" };
            leftCol.AddToClassList("player-hub-column");
            leftCol.style.width = Length.Percent(38f);
            leftCol.style.minWidth = 220f;
            leftCol.style.minHeight = 0f;
            leftCol.style.marginRight = 8f;
            leftCol.style.flexDirection = FlexDirection.Column;

            var leftHeader = MakeCard();
            leftHeader.name = "shejiDirectoryHeader";
            leftHeader.style.flexShrink = 0f;
            leftHeader.style.marginBottom = 6f;
            _cityCountLabel = MakeLabel("百城名录 (0)", TextMuted, 12f);
            _ownedBtn = MakeButton("shejiOwned", "己城：暂未占领", PrimaryBg);
            _ownedBtn.style.marginTop = 4f;
            leftHeader.Add(_cityCountLabel);
            leftHeader.Add(_ownedBtn);
            leftCol.Add(leftHeader);

            _cityList = new ListView
            {
                name = "shejiCityList",
                virtualizationMethod = CollectionVirtualizationMethod.FixedHeight,
                fixedItemHeight = 64f,
                selectionType = SelectionType.None,
                itemsSource = _cities,
                makeItem = CreateCityRowItem,
                bindItem = BindCityRowItem,
                unbindItem = UnbindCityRowItem
            };
            _cityList.AddToClassList("player-hub-list");
            _cityList.style.width = Length.Percent(100f);
            _cityList.style.minWidth = 0f;
            _cityList.style.maxWidth = StyleKeyword.None;
            _cityList.style.marginRight = 0f;
            _cityList.style.flexGrow = 1f;
            _cityList.style.flexShrink = 1f;
            _cityList.style.flexBasis = 0f;
            _cityList.style.minHeight = 0f;
            _cityList.style.backgroundColor = CardBg;
            SetBorder(_cityList, BronzeBorder, 1f, 4f);
            leftCol.Add(_cityList);

            var rightCol = new VisualElement { name = "shejiRightColumn" };
            rightCol.AddToClassList("player-hub-column");
            rightCol.style.flexGrow = 1f;
            rightCol.style.minWidth = 260f;
            rightCol.style.minHeight = 0f;
            rightCol.style.flexDirection = FlexDirection.Column;

            var tabBar = new VisualElement();
            tabBar.AddToClassList("player-hub-tabs");
            tabBar.style.flexDirection = FlexDirection.Row;
            tabBar.style.marginBottom = 6f;
            _cityTabBtn = MakeButton("shejiCityTab", "城池态势", PrimaryBg);
            _cityTabBtn.style.marginRight = 6f;
            _rankTabBtn = MakeButton("shejiRank", "本周榜单", RowBg);
            tabBar.Add(_cityTabBtn);
            tabBar.Add(_rankTabBtn);
            rightCol.Add(tabBar);

            _detailScroll = new ScrollView(ScrollViewMode.Vertical) { name = "shejiDetailScroll" };
            _detailScroll.AddToClassList("player-hub-scroll");
            _detailScroll.style.flexGrow = 1f;
            _detailScroll.style.minHeight = 0f;

            _cityPane = new VisualElement();
            var globalCard = MakeCard();
            globalCard.style.marginBottom = 8f;
            _orderLabel = MakeLabel(string.Empty, TextMain, 13f);
            _statusMetaLabel = MakeLabel(string.Empty, TextMuted, 12f);
            _statusMetaLabel.style.marginTop = 4f;
            globalCard.Add(_orderLabel);
            globalCard.Add(_statusMetaLabel);
            _cityPane.Add(globalCard);

            var cityCard = MakeCard();
            cityCard.style.marginBottom = 8f;
            _cityTitleLabel = MakeLabel("未选择城池", TextMain, 16f, FontStyle.Bold);
            _cityOwnerLabel = MakeLabel(string.Empty, TextMuted, 13f);
            _cityDefenseLabel = MakeLabel(string.Empty, TextMain, 13f);
            _productionLabel = MakeLabel(string.Empty, TextMuted, 12f);
            _claimPreviewLabel = MakeLabel(string.Empty, TextMain, 12f);
            _lockReasonLabel = MakeLabel(string.Empty, TextWarn, 12f);
            _lockReasonLabel.style.marginTop = 4f;
            cityCard.Add(_cityTitleLabel);
            cityCard.Add(_cityOwnerLabel);
            cityCard.Add(_cityDefenseLabel);
            cityCard.Add(_productionLabel);
            cityCard.Add(_claimPreviewLabel);
            cityCard.Add(_lockReasonLabel);

            var actionRow = new VisualElement();
            actionRow.style.flexDirection = FlexDirection.Row;
            actionRow.style.flexWrap = Wrap.Wrap;
            actionRow.style.marginTop = 8f;
            _challengeBtn = MakeButton("shejiChallenge", "攻城挑战", PrimaryBg);
            _claimBtn = MakeButton("shejiClaim", "领取产出", PrimaryBg);
            _defendBtn = MakeButton("shejiDefend", "驻防布阵", RowBg);
            _formationBtn = MakeButton("shejiFormation", "调整编队", RowBg);
            _leaveBtn = MakeButton("shejiLeave", "撤离城池", DangerBg);
            AddActionButton(actionRow, _challengeBtn);
            AddActionButton(actionRow, _claimBtn);
            AddActionButton(actionRow, _defendBtn);
            AddActionButton(actionRow, _formationBtn);
            AddActionButton(actionRow, _leaveBtn);
            cityCard.Add(actionRow);

            _leaveConfirmBox = new VisualElement();
            _leaveConfirmBox.style.marginTop = 8f;
            _leaveConfirmBox.style.paddingLeft = 8f;
            _leaveConfirmBox.style.paddingRight = 8f;
            _leaveConfirmBox.style.paddingTop = 6f;
            _leaveConfirmBox.style.paddingBottom = 6f;
            _leaveConfirmBox.style.backgroundColor = new Color(0.26f, 0.11f, 0.10f, 1f);
            SetBorder(_leaveConfirmBox, TextWarn, 1f, 4f);
            _leaveConfirmLabel = MakeLabel(string.Empty, TextWarn, 12f);
            var confirmBtns = new VisualElement();
            confirmBtns.style.flexDirection = FlexDirection.Row;
            confirmBtns.style.marginTop = 6f;
            _confirmLeaveBtn = MakeButton("shejiConfirmLeave", "确认撤离", DangerBg);
            _confirmLeaveBtn.style.marginRight = 6f;
            _cancelLeaveBtn = MakeButton("shejiCancelLeave", "取消", RowBg);
            confirmBtns.Add(_confirmLeaveBtn);
            confirmBtns.Add(_cancelLeaveBtn);
            _leaveConfirmBox.Add(_leaveConfirmLabel);
            _leaveConfirmBox.Add(confirmBtns);
            cityCard.Add(_leaveConfirmBox);
            _cityPane.Add(cityCard);

            var settleCard = MakeCard();
            settleCard.Add(MakeLabel("最新战报结算", TextMain, 14f, FontStyle.Bold));
            _latestOutcomeLabel = MakeLabel("暂无结算记录", TextMuted, 12f);
            _latestOutcomeLabel.style.marginTop = 4f;
            _latestRewardsLabel = MakeLabel(string.Empty, TextMain, 12f);
            _latestRewardsLabel.style.marginTop = 2f;
            _replayBtn = MakeButton("shejiReplay", "观看战报回放", RowBg);
            _replayBtn.style.marginTop = 6f;
            settleCard.Add(_latestOutcomeLabel);
            settleCard.Add(_latestRewardsLabel);
            settleCard.Add(_replayBtn);
            _cityPane.Add(settleCard);

            _rankPane = new VisualElement();
            var rankCard = MakeCard();
            _rankWeekLabel = MakeLabel("本周榜单", TextMain, 15f, FontStyle.Bold);
            _rankHintLabel = MakeLabel("点击上方“本周榜单”页签刷新当前周排行。", TextMuted, 12f);
            _rankHintLabel.style.marginTop = 4f;
            _rankRowsRoot = new VisualElement();
            _rankRowsRoot.style.marginTop = 8f;
            rankCard.Add(_rankWeekLabel);
            rankCard.Add(_rankHintLabel);
            rankCard.Add(_rankRowsRoot);
            _rankPane.Add(rankCard);

            _detailScroll.Add(_cityPane);
            _detailScroll.Add(_rankPane);
            rightCol.Add(_detailScroll);

            _root.Add(leftCol);
            _root.Add(rightCol);
            _shell.Body.Add(_root);

            _ownedBtn.clicked += OnOwnedClicked;
            _cityTabBtn.clicked += OnCityTabClicked;
            _rankTabBtn.clicked += OnRankTabClicked;
            _challengeBtn.clicked += OnChallengeClicked;
            _claimBtn.clicked += OnClaimClicked;
            _defendBtn.clicked += OnDefendClicked;
            _formationBtn.clicked += OnFormationClicked;
            _leaveBtn.clicked += OnLeaveClicked;
            _confirmLeaveBtn.clicked += OnConfirmLeaveClicked;
            _cancelLeaveBtn.clicked += OnCancelLeaveClicked;
            _replayBtn.clicked += OnReplayClicked;

            ApplyTabState();
            RefreshAll();
        }

        public void Show(ShejiCityViewState state)
        {
            if (_disposed) return;
            _state = state;
            _ready = state != null;
            _leaveConfirmOpen = false;
            _leaveConfirmCityId = 0;
            _shell.Show();
            RefreshAll();
            RefreshInteractiveState();
        }

        public void ShowLoading(string message)
        {
            if (_disposed) return;
            _ready = false;
            _leaveConfirmOpen = false;
            _leaveConfirmCityId = 0;
            _shell.ShowLoading(message);
            RefreshInteractiveState();
        }

        public void ShowError(string message)
        {
            if (_disposed) return;
            _ready = false;
            _leaveConfirmOpen = false;
            _leaveConfirmCityId = 0;
            _shell.ShowError(message);
            RefreshInteractiveState();
        }

        public void SetPending(bool pending, string message = null)
        {
            if (_disposed) return;
            _shell.SetPending(pending, message);
            RefreshInteractiveState();
        }

        public void Hide()
        {
            if (_disposed) return;
            _ready = false;
            _leaveConfirmOpen = false;
            _leaveConfirmCityId = 0;
            _shell.Hide();
            RefreshInteractiveState();
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;

            _shell.CloseRequested -= OnShellClose;
            _shell.RetryRequested -= OnShellRetry;

            _ownedBtn.clicked -= OnOwnedClicked;
            _cityTabBtn.clicked -= OnCityTabClicked;
            _rankTabBtn.clicked -= OnRankTabClicked;
            _challengeBtn.clicked -= OnChallengeClicked;
            _claimBtn.clicked -= OnClaimClicked;
            _defendBtn.clicked -= OnDefendClicked;
            _formationBtn.clicked -= OnFormationClicked;
            _leaveBtn.clicked -= OnLeaveClicked;
            _confirmLeaveBtn.clicked -= OnConfirmLeaveClicked;
            _cancelLeaveBtn.clicked -= OnCancelLeaveClicked;
            _replayBtn.clicked -= OnReplayClicked;

            for (int i = 0; i < _rowSlots.Count; i++) _rowSlots[i].Dispose();
            _rowSlots.Clear();

            _cityList.makeItem = null;
            _cityList.bindItem = null;
            _cityList.unbindItem = null;
            _cityList.itemsSource = null;
            _cities.Clear();

            CloseRequested = null;
            RetryRequested = null;
            RankRequested = null;
            FormationRequested = null;
            ReplayRequested = null;
            CitySelected = null;
            ChallengeRequested = null;
            ClaimRequested = null;
            DefendRequested = null;
            LeaveRequested = null;

            _root.RemoveFromHierarchy();
            _shell.Dispose();
        }

        private VisualElement CreateCityRowItem()
        {
            var slot = new CityRowSlot(OnCityRowClicked);
            _rowSlots.Add(slot);
            return slot.Root;
        }

        private void BindCityRowItem(VisualElement element, int index)
        {
            if (element?.userData is not CityRowSlot slot) return;
            if (index < 0 || index >= _cities.Count)
            {
                slot.Unbind();
                return;
            }
            var row = _cities[index];
            var selectedId = _state?.SelectedCity?.Id;
            slot.Bind(row, selectedId.HasValue && selectedId.Value == row.Id);
        }

        private void UnbindCityRowItem(VisualElement element, int index)
        {
            if (element?.userData is CityRowSlot slot) slot.Unbind();
        }

        private void RefreshAll()
        {
            _cities.Clear();
            if (_state?.Cities != null)
            {
                for (int i = 0; i < _state.Cities.Count; i++)
                {
                    if (_state.Cities[i] != null) _cities.Add(_state.Cities[i]);
                }
            }
            _cityCountLabel.text = $"百城名录 ({FormatN0(_cities.Count)})";
            _cityList.RefreshItems();

            var owned = _state?.OwnedCity;
            _ownedBtn.text = owned != null
                ? $"己城快捷：{Safe(owned.Name, "未命名")} [{Safe(owned.TierName, "-")}]"
                : "己城快捷：当前未占领城池";

            if (_state == null)
            {
                _orderLabel.text = "令符：-- / --";
                _statusMetaLabel.text = "护盾：-- | 疲劳：-- | 稀有周期：--";
            }
            else
            {
                var recovery = string.IsNullOrWhiteSpace(_state.OrderRecoveryText) ? "无恢复信息" : _state.OrderRecoveryText;
                _orderLabel.text = $"社稷令：{FormatN0(_state.OrderQuantity)} / {FormatN0(_state.OrderCap)}  （{recovery}）";
                _statusMetaLabel.text =
                    $"护盾：{Safe(_state.ShieldText, "无")}  |  疲劳：{Safe(_state.FatigueText, "无")}  |  稀有周期：{Safe(_state.RareCycleText, "无")}";
            }

            var sel = _state?.SelectedCity;
            if (sel == null)
            {
                _cityTitleLabel.text = "请在左侧选择城池";
                _cityOwnerLabel.text = "占领者：--";
                _cityDefenseLabel.text = "守军战力：--";
                _productionLabel.text = "产出预览：--";
                _claimPreviewLabel.text = "可领奖励：--";
            }
            else
            {
                var ownedTag = sel.IsOwned ? "  [己方]" : string.Empty;
                _cityTitleLabel.text = $"{Safe(sel.Name, "未命名")} · {Safe(sel.TierName, "-")}{ownedTag}";
                _cityOwnerLabel.text = $"占领者：{Safe(sel.OwnerName, "无主")}";
                _cityDefenseLabel.text = $"守军战力：{FormatN0(sel.DefensePower)}";
                _productionLabel.text = $"产出预览：{Safe(_state.ProductionText, "暂无")}";
                _claimPreviewLabel.text = $"可领奖励：{FormatRewards(_state.ClaimPreview, "暂无可领奖励")}";
            }

            var showLock = _state != null && !_state.CanChallenge && !string.IsNullOrWhiteSpace(_state.ChallengeLockReason);
            _lockReasonLabel.text = showLock ? $"暂不可挑战：{_state.ChallengeLockReason}" : string.Empty;
            _lockReasonLabel.style.display = showLock ? DisplayStyle.Flex : DisplayStyle.None;

            _latestOutcomeLabel.text = Safe(_state?.LatestOutcome, "暂无最新结算");
            _latestRewardsLabel.text = $"结算奖励：{FormatRewards(_state?.LatestRewards, "无")}";
            _replayBtn.style.display = _state != null && _state.CanReplay ? DisplayStyle.Flex : DisplayStyle.None;

            RefreshRanking();
            ApplyTabState();
            RefreshInteractiveState();
        }

        private void RefreshRanking()
        {
            var weekText = Safe(_state?.RankingWeek, "当前周");
            _rankWeekLabel.text = $"本周榜单 · {weekText}";
            _rankRowsRoot.Clear();

            if (_state == null || !_state.RankingLoaded)
            {
                _rankHintLabel.text = "周榜尚未加载，点击“本周榜单”页签向服务器拉取最新排名。";
                _rankHintLabel.style.display = DisplayStyle.Flex;
                return;
            }

            if (_state.Rankings == null || _state.Rankings.Count == 0)
            {
                _rankHintLabel.text = "本周暂无上榜数据。";
                _rankHintLabel.style.display = DisplayStyle.Flex;
                return;
            }

            _rankHintLabel.style.display = DisplayStyle.None;
            for (int i = 0; i < _state.Rankings.Count; i++)
            {
                var row = _state.Rankings[i];
                if (row == null) continue;
                var line = new VisualElement();
                line.AddToClassList("player-hub-row");
                line.style.flexDirection = FlexDirection.Row;
                line.style.justifyContent = Justify.SpaceBetween;
                line.style.paddingLeft = 8f;
                line.style.paddingRight = 8f;
                line.style.paddingTop = 5f;
                line.style.paddingBottom = 5f;
                line.style.marginBottom = 4f;
                line.style.backgroundColor = row.IsMine ? RowSelBg : RowBg;
                SetBorder(line, row.IsMine ? GoldBorder : BronzeBorder, 1f, 3f);

                var mineTag = row.IsMine ? " [我]" : string.Empty;
                var left = MakeLabel($"#{FormatN0(row.Rank)}  {Safe(row.RoleName, "无名")}{mineTag}", TextMain, 12f);
                left.style.flexShrink = 1f;
                var right = MakeLabel(FormatN0(row.Score), GoldBorder, 12f, FontStyle.Bold);
                right.style.marginLeft = 8f;
                line.Add(left);
                line.Add(right);
                _rankRowsRoot.Add(line);
            }
        }

        private void ApplyTabState()
        {
            _cityPane.style.display = _showingRank ? DisplayStyle.None : DisplayStyle.Flex;
            _rankPane.style.display = _showingRank ? DisplayStyle.Flex : DisplayStyle.None;
            _cityTabBtn.style.backgroundColor = _showingRank ? RowBg : PrimaryBg;
            _rankTabBtn.style.backgroundColor = _showingRank ? PrimaryBg : RowBg;
        }

        private void RefreshInteractiveState()
        {
            var canInteract = CanDispatch();
            var sel = _state?.SelectedCity;
            var hasSel = sel != null;

            _ownedBtn.SetEnabled(canInteract && _state?.OwnedCity != null);
            _cityTabBtn.SetEnabled(canInteract);
            _rankTabBtn.SetEnabled(canInteract);
            _challengeBtn.SetEnabled(canInteract && hasSel && _state.CanChallenge);
            _claimBtn.SetEnabled(canInteract && hasSel && _state.CanClaim);
            _defendBtn.SetEnabled(canInteract && hasSel && _state.CanDefend);
            _formationBtn.SetEnabled(canInteract && _state != null);
            _leaveBtn.SetEnabled(canInteract && hasSel && _state.CanLeave);
            _replayBtn.SetEnabled(canInteract && _state != null && _state.CanReplay);

            var validConfirm = _ready && _leaveConfirmOpen && hasSel && _state.CanLeave && sel.Id == _leaveConfirmCityId;
            if (!validConfirm) _leaveConfirmOpen = false;
            _leaveConfirmBox.style.display = validConfirm ? DisplayStyle.Flex : DisplayStyle.None;
            if (validConfirm)
            {
                _leaveConfirmLabel.text = $"确认撤离【{Safe(sel.Name, "当前城池")}】？撤离后将放弃该城归属。";
            }
            _confirmLeaveBtn.SetEnabled(canInteract && validConfirm);
            _cancelLeaveBtn.SetEnabled(canInteract && validConfirm);
        }

        private bool CanDispatch() => !_disposed && _ready && !_shell.IsPending;
        private void OnShellClose() { if (!_disposed) CloseRequested?.Invoke(); }
        private void OnShellRetry() { if (!_disposed) RetryRequested?.Invoke(); }

        private void OnCityRowClicked(int cityId)
        {
            if (!CanDispatch()) return;
            _leaveConfirmOpen = false;
            CitySelected?.Invoke(cityId);
        }

        private void OnOwnedClicked()
        {
            if (!CanDispatch() || _state?.OwnedCity == null) return;
            _leaveConfirmOpen = false;
            CitySelected?.Invoke(_state.OwnedCity.Id);
        }

        private void OnCityTabClicked()
        {
            if (!CanDispatch()) return;
            _showingRank = false;
            ApplyTabState();
        }

        private void OnRankTabClicked()
        {
            if (!CanDispatch()) return;
            _showingRank = true;
            ApplyTabState();
            RankRequested?.Invoke();
        }

        private void OnChallengeClicked()
        {
            if (!CanDispatch() || _state?.SelectedCity == null || !_state.CanChallenge) return;
            ChallengeRequested?.Invoke(_state.SelectedCity.Id, _state.SelectedCity.Version);
        }

        private void OnClaimClicked()
        {
            if (!CanDispatch() || _state?.SelectedCity == null || !_state.CanClaim) return;
            ClaimRequested?.Invoke(_state.SelectedCity.Id, _state.SelectedCity.Version);
        }

        private void OnDefendClicked()
        {
            if (!CanDispatch() || _state?.SelectedCity == null || !_state.CanDefend) return;
            DefendRequested?.Invoke(_state.SelectedCity.Id, _state.SelectedCity.Version);
        }

        private void OnFormationClicked()
        {
            if (!CanDispatch() || _state == null) return;
            FormationRequested?.Invoke();
        }

        private void OnLeaveClicked()
        {
            if (!CanDispatch() || _state?.SelectedCity == null || !_state.CanLeave) return;
            _leaveConfirmOpen = true;
            _leaveConfirmCityId = _state.SelectedCity.Id;
            RefreshInteractiveState();
        }

        private void OnConfirmLeaveClicked()
        {
            if (!CanDispatch() || !_leaveConfirmOpen || _state?.SelectedCity == null || !_state.CanLeave) return;
            var sel = _state.SelectedCity;
            if (sel.Id != _leaveConfirmCityId) return;
            _leaveConfirmOpen = false;
            _leaveConfirmCityId = 0;
            RefreshInteractiveState();
            LeaveRequested?.Invoke(sel.Id, sel.Version);
        }

        private void OnCancelLeaveClicked()
        {
            if (_disposed) return;
            _leaveConfirmOpen = false;
            _leaveConfirmCityId = 0;
            RefreshInteractiveState();
        }

        private void OnReplayClicked()
        {
            if (!CanDispatch() || _state == null || !_state.CanReplay) return;
            ReplayRequested?.Invoke();
        }

        private static VisualElement MakeCard()
        {
            var card = new VisualElement();
            card.AddToClassList("player-hub-card");
            card.style.backgroundColor = CardBg;
            card.style.paddingLeft = 10f;
            card.style.paddingRight = 10f;
            card.style.paddingTop = 8f;
            card.style.paddingBottom = 8f;
            SetBorder(card, BronzeBorder, 1f, 4f);
            return card;
        }

        private static Label MakeLabel(string text, Color color, float size, FontStyle style = FontStyle.Normal)
        {
            var lbl = new Label(text);
            lbl.style.color = color;
            lbl.style.fontSize = size;
            lbl.style.unityFontStyleAndWeight = style;
            lbl.style.whiteSpace = WhiteSpace.Normal;
            return lbl;
        }

        private static Button MakeButton(string name, string text, Color bg)
        {
            var btn = new Button { name = name, text = text };
            btn.AddToClassList("player-hub-button");
            btn.style.backgroundColor = bg;
            btn.style.color = TextMain;
            btn.style.paddingLeft = 10f;
            btn.style.paddingRight = 10f;
            btn.style.paddingTop = 5f;
            btn.style.paddingBottom = 5f;
            btn.style.whiteSpace = WhiteSpace.Normal;
            SetBorder(btn, BronzeBorder, 1f, 3f);
            return btn;
        }

        private static void AddActionButton(VisualElement parent, Button btn)
        {
            btn.style.marginRight = 6f;
            btn.style.marginBottom = 6f;
            parent.Add(btn);
        }

        private static void SetBorder(VisualElement ve, Color color, float width, float radius)
        {
            ve.style.borderTopColor = color;
            ve.style.borderBottomColor = color;
            ve.style.borderLeftColor = color;
            ve.style.borderRightColor = color;
            ve.style.borderTopWidth = width;
            ve.style.borderBottomWidth = width;
            ve.style.borderLeftWidth = width;
            ve.style.borderRightWidth = width;
            ve.style.borderTopLeftRadius = radius;
            ve.style.borderTopRightRadius = radius;
            ve.style.borderBottomLeftRadius = radius;
            ve.style.borderBottomRightRadius = radius;
        }

        private static string FormatN0(long v) => v.ToString("N0", CultureInfo.InvariantCulture);
        private static string Safe(string s, string fallback) => string.IsNullOrWhiteSpace(s) ? fallback : s;

        private static string FormatRewards(IReadOnlyList<PlayerHubReward> rewards, string emptyText)
        {
            if (rewards == null || rewards.Count == 0) return emptyText;
            var sb = new StringBuilder();
            for (int i = 0; i < rewards.Count; i++)
            {
                var r = rewards[i];
                if (sb.Length > 0) sb.Append("  |  ");
                sb.Append(Safe(r.Name, "奖励")).Append(" ×").Append(FormatN0(r.Quantity));
            }
            return sb.Length > 0 ? sb.ToString() : emptyText;
        }

        private sealed class CityRowSlot : IDisposable
        {
            private readonly Action<int> _onSelect;
            private readonly Button _button;
            private readonly Label _title;
            private readonly Label _sub;
            private int _boundCityId;
            private bool _hasBound;

            public VisualElement Root => _button;

            public CityRowSlot(Action<int> onSelect)
            {
                _onSelect = onSelect;
                _button = new Button();
                _button.userData = this;
                _button.AddToClassList("player-hub-row");
                _button.style.height = 58f;
                _button.style.marginLeft = 4f;
                _button.style.marginRight = 4f;
                _button.style.marginTop = 3f;
                _button.style.marginBottom = 3f;
                _button.style.paddingLeft = 8f;
                _button.style.paddingRight = 8f;
                _button.style.paddingTop = 4f;
                _button.style.paddingBottom = 4f;
                _button.style.flexDirection = FlexDirection.Column;
                _button.style.alignItems = Align.Stretch;
                _button.style.justifyContent = Justify.Center;
                _button.style.unityTextAlign = TextAnchor.MiddleLeft;
                _title = MakeLabel(string.Empty, TextMain, 13f, FontStyle.Bold);
                _sub = MakeLabel(string.Empty, TextMuted, 11f);
                _button.Add(_title);
                _button.Add(_sub);
                _button.clicked += OnClick;
            }

            public void Bind(ShejiCityRow row, bool selected)
            {
                _boundCityId = row.Id;
                _hasBound = true;
                _button.name = $"shejiCity_{row.Id}";
                _button.style.backgroundColor = selected ? RowSelBg : RowBg;
                SetBorder(_button, row.IsOwned ? GoldBorder : BronzeBorder, selected ? 2f : 1f, 3f);
                var ownedMark = row.IsOwned ? " [己]" : string.Empty;
                _title.text = $"{Safe(row.Name, "未命名")} · {Safe(row.TierName, "-")}{ownedMark}";
                _sub.text = $"占领：{Safe(row.OwnerName, "无主")}  |  守军：{FormatN0(row.DefensePower)}";
            }

            public void Unbind()
            {
                _hasBound = false;
                _boundCityId = 0;
                _button.name = string.Empty;
                _title.text = string.Empty;
                _sub.text = string.Empty;
            }

            private void OnClick()
            {
                if (_hasBound) _onSelect?.Invoke(_boundCityId);
            }

            public void Dispose()
            {
                Unbind();
                _button.clicked -= OnClick;
                _button.userData = null;
            }
        }
    }
}
