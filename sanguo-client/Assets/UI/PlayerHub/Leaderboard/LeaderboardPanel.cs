using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text;
using Sanguo.UI.PlayerHub;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Leaderboard
{
    public enum LeaderboardKind
    {
        Sheji,
        Sandtable,
        Power,
        Legion
    }

    public enum LeaderboardPageDirection
    {
        Previous,
        Next
    }

    public readonly struct LeaderboardPageRequest
    {
        public LeaderboardKind Kind { get; }
        public LeaderboardPageDirection Direction { get; }
        public string Cursor { get; }

        public LeaderboardPageRequest(LeaderboardKind kind, LeaderboardPageDirection direction, string cursor)
        {
            Kind = kind;
            Direction = direction;
            Cursor = cursor;
        }
    }

    public sealed class LeaderboardRow
    {
        public string SubjectId { get; set; }
        public string Name { get; set; }
        public string Detail { get; set; }
        public long Position { get; set; }
        public long Value { get; set; }
        public bool IsCurrent { get; set; }
    }

    public sealed class LeaderboardViewState
    {
        public LeaderboardKind Kind { get; set; }
        public IReadOnlyList<LeaderboardRow> Rows { get; set; }
        public LeaderboardRow CurrentRow { get; set; }
        public string CurrentStatusText { get; set; }
        public string StatusText { get; set; }
        public string ValueLabel { get; set; }
        public string PeriodLabel { get; set; }
        public string PageText { get; set; }
        public string PreviousCursor { get; set; }
        public string NextCursor { get; set; }
        public bool IsLocked { get; set; }
        public bool CanPrevious { get; set; }
        public bool CanNext { get; set; }
        public DateTimeOffset? ServerTime { get; set; }
        public DateTimeOffset? PeriodStart { get; set; }
        public DateTimeOffset? PeriodEnd { get; set; }
    }

    public sealed class LeaderboardPanel : IDisposable
    {
        private enum PanelMode
        {
            Hidden,
            Loading,
            Error,
            Ready
        }

        private sealed class RowVisual
        {
            public VisualElement Root;
            public Button RowButton;
            public Label RankLabel;
            public Label NameLabel;
            public Label DetailLabel;
            public Label ValueLabel;
            public LeaderboardRow BoundRow;
        }

        private const string StyleSheetResourcePath = "SanguoLeaderboardPanel";
        private const string PanelTitle = "排行榜";
        private const string SharedFrameName = "playerHubFrame";
        private const string SharedRootName = "playerHubRoot";
        private const string BronzeButtonClass = "sg-btn-bronze";
        private const string CurrentRankLabelName = "leaderboardCurrentLabel";
        private const string PlayerCurrentRankLabel = "我的排名";
        private const string LegionCurrentRankLabel = "本团排名";
        private const float RowFixedHeight = 48f;
        private const float CompactWidthThreshold = 1100f;
        private const float CompactHeightThreshold = 700f;

        private static readonly LeaderboardKind[] OrderedKinds =
        {
            LeaderboardKind.Sheji,
            LeaderboardKind.Sandtable,
            LeaderboardKind.Power,
            LeaderboardKind.Legion
        };

        private static readonly Color SurfaceDark = new Color(0.11f, 0.09f, 0.07f, 0.92f);
        private static readonly Color SurfaceRowAlt = new Color(0.15f, 0.12f, 0.09f, 0.78f);
        private static readonly Color SurfaceCurrent = new Color(0.28f, 0.21f, 0.11f, 0.94f);
        private static readonly Color BronzeBorder = new Color(0.62f, 0.47f, 0.25f, 0.55f);
        private static readonly Color GoldHighlight = new Color(0.89f, 0.74f, 0.42f, 1f);
        private static readonly Color TextPrimary = new Color(0.93f, 0.88f, 0.78f, 1f);
        private static readonly Color TextMuted = new Color(0.75f, 0.67f, 0.55f, 1f);

        private readonly PlayerHubShell _shell;
        private readonly VisualElement _root;
        private readonly Dictionary<LeaderboardKind, Button> _tabButtons = new Dictionary<LeaderboardKind, Button>(4);
        private readonly Dictionary<LeaderboardKind, Action> _tabHandlers = new Dictionary<LeaderboardKind, Action>(4);
        private readonly Label _metaLabel;
        private readonly Label _valueHeaderLabel;
        private readonly Label _statusLabel;
        private readonly ListView _listView;
        private readonly VisualElement _currentFooter;
        private readonly Label _currentStatusLabel;
        private readonly RowVisual _currentRowVisual;
        private readonly Button _previousButton;
        private readonly Button _nextButton;
        private readonly Button _refreshButton;
        private readonly Label _pageLabel;
        private readonly List<LeaderboardRow> _rows = new List<LeaderboardRow>();
        private readonly LeaderboardInspectModals _inspectModals;

        private VisualElement _sharedFrame;
        private VisualElement _sharedRoot;
        private Label _currentRankLabel;
        private LeaderboardViewState _state;
        private LeaderboardKind _currentKind;
        private PanelMode _mode = PanelMode.Hidden;
        private bool _hasState;
        private bool _isPending;
        private bool _isCompactLayout;
        private bool _disposed;

        public event Action<LeaderboardKind> BoardSelected;
        public event Action<LeaderboardPageRequest> PageRequested;
        public event Action<LeaderboardRow> RowInspectRequested;
        public event Action RefreshRequested;
        public event Action CloseRequested;
        public event Action RetryRequested;

        public bool IsRoleModalOpen => _inspectModals != null && _inspectModals.IsRoleModalOpen;
        public bool IsHeroModalOpen => _inspectModals != null && _inspectModals.IsHeroModalOpen;

        public void OpenRoleModal(LeaderboardRow row, IReadOnlyList<LeaderboardHeroPreview> heroes = null)
        {
            if (_disposed || row == null) return;
            _inspectModals.OpenRole(row, _state?.ValueLabel, heroes);
        }

        public void CloseRoleModal() => _inspectModals?.CloseRole();
        public void CloseHeroModal() => _inspectModals?.CloseHero();

        public static LeaderboardPanel TryMount(VisualElement host)
        {
            if (host == null)
            {
                return null;
            }

            var shell = PlayerHubShell.TryMount(host, PanelTitle);
            if (shell == null || shell.Body == null)
            {
                shell?.Dispose();
                return null;
            }

            return new LeaderboardPanel(shell);
        }

        private LeaderboardPanel(PlayerHubShell shell)
        {
            _shell = shell;
            _shell.CloseRequested += OnShellCloseRequested;
            _shell.RetryRequested += OnShellRetryRequested;

            ClearFrameMinimums();

            _root = new VisualElement { name = "leaderboardShellRoot" };
            _root.AddToClassList("ph-leaderboard");
            _root.AddToClassList("lb-shell-root");
            var styleSheet = Sanguo.App.HotUpdate.HotUpdateAssetProvider.LoadStyleSheet(StyleSheetResourcePath);
            if (styleSheet != null) _root.styleSheets.Add(styleSheet);

            // 左侧：古风佳人装饰立绘占位框（复刻图 2）
            var leftGuide = new VisualElement();
            leftGuide.AddToClassList("lb-left-guide");
            var guideArt = new VisualElement { pickingMode = PickingMode.Ignore };
            guideArt.AddToClassList("lb-guide-art");
            guideArt.AddToClassList("lb-ic-guide");
            leftGuide.Add(guideArt);
            _root.Add(leftGuide);

            // 右侧：红金行楷「排行榜」匾额 + 页签 + 榜单表 + 我的排名 + 翻页
            var mainCol = new VisualElement();
            mainCol.AddToClassList("lb-main-col");

            var bannerHead = new VisualElement();
            bannerHead.AddToClassList("lb-banner-head");
            var plaque = new VisualElement();
            plaque.AddToClassList("lb-banner-plaque");
            var bannerTitle = new Label("排行榜");
            bannerTitle.AddToClassList("lb-banner-title");
            plaque.Add(bannerTitle);
            bannerHead.Add(plaque);
            mainCol.Add(bannerHead);

            mainCol.Add(BuildTabsBar());
            _metaLabel = BuildMetaLabel();
            mainCol.Add(_metaLabel);
            mainCol.Add(BuildTableHeader(out _valueHeaderLabel));

            var listArea = new VisualElement();
            listArea.style.flexDirection = FlexDirection.Column;
            listArea.style.flexGrow = 1f;
            listArea.style.flexShrink = 1f;
            listArea.style.flexBasis = 0f;
            listArea.style.minWidth = 0f;
            listArea.style.minHeight = 0f;
            listArea.style.backgroundColor = SurfaceDark;
            ApplyBorder(listArea, 1f, BronzeBorder);

            _statusLabel = BuildStatusLabel();
            listArea.Add(_statusLabel);

            _listView = BuildListView();
            listArea.Add(_listView);
            mainCol.Add(listArea);

            _currentFooter = BuildCurrentFooter(out _currentStatusLabel, out _currentRowVisual);
            _currentRowVisual.RowButton.clicked += () => OnLeaderboardRowClicked(_currentRowVisual);
            mainCol.Add(_currentFooter);

            mainCol.Add(BuildPaginationBar(out _previousButton, out _pageLabel, out _nextButton, out _refreshButton));
            _root.Add(mainCol);

            // 层 2 & 层 3：点击角色弹出主公信息与最强武将，再点武将头像弹出三级武将详情弹窗
            _inspectModals = new LeaderboardInspectModals(_root);

            _shell.Body.Add(_root);
            UpdateActionStates();
        }

        public void Show(LeaderboardViewState state)
        {
            if (_disposed)
            {
                return;
            }

            var resolved = state ?? new LeaderboardViewState();
            bool samePage = _hasState
                && _mode == PanelMode.Ready
                && _state != null
                && _state.Kind == resolved.Kind
                && string.Equals(_state.PageText ?? string.Empty, resolved.PageText ?? string.Empty, StringComparison.Ordinal)
                && string.Equals(_state.PreviousCursor, resolved.PreviousCursor, StringComparison.Ordinal)
                && string.Equals(_state.NextCursor, resolved.NextCursor, StringComparison.Ordinal);

            var scrollView = _listView.Q<ScrollView>();
            float savedScrollY = samePage && scrollView != null ? scrollView.scrollOffset.y : 0f;

            _state = resolved;
            _currentKind = resolved.Kind;
            _hasState = true;
            _mode = PanelMode.Ready;
            _isPending = _shell.IsPending;

            UpdateTabVisuals();
            RenderMeta(resolved);
            _valueHeaderLabel.text = resolved.ValueLabel ?? string.Empty;
            _pageLabel.text = resolved.PageText ?? string.Empty;

            _rows.Clear();
            if (!resolved.IsLocked && resolved.Rows != null)
            {
                for (int i = 0; i < resolved.Rows.Count; i++)
                {
                    if (resolved.Rows[i] != null)
                    {
                        _rows.Add(resolved.Rows[i]);
                    }
                }
            }

            RenderBodyState(resolved);
            _listView.RefreshItems();

            if (_rows.Count > 0 && scrollView != null)
            {
                if (samePage)
                {
                    float maxScroll = scrollView.verticalScroller != null
                        ? Math.Max(0f, scrollView.verticalScroller.highValue)
                        : savedScrollY;
                    scrollView.scrollOffset = new Vector2(0f, Mathf.Clamp(savedScrollY, 0f, maxScroll));
                }
                else
                {
                    scrollView.scrollOffset = Vector2.zero;
                }
            }

            RenderCurrentFooter(resolved);
            UpdateActionStates();
            _shell.Show();
        }

        public void ShowLoading(string message)
        {
            if (_disposed)
            {
                return;
            }

            _mode = PanelMode.Loading;
            UpdateActionStates();
            _shell.ShowLoading(message);
        }

        public void ShowError(string message)
        {
            if (_disposed)
            {
                return;
            }

            _mode = PanelMode.Error;
            UpdateActionStates();
            _shell.ShowError(message);
        }

        public void SetPending(bool pending, string message = null)
        {
            if (_disposed)
            {
                return;
            }

            _isPending = pending;
            _shell.SetPending(pending, message);
            UpdateActionStates();
        }

        public void Hide()
        {
            if (_disposed)
            {
                return;
            }

            _inspectModals?.CloseRole();
            _mode = PanelMode.Hidden;
            UpdateActionStates();
            _shell.Hide();
        }

        public void Dispose()
        {
            if (_disposed)
            {
                return;
            }

            _disposed = true;
            _shell.CloseRequested -= OnShellCloseRequested;
            _shell.RetryRequested -= OnShellRetryRequested;

            if (_sharedRoot != null)
            {
                _sharedRoot.UnregisterCallback<GeometryChangedEvent>(OnSharedRootGeometryChanged);
                _sharedRoot = null;
            }

            _sharedFrame = null;

            foreach (var pair in _tabButtons)
            {
                if (_tabHandlers.TryGetValue(pair.Key, out var handler))
                {
                    pair.Value.clicked -= handler;
                }
            }

            _previousButton.clicked -= OnPreviousClicked;
            _nextButton.clicked -= OnNextClicked;
            _refreshButton.clicked -= OnRefreshClicked;

            _listView.itemsSource = null;
            _listView.makeItem = null;
            _listView.bindItem = null;
            _listView.unbindItem = null;
            _rows.Clear();
            _root.RemoveFromHierarchy();

            BoardSelected = null;
            PageRequested = null;
            RefreshRequested = null;
            CloseRequested = null;
            RetryRequested = null;

            _shell.Dispose();
        }

        private void ClearFrameMinimums()
        {
            _shell.Body.style.minWidth = 0f;
            _shell.Body.style.minHeight = 0f;

            var frame = _shell.Body.parent;
            if (frame != null && string.Equals(frame.name, SharedFrameName, StringComparison.Ordinal))
            {
                frame.style.minWidth = 0f;
                frame.style.minHeight = 0f;
                _sharedFrame = frame;

                var root = frame.parent;
                if (root != null && string.Equals(root.name, SharedRootName, StringComparison.Ordinal))
                {
                    _sharedRoot = root;
                    _sharedRoot.RegisterCallback<GeometryChangedEvent>(OnSharedRootGeometryChanged);
                    UpdateCompactLayout(_sharedRoot.layout.width, _sharedRoot.layout.height);
                }
            }
        }

        private void OnSharedRootGeometryChanged(GeometryChangedEvent evt)
        {
            if (_disposed)
            {
                return;
            }

            UpdateCompactLayout(evt.newRect.width, evt.newRect.height);
        }

        private void UpdateCompactLayout(float rootWidth, float rootHeight)
        {
            if (_sharedRoot == null || _sharedFrame == null)
            {
                return;
            }

            if (float.IsNaN(rootWidth) || float.IsNaN(rootHeight) || rootWidth <= 0f || rootHeight <= 0f)
            {
                return;
            }

            var compact = rootWidth < CompactWidthThreshold || rootHeight < CompactHeightThreshold;
            if (compact == _isCompactLayout)
            {
                return;
            }

            _isCompactLayout = compact;

            if (compact)
            {
                _sharedRoot.style.paddingTop = 10f;
                _sharedRoot.style.paddingBottom = 10f;
                _sharedRoot.style.paddingLeft = 14f;
                _sharedRoot.style.paddingRight = 14f;

                _sharedFrame.style.height = new Length(96f, LengthUnit.Percent);
                _sharedFrame.style.maxHeight = new Length(96f, LengthUnit.Percent);
                _sharedFrame.style.width = new Length(94f, LengthUnit.Percent);
                _sharedFrame.style.paddingTop = 12f;
                _sharedFrame.style.paddingBottom = 12f;
            }
            else
            {
                _sharedRoot.style.paddingTop = StyleKeyword.Null;
                _sharedRoot.style.paddingBottom = StyleKeyword.Null;
                _sharedRoot.style.paddingLeft = StyleKeyword.Null;
                _sharedRoot.style.paddingRight = StyleKeyword.Null;

                _sharedFrame.style.height = StyleKeyword.Null;
                _sharedFrame.style.maxHeight = StyleKeyword.Null;
                _sharedFrame.style.width = StyleKeyword.Null;
                _sharedFrame.style.paddingTop = StyleKeyword.Null;
                _sharedFrame.style.paddingBottom = StyleKeyword.Null;
            }
        }

        private VisualElement BuildTabsBar()
        {
            var bar = new VisualElement();
            bar.AddToClassList("ph-tabs");
            bar.style.flexDirection = FlexDirection.Row;
            bar.style.flexWrap = Wrap.Wrap;
            bar.style.flexShrink = 0f;
            bar.style.minWidth = 0f;
            bar.style.marginBottom = 6f;

            for (int i = 0; i < OrderedKinds.Length; i++)
            {
                var kind = OrderedKinds[i];
                var tab = new Button { name = "leaderboardTab" + kind, text = GetTabLabel(kind) };
                tab.AddToClassList(BronzeButtonClass);
                tab.AddToClassList("ph-tab");
                tab.style.marginRight = 6f;
                tab.style.marginBottom = 4f;
                tab.style.paddingLeft = 10f;
                tab.style.paddingRight = 10f;
                tab.style.paddingTop = 4f;
                tab.style.paddingBottom = 4f;
                tab.style.flexShrink = 0f;

                Action handler = () => OnTabClicked(kind);
                tab.clicked += handler;
                _tabButtons[kind] = tab;
                _tabHandlers[kind] = handler;
                bar.Add(tab);
            }

            return bar;
        }

        private static Label BuildMetaLabel()
        {
            var meta = new Label { name = "leaderboardMeta" };
            meta.style.flexShrink = 0f;
            meta.style.minWidth = 0f;
            meta.style.whiteSpace = WhiteSpace.Normal;
            meta.style.fontSize = 11f;
            meta.style.color = TextMuted;
            meta.style.marginBottom = 6f;
            meta.style.display = DisplayStyle.None;
            return meta;
        }

        private static VisualElement BuildTableHeader(out Label valueHeader)
        {
            var header = new VisualElement();
            header.style.flexDirection = FlexDirection.Row;
            header.style.alignItems = Align.Center;
            header.style.flexShrink = 0f;
            header.style.minWidth = 0f;
            header.style.paddingLeft = 8f;
            header.style.paddingRight = 8f;
            header.style.paddingTop = 5f;
            header.style.paddingBottom = 5f;
            header.style.backgroundColor = SurfaceRowAlt;
            ApplyBorder(header, 1f, BronzeBorder);
            header.style.borderBottomWidth = 0f;

            var rankHeader = new Label("排名");
            ConfigureRankStyle(rankHeader, true);
            header.Add(rankHeader);

            var nameHeader = new Label("名称");
            nameHeader.style.flexGrow = 1f;
            nameHeader.style.flexShrink = 1f;
            nameHeader.style.minWidth = 0f;
            nameHeader.style.fontSize = 12f;
            nameHeader.style.color = TextMuted;
            nameHeader.style.unityFontStyleAndWeight = FontStyle.Bold;
            header.Add(nameHeader);

            valueHeader = new Label(string.Empty);
            ConfigureValueStyle(valueHeader, true);
            header.Add(valueHeader);

            return header;
        }

        private static Label BuildStatusLabel()
        {
            var status = new Label { name = "leaderboardStatus" };
            status.style.flexShrink = 0f;
            status.style.minWidth = 0f;
            status.style.whiteSpace = WhiteSpace.Normal;
            status.style.unityTextAlign = TextAnchor.MiddleCenter;
            status.style.fontSize = 12f;
            status.style.color = TextMuted;
            status.style.paddingLeft = 10f;
            status.style.paddingRight = 10f;
            status.style.paddingTop = 10f;
            status.style.paddingBottom = 10f;
            status.style.display = DisplayStyle.None;
            return status;
        }

        private ListView BuildListView()
        {
            var list = new ListView
            {
                name = "leaderboardRows",
                itemsSource = _rows,
                virtualizationMethod = CollectionVirtualizationMethod.FixedHeight,
                fixedItemHeight = RowFixedHeight,
                selectionType = SelectionType.None,
                makeItem = MakeRowElement,
                bindItem = BindRowElement,
                unbindItem = UnbindRowElement
            };
            list.style.flexGrow = 1f;
            list.style.flexShrink = 1f;
            list.style.flexBasis = 0f;
            list.style.minWidth = 0f;
            list.style.minHeight = 0f;
            var sv = list.Q<ScrollView>();
            if (sv != null)
            {
                sv.verticalScrollerVisibility = ScrollerVisibility.Hidden;
                sv.horizontalScrollerVisibility = ScrollerVisibility.Hidden;
            }
            return list;
        }

        private static VisualElement BuildCurrentFooter(out Label statusLabel, out RowVisual rowVisual)
        {
            var footer = new VisualElement { name = "leaderboardCurrent" };
            footer.style.flexDirection = FlexDirection.Column;
            footer.style.flexShrink = 0f;
            footer.style.minWidth = 0f;
            footer.style.marginTop = 6f;
            footer.style.backgroundColor = SurfaceCurrent;
            ApplyBorder(footer, 1f, GoldHighlight);
            footer.style.display = DisplayStyle.None;

            var headerRow = new VisualElement();
            headerRow.style.flexDirection = FlexDirection.Row;
            headerRow.style.flexWrap = Wrap.Wrap;
            headerRow.style.alignItems = Align.Center;
            headerRow.style.flexShrink = 0f;
            headerRow.style.minWidth = 0f;
            headerRow.style.paddingLeft = 8f;
            headerRow.style.paddingRight = 8f;
            headerRow.style.paddingTop = 4f;
            headerRow.style.paddingBottom = 2f;

            var rankLabel = new Label { name = CurrentRankLabelName };
            rankLabel.style.fontSize = 11f;
            rankLabel.style.unityFontStyleAndWeight = FontStyle.Bold;
            rankLabel.style.color = GoldHighlight;
            rankLabel.style.flexShrink = 0f;
            rankLabel.style.marginRight = 8f;
            rankLabel.style.marginTop = 0f;
            rankLabel.style.marginBottom = 0f;
            rankLabel.style.paddingLeft = 0f;
            rankLabel.style.paddingRight = 0f;
            rankLabel.style.paddingTop = 0f;
            rankLabel.style.paddingBottom = 0f;
            rankLabel.style.display = DisplayStyle.None;
            headerRow.Add(rankLabel);

            statusLabel = new Label();
            statusLabel.style.whiteSpace = WhiteSpace.Normal;
            statusLabel.style.minWidth = 0f;
            statusLabel.style.flexGrow = 1f;
            statusLabel.style.flexShrink = 1f;
            statusLabel.style.fontSize = 12f;
            statusLabel.style.color = TextPrimary;
            statusLabel.style.paddingLeft = 0f;
            statusLabel.style.paddingRight = 0f;
            statusLabel.style.paddingTop = 2f;
            statusLabel.style.paddingBottom = 2f;
            statusLabel.style.display = DisplayStyle.None;
            headerRow.Add(statusLabel);

            footer.Add(headerRow);

            rowVisual = CreateRowVisual();
            rowVisual.Root.style.minHeight = RowFixedHeight - 4f;
            rowVisual.Root.style.backgroundColor = Color.clear;
            rowVisual.Root.style.borderBottomWidth = 0f;
            footer.Add(rowVisual.Root);

            return footer;
        }

        private VisualElement BuildPaginationBar(out Button prevBtn, out Label pageLbl, out Button nextBtn, out Button refreshBtn)
        {
            var bar = new VisualElement();
            bar.style.flexDirection = FlexDirection.Row;
            bar.style.flexWrap = Wrap.Wrap;
            bar.style.alignItems = Align.Center;
            bar.style.justifyContent = Justify.SpaceBetween;
            bar.style.flexShrink = 0f;
            bar.style.minWidth = 0f;
            bar.style.marginTop = 6f;

            var pager = new VisualElement();
            pager.style.flexDirection = FlexDirection.Row;
            pager.style.flexWrap = Wrap.Wrap;
            pager.style.alignItems = Align.Center;
            pager.style.flexShrink = 1f;
            pager.style.minWidth = 0f;

            prevBtn = CreateActionButton("leaderboardPrevious", "上一页");
            prevBtn.clicked += OnPreviousClicked;
            pager.Add(prevBtn);

            pageLbl = new Label(string.Empty);
            pageLbl.style.marginLeft = 6f;
            pageLbl.style.marginRight = 6f;
            pageLbl.style.marginBottom = 4f;
            pageLbl.style.fontSize = 12f;
            pageLbl.style.color = TextMuted;
            pageLbl.style.whiteSpace = WhiteSpace.NoWrap;
            pager.Add(pageLbl);

            nextBtn = CreateActionButton("leaderboardNext", "下一页");
            nextBtn.clicked += OnNextClicked;
            pager.Add(nextBtn);

            bar.Add(pager);

            refreshBtn = CreateActionButton("leaderboardRefresh", "刷新");
            refreshBtn.style.marginRight = 0f;
            refreshBtn.clicked += OnRefreshClicked;
            bar.Add(refreshBtn);

            return bar;
        }

        private static Button CreateActionButton(string name, string text)
        {
            var button = new Button { name = name, text = text };
            button.AddToClassList(BronzeButtonClass);
            button.style.marginRight = 6f;
            button.style.marginBottom = 4f;
            button.style.paddingLeft = 10f;
            button.style.paddingRight = 10f;
            button.style.paddingTop = 4f;
            button.style.paddingBottom = 4f;
            button.style.flexShrink = 0f;
            return button;
        }

        private VisualElement MakeRowElement()
        {
            var visual = CreateRowVisual();
            visual.RowButton.clicked += () => OnLeaderboardRowClicked(visual);
            visual.Root.userData = visual;
            return visual.Root;
        }

        private void OnLeaderboardRowClicked(RowVisual visual)
        {
            if (_disposed || _isPending || visual?.BoundRow == null) return;
            RowInspectRequested?.Invoke(visual.BoundRow);
            _inspectModals.OpenRole(visual.BoundRow, _state?.ValueLabel);
        }

        private static RowVisual CreateRowVisual()
        {
            var rowButton = new Button { text = string.Empty };
            rowButton.AddToClassList("lb-row-btn");
            var root = rowButton;
            root.style.flexDirection = FlexDirection.Row;
            root.style.alignItems = Align.Center;
            root.style.minWidth = 0f;
            root.style.paddingLeft = 8f;
            root.style.paddingRight = 8f;
            root.style.paddingTop = 4f;
            root.style.paddingBottom = 4f;
            root.style.borderBottomWidth = 1f;
            root.style.borderBottomColor = new Color(BronzeBorder.r, BronzeBorder.g, BronzeBorder.b, 0.25f);

            var rankLabel = new Label();
            ConfigureRankStyle(rankLabel, false);
            root.Add(rankLabel);

            var nameBox = new VisualElement();
            nameBox.style.flexDirection = FlexDirection.Column;
            nameBox.style.justifyContent = Justify.Center;
            nameBox.style.flexGrow = 1f;
            nameBox.style.flexShrink = 1f;
            nameBox.style.minWidth = 0f;
            nameBox.style.overflow = Overflow.Hidden;
            nameBox.style.paddingRight = 8f;

            var nameLabel = new Label();
            nameLabel.style.fontSize = 13f;
            nameLabel.style.color = TextPrimary;
            nameLabel.style.minWidth = 0f;
            nameLabel.style.flexShrink = 1f;
            nameLabel.style.overflow = Overflow.Hidden;
            nameLabel.style.textOverflow = TextOverflow.Ellipsis;
            nameLabel.style.whiteSpace = WhiteSpace.NoWrap;
            nameBox.Add(nameLabel);

            var detailLabel = new Label();
            detailLabel.style.fontSize = 11f;
            detailLabel.style.color = TextMuted;
            detailLabel.style.minWidth = 0f;
            detailLabel.style.flexShrink = 1f;
            detailLabel.style.overflow = Overflow.Hidden;
            detailLabel.style.textOverflow = TextOverflow.Ellipsis;
            detailLabel.style.whiteSpace = WhiteSpace.NoWrap;
            detailLabel.style.display = DisplayStyle.None;
            nameBox.Add(detailLabel);

            root.Add(nameBox);

            var valueLabel = new Label();
            ConfigureValueStyle(valueLabel, false);
            root.Add(valueLabel);

            return new RowVisual
            {
                Root = root,
                RowButton = rowButton,
                RankLabel = rankLabel,
                NameLabel = nameLabel,
                DetailLabel = detailLabel,
                ValueLabel = valueLabel
            };
        }

        private void BindRowElement(VisualElement element, int index)
        {
            if (!(element.userData is RowVisual visual) || index < 0 || index >= _rows.Count)
            {
                return;
            }

            var row = _rows[index];
            bool isCurrent = IsCurrentRow(row, _state?.CurrentRow);
            BindRowVisual(visual, row, isCurrent, (index & 1) == 1);
        }

        private static void UnbindRowElement(VisualElement element, int index)
        {
            if (!(element.userData is RowVisual visual))
            {
                return;
            }

            visual.BoundRow = null;
            visual.RankLabel.text = string.Empty;
            visual.NameLabel.text = string.Empty;
            visual.DetailLabel.text = string.Empty;
            visual.DetailLabel.style.display = DisplayStyle.None;
            visual.ValueLabel.text = string.Empty;
            visual.Root.tooltip = string.Empty;
            visual.NameLabel.tooltip = string.Empty;
            visual.Root.style.backgroundColor = Color.clear;
        }

        private static void BindRowVisual(RowVisual visual, LeaderboardRow row, bool isCurrent, bool isAlternate)
        {
            visual.BoundRow = row;
            visual.Root.name = $"leaderboardRow_{row.SubjectId ?? row.Position.ToString(CultureInfo.InvariantCulture)}";
            visual.RankLabel.text = row.Position.ToString(CultureInfo.InvariantCulture);
            visual.NameLabel.text = ResolveDisplayName(row);
            visual.ValueLabel.text = row.Value.ToString("N0", CultureInfo.InvariantCulture);

            if (!string.IsNullOrWhiteSpace(row.Detail))
            {
                visual.DetailLabel.text = row.Detail;
                visual.DetailLabel.style.display = DisplayStyle.Flex;
            }
            else
            {
                visual.DetailLabel.text = string.Empty;
                visual.DetailLabel.style.display = DisplayStyle.None;
            }

            string tip = BuildRowTooltip(row);
            visual.Root.tooltip = tip;
            visual.NameLabel.tooltip = tip;
            visual.DetailLabel.tooltip = tip;

            Color rankColor = row.Position switch
            {
                1 => new Color(1.0f, 0.86f, 0.36f, 1f),
                2 => new Color(0.86f, 0.90f, 0.96f, 1f),
                3 => new Color(0.92f, 0.62f, 0.36f, 1f),
                _ => isCurrent ? GoldHighlight : TextPrimary
            };
            visual.RankLabel.style.color = rankColor;
            visual.RankLabel.style.fontSize = row.Position is >= 1 and <= 3 ? 20f : 14f;
            visual.NameLabel.style.color = isCurrent ? GoldHighlight : TextPrimary;
            visual.NameLabel.style.unityFontStyleAndWeight = isCurrent ? FontStyle.Bold : FontStyle.Normal;
            visual.ValueLabel.style.color = isCurrent ? GoldHighlight : TextPrimary;
            visual.Root.style.backgroundColor = isCurrent
                ? SurfaceCurrent
                : (isAlternate ? SurfaceRowAlt : Color.clear);
        }

        private void RenderBodyState(LeaderboardViewState state)
        {
            if (state.IsLocked)
            {
                _listView.style.display = DisplayStyle.None;
                _statusLabel.text = state.StatusText ?? string.Empty;
                _statusLabel.style.display = DisplayStyle.Flex;
                return;
            }

            if (_rows.Count == 0)
            {
                _listView.style.display = DisplayStyle.None;
                _statusLabel.text = !string.IsNullOrWhiteSpace(state.StatusText) ? state.StatusText : "暂无排行数据";
                _statusLabel.style.display = DisplayStyle.Flex;
                return;
            }

            _listView.style.display = DisplayStyle.Flex;
            if (!string.IsNullOrWhiteSpace(state.StatusText))
            {
                _statusLabel.text = state.StatusText;
                _statusLabel.style.display = DisplayStyle.Flex;
            }
            else
            {
                _statusLabel.text = string.Empty;
                _statusLabel.style.display = DisplayStyle.None;
            }
        }

        private void RenderMeta(LeaderboardViewState state)
        {
            var sb = new StringBuilder();
            if (!string.IsNullOrWhiteSpace(state.PeriodLabel))
            {
                sb.Append(state.PeriodLabel);
            }

            if (state.PeriodStart.HasValue || state.PeriodEnd.HasValue)
            {
                if (sb.Length > 0)
                {
                    sb.Append("  ");
                }

                if (state.PeriodStart.HasValue)
                {
                    sb.Append(FormatServerTimestamp(state.PeriodStart.Value));
                }

                sb.Append(" ~ ");
                if (state.PeriodEnd.HasValue)
                {
                    sb.Append(FormatServerTimestamp(state.PeriodEnd.Value));
                }
            }

            if (state.ServerTime.HasValue)
            {
                if (sb.Length > 0)
                {
                    sb.Append("  |  ");
                }

                sb.Append("服务器时间: ").Append(FormatServerTimestamp(state.ServerTime.Value));
            }

            if (sb.Length > 0)
            {
                _metaLabel.text = sb.ToString();
                _metaLabel.style.display = DisplayStyle.Flex;
            }
            else
            {
                _metaLabel.text = string.Empty;
                _metaLabel.style.display = DisplayStyle.None;
            }
        }

        private void RenderCurrentFooter(LeaderboardViewState state)
        {
            if (_currentRankLabel == null)
            {
                _currentRankLabel = _currentFooter.Q<Label>(CurrentRankLabelName);
            }

            if (state.CurrentRow != null)
            {
                if (_currentRankLabel != null)
                {
                    _currentRankLabel.text = _currentKind == LeaderboardKind.Legion
                        ? LegionCurrentRankLabel
                        : PlayerCurrentRankLabel;
                    _currentRankLabel.style.display = DisplayStyle.Flex;
                }

                BindRowVisual(_currentRowVisual, state.CurrentRow, true, false);
                _currentRowVisual.Root.style.backgroundColor = Color.clear;
                _currentRowVisual.Root.style.display = DisplayStyle.Flex;

                if (!string.IsNullOrWhiteSpace(state.CurrentStatusText))
                {
                    _currentStatusLabel.text = state.CurrentStatusText;
                    _currentStatusLabel.style.display = DisplayStyle.Flex;
                }
                else
                {
                    _currentStatusLabel.text = string.Empty;
                    _currentStatusLabel.style.display = DisplayStyle.None;
                }

                _currentFooter.style.display = DisplayStyle.Flex;
                return;
            }

            if (_currentRankLabel != null)
            {
                _currentRankLabel.text = string.Empty;
                _currentRankLabel.style.display = DisplayStyle.None;
            }

            _currentRowVisual.Root.style.display = DisplayStyle.None;
            if (!string.IsNullOrWhiteSpace(state.CurrentStatusText))
            {
                _currentStatusLabel.text = state.CurrentStatusText;
                _currentStatusLabel.style.display = DisplayStyle.Flex;
                _currentFooter.style.display = DisplayStyle.Flex;
            }
            else
            {
                _currentStatusLabel.text = string.Empty;
                _currentStatusLabel.style.display = DisplayStyle.None;
                _currentFooter.style.display = DisplayStyle.None;
            }
        }

        private void UpdateTabVisuals()
        {
            foreach (var pair in _tabButtons)
            {
                bool active = _hasState && pair.Key == _currentKind;
                pair.Value.EnableInClassList("ph-tab--active", active);
                pair.Value.style.borderBottomWidth = active ? 2f : 1f;
                pair.Value.style.borderBottomColor = active ? GoldHighlight : BronzeBorder;
                pair.Value.style.color = active ? GoldHighlight : TextPrimary;
            }
        }

        private void UpdateActionStates()
        {
            bool busy = _isPending || _shell.IsPending || _mode == PanelMode.Loading || _mode == PanelMode.Error;
            bool ready = _mode == PanelMode.Ready && _state != null && !busy;
            bool unlocked = ready && !_state.IsLocked;

            foreach (var pair in _tabButtons)
            {
                pair.Value.SetEnabled(!busy);
            }

            _previousButton.SetEnabled(unlocked && _state.CanPrevious);
            _nextButton.SetEnabled(unlocked && _state.CanNext);
            _refreshButton.SetEnabled(unlocked);
        }

        private void OnTabClicked(LeaderboardKind kind)
        {
            if (_disposed || _isPending || _shell.IsPending || _mode != PanelMode.Ready)
            {
                return;
            }

            if (_hasState && kind == _currentKind)
            {
                return;
            }

            BoardSelected?.Invoke(kind);
        }

        private void OnPreviousClicked()
        {
            if (!CanDispatchPage(true))
            {
                return;
            }

            PageRequested?.Invoke(new LeaderboardPageRequest(_state.Kind, LeaderboardPageDirection.Previous, _state.PreviousCursor));
        }

        private void OnNextClicked()
        {
            if (!CanDispatchPage(false))
            {
                return;
            }

            PageRequested?.Invoke(new LeaderboardPageRequest(_state.Kind, LeaderboardPageDirection.Next, _state.NextCursor));
        }

        private void OnRefreshClicked()
        {
            if (_disposed || _mode != PanelMode.Ready || _isPending || _shell.IsPending || _state == null || _state.IsLocked)
            {
                return;
            }

            RefreshRequested?.Invoke();
        }

        private bool CanDispatchPage(bool isPrevious)
        {
            if (_disposed || _mode != PanelMode.Ready || _isPending || _shell.IsPending || _state == null || _state.IsLocked)
            {
                return false;
            }

            return isPrevious ? _state.CanPrevious : _state.CanNext;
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

        private static bool IsCurrentRow(LeaderboardRow row, LeaderboardRow currentRow)
        {
            if (row == null)
            {
                return false;
            }

            if (row.IsCurrent)
            {
                return true;
            }

            if (currentRow == null || string.IsNullOrEmpty(row.SubjectId) || string.IsNullOrEmpty(currentRow.SubjectId))
            {
                return false;
            }

            return string.Equals(row.SubjectId, currentRow.SubjectId, StringComparison.Ordinal);
        }

        private static string ResolveDisplayName(LeaderboardRow row)
        {
            if (row == null)
            {
                return string.Empty;
            }

            return !string.IsNullOrWhiteSpace(row.Name) ? row.Name : (row.SubjectId ?? string.Empty);
        }

        private static string BuildRowTooltip(LeaderboardRow row)
        {
            if (row == null)
            {
                return string.Empty;
            }

            var sb = new StringBuilder();
            string displayName = ResolveDisplayName(row);
            if (!string.IsNullOrEmpty(displayName))
            {
                sb.Append(displayName);
            }

            if (!string.IsNullOrEmpty(row.SubjectId) && !string.Equals(displayName, row.SubjectId, StringComparison.Ordinal))
            {
                if (sb.Length > 0)
                {
                    sb.Append(' ');
                }

                sb.Append('(').Append(row.SubjectId).Append(')');
            }

            if (!string.IsNullOrWhiteSpace(row.Detail))
            {
                if (sb.Length > 0)
                {
                    sb.Append('\n');
                }

                sb.Append(row.Detail);
            }

            return sb.ToString();
        }

        private static string FormatServerTimestamp(DateTimeOffset value)
        {
            return value.ToString("yyyy-MM-dd HH:mm:ss zzz", CultureInfo.InvariantCulture);
        }

        private static string GetTabLabel(LeaderboardKind kind)
        {
            switch (kind)
            {
                case LeaderboardKind.Sheji: return "社稷周积分";
                case LeaderboardKind.Sandtable: return "九州沙盘";
                case LeaderboardKind.Power: return "战力";
                case LeaderboardKind.Legion: return "军团";
                default: return kind.ToString();
            }
        }

        private static void ConfigureRankStyle(Label label, bool isHeader)
        {
            label.style.width = 56f;
            label.style.minWidth = 48f;
            label.style.flexGrow = 0f;
            label.style.flexShrink = 0f;
            label.style.whiteSpace = WhiteSpace.NoWrap;
            label.style.unityTextAlign = TextAnchor.MiddleLeft;
            label.style.fontSize = isHeader ? 12f : 13f;
            label.style.color = isHeader ? TextMuted : TextPrimary;
            label.style.unityFontStyleAndWeight = FontStyle.Bold;
        }

        private static void ConfigureValueStyle(Label label, bool isHeader)
        {
            label.style.minWidth = 84f;
            label.style.flexGrow = 0f;
            label.style.flexShrink = 0f;
            label.style.whiteSpace = WhiteSpace.NoWrap;
            label.style.unityTextAlign = TextAnchor.MiddleRight;
            label.style.fontSize = isHeader ? 12f : 13f;
            label.style.color = isHeader ? TextMuted : TextPrimary;
            label.style.unityFontStyleAndWeight = isHeader ? FontStyle.Bold : FontStyle.Normal;
        }

        private static void ApplyBorder(VisualElement element, float width, Color color)
        {
            element.style.borderTopWidth = width;
            element.style.borderBottomWidth = width;
            element.style.borderLeftWidth = width;
            element.style.borderRightWidth = width;
            element.style.borderTopColor = color;
            element.style.borderBottomColor = color;
            element.style.borderLeftColor = color;
            element.style.borderRightColor = color;
        }
    }

    public sealed class LeaderboardEntry : IDisposable
    {
        private const string EventsDrawerName = "eventsDrawer";
        private const string OpenButtonName = "leaderboardOpen";
        private const string OpenButtonText = "排行榜";
        private const string BronzeButtonClass = "sg-btn-bronze";
        private const string DrawerItemWrapClass = "mc-drawer-item-wrap";

        private readonly VisualElement _wrapper;
        private readonly Button _button;
        private readonly bool _ownsWrapper;
        private bool _disposed;

        public event Action OpenRequested;

        public static LeaderboardEntry Attach(VisualElement hudRoot)
        {
            if (hudRoot == null)
            {
                return null;
            }

            var drawer = hudRoot.Q<VisualElement>(EventsDrawerName);
            if (drawer == null)
            {
                return null;
            }

            var existingButton = drawer.Q<Button>(OpenButtonName);
            if (existingButton != null)
            {
                var existingWrap = existingButton.parent != null && existingButton.parent.ClassListContains(DrawerItemWrapClass)
                    ? existingButton.parent
                    : existingButton;
                return new LeaderboardEntry(existingWrap, existingButton, false);
            }

            var wrap = new VisualElement();
            wrap.AddToClassList(DrawerItemWrapClass);

            var button = new Button { name = OpenButtonName, text = OpenButtonText };
            button.AddToClassList(BronzeButtonClass);
            wrap.Add(button);
            drawer.Add(wrap);

            return new LeaderboardEntry(wrap, button, true);
        }

        private LeaderboardEntry(VisualElement wrapper, Button button, bool ownsWrapper)
        {
            _wrapper = wrapper;
            _button = button;
            _ownsWrapper = ownsWrapper;
            _button.clicked += OnButtonClicked;
        }

        public void SetAvailable(bool available)
        {
            if (_disposed)
            {
                return;
            }

            _button.SetEnabled(available);
            _wrapper.style.display = available ? DisplayStyle.Flex : DisplayStyle.None;
        }

        public void Dispose()
        {
            if (_disposed)
            {
                return;
            }

            _disposed = true;
            _button.clicked -= OnButtonClicked;
            OpenRequested = null;

            if (_ownsWrapper)
            {
                _wrapper.RemoveFromHierarchy();
            }
        }

        private void OnButtonClicked()
        {
            if (!_disposed)
            {
                OpenRequested?.Invoke();
            }
        }
    }
}
