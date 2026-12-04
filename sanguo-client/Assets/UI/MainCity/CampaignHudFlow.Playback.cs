using System;
using System.Collections.Generic;
using Sanguo.BattlePlayer;
using Sanguo.Domains.Shared;
using Sanguo.Pve;
using Sanguo.UI.Campaign;

namespace Sanguo.UI
{
    internal sealed partial class CampaignHudFlow
    {
        private readonly Dictionary<string, string> _unitNames = new Dictionary<string, string>(12, StringComparer.Ordinal);
        private bool _playing;
        private int _displayedSecond = -1;
        private ExternalReport _externalReport;

        private sealed class ExternalReport
        {
            public BattleReplay Replay;
            public BattlePresentation Presentation;
            public string Title;
            public IReadOnlyList<AssetAmount> Rewards;
        }

        private BattleReplay ActiveReplay => _externalReport?.Replay ?? _settlement?.Replay;

        public void OpenReport(BattleReplay replay, BattlePresentation presentation, string title,
            IReadOnlyList<AssetAmount> rewards)
        {
            if (_disposed || _playing || replay == null) return;
            _settlement = null;
            _externalReport = new ExternalReport
            {
                Replay = replay, Presentation = presentation, Title = title, Rewards = rewards
            };
            if (!ReferenceEquals(_app.Replay.Replay, replay))
                _app.Replay.Load(replay, presentation?.CreateInitialUnits(replay));
            StartPlayback();
        }

        private void StartPlayback()
        {
            if (ActiveReplay == null)
            {
                ShowSettlement();
                return;
            }

            _statistics?.Hide();
            _unitNames.Clear();
            var presentation = _externalReport?.Presentation ?? _settlement?.Presentation;
            if (presentation != null)
            {
                foreach (var unit in presentation.InitialUnits)
                    if (!string.IsNullOrEmpty(unit.UnitId)) _unitNames[unit.UnitId] = unit.Name;
            }

            _panel.ClearUnits();
            _playing = true;
            _displayedSecond = -1;
            var settings = LoginSessionState.Settings;
            var role = _app.Account.Store.Snapshot.Status;
            _app.Replay.SetSpeed((BattlePlaybackSpeed)(settings?.EffectiveSpeed(role) ?? 1));
            UpdatePlayback();
            _app.Replay.Play();
        }

        public void UpdatePlayback()
        {
            if (!_playing) return;

            var replay = _app.Replay;
            int elapsed = (int)replay.ElapsedSeconds;
            if (elapsed != _displayedSecond)
            {
                _displayedSecond = elapsed;
                _panel.ShowPlayback(new CampaignPlaybackViewState(BattleTitle, elapsed,
                    (int)Math.Ceiling(replay.DurationSeconds), replay.State == BattlePlaybackState.Paused,
                    replay.Speed switch { BattlePlaybackSpeed.Triple => "3×", BattlePlaybackSpeed.Double => "2×", _ => "1×" },
                    CanSkipReplay()));
            }

            for (int i = 0; i < replay.UnitCount; i++)
            {
                var frame = replay.GetUnitFrame(i);
                if (!_unitNames.TryGetValue(frame.UnitId, out var name)) name = frame.Side == 0 ? "己方" : "敌方";
                _panel.ShowUnitFrame(i, name, frame.Side, frame.HasPosition && frame.Visible,
                    (float)frame.Position.X, (float)frame.Position.Y, frame.HasHp ? frame.Hp : 0);
            }
        }

        private void OnPlaybackControl(CampaignPlaybackCommand command)
        {
            if (!_playing) return;
            var replay = _app.Replay;
            switch (command)
            {
                case CampaignPlaybackCommand.TogglePause:
                    if (replay.State == BattlePlaybackState.Paused) replay.Play();
                    else replay.Pause();
                    break;
                case CampaignPlaybackCommand.CycleSpeed:
                    var status = _app.Account.Store.Snapshot.Status;
                    var settings = LoginSessionState.Settings;
                    bool doubleUnlocked = settings?.SpeedAllowed(2, status) == true;
                    bool tripleUnlocked = settings?.SpeedAllowed(3, status) == true;
                    var speed = replay.Speed switch
                    {
                        BattlePlaybackSpeed.Normal when doubleUnlocked => BattlePlaybackSpeed.Double,
                        BattlePlaybackSpeed.Normal when tripleUnlocked => BattlePlaybackSpeed.Triple,
                        BattlePlaybackSpeed.Double when tripleUnlocked => BattlePlaybackSpeed.Triple,
                        _ => BattlePlaybackSpeed.Normal
                    };
                    replay.SetSpeed(speed);
                    break;
                case CampaignPlaybackCommand.Skip when CanSkipReplay():
                    replay.Skip();
                    break;
            }
            _displayedSecond = -1;
            UpdatePlayback();
        }

        private bool CanSkipReplay() => IsCompetitiveScene(ActiveReplay?.SceneType) &&
            LoginSessionState.Settings?.CanSkipPvp(_app.Replay.ElapsedSeconds, _app.Account.Store.Snapshot.Status) == true;

        private static bool IsCompetitiveScene(string sceneType) =>
            sceneType is "arena" or "sheji" or "sheji_city" or "sandtable" or "imperial";

        private void OnBattleEnded(BattlePlaybackResult result)
        {
            if (!_playing || !ReferenceEquals(result.Replay, ActiveReplay)) return;
            _playing = false;
            _panel.ClearUnits();
            ShowSettlement();
        }

        private void ShowSettlement()
        {
            if (_externalReport != null)
            {
                var report = _externalReport;
                var resultSide = report.Replay.WinnerSide;
                var reportOutcome = resultSide switch
                {
                    0 => CampaignBattleOutcome.Victory,
                    1 => CampaignBattleOutcome.Defeat,
                    _ => CampaignBattleOutcome.Draw
                };
                _panel.ShowSettlement(new CampaignSettlementViewState(report.Title, reportOutcome,
                    "战斗已结算。", ViewRewards(report.Rewards), true));
                return;
            }
            var result = _settlement;
            if (result?.Data == null) return;
            var rewards = ViewRewards(result.Rewards);
            if (result.Data.AccountExperience > 0)
                rewards.Add(new CampaignRewardViewData("主公经验", result.Data.AccountExperience.Value));

            bool swept = result.Data.Outcome == "sweep";
            var outcome = result.Data.Outcome == "win" || swept
                ? CampaignBattleOutcome.Victory : CampaignBattleOutcome.Defeat;
            string details = outcome == CampaignBattleOutcome.Victory
                ? $"{result.Data.Stars ?? 0} 星 · {(result.Data.FirstClear ? "首次通关" : "已通关")}"
                : result.Data.Outcome == "timeout" ? "达到战斗时限。" : "此次挑战未获胜。";
            if (result.Data.Trial) details = "试玩已结束，可以招募初始武将。";
            if (swept) details = "本次扫荡奖励已入账。";
            _panel.ShowSettlement(new CampaignSettlementViewState(BattleTitle, outcome, details,
                rewards, result.Replay != null));
        }

        private List<CampaignRewardViewData> ViewRewards(IReadOnlyList<AssetAmount> amounts)
        {
            var rewards = new List<CampaignRewardViewData>(amounts.Count + 1);
            foreach (var amount in amounts)
            {
                var label = _app.Config.Items.TryGetValue(amount.ItemId, out var item) ? item.Name : amount.ItemId;
                rewards.Add(new CampaignRewardViewData(label, amount.Quantity));
            }
            return rewards;
        }

        private string BattleTitle => _externalReport?.Title ??
            (_settlement?.Data?.Trial == true ? "新手试玩" : _stage?.Name ?? "主线征战");

        private void StopPlayback()
        {
            if (!_playing) return;
            _playing = false;
            _panel.ClearUnits();
            if (ReferenceEquals(_app.Replay.Replay, ActiveReplay)) _app.Replay.Reset();
        }
    }
}
