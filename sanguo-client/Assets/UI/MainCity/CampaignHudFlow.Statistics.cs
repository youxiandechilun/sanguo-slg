using System.Collections.Generic;
using System.Globalization;
using Sanguo.BattlePlayer;
using Sanguo.UI.Campaign.Statistics;

namespace Sanguo.UI
{
    internal sealed partial class CampaignHudFlow
    {
        private BattleStatisticsPanel _statistics;
        private BattleReplay _statisticsReplay;
        private BattleStatisticsViewState _statisticsState;

        private void ShowStatistics()
        {
            var replay = ActiveReplay;
            if (_disposed || _playing || replay == null) return;

            if (_statistics == null)
            {
                _statistics = BattleStatisticsPanel.TryMount(_panel.StatisticsHost);
                if (_statistics == null) return;
                _statistics.CloseRequested += _statistics.Hide;
            }

            if (!ReferenceEquals(_statisticsReplay, replay))
            {
                var attackers = new List<BattleStatisticsRow>(6);
                var defenders = new List<BattleStatisticsRow>(6);
                foreach (var row in BattleReplayStatistics.Summarize(replay))
                {
                    string name = _unitNames.TryGetValue(row.UnitId, out string label) &&
                                  !string.IsNullOrWhiteSpace(label) ? label : $"方阵 {row.UnitId}";
                    var stats = new BattleStatisticsRow
                    {
                        Name = name,
                        DamageDealt = row.DamageDealt.ToString("N0", CultureInfo.InvariantCulture),
                        DamageTaken = row.DamageTaken.ToString("N0", CultureInfo.InvariantCulture),
                        Healing = row.Healing.ToString("N0", CultureInfo.InvariantCulture)
                    };
                    (row.Side == 0 ? attackers : defenders).Add(stats);
                }

                _statisticsState = new BattleStatisticsViewState
                {
                    BattleTitle = BattleTitle,
                    AttackerRows = attackers,
                    DefenderRows = defenders,
                    EmptyMessage = "本场战报没有可统计的伤害和治疗记录。"
                };
                _statisticsReplay = replay;
            }

            _statistics.Show(_statisticsState);
        }
    }
}
