using System;
using System.Collections.Generic;
using System.Text;
using Sanguo.UI;
using Sanguo.UI.PlayerHub;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.Generals.Archive
{
    public sealed class GeneralArchiveRow
    {
        public int Id { get; set; }
        public string Name { get; set; } = string.Empty;
        public string Faction { get; set; } = string.Empty;
        public string Troop { get; set; } = string.Empty;
        public string QualityLabel { get; set; } = string.Empty;
        public int Aptitude { get; set; }
        public int MaxLevel { get; set; }
        public string ObtainChannel { get; set; } = string.Empty;
        public bool IsOwned { get; set; }
    }

    public sealed class GeneralArchivePanel : IDisposable
    {
        private sealed class RowVisuals
        {
            public readonly Label Name;
            public readonly Label Id;
            public readonly Label Owned;

            public RowVisuals(Label name, Label id, Label owned)
            {
                Name = name;
                Id = id;
                Owned = owned;
            }
        }

        private static readonly List<string> FactionChoices = new List<string> { "全部阵营", "魏", "蜀", "吴", "群" };
        private static readonly string[] FactionIds = { "", "wei", "shu", "wu", "qun" };
        private static readonly List<string> TroopChoices = new List<string> { "全部兵种", "枪兵", "盾兵", "骑兵", "弓兵" };
        private static readonly string[] TroopIds = { "", "spear", "shield", "cav", "archer" };

        private readonly PlayerHubShell _shell;
        private readonly List<GeneralArchiveRow> _allRows = new List<GeneralArchiveRow>();
        private readonly List<GeneralArchiveRow> _filteredRows = new List<GeneralArchiveRow>();
        private readonly Dictionary<int, string> _rowIdLabels = new Dictionary<int, string>();
        private readonly StringBuilder _searchBuffer = new StringBuilder(32);

        private VisualElement _root;
        private Label _countLabel;
        private Label _ownedCountLabel;
        private TextField _searchField;
        private DropdownField _factionFilter;
        private DropdownField _troopFilter;
        private ListView _listView;
        private Label _emptyLabel;
        private VisualElement _detailPanel;
        private VisualElement _detailAvatar;
        private Label _detailName;
        private Label _detailId;
        private Label _detailOwned;
        private Label _detailFaction;
        private Label _detailTroop;
        private Label _detailQuality;
        private Label _detailAptitude;
        private Label _detailMaxLevel;
        private Label _detailObtain;

        private int? _selectedId;
        private bool _mounted;
        private bool _disposed;

        public event Action CloseRequested;

        private GeneralArchivePanel(PlayerHubShell shell)
        {
            _shell = shell;

            var styleSheet = Resources.Load<StyleSheet>("SanguoGeneralArchive");

            _root = new VisualElement { name = "generalArchiveRoot" };
            _root.AddToClassList("archive-root");
            if (styleSheet != null && !_root.styleSheets.Contains(styleSheet))
                _root.styleSheets.Add(styleSheet);

            BuildLayout();
            _shell.Body.Add(_root);
            _shell.CloseRequested += OnShellCloseRequested;
            ClearDetail();
            _mounted = true;
        }

        public static GeneralArchivePanel TryMount(VisualElement host)
        {
            if (host == null)
                return null;

            var shell = PlayerHubShell.TryMount(host, "武将图鉴");
            if (shell == null)
                return null;

            return new GeneralArchivePanel(shell);
        }

        public void Show(IReadOnlyList<GeneralArchiveRow> rows)
        {
            if (_disposed || !_mounted)
                return;

            _allRows.Clear();
            _rowIdLabels.Clear();
            if (rows != null)
            {
                for (int i = 0; i < rows.Count; i++)
                {
                    GeneralArchiveRow row = rows[i];
                    if (row != null)
                    {
                        _allRows.Add(row);
                        if (!_rowIdLabels.ContainsKey(row.Id))
                            _rowIdLabels.Add(row.Id, $"ID {row.Id}");
                    }
                }
            }

            ApplyFiltersAndRefresh();
            _shell.Show();
        }

        public void Hide()
        {
            if (_disposed || !_mounted)
                return;
            _shell.Hide();
        }

        public void Dispose()
        {
            if (_disposed)
                return;
            _disposed = true;

            if (_mounted)
            {
                _searchField.UnregisterValueChangedCallback(OnFilterChanged);
                _factionFilter.UnregisterValueChangedCallback(OnFilterChanged);
                _troopFilter.UnregisterValueChangedCallback(OnFilterChanged);
                _listView.selectionChanged -= OnSelectionChanged;
                _shell.CloseRequested -= OnShellCloseRequested;
                _root?.RemoveFromHierarchy();
                _mounted = false;
            }

            _allRows.Clear();
            _rowIdLabels.Clear();
            _filteredRows.Clear();
            _selectedId = null;
            CloseRequested = null;
            _shell.Dispose();
        }

        private void BuildLayout()
        {
            var statsBar = new VisualElement();
            statsBar.AddToClassList("archive-stats");
            _countLabel = new Label("当前 0 / 0") { name = "generalArchiveCount" };
            _countLabel.AddToClassList("archive-stat-item");
            _ownedCountLabel = new Label("已拥有 0 / 0") { name = "generalArchiveOwnedCount" };
            _ownedCountLabel.AddToClassList("archive-stat-item");
            _ownedCountLabel.AddToClassList("archive-stat-owned");
            statsBar.Add(_countLabel);
            statsBar.Add(_ownedCountLabel);
            _root.Add(statsBar);

            var toolbar = new VisualElement();
            toolbar.AddToClassList("archive-toolbar");
            _searchField = new TextField { name = "generalArchiveSearch", isDelayed = false };
            _searchField.textEdition.placeholder = "搜索武将名或ID";
            _searchField.AddToClassList("archive-search");
            _factionFilter = new DropdownField(FactionChoices, 0) { name = "generalArchiveFaction" };
            _factionFilter.AddToClassList("archive-filter");
            _troopFilter = new DropdownField(TroopChoices, 0) { name = "generalArchiveTroop" };
            _troopFilter.AddToClassList("archive-filter");
            toolbar.Add(_searchField);
            toolbar.Add(_factionFilter);
            toolbar.Add(_troopFilter);
            _root.Add(toolbar);

            var content = new VisualElement();
            content.AddToClassList("archive-content");

            var listPane = new VisualElement();
            listPane.AddToClassList("archive-list-pane");
            _listView = new ListView
            {
                name = "generalArchiveRows",
                selectionType = SelectionType.Single,
                virtualizationMethod = CollectionVirtualizationMethod.FixedHeight,
                fixedItemHeight = 44f,
                itemsSource = _filteredRows,
                makeItem = MakeRowElement,
                bindItem = BindRowElement
            };
            _listView.AddToClassList("archive-list");
            _emptyLabel = new Label("暂无符合条件的武将") { name = "generalArchiveEmpty" };
            _emptyLabel.AddToClassList("archive-empty");
            _emptyLabel.style.display = DisplayStyle.None;
            listPane.Add(_listView);
            listPane.Add(_emptyLabel);

            var detailPane = new VisualElement();
            detailPane.AddToClassList("archive-detail-pane");
            _detailPanel = new VisualElement { name = "generalArchiveDetail" };
            _detailPanel.AddToClassList("archive-detail");

            var head = new VisualElement();
            head.AddToClassList("archive-detail-head");
            _detailAvatar = new VisualElement { name = "generalArchiveDetailAvatar" };
            _detailAvatar.AddToClassList("archive-detail-avatar");
            var meta = new VisualElement();
            meta.AddToClassList("archive-detail-meta");
            _detailName = new Label { name = "generalArchiveDetailName" };
            _detailName.AddToClassList("archive-detail-name");
            var subRow = new VisualElement();
            subRow.AddToClassList("archive-detail-subrow");
            _detailId = new Label();
            _detailId.AddToClassList("archive-detail-id");
            _detailOwned = new Label { name = "generalArchiveDetailOwned" };
            _detailOwned.AddToClassList("archive-detail-owned");
            subRow.Add(_detailId);
            subRow.Add(_detailOwned);
            meta.Add(_detailName);
            meta.Add(subRow);
            head.Add(_detailAvatar);
            head.Add(meta);
            _detailPanel.Add(head);

            var grid = new VisualElement();
            grid.AddToClassList("archive-detail-grid");
            _detailFaction = AddDetailField(grid, "阵营", false);
            _detailTroop = AddDetailField(grid, "兵种", false);
            _detailQuality = AddDetailField(grid, "品质", false);
            _detailAptitude = AddDetailField(grid, "资质", false);
            _detailMaxLevel = AddDetailField(grid, "等级上限", false);
            _detailObtain = AddDetailField(grid, "获取途径", true);
            _detailPanel.Add(grid);

            detailPane.Add(_detailPanel);
            content.Add(listPane);
            content.Add(detailPane);
            _root.Add(content);

            _searchField.RegisterValueChangedCallback(OnFilterChanged);
            _factionFilter.RegisterValueChangedCallback(OnFilterChanged);
            _troopFilter.RegisterValueChangedCallback(OnFilterChanged);
            _listView.selectionChanged += OnSelectionChanged;
        }

        private static Label AddDetailField(VisualElement parent, string caption, bool fullWidth)
        {
            var field = new VisualElement();
            field.AddToClassList("archive-field");
            if (fullWidth)
                field.AddToClassList("archive-field-wide");
            var key = new Label(caption);
            key.AddToClassList("archive-field-key");
            var val = new Label();
            val.AddToClassList("archive-field-val");
            field.Add(key);
            field.Add(val);
            parent.Add(field);
            return val;
        }

        private VisualElement MakeRowElement()
        {
            var row = new VisualElement();
            row.AddToClassList("archive-row");
            var name = new Label();
            name.AddToClassList("archive-row-name");
            var id = new Label();
            id.AddToClassList("archive-row-id");
            var owned = new Label();
            owned.AddToClassList("archive-row-owned");
            row.Add(name);
            row.Add(id);
            row.Add(owned);
            row.userData = new RowVisuals(name, id, owned);
            return row;
        }

        private void BindRowElement(VisualElement element, int index)
        {
            if (!(element.userData is RowVisuals visuals))
                return;

            if (index < 0 || index >= _filteredRows.Count)
            {
                ResetRowVisuals(visuals);
                return;
            }

            var row = _filteredRows[index];
            var nameText = FallbackText(row.Name);
            if (visuals.Name.text != nameText)
                visuals.Name.text = nameText;

            var idText = _rowIdLabels[row.Id];
            if (visuals.Id.text != idText)
                visuals.Id.text = idText;

            var ownedText = row.IsOwned ? "已拥有" : "未拥有";
            if (visuals.Owned.text != ownedText)
            {
                visuals.Owned.text = ownedText;
                visuals.Owned.EnableInClassList("is-owned", row.IsOwned);
                visuals.Owned.EnableInClassList("is-unowned", !row.IsOwned);
            }
        }

        private static void ResetRowVisuals(RowVisuals visuals)
        {
            visuals.Name.text = string.Empty;
            visuals.Id.text = string.Empty;
            visuals.Owned.text = string.Empty;
            visuals.Owned.EnableInClassList("is-owned", false);
            visuals.Owned.EnableInClassList("is-unowned", false);
        }

        private void OnFilterChanged(ChangeEvent<string> _) => ApplyFiltersAndRefresh();

        private void OnShellCloseRequested() => CloseRequested?.Invoke();

        private void OnSelectionChanged(IEnumerable<object> selection)
        {
            foreach (var item in selection)
            {
                if (item is GeneralArchiveRow row)
                {
                    _selectedId = row.Id;
                    BindDetail(row);
                    return;
                }
            }

            _selectedId = null;
            ClearDetail();
        }

        private void ApplyFiltersAndRefresh()
        {
            int total = _allRows.Count;
            int ownedTotal = 0;
            string rawQuery = (_searchField.value ?? string.Empty).Trim();
            string normalizedQuery = NormalizeSearch(rawQuery);
            string factionTarget = (uint)_factionFilter.index < (uint)FactionIds.Length ? FactionIds[_factionFilter.index] : string.Empty;
            string troopTarget = (uint)_troopFilter.index < (uint)TroopIds.Length ? TroopIds[_troopFilter.index] : string.Empty;

            _filteredRows.Clear();
            for (int i = 0; i < total; i++)
            {
                var row = _allRows[i];
                if (row.IsOwned)
                    ownedTotal++;

                if (factionTarget.Length > 0 && !string.Equals(NormalizeFactionId(row.Faction), factionTarget, StringComparison.Ordinal))
                    continue;
                if (troopTarget.Length > 0 && !string.Equals(NormalizeTroopId(row.Troop), troopTarget, StringComparison.Ordinal))
                    continue;
                if (rawQuery.Length > 0 && !MatchesSearch(row, rawQuery, normalizedQuery))
                    continue;

                _filteredRows.Add(row);
            }

            _countLabel.text = $"当前 {_filteredRows.Count} / {total}";
            _ownedCountLabel.text = $"已拥有 {ownedTotal} / {total}";
            _listView.RefreshItems();

            if (_filteredRows.Count == 0)
            {
                _selectedId = null;
                _listView.ClearSelection();
                _listView.style.display = DisplayStyle.None;
                _emptyLabel.style.display = DisplayStyle.Flex;
                ClearDetail();
                return;
            }

            _listView.style.display = DisplayStyle.Flex;
            _emptyLabel.style.display = DisplayStyle.None;

            int targetIndex = 0;
            if (_selectedId.HasValue)
            {
                for (int i = 0; i < _filteredRows.Count; i++)
                {
                    if (_filteredRows[i].Id == _selectedId.Value)
                    {
                        targetIndex = i;
                        break;
                    }
                }
            }

            var current = _filteredRows[targetIndex];
            _selectedId = current.Id;
            _listView.SetSelectionWithoutNotify(new[] { targetIndex });
            BindDetail(current);
        }

        private void BindDetail(GeneralArchiveRow row)
        {
            if (row == null)
            {
                ClearDetail();
                return;
            }

            _detailPanel.style.display = DisplayStyle.Flex;
            _detailAvatar.style.backgroundImage = StyleKeyword.Null;
            GeneralPortraitView.ApplyRosterAvatar(_detailAvatar, row.Id);

            _detailName.text = FallbackText(row.Name);
            _detailId.text = $"ID {row.Id}";
            _detailOwned.text = row.IsOwned ? "已拥有" : "未拥有";
            _detailOwned.EnableInClassList("is-owned", row.IsOwned);
            _detailOwned.EnableInClassList("is-unowned", !row.IsOwned);
            _detailFaction.text = FormatFaction(row.Faction);
            _detailTroop.text = FormatTroop(row.Troop);
            _detailQuality.text = FallbackText(row.QualityLabel);
            _detailAptitude.text = row.Aptitude.ToString();
            _detailMaxLevel.text = row.MaxLevel.ToString();
            _detailObtain.text = FormatObtainChannel(row.ObtainChannel);
        }

        private void ClearDetail()
        {
            _detailPanel.style.display = DisplayStyle.None;
            _detailAvatar.style.backgroundImage = StyleKeyword.Null;
            _detailName.text = string.Empty;
            _detailId.text = string.Empty;
            _detailOwned.text = string.Empty;
            _detailOwned.EnableInClassList("is-owned", false);
            _detailOwned.EnableInClassList("is-unowned", false);
            _detailFaction.text = string.Empty;
            _detailTroop.text = string.Empty;
            _detailQuality.text = string.Empty;
            _detailAptitude.text = string.Empty;
            _detailMaxLevel.text = string.Empty;
            _detailObtain.text = string.Empty;
        }

        private bool MatchesSearch(GeneralArchiveRow row, string rawQuery, string normalizedQuery)
        {
            if (row.Id.ToString().IndexOf(rawQuery, StringComparison.OrdinalIgnoreCase) >= 0)
                return true;
            if (normalizedQuery.Length == 0 || string.IsNullOrEmpty(row.Name))
                return false;
            return NormalizeSearch(row.Name).IndexOf(normalizedQuery, StringComparison.OrdinalIgnoreCase) >= 0;
        }

        private string NormalizeSearch(string value)
        {
            if (string.IsNullOrEmpty(value))
                return string.Empty;

            _searchBuffer.Clear();
            for (int i = 0; i < value.Length; i++)
            {
                char c = value[i];
                if (char.IsWhiteSpace(c) || c == '·' || c == '•' || c == '・' || c == '-' || c == '—' || c == '－')
                    continue;
                _searchBuffer.Append(c);
            }
            return _searchBuffer.ToString();
        }

        private static string NormalizeFactionId(string faction)
        {
            switch ((faction ?? string.Empty).Trim().ToLowerInvariant())
            {
                case "wei": case "魏": return "wei";
                case "shu": case "蜀": return "shu";
                case "wu": case "吴": return "wu";
                case "qun": case "群": return "qun";
                default: return string.Empty;
            }
        }

        private static string FormatFaction(string faction)
        {
            switch (NormalizeFactionId(faction))
            {
                case "wei": return "魏";
                case "shu": return "蜀";
                case "wu": return "吴";
                case "qun": return "群";
                default: return FallbackText(faction);
            }
        }

        private static string NormalizeTroopId(string troop)
        {
            switch ((troop ?? string.Empty).Trim().ToLowerInvariant())
            {
                case "spear": case "枪": return "spear";
                case "shield": case "盾": return "shield";
                case "cav": case "骑": return "cav";
                case "archer": case "弓": return "archer";
                default: return string.Empty;
            }
        }

        private static string FormatTroop(string troop)
        {
            switch (NormalizeTroopId(troop))
            {
                case "spear": return "枪";
                case "shield": return "盾";
                case "cav": return "骑";
                case "archer": return "弓";
                default: return FallbackText(troop);
            }
        }

        private static string FormatObtainChannel(string channel)
        {
            switch ((channel ?? string.Empty).Trim().ToLowerInvariant())
            {
                case "normal_recruit": return "普通招募";
                case "advanced_recruit": return "高级招募";
                case "recharge_rank": return "充值排行";
                default: return FallbackText(channel);
            }
        }

        private static string FallbackText(string value) => string.IsNullOrWhiteSpace(value) ? "—" : value;
    }
}
