using System;
using System.Collections.Generic;
using Sanguo.UI.PlayerHub;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Seasons
{
    public enum SeasonLobbyMode
    {
        Imperial,
        Sandtable
    }

    public sealed class SeasonLobbyRow
    {
        public string Name { get; set; } = string.Empty;
        public string Detail { get; set; } = string.Empty;
        public string Status { get; set; } = string.Empty;
        public bool IsMine { get; set; }

        public SeasonLobbyRow()
        {
        }

        public SeasonLobbyRow(string name, string detail, string status, bool isMine = false)
        {
            Name = name ?? string.Empty;
            Detail = detail ?? string.Empty;
            Status = status ?? string.Empty;
            IsMine = isMine;
        }
    }

    public sealed class SeasonLobbyViewState
    {
        public string Season { get; set; } = string.Empty;
        public string Phase { get; set; } = string.Empty;
        public string Schedule { get; set; } = string.Empty;
        public string Registration { get; set; } = string.Empty;
        public string Roster { get; set; } = string.Empty;
        public string Formation { get; set; } = string.Empty;
        public string Room { get; set; } = string.Empty;
        public string Camp { get; set; } = string.Empty;
        public string UnavailableReason { get; set; } = string.Empty;
        public string LastReceipt { get; set; } = string.Empty;
        public ImperialFinalRoomViewState ImperialFinalRoom { get; set; }
        public bool CanRegister { get; set; }
        public bool CanEditFormation { get; set; }
        public bool CanEnterRoom { get; set; }
        public IReadOnlyList<SeasonLobbyRow> Teams { get; set; } = Array.Empty<SeasonLobbyRow>();
        public IReadOnlyList<SeasonLobbyRow> ScheduleRows { get; set; } = Array.Empty<SeasonLobbyRow>();
    }

    public sealed class SeasonLobbyPanel : IDisposable
    {
        public const string RegisterButtonName = "seasonRegister";
        public const string FormationButtonName = "seasonFormation";
        public const string RoomButtonName = "seasonRoom";
        public const string RefreshButtonName = "seasonRefresh";

        private enum LifecycleState
        {
            Hidden,
            Loading,
            Error,
            Ready
        }

        private readonly PlayerHubShell _shell;
        private readonly VisualElement _root;
        private readonly Label _seasonValue;
        private readonly Label _phaseValue;
        private readonly Label _campValue;
        private readonly Label _scheduleValue;
        private readonly Label _registrationValue;
        private readonly Label _rosterValue;
        private readonly Label _formationValue;
        private readonly Label _roomValue;
        private readonly Label _lockReasonLabel;
        private readonly Label _receiptLabel;
        private readonly ImperialFinalRoomSummaryView _imperialFinalRoom;
        private readonly RowPane _teamsPane;
        private readonly RowPane _schedulePane;
        private readonly Button _registerButton;
        private readonly Button _formationButton;
        private readonly Button _roomButton;
        private readonly Button _refreshButton;

        private SeasonLobbyViewState _state = new SeasonLobbyViewState();
        private LifecycleState _lifecycle = LifecycleState.Hidden;
        private bool _pending;
        private bool _disposed;

        public SeasonLobbyMode Mode { get; }
        public bool IsDisposed => _disposed;
        public bool IsPending => !_disposed && (_pending || _shell.IsPending);

        public event Action RegisterRequested;
        public event Action FormationRequested;
        public event Action RoomRequested;
        public event Action RefreshRequested;
        public event Action CloseRequested;
        public event Action RetryRequested;

        public static SeasonLobbyPanel TryMount(VisualElement host, SeasonLobbyMode mode)
        {
            if (host == null || !Enum.IsDefined(typeof(SeasonLobbyMode), mode))
            {
                return null;
            }

            string title = mode == SeasonLobbyMode.Imperial ? "皇城争夺" : "九州沙盘";
            PlayerHubShell shell = PlayerHubShell.TryMount(host, title);
            if (shell == null || shell.Body == null)
            {
                return null;
            }

            return new SeasonLobbyPanel(shell, mode);
        }

        private SeasonLobbyPanel(PlayerHubShell shell, SeasonLobbyMode mode)
        {
            _shell = shell;
            Mode = mode;

            bool isImperial = mode == SeasonLobbyMode.Imperial;
            _root = new VisualElement { name = "seasonLobbyRoot" };
            _root.AddToClassList("player-hub-panel");
            _root.AddToClassList("player-hub-season-lobby");
            _root.style.flexDirection = FlexDirection.Column;
            _root.style.flexGrow = 1;
            _root.style.flexShrink = 1;
            _root.style.minHeight = 0;

            if (isImperial)
            {
                _imperialFinalRoom = new ImperialFinalRoomSummaryView();
                _root.Add(_imperialFinalRoom);
            }
            VisualElement split = new VisualElement { name = "seasonSplit" };
            split.style.flexDirection = FlexDirection.Row;
            split.style.flexGrow = 1;
            split.style.flexShrink = 1;
            split.style.flexBasis = 0;
            split.style.minHeight = 0;
            _root.Add(split);

            ScrollView leftScroll = new ScrollView(ScrollViewMode.Vertical) { name = "seasonOverviewScroll" };
            leftScroll.AddToClassList("player-hub-list");
            leftScroll.AddToClassList("player-hub-scroll");
            leftScroll.style.flexGrow = 0;
            leftScroll.style.minHeight = 0;
            split.Add(leftScroll);

            VisualElement headerCard = CreateCard("seasonOverviewCard");
            headerCard.style.flexShrink = 0;
            Label overviewHeading = new Label("赛季概览");
            overviewHeading.AddToClassList("player-hub-heading");
            headerCard.Add(overviewHeading);

            _seasonValue = AddFieldRow(headerCard, "当前赛季");
            _phaseValue = AddFieldRow(headerCard, "赛季阶段");
            _campValue = AddFieldRow(headerCard, "所属阵营");
            _scheduleValue = AddFieldRow(headerCard, "赛程说明");
            leftScroll.Add(headerCard);

            VisualElement statusCard = CreateCard("seasonStatusCard");
            statusCard.style.flexShrink = 0;
            Label statusHeading = new Label("备战状态");
            statusHeading.AddToClassList("player-hub-heading");
            statusCard.Add(statusHeading);

            _registrationValue = AddFieldRow(statusCard, "报名与资格");
            _rosterValue = AddFieldRow(statusCard, "参战名册");
            _formationValue = AddFieldRow(statusCard, "出战编队");
            _roomValue = AddFieldRow(statusCard, "战场房间");

            _lockReasonLabel = new Label { name = "seasonUnavailableReason" };
            _lockReasonLabel.AddToClassList("player-hub-notice");
            _lockReasonLabel.AddToClassList("player-hub-muted");
            _lockReasonLabel.style.whiteSpace = WhiteSpace.Normal;
            _lockReasonLabel.style.display = DisplayStyle.None;
            statusCard.Add(_lockReasonLabel);

            _receiptLabel = new Label { name = "seasonLastReceipt" };
            _receiptLabel.AddToClassList("player-hub-receipt");
            _receiptLabel.AddToClassList("player-hub-muted");
            _receiptLabel.style.whiteSpace = WhiteSpace.Normal;
            _receiptLabel.style.display = DisplayStyle.None;
            statusCard.Add(_receiptLabel);
            leftScroll.Add(statusCard);

            VisualElement panesHost = new VisualElement { name = "seasonScrollPanes" };
            panesHost.AddToClassList("player-hub-detail");
            panesHost.AddToClassList("player-hub-section-group");
            panesHost.style.flexDirection = FlexDirection.Column;
            panesHost.style.flexGrow = 1;
            panesHost.style.flexShrink = 1;
            panesHost.style.flexBasis = 0;
            panesHost.style.minWidth = 0;
            panesHost.style.minHeight = 0;

            _teamsPane = new RowPane(
                "seasonTeamsScroll",
                isImperial ? "当前皇城队伍" : "当前沙盘队伍",
                "当前暂无已报名队伍，可待报名开启或点击刷新查看。");
            _schedulePane = new RowPane(
                "seasonScheduleScroll",
                isImperial ? "皇城赛程时间表" : "九州沙盘赛程表",
                "当前暂无赛程时间表安排。");

            panesHost.Add(_teamsPane.Root);
            panesHost.Add(_schedulePane.Root);
            split.Add(panesHost);

            VisualElement actionBar = new VisualElement { name = "seasonActionBar" };
            actionBar.AddToClassList("player-hub-actions");
            actionBar.style.flexDirection = FlexDirection.Row;
            actionBar.style.flexWrap = Wrap.Wrap;
            actionBar.style.flexShrink = 0;

            _registerButton = CreateActionButton(RegisterButtonName, "报名参赛", true, OnRegisterClicked);
            _formationButton = CreateActionButton(FormationButtonName, "编队布阵", false, OnFormationClicked);
            _roomButton = CreateActionButton(
                RoomButtonName,
                isImperial ? "进入皇城房间" : "进入沙盘房间",
                true,
                OnRoomClicked);
            _refreshButton = CreateActionButton(RefreshButtonName, "刷新大厅", false, OnRefreshClicked);

            actionBar.Add(_registerButton);
            actionBar.Add(_formationButton);
            actionBar.Add(_roomButton);
            actionBar.Add(_refreshButton);
            _root.Add(actionBar);

            _shell.Body.Add(_root);
            _shell.CloseRequested += OnShellCloseRequested;
            _shell.RetryRequested += OnShellRetryRequested;

            ApplyState(_state);
            UpdateActionStates();
        }

        public void Show(SeasonLobbyViewState state)
        {
            if (_disposed)
            {
                return;
            }

            _lifecycle = LifecycleState.Ready;
            _root.style.display = DisplayStyle.Flex;
            ApplyState(state);
            _shell.Show();
            UpdateActionStates();
        }

        public void ApplyState(SeasonLobbyViewState state)
        {
            if (_disposed)
            {
                return;
            }

            _state = state ?? new SeasonLobbyViewState();

            _seasonValue.text = Fallback(_state.Season, "暂无赛季信息");
            _phaseValue.text = Fallback(_state.Phase, "未开启");
            _campValue.text = Fallback(_state.Camp, "未分配阵营");
            _scheduleValue.text = Fallback(_state.Schedule, "暂无赛程说明");
            _registrationValue.text = BuildRegistrationSummary(_state);
            _rosterValue.text = Fallback(_state.Roster, "暂无名册信息");
            _formationValue.text = Fallback(_state.Formation, "尚未配置出战编队");
            _roomValue.text = BuildRoomSummary(_state);
            _imperialFinalRoom?.Bind(_state.ImperialFinalRoom);

            string lockText = BuildLockSummary(_state);
            _lockReasonLabel.text = lockText;
            _lockReasonLabel.style.display = string.IsNullOrEmpty(lockText) ? DisplayStyle.None : DisplayStyle.Flex;

            bool hasReceipt = !string.IsNullOrWhiteSpace(_state.LastReceipt);
            _receiptLabel.text = hasReceipt ? "最近回执：" + _state.LastReceipt.Trim() : string.Empty;
            _receiptLabel.style.display = hasReceipt ? DisplayStyle.Flex : DisplayStyle.None;

            _teamsPane.Bind(_state.Teams);
            _schedulePane.Bind(_state.ScheduleRows);
            UpdateActionStates();
        }

        public void ShowLoading(string message = "正在加载赛季大厅...")
        {
            if (_disposed)
            {
                return;
            }

            _lifecycle = LifecycleState.Loading;
            UpdateActionStates();
            _shell.ShowLoading(Fallback(message, "正在加载赛季大厅..."));
        }

        public void ShowError(string message)
        {
            if (_disposed)
            {
                return;
            }

            _lifecycle = LifecycleState.Error;
            UpdateActionStates();
            _shell.ShowError(Fallback(message, "赛季大厅加载失败，请稍后重试。"));
        }

        public void SetPending(bool pending, string message = null)
        {
            if (_disposed)
            {
                return;
            }

            _pending = pending;
            _shell.SetPending(pending, message);
            UpdateActionStates();
        }

        public void Hide()
        {
            if (_disposed)
            {
                return;
            }

            _lifecycle = LifecycleState.Hidden;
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
            _lifecycle = LifecycleState.Hidden;
            _pending = false;

            _registerButton.clicked -= OnRegisterClicked;
            _formationButton.clicked -= OnFormationClicked;
            _roomButton.clicked -= OnRoomClicked;
            _refreshButton.clicked -= OnRefreshClicked;
            _shell.CloseRequested -= OnShellCloseRequested;
            _shell.RetryRequested -= OnShellRetryRequested;

            DisableAllActions();
            _root.style.display = DisplayStyle.None;
            _shell.Hide();
            _shell.Dispose();

            RegisterRequested = null;
            FormationRequested = null;
            RoomRequested = null;
            RefreshRequested = null;
            CloseRequested = null;
            RetryRequested = null;
        }

        private bool CanDispatchInteractiveAction()
        {
            return !_disposed && _lifecycle == LifecycleState.Ready && !_pending && !_shell.IsPending;
        }

        private void UpdateActionStates()
        {
            bool interactive = CanDispatchInteractiveAction();
            _registerButton.SetEnabled(interactive && _state.CanRegister);
            _formationButton.SetEnabled(interactive && _state.CanEditFormation);
            _roomButton.SetEnabled(interactive && _state.CanEnterRoom);
            _refreshButton.SetEnabled(interactive);
        }

        private void DisableAllActions()
        {
            _registerButton.SetEnabled(false);
            _formationButton.SetEnabled(false);
            _roomButton.SetEnabled(false);
            _refreshButton.SetEnabled(false);
        }

        private void OnRegisterClicked()
        {
            if (CanDispatchInteractiveAction() && _state.CanRegister)
            {
                RegisterRequested?.Invoke();
            }
        }

        private void OnFormationClicked()
        {
            if (CanDispatchInteractiveAction() && _state.CanEditFormation)
            {
                FormationRequested?.Invoke();
            }
        }

        private void OnRoomClicked()
        {
            if (CanDispatchInteractiveAction() && _state.CanEnterRoom)
            {
                RoomRequested?.Invoke();
            }
        }

        private void OnRefreshClicked()
        {
            if (CanDispatchInteractiveAction())
            {
                RefreshRequested?.Invoke();
            }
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

        private static VisualElement CreateCard(string name)
        {
            VisualElement card = new VisualElement { name = name };
            card.AddToClassList("player-hub-card");
            card.style.flexShrink = 0;
            return card;
        }

        private static Label AddFieldRow(VisualElement parent, string caption)
        {
            VisualElement row = new VisualElement();
            row.AddToClassList("player-hub-row");
            row.style.flexDirection = FlexDirection.Row;
            row.style.justifyContent = Justify.SpaceBetween;

            Label key = new Label(caption);
            key.AddToClassList("player-hub-label");
            key.style.flexShrink = 0;

            Label value = new Label();
            value.AddToClassList("player-hub-value");
            value.style.flexShrink = 1;
            value.style.whiteSpace = WhiteSpace.Normal;

            row.Add(key);
            row.Add(value);
            parent.Add(row);
            return value;
        }

        private static Button CreateActionButton(string name, string text, bool primary, Action handler)
        {
            Button button = new Button(handler)
            {
                name = name,
                text = text
            };
            button.AddToClassList("player-hub-button");
            button.AddToClassList(primary ? "player-hub-button--primary" : "player-hub-button--secondary");
            button.SetEnabled(false);
            return button;
        }

        private static string BuildRegistrationSummary(SeasonLobbyViewState state)
        {
            string baseText = Fallback(state.Registration, "暂无报名资格信息");
            return state.CanRegister ? baseText + "（可报名）" : baseText + "（当前不可报名）";
        }

        private static string BuildRoomSummary(SeasonLobbyViewState state)
        {
            string baseText = Fallback(state.Room, "战场房间暂未开启");
            return state.CanEnterRoom ? baseText + "（可进入）" : baseText + "（不可进入）";
        }

        private static string BuildLockSummary(SeasonLobbyViewState state)
        {
            if (!string.IsNullOrWhiteSpace(state.UnavailableReason))
            {
                return "限制说明：" + state.UnavailableReason.Trim();
            }

            if (!state.CanRegister && !state.CanEnterRoom)
            {
                return "当前阶段暂未满足报名或入场条件，请关注资格说明与赛程安排。";
            }

            return string.Empty;
        }

        private static string Fallback(string value, string fallback)
        {
            return string.IsNullOrWhiteSpace(value) ? fallback : value.Trim();
        }

        private sealed class RowPane
        {
            private readonly string _title;
            private readonly Label _header;
            private readonly ScrollView _scroll;
            private readonly Label _emptyLabel;
            private readonly List<RowItem> _pool = new List<RowItem>();

            public VisualElement Root { get; }

            public RowPane(string scrollName, string title, string emptyMessage)
            {
                _title = title;

                Root = new VisualElement();
                Root.AddToClassList("player-hub-section");
                Root.AddToClassList("player-hub-card");
                Root.style.flexDirection = FlexDirection.Column;
                Root.style.flexGrow = 1;
                Root.style.flexShrink = 1;
                Root.style.flexBasis = 0;
                Root.style.minHeight = 0;

                _header = new Label(title + "（0）");
                _header.AddToClassList("player-hub-section-title");
                _header.style.flexShrink = 0;
                Root.Add(_header);

                _scroll = new ScrollView(ScrollViewMode.Vertical) { name = scrollName };
                _scroll.AddToClassList("player-hub-scroll");
                _scroll.style.flexGrow = 1;
                _scroll.style.flexShrink = 1;
                _scroll.style.flexBasis = 0;
                _scroll.style.minHeight = 0;
                _scroll.style.maxHeight = StyleKeyword.None;

                _emptyLabel = new Label(emptyMessage);
                _emptyLabel.AddToClassList("player-hub-empty");
                _emptyLabel.AddToClassList("player-hub-muted");
                _emptyLabel.style.whiteSpace = WhiteSpace.Normal;
                _scroll.Add(_emptyLabel);

                Root.Add(_scroll);
            }

            public void Bind(IReadOnlyList<SeasonLobbyRow> rows)
            {
                var offset = _scroll.scrollOffset;
                int count = rows?.Count ?? 0;
                _header.text = $"{_title}（{count}）";
                _emptyLabel.style.display = count == 0 ? DisplayStyle.Flex : DisplayStyle.None;

                for (int i = 0; i < count; i++)
                {
                    if (i >= _pool.Count)
                    {
                        RowItem created = new RowItem();
                        _pool.Add(created);
                        _scroll.Add(created.Root);
                    }

                    _pool[i].Bind(rows[i]);
                }

                for (int i = count; i < _pool.Count; i++)
                {
                    _pool[i].Hide();
                }

                _scroll.scrollOffset = offset;
            }
        }

        private sealed class RowItem
        {
            private readonly Label _nameLabel;
            private readonly Label _statusLabel;
            private readonly Label _detailLabel;

            public VisualElement Root { get; }

            public RowItem()
            {
                Root = new VisualElement();
                Root.AddToClassList("player-hub-list-item");
                Root.AddToClassList("player-hub-row");

                VisualElement top = new VisualElement();
                top.style.flexDirection = FlexDirection.Row;
                top.style.justifyContent = Justify.SpaceBetween;

                _nameLabel = new Label();
                _nameLabel.AddToClassList("player-hub-label");

                _statusLabel = new Label();
                _statusLabel.AddToClassList("player-hub-badge");

                top.Add(_nameLabel);
                top.Add(_statusLabel);

                _detailLabel = new Label();
                _detailLabel.AddToClassList("player-hub-muted");
                _detailLabel.style.whiteSpace = WhiteSpace.Normal;

                Root.Add(top);
                Root.Add(_detailLabel);
            }

            public void Bind(SeasonLobbyRow row)
            {
                Root.style.display = DisplayStyle.Flex;
                string name = Fallback(row?.Name, "未命名条目");
                bool isMine = row != null && row.IsMine;
                _nameLabel.text = isMine ? name + "（我的）" : name;
                _statusLabel.text = Fallback(row?.Status, "待定");
                _detailLabel.text = Fallback(row?.Detail, "暂无详情");
                Root.EnableInClassList("player-hub-row--mine", isMine);
                _statusLabel.EnableInClassList("player-hub-badge--mine", isMine);
            }

            public void Hide()
            {
                Root.style.display = DisplayStyle.None;
            }
        }
    }
}
