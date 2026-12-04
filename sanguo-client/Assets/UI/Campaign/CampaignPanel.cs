using System;
using System.Collections.Generic;
using System.Globalization;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.Campaign
{
    public enum CampaignBattleOutcome
    {
        Victory,
        Defeat,
        Draw
    }

    public enum CampaignPlaybackCommand
    {
        TogglePause,
        CycleSpeed,
        Skip
    }

    public readonly struct CampaignStageViewState
    {
        public int Number { get; }
        public string Title { get; }
        public string Description { get; }
        public string EntryCost { get; }
        public string FirstClearReward { get; }
        public int BestStars { get; }
        public bool CanChallenge { get; }
        public bool IsCleared { get; }

        public CampaignStageViewState(
            int number,
            string title,
            string description,
            string entryCost,
            string firstClearReward,
            int bestStars,
            bool canChallenge,
            bool isCleared)
        {
            Number = number;
            Title = title;
            Description = description;
            EntryCost = entryCost;
            FirstClearReward = firstClearReward;
            BestStars = bestStars;
            CanChallenge = canChallenge;
            IsCleared = isCleared;
        }
    }

    public readonly struct CampaignFormationSlot
    {
        public int Row { get; }
        public int Column { get; }
        public long GeneralInstanceId { get; }

        public CampaignFormationSlot(int row, int column, long generalInstanceId)
        {
            Row = row;
            Column = column;
            GeneralInstanceId = generalInstanceId;
        }
    }

    public readonly struct CampaignFormationHero
    {
        public long InstanceId { get; }
        public string Name { get; }
        public string Detail { get; }

        public CampaignFormationHero(long instanceId, string name, string detail)
        {
            InstanceId = instanceId;
            Name = name;
            Detail = detail;
        }
    }

    public readonly struct CampaignFormationViewState
    {
        public string Title { get; }
        public IReadOnlyList<CampaignFormationSlot> Slots { get; }
        public IReadOnlyList<CampaignFormationHero> Heroes { get; }
        public bool CanSave { get; }
        public bool CanFight { get; }

        public CampaignFormationViewState(
            string title,
            IReadOnlyList<CampaignFormationSlot> slots,
            IReadOnlyList<CampaignFormationHero> heroes,
            bool canSave,
            bool canFight)
        {
            Title = title;
            Slots = slots;
            Heroes = heroes;
            CanSave = canSave;
            CanFight = canFight;
        }
    }

    public readonly struct CampaignPlaybackViewState
    {
        public string Title { get; }
        public int ElapsedSeconds { get; }
        public int DurationSeconds { get; }
        public bool IsPaused { get; }
        public string SpeedText { get; }
        public bool CanSkip { get; }

        public CampaignPlaybackViewState(
            string title,
            int elapsedSeconds,
            int durationSeconds,
            bool isPaused,
            string speedText,
            bool canSkip)
        {
            Title = title;
            ElapsedSeconds = elapsedSeconds;
            DurationSeconds = durationSeconds;
            IsPaused = isPaused;
            SpeedText = speedText;
            CanSkip = canSkip;
        }
    }

    public readonly struct CampaignRewardViewData
    {
        public string Label { get; }
        public long Amount { get; }

        public CampaignRewardViewData(string label, long amount)
        {
            Label = label;
            Amount = amount;
        }
    }

    public readonly struct CampaignSettlementViewState
    {
        public string Title { get; }
        public CampaignBattleOutcome Outcome { get; }
        public string Details { get; }
        public IReadOnlyList<CampaignRewardViewData> Rewards { get; }
        public bool CanReplay { get; }

        public CampaignSettlementViewState(
            string title,
            CampaignBattleOutcome outcome,
            string details,
            IReadOnlyList<CampaignRewardViewData> rewards,
            bool canReplay)
        {
            Title = title;
            Outcome = outcome;
            Details = details;
            Rewards = rewards;
            CanReplay = canReplay;
        }
    }

    public sealed class CampaignPanel : IDisposable
    {
        private const string TemplateResourcePath = "SanguoCampaignPanel";
        private const string ClassHidden = "campaign-hidden";
        private const string ClassSlot = "campaign-slot";
        private const string ClassSlotSelected = "campaign-slot--selected";
        private const string ClassHero = "campaign-hero";
        private const string ClassReward = "campaign-reward";
        private const string ClassSettlementArtVictory = "campaign-settlement-art--victory";
        private const string ClassMarker = "campaign-marker";
        private const string ClassMarkerEnemy = "campaign-marker--enemy";
        private const string ClassMarkerName = "campaign-marker__name";
        private const string ClassMarkerHp = "campaign-marker__hp";

        private enum PageKind { Hidden, Stage, Formation, Playback, Settlement, Loading, Error }

        private sealed class UnitMarker
        {
            public VisualElement Root;
            public Label NameLabel;
            public Label HpLabel;
            public string LastName;
            public int LastSide = -1;
            public bool HasHp;
            public double LastHp;
            public bool LastVisible;
            public float LastTx = float.NaN;
            public float LastTy = float.NaN;
        }

        private readonly TemplateContainer _templateRoot;
        private readonly VisualElement _campaignRoot, _campaignScrim, _modalFrame;
        private readonly VisualElement _stagePage, _formationPage, _formationSlots;
        private readonly VisualElement _settlementPage, _settlementArt, _settlementRewards;
        private readonly VisualElement _loadingPage, _errorPage, _onboardingActions;
        private readonly VisualElement _playbackPage, _playbackField, _playbackUnits;
        private readonly ScrollView _formationHeroes;
        private readonly Label _panelTitle, _pendingLabel;
        private readonly Label _stageNumber, _stageDescription, _stageCost, _stageReward, _stageStars, _stageStatus;
        private readonly Label _formationHint, _settlementOutcome, _settlementDetails;
        private readonly Label _loadingLabel, _errorLabel, _playbackTitle, _playbackElapsed;
        private readonly Button _closeButton, _formationButton, _stageReplayButton, _stageSweepButton;
        private readonly Button _removeHeroButton, _saveFormationButton, _fightButton;
        private readonly VisualElement _statisticsHost;
        private readonly Button _replayButton, _statisticsButton, _retryButton, _skipTrialButton, _recruitStarterButton;
        private readonly Button _trialButton, _guidedTenButton, _igniteButton;
        private readonly Button _pauseButton, _speedButton, _skipButton, _playbackCloseButton;
        private readonly ProgressBar _playbackProgress;

        private readonly List<(Button Button, int Row, int Column)> _slotButtons = new List<(Button, int, int)>();
        private readonly List<(Button Button, long HeroId)> _heroButtons = new List<(Button, long)>();
        private readonly Dictionary<long, string> _heroNames = new Dictionary<long, string>();
        private readonly HashSet<long> _assignedHeroIds = new HashSet<long>();
        private readonly List<UnitMarker> _unitMarkers = new List<UnitMarker>();

        private PageKind _page = PageKind.Hidden;
        private bool _disposed;
        private bool _isPending;
        private bool _canSkipTrial;
        private bool _canRecruitStarter;
        private bool _canTrial;
        private bool _canGuidedTen;
        private bool _canIgnite;
        private bool _stageReplayAvailable;
        private bool _stageSweepAvailable;

        private CampaignStageViewState _stageState;
        private CampaignFormationViewState _formationState;
        private CampaignSettlementViewState _settlementState;
        private CampaignPlaybackViewState _playbackState;

        private bool _hasSelectedSlot;
        private int _selectedRow;
        private int _selectedColumn;
        private bool _hasLastDispatch;
        private int _lastDispatchRow;
        private int _lastDispatchCol;
        private long _lastDispatchHeroId;

        private bool _hasPlaybackValues;
        private string _lastPlaybackTitle;
        private int _lastPlaybackElapsed = -1;
        private int _lastPlaybackDuration = -1;
        private bool _lastPlaybackPaused;
        private string _lastPlaybackSpeed;
        private bool _lastPlaybackCanSkip;

        public VisualElement PlaybackField => _playbackField;
        public VisualElement StatisticsHost => _statisticsHost;

        public event Action FormationRequested;
        public event Action FightRequested;
        public event Action SaveFormationRequested;
        public event Action ReplayRequested;
        public event Action StatisticsRequested;
        public event Action SweepRequested;
        public event Action RetryRequested;
        public event Action CloseRequested;
        public event Action SkipTrialRequested;
        public event Action RecruitStarterRequested;
        public event Action TrialRequested;
        public event Action GuidedTenRequested;
        public event Action IgniteRequested;
        internal CampaignTutorialPanel Tutorial { get; }
        public event Action<int, int, long> SlotAssignmentRequested;
        public event Action<CampaignPlaybackCommand> PlaybackControlRequested;

        public static CampaignPanel TryMount(VisualElement host)
        {
            if (host == null)
            {
                return null;
            }

            VisualTreeAsset template = Resources.Load<VisualTreeAsset>(TemplateResourcePath);
            if (template == null)
            {
                return null;
            }

            TemplateContainer templateRoot = template.Instantiate();
            if (templateRoot == null)
            {
                return null;
            }

            templateRoot.style.position = Position.Absolute;
            templateRoot.style.left = 0f;
            templateRoot.style.top = 0f;
            templateRoot.style.right = 0f;
            templateRoot.style.bottom = 0f;
            templateRoot.pickingMode = PickingMode.Ignore;
            SetHidden(templateRoot, true);

            CampaignPanel panel = new CampaignPanel(templateRoot);
            host.Add(templateRoot);
            return panel;
        }

        private CampaignPanel(TemplateContainer templateRoot)
        {
            _templateRoot = templateRoot;
            _campaignRoot = templateRoot.Q<VisualElement>("campaignRoot");
            _campaignScrim = templateRoot.Q<VisualElement>("campaignScrim");
            _modalFrame = templateRoot.Q<VisualElement>("modalFrame");
            _stagePage = templateRoot.Q<VisualElement>("stagePage");
            _formationPage = templateRoot.Q<VisualElement>("formationPage");
            _formationSlots = templateRoot.Q<VisualElement>("formationSlots");
            _settlementPage = templateRoot.Q<VisualElement>("settlementPage");
            _settlementArt = templateRoot.Q<VisualElement>("settlementArt");
            _settlementRewards = templateRoot.Q<VisualElement>("settlementRewards");
            _loadingPage = templateRoot.Q<VisualElement>("loadingPage");
            _errorPage = templateRoot.Q<VisualElement>("errorPage");
            _onboardingActions = templateRoot.Q<VisualElement>("onboardingActions");
            Tutorial = CampaignTutorialPanel.TryMount(_modalFrame);
            _playbackPage = templateRoot.Q<VisualElement>("playbackPage");
            _playbackField = templateRoot.Q<VisualElement>("playbackField");
            _playbackUnits = _playbackField?.Q<VisualElement>("playbackUnits") ?? templateRoot.Q<VisualElement>("playbackUnits");
            _formationHeroes = templateRoot.Q<ScrollView>("formationHeroes");

            _panelTitle = templateRoot.Q<Label>("panelTitle");
            _pendingLabel = templateRoot.Q<Label>("pendingLabel");
            _stageNumber = templateRoot.Q<Label>("stageNumber");
            _stageDescription = templateRoot.Q<Label>("stageDescription");
            _stageCost = templateRoot.Q<Label>("stageCost");
            _stageReward = templateRoot.Q<Label>("stageReward");
            _stageStars = templateRoot.Q<Label>("stageStars");
            _stageStatus = templateRoot.Q<Label>("stageStatus");
            _formationHint = templateRoot.Q<Label>("formationHint");
            _settlementOutcome = templateRoot.Q<Label>("settlementOutcome");
            _settlementDetails = templateRoot.Q<Label>("settlementDetails");
            _loadingLabel = templateRoot.Q<Label>("loadingLabel");
            _errorLabel = templateRoot.Q<Label>("errorLabel");
            _playbackTitle = templateRoot.Q<Label>("playbackTitle");
            _playbackElapsed = templateRoot.Q<Label>("playbackElapsed");

            _closeButton = templateRoot.Q<Button>("closeButton");
            _formationButton = templateRoot.Q<Button>("formationButton");
            _stageReplayButton = templateRoot.Q<Button>("stageReplayButton");
            _stageSweepButton = templateRoot.Q<Button>("stageSweepButton");
            _removeHeroButton = templateRoot.Q<Button>("removeHeroButton");
            _saveFormationButton = templateRoot.Q<Button>("saveFormationButton");
            _fightButton = templateRoot.Q<Button>("fightButton");
            _replayButton = templateRoot.Q<Button>("replayButton");
            _statisticsButton = templateRoot.Q<Button>("battleStatisticsButton");
            _statisticsHost = templateRoot.Q<VisualElement>("battleStatisticsHost");
            _retryButton = templateRoot.Q<Button>("retryButton");
            _skipTrialButton = templateRoot.Q<Button>("skipTrialButton");
            _recruitStarterButton = templateRoot.Q<Button>("recruitStarterButton");
            _trialButton = templateRoot.Q<Button>("trialButton");
            _guidedTenButton = templateRoot.Q<Button>("guidedTenButton");
            _igniteButton = templateRoot.Q<Button>("igniteButton");
            _pauseButton = templateRoot.Q<Button>("pauseButton");
            _speedButton = templateRoot.Q<Button>("speedButton");
            _skipButton = templateRoot.Q<Button>("skipButton");
            _playbackCloseButton = templateRoot.Q<Button>("playbackCloseButton");
            _playbackProgress = templateRoot.Q<ProgressBar>("playbackProgress");

            BindButtons(true);
            SetHidden(_pendingLabel, true);
            SetHidden(_stageReplayButton, true);
            SetHidden(_stageSweepButton, true);
            SetHidden(_onboardingActions, true);
            SetPage(PageKind.Hidden);
        }

        public void ShowStage(CampaignStageViewState state)
        {
            if (_disposed)
            {
                return;
            }

            _stageState = state;
            SetText(_panelTitle, string.IsNullOrEmpty(state.Title) ? $"第{state.Number}关" : state.Title);
            SetText(_stageNumber, $"第{state.Number}关");
            SetText(_stageDescription, state.Description ?? string.Empty);
            SetText(_stageCost, string.IsNullOrEmpty(state.EntryCost) ? "消耗待确认" : state.EntryCost);
            SetText(_stageReward, FormatFirstClearReward(state.FirstClearReward, state.IsCleared));
            SetText(_stageStars, $"星级：{Math.Max(0, state.BestStars)}/3");
            SetText(_stageStatus, !state.CanChallenge ? "未解锁" : (state.IsCleared ? "已通关" : "可挑战"));

            SetPage(PageKind.Stage);
            ApplyInteractiveState();
        }

        public void ShowFormation(CampaignFormationViewState state)
        {
            if (_disposed)
            {
                return;
            }

            _formationState = state;
            _hasLastDispatch = false;
            SetText(_panelTitle, string.IsNullOrEmpty(state.Title) ? "布阵" : state.Title);

            RebuildFormationCaches(state);
            PreserveOrClearSelection(state.Slots);
            RebuildFormationSlots(state.Slots);
            RebuildFormationHeroes(state.Heroes);
            UpdateFormationSelectionVisuals();

            SetPage(PageKind.Formation);
            ApplyInteractiveState();
        }

        public void ShowPlayback(CampaignPlaybackViewState state)
        {
            if (_disposed)
            {
                return;
            }

            _playbackState = state;
            if (_page != PageKind.Playback)
            {
                SetPage(PageKind.Playback);
            }

            string title = string.IsNullOrEmpty(state.Title) ? "战斗回放" : state.Title;
            int elapsed = Math.Max(0, state.ElapsedSeconds);
            int duration = Math.Max(0, state.DurationSeconds);
            string speed = string.IsNullOrEmpty(state.SpeedText) ? "1x" : state.SpeedText;

            if (!_hasPlaybackValues || !string.Equals(_lastPlaybackTitle, title, StringComparison.Ordinal))
            {
                _lastPlaybackTitle = title;
                SetText(_playbackTitle, title);
            }

            if (!_hasPlaybackValues || _lastPlaybackElapsed != elapsed || _lastPlaybackDuration != duration)
            {
                _lastPlaybackElapsed = elapsed;
                _lastPlaybackDuration = duration;
                SetText(_playbackElapsed, FormatDuration(elapsed, duration));
                if (_playbackProgress != null)
                {
                    _playbackProgress.lowValue = 0f;
                    _playbackProgress.highValue = duration > 0 ? duration : 1f;
                    _playbackProgress.value = duration > 0 ? Mathf.Clamp(elapsed, 0, duration) : 0f;
                }
            }

            if (!_hasPlaybackValues || _lastPlaybackPaused != state.IsPaused)
            {
                _lastPlaybackPaused = state.IsPaused;
                if (_pauseButton != null)
                {
                    _pauseButton.text = state.IsPaused ? "继续" : "暂停";
                }
            }

            if (!_hasPlaybackValues || !string.Equals(_lastPlaybackSpeed, speed, StringComparison.Ordinal))
            {
                _lastPlaybackSpeed = speed;
                if (_speedButton != null)
                {
                    _speedButton.text = speed;
                }
            }

            if (!_hasPlaybackValues || _lastPlaybackCanSkip != state.CanSkip)
            {
                _lastPlaybackCanSkip = state.CanSkip;
                _skipButton?.SetEnabled(!_isPending && state.CanSkip);
            }

            if (!_hasPlaybackValues)
            {
                _hasPlaybackValues = true;
                ApplyInteractiveState();
            }
        }

        public void ShowSettlement(CampaignSettlementViewState state)
        {
            if (_disposed)
            {
                return;
            }

            _settlementState = state;
            SetText(_panelTitle, string.IsNullOrEmpty(state.Title) ? "战斗结算" : state.Title);
            SetText(_settlementOutcome, state.Outcome == CampaignBattleOutcome.Victory
                ? "胜利"
                : (state.Outcome == CampaignBattleOutcome.Defeat
                    ? "战败"
                    : (state.Outcome == CampaignBattleOutcome.Draw ? "平局" : "战斗结束")));
            SetText(_settlementDetails, state.Details ?? string.Empty);
            _settlementArt?.EnableInClassList(ClassSettlementArtVictory, state.Outcome == CampaignBattleOutcome.Victory);

            if (_settlementRewards != null)
            {
                _settlementRewards.Clear();
                if (state.Rewards != null && state.Rewards.Count > 0)
                {
                    for (int i = 0; i < state.Rewards.Count; i++)
                    {
                        CampaignRewardViewData reward = state.Rewards[i];
                        Label label = new Label(string.IsNullOrEmpty(reward.Label)
                            ? reward.Amount.ToString(CultureInfo.InvariantCulture)
                            : $"{reward.Label} x{reward.Amount.ToString(CultureInfo.InvariantCulture)}");
                        label.AddToClassList(ClassReward);
                        _settlementRewards.Add(label);
                    }
                }
                else
                {
                    Label emptyLabel = new Label("本场未获得奖励");
                    emptyLabel.AddToClassList(ClassReward);
                    emptyLabel.style.opacity = 0.65f;
                    _settlementRewards.Add(emptyLabel);
                }
            }

            SetPage(PageKind.Settlement);
            ApplyInteractiveState();
        }

        public void ShowLoading(string message)
        {
            if (_disposed)
            {
                return;
            }

            SetText(_panelTitle, "加载中");
            SetText(_loadingLabel, string.IsNullOrEmpty(message) ? "正在加载..." : message);
            SetPage(PageKind.Loading);
            ApplyInteractiveState();
        }

        public void ShowError(string message)
        {
            if (_disposed)
            {
                return;
            }

            SetText(_panelTitle, "错误");
            SetText(_errorLabel, string.IsNullOrEmpty(message) ? "发生错误，请稍后重试。" : message);
            SetPage(PageKind.Error);
            ApplyInteractiveState();
        }

        public void SetPending(bool isPending, string message = null)
        {
            if (_disposed)
            {
                return;
            }

            _isPending = isPending;
            if (!isPending)
            {
                _hasLastDispatch = false;
            }

            SetHidden(_pendingLabel, !isPending);
            SetText(_pendingLabel, isPending ? (string.IsNullOrWhiteSpace(message) ? "处理中..." : message) : string.Empty);
            ApplyInteractiveState();
        }

        public void SetOnboardingActions(bool canSkipTrial, bool canRecruitStarter)
        {
            if (_disposed)
            {
                return;
            }

            _canSkipTrial = canSkipTrial;
            _canRecruitStarter = canRecruitStarter;
            RefreshOnboarding();
        }

        public void SetTutorialActions(bool canTrial, bool canGuidedTen, bool canIgnite)
        {
            if (_disposed)
            {
                return;
            }

            _canTrial = canTrial;
            _canGuidedTen = canGuidedTen;
            _canIgnite = canIgnite;
            RefreshOnboarding();
        }

        public void SetStageReplayAvailable(bool available)
        {
            if (_disposed)
            {
                return;
            }

            _stageReplayAvailable = available;
            SetHidden(_stageReplayButton, !available);
            _stageReplayButton?.SetEnabled(!_isPending && available);
        }

        public void SetStageSweepAvailable(bool available)
        {
            if (_disposed)
            {
                return;
            }

            _stageSweepAvailable = available;
            ApplyStageSweepState();
        }

        public void ShowUnitFrame(int index, string name, int side, bool visible, float normalizedX, float normalizedY, double hp)
        {
            if (_disposed || index < 0 || _playbackUnits == null)
            {
                return;
            }

            UnitMarker marker = index < _unitMarkers.Count ? _unitMarkers[index] : null;
            if (marker == null)
            {
                if (!visible)
                {
                    return;
                }

                while (_unitMarkers.Count <= index)
                {
                    _unitMarkers.Add(null);
                }

                marker = CreateUnitMarker();
                _unitMarkers[index] = marker;
                _playbackUnits.Add(marker.Root);
            }

            if (!visible)
            {
                if (marker.LastVisible)
                {
                    marker.Root.style.visibility = Visibility.Hidden;
                    marker.LastVisible = false;
                }

                return;
            }

            if (!marker.LastVisible)
            {
                marker.Root.style.visibility = Visibility.Visible;
                marker.LastVisible = true;
            }

            if (marker.LastSide != side)
            {
                marker.LastSide = side;
                marker.Root.EnableInClassList(ClassMarkerEnemy, side == 1);
            }

            string resolvedName = name ?? string.Empty;
            if (!string.Equals(marker.LastName, resolvedName, StringComparison.Ordinal))
            {
                marker.LastName = resolvedName;
                marker.NameLabel.text = resolvedName;
            }

            if (!marker.HasHp || !hp.Equals(marker.LastHp))
            {
                marker.HasHp = true;
                marker.LastHp = hp;
                marker.HpLabel.text = hp.ToString(CultureInfo.InvariantCulture);
            }

            float nx = float.IsNaN(normalizedX) ? 0f : Mathf.Clamp01(normalizedX);
            float ny = float.IsNaN(normalizedY) ? 0f : Mathf.Clamp01(normalizedY);
            Rect rect = _playbackField != null ? _playbackField.contentRect : Rect.zero;
            float fieldWidth = !float.IsNaN(rect.width) && rect.width > 0f ? rect.width : 0f;
            float fieldHeight = !float.IsNaN(rect.height) && rect.height > 0f ? rect.height : 0f;
            float markerWidth = marker.Root.resolvedStyle.width;
            if (float.IsNaN(markerWidth) || markerWidth <= 0f)
            {
                markerWidth = marker.Root.layout.width;
                if (float.IsNaN(markerWidth) || markerWidth < 0f)
                {
                    markerWidth = 0f;
                }
            }

            float tx = nx * fieldWidth - 0.5f * markerWidth;
            float ty = ny * fieldHeight;
            if (tx != marker.LastTx || ty != marker.LastTy)
            {
                marker.LastTx = tx;
                marker.LastTy = ty;
                marker.Root.style.translate = new Translate(new Length(tx, LengthUnit.Pixel), new Length(ty, LengthUnit.Pixel));
            }
        }

        public void ClearUnits()
        {
            if (_disposed)
            {
                return;
            }

            for (int i = 0; i < _unitMarkers.Count; i++)
            {
                UnitMarker marker = _unitMarkers[i];
                if (marker != null && marker.LastVisible)
                {
                    marker.Root.style.visibility = Visibility.Hidden;
                    marker.LastVisible = false;
                }
            }
        }

        public void Hide()
        {
            if (_disposed)
            {
                return;
            }

            SetPage(PageKind.Hidden);
        }

        public void Dispose()
        {
            if (_disposed)
            {
                return;
            }

            _disposed = true;
            BindButtons(false);
            FormationRequested = null;
            FightRequested = null;
            SaveFormationRequested = null;
            ReplayRequested = null;
            SweepRequested = null;
            RetryRequested = null;
            CloseRequested = null;
            SkipTrialRequested = null;
            RecruitStarterRequested = null;
            TrialRequested = null;
            GuidedTenRequested = null;
            IgniteRequested = null;
            Tutorial?.Dispose();
            SlotAssignmentRequested = null;
            PlaybackControlRequested = null;
            _slotButtons.Clear();
            _heroButtons.Clear();
            _heroNames.Clear();
            _assignedHeroIds.Clear();
            _unitMarkers.Clear();
            _templateRoot.RemoveFromHierarchy();
        }

        private void SetPage(PageKind page)
        {
            bool pageChanged = _page != page;
            _page = page;

            bool isHidden = page == PageKind.Hidden;
            if (pageChanged && !isHidden) _templateRoot.BringToFront();
            bool isPlayback = page == PageKind.Playback;
            bool isModal = !isHidden && !isPlayback;

            SetHidden(_templateRoot, isHidden);
            SetHidden(_campaignRoot, isHidden);
            SetHidden(_campaignScrim, !isModal);
            SetHidden(_modalFrame, !isModal);
            SetHidden(_playbackPage, !isPlayback);
            SetHidden(_playbackField, !isPlayback);

            SetHidden(_stagePage, page != PageKind.Stage);
            SetHidden(_formationPage, page != PageKind.Formation);
            SetHidden(_settlementPage, page != PageKind.Settlement);
            SetHidden(_loadingPage, page != PageKind.Loading);
            SetHidden(_errorPage, page != PageKind.Error);
            if (page is not (PageKind.Stage or PageKind.Formation)) Tutorial?.Hide();

            RefreshOnboarding();

            if (pageChanged && !isHidden)
            {
                FocusPageDefault(page);
            }
        }

        private void FocusPageDefault(PageKind page)
        {
            VisualElement target = null;
            switch (page)
            {
                case PageKind.Stage:
                    target = _stageState.CanChallenge && !_isPending ? _formationButton : (_stageReplayAvailable && !_isPending ? _stageReplayButton : _closeButton);
                    break;
                case PageKind.Formation:
                    target = _formationState.CanFight && !_isPending ? _fightButton : (_formationState.CanSave && !_isPending ? _saveFormationButton : _closeButton);
                    break;
                case PageKind.Settlement:
                    target = _settlementState.CanReplay && !_isPending ? _replayButton : _closeButton;
                    break;
                case PageKind.Loading:
                    target = _closeButton;
                    break;
                case PageKind.Error:
                    target = !_isPending ? _retryButton : _closeButton;
                    break;
                case PageKind.Playback:
                    target = !_isPending ? _pauseButton : _playbackCloseButton;
                    break;
            }

            target?.Focus();
        }

        private bool IsStageSweepExposed()
        {
            return _page == PageKind.Stage && _stageSweepAvailable && _stageState.BestStars >= 3;
        }

        private void ApplyStageSweepState()
        {
            bool exposed = IsStageSweepExposed();
            SetHidden(_stageSweepButton, !exposed);
            _stageSweepButton?.SetEnabled(!_isPending && exposed);
        }

        private void ApplyInteractiveState()
        {
            _formationButton?.SetEnabled(!_isPending && _stageState.CanChallenge);
            SetHidden(_stageReplayButton, !_stageReplayAvailable);
            _stageReplayButton?.SetEnabled(!_isPending && _stageReplayAvailable);
            ApplyStageSweepState();

            _saveFormationButton?.SetEnabled(!_isPending && _formationState.CanSave);
            _fightButton?.SetEnabled(!_isPending && _formationState.CanFight);
            _replayButton?.SetEnabled(!_isPending && _settlementState.CanReplay);
            _statisticsButton?.SetEnabled(!_isPending && _settlementState.CanReplay);
            _retryButton?.SetEnabled(!_isPending);
            _pauseButton?.SetEnabled(!_isPending);
            _speedButton?.SetEnabled(!_isPending);
            _skipButton?.SetEnabled(!_isPending && _playbackState.CanSkip);

            UpdateFormationInteractiveState();
            RefreshOnboarding();
        }

        private void RefreshOnboarding()
        {
            bool onboardingContext = IsOnboardingContext();
            bool tutorialContext = IsTutorialActionContext();
            bool showSkip = onboardingContext && _canSkipTrial;
            bool showRecruit = onboardingContext && _canRecruitStarter;
            bool showTrial = onboardingContext && _canTrial;
            bool showGuidedTen = tutorialContext && _canGuidedTen;
            bool showIgnite = tutorialContext && _canIgnite;

            SetHidden(_onboardingActions, !(showSkip || showRecruit || showTrial || showGuidedTen || showIgnite));
            SetHidden(_skipTrialButton, !showSkip);
            SetHidden(_recruitStarterButton, !showRecruit);
            SetHidden(_trialButton, !showTrial);
            SetHidden(_guidedTenButton, !showGuidedTen);
            SetHidden(_igniteButton, !showIgnite);
            _skipTrialButton?.SetEnabled(!_isPending && showSkip);
            _recruitStarterButton?.SetEnabled(!_isPending && showRecruit);
            _trialButton?.SetEnabled(!_isPending && showTrial);
            _guidedTenButton?.SetEnabled(!_isPending && showGuidedTen);
            _igniteButton?.SetEnabled(!_isPending && showIgnite);
        }

        private bool IsTutorialActionContext()
        {
            if (_page == PageKind.Stage)
            {
                return true;
            }

            if (_page == PageKind.Formation)
            {
                return _formationState.Heroes != null && _formationState.Heroes.Count > 0;
            }

            return false;
        }

        private bool IsOnboardingContext()
        {
            if (_page == PageKind.Stage)
            {
                return true;
            }

            if (_page == PageKind.Formation)
            {
                return _formationState.Heroes == null || _formationState.Heroes.Count == 0;
            }

            return false;
        }

        private void RebuildFormationCaches(CampaignFormationViewState state)
        {
            _heroNames.Clear();
            _assignedHeroIds.Clear();

            if (state.Heroes != null)
            {
                for (int i = 0; i < state.Heroes.Count; i++)
                {
                    CampaignFormationHero hero = state.Heroes[i];
                    _heroNames[hero.InstanceId] = string.IsNullOrEmpty(hero.Name)
                        ? $"#{hero.InstanceId.ToString(CultureInfo.InvariantCulture)}"
                        : hero.Name;
                }
            }

            if (state.Slots != null)
            {
                for (int i = 0; i < state.Slots.Count; i++)
                {
                    long generalId = state.Slots[i].GeneralInstanceId;
                    if (generalId > 0)
                    {
                        _assignedHeroIds.Add(generalId);
                    }
                }
            }
        }

        private void PreserveOrClearSelection(IReadOnlyList<CampaignFormationSlot> slots)
        {
            if (!_hasSelectedSlot || slots == null)
            {
                _hasSelectedSlot = false;
                return;
            }

            for (int i = 0; i < slots.Count; i++)
            {
                if (slots[i].Row == _selectedRow && slots[i].Column == _selectedColumn)
                {
                    return;
                }
            }

            _hasSelectedSlot = false;
        }

        private void RebuildFormationSlots(IReadOnlyList<CampaignFormationSlot> slots)
        {
            _slotButtons.Clear();
            if (_formationSlots == null)
            {
                return;
            }

            _formationSlots.Clear();
            if (slots == null)
            {
                return;
            }

            for (int i = 0; i < slots.Count; i++)
            {
                CampaignFormationSlot slot = slots[i];
                int row = slot.Row;
                int col = slot.Column;
                string occupant = slot.GeneralInstanceId > 0 ? ResolveHeroName(slot.GeneralInstanceId) : "空位";
                Button button = new Button(() => OnSlotSelected(row, col))
                {
                    text = $"({row},{col}) {occupant}"
                };
                button.AddToClassList(ClassSlot);
                _formationSlots.Add(button);
                _slotButtons.Add((button, row, col));
            }
        }

        private void RebuildFormationHeroes(IReadOnlyList<CampaignFormationHero> heroes)
        {
            _heroButtons.Clear();
            if (_formationHeroes == null)
            {
                return;
            }

            _formationHeroes.Clear();
            if (heroes == null)
            {
                return;
            }

            for (int i = 0; i < heroes.Count; i++)
            {
                CampaignFormationHero hero = heroes[i];
                long heroId = hero.InstanceId;
                string name = string.IsNullOrEmpty(hero.Name) ? $"#{heroId.ToString(CultureInfo.InvariantCulture)}" : hero.Name;
                string label = string.IsNullOrEmpty(hero.Detail) ? name : $"{name} - {hero.Detail}";
                if (_assignedHeroIds.Contains(heroId))
                {
                    label += " [已上阵]";
                }

                Button button = new Button(() => OnHeroClicked(heroId)) { text = label };
                button.AddToClassList(ClassHero);
                _formationHeroes.Add(button);
                _heroButtons.Add((button, heroId));
            }
        }

        private void OnSlotSelected(int row, int col)
        {
            if (_disposed || _isPending || _page != PageKind.Formation)
            {
                return;
            }

            if (_hasSelectedSlot && _selectedRow == row && _selectedColumn == col)
            {
                return;
            }

            _hasSelectedSlot = true;
            _selectedRow = row;
            _selectedColumn = col;
            _hasLastDispatch = false;
            UpdateFormationSelectionVisuals();
            UpdateFormationInteractiveState();
        }

        private void OnHeroClicked(long heroId)
        {
            if (_disposed || _isPending || _page != PageKind.Formation || !_hasSelectedSlot || heroId <= 0)
            {
                return;
            }

            if (_assignedHeroIds.Contains(heroId))
            {
                return;
            }

            DispatchSlotAssignment(_selectedRow, _selectedColumn, heroId);
        }

        private void DispatchSlotAssignment(int row, int col, long heroId)
        {
            if (_hasLastDispatch && _lastDispatchRow == row && _lastDispatchCol == col && _lastDispatchHeroId == heroId)
            {
                return;
            }

            _hasLastDispatch = true;
            _lastDispatchRow = row;
            _lastDispatchCol = col;
            _lastDispatchHeroId = heroId;
            SlotAssignmentRequested?.Invoke(row, col, heroId);
        }

        private void UpdateFormationSelectionVisuals()
        {
            for (int i = 0; i < _slotButtons.Count; i++)
            {
                var entry = _slotButtons[i];
                bool selected = _hasSelectedSlot && entry.Row == _selectedRow && entry.Column == _selectedColumn;
                entry.Button.EnableInClassList(ClassSlotSelected, selected);
            }

            if (_formationState.Heroes == null || _formationState.Heroes.Count == 0)
            {
                SetText(_formationHint, "暂无可用武将，请先招募初始武将后再布阵。");
            }
            else if (!TryGetSelectedSlot(out CampaignFormationSlot slot))
            {
                SetText(_formationHint, "请先选择阵位，再指派或卸下武将。");
            }
            else if (slot.GeneralInstanceId > 0)
            {
                SetText(_formationHint, $"阵位 ({slot.Row},{slot.Column})：{ResolveHeroName(slot.GeneralInstanceId)}。可卸下武将或选择其他阵位。");
            }
            else
            {
                SetText(_formationHint, $"已选阵位 ({slot.Row},{slot.Column})，请选择一名未上阵的武将。");
            }
        }

        private void UpdateFormationInteractiveState()
        {
            bool hasSelectedOccupied = TryGetSelectedSlot(out CampaignFormationSlot selectedSlot) && selectedSlot.GeneralInstanceId > 0;
            _removeHeroButton?.SetEnabled(!_isPending && hasSelectedOccupied);

            for (int i = 0; i < _slotButtons.Count; i++)
            {
                _slotButtons[i].Button.SetEnabled(!_isPending);
            }

            for (int i = 0; i < _heroButtons.Count; i++)
            {
                var entry = _heroButtons[i];
                bool canAssign = !_isPending && _hasSelectedSlot && entry.HeroId > 0 && !_assignedHeroIds.Contains(entry.HeroId);
                entry.Button.SetEnabled(canAssign);
            }
        }

        private bool TryGetSelectedSlot(out CampaignFormationSlot selectedSlot)
        {
            selectedSlot = default;
            if (!_hasSelectedSlot || _formationState.Slots == null)
            {
                return false;
            }

            for (int i = 0; i < _formationState.Slots.Count; i++)
            {
                CampaignFormationSlot slot = _formationState.Slots[i];
                if (slot.Row == _selectedRow && slot.Column == _selectedColumn)
                {
                    selectedSlot = slot;
                    return true;
                }
            }

            return false;
        }

        private string ResolveHeroName(long generalInstanceId)
        {
            return _heroNames.TryGetValue(generalInstanceId, out string name)
                ? name
                : $"#{generalInstanceId.ToString(CultureInfo.InvariantCulture)}";
        }

        private UnitMarker CreateUnitMarker()
        {
            VisualElement root = new VisualElement { pickingMode = PickingMode.Ignore };
            root.AddToClassList(ClassMarker);
            root.style.position = Position.Absolute;
            root.style.left = 0f;
            root.style.top = 0f;
            root.style.visibility = Visibility.Visible;

            Label nameLabel = new Label { pickingMode = PickingMode.Ignore };
            nameLabel.AddToClassList(ClassMarkerName);

            Label hpLabel = new Label { pickingMode = PickingMode.Ignore };
            hpLabel.AddToClassList(ClassMarkerHp);

            root.Add(nameLabel);
            root.Add(hpLabel);

            return new UnitMarker
            {
                Root = root,
                NameLabel = nameLabel,
                HpLabel = hpLabel,
                LastVisible = true
            };
        }

        private void BindButtons(bool bind)
        {
            Bind(_closeButton, OnCloseClicked, bind);
            Bind(_formationButton, OnFormationClicked, bind);
            Bind(_stageReplayButton, OnStageReplayClicked, bind);
            Bind(_stageSweepButton, OnStageSweepClicked, bind);
            Bind(_removeHeroButton, OnRemoveHeroClicked, bind);
            Bind(_saveFormationButton, OnSaveFormationClicked, bind);
            Bind(_fightButton, OnFightClicked, bind);
            Bind(_replayButton, OnSettlementReplayClicked, bind);
            Bind(_statisticsButton, OnSettlementStatisticsClicked, bind);
            Bind(_retryButton, OnRetryClicked, bind);
            Bind(_skipTrialButton, OnSkipTrialClicked, bind);
            Bind(_recruitStarterButton, OnRecruitStarterClicked, bind);
            Bind(_trialButton, OnTrialClicked, bind);
            Bind(_guidedTenButton, OnGuidedTenClicked, bind);
            Bind(_igniteButton, OnIgniteClicked, bind);
            Bind(_pauseButton, OnPauseClicked, bind);
            Bind(_speedButton, OnSpeedClicked, bind);
            Bind(_skipButton, OnSkipClicked, bind);
            Bind(_playbackCloseButton, OnPlaybackCloseClicked, bind);
        }

        private static void Bind(Button button, Action handler, bool bind)
        {
            if (button == null)
            {
                return;
            }

            if (bind)
            {
                button.clicked += handler;
            }
            else
            {
                button.clicked -= handler;
            }
        }

        private void OnCloseClicked()
        {
            if (!_disposed && _page != PageKind.Hidden && _page != PageKind.Playback)
            {
                CloseRequested?.Invoke();
            }
        }

        private void OnFormationClicked()
        {
            if (!_disposed && !_isPending && _page == PageKind.Stage && _stageState.CanChallenge)
            {
                FormationRequested?.Invoke();
            }
        }

        private void OnStageReplayClicked()
        {
            if (!_disposed && !_isPending && _page == PageKind.Stage && _stageReplayAvailable)
            {
                ReplayRequested?.Invoke();
            }
        }

        private void OnStageSweepClicked()
        {
            if (!_disposed && !_isPending && IsStageSweepExposed())
            {
                SweepRequested?.Invoke();
            }
        }

        private void OnRemoveHeroClicked()
        {
            if (_disposed || _isPending || _page != PageKind.Formation)
            {
                return;
            }

            if (TryGetSelectedSlot(out CampaignFormationSlot slot) && slot.GeneralInstanceId > 0)
            {
                DispatchSlotAssignment(slot.Row, slot.Column, 0L);
            }
        }

        private void OnSaveFormationClicked()
        {
            if (!_disposed && !_isPending && _page == PageKind.Formation && _formationState.CanSave)
            {
                SaveFormationRequested?.Invoke();
            }
        }

        private void OnFightClicked()
        {
            if (!_disposed && !_isPending && _page == PageKind.Formation && _formationState.CanFight)
            {
                FightRequested?.Invoke();
            }
        }

        private void OnSettlementReplayClicked()
        {
            if (!_disposed && !_isPending && _page == PageKind.Settlement && _settlementState.CanReplay)
            {
                ReplayRequested?.Invoke();
            }
        }

        private void OnSettlementStatisticsClicked()
        {
            if (!_disposed && !_isPending && _page == PageKind.Settlement && _settlementState.CanReplay)
            {
                StatisticsRequested?.Invoke();
            }
        }

        private void OnRetryClicked()
        {
            if (!_disposed && !_isPending && _page == PageKind.Error)
            {
                RetryRequested?.Invoke();
            }
        }

        private void OnSkipTrialClicked()
        {
            if (!_disposed && !_isPending && _canSkipTrial && IsOnboardingContext())
            {
                SkipTrialRequested?.Invoke();
            }
        }

        private void OnRecruitStarterClicked()
        {
            if (!_disposed && !_isPending && _canRecruitStarter && IsOnboardingContext())
            {
                RecruitStarterRequested?.Invoke();
            }
        }

        private void OnTrialClicked()
        {
            if (!_disposed && !_isPending && _canTrial && IsOnboardingContext())
            {
                TrialRequested?.Invoke();
            }
        }

        private void OnGuidedTenClicked()
        {
            if (!_disposed && !_isPending && _canGuidedTen && IsTutorialActionContext())
            {
                GuidedTenRequested?.Invoke();
            }
        }

        private void OnIgniteClicked()
        {
            if (!_disposed && !_isPending && _canIgnite && IsTutorialActionContext())
            {
                IgniteRequested?.Invoke();
            }
        }

        private void OnPauseClicked()
        {
            if (!_disposed && !_isPending && _page == PageKind.Playback)
            {
                PlaybackControlRequested?.Invoke(CampaignPlaybackCommand.TogglePause);
            }
        }

        private void OnSpeedClicked()
        {
            if (!_disposed && !_isPending && _page == PageKind.Playback)
            {
                PlaybackControlRequested?.Invoke(CampaignPlaybackCommand.CycleSpeed);
            }
        }

        private void OnSkipClicked()
        {
            if (!_disposed && !_isPending && _page == PageKind.Playback && _playbackState.CanSkip)
            {
                PlaybackControlRequested?.Invoke(CampaignPlaybackCommand.Skip);
            }
        }

        private void OnPlaybackCloseClicked()
        {
            if (!_disposed && _page == PageKind.Playback)
            {
                CloseRequested?.Invoke();
            }
        }

        private static string FormatFirstClearReward(string reward, bool isCleared)
        {
            if (string.IsNullOrEmpty(reward))
            {
                return isCleared ? "首通奖励已领取" : "首通奖励待确认";
            }

            return isCleared ? $"{reward}（已领取）" : reward;
        }

        private static string FormatDuration(int elapsedSeconds, int durationSeconds)
        {
            int em = elapsedSeconds / 60;
            int es = elapsedSeconds % 60;
            int dm = durationSeconds / 60;
            int ds = durationSeconds % 60;
            return string.Format(CultureInfo.InvariantCulture, "{0:00}:{1:00} / {2:00}:{3:00}", em, es, dm, ds);
        }

        private static void SetText(Label label, string value)
        {
            if (label != null)
            {
                label.text = value ?? string.Empty;
            }
        }

        private static void SetHidden(VisualElement element, bool hidden)
        {
            if (element == null)
            {
                return;
            }

            element.EnableInClassList(ClassHidden, hidden);
            element.style.display = hidden ? DisplayStyle.None : StyleKeyword.Null;
        }
    }
}
