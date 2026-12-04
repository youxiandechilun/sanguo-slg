using System;
using System.Collections.Generic;
using System.Globalization;
using Sanguo.Domains.Shared;
using Sanguo.Pve;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.SpecialPve
{
    public sealed class DemonHuntPanel : IDisposable
    {
        private const string PanelTitle = "魔将讨伐";

        private readonly PlayerHubShell shell;
        private readonly List<Button> claimButtons = new List<Button>();
        private readonly List<bool> claimEligible = new List<bool>();

        private Func<string, string> assetNameResolver;
        private VisualElement bossSection;
        private VisualElement statsSection;
        private VisualElement buyConfirmBox;
        private Label buyConfirmLabel;
        private Label buyHintLabel;
        private VisualElement milestoneSection;
        private VisualElement receiptSection;
        private VisualElement receiptContent;
        private VisualElement replayRow;
        private VisualElement rankSection;

        private Button challengeButton;
        private Button buyButton;
        private Button confirmBuyButton;
        private Button cancelBuyButton;
        private Button rankButton;
        private Button battleHistoryButton;
        private Button replayButton;

        private DemonStatus currentStatus;
        private IReadOnlyList<DemonRank> currentRanking;
        private bool currentRankingLoaded;
        private long currentRoleId;

        private IReadOnlyList<PlayerHubReward> receiptRewards;
        private string receiptSummary;
        private bool receiptCanReplay;
        private bool hasReceipt;

        private bool mounted;
        private bool shellEventsBound;
        private bool isVisible;
        private bool isLoading;
        private bool isError;
        private bool isPending;
        private bool confirmingBuy;

        public event Action CloseRequested;
        public event Action RetryRequested;
        public event Action ChallengeRequested;
        public event Action BuyRequested;
        public event Action RankRequested;
        public event Action<int> ClaimRequested;
        public event Action BattleHistoryRequested;
        public event Action ReplayRequested;

        private bool CanInteract => mounted && isVisible && !isLoading && !isError && !isPending && !shell.IsPending;

        private DemonHuntPanel(PlayerHubShell shell, Func<string, string> assetName)
        {
            this.shell = shell ?? throw new ArgumentNullException(nameof(shell));
            assetNameResolver = assetName;
            this.shell.CloseRequested += OnShellCloseRequested;
            this.shell.RetryRequested += OnShellRetryRequested;
            shellEventsBound = true;
            BuildLayout();
            mounted = true;
            RefreshButtonStates();
        }

        public static DemonHuntPanel TryMount(VisualElement host, Func<string, string> assetName = null)
        {
            if (host == null) return null;

            PlayerHubShell mountedShell = PlayerHubShell.TryMount(host, PanelTitle);
            if (mountedShell == null) return null;

            return new DemonHuntPanel(mountedShell, assetName);
        }

        public void Show(
            DemonStatus status,
            IReadOnlyList<DemonRank> ranking,
            bool rankingLoaded = false,
            long currentRoleId = 0)
        {
            if (!mounted) return;

            confirmingBuy = false;
            if (ReferenceEquals(status, null))
            {
                ShowError("未获取到魔将讨伐数据。");
                return;
            }

            currentStatus = status;
            currentRanking = ranking;
            currentRankingLoaded = rankingLoaded;
            this.currentRoleId = currentRoleId;
            isVisible = true;
            isLoading = false;
            isError = false;

            shell.Show();
            RenderBoss();
            RenderStats();
            RenderMilestones();
            RenderReceipt();
            RenderRanking();
            RefreshButtonStates();
        }

        public void ShowReceipt(IReadOnlyList<PlayerHubReward> rewards, string battleSummary, bool canReplay)
        {
            receiptRewards = rewards;
            receiptSummary = battleSummary;
            receiptCanReplay = canReplay;
            hasReceipt = true;
            if (!mounted) return;

            RenderReceipt();
            RefreshButtonStates();
        }

        public void ShowLoading(string message)
        {
            confirmingBuy = false;
            isVisible = false;
            isLoading = true;
            isError = false;
            if (!mounted) return;

            shell.ShowLoading(string.IsNullOrWhiteSpace(message) ? "正在加载魔将讨伐数据..." : message);
            RefreshButtonStates();
        }

        public void ShowError(string message)
        {
            confirmingBuy = false;
            isVisible = false;
            isLoading = false;
            isError = true;
            if (!mounted) return;

            shell.ShowError(string.IsNullOrWhiteSpace(message) ? "魔将讨伐数据加载失败。" : message);
            RefreshButtonStates();
        }

        public void SetPending(bool pending, string message = null)
        {
            isPending = pending;
            if (!mounted) return;

            shell.SetPending(pending, message);
            RefreshButtonStates();
        }

        public void Hide()
        {
            confirmingBuy = false;
            isVisible = false;
            isLoading = false;
            isError = false;
            isPending = false;
            hasReceipt = false;
            receiptRewards = null;
            receiptSummary = null;
            receiptCanReplay = false;
            if (!mounted) return;

            RenderReceipt();
            shell.Hide();
            RefreshButtonStates();
        }

        public void Dispose()
        {
            if (shellEventsBound)
            {
                shell.CloseRequested -= OnShellCloseRequested;
                shell.RetryRequested -= OnShellRetryRequested;
                shellEventsBound = false;
            }

            claimButtons.Clear();
            claimEligible.Clear();
            currentStatus = null;
            currentRanking = null;
            receiptRewards = null;
            receiptSummary = null;
            assetNameResolver = null;
            mounted = false;
            isVisible = false;
            isLoading = false;
            isError = false;
            isPending = false;
            confirmingBuy = false;
            hasReceipt = false;
            shell.Dispose();
        }

        private void BuildLayout()
        {
            shell.Body.Clear();
            claimButtons.Clear();
            claimEligible.Clear();

            VisualElement splitRoot = new VisualElement();
            splitRoot.AddToClassList("player-hub-split");
            splitRoot.style.flexGrow = 1f;

            ScrollView leftScroll = new ScrollView();
            leftScroll.AddToClassList("player-hub-list");
            leftScroll.style.flexGrow = 1f;
            leftScroll.style.minHeight = 0f;

            ScrollView rightScroll = new ScrollView();
            rightScroll.AddToClassList("player-hub-detail");
            rightScroll.style.flexGrow = 1f;
            rightScroll.style.minHeight = 0f;

            leftScroll.Add(CreateHeading("魔将首领"));
            bossSection = new VisualElement();
            leftScroll.Add(bossSection);

            leftScroll.Add(CreateHeading("讨伐进度"));
            statsSection = new VisualElement();
            leftScroll.Add(statsSection);

            VisualElement actionsRow = CreateActionsRow();
            challengeButton = CreateButton("demonChallenge", "挑战魔将", true, OnChallengeClicked);
            buyButton = CreateButton("demonBuy", "购买次数", false, OnBuyClicked);
            rankButton = CreateButton("demonRank", "加载排行", false, OnRankClicked);
            battleHistoryButton = CreateButton("demonBattleHistory", "战报记录", false, OnBattleHistoryClicked);
            actionsRow.Add(challengeButton);
            actionsRow.Add(buyButton);
            actionsRow.Add(rankButton);
            actionsRow.Add(battleHistoryButton);
            leftScroll.Add(actionsRow);

            buyHintLabel = CreateLabel("当前暂无可购买次数。", "player-hub-caption");
            buyHintLabel.style.display = DisplayStyle.None;
            leftScroll.Add(buyHintLabel);

            buyConfirmBox = new VisualElement();
            buyConfirmBox.style.display = DisplayStyle.None;
            buyConfirmLabel = CreateLabel(string.Empty, "player-hub-caption");
            VisualElement confirmActions = CreateActionsRow();
            confirmBuyButton = CreateButton("demonConfirmBuy", "确认购买", true, OnConfirmBuyClicked);
            cancelBuyButton = CreateButton("demonCancelBuy", "取消", false, OnCancelBuyClicked);
            confirmActions.Add(confirmBuyButton);
            confirmActions.Add(cancelBuyButton);
            buyConfirmBox.Add(buyConfirmLabel);
            buyConfirmBox.Add(confirmActions);
            leftScroll.Add(buyConfirmBox);

            receiptSection = new VisualElement();
            receiptSection.style.display = DisplayStyle.None;
            receiptSection.Add(CreateHeading("讨伐回执"));
            receiptContent = new VisualElement();
            receiptSection.Add(receiptContent);
            replayRow = CreateActionsRow();
            replayButton = CreateButton("demonReplay", "观看回放", true, OnReplayClicked);
            replayRow.Add(replayButton);
            replayRow.style.display = DisplayStyle.None;
            receiptSection.Add(replayRow);
            rightScroll.Add(receiptSection);

            rightScroll.Add(CreateHeading("伤害里程碑"));
            milestoneSection = new VisualElement();
            rightScroll.Add(milestoneSection);

            rightScroll.Add(CreateHeading("伤害排行"));
            rankSection = new VisualElement();
            rightScroll.Add(rankSection);

            splitRoot.Add(leftScroll);
            splitRoot.Add(rightScroll);
            shell.Body.Add(splitRoot);
        }

        private void RenderBoss()
        {
            bossSection.Clear();
            var boss = currentStatus.Boss;
            bool hasBoss = !ReferenceEquals(boss, null);
            bossSection.Add(CreateInfoRow("魔将名称", hasBoss ? FormatText(boss.Name, "未知魔将") : "未知魔将"));
            bossSection.Add(CreateInfoRow("兵种类型", hasBoss ? FormatTroop(FormatText(boss.Troop, "未知")) : "未知"));
            bossSection.Add(CreateInfoRow("首领特性", hasBoss ? FormatText(boss.Trait, "无") : "无"));
            bossSection.Add(CreateInfoRow("结算时间", FormatSettlesAt(currentStatus.SettlesAt)));
        }

        private void RenderStats()
        {
            statsSection.Clear();
            statsSection.Add(CreateInfoRow(
                "挑战次数",
                $"剩余 {FormatNumber(currentStatus.AttemptsRemaining)} / 已用 {FormatNumber(currentStatus.AttemptsUsed)} / 已购 {FormatNumber(currentStatus.AttemptsBought)}"));
            statsSection.Add(CreateInfoRow("累计伤害", FormatNumber(currentStatus.TotalDamage)));
            statsSection.Add(CreateInfoRow("单次最高", FormatNumber(currentStatus.BestDamage)));
        }

        private void RenderMilestones()
        {
            milestoneSection.Clear();
            claimButtons.Clear();
            claimEligible.Clear();

            var milestones = currentStatus.Milestones;
            if (ReferenceEquals(milestones, null))
            {
                milestoneSection.Add(CreateLabel("暂无伤害里程碑。", "player-hub-empty"));
                return;
            }

            int count = 0;
            foreach (var milestone in milestones)
            {
                if (ReferenceEquals(milestone, null)) continue;
                count++;

                int tier = milestone.Tier;
                long minDamage = milestone.MinimumDamage;
                bool claimed = currentStatus.IsClaimed(tier);
                bool reached = currentStatus.TotalDamage >= minDamage;
                bool canClaim = !claimed && reached;

                VisualElement row = CreateRowContainer();
                VisualElement info = new VisualElement();
                info.style.flexGrow = 1f;
                info.style.flexShrink = 1f;
                info.Add(new Label($"第 {tier} 档 · 需累计伤害 {FormatNumber(minDamage)}"));
                info.Add(CreateLabel(FormatGrants(milestone.Grants), "player-hub-caption"));

                string buttonText = claimed ? "已领取" : (reached ? "领取奖励" : "未达成");
                Button claimButton = CreateButton(
                    $"demonClaim{tier}",
                    buttonText,
                    canClaim,
                    () => OnClaimClicked(tier, minDamage));
                claimButton.style.flexShrink = 0f;

                row.Add(info);
                row.Add(claimButton);
                milestoneSection.Add(row);
                claimButtons.Add(claimButton);
                claimEligible.Add(canClaim);
            }

            if (count == 0) milestoneSection.Add(CreateLabel("暂无伤害里程碑。", "player-hub-empty"));
        }

        private void RenderReceipt()
        {
            receiptContent.Clear();
            if (!hasReceipt)
            {
                receiptSection.style.display = DisplayStyle.None;
                replayRow.style.display = DisplayStyle.None;
                return;
            }

            bool wroteAny = false;
            if (!string.IsNullOrWhiteSpace(receiptSummary))
            {
                receiptContent.Add(CreateLabel(receiptSummary, "player-hub-caption"));
                wroteAny = true;
            }

            if (receiptRewards != null)
            {
                for (int i = 0; i < receiptRewards.Count; i++)
                {
                    var reward = receiptRewards[i];
                    if (ReferenceEquals(reward, null)) continue;
                    string name = string.IsNullOrWhiteSpace(reward.Name) ? "未知奖励" : reward.Name;
                    receiptContent.Add(CreateInfoRow(name, $"× {FormatNumber(reward.Quantity)}"));
                    wroteAny = true;
                }
            }

            bool hasEvidence = wroteAny || receiptCanReplay;
            receiptSection.style.display = hasEvidence ? DisplayStyle.Flex : DisplayStyle.None;
            replayRow.style.display = receiptCanReplay ? DisplayStyle.Flex : DisplayStyle.None;
        }

        private void RenderRanking()
        {
            rankSection.Clear();
            if (!currentRankingLoaded)
            {
                rankSection.Add(CreateLabel("排行榜尚未加载，点击“加载排行”查看。", "player-hub-empty"));
                return;
            }

            if (currentRanking == null || currentRanking.Count == 0)
            {
                rankSection.Add(CreateLabel("暂无排行记录。", "player-hub-empty"));
                return;
            }

            int count = 0;
            for (int i = 0; i < currentRanking.Count; i++)
            {
                var entry = currentRanking[i];
                if (ReferenceEquals(entry, null)) continue;
                count++;

                bool isSelf = currentRoleId > 0 && entry.RoleId == currentRoleId;
                string label = $"第 {entry.Position} 名 · 角色 {entry.RoleId}{(isSelf ? "（我）" : string.Empty)}";
                rankSection.Add(CreateInfoRow(label, $"伤害 {FormatNumber(entry.Damage)}"));
            }

            if (count == 0) rankSection.Add(CreateLabel("暂无排行记录。", "player-hub-empty"));
        }

        private void RefreshButtonStates()
        {
            if (!mounted) return;

            bool canAct = CanInteract;
            bool hasStatus = !ReferenceEquals(currentStatus, null);
            bool buyAvailable = hasStatus && currentStatus.NextBuyGold > 0;
            if (!buyAvailable) confirmingBuy = false;

            challengeButton.SetEnabled(canAct && hasStatus && currentStatus.AttemptsRemaining > 0);
            buyButton.text = buyAvailable ? $"购买次数（{FormatNumber(currentStatus.NextBuyGold.GetValueOrDefault())} 元宝）" : "购买次数";
            buyButton.SetEnabled(canAct && buyAvailable && !confirmingBuy);
            buyHintLabel.style.display = hasStatus && !buyAvailable ? DisplayStyle.Flex : DisplayStyle.None;

            buyConfirmBox.style.display = buyAvailable && confirmingBuy ? DisplayStyle.Flex : DisplayStyle.None;
            buyConfirmLabel.text = buyAvailable
                ? $"确认消耗 {FormatNumber(currentStatus.NextBuyGold.GetValueOrDefault())} 元宝购买 1 次挑战机会？"
                : string.Empty;
            confirmBuyButton.SetEnabled(canAct && buyAvailable && confirmingBuy);
            cancelBuyButton.SetEnabled(canAct && confirmingBuy);

            rankButton.text = currentRankingLoaded ? "刷新排行" : "加载排行";
            rankButton.SetEnabled(canAct);
            battleHistoryButton.SetEnabled(canAct);
            replayButton.SetEnabled(canAct && hasReceipt && receiptCanReplay);

            for (int i = 0; i < claimButtons.Count; i++)
            {
                claimButtons[i].SetEnabled(canAct && claimEligible[i]);
            }
        }

        private void OnShellCloseRequested() => CloseRequested?.Invoke();

        private void OnShellRetryRequested() => RetryRequested?.Invoke();

        private void OnChallengeClicked()
        {
            if (!CanInteract || ReferenceEquals(currentStatus, null) || currentStatus.AttemptsRemaining <= 0) return;
            ChallengeRequested?.Invoke();
        }

        private void OnBuyClicked()
        {
            if (!CanInteract || ReferenceEquals(currentStatus, null) || currentStatus.NextBuyGold <= 0) return;
            confirmingBuy = true;
            RefreshButtonStates();
        }

        private void OnConfirmBuyClicked()
        {
            if (!CanInteract || !confirmingBuy || ReferenceEquals(currentStatus, null) || currentStatus.NextBuyGold <= 0) return;
            confirmingBuy = false;
            RefreshButtonStates();
            BuyRequested?.Invoke();
        }

        private void OnCancelBuyClicked()
        {
            if (!CanInteract || !confirmingBuy) return;
            confirmingBuy = false;
            RefreshButtonStates();
        }

        private void OnRankClicked()
        {
            if (!CanInteract) return;
            RankRequested?.Invoke();
        }

        private void OnBattleHistoryClicked()
        {
            if (!CanInteract) return;
            BattleHistoryRequested?.Invoke();
        }

        private void OnReplayClicked()
        {
            if (!CanInteract || !hasReceipt || !receiptCanReplay) return;
            ReplayRequested?.Invoke();
        }

        private void OnClaimClicked(int tier, long minimumDamage)
        {
            if (!CanInteract || ReferenceEquals(currentStatus, null)) return;
            if (currentStatus.IsClaimed(tier) || currentStatus.TotalDamage < minimumDamage) return;
            ClaimRequested?.Invoke(tier);
        }

        private string FormatGrants(IEnumerable<AssetAmount> grants)
        {
            if (ReferenceEquals(grants, null)) return "奖励：无";

            List<string> parts = new List<string>();
            foreach (var grant in grants)
            {
                if (ReferenceEquals(grant, null)) continue;
                parts.Add($"{ResolveAssetName(grant.ItemId)} × {FormatNumber(grant.Quantity)}");
            }

            return parts.Count == 0 ? "奖励：无" : $"奖励：{string.Join("、", parts)}";
        }

        private string ResolveAssetName(string itemId)
        {
            if (string.IsNullOrWhiteSpace(itemId)) return "未知物品";
            string resolved = assetNameResolver != null ? assetNameResolver(itemId) : null;
            return string.IsNullOrWhiteSpace(resolved) ? itemId : resolved;
        }

        private static Label CreateHeading(string text) => CreateLabel(text, "player-hub-heading");

        private static Label CreateLabel(string text, string className)
        {
            Label label = new Label(text);
            label.AddToClassList(className);
            return label;
        }

        private static VisualElement CreateActionsRow()
        {
            VisualElement row = new VisualElement();
            row.AddToClassList("player-hub-actions");
            row.style.flexDirection = FlexDirection.Row;
            row.style.flexWrap = Wrap.Wrap;
            return row;
        }

        private static VisualElement CreateRowContainer()
        {
            VisualElement row = new VisualElement();
            row.AddToClassList("player-hub-result-row");
            row.style.flexDirection = FlexDirection.Row;
            row.style.justifyContent = Justify.SpaceBetween;
            row.style.alignItems = Align.Center;
            return row;
        }

        private static VisualElement CreateInfoRow(string labelText, string valueText)
        {
            VisualElement row = CreateRowContainer();
            row.Add(new Label(labelText));
            row.Add(CreateLabel(valueText, "player-hub-caption"));
            return row;
        }

        private static Button CreateButton(string name, string text, bool primary, Action clicked)
        {
            Button button = new Button(clicked) { name = name, text = text };
            button.AddToClassList("player-hub-button");
            if (primary) button.AddToClassList("player-hub-button--primary");
            return button;
        }

        private static string FormatText(object value, string fallback)
        {
            if (value == null) return fallback;
            string text = value.ToString();
            return string.IsNullOrWhiteSpace(text) ? fallback : text;
        }

        private static string FormatTroop(string troop)
        {
            if (string.IsNullOrWhiteSpace(troop)) return "未知";
            switch (troop.Trim().ToLowerInvariant())
            {
                case "spear": return "枪兵";
                case "cav": return "骑兵";
                case "archer": return "弓兵";
                case "shield": return "盾兵";
                default: return troop;
            }
        }

        private static string FormatSettlesAt(object settlesAt)
        {
            if (settlesAt == null) return "未公布";
            if (settlesAt is DateTimeOffset dto) return dto == default ? "未公布" : dto.ToString("yyyy-MM-dd HH:mm zzz", CultureInfo.InvariantCulture);
            if (settlesAt is DateTime dt)
            {
                if (dt == default) return "未公布";
                if (dt.Kind == DateTimeKind.Utc) return new DateTimeOffset(dt, TimeSpan.Zero).ToString("yyyy-MM-dd HH:mm zzz", CultureInfo.InvariantCulture);
                if (dt.Kind == DateTimeKind.Local) return new DateTimeOffset(dt).ToString("yyyy-MM-dd HH:mm zzz", CultureInfo.InvariantCulture);
                return dt.ToString("yyyy-MM-dd HH:mm", CultureInfo.InvariantCulture);
            }
            string text = settlesAt.ToString();
            if (string.IsNullOrWhiteSpace(text)) return "未公布";
            string trimmed = text.Trim();
            if (HasExplicitOffset(trimmed) && DateTimeOffset.TryParse(trimmed, CultureInfo.InvariantCulture, DateTimeStyles.RoundtripKind, out DateTimeOffset parsed))
                return parsed.ToString("yyyy-MM-dd HH:mm zzz", CultureInfo.InvariantCulture);
            return text;
        }

        private static bool HasExplicitOffset(string text)
        {
            if (text.EndsWith("Z", StringComparison.OrdinalIgnoreCase)
                || text.EndsWith("GMT", StringComparison.OrdinalIgnoreCase)
                || text.EndsWith("UTC", StringComparison.OrdinalIgnoreCase))
                return true;
            int sep = text.LastIndexOfAny(new[] { 'T', 't', ' ' });
            return sep >= 0 && text.IndexOfAny(new[] { '+', '-' }, sep + 1) >= 0;
        }

        private static string FormatNumber(long value) => value.ToString("N0", CultureInfo.InvariantCulture);
    }
}
