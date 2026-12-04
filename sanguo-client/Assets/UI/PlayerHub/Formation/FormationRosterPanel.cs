using System;
using System.Collections.Generic;
using System.Globalization;
using Sanguo.Domains.Formation;
using Sanguo.UI;
using Sanguo.UI.PlayerHub;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Formation
{
    public sealed class FormationRosterHero
    {
        public long InstanceId { get; set; }
        public int GeneralId { get; set; }
        public string Troop { get; set; }
        public int Stars { get; set; }
        public int Level { get; set; }
        public string Name { get; set; }
        public string Detail { get; set; }
        public bool CanPlace { get; set; }
        public string UnavailableReason { get; set; }
    }

    public sealed class FormationRosterViewState
    {
        public FormationMode Mode { get; set; }
        public int SelectedSquad { get; set; }
        public int SquadCount { get; set; }
        public IReadOnlyList<FormationSlot> Slots { get; set; }
        public IReadOnlyList<FormationRosterHero> Heroes { get; set; }
        public string Summary { get; set; }
        public string SaveUnavailableReason { get; set; }
        public bool CanEdit { get; set; }
        public bool CanSave { get; set; }
        public bool CanPublish { get; set; }
        public string SaveStatus { get; set; }
    }

    public sealed class FormationRosterPanel : IDisposable
    {
        private const int GridRows = 3;
        private const int GridCols = 4;
        private const int MaxDeployedGenerals = 6;
        private const int MaxSquadTabs = 3;
        private const int HeroGridCols = 5;
        private const float HeroRowHeight = 118f;

        private enum DisplayState { Hidden, Loading, Error, Ready }

        private sealed class HeroCardView
        {
            public Button RootButton;
            public VisualElement AvatarImg;
            public Label LevelLabel;
            public Label CheckBadge;
            public Label StarsLabel;
            public Label NameLabel;
            public FormationRosterHero BoundHero;
        }

        private sealed class SlotCellView
        {
            public int Row;
            public int Col;
            public Button RootButton;
            public VisualElement AvatarElem;
            public Label CoordLabel;
            public Label LevelLabel;
            public Label StarsLabel;
            public Label OccupantLabel;
        }

        private readonly struct TroopFilterDef
        {
            public readonly string Key;
            public readonly string Label;
            public readonly string IconClass;
            public TroopFilterDef(string key, string label, string iconClass)
            {
                Key = key;
                Label = label;
                IconClass = iconClass;
            }
        }

        private static readonly TroopFilterDef[] TroopFilters =
        {
            new TroopFilterDef(string.Empty, "全", "form-ic-all"),
            new TroopFilterDef("枪", "枪兵", "form-ic-spear"),
            new TroopFilterDef("骑", "骑兵", "form-ic-cav"),
            new TroopFilterDef("弓", "弓兵", "form-ic-archer"),
            new TroopFilterDef("盾", "盾兵", "form-ic-shield")
        };

        private static readonly FormationMode[] OrderedModes =
        {
            FormationMode.Pve,
            FormationMode.Arena,
            FormationMode.Sheji,
            FormationMode.Sandtable,
            FormationMode.Imperial
        };

        private static readonly Color BgTabNormal = new Color(0.24f, 0.19f, 0.14f, 1f);
        private static readonly Color BgTabActive = new Color(0.58f, 0.39f, 0.18f, 1f);
        private static readonly Color BorderBronze = new Color(0.56f, 0.42f, 0.23f, 0.9f);
        private static readonly Color BorderSelected = new Color(0.95f, 0.78f, 0.38f, 1f);
        private static readonly Color TextPrimary = new Color(0.96f, 0.92f, 0.84f, 1f);
        private static readonly Color TextMuted = new Color(0.75f, 0.68f, 0.56f, 1f);
        private static readonly Color TextWarn = new Color(0.92f, 0.56f, 0.40f, 1f);
        private static readonly Color TextGreen = new Color(0.42f, 0.92f, 0.36f, 1f);

        private readonly PlayerHubShell _shell;
        private readonly VisualElement _root;
        private readonly Dictionary<FormationMode, Button> _modeButtons = new Dictionary<FormationMode, Button>(5);
        private readonly Button[] _squadButtons = new Button[MaxSquadTabs];
        private readonly Dictionary<string, Button> _troopButtons = new Dictionary<string, Button>(5);
        private readonly SlotCellView[,] _slotCells = new SlotCellView[GridRows, GridCols];
        private readonly FormationSlot[,] _slotGrid = new FormationSlot[GridRows, GridCols];
        private readonly bool[,] _slotOccupied = new bool[GridRows, GridCols];
        private readonly HashSet<long> _deployedIds = new HashSet<long>();
        private readonly List<FormationRosterHero> _heroes = new List<FormationRosterHero>(280);
        private readonly List<FormationRosterHero> _filteredHeroes = new List<FormationRosterHero>(280);
        private readonly List<int> _heroGridRows = new List<int>(64);
        private readonly Dictionary<long, FormationRosterHero> _heroById = new Dictionary<long, FormationRosterHero>(280);

        private readonly Label _squadHeadingLabel;
        private readonly Label _summaryLabel;
        private readonly Label _gridCountLabel;
        private readonly Label _selectedSlotLabel;
        private readonly Label _selectedDetailLabel;
        private readonly Button _removeButton;
        private readonly Label _rosterHeadingLabel;
        private readonly Label _rosterHintLabel;
        private readonly Label _rosterEmptyLabel;
        private readonly ListView _heroListView;
        private readonly Label _saveStatusLabel;
        private readonly Label _saveUnavailableLabel;
        private readonly Button _autoDeployButton;
        private readonly Button _saveButton;
        private readonly Button _publishButton;

        private FormationRosterViewState _state;
        private DisplayState _displayState = DisplayState.Hidden;
        private bool _hasState;
        private bool _pending;
        private bool _disposed;
        private int _effectiveSquadCount = 1;
        private int _effectiveSelectedSquad;
        private int _occupiedCount;
        private string _activeTroopFilter = string.Empty;

        private bool _hasLastContext;
        private FormationMode _lastMode;
        private int _lastSquad;
        private bool _hasSelectedCell;
        private int _selectedRow;
        private int _selectedCol;
        private bool _hasPendingPlacement;
        private int _pendingPlaceRow;
        private int _pendingPlaceCol;
        private long _pendingPlaceHeroId;

        public event Action<FormationMode> ModeSelected;
        public event Action<int> SquadSelected;
        public event Action<int, int, long> PlaceRequested;
        public event Action<int, int> RemoveRequested;
        public event Action SaveRequested;
        public event Action PublishRequested;
        public event Action CloseRequested;
        public event Action RetryRequested;

        public static FormationRosterPanel TryMount(VisualElement host)
        {
            if (host == null) return null;
            var shell = PlayerHubShell.TryMount(host, "出阵准备");
            return shell == null ? null : new FormationRosterPanel(shell);
        }

        private FormationRosterPanel(PlayerHubShell shell)
        {
            _shell = shell;
            _shell.CloseRequested += HandleShellCloseRequested;
            _shell.RetryRequested += HandleShellRetryRequested;

            var styleSheet = Sanguo.App.HotUpdate.HotUpdateAssetProvider.LoadStyleSheet("SanguoFormationPanel");
            _root = new VisualElement { name = "formationRosterRoot" };
            _root.AddToClassList("form-root");
            if (styleSheet != null)
            {
                _root.styleSheets.Add(styleSheet);
            }

            // 顶栏：模式切换 + 队伍切换 + 摘要
            var topBar = new VisualElement();
            topBar.AddToClassList("form-topbar");

            var modeRow = new VisualElement();
            modeRow.AddToClassList("player-hub-buttons");
            modeRow.style.flexDirection = FlexDirection.Row;
            modeRow.style.flexWrap = Wrap.Wrap;
            for (int i = 0; i < OrderedModes.Length; i++)
            {
                var mode = OrderedModes[i];
                var btn = CreateTabButton($"formationMode{mode}", GetModeLabel(mode));
                btn.clicked += () => OnModeButtonClicked(mode);
                _modeButtons[mode] = btn;
                modeRow.Add(btn);
            }
            topBar.Add(modeRow);

            var squadRow = new VisualElement();
            squadRow.style.flexDirection = FlexDirection.Row;
            squadRow.style.alignItems = Align.Center;
            squadRow.style.flexWrap = Wrap.Wrap;

            var squadTabs = new VisualElement();
            squadTabs.AddToClassList("player-hub-buttons");
            squadTabs.style.flexDirection = FlexDirection.Row;
            for (int i = 0; i < MaxSquadTabs; i++)
            {
                int squadIndex = i;
                var btn = CreateTabButton($"formationSquad{squadIndex}", GetSquadLabel(squadIndex));
                btn.clicked += () => OnSquadButtonClicked(squadIndex);
                _squadButtons[squadIndex] = btn;
                squadTabs.Add(btn);
            }
            squadRow.Add(squadTabs);

            _summaryLabel = CreateLabel("player-hub-caption", TextMuted, 12f);
            _summaryLabel.style.marginLeft = 8f;
            _summaryLabel.style.display = DisplayStyle.None;
            squadRow.Add(_summaryLabel);
            topBar.Add(squadRow);
            _root.Add(topBar);

            // 中部双栏：左出战阵容 3x4 头像格 + 右圆形兵种筛选与大绿勾武将池
            var split = new VisualElement();
            split.AddToClassList("player-hub-split");
            split.AddToClassList("form-split");

            var gridPane = new VisualElement();
            gridPane.AddToClassList("player-hub-detail");
            gridPane.AddToClassList("form-left-pane");

            var gridHeader = new VisualElement();
            gridHeader.AddToClassList("form-left-titlebar");
            _squadHeadingLabel = CreateLabel("player-hub-heading", TextPrimary, 16f);
            _squadHeadingLabel.style.unityFontStyleAndWeight = FontStyle.Bold;
            _gridCountLabel = CreateLabel("player-hub-caption", BorderSelected, 14f);
            _gridCountLabel.style.unityFontStyleAndWeight = FontStyle.Bold;
            gridHeader.Add(_squadHeadingLabel);
            gridHeader.Add(_gridCountLabel);
            gridPane.Add(gridHeader);

            var gridContainer = new VisualElement();
            gridContainer.style.flexGrow = 1f;
            gridContainer.style.flexShrink = 1f;
            gridContainer.style.minHeight = 0f;
            gridContainer.style.flexDirection = FlexDirection.Column;
            for (int r = 0; r < GridRows; r++)
            {
                var rowElem = new VisualElement();
                rowElem.style.flexGrow = 1f;
                rowElem.style.flexDirection = FlexDirection.Row;
                rowElem.style.marginBottom = r < GridRows - 1 ? 6f : 0f;
                for (int c = 0; c < GridCols; c++)
                {
                    var cell = CreateSlotCell(r, c);
                    if (c < GridCols - 1) cell.RootButton.style.marginRight = 6f;
                    _slotCells[r, c] = cell;
                    rowElem.Add(cell.RootButton);
                }
                gridContainer.Add(rowElem);
            }
            gridPane.Add(gridContainer);

            var slotActionBar = new VisualElement();
            slotActionBar.style.flexShrink = 0f;
            slotActionBar.style.flexDirection = FlexDirection.Row;
            slotActionBar.style.alignItems = Align.Center;
            slotActionBar.style.justifyContent = Justify.SpaceBetween;
            slotActionBar.style.marginTop = 8f;
            slotActionBar.style.paddingTop = 8f;
            slotActionBar.style.borderTopWidth = 1f;
            slotActionBar.style.borderTopColor = BorderBronze;

            var slotInfoCol = new VisualElement();
            slotInfoCol.style.flexGrow = 1f;
            slotInfoCol.style.flexShrink = 1f;
            slotInfoCol.style.marginRight = 8f;
            _selectedSlotLabel = CreateLabel("player-hub-caption", TextPrimary, 13f);
            _selectedDetailLabel = CreateLabel("player-hub-caption", TextMuted, 11f);
            _selectedDetailLabel.style.display = DisplayStyle.None;
            slotInfoCol.Add(_selectedSlotLabel);
            slotInfoCol.Add(_selectedDetailLabel);
            slotActionBar.Add(slotInfoCol);

            _removeButton = CreateActionButton("formationRemove", "下阵", BgTabNormal);
            _removeButton.clicked += OnRemoveClicked;
            slotActionBar.Add(_removeButton);
            gridPane.Add(slotActionBar);
            split.Add(gridPane);

            // 右侧面板：5枚圆形浮雕兵种筛选 + 带真实头像与大绿勾的武将列表
            var rosterPane = new VisualElement();
            rosterPane.AddToClassList("player-hub-list");
            rosterPane.AddToClassList("form-right-pane");

            var troopBar = new VisualElement { name = "formationTroopBar" };
            troopBar.AddToClassList("form-troop-bar");
            for (int i = 0; i < TroopFilters.Length; i++)
            {
                var def = TroopFilters[i];
                var circleBtn = new Button { name = $"formationTroop_{i}" };
                circleBtn.AddToClassList("form-troop-circle");
                if (i == 0) circleBtn.AddToClassList("form-troop-circle--active");

                var ic = new VisualElement { pickingMode = PickingMode.Ignore };
                ic.AddToClassList("form-troop-circle-ic");
                ic.AddToClassList(def.IconClass);
                circleBtn.Add(ic);

                var lbl = new Label(def.Label) { pickingMode = PickingMode.Ignore };
                lbl.AddToClassList("form-troop-circle-lbl");
                circleBtn.Add(lbl);

                string filterKey = def.Key;
                circleBtn.clicked += () => OnTroopFilterClicked(filterKey);
                _troopButtons[filterKey] = circleBtn;
                troopBar.Add(circleBtn);
            }
            rosterPane.Add(troopBar);

            var rosterHeader = new VisualElement();
            rosterHeader.style.flexShrink = 0f;
            rosterHeader.style.flexDirection = FlexDirection.Row;
            rosterHeader.style.alignItems = Align.Center;
            rosterHeader.style.justifyContent = Justify.SpaceBetween;
            rosterHeader.style.marginBottom = 4f;
            _rosterHeadingLabel = CreateLabel("player-hub-heading", TextPrimary, 14f);
            _rosterHeadingLabel.style.unityFontStyleAndWeight = FontStyle.Bold;
            _rosterHintLabel = CreateLabel("player-hub-caption", TextMuted, 12f);
            rosterHeader.Add(_rosterHeadingLabel);
            rosterHeader.Add(_rosterHintLabel);
            rosterPane.Add(rosterHeader);

            _rosterEmptyLabel = CreateLabel("player-hub-caption", TextMuted, 13f);
            _rosterEmptyLabel.text = "当前筛选暂无可上阵武将";
            _rosterEmptyLabel.style.marginTop = 12f;
            _rosterEmptyLabel.style.display = DisplayStyle.None;
            rosterPane.Add(_rosterEmptyLabel);

            _heroListView = new ListView
            {
                name = "formationHeroList",
                virtualizationMethod = CollectionVirtualizationMethod.FixedHeight,
                fixedItemHeight = HeroRowHeight,
                selectionType = SelectionType.None,
                reorderable = false,
                makeItem = MakeHeroGridRow,
                bindItem = BindHeroGridRow,
                unbindItem = UnbindHeroGridRow,
                itemsSource = _heroGridRows
            };
            _heroListView.style.flexGrow = 1f;
            _heroListView.style.flexShrink = 1f;
            _heroListView.style.minHeight = 0f;
            var listScroll = _heroListView.Q<ScrollView>();
            if (listScroll != null)
            {
                listScroll.verticalScrollerVisibility = ScrollerVisibility.Hidden;
                listScroll.horizontalScrollerVisibility = ScrollerVisibility.Hidden;
            }
            rosterPane.Add(_heroListView);
            split.Add(rosterPane);
            _root.Add(split);

            // 底栏：状态提示 + 一键布阵 / 保存出征 / 发布防守
            var footer = new VisualElement { name = "formationFooter" };
            footer.AddToClassList("form-footer");

            var statusCol = new VisualElement();
            statusCol.style.flexGrow = 1f;
            statusCol.style.flexShrink = 1f;
            statusCol.style.marginRight = 8f;
            _saveStatusLabel = CreateLabel("player-hub-caption", TextPrimary, 12f);
            _saveStatusLabel.style.display = DisplayStyle.None;
            _saveUnavailableLabel = CreateLabel("player-hub-caption", TextWarn, 12f);
            _saveUnavailableLabel.style.display = DisplayStyle.None;
            statusCol.Add(_saveStatusLabel);
            statusCol.Add(_saveUnavailableLabel);
            footer.Add(statusCol);

            var footerButtons = new VisualElement();
            footerButtons.AddToClassList("player-hub-buttons");
            footerButtons.style.flexDirection = FlexDirection.Row;
            footerButtons.style.alignItems = Align.Center;
            footerButtons.style.flexShrink = 0f;

            _autoDeployButton = new Button { name = "formationAutoDeploy", text = "一键布阵" };
            _autoDeployButton.AddToClassList("form-btn-auto");
            _autoDeployButton.clicked += OnAutoDeployClicked;
            footerButtons.Add(_autoDeployButton);

            _saveButton = new Button { name = "formationSave", text = "出征" };
            _saveButton.AddToClassList("form-btn-deploy");
            _saveButton.clicked += OnSaveClicked;
            footerButtons.Add(_saveButton);

            _publishButton = new Button { name = "formationPublish", text = "发布防守" };
            _publishButton.AddToClassList("form-btn-auto");
            _publishButton.style.marginLeft = 8f;
            _publishButton.style.marginRight = 0f;
            _publishButton.style.display = DisplayStyle.None;
            _publishButton.clicked += OnPublishClicked;
            footerButtons.Add(_publishButton);

            footer.Add(footerButtons);
            _root.Add(footer);

            _shell.Body.Add(_root);
            UpdateInteractiveState();
        }

        private bool CanInteract =>
            !_disposed && _displayState == DisplayState.Ready && !_pending && !_shell.IsPending && _hasState;

        private bool CanWrite => CanInteract && _state.CanEdit;

        private bool CanPublish => _hasState && _state.Mode == FormationMode.Arena && _state.CanPublish;

        private bool IsSelectedCellOccupied =>
            _hasState && _hasSelectedCell && IsValidCell(_selectedRow, _selectedCol) && _slotOccupied[_selectedRow, _selectedCol];

        private bool CanPlaceAtSelectedCell =>
            CanWrite && _hasSelectedCell && IsValidCell(_selectedRow, _selectedCol) &&
            (_occupiedCount < MaxDeployedGenerals || _slotOccupied[_selectedRow, _selectedCol]);

        public void Show(FormationRosterViewState state)
        {
            if (_disposed) return;
            if (state == null || !IsValidMode(state.Mode))
            {
                ShowError(state == null ? "布阵数据为空" : "不支持的布阵模式");
                return;
            }

            _state = state;
            _hasState = true;
            _displayState = DisplayState.Ready;

            int maxSquads = state.Mode == FormationMode.Sandtable ? MaxSquadTabs : 1;
            _effectiveSquadCount = Mathf.Clamp(state.SquadCount, 1, maxSquads);
            _effectiveSelectedSquad = Mathf.Clamp(state.SelectedSquad, 0, _effectiveSquadCount - 1);

            RebuildRosterCache(state.Heroes);
            _occupiedCount = RebuildSlotGrid(state.Slots);
            RebuildFilteredHeroes();

            bool sameContext = _hasLastContext && _lastMode == state.Mode && _lastSquad == _effectiveSelectedSquad;
            ResolveSelection(sameContext);
            _lastMode = state.Mode;
            _lastSquad = _effectiveSelectedSquad;
            _hasLastContext = true;

            _shell.Show();
            RenderHeader(_occupiedCount);
            RenderGrid();
            RenderSelectedSlotInfo();
            RenderRoster(sameContext);
            RenderFooter();
        }

        public void ShowLoading(string message = "正在加载布阵...")
        {
            if (_disposed) return;
            _displayState = DisplayState.Loading;
            UpdateInteractiveState();
            _shell.ShowLoading(message);
        }

        public void ShowError(string message)
        {
            if (_disposed) return;
            _displayState = DisplayState.Error;
            UpdateInteractiveState();
            _shell.ShowError(string.IsNullOrWhiteSpace(message) ? "布阵加载失败" : message);
        }

        public void SetPending(bool pending, string message = null)
        {
            if (_disposed) return;
            _pending = pending;
            _shell.SetPending(pending, message ?? string.Empty);
            UpdateInteractiveState();
        }

        public void Hide()
        {
            if (_disposed) return;
            _displayState = DisplayState.Hidden;
            UpdateInteractiveState();
            _shell.Hide();
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;
            _displayState = DisplayState.Hidden;
            _hasState = false;
            _state = null;

            _shell.CloseRequested -= HandleShellCloseRequested;
            _shell.RetryRequested -= HandleShellRetryRequested;

            _heroListView.itemsSource = null;
            _heroListView.makeItem = null;
            _heroListView.bindItem = null;
            _heroListView.unbindItem = null;

            _heroes.Clear();
            _filteredHeroes.Clear();
            _heroById.Clear();
            _deployedIds.Clear();
            _root.RemoveFromHierarchy();

            ModeSelected = null;
            SquadSelected = null;
            PlaceRequested = null;
            RemoveRequested = null;
            SaveRequested = null;
            PublishRequested = null;
            CloseRequested = null;
            RetryRequested = null;

            _shell.Dispose();
        }

        private void RebuildRosterCache(IReadOnlyList<FormationRosterHero> heroes)
        {
            _heroes.Clear();
            _heroById.Clear();
            if (heroes == null) return;
            for (int i = 0; i < heroes.Count; i++)
            {
                var hero = heroes[i];
                if (hero == null) continue;
                _heroes.Add(hero);
                _heroById[hero.InstanceId] = hero;
            }
        }

        private void RebuildFilteredHeroes()
        {
            _filteredHeroes.Clear();
            bool hasFilter = !string.IsNullOrEmpty(_activeTroopFilter);
            for (int i = 0; i < _heroes.Count; i++)
            {
                var hero = _heroes[i];
                if (!hasFilter || MatchesTroopFilter(hero, _activeTroopFilter))
                {
                    _filteredHeroes.Add(hero);
                }
            }
            _heroGridRows.Clear();
            int rowCount = (_filteredHeroes.Count + HeroGridCols - 1) / HeroGridCols;
            for (int r = 0; r < rowCount; r++) _heroGridRows.Add(r);
        }

        private static bool MatchesTroopFilter(FormationRosterHero hero, string filter)
        {
            if (hero == null || string.IsNullOrEmpty(filter)) return true;
            if (!string.IsNullOrEmpty(hero.Troop) && hero.Troop.IndexOf(filter, StringComparison.Ordinal) >= 0)
                return true;
            if (!string.IsNullOrEmpty(hero.Detail) && hero.Detail.IndexOf(filter, StringComparison.Ordinal) >= 0)
                return true;
            return false;
        }

        private int RebuildSlotGrid(IReadOnlyList<FormationSlot> slots)
        {
            Array.Clear(_slotGrid, 0, _slotGrid.Length);
            Array.Clear(_slotOccupied, 0, _slotOccupied.Length);
            _deployedIds.Clear();
            if (slots == null) return 0;

            int count = 0;
            for (int i = 0; i < slots.Count; i++)
            {
                var slot = slots[i];
                if (!IsValidCell(slot.Row, slot.Col)) continue;
                if (slot.GeneralInstanceId <= 0L) continue;
                if (!_slotOccupied[slot.Row, slot.Col]) count++;
                _slotGrid[slot.Row, slot.Col] = slot;
                _slotOccupied[slot.Row, slot.Col] = true;
                _deployedIds.Add(slot.GeneralInstanceId);
            }
            return count;
        }

        private void ResolveSelection(bool sameContext)
        {
            if (sameContext && _hasSelectedCell && IsValidCell(_selectedRow, _selectedCol))
            {
                if (_hasPendingPlacement && _selectedRow == _pendingPlaceRow && _selectedCol == _pendingPlaceCol &&
                    _slotOccupied[_pendingPlaceRow, _pendingPlaceCol] &&
                    _slotGrid[_pendingPlaceRow, _pendingPlaceCol].GeneralInstanceId == _pendingPlaceHeroId)
                {
                    if (TryFindNextEmptyCell(_selectedRow, _selectedCol, out int nextRow, out int nextCol))
                    {
                        _selectedRow = nextRow;
                        _selectedCol = nextCol;
                    }
                }
            }
            else
            {
                _selectedRow = 0;
                _selectedCol = 0;
                _hasSelectedCell = true;
            }

            _hasPendingPlacement = false;
        }

        private bool TryFindNextEmptyCell(int fromRow, int fromCol, out int nextRow, out int nextCol)
        {
            int start = fromRow * GridCols + fromCol;
            int total = GridRows * GridCols;
            for (int offset = 1; offset < total; offset++)
            {
                int idx = (start + offset) % total;
                int r = idx / GridCols;
                int c = idx % GridCols;
                if (!_slotOccupied[r, c])
                {
                    nextRow = r;
                    nextCol = c;
                    return true;
                }
            }
            nextRow = fromRow;
            nextCol = fromCol;
            return false;
        }

        private void RenderHeader(int occupiedCount)
        {
            bool interact = CanInteract;
            for (int i = 0; i < OrderedModes.Length; i++)
            {
                var mode = OrderedModes[i];
                var btn = _modeButtons[mode];
                bool active = mode == _state.Mode;
                btn.SetEnabled(interact);
                StyleTabButton(btn, active);
            }

            for (int i = 0; i < MaxSquadTabs; i++)
            {
                var btn = _squadButtons[i];
                bool visible = i < _effectiveSquadCount;
                btn.style.display = visible ? DisplayStyle.Flex : DisplayStyle.None;
                btn.SetEnabled(interact && visible);
                StyleTabButton(btn, visible && i == _effectiveSelectedSquad);
            }

            _squadHeadingLabel.text = $"{GetModeLabel(_state.Mode)} {GetSquadLabel(_effectiveSelectedSquad)}";
            _gridCountLabel.text = $"出战阵容 ({occupiedCount}/{MaxDeployedGenerals})";
            SetOptionalLabel(_summaryLabel, _state.Summary != null ? _state.Summary.Replace('·', ' ') : null);
        }

        private void RenderGrid()
        {
            bool interact = CanInteract;
            for (int r = 0; r < GridRows; r++)
            {
                for (int c = 0; c < GridCols; c++)
                {
                    var cell = _slotCells[r, c];
                    bool occupied = _slotOccupied[r, c];
                    bool selected = _hasSelectedCell && _selectedRow == r && _selectedCol == c;

                    cell.RootButton.SetEnabled(interact);
                    cell.RootButton.EnableInClassList("form-slot-cell--occupied", occupied);
                    cell.RootButton.EnableInClassList("form-slot-cell--selected", selected);

                    if (occupied)
                    {
                        var slot = _slotGrid[r, c];
                        cell.OccupantLabel.text = GetSlotOccupantTitle(slot);
                        cell.OccupantLabel.style.color = TextPrimary;
                        cell.AvatarElem.style.display = DisplayStyle.Flex;
                        if (slot.GeneralInstanceId > 0L && _heroById.TryGetValue(slot.GeneralInstanceId, out var hero))
                        {
                            if (hero.GeneralId > 0)
                                GeneralPortraitView.ApplyRosterAvatar(cell.AvatarElem, hero.GeneralId);
                            else
                                cell.AvatarElem.style.backgroundImage = StyleKeyword.Null;
                            cell.LevelLabel.text = hero.Level > 0 ? hero.Level.ToString(CultureInfo.InvariantCulture) : string.Empty;
                            cell.LevelLabel.style.display = hero.Level > 0 ? DisplayStyle.Flex : DisplayStyle.None;
                            cell.StarsLabel.text = FormatStars(hero.Stars);
                            cell.StarsLabel.style.display = hero.Stars > 0 ? DisplayStyle.Flex : DisplayStyle.None;
                        }
                        else
                        {
                            cell.AvatarElem.style.backgroundImage = StyleKeyword.Null;
                            cell.LevelLabel.style.display = DisplayStyle.None;
                            cell.StarsLabel.style.display = DisplayStyle.None;
                        }
                    }
                    else
                    {
                        cell.OccupantLabel.text = "空位";
                        cell.OccupantLabel.style.color = TextMuted;
                        cell.AvatarElem.style.display = DisplayStyle.None;
                        cell.AvatarElem.style.backgroundImage = StyleKeyword.Null;
                        cell.LevelLabel.style.display = DisplayStyle.None;
                        cell.StarsLabel.style.display = DisplayStyle.None;
                    }
                }
            }
        }

        private void RenderSelectedSlotInfo()
        {
            bool occupied = _hasSelectedCell && _slotOccupied[_selectedRow, _selectedCol];
            string coord = $"第{_selectedRow + 1}排 第{_selectedCol + 1}列";
            if (occupied)
            {
                var slot = _slotGrid[_selectedRow, _selectedCol];
                _selectedSlotLabel.text = $"{coord}：{GetSlotOccupantTitle(slot)}";
                string detail = slot.GeneralInstanceId > 0L && _heroById.TryGetValue(slot.GeneralInstanceId, out var hero)
                    ? hero.Detail
                    : null;
                SetOptionalLabel(_selectedDetailLabel, detail);
            }
            else
            {
                _selectedSlotLabel.text = $"{coord}：空位";
                SetOptionalLabel(_selectedDetailLabel, null);
            }

            _removeButton.SetEnabled(CanWrite && occupied);
        }

        private void RenderRoster(bool sameContext)
        {
            string filterTag = string.IsNullOrEmpty(_activeTroopFilter) ? "全部武将" : $"{_activeTroopFilter}兵";
            _rosterHeadingLabel.text = $"{filterTag} ({_filteredHeroes.Count}/{_heroes.Count})";
            _rosterHintLabel.text = _state.CanEdit ? "选定阵位后点击武将上阵" : "当前不可编辑阵型";

            bool hasHeroes = _filteredHeroes.Count > 0;
            _rosterEmptyLabel.style.display = hasHeroes ? DisplayStyle.None : DisplayStyle.Flex;
            _heroListView.style.display = hasHeroes ? DisplayStyle.Flex : DisplayStyle.None;
            if (!sameContext && hasHeroes) _heroListView.ScrollToItem(0);
            _heroListView.RefreshItems();
        }

        private void RenderFooter()
        {
            bool interact = CanInteract;
            bool showPublish = CanPublish;
            SetOptionalLabel(_saveStatusLabel, _state.SaveStatus);
            SetOptionalLabel(_saveUnavailableLabel, _state.SaveUnavailableReason);
            _autoDeployButton.SetEnabled(CanWrite && _occupiedCount < MaxDeployedGenerals && _heroes.Count > 0);
            _saveButton.SetEnabled(interact && _state.CanSave);
            _publishButton.style.display = showPublish ? DisplayStyle.Flex : DisplayStyle.None;
            _publishButton.SetEnabled(interact && showPublish);
        }

        private void UpdateInteractiveState()
        {
            bool interact = CanInteract;
            bool canWrite = CanWrite;

            for (int i = 0; i < OrderedModes.Length; i++)
                _modeButtons[OrderedModes[i]].SetEnabled(interact);

            for (int i = 0; i < MaxSquadTabs; i++)
                _squadButtons[i].SetEnabled(interact && i < _effectiveSquadCount);

            for (int r = 0; r < GridRows; r++)
                for (int c = 0; c < GridCols; c++)
                    _slotCells[r, c].RootButton.SetEnabled(interact);

            bool selectedOccupied = _hasState && _hasSelectedCell && _slotOccupied[_selectedRow, _selectedCol];
            _removeButton.SetEnabled(canWrite && selectedOccupied);
            _autoDeployButton.SetEnabled(canWrite && _occupiedCount < MaxDeployedGenerals && _heroes.Count > 0);
            _saveButton.SetEnabled(interact && _hasState && _state.CanSave);

            bool showPublish = CanPublish;
            _publishButton.style.display = showPublish ? DisplayStyle.Flex : DisplayStyle.None;
            _publishButton.SetEnabled(interact && showPublish);

            if (_hasState && _filteredHeroes.Count > 0) _heroListView.RefreshItems();
        }

        private VisualElement MakeHeroGridRow()
        {
            var row = new VisualElement();
            row.AddToClassList("form-grid-row");
            var cards = new HeroCardView[HeroGridCols];
            for (int c = 0; c < HeroGridCols; c++)
            {
                var cardBtn = new Button { text = string.Empty };
                cardBtn.AddToClassList("form-hero-card");

                var avatarBox = new VisualElement { pickingMode = PickingMode.Ignore };
                avatarBox.AddToClassList("form-hero-avatar-box");

                var avatarImg = new VisualElement { pickingMode = PickingMode.Ignore };
                avatarImg.AddToClassList("form-hero-avatar-img");
                avatarImg.AddToClassList("form-hero-placeholder");
                avatarBox.Add(avatarImg);

                var lvLbl = new Label { pickingMode = PickingMode.Ignore };
                lvLbl.AddToClassList("form-hero-lv");
                avatarBox.Add(lvLbl);

                var checkBadge = new Label("✓") { pickingMode = PickingMode.Ignore };
                checkBadge.AddToClassList("form-hero-check");
                checkBadge.style.display = DisplayStyle.None;
                avatarBox.Add(checkBadge);

                cardBtn.Add(avatarBox);

                var starsLbl = new Label { pickingMode = PickingMode.Ignore };
                starsLbl.AddToClassList("form-hero-stars");
                cardBtn.Add(starsLbl);

                var nameLbl = new Label { pickingMode = PickingMode.Ignore };
                nameLbl.AddToClassList("form-hero-name");
                cardBtn.Add(nameLbl);

                var cardView = new HeroCardView
                {
                    RootButton = cardBtn,
                    AvatarImg = avatarImg,
                    LevelLabel = lvLbl,
                    CheckBadge = checkBadge,
                    StarsLabel = starsLbl,
                    NameLabel = nameLbl
                };
                cardBtn.clicked += () => OnHeroCardClicked(cardView);
                cards[c] = cardView;
                row.Add(cardBtn);
            }
            row.userData = cards;
            return row;
        }

        private void BindHeroGridRow(VisualElement element, int rowIndex)
        {
            if (!(element.userData is HeroCardView[] cards)) return;
            int baseIdx = rowIndex * HeroGridCols;
            bool atDeploymentCap = _hasState && _occupiedCount >= MaxDeployedGenerals;

            for (int c = 0; c < cards.Length; c++)
            {
                var card = cards[c];
                int heroIdx = baseIdx + c;
                if (heroIdx < 0 || heroIdx >= _filteredHeroes.Count)
                {
                    card.BoundHero = null;
                    card.RootButton.name = string.Empty;
                    card.RootButton.style.visibility = Visibility.Hidden;
                    card.RootButton.SetEnabled(false);
                    continue;
                }

                var hero = _filteredHeroes[heroIdx];
                card.BoundHero = hero;
                card.RootButton.style.visibility = Visibility.Visible;
                string idText = hero.InstanceId.ToString(CultureInfo.InvariantCulture);
                card.RootButton.name = $"formationHero{idText}";

                string troopTag = string.IsNullOrWhiteSpace(hero.Troop) ? string.Empty : $"{hero.Troop[0]}·";
                card.NameLabel.text = $"{troopTag}{(string.IsNullOrWhiteSpace(hero.Name) ? $"#{idText}" : hero.Name)}";
                card.LevelLabel.text = hero.Level > 0 ? hero.Level.ToString(CultureInfo.InvariantCulture) : string.Empty;
                card.StarsLabel.text = FormatStars(hero.Stars);

                if (hero.GeneralId > 0)
                    GeneralPortraitView.ApplyRosterAvatar(card.AvatarImg, hero.GeneralId);
                else
                    card.AvatarImg.style.backgroundImage = StyleKeyword.Null;

                bool isDeployed = _deployedIds.Contains(hero.InstanceId);
                card.CheckBadge.style.display = isDeployed ? DisplayStyle.Flex : DisplayStyle.None;
                card.RootButton.EnableInClassList("form-hero-card--deployed", isDeployed);

                bool canAssign = CanWrite && _hasSelectedCell && IsValidCell(_selectedRow, _selectedCol) && hero.CanPlace && (!atDeploymentCap || IsSelectedCellOccupied || isDeployed);
                card.RootButton.SetEnabled(canAssign);
            }
        }

        private void UnbindHeroGridRow(VisualElement element, int rowIndex)
        {
            if (!(element.userData is HeroCardView[] cards)) return;
            for (int c = 0; c < cards.Length; c++)
            {
                var card = cards[c];
                card.BoundHero = null;
                card.RootButton.name = string.Empty;
                card.RootButton.SetEnabled(false);
                card.CheckBadge.style.display = DisplayStyle.None;
                card.AvatarImg.style.backgroundImage = StyleKeyword.Null;
            }
        }

        private static string FormatStars(int stars)
        {
            int count = Mathf.Clamp(stars, 0, 5);
            return count <= 0 ? "★" : new string('★', count);
        }

        private void OnTroopFilterClicked(string filterKey)
        {
            if (_disposed) return;
            string normalized = filterKey ?? string.Empty;
            if (string.Equals(_activeTroopFilter, normalized, StringComparison.Ordinal)) return;

            _activeTroopFilter = normalized;
            foreach (var kv in _troopButtons)
            {
                kv.Value.EnableInClassList("form-troop-circle--active", string.Equals(kv.Key, _activeTroopFilter, StringComparison.Ordinal));
            }

            if (_hasState)
            {
                RebuildFilteredHeroes();
                RenderRoster(sameContext: false);
            }
        }

        private void OnAutoDeployClicked()
        {
            if (!CanWrite || _occupiedCount >= MaxDeployedGenerals || _heroes.Count == 0) return;

            // 收集当前空阵位，按列优先前排填充
            var emptyCells = new List<(int row, int col)>();
            for (int c = GridCols - 1; c >= 0; c--)
            {
                for (int r = 0; r < GridRows; r++)
                {
                    if (!_slotOccupied[r, c])
                        emptyCells.Add((r, c));
                }
            }

            int need = Math.Min(MaxDeployedGenerals - _occupiedCount, emptyCells.Count);
            if (need <= 0) return;

            var candidates = new List<FormationRosterHero>();
            for (int i = 0; i < _heroes.Count && candidates.Count < need; i++)
            {
                var h = _heroes[i];
                if (h != null && h.CanPlace && !_deployedIds.Contains(h.InstanceId))
                {
                    candidates.Add(h);
                }
            }

            for (int i = 0; i < candidates.Count; i++)
            {
                var cell = emptyCells[i];
                PlaceRequested?.Invoke(cell.row, cell.col, candidates[i].InstanceId);
            }
        }

        private void OnModeButtonClicked(FormationMode mode)
        {
            if (!CanInteract || !IsValidMode(mode) || mode == _state.Mode) return;
            ModeSelected?.Invoke(mode);
        }

        private void OnSquadButtonClicked(int squadIndex)
        {
            if (!CanInteract || squadIndex < 0 || squadIndex >= _effectiveSquadCount || squadIndex == _effectiveSelectedSquad) return;
            SquadSelected?.Invoke(squadIndex);
        }

        private void OnSlotClicked(int row, int col)
        {
            if (!CanInteract || !IsValidCell(row, col)) return;
            _selectedRow = row;
            _selectedCol = col;
            _hasSelectedCell = true;
            _hasPendingPlacement = false;
            RenderGrid();
            RenderSelectedSlotInfo();
            if (_hasState && _filteredHeroes.Count > 0 && _heroListView.style.display != DisplayStyle.None)
                _heroListView.RefreshItems();
        }

        private void OnHeroCardClicked(HeroCardView cardView)
        {
            var hero = cardView?.BoundHero;
            if (hero == null || !hero.CanPlace || !CanWrite || !_hasSelectedCell || !IsValidCell(_selectedRow, _selectedCol)) return;
            bool isDeployed = _deployedIds.Contains(hero.InstanceId);
            if (_occupiedCount >= MaxDeployedGenerals && !IsSelectedCellOccupied && !isDeployed) return;

            _hasPendingPlacement = true;
            _pendingPlaceRow = _selectedRow;
            _pendingPlaceCol = _selectedCol;
            _pendingPlaceHeroId = hero.InstanceId;
            PlaceRequested?.Invoke(_selectedRow, _selectedCol, hero.InstanceId);
        }

        private void OnRemoveClicked()
        {
            if (!CanWrite || !_hasSelectedCell || !_slotOccupied[_selectedRow, _selectedCol]) return;
            _hasPendingPlacement = false;
            RemoveRequested?.Invoke(_selectedRow, _selectedCol);
        }

        private void OnSaveClicked()
        {
            if (!CanInteract || !_state.CanSave) return;
            SaveRequested?.Invoke();
        }

        private void OnPublishClicked()
        {
            if (!CanInteract || !CanPublish) return;
            PublishRequested?.Invoke();
        }

        private void HandleShellCloseRequested()
        {
            if (!_disposed) CloseRequested?.Invoke();
        }

        private void HandleShellRetryRequested()
        {
            if (!_disposed) RetryRequested?.Invoke();
        }

        private string GetSlotOccupantTitle(FormationSlot slot)
        {
            if (slot.GeneralInstanceId > 0L)
            {
                if (_heroById.TryGetValue(slot.GeneralInstanceId, out var hero) && !string.IsNullOrWhiteSpace(hero.Name))
                    return hero.Name;
                return $"#{slot.GeneralInstanceId.ToString(CultureInfo.InvariantCulture)}";
            }
            return slot.StratagemInstanceId > 0L
                ? $"#{slot.StratagemInstanceId.ToString(CultureInfo.InvariantCulture)}"
                : "空位";
        }

        private SlotCellView CreateSlotCell(int row, int col)
        {
            var btn = new Button { name = $"formationSlot{row}_{col}" };
            btn.AddToClassList("form-slot-cell");

            var avatarElem = new VisualElement { pickingMode = PickingMode.Ignore };
            avatarElem.AddToClassList("form-slot-avatar");
            avatarElem.AddToClassList("form-hero-placeholder");
            avatarElem.style.display = DisplayStyle.None;
            btn.Add(avatarElem);

            var coordLabel = new Label($"{row + 1}-{col + 1}") { pickingMode = PickingMode.Ignore };
            coordLabel.AddToClassList("form-slot-coord");
            btn.Add(coordLabel);

            var levelLabel = new Label { pickingMode = PickingMode.Ignore };
            levelLabel.AddToClassList("form-slot-lv");
            levelLabel.style.display = DisplayStyle.None;
            btn.Add(levelLabel);

            var starsLabel = new Label { pickingMode = PickingMode.Ignore };
            starsLabel.AddToClassList("form-slot-stars");
            starsLabel.style.display = DisplayStyle.None;
            btn.Add(starsLabel);

            var occupantLabel = new Label("空位") { pickingMode = PickingMode.Ignore };
            occupantLabel.AddToClassList("form-slot-name");
            btn.Add(occupantLabel);

            btn.clicked += () => OnSlotClicked(row, col);

            return new SlotCellView
            {
                Row = row,
                Col = col,
                RootButton = btn,
                AvatarElem = avatarElem,
                CoordLabel = coordLabel,
                LevelLabel = levelLabel,
                StarsLabel = starsLabel,
                OccupantLabel = occupantLabel
            };
        }

        private static Button CreateTabButton(string name, string text)
        {
            var btn = new Button { name = name, text = text };
            btn.style.minHeight = 30f;
            btn.style.paddingLeft = 12f;
            btn.style.paddingRight = 12f;
            btn.style.marginRight = 6f;
            btn.style.color = TextPrimary;
            btn.style.backgroundColor = BgTabNormal;
            ApplyBorder(btn, BorderBronze, 1f, 4f);
            return btn;
        }

        private static Button CreateActionButton(string name, string text, Color bgColor)
        {
            var btn = new Button { name = name, text = text };
            btn.style.minWidth = 76f;
            btn.style.minHeight = 32f;
            btn.style.paddingLeft = 14f;
            btn.style.paddingRight = 14f;
            btn.style.color = TextPrimary;
            btn.style.backgroundColor = bgColor;
            ApplyBorder(btn, BorderBronze, 1f, 4f);
            return btn;
        }

        private static Label CreateLabel(string className, Color color, float fontSize)
        {
            var label = new Label();
            label.AddToClassList(className);
            label.style.color = color;
            label.style.fontSize = fontSize;
            return label;
        }

        private static void StyleTabButton(Button btn, bool active)
        {
            btn.style.backgroundColor = active ? BgTabActive : BgTabNormal;
            ApplyBorder(btn, active ? BorderSelected : BorderBronze, active ? 1.5f : 1f, 4f);
        }

        private static void SetOptionalLabel(Label label, string text)
        {
            bool hasText = !string.IsNullOrWhiteSpace(text);
            label.text = hasText ? text : string.Empty;
            label.style.display = hasText ? DisplayStyle.Flex : DisplayStyle.None;
        }

        private static void ApplyBorder(VisualElement elem, Color color, float width, float radius)
        {
            elem.style.borderLeftColor = color;
            elem.style.borderRightColor = color;
            elem.style.borderTopColor = color;
            elem.style.borderBottomColor = color;
            elem.style.borderLeftWidth = width;
            elem.style.borderRightWidth = width;
            elem.style.borderTopWidth = width;
            elem.style.borderBottomWidth = width;
            elem.style.borderTopLeftRadius = radius;
            elem.style.borderTopRightRadius = radius;
            elem.style.borderBottomLeftRadius = radius;
            elem.style.borderBottomRightRadius = radius;
        }

        private static bool IsValidCell(int row, int col) =>
            row >= 0 && row < GridRows && col >= 0 && col < GridCols;

        private static bool IsValidMode(FormationMode mode) =>
            mode == FormationMode.Pve || mode == FormationMode.Arena || mode == FormationMode.Sheji ||
            mode == FormationMode.Sandtable || mode == FormationMode.Imperial;

        private static string GetModeLabel(FormationMode mode) => mode switch
        {
            FormationMode.Pve => "主线",
            FormationMode.Arena => "校场",
            FormationMode.Sheji => "社稷",
            FormationMode.Sandtable => "九州",
            FormationMode.Imperial => "皇城",
            _ => string.Empty
        };

        private static string GetSquadLabel(int index) => $"第{index + 1}队";
    }
}
