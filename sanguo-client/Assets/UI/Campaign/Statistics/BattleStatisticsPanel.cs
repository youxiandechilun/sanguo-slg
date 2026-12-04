using System;
using System.Collections.Generic;
using Sanguo.UI.PlayerHub;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.Campaign.Statistics
{
    public sealed class BattleStatisticsRow
    {
        public string Name { get; set; }
        public string DamageDealt { get; set; }
        public string DamageTaken { get; set; }
        public string Healing { get; set; }
    }

    public sealed class BattleStatisticsViewState
    {
        public string BattleTitle { get; set; }
        public IReadOnlyList<BattleStatisticsRow> AttackerRows { get; set; }
        public IReadOnlyList<BattleStatisticsRow> DefenderRows { get; set; }
        public string EmptyMessage { get; set; }
    }

    public sealed class BattleStatisticsPanel : IDisposable
    {
        private const string StyleSheetResourcePath = "SanguoBattleStatistics";

        private const string PanelTitle = "伤害统计";
        private const string AttackTabText = "进攻方";
        private const string DefenseTabText = "防守方";
        private const string HeaderNameText = "方阵";
        private const string HeaderDamageDealtText = "造成伤害";
        private const string HeaderDamageTakenText = "承受伤害";
        private const string HeaderHealingText = "治疗";
        private const string DefaultEmptyMessage = "暂无战斗伤害统计数据。";
        private const string MissingValuePlaceholder = "-";

        private const string RootElementName = "battleStatsRoot";
        private const string BattleTitleElementName = "battleStatsTitle";
        private const string TabsElementName = "battleStatsTabs";
        private const string AttackTabElementName = "battleStatsAttackTab";
        private const string DefenseTabElementName = "battleStatsDefenseTab";
        private const string TableElementName = "battleStatsTable";
        private const string HeaderElementName = "battleStatsHeader";
        private const string ListViewElementName = "battleStatsRows";
        private const string EmptyLabelElementName = "battleStatsEmpty";

        private const string RootClass = "battle-stats-root";
        private const string TitleClass = "battle-stats-title";
        private const string TabsClass = "battle-stats-tabs";
        private const string TabClass = "battle-stats-tab";
        private const string TabActiveClass = "battle-stats-tab--active";
        private const string TableClass = "battle-stats-table";
        private const string HeaderClass = "battle-stats-header";
        private const string HeaderCellClass = "battle-stats-header-cell";
        private const string ListClass = "battle-stats-list";
        private const string RowClass = "battle-stats-row";
        private const string RowEvenClass = "battle-stats-row--even";
        private const string CellClass = "battle-stats-cell";
        private const string NameColumnClass = "battle-stats-col-name";
        private const string MetricColumnClass = "battle-stats-col-metric";
        private const string DamageDealtColumnClass = "battle-stats-col-damage-dealt";
        private const string DamageTakenColumnClass = "battle-stats-col-damage-taken";
        private const string HealingColumnClass = "battle-stats-col-healing";
        private const string EmptyClass = "battle-stats-empty";

        private const float RowHeight = 42f;

        private enum CombatSide
        {
            Attacker = 0,
            Defender = 1
        }

        private sealed class RowVisualRefs
        {
            public VisualElement Container;
            public Label NameLabel;
            public Label DamageDealtLabel;
            public Label DamageTakenLabel;
            public Label HealingLabel;
        }

        private readonly PlayerHubShell _shell;
        private readonly VisualElement _root;
        private readonly Label _battleTitleLabel;
        private readonly Button _attackTab;
        private readonly Button _defenseTab;
        private readonly ListView _listView;
        private readonly Label _emptyLabel;

        private readonly List<BattleStatisticsRow> _attackerRows = new List<BattleStatisticsRow>();
        private readonly List<BattleStatisticsRow> _defenderRows = new List<BattleStatisticsRow>();
        private readonly List<BattleStatisticsRow> _displayedRows = new List<BattleStatisticsRow>();

        private CombatSide _selectedSide = CombatSide.Attacker;
        private string _emptyMessage = DefaultEmptyMessage;
        private bool _isVisible;
        private bool _disposed;

        public event Action CloseRequested;

        private BattleStatisticsPanel(PlayerHubShell shell)
        {
            _shell = shell;
            _shell.CloseRequested += OnShellCloseRequested;

            _root = new VisualElement { name = RootElementName };
            _root.AddToClassList(RootClass);

            StyleSheet styleSheet = Resources.Load<StyleSheet>(StyleSheetResourcePath);
            if (styleSheet != null)
            {
                _root.styleSheets.Add(styleSheet);
            }

            _battleTitleLabel = new Label { name = BattleTitleElementName };
            _battleTitleLabel.AddToClassList(TitleClass);
            _battleTitleLabel.style.display = DisplayStyle.None;
            _root.Add(_battleTitleLabel);

            VisualElement tabsRow = new VisualElement { name = TabsElementName };
            tabsRow.AddToClassList(TabsClass);

            _attackTab = CreateTabButton(AttackTabElementName, AttackTabText);
            _defenseTab = CreateTabButton(DefenseTabElementName, DefenseTabText);

            _attackTab.clicked += OnAttackTabClicked;
            _defenseTab.clicked += OnDefenseTabClicked;
            _attackTab.RegisterCallback<KeyDownEvent>(OnTabKeyDown);
            _defenseTab.RegisterCallback<KeyDownEvent>(OnTabKeyDown);
            _attackTab.RegisterCallback<NavigationMoveEvent>(OnTabNavigationMove);
            _defenseTab.RegisterCallback<NavigationMoveEvent>(OnTabNavigationMove);

            tabsRow.Add(_attackTab);
            tabsRow.Add(_defenseTab);
            _root.Add(tabsRow);

            VisualElement tableContainer = new VisualElement { name = TableElementName };
            tableContainer.AddToClassList(TableClass);

            VisualElement headerRow = CreateHeaderRow();
            tableContainer.Add(headerRow);

            _listView = new ListView
            {
                name = ListViewElementName,
                itemsSource = _displayedRows,
                virtualizationMethod = CollectionVirtualizationMethod.FixedHeight,
                fixedItemHeight = RowHeight,
                selectionType = SelectionType.None,
                showAlternatingRowBackgrounds = AlternatingRowBackground.None,
                reorderable = false,
                makeItem = CreateRowElement,
                bindItem = BindRowElement,
                unbindItem = UnbindRowElement,
                destroyItem = DestroyRowElement
            };
            _listView.AddToClassList(ListClass);
            _listView.style.width = Length.Percent(100f);
            _listView.style.minWidth = 0f;
            _listView.style.maxWidth = StyleKeyword.None;
            _listView.style.marginRight = 0f;
            _listView.style.flexGrow = 1f;
            _listView.style.display = DisplayStyle.None;
            tableContainer.Add(_listView);

            _emptyLabel = new Label(DefaultEmptyMessage) { name = EmptyLabelElementName };
            _emptyLabel.AddToClassList(EmptyClass);
            _emptyLabel.style.display = DisplayStyle.None;
            tableContainer.Add(_emptyLabel);

            _root.Add(tableContainer);
            _shell.Body.Add(_root);

            UpdateTabVisualState();
        }

        public static BattleStatisticsPanel TryMount(VisualElement host)
        {
            if (host == null)
            {
                return null;
            }

            PlayerHubShell shell = PlayerHubShell.TryMount(host, PanelTitle);
            if (shell == null)
            {
                return null;
            }

            if (shell.Body == null)
            {
                shell.Dispose();
                return null;
            }

            return new BattleStatisticsPanel(shell);
        }

        public void Show(BattleStatisticsViewState state)
        {
            if (_disposed)
            {
                return;
            }

            bool wasVisible = _isVisible;
            _isVisible = true;

            UpdateBattleTitle(state != null ? state.BattleTitle : null);
            _emptyMessage = ResolveEmptyMessage(state != null ? state.EmptyMessage : null);

            PopulateUsableRows(state != null ? state.AttackerRows : null, _attackerRows);
            PopulateUsableRows(state != null ? state.DefenderRows : null, _defenderRows);

            if (!wasVisible)
            {
                _selectedSide = CombatSide.Attacker;
            }

            ApplySelectedSide(resetScroll: true);
            _shell.Show();
        }

        public void Hide()
        {
            if (_disposed)
            {
                return;
            }

            _isVisible = false;
            _shell.Hide();
        }

        public void Dispose()
        {
            if (_disposed)
            {
                return;
            }

            _disposed = true;
            _isVisible = false;

            _shell.CloseRequested -= OnShellCloseRequested;

            _attackTab.clicked -= OnAttackTabClicked;
            _defenseTab.clicked -= OnDefenseTabClicked;
            _attackTab.UnregisterCallback<KeyDownEvent>(OnTabKeyDown);
            _defenseTab.UnregisterCallback<KeyDownEvent>(OnTabKeyDown);
            _attackTab.UnregisterCallback<NavigationMoveEvent>(OnTabNavigationMove);
            _defenseTab.UnregisterCallback<NavigationMoveEvent>(OnTabNavigationMove);

            _listView.itemsSource = null;
            _listView.makeItem = null;
            _listView.bindItem = null;
            _listView.unbindItem = null;
            _listView.destroyItem = null;

            _attackerRows.Clear();
            _defenderRows.Clear();
            _displayedRows.Clear();
            CloseRequested = null;

            _root.RemoveFromHierarchy();
            _shell.Dispose();
        }

        private void OnShellCloseRequested()
        {
            if (_disposed)
            {
                return;
            }

            CloseRequested?.Invoke();
        }

        private void OnAttackTabClicked()
        {
            SelectSide(CombatSide.Attacker, focusTab: false);
        }

        private void OnDefenseTabClicked()
        {
            SelectSide(CombatSide.Defender, focusTab: false);
        }

        private void OnTabKeyDown(KeyDownEvent evt)
        {
            if (_disposed || evt == null)
            {
                return;
            }

            switch (evt.keyCode)
            {
                case KeyCode.LeftArrow:
                case KeyCode.Home:
                    SelectSide(CombatSide.Attacker, focusTab: true);
                    evt.StopPropagation();
                    break;
                case KeyCode.RightArrow:
                case KeyCode.End:
                    SelectSide(CombatSide.Defender, focusTab: true);
                    evt.StopPropagation();
                    break;
            }
        }

        private void OnTabNavigationMove(NavigationMoveEvent evt)
        {
            if (_disposed || evt == null)
            {
                return;
            }

            if (evt.direction == NavigationMoveEvent.Direction.Left)
            {
                SelectSide(CombatSide.Attacker, focusTab: true);
                evt.StopPropagation();
            }
            else if (evt.direction == NavigationMoveEvent.Direction.Right)
            {
                SelectSide(CombatSide.Defender, focusTab: true);
                evt.StopPropagation();
            }
        }

        private void SelectSide(CombatSide side, bool focusTab)
        {
            if (_disposed)
            {
                return;
            }

            bool changed = _selectedSide != side;
            _selectedSide = side;

            if (changed)
            {
                ApplySelectedSide(resetScroll: true);
            }

            if (focusTab)
            {
                Button targetTab = side == CombatSide.Attacker ? _attackTab : _defenseTab;
                targetTab.Focus();
            }
        }

        private void ApplySelectedSide(bool resetScroll)
        {
            UpdateTabVisualState();

            _displayedRows.Clear();
            List<BattleStatisticsRow> source = _selectedSide == CombatSide.Attacker ? _attackerRows : _defenderRows;
            for (int i = 0; i < source.Count; i++)
            {
                _displayedRows.Add(source[i]);
            }

            bool hasRows = _displayedRows.Count > 0;
            _listView.style.display = hasRows ? DisplayStyle.Flex : DisplayStyle.None;
            _emptyLabel.text = _emptyMessage;
            _emptyLabel.style.display = hasRows ? DisplayStyle.None : DisplayStyle.Flex;

            _listView.RefreshItems();
            if (resetScroll && hasRows)
            {
                _listView.ScrollToItem(0);
            }
        }

        private void UpdateTabVisualState()
        {
            bool isAttacker = _selectedSide == CombatSide.Attacker;
            ToggleClass(_attackTab, TabActiveClass, isAttacker);
            ToggleClass(_defenseTab, TabActiveClass, !isAttacker);
        }

        private void UpdateBattleTitle(string battleTitle)
        {
            if (string.IsNullOrWhiteSpace(battleTitle))
            {
                _battleTitleLabel.text = string.Empty;
                _battleTitleLabel.tooltip = string.Empty;
                _battleTitleLabel.style.display = DisplayStyle.None;
                return;
            }

            _battleTitleLabel.text = battleTitle;
            _battleTitleLabel.tooltip = battleTitle;
            _battleTitleLabel.style.display = DisplayStyle.Flex;
        }

        private static string ResolveEmptyMessage(string emptyMessage)
        {
            return string.IsNullOrWhiteSpace(emptyMessage) ? DefaultEmptyMessage : emptyMessage;
        }

        private static void PopulateUsableRows(IReadOnlyList<BattleStatisticsRow> source, List<BattleStatisticsRow> destination)
        {
            destination.Clear();
            if (source == null)
            {
                return;
            }

            int count = source.Count;
            for (int i = 0; i < count; i++)
            {
                BattleStatisticsRow row = source[i];
                if (IsUsableRow(row))
                {
                    destination.Add(row);
                }
            }
        }

        private static bool IsUsableRow(BattleStatisticsRow row)
        {
            if (row == null)
            {
                return false;
            }

            return !string.IsNullOrWhiteSpace(row.Name) ||
                   !string.IsNullOrWhiteSpace(row.DamageDealt) ||
                   !string.IsNullOrWhiteSpace(row.DamageTaken) ||
                   !string.IsNullOrWhiteSpace(row.Healing);
        }

        private static Button CreateTabButton(string elementName, string labelText)
        {
            Button button = new Button
            {
                name = elementName,
                text = labelText,
                focusable = true
            };
            button.AddToClassList(TabClass);
            return button;
        }

        private static VisualElement CreateHeaderRow()
        {
            VisualElement header = new VisualElement { name = HeaderElementName };
            header.AddToClassList(HeaderClass);

            Label nameHeader = CreateHeaderCell(HeaderNameText, NameColumnClass);
            Label damageDealtHeader = CreateHeaderCell(HeaderDamageDealtText, MetricColumnClass, DamageDealtColumnClass);
            Label damageTakenHeader = CreateHeaderCell(HeaderDamageTakenText, MetricColumnClass, DamageTakenColumnClass);
            Label healingHeader = CreateHeaderCell(HeaderHealingText, MetricColumnClass, HealingColumnClass);

            header.Add(nameHeader);
            header.Add(damageDealtHeader);
            header.Add(damageTakenHeader);
            header.Add(healingHeader);
            return header;
        }

        private static Label CreateHeaderCell(string text, string primaryColumnClass, string secondaryColumnClass = null)
        {
            Label label = new Label(text);
            label.AddToClassList(HeaderCellClass);
            label.AddToClassList(primaryColumnClass);
            if (!string.IsNullOrEmpty(secondaryColumnClass))
            {
                label.AddToClassList(secondaryColumnClass);
            }

            return label;
        }

        private static VisualElement CreateRowElement()
        {
            VisualElement rowElement = new VisualElement();
            rowElement.AddToClassList(RowClass);

            Label nameLabel = CreateDataCell(NameColumnClass);
            Label damageDealtLabel = CreateDataCell(MetricColumnClass, DamageDealtColumnClass);
            Label damageTakenLabel = CreateDataCell(MetricColumnClass, DamageTakenColumnClass);
            Label healingLabel = CreateDataCell(MetricColumnClass, HealingColumnClass);

            rowElement.Add(nameLabel);
            rowElement.Add(damageDealtLabel);
            rowElement.Add(damageTakenLabel);
            rowElement.Add(healingLabel);

            rowElement.userData = new RowVisualRefs
            {
                Container = rowElement,
                NameLabel = nameLabel,
                DamageDealtLabel = damageDealtLabel,
                DamageTakenLabel = damageTakenLabel,
                HealingLabel = healingLabel
            };

            return rowElement;
        }

        private static Label CreateDataCell(string primaryColumnClass, string secondaryColumnClass = null)
        {
            Label label = new Label();
            label.AddToClassList(CellClass);
            label.AddToClassList(primaryColumnClass);
            if (!string.IsNullOrEmpty(secondaryColumnClass))
            {
                label.AddToClassList(secondaryColumnClass);
            }

            return label;
        }

        private void BindRowElement(VisualElement element, int index)
        {
            if (element == null || !(element.userData is RowVisualRefs refs))
            {
                return;
            }

            if (index < 0 || index >= _displayedRows.Count)
            {
                ClearRowRefs(refs);
                return;
            }

            BattleStatisticsRow row = _displayedRows[index];
            ToggleClass(refs.Container, RowEvenClass, (index & 1) == 1);

            ApplyCellValue(refs.NameLabel, row.Name);
            ApplyCellValue(refs.DamageDealtLabel, row.DamageDealt);
            ApplyCellValue(refs.DamageTakenLabel, row.DamageTaken);
            ApplyCellValue(refs.HealingLabel, row.Healing);
        }

        private static void UnbindRowElement(VisualElement element, int index)
        {
            if (element == null || !(element.userData is RowVisualRefs refs))
            {
                return;
            }

            ClearRowRefs(refs);
        }

        private static void DestroyRowElement(VisualElement element)
        {
            if (element == null)
            {
                return;
            }

            if (element.userData is RowVisualRefs refs)
            {
                ClearRowRefs(refs);
            }

            element.userData = null;
        }

        private static void ClearRowRefs(RowVisualRefs refs)
        {
            refs.Container.RemoveFromClassList(RowEvenClass);

            refs.NameLabel.text = string.Empty;
            refs.NameLabel.tooltip = string.Empty;
            refs.DamageDealtLabel.text = string.Empty;
            refs.DamageDealtLabel.tooltip = string.Empty;
            refs.DamageTakenLabel.text = string.Empty;
            refs.DamageTakenLabel.tooltip = string.Empty;
            refs.HealingLabel.text = string.Empty;
            refs.HealingLabel.tooltip = string.Empty;
        }

        private static void ApplyCellValue(Label label, string rawValue)
        {
            if (string.IsNullOrWhiteSpace(rawValue))
            {
                label.text = MissingValuePlaceholder;
                label.tooltip = string.Empty;
                return;
            }

            label.text = rawValue;
            label.tooltip = rawValue;
        }

        private static void ToggleClass(VisualElement element, string className, bool active)
        {
            if (active)
            {
                element.AddToClassList(className);
            }
            else
            {
                element.RemoveFromClassList(className);
            }
        }
    }
}
