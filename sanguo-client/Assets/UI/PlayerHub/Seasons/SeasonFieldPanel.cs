using System;
using System.Collections.Generic;
using Sanguo.UI.PlayerHub;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Seasons
{
    public sealed class SeasonFieldTeamRow
    {
        public int Team { get; set; }
        public string Name { get; set; }
        public string Detail { get; set; }
        public bool CanSelect { get; set; }
    }

    public sealed class SeasonFieldNodeRow
    {
        public string Key { get; set; }
        public string Name { get; set; }
        public string Detail { get; set; }
        public bool CanSelect { get; set; }
    }

    public sealed class SeasonFieldTargetRow
    {
        public int Seat { get; set; }
        public string Name { get; set; }
        public string Detail { get; set; }
    }

    public sealed class SeasonFieldReportRow
    {
        public long Id { get; set; }
        public string Name { get; set; }
        public string Detail { get; set; }
        public bool CanReplay { get; set; }
    }

    public sealed class SeasonFieldActionView
    {
        public string Key { get; set; }
        public string Label { get; set; }
        public string CostText { get; set; }
        public string LockReason { get; set; }
        public bool CanExecute { get; set; }
        public bool RequiresConfirmation { get; set; }
        public int Team { get; set; }
        public string NodeKey { get; set; }
        public int TargetSeat { get; set; }
        public string Option { get; set; }
    }

    public sealed class SeasonFieldViewState
    {
        public string Header { get; set; }
        public string Phase { get; set; }
        public string Resources { get; set; }
        public string Alarms { get; set; }
        public string RoomStatus { get; set; }
        public ImperialFinalRoomViewState ImperialFinalRoom { get; set; }
        public IReadOnlyList<SeasonFieldTeamRow> Teams { get; set; }
        public int SelectedTeam { get; set; }
        public IReadOnlyList<SeasonFieldNodeRow> Nodes { get; set; }
        public string SelectedNodeKey { get; set; }
        public string SelectionDetails { get; set; }
        public string RoutePreview { get; set; }
        public IReadOnlyList<SeasonFieldTargetRow> Targets { get; set; }
        public int SelectedTarget { get; set; }
        public IReadOnlyList<SeasonFieldActionView> Actions { get; set; }
        public IReadOnlyList<SeasonFieldReportRow> Reports { get; set; }
        public bool CanOpenFormation { get; set; }
        public bool CanOpenReports { get; set; }
        public string Receipt { get; set; }
    }

    public sealed class SeasonFieldPanel : IDisposable
    {
        private enum PanelVisibility
        {
            Hidden,
            Loading,
            Error,
            Content
        }

        private sealed class NodeRowHolder
        {
            public Button Button;
            public Label Title;
            public Label Detail;
            public string BoundKey;
            public bool BoundCanSelect;
        }

        private static readonly Color CardBg = new Color(1f, 1f, 1f, 0.04f);
        private static readonly Color CardBorder = new Color(1f, 1f, 1f, 0.12f);
        private static readonly Color SelectedBg = new Color(0.85f, 0.68f, 0.30f, 0.20f);
        private static readonly Color SelectedBorder = new Color(0.92f, 0.74f, 0.34f, 0.78f);
        private static readonly Color AlarmBg = new Color(0.75f, 0.24f, 0.20f, 0.18f);
        private static readonly Color AlarmBorder = new Color(0.88f, 0.36f, 0.30f, 0.55f);

        private readonly PlayerHubShell _shell;
        private readonly SeasonLobbyMode _lobbyMode;
        private readonly VisualElement _root;
        private readonly Label _headerLabel;
        private readonly Label _metaLabel;
        private readonly Label _resourcesLabel;
        private readonly Label _alarmsLabel;
        private readonly ImperialFinalRoomSummaryView _imperialFinalRoom;
        private readonly VisualElement _teamTabs;
        private readonly Label _nodeCountLabel;
        private readonly ListView _nodeListView;
        private readonly Label _nodeEmptyLabel;
        private readonly ScrollView _detailScroll;
        private readonly Label _selectionDetailsLabel;
        private readonly VisualElement _targetsCard;
        private readonly VisualElement _targetsContainer;
        private readonly VisualElement _actionsCard;
        private readonly VisualElement _actionsContainer;
        private readonly VisualElement _confirmCard;
        private readonly Label _confirmSummaryLabel;
        private readonly Label _confirmCostLabel;
        private readonly Button _confirmButton;
        private readonly VisualElement _routeCard;
        private readonly Label _routeLabel;
        private readonly VisualElement _receiptCard;
        private readonly Label _receiptLabel;
        private readonly VisualElement _reportsCard;
        private readonly VisualElement _reportsContainer;
        private readonly Button _refreshButton;
        private readonly Button _formationButton;
        private readonly Button _reportsButton;

        private readonly List<SeasonFieldNodeRow> _nodeItems = new List<SeasonFieldNodeRow>();
        private SeasonFieldViewState _state;
        private SeasonFieldActionView _pendingConfirmAction;
        private PanelVisibility _visibility = PanelVisibility.Hidden;
        private string _lastRoomId;
        private bool _hasShownRoom;
        private bool _isPending;
        private bool _disposed;

        public event Action CloseRequested;
        public event Action RetryRequested;
        public event Action RefreshRequested;
        public event Action FormationRequested;
        public event Action ReportsRequested;
        public event Action<int> TeamSelected;
        public event Action<string> NodeSelected;
        public event Action<int> TargetSelected;
        public event Action<long> ReportRequested;
        public event Action<SeasonFieldActionView> ActionRequested;

        public static SeasonFieldPanel TryMount(VisualElement host, SeasonLobbyMode mode)
        {
            if (host == null)
            {
                return null;
            }

            string title = mode == SeasonLobbyMode.Imperial ? "皇城争霸·战场" : "九州沙盘 · 战场";
            PlayerHubShell shell = PlayerHubShell.TryMount(host, title);
            if (shell == null || shell.Body == null)
            {
                return null;
            }

            return new SeasonFieldPanel(shell, mode);
        }

        private SeasonFieldPanel(PlayerHubShell shell, SeasonLobbyMode mode)
        {
            _shell = shell;
            _lobbyMode = mode;

            _shell.CloseRequested += OnShellCloseRequested;
            _shell.RetryRequested += OnShellRetryRequested;

            _root = new VisualElement { name = "seasonFieldRoot" };
            _root.style.flexDirection = FlexDirection.Column;
            _root.style.flexGrow = 1f;
            _root.style.flexShrink = 1f;
            _root.style.minHeight = 0f;
            _root.style.minWidth = 0f;
            _root.style.overflow = Overflow.Hidden;

            VisualElement topSummary = BuildTopSummary(out _headerLabel, out _metaLabel, out _resourcesLabel, out _alarmsLabel);
            _root.Add(topSummary);
            if (mode == SeasonLobbyMode.Imperial)
            {
                _imperialFinalRoom = new ImperialFinalRoomSummaryView();
                topSummary.Add(_imperialFinalRoom);
            }

            VisualElement split = new VisualElement();
            split.AddToClassList("player-hub-split");
            split.style.flexDirection = FlexDirection.Row;
            split.style.flexGrow = 1f;
            split.style.flexShrink = 1f;
            split.style.minHeight = 0f;
            split.style.minWidth = 0f;
            split.style.overflow = Overflow.Hidden;

            VisualElement leftPane = BuildLeftPane(out _teamTabs, out _nodeCountLabel, out _nodeListView, out _nodeEmptyLabel);
            VisualElement rightPane = BuildRightPane(
                out _detailScroll,
                out _selectionDetailsLabel,
                out _targetsCard,
                out _targetsContainer,
                out _actionsCard,
                out _actionsContainer,
                out _confirmCard,
                out _confirmSummaryLabel,
                out _confirmCostLabel,
                out _confirmButton,
                out _routeCard,
                out _routeLabel,
                out _receiptCard,
                out _receiptLabel,
                out _reportsCard,
                out _reportsContainer,
                out _refreshButton,
                out _formationButton,
                out _reportsButton);

            split.Add(leftPane);
            split.Add(rightPane);
            _root.Add(split);

            _shell.Body.Clear();
            _shell.Body.Add(_root);
            ClearConfirmation();
            UpdateInteractivity();
        }

        public void Show(SeasonFieldViewState state)
        {
            if (_disposed)
            {
                return;
            }

            if (state == null)
            {
                ShowError("战场状态为空");
                return;
            }

            ImperialFinalRoomViewState imperialFinalRoom = state.ImperialFinalRoom;
            string nextRoomId = _lobbyMode == SeasonLobbyMode.Imperial
                && imperialFinalRoom != null
                && imperialFinalRoom.Week > 0
                && imperialFinalRoom.RoomIndex >= 0
                ? $"imperial:{imperialFinalRoom.Week}:{imperialFinalRoom.RoomIndex}"
                : (state.Header ?? string.Empty);
            bool sameRoom = _hasShownRoom && string.Equals(_lastRoomId, nextRoomId, StringComparison.Ordinal);
            ScrollView nodeScroll = _nodeListView.Q<ScrollView>();
            float savedScrollY = sameRoom && nodeScroll != null ? nodeScroll.scrollOffset.y : 0f;

            _state = state;
            _visibility = PanelVisibility.Content;
            _hasShownRoom = true;
            _lastRoomId = nextRoomId;
            ClearConfirmation();

            RenderTopSummary(state);
            _imperialFinalRoom?.Bind(state.ImperialFinalRoom);
            RenderTeams(state);
            RenderNodes(state, sameRoom, savedScrollY);
            RenderSelectionDetails(state);
            RenderTargets(state);
            RenderActions(state);
            RenderCards(state);
            RenderFixedBar(state);

            _shell.Show();
            UpdateInteractivity();
        }

        public void ShowLoading(string message = null)
        {
            if (_disposed)
            {
                return;
            }

            _visibility = PanelVisibility.Loading;
            ClearConfirmation();
            UpdateInteractivity();
            _shell.ShowLoading(message);
        }

        public void ShowError(string message)
        {
            if (_disposed)
            {
                return;
            }

            _visibility = PanelVisibility.Error;
            ClearConfirmation();
            UpdateInteractivity();
            _shell.ShowError(message);
        }

        public void SetPending(bool pending, string message = null)
        {
            if (_disposed)
            {
                return;
            }

            _isPending = pending;
            ClearConfirmation();
            _shell.SetPending(pending, message);
            UpdateInteractivity();
        }

        public void Hide()
        {
            if (_disposed)
            {
                return;
            }

            _visibility = PanelVisibility.Hidden;
            ClearConfirmation();
            UpdateInteractivity();
            _shell.Hide();
        }

        public void Dispose()
        {
            if (_disposed)
            {
                return;
            }

            _disposed = true;
            _visibility = PanelVisibility.Hidden;
            _state = null;
            _pendingConfirmAction = null;
            _nodeItems.Clear();

            _shell.CloseRequested -= OnShellCloseRequested;
            _shell.RetryRequested -= OnShellRetryRequested;
            _root.RemoveFromHierarchy();
            _shell.Dispose();
        }

        private VisualElement BuildTopSummary(
            out Label headerLabel,
            out Label metaLabel,
            out Label resourcesLabel,
            out Label alarmsLabel)
        {
            VisualElement box = CreateCard(false);
            box.style.flexShrink = 0f;
            box.style.marginBottom = 6f;

            VisualElement titleRow = new VisualElement();
            titleRow.style.flexDirection = FlexDirection.Row;
            titleRow.style.justifyContent = Justify.SpaceBetween;
            titleRow.style.alignItems = Align.Center;
            titleRow.style.flexWrap = Wrap.Wrap;

            headerLabel = new Label();
            headerLabel.AddToClassList("player-hub-heading");
            headerLabel.style.whiteSpace = WhiteSpace.Normal;
            headerLabel.style.marginRight = 8f;

            metaLabel = new Label();
            metaLabel.AddToClassList("player-hub-caption");
            metaLabel.style.whiteSpace = WhiteSpace.Normal;

            titleRow.Add(headerLabel);
            titleRow.Add(metaLabel);
            box.Add(titleRow);

            resourcesLabel = new Label();
            resourcesLabel.AddToClassList("player-hub-caption");
            resourcesLabel.style.whiteSpace = WhiteSpace.Normal;
            resourcesLabel.style.marginTop = 2f;
            box.Add(resourcesLabel);

            alarmsLabel = new Label();
            alarmsLabel.AddToClassList("player-hub-caption");
            alarmsLabel.style.whiteSpace = WhiteSpace.Normal;
            alarmsLabel.style.marginTop = 4f;
            alarmsLabel.style.paddingLeft = 6f;
            alarmsLabel.style.paddingRight = 6f;
            alarmsLabel.style.paddingTop = 3f;
            alarmsLabel.style.paddingBottom = 3f;
            alarmsLabel.style.backgroundColor = AlarmBg;
            SetBorderColor(alarmsLabel, AlarmBorder);
            SetBorderWidth(alarmsLabel, 1f);
            alarmsLabel.style.display = DisplayStyle.None;
            box.Add(alarmsLabel);

            return box;
        }

        private VisualElement BuildLeftPane(
            out VisualElement teamTabs,
            out Label nodeCountLabel,
            out ListView nodeListView,
            out Label nodeEmptyLabel)
        {
            VisualElement left = new VisualElement();
            left.AddToClassList("player-hub-list");
            left.style.flexDirection = FlexDirection.Column;
            left.style.flexShrink = 1f;
            left.style.minHeight = 0f;
            left.style.minWidth = 0f;
            left.style.overflow = Overflow.Hidden;

            teamTabs = new VisualElement();
            teamTabs.AddToClassList("player-hub-actions");
            teamTabs.style.flexDirection = FlexDirection.Row;
            teamTabs.style.flexWrap = Wrap.Wrap;
            teamTabs.style.flexShrink = 0f;
            teamTabs.style.marginBottom = 4f;
            left.Add(teamTabs);

            nodeCountLabel = new Label();
            nodeCountLabel.AddToClassList("player-hub-caption");
            nodeCountLabel.style.flexShrink = 0f;
            nodeCountLabel.style.marginBottom = 4f;
            nodeCountLabel.style.whiteSpace = WhiteSpace.Normal;
            left.Add(nodeCountLabel);

            nodeEmptyLabel = new Label("暂无节点数据");
            nodeEmptyLabel.AddToClassList("player-hub-caption");
            nodeEmptyLabel.style.display = DisplayStyle.None;
            nodeEmptyLabel.style.marginTop = 6f;
            left.Add(nodeEmptyLabel);

            nodeListView = new ListView
            {
                itemsSource = _nodeItems,
                selectionType = SelectionType.None,
                virtualizationMethod = CollectionVirtualizationMethod.FixedHeight,
                fixedItemHeight = 56f,
                horizontalScrollingEnabled = false,
                makeItem = MakeNodeRowElement,
                bindItem = BindNodeRowElement,
                unbindItem = UnbindNodeRowElement
            };
            nodeListView.style.flexGrow = 1f;
            nodeListView.style.flexShrink = 1f;
            nodeListView.style.minHeight = 0f;
            nodeListView.style.width = Length.Percent(100f);
            left.Add(nodeListView);

            return left;
        }

        private VisualElement BuildRightPane(
            out ScrollView detailScroll,
            out Label selectionDetailsLabel,
            out VisualElement targetsCard,
            out VisualElement targetsContainer,
            out VisualElement actionsCard,
            out VisualElement actionsContainer,
            out VisualElement confirmCard,
            out Label confirmSummaryLabel,
            out Label confirmCostLabel,
            out Button confirmButton,
            out VisualElement routeCard,
            out Label routeLabel,
            out VisualElement receiptCard,
            out Label receiptLabel,
            out VisualElement reportsCard,
            out VisualElement reportsContainer,
            out Button refreshButton,
            out Button formationButton,
            out Button reportsButton)
        {
            VisualElement right = new VisualElement();
            right.AddToClassList("player-hub-detail");
            right.style.flexDirection = FlexDirection.Column;
            right.style.flexGrow = 1f;
            right.style.flexShrink = 1f;
            right.style.minHeight = 0f;
            right.style.minWidth = 0f;
            right.style.overflow = Overflow.Hidden;

            detailScroll = new ScrollView(ScrollViewMode.Vertical);
            detailScroll.style.flexGrow = 1f;
            detailScroll.style.flexShrink = 1f;
            detailScroll.style.minHeight = 0f;
            detailScroll.contentContainer.style.flexDirection = FlexDirection.Column;

            VisualElement detailsCard = CreateCard(true, "态势详情");
            selectionDetailsLabel = CreateBodyLabel();
            detailsCard.Add(selectionDetailsLabel);
            detailScroll.Add(detailsCard);

            targetsCard = CreateCard(true, "目标席位");
            targetsContainer = new VisualElement();
            targetsContainer.AddToClassList("player-hub-actions");
            targetsContainer.style.flexDirection = FlexDirection.Row;
            targetsContainer.style.flexWrap = Wrap.Wrap;
            targetsCard.Add(targetsContainer);
            detailScroll.Add(targetsCard);

            actionsCard = CreateCard(true, "战场指令");
            actionsContainer = new VisualElement();
            actionsContainer.AddToClassList("player-hub-actions");
            actionsContainer.style.flexDirection = FlexDirection.Row;
            actionsContainer.style.flexWrap = Wrap.Wrap;
            actionsCard.Add(actionsContainer);
            detailScroll.Add(actionsCard);

            confirmCard = CreateCard(true, "指令确认");
            confirmCard.style.backgroundColor = SelectedBg;
            SetBorderColor(confirmCard, SelectedBorder);
            confirmSummaryLabel = CreateBodyLabel();
            confirmCostLabel = new Label();
            confirmCostLabel.AddToClassList("player-hub-caption");
            confirmCostLabel.style.whiteSpace = WhiteSpace.Normal;
            confirmCostLabel.style.marginTop = 2f;

            VisualElement confirmButtons = new VisualElement();
            confirmButtons.AddToClassList("player-hub-actions");
            confirmButtons.style.flexDirection = FlexDirection.Row;
            confirmButtons.style.flexWrap = Wrap.Wrap;
            confirmButtons.style.marginTop = 4f;

            confirmButton = new Button(OnConfirmClicked) { name = "seasonFieldConfirm", text = "确认执行" };
            confirmButton.AddToClassList("player-hub-button");
            confirmButton.AddToClassList("player-hub-button--primary");
            Button cancelConfirmButton = new Button(ClearConfirmation) { name = "seasonFieldConfirmCancel", text = "取消" };
            cancelConfirmButton.AddToClassList("player-hub-button");
            confirmButtons.Add(confirmButton);
            confirmButtons.Add(cancelConfirmButton);

            confirmCard.Add(confirmSummaryLabel);
            confirmCard.Add(confirmCostLabel);
            confirmCard.Add(confirmButtons);
            confirmCard.style.display = DisplayStyle.None;
            detailScroll.Add(confirmCard);

            routeCard = CreateCard(true, "行军路线");
            routeLabel = CreateBodyLabel();
            routeCard.Add(routeLabel);
            detailScroll.Add(routeCard);

            receiptCard = CreateCard(true, "执行回执");
            receiptLabel = CreateBodyLabel();
            receiptCard.Add(receiptLabel);
            detailScroll.Add(receiptCard);

            reportsCard = CreateCard(true, "近期战报");
            reportsContainer = new VisualElement();
            reportsContainer.style.flexDirection = FlexDirection.Column;
            reportsCard.Add(reportsContainer);
            detailScroll.Add(reportsCard);

            right.Add(detailScroll);

            VisualElement fixedBar = new VisualElement { name = "seasonFieldFixedBar" };
            fixedBar.AddToClassList("player-hub-actions");
            fixedBar.style.flexDirection = FlexDirection.Row;
            fixedBar.style.flexWrap = Wrap.Wrap;
            fixedBar.style.flexShrink = 0f;
            fixedBar.style.paddingTop = 6f;
            fixedBar.style.marginTop = 4f;
            fixedBar.style.borderTopWidth = 1f;
            fixedBar.style.borderTopColor = CardBorder;

            refreshButton = new Button(OnRefreshClicked) { name = "seasonFieldRefresh", text = "刷新战场" };
            refreshButton.AddToClassList("player-hub-button");
            formationButton = new Button(OnFormationClicked) { name = "seasonFieldFormation", text = "编队布阵" };
            formationButton.AddToClassList("player-hub-button");
            reportsButton = new Button(OnReportsClicked) { name = "seasonFieldReports", text = "战报总览" };
            reportsButton.AddToClassList("player-hub-button");

            fixedBar.Add(refreshButton);
            fixedBar.Add(formationButton);
            fixedBar.Add(reportsButton);
            right.Add(fixedBar);

            return right;
        }

        private VisualElement MakeNodeRowElement()
        {
            VisualElement wrapper = new VisualElement();
            wrapper.style.width = Length.Percent(100f);
            wrapper.style.paddingBottom = 4f;
            wrapper.style.paddingRight = 2f;

            Button button = new Button();
            button.AddToClassList("player-hub-row");
            button.style.width = Length.Percent(100f);
            button.style.height = 52f;
            button.style.minHeight = 0f;
            button.style.flexDirection = FlexDirection.Column;
            button.style.alignItems = Align.FlexStart;
            button.style.justifyContent = Justify.Center;
            button.style.paddingLeft = 8f;
            button.style.paddingRight = 8f;
            button.style.paddingTop = 4f;
            button.style.paddingBottom = 4f;
            button.style.marginLeft = 0f;
            button.style.marginRight = 0f;
            button.style.marginTop = 0f;
            button.style.marginBottom = 0f;
            button.style.unityTextAlign = TextAnchor.MiddleLeft;

            Label title = new Label();
            title.style.unityFontStyleAndWeight = FontStyle.Bold;
            title.style.flexShrink = 0f;
            title.style.overflow = Overflow.Hidden;
            title.style.textOverflow = TextOverflow.Ellipsis;
            title.style.whiteSpace = WhiteSpace.NoWrap;
            title.style.width = Length.Percent(100f);

            Label detail = new Label();
            detail.AddToClassList("player-hub-caption");
            detail.style.flexShrink = 0f;
            detail.style.overflow = Overflow.Hidden;
            detail.style.textOverflow = TextOverflow.Ellipsis;
            detail.style.whiteSpace = WhiteSpace.NoWrap;
            detail.style.width = Length.Percent(100f);

            button.Add(title);
            button.Add(detail);
            wrapper.Add(button);

            NodeRowHolder holder = new NodeRowHolder { Button = button, Title = title, Detail = detail };
            wrapper.userData = holder;
            button.clicked += () => OnNodeRowClicked(holder);
            return wrapper;
        }

        private void BindNodeRowElement(VisualElement element, int index)
        {
            if (element.userData is not NodeRowHolder holder)
            {
                return;
            }

            if (index < 0 || index >= _nodeItems.Count || _nodeItems[index] == null)
            {
                UnbindNodeRowElement(element, index);
                return;
            }

            SeasonFieldNodeRow row = _nodeItems[index];
            string key = row.Key ?? string.Empty;
            holder.BoundKey = key;
            holder.BoundCanSelect = row.CanSelect;
            holder.Button.name = "seasonFieldNode" + key;
            holder.Title.text = string.IsNullOrEmpty(row.Name) ? key : row.Name;
            holder.Detail.text = row.Detail ?? string.Empty;
            holder.Detail.style.display = string.IsNullOrEmpty(row.Detail) ? DisplayStyle.None : DisplayStyle.Flex;
            holder.Button.SetEnabled(row.CanSelect);

            bool selected = _state != null && !string.IsNullOrEmpty(key) &&
                            string.Equals(_state.SelectedNodeKey, key, StringComparison.Ordinal);
            ApplySelectionStyle(holder.Button, selected);
        }

        private static void UnbindNodeRowElement(VisualElement element, int index)
        {
            if (element.userData is not NodeRowHolder holder)
            {
                return;
            }

            holder.BoundKey = null;
            holder.BoundCanSelect = false;
            holder.Button.name = string.Empty;
            holder.Title.text = string.Empty;
            holder.Detail.text = string.Empty;
            holder.Button.SetEnabled(false);
            ApplySelectionStyle(holder.Button, false);
        }

        private void RenderTopSummary(SeasonFieldViewState state)
        {
            string fallbackHeader = _lobbyMode == SeasonLobbyMode.Imperial ? "皇城战场" : "沙盘战场";
            _headerLabel.text = string.IsNullOrEmpty(state.Header) ? fallbackHeader : state.Header;

            string meta = JoinNonEmpty(" | ", state.Phase, state.RoomStatus);
            _metaLabel.text = meta;
            _metaLabel.style.display = string.IsNullOrEmpty(meta) ? DisplayStyle.None : DisplayStyle.Flex;

            _resourcesLabel.text = state.Resources ?? string.Empty;
            _resourcesLabel.style.display = string.IsNullOrEmpty(state.Resources) ? DisplayStyle.None : DisplayStyle.Flex;

            _alarmsLabel.text = state.Alarms ?? string.Empty;
            _alarmsLabel.style.display = string.IsNullOrEmpty(state.Alarms) ? DisplayStyle.None : DisplayStyle.Flex;
        }

        private void RenderTeams(SeasonFieldViewState state)
        {
            _teamTabs.Clear();
            IReadOnlyList<SeasonFieldTeamRow> teams = state.Teams;
            if (teams == null || teams.Count == 0)
            {
                _teamTabs.style.display = DisplayStyle.None;
                return;
            }

            _teamTabs.style.display = DisplayStyle.Flex;
            for (int i = 0; i < teams.Count; i++)
            {
                SeasonFieldTeamRow row = teams[i];
                if (row == null)
                {
                    continue;
                }

                int teamId = row.Team;
                bool canSelect = row.CanSelect;
                string label = string.IsNullOrEmpty(row.Name) ? $"队伍{teamId}" : row.Name;
                if (!string.IsNullOrEmpty(row.Detail))
                {
                    label = $"{label} · {row.Detail}";
                }

                Button btn = new Button(() =>
                {
                    if (!CanDispatch() || !canSelect)
                    {
                        return;
                    }

                    TeamSelected?.Invoke(teamId);
                })
                {
                    name = $"seasonFieldTeam{teamId}",
                    text = label
                };
                btn.AddToClassList("player-hub-tab");
                btn.SetEnabled(canSelect);
                ApplySelectionStyle(btn, teamId == state.SelectedTeam);
                _teamTabs.Add(btn);
            }
        }

        private void RenderNodes(SeasonFieldViewState state, bool sameRoom, float savedScrollY)
        {
            _nodeItems.Clear();
            IReadOnlyList<SeasonFieldNodeRow> nodes = state.Nodes;
            if (nodes != null)
            {
                for (int i = 0; i < nodes.Count; i++)
                {
                    if (nodes[i] != null)
                    {
                        _nodeItems.Add(nodes[i]);
                    }
                }
            }

            string selectedDisplay = state.SelectedNodeKey;
            if (!string.IsNullOrEmpty(state.SelectedNodeKey))
            {
                for (int i = 0; i < _nodeItems.Count; i++)
                {
                    SeasonFieldNodeRow node = _nodeItems[i];
                    if (string.Equals(node.Key, state.SelectedNodeKey, System.StringComparison.Ordinal))
                    {
                        if (!string.IsNullOrEmpty(node.Name))
                        {
                            selectedDisplay = node.Name;
                        }

                        break;
                    }
                }
            }

            string selectedInfo = string.IsNullOrEmpty(selectedDisplay) ? string.Empty : $" · 当前：{selectedDisplay}";
            _nodeCountLabel.text = $"节点列表（{_nodeItems.Count}）{selectedInfo}";

            bool hasNodes = _nodeItems.Count > 0;
            _nodeEmptyLabel.style.display = hasNodes ? DisplayStyle.None : DisplayStyle.Flex;
            _nodeListView.style.display = hasNodes ? DisplayStyle.Flex : DisplayStyle.None;
            _nodeListView.RefreshItems();

            ScrollView nodeScroll = _nodeListView.Q<ScrollView>();
            if (nodeScroll != null)
            {
                nodeScroll.scrollOffset = sameRoom ? new Vector2(0f, savedScrollY) : Vector2.zero;
            }
        }

        private void RenderSelectionDetails(SeasonFieldViewState state)
        {
            _selectionDetailsLabel.text = string.IsNullOrEmpty(state.SelectionDetails)
                ? "请在左侧选择节点查看态势详情。"
                : state.SelectionDetails;
        }

        private void RenderTargets(SeasonFieldViewState state)
        {
            _targetsContainer.Clear();
            IReadOnlyList<SeasonFieldTargetRow> targets = state.Targets;
            if (targets == null || targets.Count == 0)
            {
                _targetsCard.style.display = DisplayStyle.None;
                return;
            }

            _targetsCard.style.display = DisplayStyle.Flex;
            for (int i = 0; i < targets.Count; i++)
            {
                SeasonFieldTargetRow row = targets[i];
                if (row == null)
                {
                    continue;
                }

                int seat = row.Seat;
                string text = string.IsNullOrEmpty(row.Name) ? $"席位{seat}" : row.Name;
                if (!string.IsNullOrEmpty(row.Detail))
                {
                    text = $"{text}\n{row.Detail}";
                }

                Button btn = new Button(() =>
                {
                    if (!CanDispatch())
                    {
                        return;
                    }

                    TargetSelected?.Invoke(seat);
                })
                {
                    name = $"seasonFieldTarget{seat}",
                    text = text
                };
                btn.AddToClassList("player-hub-tab");
                ApplySelectionStyle(btn, seat == state.SelectedTarget);
                _targetsContainer.Add(btn);
            }
        }

        private void RenderActions(SeasonFieldViewState state)
        {
            _actionsContainer.Clear();
            IReadOnlyList<SeasonFieldActionView> actions = state.Actions;
            if (actions == null || actions.Count == 0)
            {
                _actionsCard.style.display = DisplayStyle.None;
                return;
            }

            _actionsCard.style.display = DisplayStyle.Flex;
            for (int i = 0; i < actions.Count; i++)
            {
                SeasonFieldActionView action = actions[i];
                if (action == null)
                {
                    continue;
                }

                string title = ResolveActionLabel(action);
                string text = title;
                if (!string.IsNullOrEmpty(action.CostText))
                {
                    text = $"{text} [{action.CostText}]";
                }

                if (!action.CanExecute && !string.IsNullOrEmpty(action.LockReason))
                {
                    text = $"{text}\n{action.LockReason}";
                }

                SeasonFieldActionView captured = action;
                Button btn = new Button(() => OnActionClicked(captured))
                {
                    name = $"seasonFieldAction{captured.Key ?? string.Empty}",
                    text = text
                };
                btn.AddToClassList("player-hub-button");
                bool isAttackAction = (!string.IsNullOrEmpty(captured.Key) &&
                    (captured.Key.IndexOf("attack", System.StringComparison.OrdinalIgnoreCase) >= 0 ||
                     captured.Key.IndexOf("siege", System.StringComparison.OrdinalIgnoreCase) >= 0 ||
                     captured.Key.IndexOf("raid", System.StringComparison.OrdinalIgnoreCase) >= 0)) ||
                    (!string.IsNullOrEmpty(title) && title.IndexOf("攻", System.StringComparison.Ordinal) >= 0);
                if (captured.CanExecute && (!string.IsNullOrEmpty(captured.CostText) || isAttackAction))
                {
                    btn.AddToClassList("player-hub-button--primary");
                }
                btn.SetEnabled(captured.CanExecute);
                _actionsContainer.Add(btn);
            }
        }

        private void RenderCards(SeasonFieldViewState state)
        {
            bool hasRoute = !string.IsNullOrEmpty(state.RoutePreview);
            _routeCard.style.display = hasRoute ? DisplayStyle.Flex : DisplayStyle.None;
            _routeLabel.text = state.RoutePreview ?? string.Empty;

            bool hasReceipt = !string.IsNullOrEmpty(state.Receipt);
            _receiptCard.style.display = hasReceipt ? DisplayStyle.Flex : DisplayStyle.None;
            _receiptLabel.text = state.Receipt ?? string.Empty;

            _reportsContainer.Clear();
            IReadOnlyList<SeasonFieldReportRow> reports = state.Reports;
            if (reports == null || reports.Count == 0)
            {
                _reportsCard.style.display = DisplayStyle.None;
                return;
            }

            _reportsCard.style.display = DisplayStyle.Flex;
            for (int i = 0; i < reports.Count; i++)
            {
                SeasonFieldReportRow row = reports[i];
                if (row == null)
                {
                    continue;
                }

                long reportId = row.Id;
                bool canReplay = row.CanReplay;
                string name = string.IsNullOrEmpty(row.Name) ? $"战报 #{reportId}" : row.Name;
                string text = string.IsNullOrEmpty(row.Detail) ? name : $"{name} · {row.Detail}";

                Button btn = new Button(() =>
                {
                    if (!CanDispatch() || !canReplay)
                    {
                        return;
                    }

                    ReportRequested?.Invoke(reportId);
                })
                {
                    name = $"seasonFieldReport{reportId}",
                    text = text
                };
                btn.AddToClassList("player-hub-row");
                btn.style.unityTextAlign = TextAnchor.MiddleLeft;
                btn.style.whiteSpace = WhiteSpace.Normal;
                btn.SetEnabled(canReplay);
                _reportsContainer.Add(btn);
            }
        }

        private void RenderFixedBar(SeasonFieldViewState state)
        {
            _refreshButton.style.display = DisplayStyle.Flex;
            _refreshButton.SetEnabled(true);

            _formationButton.style.display = state.CanOpenFormation ? DisplayStyle.Flex : DisplayStyle.None;
            _formationButton.SetEnabled(state.CanOpenFormation);

            _reportsButton.style.display = state.CanOpenReports ? DisplayStyle.Flex : DisplayStyle.None;
            _reportsButton.SetEnabled(state.CanOpenReports);
        }

        private void OnNodeRowClicked(NodeRowHolder holder)
        {
            if (!CanDispatch() || holder == null || !holder.BoundCanSelect || string.IsNullOrEmpty(holder.BoundKey))
            {
                return;
            }

            NodeSelected?.Invoke(holder.BoundKey);
        }

        private void OnActionClicked(SeasonFieldActionView action)
        {
            if (!CanDispatch() || action == null || !action.CanExecute || !IsActionInCurrentState(action))
            {
                return;
            }

            if (!action.RequiresConfirmation)
            {
                ClearConfirmation();
                ActionRequested?.Invoke(action);
                return;
            }

            _pendingConfirmAction = action;
            string actionTitle = ResolveActionLabel(action);
            string context = JoinNonEmpty(
                " · ",
                string.IsNullOrEmpty(action.NodeKey) ? null : $"节点:{action.NodeKey}",
                action.Team > 0 ? $"队伍:{action.Team}" : null,
                action.TargetSeat > 0 ? $"席位:{action.TargetSeat}" : null,
                string.IsNullOrEmpty(action.Option) ? null : action.Option);

            _confirmSummaryLabel.text = string.IsNullOrEmpty(context)
                ? $"待确认指令：{actionTitle}"
                : $"待确认指令：{actionTitle}（{context}）";
            _confirmCostLabel.text = string.IsNullOrEmpty(action.CostText)
                ? "消耗：无额外标注"
                : $"消耗：{action.CostText}";
            _confirmButton.SetEnabled(action.CanExecute);
            _confirmCard.style.display = DisplayStyle.Flex;
        }

        private void OnConfirmClicked()
        {
            if (!CanDispatch() || _pendingConfirmAction == null)
            {
                ClearConfirmation();
                return;
            }

            SeasonFieldActionView action = _pendingConfirmAction;
            ClearConfirmation();
            if (!action.CanExecute || !IsActionInCurrentState(action))
            {
                return;
            }

            ActionRequested?.Invoke(action);
        }

        private void ClearConfirmation()
        {
            _pendingConfirmAction = null;
            _confirmSummaryLabel.text = string.Empty;
            _confirmCostLabel.text = string.Empty;
            _confirmButton.SetEnabled(false);
            _confirmCard.style.display = DisplayStyle.None;
        }

        private void OnRefreshClicked()
        {
            if (!CanDispatch())
            {
                return;
            }

            RefreshRequested?.Invoke();
        }

        private void OnFormationClicked()
        {
            if (!CanDispatch() || _state == null || !_state.CanOpenFormation)
            {
                return;
            }

            FormationRequested?.Invoke();
        }

        private void OnReportsClicked()
        {
            if (!CanDispatch() || _state == null || !_state.CanOpenReports)
            {
                return;
            }

            ReportsRequested?.Invoke();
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

        private bool CanDispatch()
        {
            return !_disposed
                   && _visibility == PanelVisibility.Content
                   && !_isPending
                   && !_shell.IsPending
                   && _state != null;
        }

        private void UpdateInteractivity()
        {
            _root.SetEnabled(CanDispatch());
        }

        private bool IsActionInCurrentState(SeasonFieldActionView target)
        {
            IReadOnlyList<SeasonFieldActionView> actions = _state?.Actions;
            if (actions == null || target == null)
            {
                return false;
            }

            for (int i = 0; i < actions.Count; i++)
            {
                if (ReferenceEquals(actions[i], target))
                {
                    return true;
                }
            }

            return false;
        }

        private string ResolveActionLabel(SeasonFieldActionView action)
        {
            if (!string.IsNullOrWhiteSpace(action.Label))
            {
                return action.Label;
            }

            string key = action.Key ?? string.Empty;
            if (_lobbyMode == SeasonLobbyMode.Imperial)
            {
                switch (key)
                {
                    case "camp": return "扎营";
                    case "deploy": return "部署";
                    case "march": return "出征";
                    case "place": return "布防";
                    case "hit_gate": return "攻门";
                    case "repair": return "修缮";
                    case "accelerate": return "加速";
                    case "equip": return "整备";
                }
            }
            else
            {
                switch (key)
                {
                    case "route": return "规划路线";
                    case "march": return "行军";
                    case "recall": return "撤军";
                    case "scout": return "侦察";
                    case "build_camp": return "筑营";
                    case "abandon_camp": return "弃营";
                    case "resupply": return "补给";
                    case "tactic": return "计策";
                }
            }

            return key;
        }

        private static VisualElement CreateCard(bool withMarginBottom, string title = null)
        {
            VisualElement card = new VisualElement();
            card.style.flexDirection = FlexDirection.Column;
            card.style.paddingLeft = 8f;
            card.style.paddingRight = 8f;
            card.style.paddingTop = 6f;
            card.style.paddingBottom = 6f;
            card.style.backgroundColor = CardBg;
            SetBorderColor(card, CardBorder);
            SetBorderWidth(card, 1f);
            if (withMarginBottom)
            {
                card.style.marginBottom = 6f;
            }

            if (!string.IsNullOrEmpty(title))
            {
                Label heading = new Label(title);
                heading.AddToClassList("player-hub-heading");
                heading.style.marginBottom = 4f;
                card.Add(heading);
            }

            return card;
        }

        private static Label CreateBodyLabel()
        {
            Label label = new Label();
            label.style.whiteSpace = WhiteSpace.Normal;
            return label;
        }

        private static void ApplySelectionStyle(VisualElement element, bool selected)
        {
            if (selected)
            {
                element.style.backgroundColor = SelectedBg;
                SetBorderColor(element, SelectedBorder);
                SetBorderWidth(element, 1.5f);
            }
            else
            {
                element.style.backgroundColor = StyleKeyword.Null;
                SetBorderColor(element, StyleKeyword.Null);
                SetBorderWidth(element, StyleKeyword.Null);
            }
        }

        private static void SetBorderColor(VisualElement element, StyleColor color)
        {
            element.style.borderTopColor = color;
            element.style.borderRightColor = color;
            element.style.borderBottomColor = color;
            element.style.borderLeftColor = color;
        }

        private static void SetBorderWidth(VisualElement element, StyleFloat width)
        {
            element.style.borderTopWidth = width;
            element.style.borderRightWidth = width;
            element.style.borderBottomWidth = width;
            element.style.borderLeftWidth = width;
        }

        private static string JoinNonEmpty(string separator, params string[] parts)
        {
            string result = string.Empty;
            for (int i = 0; i < parts.Length; i++)
            {
                if (string.IsNullOrEmpty(parts[i]))
                {
                    continue;
                }

                result = string.IsNullOrEmpty(result) ? parts[i] : result + separator + parts[i];
            }

            return result;
        }
    }
}
