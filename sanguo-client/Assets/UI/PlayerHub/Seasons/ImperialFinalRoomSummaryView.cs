using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Seasons
{
    public sealed class ImperialFinalRoomViewState
    {
        public int Week { get; set; }
        public int RoomIndex { get; set; }
        public int StartRank { get; set; }
        public int LegionCount { get; set; }
        public long? Contribution { get; set; }
        public long? ContributionThreshold { get; set; }
        public int? SettledRank { get; set; }
        public bool? AuctionEligible { get; set; }
    }

    internal sealed class ImperialFinalRoomSummaryView : VisualElement
    {
        private readonly Label _titleLabel;
        private readonly Label _placementLabel;
        private readonly Label _contributionLabel;
        private readonly Label _settlementLabel;
        private readonly Label _rulesLabel;
        private readonly Label _auctionLabel;

        public ImperialFinalRoomSummaryView()
        {
            name = "imperialFinalRoom";
            AddToClassList("player-hub-section");
            style.flexShrink = 0f;
            style.display = DisplayStyle.None;

            _titleLabel = CreateLabel("imperialFinalRoomTitle", "player-hub-heading");
            _placementLabel = CreateLabel("imperialFinalRoomPlacement", "player-hub-body");
            _contributionLabel = CreateLabel("imperialFinalRoomContribution", "player-hub-body");
            _settlementLabel = CreateLabel("imperialFinalRoomSettlement", "player-hub-body");
            _rulesLabel = CreateLabel("imperialFinalRoomRules", "player-hub-meta");
            _auctionLabel = CreateLabel("imperialFinalRoomAuction", "player-hub-body");
        }

        public void Bind(ImperialFinalRoomViewState state)
        {
            if (state == null || state.RoomIndex < 0)
            {
                style.display = DisplayStyle.None;
                return;
            }

            style.display = DisplayStyle.Flex;

            bool isSingleBPractice = state.RoomIndex == 1 && state.LegionCount == 1;
            string roomName = ResolveRoomName(state.RoomIndex, isSingleBPractice);
            string groupLabel = state.RoomIndex == 0 ? "甲区" : state.RoomIndex == 1 ? "乙区" : "丙区";

            _titleLabel.text = roomName;
            _placementLabel.text =
                $"分组落位：{groupLabel}（房间 #{state.RoomIndex}） · 参赛军团 {state.LegionCount} 个 · 初始第 {state.StartRank} 名";

            BindContribution(state.Contribution, state.ContributionThreshold);

            SetLabelText(
                _settlementLabel,
                state.SettledRank.HasValue && state.SettledRank.Value > 0
                    ? $"最终结算：第 {state.SettledRank.Value} 名（奖励以正式邮件为准）"
                    : null);

            if (isSingleBPractice)
            {
                SetLabelText(_rulesLabel, $"规则：贡献达标可领取第 {state.StartRank} 名基础奖励，竞猜需选其他军团。");
                SetLabelText(_auctionLabel, "拍卖：本场不设拍卖");
                return;
            }

            SetLabelText(_rulesLabel, null);
            SetLabelText(
                _auctionLabel,
                state.AuctionEligible.HasValue
                    ? (state.AuctionEligible.Value ? "拍卖资格：有资格" : "拍卖资格：无资格")
                    : null);
        }

        private void BindContribution(long? contribution, long? threshold)
        {
            if (contribution.HasValue && threshold.HasValue)
            {
                SetLabelText(_contributionLabel, $"当前贡献：{contribution.Value:N0} ｜ 领奖门槛：{threshold.Value:N0}");
            }
            else if (contribution.HasValue)
            {
                SetLabelText(_contributionLabel, $"当前贡献：{contribution.Value:N0}");
            }
            else if (threshold.HasValue)
            {
                SetLabelText(_contributionLabel, $"领奖门槛：{threshold.Value:N0}");
            }
            else
            {
                SetLabelText(_contributionLabel, null);
            }
        }

        private static string ResolveRoomName(int roomIndex, bool isSingleBPractice)
        {
            if (roomIndex == 0) return "甲区 · 洛阳决赛";
            if (roomIndex == 1) return isSingleBPractice ? "乙区 · 郡王城练习场" : "乙区 · 郡王城";
            return "丙区 · 郡王城";
        }

        private Label CreateLabel(string elementName, string className)
        {
            var label = new Label { name = elementName };
            label.AddToClassList(className);
            label.style.whiteSpace = WhiteSpace.Normal;
            label.style.flexShrink = 0f;
            Add(label);
            return label;
        }

        private static void SetLabelText(Label label, string text)
        {
            bool visible = !string.IsNullOrEmpty(text);
            label.text = visible ? text : string.Empty;
            label.style.display = visible ? DisplayStyle.Flex : DisplayStyle.None;
        }
    }
}
