using System;
using System.Collections.Generic;
using Sanguo.Domains.Shared;
using Sanguo.Pve;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.SpecialPve
{
    public sealed class BaguaMazePanel : IDisposable
    {
        private readonly PlayerHubShell _shell;
        private ScrollView _leftPane;
        private ScrollView _rightPane;
        private VisualElement _receiptSection;
        private Func<string, string> _assetName;
        private Func<int, string> _generalName;
        private Func<string, string> _relicName;
        private MazeStatus _status;
        private IReadOnlyList<PlayerHubReward> _receiptRewards;
        private string _receiptSummary;
        private bool _receiptCanReplay;
        private int? _selectedGeneralId;
        private string _confirmBuyOfferId;
        private bool _confirmPaidRevive;
        private bool _mounted;
        private bool _isShowingStatus;

        public event Action CloseRequested;
        public event Action RetryRequested;
        public event Action BattleHistoryRequested;
        public event Action ReplayRequested;
        public event Action<int, int> ChallengeRequested;
        public event Action<int, int, int?> ChooseRequested;
        public event Action<int, int> RelicRequested;
        public event Action<bool> ReviveRequested;
        public event Action<string> BuyRequested;
        public event Action SkipRequested;

        private bool CanAct => _mounted && _isShowingStatus && !_shell.IsPending && _status != null;

        private BaguaMazePanel(
            PlayerHubShell shell,
            Func<string, string> assetName,
            Func<int, string> generalName,
            Func<string, string> relicName)
        {
            _shell = shell;
            _assetName = assetName;
            _generalName = generalName;
            _relicName = relicName;
            _shell.CloseRequested += OnShellCloseRequested;
            _shell.RetryRequested += OnShellRetryRequested;

            var split = new VisualElement();
            split.AddToClassList("player-hub-split");
            split.style.flexDirection = FlexDirection.Row;
            split.style.flexGrow = 1f;

            _leftPane = new ScrollView();
            _leftPane.AddToClassList("player-hub-list");
            _leftPane.style.flexGrow = 1f;
            _leftPane.style.minHeight = 0f;

            _rightPane = new ScrollView();
            _rightPane.AddToClassList("player-hub-detail");
            _rightPane.style.flexGrow = 1f;
            _rightPane.style.minHeight = 0f;

            split.Add(_leftPane);
            split.Add(_rightPane);
            _shell.Body.Clear();
            _shell.Body.Add(split);
            _mounted = true;
        }

        public static BaguaMazePanel TryMount(
            VisualElement host,
            Func<string, string> assetName = null,
            Func<int, string> generalName = null,
            Func<string, string> relicName = null)
        {
            var shell = PlayerHubShell.TryMount(host, "八卦奇门");
            if (shell == null)
                return null;

            return new BaguaMazePanel(shell, assetName, generalName, relicName);
        }

        public void Show(MazeStatus status)
        {
            if (!_mounted)
                return;

            if (status == null)
            {
                ShowError("未获取到有效的八卦奇门状态");
                return;
            }

            _status = status;
            _isShowingStatus = true;
            ResetConfirmations();
            SyncSelectedGeneral();
            Render();
            _shell.Show();
        }

        public void ShowReceipt(IReadOnlyList<PlayerHubReward> rewards, string battleSummary, bool canReplay)
        {
            _receiptRewards = rewards;
            _receiptSummary = battleSummary;
            _receiptCanReplay = canReplay;
            if (_mounted && _isShowingStatus && _status != null)
                RenderReceiptSection();
        }

        public void Hide()
        {
            _isShowingStatus = false;
            ResetConfirmations();
            _shell.Hide();
        }

        public void ShowLoading(string message = null)
        {
            _isShowingStatus = false;
            ResetConfirmations();
            _shell.ShowLoading(string.IsNullOrWhiteSpace(message) ? "正在加载八卦奇门..." : message);
        }

        public void ShowError(string message)
        {
            _isShowingStatus = false;
            ResetConfirmations();
            _shell.ShowError(string.IsNullOrWhiteSpace(message) ? "加载八卦奇门失败" : message);
        }

        public void SetPending(bool pending, string message = null)
        {
            _shell.SetPending(pending, message);
            if (_mounted && _isShowingStatus && _status != null)
                Render();
        }

        public void Dispose()
        {
            if (_mounted)
            {
                _shell.CloseRequested -= OnShellCloseRequested;
                _shell.RetryRequested -= OnShellRetryRequested;
                _mounted = false;
            }

            _isShowingStatus = false;
            _status = null;
            _receiptRewards = null;
            _receiptSummary = null;
            _receiptCanReplay = false;
            _selectedGeneralId = null;
            _leftPane = null;
            _rightPane = null;
            _receiptSection = null;
            ResetConfirmations();
            _shell.Dispose();
        }

        private void OnShellCloseRequested() => CloseRequested?.Invoke();
        private void OnShellRetryRequested() => RetryRequested?.Invoke();

        private void ResetConfirmations()
        {
            _confirmBuyOfferId = null;
            _confirmPaidRevive = false;
        }

        private void SyncSelectedGeneral()
        {
            if (!_selectedGeneralId.HasValue || _status?.Health == null)
            {
                _selectedGeneralId = null;
                return;
            }

            foreach (var entry in _status.Health)
            {
                if (entry.Key == _selectedGeneralId.Value)
                    return;
            }

            _selectedGeneralId = null;
        }

        private void Render()
        {
            if (!_mounted || _status == null)
                return;

            _leftPane.Clear();
            _rightPane.Clear();

            var hasPendingRelics = HasPendingRelics();
            var hasChoices = HasAny(_status.Choices);
            var isMerchantSelected = IsMerchantSelected();

            RenderOverview(_leftPane);
            if (hasPendingRelics)
                RenderPendingRelics(_leftPane);

            RenderChoices(_leftPane, hasPendingRelics, isMerchantSelected);
            RenderOwnedRelics(_leftPane);

            if (isMerchantSelected)
                RenderMerchant(_rightPane, hasPendingRelics);

            RenderHealth(_rightPane);
            RenderRevive(_rightPane, hasPendingRelics, hasChoices);
            RenderHistoryBar(_rightPane);

            _receiptSection = new VisualElement();
            _rightPane.Add(_receiptSection);
            RenderReceiptSection();
        }

        private void RenderOverview(VisualElement parent)
        {
            var overview = new VisualElement();
            overview.style.flexDirection = FlexDirection.Row;
            overview.style.alignItems = Align.Center;
            overview.style.flexWrap = Wrap.Wrap;

            var info = new VisualElement();
            info.style.flexGrow = 1f;
            info.style.flexShrink = 1f;
            info.style.minWidth = 140f;
            var weekLabel = FormatWeekStart(_status.Week);
            var heading = string.IsNullOrEmpty(weekLabel)
                ? $"第 {_status.Floor} 层"
                : $"第 {_status.Floor} 层 · {weekLabel}";
            AddLabel(info, heading, "player-hub-heading");
            var resetText = FormatResetsAt(_status.ResetsAt);
            AddLabel(info, $"战力快照：{_status.PowerSnapshot} ｜ 重置时间：{resetText}", "player-hub-caption");
            overview.Add(info);

            var artwork = Resources.Load<Texture2D>("SanguoBaguaDungeonArt");
            if (artwork != null)
            {
                var image = new Image
                {
                    name = "baguaOverviewArt",
                    image = artwork,
                    scaleMode = ScaleMode.ScaleToFit,
                    pickingMode = PickingMode.Ignore
                };
                image.style.width = 220f;
                image.style.height = 124f;
                image.style.flexShrink = 0f;
                image.style.marginLeft = 8f;
                overview.Add(image);
            }

            parent.Add(overview);
        }

        private static string FormatWeekStart(object week)
        {
            if (week == null) return null;
            var raw = week.ToString()?.Trim();
            if (string.IsNullOrEmpty(raw) || raw.Length != 8) return null;
            if (!System.DateTime.TryParseExact(raw, "yyyyMMdd", System.Globalization.CultureInfo.InvariantCulture, System.Globalization.DateTimeStyles.None, out var date))
                return null;
            return $"{date.Month}月{date.Day}日开局";
        }

        private static string FormatResetsAt(object resetsAt)
        {
            if (resetsAt == null) return "—";
            if (resetsAt is System.DateTimeOffset dto)
                return dto == default ? "—" : dto.ToString("MM月dd日 HH:mm zzz", System.Globalization.CultureInfo.InvariantCulture);
            if (resetsAt is System.DateTime dt)
            {
                if (dt == default) return "—";
                if (dt.Kind == System.DateTimeKind.Utc)
                    return new System.DateTimeOffset(dt, System.TimeSpan.Zero).ToString("MM月dd日 HH:mm zzz", System.Globalization.CultureInfo.InvariantCulture);
                if (dt.Kind == System.DateTimeKind.Local)
                    return new System.DateTimeOffset(dt).ToString("MM月dd日 HH:mm zzz", System.Globalization.CultureInfo.InvariantCulture);
                return dt.ToString("MM月dd日 HH:mm", System.Globalization.CultureInfo.InvariantCulture);
            }
            var text = resetsAt.ToString();
            if (string.IsNullOrWhiteSpace(text)) return "—";
            var trimmed = text.Trim();
            if (HasExplicitOffset(trimmed) && System.DateTimeOffset.TryParse(trimmed, System.Globalization.CultureInfo.InvariantCulture, System.Globalization.DateTimeStyles.RoundtripKind, out var parsedDto))
                return parsedDto.ToString("MM月dd日 HH:mm zzz", System.Globalization.CultureInfo.InvariantCulture);
            if (System.DateTime.TryParse(trimmed, System.Globalization.CultureInfo.InvariantCulture, System.Globalization.DateTimeStyles.None, out var parsedDt))
                return parsedDt.ToString("MM月dd日 HH:mm", System.Globalization.CultureInfo.InvariantCulture);
            return trimmed;
        }

        private static bool HasExplicitOffset(string text)
        {
            if (text.EndsWith("Z", System.StringComparison.OrdinalIgnoreCase)
                || text.EndsWith("GMT", System.StringComparison.OrdinalIgnoreCase)
                || text.EndsWith("UTC", System.StringComparison.OrdinalIgnoreCase))
                return true;
            var sep = text.LastIndexOfAny(new[] { 'T', 't', ' ' });
            return sep >= 0 && text.IndexOfAny(new[] { '+', '-' }, sep + 1) >= 0;
        }

        private static string FormatRelicQuality(string quality)
        {
            if (string.IsNullOrWhiteSpace(quality)) return string.Empty;
            switch (quality.Trim().ToLowerInvariant())
            {
                case "rare": return "稀有";
                case "epic": return "史诗";
                case "legend": return "传说";
                default: return quality.Trim();
            }
        }

        private void RenderPendingRelics(VisualElement parent)
        {
            AddLabel(parent, "待选遗物（优先选择）", "player-hub-heading");
            var index = 1;
            if (HasAny(_status.RelicChoices))
            {
                foreach (var relic in _status.RelicChoices)
                {
                    var oneBased = index++;
                    var title = string.IsNullOrWhiteSpace(relic.Name) ? ResolveRelicName(relic.Id) : relic.Name;
                    var quality = FormatRelicQuality($"{relic.Quality}");
                    var label = string.IsNullOrWhiteSpace(quality) ? $"{oneBased}. {title}" : $"{oneBased}. {title}（{quality}）";
                    var row = AddRow(parent);
                    var btn = AddButton(row, $"baguaRelic{oneBased}", label, true, CanAct, () =>
                    {
                        if (!CanAct) return;
                        RelicRequested?.Invoke(_status.Floor, oneBased);
                    });
                    btn.style.flexGrow = 1f;
                    if (!string.IsNullOrWhiteSpace(relic.Effect))
                        AddLabel(parent, relic.Effect, "player-hub-caption");
                }
                return;
            }

            foreach (var relicId in _status.PendingRelics)
            {
                var oneBased = index++;
                var row = AddRow(parent);
                var btn = AddButton(row, $"baguaRelic{oneBased}", $"{oneBased}. {ResolveRelicName(relicId)}", true, CanAct, () =>
                {
                    if (!CanAct) return;
                    RelicRequested?.Invoke(_status.Floor, oneBased);
                });
                btn.style.flexGrow = 1f;
            }
        }

        private void RenderChoices(VisualElement parent, bool hasPendingRelics, bool isMerchantSelected)
        {
            AddLabel(parent, "当前层节点", "player-hub-heading");
            if (!HasAny(_status.Choices))
            {
                if (!hasPendingRelics && !isMerchantSelected)
                    AddLabel(parent, "本轮八卦奇门已通关", "player-hub-empty");
                else
                    AddLabel(parent, "当前无可推进节点", "player-hub-empty");
                return;
            }

            var selectedNode = GetSelectedNode();
            foreach (var choice in _status.Choices)
            {
                var choiceIndex = choice.Index;
                var isChallenge = IsChallengeNode(choice.Id);
                var isMerchant = IsMerchantNode(choice.Id);
                var isFountain = IsFountainNode(choice.Id);
                var isSelected = selectedNode.HasValue && selectedNode.Value == choiceIndex;
                var isLocked = selectedNode.HasValue && !isSelected;
                var canClick = CanAct && !hasPendingRelics && !isLocked && !(isSelected && isMerchant);

                var nodeName = string.IsNullOrWhiteSpace(choice.Name) ? choice.Id : choice.Name;
                var actionTag = isChallenge ? "挑战" : isMerchant ? "游商" : isFountain ? "泉水" : "选择";
                var statusTag = isSelected ? " [已选]" : isLocked ? " [已锁定]" : string.Empty;
                var powerTag = choice.Power.HasValue ? $" · 战力 {choice.Power.Value}" : string.Empty;
                var fountainTag = isFountain && _selectedGeneralId.HasValue
                    ? $" · 目标 {ResolveGeneralName(_selectedGeneralId.Value)}"
                    : string.Empty;

                var row = AddRow(parent);
                var btn = AddButton(
                    row,
                    $"baguaChoice{choiceIndex}",
                    $"{nodeName}（{actionTag}{powerTag}{fountainTag}）{statusTag}",
                    isSelected || isChallenge,
                    canClick,
                    () =>
                    {
                        if (!CanAct || HasPendingRelics()) return;
                        var currentSelected = GetSelectedNode();
                        if (currentSelected.HasValue && currentSelected.Value != choiceIndex) return;
                        if (isChallenge)
                            ChallengeRequested?.Invoke(_status.Floor, choiceIndex);
                        else if (!isSelected || !isMerchant)
                            ChooseRequested?.Invoke(_status.Floor, choiceIndex, isFountain ? _selectedGeneralId : null);
                    });
                btn.style.flexGrow = 1f;
            }
        }

        private void RenderOwnedRelics(VisualElement parent)
        {
            AddLabel(parent, "已拥有遗物", "player-hub-heading");
            if (!HasAny(_status.Relics))
            {
                AddLabel(parent, "暂未获得遗物", "player-hub-empty");
                return;
            }

            foreach (var relicId in _status.Relics)
            {
                var row = AddRow(parent);
                AddLabel(row, ResolveRelicName(relicId), "player-hub-caption");
            }
        }

        private void RenderMerchant(VisualElement parent, bool hasPendingRelics)
        {
            AddLabel(parent, "游商", "player-hub-heading");
            var offer = _status.Offer;
            var hasOffer = offer != null && !string.IsNullOrWhiteSpace(offer.Id);
            if (hasOffer)
            {
                var grants = FormatAssetAmount(offer.Grants);
                var price = FormatAssetAmount(offer.Price);
                AddLabel(parent, $"商品：{(string.IsNullOrWhiteSpace(grants) ? offer.Id : grants)}", "player-hub-caption");
                AddLabel(parent, $"价格：{(string.IsNullOrWhiteSpace(price) ? "—" : price)}", "player-hub-caption");
            }
            else if (!string.IsNullOrWhiteSpace(_status.MerchantOffer))
            {
                AddLabel(parent, $"商品编号：{_status.MerchantOffer}（暂无有效报价）", "player-hub-empty");
            }
            else
            {
                AddLabel(parent, "当前游商暂无可购买商品", "player-hub-empty");
            }

            var canTrade = CanAct && !hasPendingRelics;
            var actions = AddActions(parent);
            if (hasOffer)
            {
                var offerId = offer.Id;
                if (_confirmBuyOfferId == offerId)
                {
                    AddButton(actions, "baguaConfirmBuy", "确认购买", true, canTrade, () =>
                    {
                        if (!CanAct || HasPendingRelics() || _confirmBuyOfferId != offerId || _status.Offer == null || _status.Offer.Id != offerId) return;
                        _confirmBuyOfferId = null;
                        Render();
                        BuyRequested?.Invoke(offerId);
                    });
                    AddButton(actions, "baguaCancelBuy", "取消", false, canTrade, () =>
                    {
                        if (!CanAct || HasPendingRelics()) return;
                        _confirmBuyOfferId = null;
                        Render();
                    });
                }
                else
                {
                    AddButton(actions, "baguaBuy", "购买商品", true, canTrade, () =>
                    {
                        if (!CanAct || HasPendingRelics() || _status.Offer == null || _status.Offer.Id != offerId) return;
                        _confirmBuyOfferId = offerId;
                        Render();
                    });
                }
            }

            AddButton(actions, "baguaSkip", "跳过游商", false, canTrade, () =>
            {
                if (!CanAct || HasPendingRelics()) return;
                ResetConfirmations();
                Render();
                SkipRequested?.Invoke();
            });
        }

        private void RenderHealth(VisualElement parent)
        {
            AddLabel(parent, "继承血量（点击选择泉水目标）", "player-hub-heading");
            if (!HasAny(_status.Health))
            {
                AddLabel(parent, "暂无上阵武将血量数据", "player-hub-empty");
                return;
            }

            foreach (var entry in _status.Health)
            {
                var generalId = entry.Key;
                var hp = entry.Value.Hp;
                var maxHp = entry.Value.MaxHp;
                var isSelected = _selectedGeneralId.HasValue && _selectedGeneralId.Value == generalId;
                var stateTag = hp <= 0 ? "（阵亡）" : string.Empty;
                var selectTag = isSelected ? " [已选]" : string.Empty;

                var row = AddRow(parent);
                var btn = AddButton(
                    row,
                    $"baguaGeneral{generalId}",
                    $"{ResolveGeneralName(generalId)} · 血量 {hp}/{maxHp}{stateTag}{selectTag}",
                    isSelected,
                    CanAct,
                    () =>
                    {
                        if (!CanAct) return;
                        _selectedGeneralId = isSelected ? (int?)null : generalId;
                        Render();
                    });
                btn.style.flexGrow = 1f;
            }
        }

        private void RenderRevive(VisualElement parent, bool hasPendingRelics, bool hasChoices)
        {
            AddLabel(parent, "整军复活", "player-hub-heading");
            var freeRemaining = Math.Max(0, _status.FreeReviveLimit - _status.WeeklyFreeReviveUsed);
            var paidRemaining = Math.Max(0, _status.PaidReviveLimit - _status.WeeklyPaidReviveUsed);
            var hasPositivePaidCost = _status.PaidReviveGold > 0;
            var paidSummary = hasPositivePaidCost
                ? $"余 {paidRemaining}/{_status.PaidReviveLimit}（{_status.PaidReviveGold} 元宝）"
                : "暂不可用";
            AddLabel(parent, $"免费复活：余 {freeRemaining}/{_status.FreeReviveLimit} ｜ 付费复活：{paidSummary}", "player-hub-caption");

            var canRevive = CanAct && !hasPendingRelics && hasChoices;
            var actions = AddActions(parent);
            if (freeRemaining > 0)
            {
                AddButton(actions, "baguaRevive", $"免费复活（余 {freeRemaining} 次）", true, canRevive, () =>
                {
                    if (!CanRevive()) return;
                    ReviveRequested?.Invoke(false);
                });
            }
            else if (paidRemaining > 0 && hasPositivePaidCost)
            {
                if (_confirmPaidRevive)
                {
                    AddLabel(parent, $"确认花费 {_status.PaidReviveGold} 元宝进行复活？", "player-hub-caption");
                    AddButton(actions, "baguaConfirmRevive", $"确认付费复活（{_status.PaidReviveGold} 元宝）", true, canRevive, () =>
                    {
                        if (!CanRevive() || !_confirmPaidRevive || _status.PaidReviveGold <= 0) return;
                        _confirmPaidRevive = false;
                        Render();
                        ReviveRequested?.Invoke(true);
                    });
                    AddButton(actions, "baguaCancelRevive", "取消", false, canRevive, () =>
                    {
                        if (!CanRevive()) return;
                        _confirmPaidRevive = false;
                        Render();
                    });
                }
                else
                {
                    AddButton(actions, "baguaRevive", $"付费复活（{_status.PaidReviveGold} 元宝）", true, canRevive, () =>
                    {
                        if (!CanRevive() || _status.PaidReviveGold <= 0) return;
                        _confirmPaidRevive = true;
                        Render();
                    });
                }
            }
            else
            {
                AddButton(actions, "baguaRevive", paidRemaining > 0 ? "当前不可付费复活" : "本周复活次数已用尽", false, false, null);
            }
        }

        private void RenderHistoryBar(VisualElement parent)
        {
            var actions = AddActions(parent);
            AddButton(actions, "baguaBattleHistory", "战报记录", false, CanAct, () =>
            {
                if (!CanAct) return;
                BattleHistoryRequested?.Invoke();
            });
        }

        private void RenderReceiptSection()
        {
            if (_receiptSection == null)
                return;

            _receiptSection.Clear();
            var hasSummary = !string.IsNullOrWhiteSpace(_receiptSummary);
            var hasRewards = HasAny(_receiptRewards);
            if (!hasSummary && !hasRewards && !_receiptCanReplay)
                return;

            AddLabel(_receiptSection, "最近结算", "player-hub-heading");
            if (hasSummary)
                AddLabel(_receiptSection, _receiptSummary, "player-hub-caption");

            if (hasRewards)
            {
                foreach (var reward in _receiptRewards)
                {
                    var row = AddRow(_receiptSection);
                    AddLabel(row, $"{reward.Name} x{reward.Quantity}", "player-hub-caption");
                }
            }

            if (_receiptCanReplay)
            {
                var actions = AddActions(_receiptSection);
                AddButton(actions, "baguaReplay", "观看回放", false, CanAct, () =>
                {
                    if (!CanAct || !_receiptCanReplay) return;
                    ReplayRequested?.Invoke();
                });
            }
        }

        private bool HasPendingRelics() =>
            _status != null && (HasAny(_status.RelicChoices) || HasAny(_status.PendingRelics));

        private bool CanRevive() =>
            CanAct && !HasPendingRelics() && HasAny(_status.Choices);

        private int? GetSelectedNode()
        {
            var selected = _status?.SelectedNode;
            return selected.HasValue && selected.Value > 0 ? selected : null;
        }

        private bool IsMerchantSelected()
        {
            if (_status == null)
                return false;

            if (_status.Offer != null || !string.IsNullOrWhiteSpace(_status.MerchantOffer))
                return true;

            var selectedNode = GetSelectedNode();
            if (!selectedNode.HasValue || _status.Choices == null)
                return false;

            foreach (var choice in _status.Choices)
            {
                if (choice.Index == selectedNode.Value)
                    return IsMerchantNode(choice.Id);
            }

            return false;
        }

        private string ResolveAssetName(string itemId)
        {
            var resolved = _assetName?.Invoke(itemId);
            return string.IsNullOrWhiteSpace(resolved) ? itemId : resolved;
        }

        private string ResolveGeneralName(int generalId)
        {
            var resolved = _generalName?.Invoke(generalId);
            return string.IsNullOrWhiteSpace(resolved) ? $"武将 #{generalId}" : resolved;
        }

        private string ResolveRelicName(string relicId)
        {
            var resolved = _relicName?.Invoke(relicId);
            return string.IsNullOrWhiteSpace(resolved) ? relicId : resolved;
        }

        private string FormatAssetAmount(AssetAmount amount)
        {
            if ((object)amount == null || string.IsNullOrWhiteSpace(amount.ItemId))
                return string.Empty;
            return $"{ResolveAssetName(amount.ItemId)} x{amount.Quantity}";
        }

        private string FormatAssetAmount(IEnumerable<AssetAmount> amounts)
        {
            if (amounts == null)
                return string.Empty;

            var parts = new List<string>();
            foreach (var amount in amounts)
            {
                var formatted = FormatAssetAmount(amount);
                if (!string.IsNullOrEmpty(formatted))
                    parts.Add(formatted);
            }
            return string.Join("、", parts);
        }

        private static bool IsChallengeNode(string id) =>
            EqualsId(id, "guard") || EqualsId(id, "elite") || EqualsId(id, "boss");

        private static bool IsMerchantNode(string id) =>
            EqualsId(id, "merchant");

        private static bool IsFountainNode(string id) =>
            EqualsId(id, "fountain");

        private static bool EqualsId(string value, string expected) =>
            !string.IsNullOrWhiteSpace(value) && string.Equals(value.Trim(), expected, StringComparison.OrdinalIgnoreCase);

        private static bool HasAny<T>(IEnumerable<T> items)
        {
            if (items == null) return false;
            using var enumerator = items.GetEnumerator();
            return enumerator.MoveNext();
        }

        private static Label AddLabel(VisualElement parent, string text, string className)
        {
            var label = new Label(text);
            label.AddToClassList(className);
            label.style.whiteSpace = WhiteSpace.Normal;
            parent.Add(label);
            return label;
        }

        private static VisualElement AddRow(VisualElement parent)
        {
            var row = new VisualElement();
            row.AddToClassList("player-hub-result-row");
            row.style.flexDirection = FlexDirection.Row;
            parent.Add(row);
            return row;
        }

        private static VisualElement AddActions(VisualElement parent)
        {
            var actions = new VisualElement();
            actions.AddToClassList("player-hub-actions");
            actions.style.flexDirection = FlexDirection.Row;
            actions.style.flexWrap = Wrap.Wrap;
            parent.Add(actions);
            return actions;
        }

        private static Button AddButton(VisualElement parent, string name, string text, bool primary, bool enabled, Action onClick)
        {
            var button = new Button(() => onClick?.Invoke()) { name = name, text = text };
            button.AddToClassList("player-hub-button");
            if (primary)
                button.AddToClassList("player-hub-button--primary");
            button.SetEnabled(enabled);
            parent.Add(button);
            return button;
        }
    }
}
