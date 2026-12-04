using System;
using System.Collections.Generic;
using Sanguo.UI.PlayerHub;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.BattleHistory
{
    public class BattleHistoryViewState
    {
        public IReadOnlyList<BattleHistoryRow> Reports { get; set; }
        public int RetentionDays { get; set; }
        public int Limit { get; set; }
    }

    public class BattleHistoryRow
    {
        public string Id { get; set; }
        public string ModeName { get; set; }
        public string TimeText { get; set; }
        public string OutcomeText { get; set; }
        public bool CanReplay { get; set; } = true;
    }

    public sealed class BattleHistoryPanel : IDisposable
    {
        private const string PanelTitle = "战报录";
        private const string HeadingText = "近期战报";
        private const string EmptyText = "暂无战报记录";
        private const string ReplayButtonText = "回放";

        private const string RetentionLabelName = "battleHistoryRetention";
        private const string ListViewName = "battleHistoryList";
        private const string EmptyLabelName = "battleHistoryEmpty";
        private const string ReplayButtonName = "battleHistoryReplayButton";
        private const string ModeLabelName = "battleHistoryMode";
        private const string TimeLabelName = "battleHistoryTime";
        private const string OutcomeLabelName = "battleHistoryOutcome";

        private const float RowHeight = 56f;

        private readonly PlayerHubShell _shell;
        private readonly VisualElement _root;
        private readonly Label _retentionLabel;
        private readonly ListView _listView;
        private readonly Label _emptyLabel;
        private readonly List<BoundRow> _rows = new List<BoundRow>();

        private ScrollView _scrollView;
        private bool _hasLoadedContent;
        private bool _isRefreshing;
        private bool _disposed;

        public event Action<string> ReplayRequested;
        public event Action CloseRequested;
        public event Action RetryRequested;

        private BattleHistoryPanel(PlayerHubShell shell)
        {
            _shell = shell;
            _shell.CloseRequested += OnShellCloseRequested;
            _shell.RetryRequested += OnShellRetryRequested;

            _root = new VisualElement();
            _root.style.flexGrow = 1f;

            var heading = new Label(HeadingText);
            heading.AddToClassList("player-hub-heading");
            _root.Add(heading);

            _retentionLabel = new Label { name = RetentionLabelName };
            _retentionLabel.AddToClassList("player-hub-caption");
            _retentionLabel.style.display = DisplayStyle.None;
            _root.Add(_retentionLabel);

            _listView = new ListView
            {
                name = ListViewName,
                itemsSource = _rows,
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
            _listView.AddToClassList("player-hub-list");
            _listView.style.width = Length.Percent(100f);
            _listView.style.minWidth = 0f;
            _listView.style.maxWidth = StyleKeyword.None;
            _listView.style.marginRight = 0f;
            _listView.style.flexGrow = 1f;
            _listView.style.display = DisplayStyle.None;
            _root.Add(_listView);

            _emptyLabel = new Label(EmptyText) { name = EmptyLabelName };
            _emptyLabel.AddToClassList("player-hub-empty");
            _emptyLabel.style.display = DisplayStyle.None;
            _root.Add(_emptyLabel);

            _shell.Body.Add(_root);
        }

        public static BattleHistoryPanel TryMount(VisualElement host)
        {
            if (host == null)
            {
                return null;
            }

            var shell = PlayerHubShell.TryMount(host, PanelTitle);
            if (shell == null)
            {
                return null;
            }

            if (shell.Body == null)
            {
                shell.Dispose();
                return null;
            }

            return new BattleHistoryPanel(shell);
        }

        public void Show(BattleHistoryViewState state)
        {
            if (_disposed)
            {
                return;
            }

            _scrollView ??= _listView.Q<ScrollView>();
            bool restoreScroll = _hasLoadedContent && _rows.Count > 0 && _scrollView != null;
            Vector2 previousScroll = restoreScroll ? _scrollView.scrollOffset : Vector2.zero;

            PopulateRows(state?.Reports);
            UpdateRetentionLabel(state);

            bool hasRows = _rows.Count > 0;
            _listView.style.display = hasRows ? DisplayStyle.Flex : DisplayStyle.None;
            _emptyLabel.style.display = hasRows ? DisplayStyle.None : DisplayStyle.Flex;

            if (_isRefreshing)
            {
                _isRefreshing = false;
                _shell.SetPending(false);
            }

            _hasLoadedContent = true;
            _listView.RefreshItems();

            if (restoreScroll && hasRows)
            {
                RestoreScrollOffset(previousScroll);
            }

            _shell.Show();
        }

        public void ShowLoading(string message)
        {
            if (_disposed)
            {
                return;
            }

            if (_hasLoadedContent)
            {
                _isRefreshing = true;
                _shell.Show();
                _shell.SetPending(true, message);
                RefreshRowInteraction();
                return;
            }

            _shell.ShowLoading(message);
        }

        public void ShowError(string message)
        {
            if (_disposed)
            {
                return;
            }

            if (_isRefreshing)
            {
                _isRefreshing = false;
                _shell.SetPending(false);
            }

            _shell.ShowError(message);
            RefreshRowInteraction();
        }

        public void SetPending(bool isPending, string message = null)
        {
            if (_disposed)
            {
                return;
            }

            if (!isPending)
            {
                _isRefreshing = false;
            }

            _shell.SetPending(isPending, message);
            RefreshRowInteraction();
        }

        public void Hide()
        {
            if (_disposed)
            {
                return;
            }

            _isRefreshing = false;
            _shell.Hide();
        }

        public void Dispose()
        {
            if (_disposed)
            {
                return;
            }

            _disposed = true;
            _isRefreshing = false;
            _shell.CloseRequested -= OnShellCloseRequested;
            _shell.RetryRequested -= OnShellRetryRequested;

            ReplayRequested = null;
            CloseRequested = null;
            RetryRequested = null;

            _rows.Clear();
            _listView.itemsSource = null;
            _listView.makeItem = null;
            _listView.bindItem = null;
            _listView.unbindItem = null;
            _listView.destroyItem = null;
            _scrollView = null;

            _root.RemoveFromHierarchy();
            _shell.Dispose();
        }

        private VisualElement CreateRowElement()
        {
            var row = new VisualElement();
            row.AddToClassList("player-hub-row");
            row.style.flexDirection = FlexDirection.Row;
            row.style.alignItems = Align.Center;

            var modeLabel = new Label { name = ModeLabelName };
            modeLabel.style.flexGrow = 1f;
            modeLabel.style.flexShrink = 1f;

            var timeLabel = new Label { name = TimeLabelName };
            timeLabel.AddToClassList("player-hub-caption");
            timeLabel.style.flexShrink = 0f;

            var outcomeLabel = new Label { name = OutcomeLabelName };
            outcomeLabel.AddToClassList("player-hub-badge");
            outcomeLabel.style.flexShrink = 0f;

            var replayButton = new Button { name = ReplayButtonName, text = ReplayButtonText };
            replayButton.AddToClassList("player-hub-button");
            replayButton.AddToClassList("player-hub-button--primary");
            replayButton.style.flexShrink = 0f;
            replayButton.userData = row;
            if (replayButton.clickable != null)
            {
                replayButton.clickable.clickedWithEventInfo += OnReplayActivated;
            }

            row.Add(modeLabel);
            row.Add(timeLabel);
            row.Add(outcomeLabel);
            row.Add(replayButton);
            return row;
        }

        private void BindRowElement(VisualElement element, int index)
        {
            if (element == null || index < 0 || index >= _rows.Count)
            {
                UnbindRowElement(element, index);
                return;
            }

            var bound = _rows[index];
            element.userData = bound;

            ApplyOptionalText(element.Q<Label>(ModeLabelName), bound.ModeName);
            ApplyOptionalText(element.Q<Label>(TimeLabelName), bound.TimeText);
            ApplyOptionalText(element.Q<Label>(OutcomeLabelName), bound.OutcomeText);

            var replayButton = element.Q<Button>(ReplayButtonName);
            if (replayButton != null)
            {
                replayButton.SetEnabled(bound.CanReplay && !_shell.IsPending);
            }
        }

        private void UnbindRowElement(VisualElement element, int index)
        {
            if (element == null)
            {
                return;
            }

            element.userData = null;
            ApplyOptionalText(element.Q<Label>(ModeLabelName), null);
            ApplyOptionalText(element.Q<Label>(TimeLabelName), null);
            ApplyOptionalText(element.Q<Label>(OutcomeLabelName), null);

            var replayButton = element.Q<Button>(ReplayButtonName);
            replayButton?.SetEnabled(false);
        }

        private void DestroyRowElement(VisualElement element)
        {
            if (element == null)
            {
                return;
            }

            UnbindRowElement(element, -1);
            var replayButton = element.Q<Button>(ReplayButtonName);
            if (replayButton != null)
            {
                if (replayButton.clickable != null)
                {
                    replayButton.clickable.clickedWithEventInfo -= OnReplayActivated;
                }

                replayButton.userData = null;
            }
        }

        private void OnReplayActivated(EventBase evt)
        {
            if (_disposed || _shell.IsPending)
            {
                return;
            }

            var button = evt?.currentTarget as Button ?? evt?.target as Button;
            var row = button?.userData as VisualElement;
            var bound = row?.userData as BoundRow;
            if (bound == null || !bound.CanReplay || !IsValidReportId(bound.Id))
            {
                return;
            }

            ReplayRequested?.Invoke(bound.Id);
        }

        private void OnShellCloseRequested()
        {
            if (!_disposed)
            {
                CloseRequested?.Invoke();
            }
        }

        private void OnShellRetryRequested()
        {
            if (!_disposed)
            {
                RetryRequested?.Invoke();
            }
        }

        private void PopulateRows(IReadOnlyList<BattleHistoryRow> reports)
        {
            _rows.Clear();
            if (reports == null)
            {
                return;
            }

            var seenIds = new HashSet<string>(StringComparer.Ordinal);
            for (int i = 0; i < reports.Count; i++)
            {
                var row = reports[i];
                if (row == null || !IsValidReportId(row.Id) || !seenIds.Add(row.Id))
                {
                    continue;
                }

                _rows.Add(new BoundRow(row.Id, row.ModeName, row.TimeText, row.OutcomeText, row.CanReplay));
            }
        }

        private void UpdateRetentionLabel(BattleHistoryViewState state)
        {
            int limit = state != null ? state.Limit : 0;
            int days = state != null ? state.RetentionDays : 0;

            string text = null;
            if (limit > 0 && days > 0)
            {
                text = $"最多保留 {limit} 条战报，保存 {days} 天";
            }
            else if (limit > 0)
            {
                text = $"最多保留 {limit} 条战报";
            }
            else if (days > 0)
            {
                text = $"战报保存 {days} 天";
            }

            ApplyOptionalText(_retentionLabel, text);
        }

        private void RefreshRowInteraction()
        {
            if (_hasLoadedContent && _rows.Count > 0)
            {
                _listView.RefreshItems();
            }
        }

        private void RestoreScrollOffset(Vector2 previousScroll)
        {
            if (_scrollView == null)
            {
                return;
            }

            float maxY = _scrollView.verticalScroller.highValue;
            if (maxY <= 0f)
            {
                float viewportHeight = _scrollView.contentViewport.layout.height;
                if (!float.IsNaN(viewportHeight) && viewportHeight > 0f)
                {
                    maxY = Mathf.Max(0f, _rows.Count * RowHeight - viewportHeight);
                }
            }

            float targetY = maxY > 0f
                ? Mathf.Clamp(previousScroll.y, 0f, maxY)
                : Mathf.Max(0f, previousScroll.y);
            _scrollView.scrollOffset = new Vector2(Mathf.Max(0f, previousScroll.x), targetY);
        }

        private static void ApplyOptionalText(Label label, string value)
        {
            if (label == null)
            {
                return;
            }

            if (string.IsNullOrWhiteSpace(value))
            {
                label.text = string.Empty;
                label.style.display = DisplayStyle.None;
                return;
            }

            label.text = value;
            label.style.display = DisplayStyle.Flex;
        }

        private static bool IsValidReportId(string id)
        {
            if (string.IsNullOrEmpty(id))
            {
                return false;
            }

            for (int i = 0; i < id.Length; i++)
            {
                char c = id[i];
                if (c < '0' || c > '9')
                {
                    return false;
                }
            }

            return true;
        }

        private sealed class BoundRow
        {
            public readonly string Id;
            public readonly string ModeName;
            public readonly string TimeText;
            public readonly string OutcomeText;
            public readonly bool CanReplay;

            public BoundRow(string id, string modeName, string timeText, string outcomeText, bool canReplay)
            {
                Id = id;
                ModeName = modeName;
                TimeText = timeText;
                OutcomeText = outcomeText;
                CanReplay = canReplay;
            }
        }
    }
}
