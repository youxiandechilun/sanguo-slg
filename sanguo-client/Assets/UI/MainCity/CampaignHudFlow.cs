using System;
using System.Collections.Generic;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.App;
using Sanguo.BattlePlayer;
using Sanguo.Domains.Formation;
using Sanguo.Domains.Recruit;
using Sanguo.Network;
using Sanguo.Pve;
using Sanguo.UI.Campaign;
using UnityEngine;

namespace Sanguo.UI
{
    internal sealed partial class CampaignHudFlow : IDisposable
    {
        private readonly GameApp _app;
        private readonly CampaignPanel _panel;
        private readonly Action<int> _onStageCleared;
        private readonly CancellationTokenSource _lifetime = new CancellationTokenSource();
        private readonly CancellationToken _token;
        private readonly List<FormationSlot> _slots = new List<FormationSlot>(6);
        private IReadOnlyList<OwnedGeneral> _owned = Array.Empty<OwnedGeneral>();
        private FormationPreset _preset;
        private CampaignStage _stage;
        private CampaignAttempt _tutorialAttempt;
        private DrawReceipt _guidedTenReceipt;
        private int _guidedTenStage;
        private bool _guidedDismissed;
        private bool _igniteDismissed;
        private string _guidedTenRequestId;
        private FormationMode _formationMode = FormationMode.Pve;
        private int _formationSquadIndex;
        private Func<CancellationToken, Task> _onDefensePublished;
        private string _publishRequestId;
        private PveResult<CampaignBattle> _settlement;
        private int _stageId;
        private bool _busy;
        private bool _dirty;
        private bool _disposed;
        private Func<Task> _lastOperation;

        internal CampaignHudFlow(GameApp app, CampaignPanel panel, Action<int> onStageCleared)
        {
            _app = app;
            _panel = panel;
            _onStageCleared = onStageCleared;
            _token = _lifetime.Token;
            panel.FormationRequested += OnFormationRequested;
            panel.SaveFormationRequested += OnSaveRequested;
            panel.FightRequested += OnFightRequested;
            panel.SkipTrialRequested += OnSkipTrialRequested;
            panel.RecruitStarterRequested += OnRecruitStarterRequested;
            panel.TrialRequested += OnTrialRequested;
            panel.GuidedTenRequested += OnGuidedTenRequested;
            panel.IgniteRequested += OnIgniteRequested;
            if (panel.Tutorial != null)
            {
                panel.Tutorial.PrimaryRequested += kind =>
                {
                    if (kind == CampaignTutorialKind.GuidedTen) OnGuidedTenRequested();
                    else OnIgniteRequested();
                };
                panel.Tutorial.HintDismissed += kind =>
                {
                    if (kind == CampaignTutorialKind.GuidedTen) _guidedDismissed = true;
                    else _igniteDismissed = true;
                };
            }
            panel.SweepRequested += OnSweepRequested;
            panel.ReplayRequested += OnReplayRequested;
            panel.StatisticsRequested += ShowStatistics;
            panel.PlaybackControlRequested += OnPlaybackControl;
            panel.SlotAssignmentRequested += AssignSlot;
            panel.RetryRequested += Retry;
            panel.CloseRequested += Close;
            _app.Replay.BattleEnded += OnBattleEnded;
        }

        public void OpenStage(int stageId)
        {
            if (_busy || _playing || stageId <= 0) return;
            if (_stageId != stageId) _guidedDismissed = _igniteDismissed = false;
            _stageId = stageId;
            _formationMode = FormationMode.Pve;
            _formationSquadIndex = 0;
            _preset = null;
            _slots.Clear();
            _onDefensePublished = null;
            _stage = null;
            _tutorialAttempt = null;
            _settlement = null;
            _externalReport = null;
            _panel.ShowLoading("正在获取关卡信息…");
            Run(LoadStageAsync);
        }

        private async Task LoadStageAsync()
        {
            var progress = await _app.Pve.ExecuteAsync(PveCommands.CampaignStatus(_stageId), _token);
            if (progress.Data.Count != 1 || progress.Data[0].Id != _stageId)
                throw new InvalidOperationException("找不到这座关卡。");
            _stage = progress.Data[0];
            if (IsTutorialFirstClear) await RestoreTutorialAsync();
            ShowStage();
        }

        private void ShowStage()
        {
            var status = _app.Account.Store.Snapshot.Status;
            bool cleared = _stage.Stars > 0 || _stageId <= (status?.MainClears ?? 0);
            var rules = _app.Config.Pve;
            _panel.ShowStage(new CampaignStageViewState(_stageId, _stage.Name,
                $"推荐战力 {_stage.RecommendedPower:N0}",
                cleared ? $"重打胜利消耗 {rules.CampaignStaminaCost} 体力" : $"首通 {rules.CampaignFirstClearStaminaCost} 体力",
                cleared ? string.Empty : "以首次通关结算为准",
                _stage.Stars, _stage.CanEnter && !CanSkipTrial && !CanRecruitStarter, cleared));
            UpdateTutorialButtons();
            _panel.SetStageReplayAvailable(PlayerPrefs.HasKey(ReferenceKey));
            _panel.SetStageSweepAvailable(CanSweep);
        }

        private bool CanSkipTrial => _app.Account.Store.Snapshot.Status?.Tutorial?.Step == "trial";
        private bool CanRecruitStarter => _app.Account.Store.Snapshot.Status?.Tutorial?.Step == "first_draw";
        private bool CanRecruitGuidedTen =>
            _app.Account.Store.Snapshot.Status?.Tutorial is { Step: "ten_draw", Available: true };

        private void UpdateTutorialButtons()
        {
            _panel.SetOnboardingActions(CanSkipTrial, CanRecruitStarter);
            var view = _panel.Tutorial;
            bool canIgnite = IsTutorialFirstClear && _slots.Count > 0 && _tutorialAttempt?.Ignited != true;
            _panel.SetTutorialActions(CanSkipTrial, view == null && CanRecruitGuidedTen, view == null && canIgnite);
            if (view == null) return;
            if (!_guidedDismissed && (CanRecruitGuidedTen || _guidedTenReceipt != null && _guidedTenStage == _stageId))
            {
                view.Show(GuidedTenView());
            }
            else if (IsTutorialFirstClear && !_igniteDismissed)
            {
                bool ignited = _tutorialAttempt?.Ignited == true;
                view.Show(new CampaignTutorialViewState
                {
                    Kind = CampaignTutorialKind.Ignite, ContextKey = $"terrain:{_stageId}", CanDismiss = true,
                    Phase = ignited ? CampaignTutorialPhase.Completed : canIgnite ? CampaignTutorialPhase.Ready : CampaignTutorialPhase.Locked,
                    Title = "借东风 · 地形教学", Details = "上风口点火，战斗开始后将沿地形蔓延。可直接出战。",
                    StatusText = ignited ? "本次出战已点火" : canIgnite ? "当前阵容可点火" : "进入编队并安排武将后可点火",
                    ReceiptTitle = ignited ? "已恢复本次出战的点火状态" : null
                });
            }
            else view.Hide();
            view.SetPending(_busy);
        }

        private CampaignTutorialViewState GuidedTenView()
        {
            var results = new List<CampaignTutorialDrawEntry>();
            if (_guidedTenReceipt != null)
                foreach (var draw in _guidedTenReceipt.Results)
                {
                    _app.Config.Generals.TryGetValue(draw.GeneralId, out var hero);
                    results.Add(new CampaignTutorialDrawEntry { GeneralId = draw.GeneralId, Name = hero?.Name ?? $"武将 {draw.GeneralId}",
                        Detail = draw.New ? $"{draw.Star} 星" : $"碎片 ×{draw.Shards}", IsNew = draw.New });
                }
            long available = _app.Inventory.Store.Snapshot.QuantityOf("normal_recruit_token");
            bool completed = _guidedTenReceipt != null;
            return new CampaignTutorialViewState
            {
                Kind = CampaignTutorialKind.GuidedTen, ContextKey = $"guided:{_stageId}", CanDismiss = true,
                Phase = completed ? CampaignTutorialPhase.Completed : available >= 10 ? CampaignTutorialPhase.Ready : CampaignTutorialPhase.Locked,
                Title = "第三关奖励 · 引导十连", Details = "使用通关奖励里的普通招募令，在普通招贤馆招募十次。",
                CostText = "普通招募令 ×10", StatusText = completed ? "已完成引导招募" : $"已持有 {available:N0}/10 枚",
                ReceiptTitle = completed ? "本次招募结果" : null, DrawResults = results
            };
        }

        private void OnTrialRequested() => Run(async () =>
        {
            if (!CanSkipTrial) return;
            _settlement = await _app.Pve.ExecuteAsync(PveCommands.CampaignTrial(_app.NewRequestId()), _token);
            StartPlayback();
            await _app.Account.RefreshAsync(_token);
        });

        private void OnSkipTrialRequested() => Run(async () =>
        {
            if (!CanSkipTrial) return;
            await _app.Pve.ExecuteAsync(PveCommands.CampaignTrialSkip(_app.NewRequestId()), _token);
            await _app.Account.RefreshAsync(_token);
            ShowStage();
        });

        private void OnRecruitStarterRequested() => Run(async () =>
        {
            if (!CanRecruitStarter) return;
            await _app.Recruit.DrawAsync(RecruitHall.Normal, 1, RecruitPayment.Free, RecruitTutorial.FreeFirstSingle,
                cancellationToken: _token);
            await _app.Account.RefreshAsync(_token);
            await LoadFormationAsync();
        });

        private void OnGuidedTenRequested() => Run(async () =>
        {
            if (!CanRecruitGuidedTen) return;
            _guidedTenRequestId ??= _app.NewRequestId();
            _guidedTenReceipt = await _app.Recruit.DrawAsync(RecruitHall.Normal, 10, RecruitPayment.Token, RecruitTutorial.FirstGuidedTen,
                _guidedTenRequestId, _token);
            _guidedTenStage = _stageId;
            await Task.WhenAll(_app.Account.RefreshAsync(_token), _app.Inventory.RefreshAsync(_token));
            await LoadFormationAsync();
        });

        private void OnIgniteRequested() => Run(async () =>
        {
            if (!IsTutorialFirstClear || _slots.Count == 0) return;
            await SaveFormationAsync();
            var attempt = await PrepareTutorialAsync();
            if (!attempt.Ignited)
            {
                var ignited = await _app.Pve.ExecuteAsync(PveCommands.CampaignIgnite(_app.NewRequestId(), _stageId,
                    attempt.Reference), _token);
                _tutorialAttempt = ignited.Data;
            }
            ShowFormation();
        });

        private void OnFormationRequested() => Run(LoadFormationAsync);
        private void OnSaveRequested() => Run(SaveFormationAsync);

        public void OpenArenaDefense(Func<CancellationToken, Task> onPublished)
        {
            if (_disposed || _busy || _playing) return;
            _formationMode = FormationMode.Arena;
            _formationSquadIndex = 0;
            _onDefensePublished = onPublished;
            _publishRequestId = null;
            _settlement = null;
            _externalReport = null;
            _panel.ShowLoading("正在读取校场防守编队…");
            Run(LoadFormationAsync);
        }

        public void OpenEventFormation(FormationMode mode, int squadIndex, Func<CancellationToken, Task> onSaved)
        {
            if (_disposed || _busy || _playing || mode is not (FormationMode.Sheji or FormationMode.Sandtable or FormationMode.Imperial)) return;
            _formationMode = mode;
            _formationSquadIndex = mode == FormationMode.Sandtable ? Math.Clamp(squadIndex, 0, 2) : 0;
            _onDefensePublished = onSaved;
            _settlement = null;
            _externalReport = null;
            _panel.ShowLoading("正在读取玩法编队…");
            Run(LoadFormationAsync);
        }

        private async Task LoadFormationAsync()
        {
            var snapshot = await _app.Formation.RefreshAsync(_token);
            _preset = snapshot.PresetFor(_formationMode);
            _owned = await _app.Formation.RefreshOwnedAsync(_token);
            _slots.Clear();
            _formationSquadIndex = Math.Min(_formationSquadIndex, _preset.Draft.Squads.Count);
            if (_formationSquadIndex < _preset.Draft.Squads.Count)
                _slots.AddRange(_preset.Draft.Squads[_formationSquadIndex].Slots);
            _dirty = false;
            ShowFormation();
        }

        private void ShowFormation()
        {
            var slots = new CampaignFormationSlot[12];
            for (int row = 0; row < 3; row++)
            {
                for (int column = 0; column < 4; column++)
                    slots[row * 4 + column] = new CampaignFormationSlot(row, column, 0);
            }
            foreach (var slot in _slots)
                slots[slot.Row * 4 + slot.Col] = new CampaignFormationSlot(slot.Row, slot.Col, slot.GeneralInstanceId);

            var heroes = new CampaignFormationHero[_owned.Count];
            for (int i = 0; i < heroes.Length; i++)
            {
                var hero = _owned[i];
                var known = _app.Config.Generals.TryGetValue(hero.GeneralId, out var general);
                heroes[i] = new CampaignFormationHero(hero.GeneralInstanceId,
                    known ? general.Name : $"武将 {hero.GeneralId}",
                    known ? $"{general.QualityLabel} · {hero.Stars} 星" : $"{hero.Stars} 星");
            }

            if (_formationMode != FormationMode.Pve)
            {
                bool arena = _formationMode == FormationMode.Arena;
                string title = _formationMode switch
                {
                    FormationMode.Arena => "校场防守 · 上阵六名武将",
                    FormationMode.Sheji => "社稷攻防编队",
                    FormationMode.Sandtable => $"九州沙盘 · 第 {_formationSquadIndex + 1} 队",
                    _ => "洛阳皇城编队"
                };
                _panel.ShowFormation(new CampaignFormationViewState(title, slots, heroes,
                    arena ? _slots.Count == 6 : _dirty && _slots.Count > 0, false));
                _panel.SetOnboardingActions(false, false);
                _panel.SetTutorialActions(false, false, false);
                _panel.Tutorial?.Hide();
            }
            else
            {
                bool ready = _slots.Count > 0 && _stage?.CanEnter == true;
                _panel.ShowFormation(new CampaignFormationViewState("主线出战编队", slots, heroes, _dirty && ready, ready));
                UpdateTutorialButtons();
            }
        }

        private void AssignSlot(int row, int column, long instanceId)
        {
            if (_busy || _preset == null || (uint)row >= 3 || (uint)column >= 4) return;
            int cell = _slots.FindIndex(slot => slot.Row == row && slot.Col == column);
            if (instanceId == 0)
            {
                if (cell < 0) return;
                _slots.RemoveAt(cell);
            }
            else
            {
                bool owned = false;
                foreach (var hero in _owned)
                    if (hero.GeneralInstanceId == instanceId) { owned = true; break; }
                if (!owned) return;
                int prior = _slots.FindIndex(slot => slot.GeneralInstanceId == instanceId);
                if (prior == cell && cell >= 0) return;
                if (prior < 0 && cell < 0 && _slots.Count == 6) return;
                long stratagem = prior < 0 ? 0 : _slots[prior].StratagemInstanceId;
                if (prior >= 0) _slots.RemoveAt(prior);
                if (cell >= 0) _slots.RemoveAt(prior >= 0 && prior < cell ? cell - 1 : cell);
                _slots.Add(new FormationSlot(row, column, instanceId, stratagem));
            }
            _dirty = true;
            ShowFormation();
        }

        private async Task SaveFormationAsync()
        {
            if (_formationMode == FormationMode.Arena && _slots.Count != 6) return;
            if (_slots.Count == 0 || (!_dirty && _formationMode != FormationMode.Arena)) return;

            if (_dirty) await StoreFormationDraftAsync();
            if (_formationMode == FormationMode.Arena)
            {
                _publishRequestId ??= _app.NewRequestId();
                await _app.Formation.PublishDefenseAsync(_preset.Version, _publishRequestId, _token);
                if (_onDefensePublished != null) await _onDefensePublished(_token);
                _panel.Hide();
            }
            else if (_formationMode != FormationMode.Pve)
            {
                _panel.Hide();
                if (_onDefensePublished != null) await _onDefensePublished(_token);
            }
            else ShowFormation();
        }

        private async Task StoreFormationDraftAsync()
        {
            var savedSquads = new List<FormationSquad>(_preset.Draft.Squads);
            var old = _formationSquadIndex >= savedSquads.Count ? null : savedSquads[_formationSquadIndex];
            var commander = old == null ? 0 : FindDeployed(old.CommanderInstanceId);
            var vanguard = old == null ? 0 : FindDeployed(old.VanguardInstanceId);
            var squad = new FormationSquad(_slots, old?.FormationId ?? 0,
                commander == 0 ? _slots[0].GeneralInstanceId : commander, vanguard, old?.TreasureId, old?.MountTrait ?? 0);
            if (old == null) savedSquads.Add(squad);
            else savedSquads[_formationSquadIndex] = squad;
            var draft = new FormationDraft(savedSquads);
            try
            {
                await _app.Formation.SaveAsync(_formationMode, _preset.Version, draft, cancellationToken: _token);
            }
            catch (GameApiException error) when (error.HttpStatus == 409)
            {
                await LoadFormationAsync();
                throw new InvalidOperationException("出战编队已更新，请核对当前队伍后再试。");
            }
            _preset = _app.Formation.Store.Snapshot.PresetFor(_formationMode);
            _dirty = false;
            _publishRequestId = null;
        }

        private long FindDeployed(long id)
        {
            foreach (var slot in _slots)
                if (slot.GeneralInstanceId == id) return id;
            return 0;
        }

        private void OnFightRequested() => Run(FightAsync);

        private bool CanSweep => _stage?.Stars == 3 &&
            _app.Account.Store.Snapshot.Status?.Stamina >= _app.Config.Pve.CampaignStaminaCost;

        private void OnSweepRequested()
        {
            if (_busy || !CanSweep) return;
            string pendingKey = ReferenceKey + "_sweep_pending";
            string id = PlayerPrefs.GetString(pendingKey, string.Empty);
            if (string.IsNullOrEmpty(id))
            {
                id = _app.NewRequestId();
                PlayerPrefs.SetString(pendingKey, id);
                PlayerPrefs.Save();
            }
            Run(async () =>
            {
                _settlement = await _app.Pve.ExecuteAsync(PveCommands.CampaignSweep(id, _stageId), _token);
                PlayerPrefs.DeleteKey(pendingKey);
                PlayerPrefs.Save();
                try
                {
                    await Task.WhenAll(_app.Account.RefreshAsync(_token), _app.Inventory.RefreshAsync(_token),
                        _app.Tasks.RefreshRedPointsAsync(_token));
                }
                finally
                {
                    if (!_disposed) ShowSettlement();
                }
            });
        }

        private async Task FightAsync()
        {
            if (_formationMode != FormationMode.Pve || _stage == null || !_stage.CanEnter || CanSkipTrial || CanRecruitStarter)
                return;
            string referenceKey = ReferenceKey;
            string pendingKey = referenceKey + "_pending";
            string pendingReferenceKey = referenceKey + "_attempt";
            string id = PlayerPrefs.GetString(pendingKey, string.Empty);
            string reference = PlayerPrefs.GetString(pendingReferenceKey, string.Empty);
            if (!string.IsNullOrEmpty(id))
            {
                PveResult<CampaignBattle> recovered = null;
                try
                {
                    recovered = await _app.Pve.ReadReceiptAsync(PveCommands.CampaignFight(id, _stageId, reference: reference), _token);
                }
                catch (GameApiException error) when (error.HttpStatus == 404) { }
                if (recovered != null)
                {
                    _settlement = recovered;
                    await CompleteFightAsync(id, referenceKey, pendingKey, pendingReferenceKey);
                    return;
                }
            }

            if (_preset == null || _slots.Count == 0)
                await LoadFormationAsync();
            if (_slots.Count == 0) return;
            await SaveFormationAsync();

            if (string.IsNullOrEmpty(reference) && IsTutorialFirstClear)
                reference = (await PrepareTutorialAsync()).Reference;

            id = string.IsNullOrEmpty(id) ? _app.NewRequestId() : id;
            PlayerPrefs.SetString(pendingKey, id);
            PlayerPrefs.SetString(pendingReferenceKey, reference ?? string.Empty);
            PlayerPrefs.Save();
            _settlement = await _app.Pve.ExecuteAsync(PveCommands.CampaignFight(id, _stageId, reference: reference), _token);
            await CompleteFightAsync(id, referenceKey, pendingKey, pendingReferenceKey);
        }

        private async Task CompleteFightAsync(string id, string referenceKey, string pendingKey, string pendingReferenceKey)
        {
            _tutorialAttempt = null;
            PlayerPrefs.SetString(referenceKey, id);
            PlayerPrefs.DeleteKey(pendingKey);
            PlayerPrefs.DeleteKey(pendingReferenceKey);
            PlayerPrefs.Save();
            if (_settlement.Data.FirstClear && _settlement.Data.Stage == _stageId)
                _onStageCleared?.Invoke(_stageId);
            StartPlayback();
            await Task.WhenAll(_app.Account.RefreshAsync(_token), _app.Inventory.RefreshAsync(_token),
                _app.Tasks.RefreshRedPointsAsync(_token));
        }

        private bool IsTutorialFirstClear => _stageId == _app.Config.Pve.CampaignTutorialStage &&
            _stageId == (_app.Account.Store.Snapshot.Status?.MainClears ?? 0) + 1;

        private async Task<CampaignAttempt> PrepareTutorialAsync()
        {
            if (_tutorialAttempt?.Active == true && _tutorialAttempt.Stage == _stageId)
                return _tutorialAttempt;
            await RestoreTutorialAsync();
            if (_tutorialAttempt != null) return _tutorialAttempt;

            var started = await _app.Pve.ExecuteAsync(PveCommands.CampaignStart(_app.NewRequestId(), _stageId), _token);
            _tutorialAttempt = started.Data;
            return _tutorialAttempt;
        }

        private async Task RestoreTutorialAsync()
        {
            try
            {
                var restored = await _app.Pve.ExecuteAsync(PveCommands.CampaignResume(), _token);
                if (restored.Data.Active && restored.Data.Stage == _stageId)
                    _tutorialAttempt = restored.Data;
            }
            catch (GameApiException error) when (error.HttpStatus == 404) { }
        }

        private void OnReplayRequested() => Run(async () =>
        {
            if (_externalReport != null)
            {
                _app.Replay.Load(_externalReport.Replay, _externalReport.Presentation?.CreateInitialUnits(_externalReport.Replay));
                StartPlayback();
                return;
            }
            if (_settlement?.Data?.Trial == true && _settlement.Replay != null)
            {
                _app.Replay.Load(_settlement.Replay, _settlement.Presentation?.CreateInitialUnits(_settlement.Replay));
                StartPlayback();
                return;
            }
            string id = PlayerPrefs.GetString(ReferenceKey, string.Empty);
            if (string.IsNullOrEmpty(id)) return;
            _settlement = await _app.Pve.ReadReceiptAsync(PveCommands.CampaignFight(id, _stageId), _token);
            StartPlayback();
        });

        private string ReferenceKey => $"sanguo_campaign_receipt_{_app.Account.Store.Snapshot.Session?.Role.RoleId}_{_stageId}";

        private async void Run(Func<Task> operation)
        {
            if (_disposed || _busy) return;
            _busy = true;
            _lastOperation = operation;
            _panel.SetPending(true);
            _panel.Tutorial?.SetPending(true);
            try
            {
                await operation();
            }
            catch (OperationCanceledException) when (_token.IsCancellationRequested) { }
            catch (Exception error)
            {
                if (!_disposed && !_playing && _settlement == null)
                {
                    string message = error is GameApiException or InvalidOperationException
                        ? error.Message : "暂时无法连接游戏服务器，请重试。";
                    _panel.ShowError(message);
                }
            }
            finally
            {
                _busy = false;
                if (!_disposed)
                {
                    _panel.SetPending(false);
                    _panel.Tutorial?.SetPending(false);
                }
            }
        }

        private void Retry()
        {
            if (_lastOperation != null) Run(_lastOperation);
        }

        private void Close()
        {
            if (_busy) return;
            _statistics?.Hide();
            _statisticsState = null;
            _statisticsReplay = null;
            StopPlayback();
            if (_settlement?.Data?.Trial == true || _settlement?.Data?.Outcome == "sweep")
            {
                _settlement = null;
                ShowStage();
                return;
            }
            _externalReport = null;
            _panel.Hide();
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;
            _lifetime.Cancel();
            _lifetime.Dispose();
            _app.Replay.BattleEnded -= OnBattleEnded;
            StopPlayback();
            _statistics?.Dispose();
            _panel.Dispose();
        }
    }
}
