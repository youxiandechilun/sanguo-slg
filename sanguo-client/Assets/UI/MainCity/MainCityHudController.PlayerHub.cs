using System;
using System.Collections.Generic;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.BattlePlayer;
using Sanguo.Domains.Formation;
using Sanguo.Domains.Shared;
using Sanguo.Pve;
using Sanguo.UI.Campaign;
using Sanguo.UI.Generals.Synthesis;
using Sanguo.UI.PlayerHub.Commerce;
using Sanguo.UI.PlayerHub.Leaderboard;
using Sanguo.UI.PlayerHub.Seasons;
using UnityEngine.UIElements;
using HubPveMode = Sanguo.UI.PlayerHub.Pve.PveMode;

namespace Sanguo.UI
{
    public sealed partial class MainCityHudController
    {
        private PlayerHubFlow _formationHub;
        private RosterSynthesisEntry _rosterSynthesisEntry;
        private LeaderboardEntry _leaderboardEntry;

        private void BindRosterSynthesis()
        {
            _rosterSynthesisEntry?.Dispose();
            _rosterSynthesisEntry = RosterSynthesisEntry.Attach(_root?.Q<VisualElement>("generalsLayer1Roster"));
            if (_rosterSynthesisEntry == null) return;
            _rosterSynthesisEntry.OpenRequested += () => GetPlayerHub()?.OpenRosterSynthesis();
            _rosterSynthesisEntry.SetAvailable(true);
        }

        private void BindLeaderboards()
        {
            _leaderboardEntry?.Dispose();
            _leaderboardEntry = LeaderboardEntry.Attach(_root);
            if (_leaderboardEntry == null) return;
            _leaderboardEntry.OpenRequested += () => GetPlayerHub()?.OpenLeaderboards();
            _leaderboardEntry.SetAvailable(true);
        }

        private PlayerHubFlow GetPlayerHub()
        {
            if (!LoginSessionState.IsOnlineSession || _root == null)
            {
                ShowToast("请先登录游戏角色。");
                return null;
            }
            if (_playerHub == null)
            {
                _playerHub = new PlayerHubFlow(LoginSessionState.App, _root, ShowToast);
                _playerHub.SubPageStateChanged += ApplySceneModeVisuals;
            }
            return _playerHub;
        }

        private CampaignHudFlow GetCampaignPanel()
        {
            if (!LoginSessionState.IsOnlineSession || _root == null) return null;
            if (_campaign != null) return _campaign;

            var panel = CampaignPanel.TryMount(_root);
            if (panel == null)
            {
                ShowToast("无法打开关卡详情。");
                return null;
            }
            return _campaign = new CampaignHudFlow(LoginSessionState.App, panel,
                cleared => worldMapRenderer?.SetClearedMaxStage(cleared));
        }

        private void OpenInventory() => GetPlayerHub()?.OpenInventory();
        private void OpenStaminaRecovery() => GetPlayerHub()?.OpenStaminaRecovery();
        private void OpenRecruit() => GetPlayerHub()?.OpenRecruit();
        private void OpenMail() => GetPlayerHub()?.OpenMail();
        private void OpenPlayerTasks() => GetPlayerHub()?.OpenTasks();
        private void OpenActivityHub() => GetPlayerHub()?.OpenActivities();
        private void OpenCommercialProducts() => GetPlayerHub()?.OpenCommercial(CommercialSection.Products);
        private void OpenCommercialVip() => GetPlayerHub()?.OpenVipRecharge(VipRechargeTab.Privilege);
        private void OpenRechargeDialog() => GetPlayerHub()?.OpenVipRecharge(VipRechargeTab.Recharge);
        private void OpenLordGrowth() => GetPlayerHub()?.OpenLordGrowth();
        private void OpenResidence() => GetPlayerHub()?.OpenResidence();
        private void OpenLegion() => GetPlayerHub()?.OpenLegion(ShowEncounterReport,
            onSaved => GetCampaignPanel()?.OpenEventFormation(FormationMode.Imperial, 0, onSaved));

        private void OpenSheji() => GetPlayerHub()?.OpenSheji(ShowEncounterReport,
            onSaved => OpenFormationRoster(FormationMode.Sheji, onSaved));

        private void OpenSeason(SeasonLobbyMode mode) => GetPlayerHub()?.OpenSeasonLobby(mode,
            OpenFormationRoster, ShowEncounterReport);

        private void OpenFormationRoster(FormationMode mode, Func<CancellationToken, Task> onSaved)
        {
            if (!LoginSessionState.IsOnlineSession || _root == null) return;
            _formationHub ??= new PlayerHubFlow(LoginSessionState.App, _root, ShowToast);
            _formationHub.OpenFormations(mode, onSaved);
        }

        private void ShowEncounterReport(BattleReplay replay, BattlePresentation presentation, string title, IReadOnlyList<AssetAmount> rewards) =>
            GetCampaignPanel()?.OpenReport(replay, presentation, title, rewards);
        private void OpenPlayerProfile()
        {
            var hub = GetPlayerHub();
            var settings = LoginSessionState.Settings;
            if (hub == null || settings == null) return;
            string powerText = _lordPowerLabel != null && !string.IsNullOrWhiteSpace(_lordPowerLabel.text)
                ? _lordPowerLabel.text
                : (_displayTotalPower >= 10000L ? $"{_displayTotalPower / 10000L}万" : _displayTotalPower.ToString("N0"));
            hub.OpenProfile(settings, powerText);
        }

        private void OpenDungeons() => GetPlayerHub()?.OpenPve(HubPveMode.Daily,
            ShowEncounterReport,
            onPublished => GetCampaignPanel()?.OpenArenaDefense(onPublished));
    }
}
