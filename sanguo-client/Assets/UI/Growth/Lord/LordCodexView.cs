using System;
using System.Collections.Generic;
using System.Globalization;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.Growth.Lord
{
    internal readonly struct LordCodexEntryView
    {
        public LordCodexEntryView(int generalId, string name, bool isCollected, int peakAwakening, int points)
        {
            GeneralId = generalId;
            Name = name ?? string.Empty;
            IsCollected = isCollected;
            PeakAwakening = peakAwakening;
            Points = points;
        }

        public int GeneralId { get; }
        public string Name { get; }
        public bool IsCollected { get; }
        public int PeakAwakening { get; }
        public int Points { get; }
    }

    internal sealed class LordCodexViewState
    {
        public LordCodexViewState(
            int collectedCount,
            int totalCount,
            int points,
            int level,
            int maxLevel,
            int pointsToNextLevel,
            int passiveBasisPoints,
            IReadOnlyList<LordCodexEntryView> entries)
        {
            CollectedCount = collectedCount;
            TotalCount = totalCount;
            Points = points;
            Level = level;
            MaxLevel = maxLevel;
            PointsToNextLevel = pointsToNextLevel;
            PassiveBasisPoints = passiveBasisPoints;
            Entries = entries ?? Array.Empty<LordCodexEntryView>();
        }

        public int CollectedCount { get; }
        public int TotalCount { get; }
        public int Points { get; }
        public int Level { get; }
        public int MaxLevel { get; }
        public int PointsToNextLevel { get; }
        public int PassiveBasisPoints { get; }
        public IReadOnlyList<LordCodexEntryView> Entries { get; }
    }

    internal sealed class LordCodexView : VisualElement
    {
        private const float RowHeight = 32f;
        private const float ColumnGap = 8f;
        private const float StatusColumnWidth = 80f;
        private const float AwakeningColumnWidth = 88f;
        private const float PointsColumnWidth = 72f;
        private const string ActiveClass = "player-hub-tab--active";

        private readonly Label _summaryLabel;
        private readonly Label _passiveLabel;
        private readonly Button _filterAllButton;
        private readonly Button _filterCollectedButton;
        private readonly VisualElement _headerRow;
        private readonly ListView _entriesList;
        private readonly Label _emptyStateLabel;
        private readonly List<LordCodexEntryView> _filteredEntries = new List<LordCodexEntryView>();

        private LordCodexViewState _state;
        private bool _collectedOnly;

        public LordCodexView()
        {
            name = "lordCodexView";
            style.flexDirection = FlexDirection.Column;
            style.flexGrow = 1f;
            style.flexShrink = 1f;
            style.minHeight = 0f;
            style.display = DisplayStyle.None;

            _summaryLabel = new Label { name = "lordCodexSummary" };
            _summaryLabel.AddToClassList("player-hub-heading");
            _summaryLabel.style.borderBottomWidth = 0f;
            _summaryLabel.style.paddingBottom = 0f;
            _summaryLabel.style.fontSize = 18f;
            _summaryLabel.style.whiteSpace = WhiteSpace.Normal;
            _summaryLabel.style.flexShrink = 0f;
            _summaryLabel.style.marginBottom = 2f;
            Add(_summaryLabel);

            _passiveLabel = new Label { name = "lordCodexPassive" };
            _passiveLabel.AddToClassList("player-hub-caption");
            _passiveLabel.style.fontSize = 16f;
            _passiveLabel.style.whiteSpace = WhiteSpace.Normal;
            _passiveLabel.style.flexShrink = 0f;
            _passiveLabel.style.marginBottom = 6f;
            Add(_passiveLabel);

            var filterBar = new VisualElement();
            filterBar.style.flexDirection = FlexDirection.Row;
            filterBar.style.flexShrink = 0f;
            filterBar.style.marginBottom = 6f;
            _filterAllButton = CreateFilterButton("lordCodexFilterAll", "全部", () => SetFilter(false));
            _filterAllButton.style.marginRight = 6f;
            _filterCollectedButton = CreateFilterButton("lordCodexFilterCollected", "已收录", () => SetFilter(true));
            filterBar.Add(_filterAllButton);
            filterBar.Add(_filterCollectedButton);
            Add(filterBar);

            _headerRow = BuildRow(isHeader: true);
            _headerRow.style.flexShrink = 0f;
            Add(_headerRow);

            _entriesList = new ListView
            {
                name = "lordCodexEntries",
                virtualizationMethod = CollectionVirtualizationMethod.FixedHeight,
                fixedItemHeight = RowHeight,
                selectionType = SelectionType.None,
                showAlternatingRowBackgrounds = AlternatingRowBackground.None,
                reorderable = false,
                makeItem = () => BuildRow(isHeader: false),
                bindItem = BindRow,
                itemsSource = _filteredEntries
            };
            _entriesList.style.flexGrow = 1f;
            _entriesList.style.flexShrink = 1f;
            _entriesList.style.minHeight = 0f;
            Add(_entriesList);

            _emptyStateLabel = new Label { name = "lordCodexEmptyState" };
            _emptyStateLabel.AddToClassList("player-hub-empty");
            _emptyStateLabel.style.display = DisplayStyle.None;
            Add(_emptyStateLabel);

            UpdateFilterButtons();
        }

        public void Show(LordCodexViewState state)
        {
            if (state == null)
            {
                style.display = DisplayStyle.None;
                if (_state == null)
                {
                    return;
                }

                _state = null;
                _collectedOnly = false;
                _filteredEntries.Clear();
                _entriesList.RefreshItems();
                UpdateFilterButtons();
                return;
            }

            style.display = DisplayStyle.Flex;
            if (ReferenceEquals(_state, state))
            {
                return;
            }

            _state = state;
            UpdateOverview(state);
            ApplyFilter(resetScroll: true);
        }

        private void SetFilter(bool collectedOnly)
        {
            if (_collectedOnly == collectedOnly)
            {
                return;
            }

            _collectedOnly = collectedOnly;
            ApplyFilter(resetScroll: true);
        }

        private void UpdateOverview(LordCodexViewState state)
        {
            string progress = state.Level >= state.MaxLevel
                ? "已满级"
                : $"距下级 {Math.Max(0, state.PointsToNextLevel)}";
            _summaryLabel.text =
                $"点将录 Lv.{state.Level}/{state.MaxLevel} · 收录 {state.CollectedCount}/{state.TotalCount} · 积分 {state.Points} · {progress}";

            string bonus = (state.PassiveBasisPoints / 100d).ToString("0.##", CultureInfo.InvariantCulture);
            _passiveLabel.text = $"全军攻击、防御、生命各 +{bonus}%";
        }

        private void ApplyFilter(bool resetScroll)
        {
            UpdateFilterButtons();
            _filteredEntries.Clear();

            if (_state != null)
            {
                IReadOnlyList<LordCodexEntryView> entries = _state.Entries;
                for (int i = 0; i < entries.Count; i++)
                {
                    LordCodexEntryView entry = entries[i];
                    if (!_collectedOnly || entry.IsCollected)
                    {
                        _filteredEntries.Add(entry);
                    }
                }
            }

            bool hasEntries = _filteredEntries.Count > 0;
            _headerRow.style.display = hasEntries ? DisplayStyle.Flex : DisplayStyle.None;
            _entriesList.style.display = hasEntries ? DisplayStyle.Flex : DisplayStyle.None;
            _emptyStateLabel.style.display = hasEntries ? DisplayStyle.None : DisplayStyle.Flex;
            if (!hasEntries)
            {
                _emptyStateLabel.text = _collectedOnly ? "暂无已收录武将" : "暂无点将录记录";
            }

            _entriesList.RefreshItems();
            if (resetScroll && hasEntries)
            {
                _entriesList.ScrollToItem(0);
            }
        }

        private void UpdateFilterButtons()
        {
            _filterAllButton.EnableInClassList(ActiveClass, !_collectedOnly);
            _filterCollectedButton.EnableInClassList(ActiveClass, _collectedOnly);
        }

        private void BindRow(VisualElement element, int index)
        {
            if (index < 0 || index >= _filteredEntries.Count || !(element.userData is RowCells cells))
            {
                return;
            }

            LordCodexEntryView entry = _filteredEntries[index];
            element.name = $"lordCodexEntry_{entry.GeneralId}";
            cells.Name.text = entry.Name;
            cells.Status.text = entry.IsCollected ? "已收录" : "未收录";
            cells.Awakening.text = entry.IsCollected
                ? entry.PeakAwakening.ToString(CultureInfo.InvariantCulture)
                : "—";
            cells.Points.text = entry.Points.ToString(CultureInfo.InvariantCulture);
        }

        private static VisualElement BuildRow(bool isHeader)
        {
            var row = new VisualElement();
            row.AddToClassList("player-hub-result-row");
            row.style.flexDirection = FlexDirection.Row;
            row.style.alignItems = Align.Center;
            row.style.flexWrap = Wrap.NoWrap;
            row.style.height = RowHeight;
            row.style.marginBottom = 0f;
            row.style.paddingTop = 0f;
            row.style.paddingBottom = 0f;

            string textClass = isHeader ? "player-hub-caption" : null;
            string statusClass = isHeader ? "player-hub-caption" : "player-hub-badge";
            var cells = new RowCells(
                CreateColumn(isHeader ? "武将" : string.Empty, 0f, TextAnchor.MiddleLeft, textClass, isFirst: true),
                CreateColumn(isHeader ? "状态" : string.Empty, StatusColumnWidth, TextAnchor.MiddleCenter, statusClass, isFirst: false),
                CreateColumn(isHeader ? "最高觉醒" : string.Empty, AwakeningColumnWidth, TextAnchor.MiddleCenter, textClass, isFirst: false),
                CreateColumn(isHeader ? "积分" : string.Empty, PointsColumnWidth, TextAnchor.MiddleRight, textClass, isFirst: false));

            if (!isHeader)
            {
                cells.Name.name = "lordCodexEntryName";
                cells.Status.name = "lordCodexEntryStatus";
                cells.Awakening.name = "lordCodexEntryPeakAwakening";
                cells.Points.name = "lordCodexEntryPoints";
            }

            row.Add(cells.Name);
            row.Add(cells.Status);
            row.Add(cells.Awakening);
            row.Add(cells.Points);
            row.userData = cells;
            return row;
        }

        private static Label CreateColumn(string text, float fixedWidth, TextAnchor align, string cssClass, bool isFirst)
        {
            var label = new Label(text);
            label.style.fontSize = 17f;
            if (!string.IsNullOrEmpty(cssClass))
            {
                label.AddToClassList(cssClass);
            }

            label.style.unityTextAlign = align;
            label.style.whiteSpace = WhiteSpace.NoWrap;
            label.style.overflow = Overflow.Hidden;
            label.style.textOverflow = TextOverflow.Ellipsis;
            label.style.marginLeft = isFirst ? 0f : ColumnGap;
            label.style.marginRight = 0f;

            if (fixedWidth > 0f)
            {
                label.style.flexGrow = 0f;
                label.style.flexShrink = 0f;
                label.style.width = fixedWidth;
                label.style.minWidth = fixedWidth;
            }
            else
            {
                label.style.flexGrow = 1f;
                label.style.flexShrink = 1f;
                label.style.flexBasis = 0f;
                label.style.minWidth = 0f;
            }

            return label;
        }

        private static Button CreateFilterButton(string elementName, string label, Action onClick)
        {
            var button = new Button(onClick) { name = elementName, text = label };
            button.AddToClassList("player-hub-tab");
            return button;
        }

        private sealed class RowCells
        {
            public RowCells(Label name, Label status, Label awakening, Label points)
            {
                Name = name;
                Status = status;
                Awakening = awakening;
                Points = points;
            }

            public Label Name { get; }
            public Label Status { get; }
            public Label Awakening { get; }
            public Label Points { get; }
        }
    }
}
