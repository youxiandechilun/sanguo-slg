using System;
using System.Collections.Generic;
using System.Globalization;
using Sanguo.UI.PlayerHub;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Legion
{
    public sealed class LegionDailyViewState
    {
        public string DayText { get; set; }
        public long CheckInProgress { get; set; }
        public bool Signed { get; set; }
        public IReadOnlyList<LegionSignOption> SignOptions { get; set; }
        public IReadOnlyList<LegionChestRow> Chests { get; set; }
        public IReadOnlyList<LegionResearchRow> Research { get; set; }
        public long Donated { get; set; }
        public long Remaining { get; set; }
        public long DailyLimit { get; set; }
        public string DonationCostPerPoint { get; set; }
        public LegionBossDailyView Boss { get; set; }
        public string ReceiptText { get; set; }
        public IReadOnlyList<PlayerHubReward> Rewards { get; set; }
        public bool CanReplay { get; set; }
    }

    public sealed class LegionSignOption
    {
        public int Tier { get; set; }
        public string Name { get; set; }
        public string CostText { get; set; }
        public bool CanExecute { get; set; }
    }

    public sealed class LegionChestRow
    {
        public int Index { get; set; }
        public long RequiredProgress { get; set; }
        public bool Claimed { get; set; }
        public bool Claimable { get; set; }
        public IReadOnlyList<PlayerHubReward> Rewards { get; set; }
    }

    public sealed class LegionResearchRow
    {
        public string Key { get; set; }
        public string Name { get; set; }
        public int Level { get; set; }
        public long Points { get; set; }
        public bool CanDonate { get; set; }
    }

    public sealed class LegionBossDailyView
    {
        public string Name { get; set; }
        public bool Open { get; set; }
        public int RemainingAttempts { get; set; }
        public int AttemptsLimit { get; set; }
        public long Damage { get; set; }
        public long RemainingHp { get; set; }
        public long MaxHp { get; set; }
        public bool ParticipationClaimed { get; set; }
        public bool ClearClaimed { get; set; }
        public bool ParticipationClaimable { get; set; }
        public bool ClearClaimable { get; set; }
    }

    public sealed class LegionDailyPanel : IDisposable
    {
        private enum ConfirmKind { None, Sign, Research }

        private readonly PlayerHubShell _shell;
        private readonly Label _dayLabel;
        private readonly Label _signedBadge;
        private readonly Label _progressLabel;
        private readonly VisualElement _confirmBox;
        private readonly Label _confirmLabel;
        private readonly Button _confirmOkButton;
        private readonly Button _confirmCancelButton;
        private readonly ScrollView _leftScroll;
        private readonly ScrollView _rightScroll;
        private readonly VisualElement _signContainer;
        private readonly VisualElement _chestContainer;
        private readonly Label _researchMetaLabel;
        private readonly Label _researchCostLabel;
        private readonly TextField _researchAmountField;
        private readonly Label _researchHintLabel;
        private readonly VisualElement _researchContainer;
        private readonly VisualElement _bossSummary;
        private readonly Label _bossClosedLabel;
        private readonly Button _bossChallengeButton;
        private readonly Button _bossParticipationButton;
        private readonly Button _bossClearButton;
        private readonly VisualElement _receiptContainer;
        private readonly Button _bossReplayButton;

        private readonly List<(Button Button, LegionSignOption Option)> _signBindings = new List<(Button, LegionSignOption)>();
        private readonly List<(Button Button, LegionChestRow Chest)> _chestBindings = new List<(Button, LegionChestRow)>();
        private readonly List<(Button Button, Label Hint, LegionResearchRow Row)> _researchBindings = new List<(Button, Label, LegionResearchRow)>();

        private LegionDailyViewState _state;
        private ConfirmKind _confirmKind;
        private int _confirmSignTier;
        private string _confirmResearchKey;
        private long _confirmResearchAmount;
        private bool _isVisible;
        private bool _isLoading;
        private bool _isError;
        private bool _isPending;
        private bool _disposed;

        public event Action CloseRequested;
        public event Action RetryRequested;
        public event Action<int> CheckInRequested;
        public event Action<int> ChestRequested;
        public event Action<string, long> ResearchRequested;
        public event Action BossRequested;
        public event Action<string> BossClaimRequested;
        public event Action ReplayRequested;

        private bool CanWrite => !_disposed && _isVisible && !_isLoading && !_isError && !_isPending && !_shell.IsPending && _state != null;

        public static LegionDailyPanel TryMount(VisualElement host)
        {
            if (host == null) return null;
            PlayerHubShell shell = PlayerHubShell.TryMount(host, "军团日常");
            return shell == null ? null : new LegionDailyPanel(shell);
        }

        private LegionDailyPanel(PlayerHubShell shell)
        {
            _shell = shell ?? throw new ArgumentNullException(nameof(shell));
            _shell.CloseRequested += OnShellClose;
            _shell.RetryRequested += OnShellRetry;

            VisualElement body = _shell.Body;
            VisualElement header = MakeContainer("player-hub-result-row");
            _dayLabel = MakeLabel("今日军团事务", "player-hub-list-title");
            _signedBadge = MakeLabel("未签到", "player-hub-badge");
            _progressLabel = MakeLabel("签到进度：0", "player-hub-caption");
            header.Add(_dayLabel);
            header.Add(_signedBadge);
            header.Add(_progressLabel);
            body.Add(header);

            _confirmBox = MakeContainer("player-hub-row");
            _confirmLabel = MakeLabel(string.Empty, "player-hub-caption");
            VisualElement confirmActions = MakeContainer("player-hub-actions");
            _confirmOkButton = MakeButton("legionDailyConfirm", "确认", true, OnConfirmOkClicked);
            _confirmCancelButton = MakeButton("legionDailyCancel", "取消", false, OnConfirmCancelClicked);
            confirmActions.Add(_confirmOkButton);
            confirmActions.Add(_confirmCancelButton);
            _confirmBox.Add(_confirmLabel);
            _confirmBox.Add(confirmActions);
            SetVisible(_confirmBox, false);
            body.Add(_confirmBox);

            VisualElement split = MakeContainer("player-hub-split");
            VisualElement leftPane = MakeContainer("player-hub-list");
            _leftScroll = new ScrollView();
            leftPane.Add(_leftScroll);

            _leftScroll.Add(MakeLabel("每日签到", "player-hub-heading"));
            _signContainer = new VisualElement();
            _leftScroll.Add(_signContainer);

            _leftScroll.Add(MakeLabel("签到宝箱", "player-hub-heading"));
            _chestContainer = new VisualElement();
            _leftScroll.Add(_chestContainer);

            _leftScroll.Add(MakeLabel("军团科技捐献", "player-hub-heading"));
            _researchMetaLabel = MakeLabel(string.Empty, "player-hub-caption");
            _researchCostLabel = MakeLabel(string.Empty, "player-hub-caption");
            _researchAmountField = new TextField("捐献点数") { name = "legionResearchAmount", value = "1" };
            _researchAmountField.RegisterValueChangedCallback(OnResearchAmountChanged);
            _researchHintLabel = MakeLabel(string.Empty, "player-hub-caption");
            SetVisible(_researchHintLabel, false);
            _researchContainer = new VisualElement();
            _leftScroll.Add(_researchMetaLabel);
            _leftScroll.Add(_researchCostLabel);
            _leftScroll.Add(_researchAmountField);
            _leftScroll.Add(_researchHintLabel);
            _leftScroll.Add(_researchContainer);

            VisualElement rightPane = MakeContainer("player-hub-detail");
            _rightScroll = new ScrollView();
            rightPane.Add(_rightScroll);

            _rightScroll.Add(MakeLabel("军团首领", "player-hub-heading"));
            _bossSummary = new VisualElement();
            _bossClosedLabel = MakeLabel(string.Empty, "player-hub-caption");
            SetVisible(_bossClosedLabel, false);
            VisualElement bossActions = MakeContainer("player-hub-actions");
            _bossChallengeButton = MakeButton("legionBossChallenge", "挑战首领", true, OnBossChallengeClicked);
            _bossParticipationButton = MakeButton("legionBossParticipation", "领取参与奖", false, OnBossParticipationClicked);
            _bossClearButton = MakeButton("legionBossClear", "领取击杀奖", false, OnBossClearClicked);
            bossActions.Add(_bossChallengeButton);
            bossActions.Add(_bossParticipationButton);
            bossActions.Add(_bossClearButton);
            _rightScroll.Add(_bossSummary);
            _rightScroll.Add(_bossClosedLabel);
            _rightScroll.Add(bossActions);

            _rightScroll.Add(MakeLabel("操作回执与奖励", "player-hub-heading"));
            _receiptContainer = new VisualElement();
            VisualElement receiptActions = MakeContainer("player-hub-actions");
            _bossReplayButton = MakeButton("legionBossReplay", "观看回放", false, OnReplayClicked);
            receiptActions.Add(_bossReplayButton);
            _rightScroll.Add(_receiptContainer);
            _rightScroll.Add(receiptActions);

            split.Add(leftPane);
            split.Add(rightPane);
            body.Add(split);
            RefreshInteractivity();
        }

        public void Show(LegionDailyViewState state)
        {
            if (_disposed) return;
            ClearConfirm();
            if (state == null)
            {
                ShowError("军团日常数据无效。");
                return;
            }

            _state = state;
            _isVisible = true;
            _isLoading = false;
            _isError = false;
            if (string.IsNullOrWhiteSpace(_researchAmountField.value) && state.Remaining > 0)
                _researchAmountField.SetValueWithoutNotify("1");

            Vector2 leftOffset = _leftScroll.scrollOffset;
            Vector2 rightOffset = _rightScroll.scrollOffset;
            RenderHeader(state);
            RenderSignOptions(state);
            RenderChests(state);
            RenderResearch(state);
            RenderBoss(state.Boss);
            RenderReceipt(state);
            _shell.Show();
            RefreshInteractivity();
            _leftScroll.scrollOffset = leftOffset;
            _rightScroll.scrollOffset = rightOffset;
        }

        public void ShowLoading(string message)
        {
            if (_disposed) return;
            ClearConfirm();
            _isLoading = true;
            _isError = false;
            _shell.ShowLoading(message);
            RefreshInteractivity();
        }

        public void ShowError(string message)
        {
            if (_disposed) return;
            ClearConfirm();
            _isLoading = false;
            _isError = true;
            _shell.ShowError(message);
            RefreshInteractivity();
        }

        public void SetPending(bool pending, string message = null)
        {
            if (_disposed) return;
            _isPending = pending;
            if (pending) ClearConfirm();
            _shell.SetPending(pending, message);
            RefreshInteractivity();
        }

        public void Hide()
        {
            if (_disposed) return;
            ClearConfirm();
            _isVisible = false;
            _isLoading = false;
            _isError = false;
            _isPending = false;
            _shell.Hide();
            RefreshInteractivity();
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;
            _shell.CloseRequested -= OnShellClose;
            _shell.RetryRequested -= OnShellRetry;
            _researchAmountField.UnregisterValueChangedCallback(OnResearchAmountChanged);
            _confirmOkButton.clicked -= OnConfirmOkClicked;
            _confirmCancelButton.clicked -= OnConfirmCancelClicked;
            _bossChallengeButton.clicked -= OnBossChallengeClicked;
            _bossParticipationButton.clicked -= OnBossParticipationClicked;
            _bossClearButton.clicked -= OnBossClearClicked;
            _bossReplayButton.clicked -= OnReplayClicked;
            _signBindings.Clear();
            _chestBindings.Clear();
            _researchBindings.Clear();
            _state = null;
            CloseRequested = null;
            RetryRequested = null;
            CheckInRequested = null;
            ChestRequested = null;
            ResearchRequested = null;
            BossRequested = null;
            BossClaimRequested = null;
            ReplayRequested = null;
            _shell.Dispose();
        }

        private void RenderHeader(LegionDailyViewState state)
        {
            _dayLabel.text = string.IsNullOrWhiteSpace(state.DayText) ? "今日军团事务" : state.DayText;
            _signedBadge.text = state.Signed ? "今日已签到" : "今日未签到";
            _progressLabel.text = "签到进度：" + FormatNumber(state.CheckInProgress);
        }

        private void RenderSignOptions(LegionDailyViewState state)
        {
            _signContainer.Clear();
            _signBindings.Clear();
            IReadOnlyList<LegionSignOption> options = state.SignOptions;
            int count = 0;
            if (options != null)
            {
                for (int i = 0; i < options.Count; i++)
                {
                    LegionSignOption option = options[i];
                    if (option == null) continue;
                    count++;
                    VisualElement row = MakeContainer("player-hub-row");
                    VisualElement info = new VisualElement();
                    string title = string.IsNullOrWhiteSpace(option.Name) ? $"第 {option.Tier} 档签到" : option.Name;
                    string cost = string.IsNullOrWhiteSpace(option.CostText) ? "免费" : option.CostText;
                    string status = state.Signed ? "今日已签到" : (option.CanExecute ? "可签到" : "当前不可签到");
                    info.Add(MakeLabel(title, "player-hub-list-title"));
                    info.Add(MakeLabel($"消耗：{cost} · {status}", "player-hub-caption"));

                    string btnText = state.Signed ? "已签到" : (option.CanExecute ? "签到" : "不可签到");
                    bool primary = !state.Signed && option.CanExecute;
                    LegionSignOption captured = option;
                    Button button = MakeButton(
                        "legionSign" + option.Tier.ToString(CultureInfo.InvariantCulture),
                        btnText,
                        primary,
                        () => OnSignClicked(captured));
                    row.Add(info);
                    row.Add(button);
                    _signContainer.Add(row);
                    _signBindings.Add((button, option));
                }
            }

            if (count == 0) _signContainer.Add(MakeLabel("暂无可用签到档位。", "player-hub-empty"));
        }

        private void RenderChests(LegionDailyViewState state)
        {
            _chestContainer.Clear();
            _chestBindings.Clear();
            IReadOnlyList<LegionChestRow> chests = state.Chests;
            int count = 0;
            if (chests != null)
            {
                for (int i = 0; i < chests.Count; i++)
                {
                    LegionChestRow chest = chests[i];
                    if (chest == null) continue;
                    count++;
                    VisualElement row = MakeContainer("player-hub-row");
                    VisualElement info = new VisualElement();
                    string stateText = chest.Claimed ? "已领取" : (chest.Claimable ? "可领取" : "未解锁");
                    info.Add(MakeLabel($"进度宝箱 {chest.Index}（需进度 {FormatNumber(chest.RequiredProgress)}）", "player-hub-list-title"));
                    info.Add(MakeLabel($"{stateText} · {FormatRewards(chest.Rewards)}", "player-hub-caption"));

                    bool primary = !chest.Claimed && chest.Claimable;
                    string btnText = chest.Claimed ? "已领取" : (chest.Claimable ? "领取" : "未解锁");
                    LegionChestRow captured = chest;
                    Button button = MakeButton(
                        "legionChest" + chest.Index.ToString(CultureInfo.InvariantCulture),
                        btnText,
                        primary,
                        () => OnChestClicked(captured));
                    row.Add(info);
                    row.Add(button);
                    _chestContainer.Add(row);
                    _chestBindings.Add((button, chest));
                }
            }

            if (count == 0) _chestContainer.Add(MakeLabel("暂无进度宝箱。", "player-hub-empty"));
        }

        private void RenderResearch(LegionDailyViewState state)
        {
            _researchMetaLabel.text = $"今日已捐：{FormatNumber(state.Donated)} / 上限 {FormatNumber(state.DailyLimit)} · 剩余可捐：{FormatNumber(state.Remaining)}";
            string costText = string.IsNullOrWhiteSpace(state.DonationCostPerPoint) ? "无" : state.DonationCostPerPoint;
            _researchCostLabel.text = "单点消耗：" + costText;

            _researchContainer.Clear();
            _researchBindings.Clear();
            IReadOnlyList<LegionResearchRow> rows = state.Research;
            int count = 0;
            if (rows != null)
            {
                for (int i = 0; i < rows.Count; i++)
                {
                    LegionResearchRow item = rows[i];
                    if (item == null) continue;
                    count++;
                    VisualElement row = MakeContainer("player-hub-row");
                    VisualElement info = new VisualElement();
                    string key = item.Key ?? string.Empty;
                    string name = string.IsNullOrWhiteSpace(item.Name) ? key : item.Name;
                    info.Add(MakeLabel($"{name} Lv.{item.Level}", "player-hub-list-title"));
                    Label hint = MakeLabel($"科技点：{FormatNumber(item.Points)}", "player-hub-caption");
                    info.Add(hint);

                    LegionResearchRow captured = item;
                    Button button = MakeButton(
                        "legionResearch" + key,
                        item.CanDonate ? "捐献" : "不可捐献",
                        item.CanDonate,
                        () => OnResearchClicked(captured));
                    row.Add(info);
                    row.Add(button);
                    _researchContainer.Add(row);
                    _researchBindings.Add((button, hint, item));
                }
            }

            if (count == 0) _researchContainer.Add(MakeLabel("暂无可捐献军团科技。", "player-hub-empty"));
        }

        private void RenderBoss(LegionBossDailyView boss)
        {
            _bossSummary.Clear();
            if (boss == null)
            {
                _bossSummary.Add(MakeLabel("暂无军团首领信息。", "player-hub-empty"));
                _bossClosedLabel.text = string.Empty;
                SetVisible(_bossClosedLabel, false);
                return;
            }

            string bossName = string.IsNullOrWhiteSpace(boss.Name) ? "军团首领" : boss.Name;
            _bossSummary.Add(MakeInfoRow("首领名称", $"{bossName}（{(boss.Open ? "开启中" : "已关闭")}）"));
            _bossSummary.Add(MakeInfoRow("挑战次数", $"剩余 {FormatNumber(boss.RemainingAttempts)} / {FormatNumber(boss.AttemptsLimit)}"));
            _bossSummary.Add(MakeInfoRow("累计伤害", FormatNumber(boss.Damage)));
            _bossSummary.Add(MakeInfoRow("首领血量", $"{FormatNumber(boss.RemainingHp)} / {FormatNumber(boss.MaxHp)}"));
            _bossSummary.Add(MakeInfoRow("奖励状态", $"参与奖：{FormatClaimState(boss.ParticipationClaimed, boss.ParticipationClaimable)} · 击杀奖：{FormatClaimState(boss.ClearClaimed, boss.ClearClaimable)}"));

            bool defeated = boss.MaxHp > 0 && boss.RemainingHp <= 0;
            string closedReason = !boss.Open
                ? "军团首领当前未开放，暂不可挑战。"
                : (defeated ? "今日军团首领已被击破。" : (boss.RemainingAttempts <= 0 ? "今日挑战次数已用尽。" : string.Empty));
            _bossClosedLabel.text = closedReason;
            SetVisible(_bossClosedLabel, closedReason.Length > 0);
        }

        private void RenderReceipt(LegionDailyViewState state)
        {
            _receiptContainer.Clear();
            bool wrote = false;
            if (!string.IsNullOrWhiteSpace(state.ReceiptText))
            {
                _receiptContainer.Add(MakeLabel(state.ReceiptText, "player-hub-caption"));
                wrote = true;
            }

            if (state.Rewards != null)
            {
                for (int i = 0; i < state.Rewards.Count; i++)
                {
                    PlayerHubReward reward = state.Rewards[i];
                    string name = string.IsNullOrWhiteSpace(reward.Name) ? "奖励" : reward.Name;
                    _receiptContainer.Add(MakeInfoRow(name, "× " + FormatNumber(reward.Quantity)));
                    wrote = true;
                }
            }

            if (!wrote && !state.CanReplay)
                _receiptContainer.Add(MakeLabel("暂无最新操作回执。", "player-hub-empty"));
        }

        private void RefreshInteractivity()
        {
            if (_disposed) return;
            bool canWrite = CanWrite;
            bool hasState = _state != null;

            for (int i = 0; i < _signBindings.Count; i++)
            {
                var entry = _signBindings[i];
                entry.Button.SetEnabled(canWrite && !_state.Signed && entry.Option.CanExecute);
            }

            for (int i = 0; i < _chestBindings.Count; i++)
            {
                var entry = _chestBindings[i];
                entry.Button.SetEnabled(canWrite && !entry.Chest.Claimed && entry.Chest.Claimable);
            }

            bool hasRemaining = hasState && _state.Remaining > 0;
            _researchAmountField.SetEnabled(canWrite && hasRemaining);
            bool validAmount = TryParseDonationAmount(out _, out string amountError);
            _researchHintLabel.text = amountError ?? string.Empty;
            SetVisible(_researchHintLabel, hasState && !string.IsNullOrEmpty(amountError));

            for (int i = 0; i < _researchBindings.Count; i++)
            {
                var entry = _researchBindings[i];
                bool keyValid = !string.IsNullOrEmpty(entry.Row.Key);
                bool canDonate = canWrite && hasRemaining && validAmount && entry.Row.CanDonate && keyValid;
                entry.Button.SetEnabled(canDonate);
                string suffix = !hasRemaining ? "今日额度已满" : (!entry.Row.CanDonate ? "未解锁或已满级" : "可捐献");
                entry.Hint.text = $"科技点：{FormatNumber(entry.Row.Points)} · {suffix}";
            }

            LegionBossDailyView boss = _state?.Boss;
            bool bossDefeated = boss != null && boss.MaxHp > 0 && boss.RemainingHp <= 0;
            bool canChallenge = canWrite && boss != null && boss.Open && boss.RemainingAttempts > 0 && !bossDefeated;
            _bossChallengeButton.text = boss == null || !boss.Open ? "首领未开放" : (bossDefeated ? "已击破" : (boss.RemainingAttempts <= 0 ? "次数不足" : "挑战首领"));
            _bossChallengeButton.SetEnabled(canChallenge);

            bool canPart = canWrite && boss != null && !boss.ParticipationClaimed && boss.ParticipationClaimable;
            _bossParticipationButton.text = boss != null && boss.ParticipationClaimed ? "参与奖已领" : (boss != null && boss.ParticipationClaimable ? "领取参与奖" : "参与奖未解锁");
            SetClass(_bossParticipationButton, "player-hub-button--primary", canPart);
            _bossParticipationButton.SetEnabled(canPart);

            bool canClear = canWrite && boss != null && !boss.ClearClaimed && boss.ClearClaimable;
            _bossClearButton.text = boss != null && boss.ClearClaimed ? "击杀奖已领" : (boss != null && boss.ClearClaimable ? "领取击杀奖" : "击杀奖未解锁");
            SetClass(_bossClearButton, "player-hub-button--primary", canClear);
            _bossClearButton.SetEnabled(canClear);

            _bossReplayButton.SetEnabled(canWrite && _state.CanReplay);

            bool showConfirm = canWrite && _confirmKind != ConfirmKind.None;
            SetVisible(_confirmBox, showConfirm);
            _confirmOkButton.SetEnabled(showConfirm);
            _confirmCancelButton.SetEnabled(showConfirm);
        }

        private bool TryParseDonationAmount(out long amount, out string error)
        {
            amount = 0;
            if (_state == null) { error = null; return false; }
            if (_state.Remaining <= 0) { error = "今日捐献额度已用尽。"; return false; }

            string raw = (_researchAmountField.value ?? string.Empty).Trim();
            if (raw.Length == 0) { error = "请输入正整数捐献点数。"; return false; }
            if (!long.TryParse(raw, NumberStyles.None, CultureInfo.InvariantCulture, out long parsed) || parsed <= 0)
            {
                error = "捐献点数须为正整数。";
                return false;
            }
            if (parsed > _state.Remaining)
            {
                error = $"捐献点数不可超过剩余额度（{FormatNumber(_state.Remaining)}）。";
                return false;
            }

            amount = parsed;
            error = null;
            return true;
        }

        private void OnResearchAmountChanged(ChangeEvent<string> evt)
        {
            if (_disposed) return;
            if (_confirmKind == ConfirmKind.Research) ClearConfirm();
            RefreshInteractivity();
        }

        private void OnSignClicked(LegionSignOption option)
        {
            if (!CanWrite || _state.Signed || option == null || !option.CanExecute) return;
            if (NeedsSpendConfirmation(option.CostText))
            {
                string name = string.IsNullOrWhiteSpace(option.Name) ? $"第 {option.Tier} 档签到" : option.Name;
                OpenConfirm(ConfirmKind.Sign, $"确认执行“{name}”？消耗：{option.CostText}", option.Tier, null, 0);
                return;
            }

            ClearConfirm();
            CheckInRequested?.Invoke(option.Tier);
        }

        private void OnChestClicked(LegionChestRow chest)
        {
            if (!CanWrite || chest == null || chest.Claimed || !chest.Claimable) return;
            ClearConfirm();
            ChestRequested?.Invoke(chest.Index);
        }

        private void OnResearchClicked(LegionResearchRow row)
        {
            if (!CanWrite || row == null || !row.CanDonate || string.IsNullOrEmpty(row.Key)) return;
            if (!TryParseDonationAmount(out long amount, out _)) return;

            if (NeedsSpendConfirmation(_state.DonationCostPerPoint))
            {
                string name = string.IsNullOrWhiteSpace(row.Name) ? row.Key : row.Name;
                OpenConfirm(
                    ConfirmKind.Research,
                    $"确认向“{name}”捐献 {FormatNumber(amount)} 点？单点消耗：{_state.DonationCostPerPoint}",
                    0,
                    row.Key,
                    amount);
                return;
            }

            ClearConfirm();
            ResearchRequested?.Invoke(row.Key, amount);
        }

        private void OnBossChallengeClicked()
        {
            LegionBossDailyView boss = _state?.Boss;
            if (!CanWrite || boss == null || !boss.Open || boss.RemainingAttempts <= 0 || (boss.MaxHp > 0 && boss.RemainingHp <= 0)) return;
            ClearConfirm();
            BossRequested?.Invoke();
        }

        private void OnBossParticipationClicked()
        {
            LegionBossDailyView boss = _state?.Boss;
            if (!CanWrite || boss == null || boss.ParticipationClaimed || !boss.ParticipationClaimable) return;
            ClearConfirm();
            BossClaimRequested?.Invoke("participation");
        }

        private void OnBossClearClicked()
        {
            LegionBossDailyView boss = _state?.Boss;
            if (!CanWrite || boss == null || boss.ClearClaimed || !boss.ClearClaimable) return;
            ClearConfirm();
            BossClaimRequested?.Invoke("clear");
        }

        private void OnReplayClicked()
        {
            if (!CanWrite || !_state.CanReplay) return;
            ClearConfirm();
            ReplayRequested?.Invoke();
        }

        private void OpenConfirm(ConfirmKind kind, string prompt, int tier, string key, long amount)
        {
            _confirmKind = kind;
            _confirmSignTier = tier;
            _confirmResearchKey = key;
            _confirmResearchAmount = amount;
            _confirmLabel.text = prompt;
            RefreshInteractivity();
        }

        private void OnConfirmOkClicked()
        {
            if (!CanWrite || _confirmKind == ConfirmKind.None) return;
            ConfirmKind kind = _confirmKind;
            int tier = _confirmSignTier;
            string key = _confirmResearchKey;
            long amount = _confirmResearchAmount;
            ClearConfirm();
            if (kind == ConfirmKind.Sign)
            {
                if (!_state.Signed) CheckInRequested?.Invoke(tier);
            }
            else if (kind == ConfirmKind.Research)
            {
                if (!string.IsNullOrEmpty(key) && amount > 0 && amount <= _state.Remaining)
                    ResearchRequested?.Invoke(key, amount);
            }
        }

        private void OnConfirmCancelClicked()
        {
            if (_disposed) return;
            ClearConfirm();
            RefreshInteractivity();
        }

        private void ClearConfirm()
        {
            _confirmKind = ConfirmKind.None;
            _confirmSignTier = 0;
            _confirmResearchKey = null;
            _confirmResearchAmount = 0;
            _confirmLabel.text = string.Empty;
            SetVisible(_confirmBox, false);
        }

        private void OnShellClose() { if (!_disposed) CloseRequested?.Invoke(); }
        private void OnShellRetry() { if (!_disposed) RetryRequested?.Invoke(); }

        private static bool NeedsSpendConfirmation(string costText)
        {
            if (string.IsNullOrWhiteSpace(costText)) return false;
            string trimmed = costText.Trim();
            return !string.Equals(trimmed, "免费", StringComparison.Ordinal) &&
                   !string.Equals(trimmed, "0", StringComparison.Ordinal);
        }

        private static string FormatClaimState(bool claimed, bool claimable) =>
            claimed ? "已领取" : (claimable ? "可领取" : "未解锁");

        private static string FormatRewards(IReadOnlyList<PlayerHubReward> rewards)
        {
            if (rewards == null || rewards.Count == 0) return "奖励：无";
            List<string> parts = new List<string>(rewards.Count);
            for (int i = 0; i < rewards.Count; i++)
            {
                string name = string.IsNullOrWhiteSpace(rewards[i].Name) ? "奖励" : rewards[i].Name;
                parts.Add($"{name}×{FormatNumber(rewards[i].Quantity)}");
            }
            return "奖励：" + string.Join("、", parts);
        }

        private static string FormatNumber(long value) => value.ToString("N0", CultureInfo.InvariantCulture);

        private static VisualElement MakeContainer(string cls) { var el = new VisualElement(); el.AddToClassList(cls); return el; }
        private static Label MakeLabel(string text, string cls) { var l = new Label(text); l.AddToClassList(cls); return l; }

        private static VisualElement MakeInfoRow(string key, string value)
        {
            VisualElement row = MakeContainer("player-hub-result-row");
            row.Add(new Label(key));
            row.Add(MakeLabel(value, "player-hub-caption"));
            return row;
        }

        private static Button MakeButton(string name, string text, bool primary, Action clicked)
        {
            Button button = new Button(clicked) { name = name, text = text };
            button.AddToClassList("player-hub-button");
            if (primary) button.AddToClassList("player-hub-button--primary");
            return button;
        }

        private static void SetVisible(VisualElement element, bool visible)
        {
            element.style.display = visible ? StyleKeyword.Null : DisplayStyle.None;
            SetClass(element, "player-hub-hidden", !visible);
        }

        private static void SetClass(VisualElement element, string cls, bool active)
        {
            if (active) element.AddToClassList(cls);
            else element.RemoveFromClassList(cls);
        }
    }
}
