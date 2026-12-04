using System;
using System.Collections.Generic;
using Sanguo.UI.PlayerHub;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Legion
{
    public sealed class LegionPanel : IDisposable
    {
        private const float DirectoryItemHeight = 76f;

        private readonly PlayerHubShell _shell;
        private readonly List<LegionDirectoryRow> _directoryRows = new List<LegionDirectoryRow>();

        private readonly VisualElement _directorySplit;
        private readonly Label _pendingApplicationLabel;
        private readonly Label _directoryEmptyLabel;
        private readonly ListView _directoryListView;
        private readonly Button _loadMoreButton;

        private readonly TextField _createNameField;
        private readonly Toggle _createFreeJoinToggle;
        private readonly Label _createCostLabel;
        private readonly Label _createFeedbackLabel;
        private readonly Button _createButton;

        private readonly VisualElement _currentRoot;
        private readonly Label _currentNameLabel;
        private readonly Label _currentOfficeBadge;
        private readonly Label _currentMetaLabel;
        private readonly Label _currentAnnouncementLabel;
        private readonly Label _leaveLockLabel;
        private Button _dailyButton;
        private readonly Button _leaveButton;
        private readonly VisualElement _leaveConfirmGroup;
        private readonly Button _leaveConfirmButton;
        private readonly Button _leaveCancelButton;

        private readonly Label _membersEmptyLabel;
        private readonly ScrollView _membersScrollView;
        private readonly Label _applicationsEmptyLabel;
        private readonly ScrollView _applicationsScrollView;

        private LegionViewState _state;
        private string _lastCurrentLegionId;
        private bool _confirmingLeave;
        private bool _disposed;

        public event Action<LegionIntent> ActionRequested;
        public event Action DailyRequested;
        public event Action LoadMoreRequested;
        public event Action CloseRequested;
        public event Action RetryRequested;

        public static LegionPanel TryMount(VisualElement host)
        {
            if (host == null)
            {
                return null;
            }

            PlayerHubShell shell = PlayerHubShell.TryMount(host, "军团", PlayerHubPresentation.SubPage);
            return shell == null ? null : new LegionPanel(shell);
        }

        private LegionPanel(PlayerHubShell shell)
        {
            _shell = shell ?? throw new ArgumentNullException(nameof(shell));
            _shell.CloseRequested += OnShellCloseRequested;
            _shell.RetryRequested += OnShellRetryRequested;

            VisualElement body = _shell.Body;
            body.style.flexGrow = 1f;

            _directorySplit = BuildDirectoryView(
                out _pendingApplicationLabel,
                out _directoryEmptyLabel,
                out _directoryListView,
                out _loadMoreButton,
                out _createNameField,
                out _createFreeJoinToggle,
                out _createCostLabel,
                out _createFeedbackLabel,
                out _createButton);

            _currentRoot = BuildCurrentView(
                out _currentNameLabel,
                out _currentOfficeBadge,
                out _currentMetaLabel,
                out _currentAnnouncementLabel,
                out _leaveLockLabel,
                out _leaveButton,
                out _leaveConfirmGroup,
                out _leaveConfirmButton,
                out _leaveCancelButton,
                out _membersEmptyLabel,
                out _membersScrollView,
                out _applicationsEmptyLabel,
                out _applicationsScrollView);

            body.Add(_directorySplit);
            body.Add(_currentRoot);

            SetVisible(_directorySplit, false);
            SetVisible(_currentRoot, false);
        }

        public void Show(LegionViewState state)
        {
            if (_disposed)
            {
                return;
            }

            string nextCurrentId = state?.Current?.Id;
            if (!string.Equals(_lastCurrentLegionId, nextCurrentId, StringComparison.Ordinal) ||
                state?.Current == null ||
                !state.CanLeave)
            {
                _confirmingLeave = false;
            }

            _state = state;
            _lastCurrentLegionId = nextCurrentId;

            RenderState();
            _shell.Show();
        }

        public void ShowLoading(string message)
        {
            if (_disposed)
            {
                return;
            }

            _shell.ShowLoading(message);
            UpdateInteractivity();
        }

        public void ShowError(string message)
        {
            if (_disposed)
            {
                return;
            }

            _shell.ShowError(message);
            UpdateInteractivity();
        }

        public void SetPending(bool pending, string message = null)
        {
            if (_disposed)
            {
                return;
            }

            _shell.SetPending(pending, message);
            UpdateInteractivity();
        }

        public void Hide()
        {
            if (_disposed)
            {
                return;
            }

            _confirmingLeave = false;
            UpdateLeaveSection();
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

            _loadMoreButton.clicked -= OnLoadMoreClicked;
            _createButton.clicked -= OnCreateClicked;
            _dailyButton.clicked -= OnDailyClicked;
            _leaveButton.clicked -= OnLeaveClicked;
            _leaveConfirmButton.clicked -= OnLeaveConfirmClicked;
            _leaveCancelButton.clicked -= OnLeaveCancelClicked;
            _createNameField.UnregisterValueChangedCallback(OnCreateNameChanged);

            _directoryRows.Clear();
            _directoryListView.itemsSource = null;
            ClearApplicationBindings();

            _state = null;
            _shell.Dispose();
        }

        private VisualElement BuildDirectoryView(
            out Label pendingApplicationLabel,
            out Label directoryEmptyLabel,
            out ListView directoryListView,
            out Button loadMoreButton,
            out TextField createNameField,
            out Toggle createFreeJoinToggle,
            out Label createCostLabel,
            out Label createFeedbackLabel,
            out Button createButton)
        {
            VisualElement split = new VisualElement();
            split.AddToClassList("player-hub-split");
            split.style.flexGrow = 1f;

            VisualElement listPane = new VisualElement();
            listPane.AddToClassList("player-hub-list");
            listPane.style.flexGrow = 1f;

            Label directoryHeading = new Label("军团名录");
            directoryHeading.AddToClassList("player-hub-heading");
            listPane.Add(directoryHeading);

            pendingApplicationLabel = new Label();
            pendingApplicationLabel.AddToClassList("player-hub-caption");
            SetVisible(pendingApplicationLabel, false);
            listPane.Add(pendingApplicationLabel);

            directoryEmptyLabel = new Label("暂无可加入的军团");
            directoryEmptyLabel.AddToClassList("player-hub-empty");
            SetVisible(directoryEmptyLabel, false);
            listPane.Add(directoryEmptyLabel);

            directoryListView = new ListView(_directoryRows, DirectoryItemHeight, MakeDirectoryItem, BindDirectoryItem);
            directoryListView.unbindItem = UnbindDirectoryItem;
            directoryListView.selectionType = SelectionType.None;
            directoryListView.style.flexGrow = 1f;
            directoryListView.style.minHeight = 240f;
            listPane.Add(directoryListView);

            VisualElement listActions = new VisualElement();
            listActions.AddToClassList("player-hub-actions");
            loadMoreButton = new Button { name = "legionLoadMoreButton", text = "加载更多" };
            loadMoreButton.AddToClassList("player-hub-button");
            loadMoreButton.clicked += OnLoadMoreClicked;
            SetVisible(loadMoreButton, false);
            listActions.Add(loadMoreButton);
            listPane.Add(listActions);

            VisualElement createPane = new VisualElement();
            createPane.AddToClassList("player-hub-detail");

            Label createHeading = new Label("创建军团");
            createHeading.AddToClassList("player-hub-heading");
            createPane.Add(createHeading);

            createNameField = new TextField("军团名称") { name = "legionCreateName" };
            createNameField.RegisterValueChangedCallback(OnCreateNameChanged);
            createPane.Add(createNameField);

            createFreeJoinToggle = new Toggle("允许自由加入") { name = "legionCreateFreeJoin" };
            createPane.Add(createFreeJoinToggle);

            createCostLabel = new Label();
            createCostLabel.AddToClassList("player-hub-caption");
            SetVisible(createCostLabel, false);
            createPane.Add(createCostLabel);

            createFeedbackLabel = new Label();
            createFeedbackLabel.AddToClassList("player-hub-caption");
            SetVisible(createFeedbackLabel, false);
            createPane.Add(createFeedbackLabel);

            VisualElement createActions = new VisualElement();
            createActions.AddToClassList("player-hub-actions");
            createButton = new Button { name = "legionCreateButton", text = "创建军团" };
            createButton.AddToClassList("player-hub-button");
            createButton.AddToClassList("player-hub-button--primary");
            createButton.clicked += OnCreateClicked;
            createActions.Add(createButton);
            createPane.Add(createActions);

            split.Add(listPane);
            split.Add(createPane);
            return split;
        }

        private VisualElement BuildCurrentView(
            out Label currentNameLabel,
            out Label currentOfficeBadge,
            out Label currentMetaLabel,
            out Label currentAnnouncementLabel,
            out Label leaveLockLabel,
            out Button leaveButton,
            out VisualElement leaveConfirmGroup,
            out Button leaveConfirmButton,
            out Button leaveCancelButton,
            out Label membersEmptyLabel,
            out ScrollView membersScrollView,
            out Label applicationsEmptyLabel,
            out ScrollView applicationsScrollView)
        {
            VisualElement root = new VisualElement();
            root.style.flexGrow = 1f;

            VisualElement summaryCard = new VisualElement();
            summaryCard.AddToClassList("player-hub-detail");

            VisualElement headerRow = new VisualElement();
            headerRow.style.flexDirection = FlexDirection.Row;
            headerRow.style.alignItems = Align.Center;

            currentNameLabel = new Label();
            currentNameLabel.AddToClassList("player-hub-heading");
            headerRow.Add(currentNameLabel);

            currentOfficeBadge = new Label();
            currentOfficeBadge.AddToClassList("player-hub-badge");
            headerRow.Add(currentOfficeBadge);
            summaryCard.Add(headerRow);

            currentMetaLabel = new Label();
            currentMetaLabel.AddToClassList("player-hub-caption");
            summaryCard.Add(currentMetaLabel);

            currentAnnouncementLabel = new Label();
            currentAnnouncementLabel.AddToClassList("player-hub-caption");
            summaryCard.Add(currentAnnouncementLabel);

            leaveLockLabel = new Label();
            leaveLockLabel.AddToClassList("player-hub-caption");
            SetVisible(leaveLockLabel, false);
            summaryCard.Add(leaveLockLabel);

            VisualElement leaveBar = new VisualElement();
            leaveBar.AddToClassList("player-hub-actions");

            _dailyButton = new Button { name = "legionDailyButton", text = "军团日常" };
            _dailyButton.AddToClassList("player-hub-button");
            _dailyButton.AddToClassList("player-hub-button--primary");
            _dailyButton.clicked += OnDailyClicked;
            leaveBar.Add(_dailyButton);

            leaveButton = new Button { name = "legionLeaveButton", text = "退出军团" };
            leaveButton.AddToClassList("player-hub-button");
            leaveButton.clicked += OnLeaveClicked;
            leaveBar.Add(leaveButton);

            leaveConfirmGroup = new VisualElement();
            leaveConfirmGroup.AddToClassList("player-hub-actions");

            Label confirmPrompt = new Label("确认退出当前军团？");
            confirmPrompt.AddToClassList("player-hub-caption");
            leaveConfirmGroup.Add(confirmPrompt);

            leaveConfirmButton = new Button { name = "legionLeaveConfirmButton", text = "确认退出" };
            leaveConfirmButton.AddToClassList("player-hub-button");
            leaveConfirmButton.AddToClassList("player-hub-button--primary");
            leaveConfirmButton.clicked += OnLeaveConfirmClicked;
            leaveConfirmGroup.Add(leaveConfirmButton);

            leaveCancelButton = new Button { name = "legionLeaveCancelButton", text = "取消" };
            leaveCancelButton.AddToClassList("player-hub-button");
            leaveCancelButton.clicked += OnLeaveCancelClicked;
            leaveConfirmGroup.Add(leaveCancelButton);

            SetVisible(leaveConfirmGroup, false);
            leaveBar.Add(leaveConfirmGroup);
            summaryCard.Add(leaveBar);
            root.Add(summaryCard);

            VisualElement split = new VisualElement();
            split.AddToClassList("player-hub-split");
            split.style.flexGrow = 1f;

            VisualElement membersPane = new VisualElement();
            membersPane.AddToClassList("player-hub-list");
            membersPane.style.flexGrow = 1f;

            Label membersHeading = new Label("军团成员");
            membersHeading.AddToClassList("player-hub-heading");
            membersPane.Add(membersHeading);

            membersEmptyLabel = new Label("暂无军团成员");
            membersEmptyLabel.AddToClassList("player-hub-empty");
            SetVisible(membersEmptyLabel, false);
            membersPane.Add(membersEmptyLabel);

            membersScrollView = new ScrollView();
            membersScrollView.style.flexGrow = 1f;
            membersPane.Add(membersScrollView);

            VisualElement applicationsPane = new VisualElement();
            applicationsPane.AddToClassList("player-hub-detail");
            applicationsPane.style.flexGrow = 1f;

            Label applicationsHeading = new Label("入会申请");
            applicationsHeading.AddToClassList("player-hub-heading");
            applicationsPane.Add(applicationsHeading);

            applicationsEmptyLabel = new Label("暂无入会申请");
            applicationsEmptyLabel.AddToClassList("player-hub-empty");
            SetVisible(applicationsEmptyLabel, false);
            applicationsPane.Add(applicationsEmptyLabel);

            applicationsScrollView = new ScrollView();
            applicationsScrollView.style.flexGrow = 1f;
            applicationsPane.Add(applicationsScrollView);

            split.Add(membersPane);
            split.Add(applicationsPane);
            root.Add(split);
            return root;
        }

        private VisualElement MakeDirectoryItem()
        {
            VisualElement row = new VisualElement();
            row.AddToClassList("player-hub-row");
            row.style.flexDirection = FlexDirection.Row;
            row.style.alignItems = Align.Center;

            VisualElement info = new VisualElement();
            info.style.flexGrow = 1f;

            Label title = new Label { name = "title" };
            title.AddToClassList("player-hub-heading");
            info.Add(title);

            Label meta = new Label { name = "meta" };
            meta.AddToClassList("player-hub-caption");
            info.Add(meta);

            Label reason = new Label { name = "reason" };
            reason.AddToClassList("player-hub-caption");
            info.Add(reason);

            Button applyButton = new Button { name = "legionApplyButton", text = "申请加入" };
            applyButton.AddToClassList("player-hub-button");
            applyButton.style.flexShrink = 0f;
            applyButton.clicked += () => OnApplyClicked(applyButton);

            row.Add(info);
            row.Add(applyButton);
            return row;
        }

        private void BindDirectoryItem(VisualElement element, int index)
        {
            Button applyButton = element.Q<Button>("legionApplyButton");
            if (index < 0 || index >= _directoryRows.Count)
            {
                if (applyButton != null)
                {
                    applyButton.userData = null;
                    applyButton.SetEnabled(false);
                }

                return;
            }

            LegionDirectoryRow data = _directoryRows[index];
            Label title = element.Q<Label>("title");
            Label meta = element.Q<Label>("meta");
            Label reason = element.Q<Label>("reason");

            if (title != null)
            {
                title.text = string.IsNullOrWhiteSpace(data.Name) ? "未命名军团" : data.Name;
            }

            if (meta != null)
            {
                string metaText = JoinNonEmpty(data.PowerText, data.OccupancyText, data.AdmissionText);
                meta.text = metaText;
                SetVisible(meta, !string.IsNullOrEmpty(metaText));
            }

            bool hasReason = !data.CanApply && !string.IsNullOrWhiteSpace(data.UnavailableReason);
            if (reason != null)
            {
                reason.text = hasReason ? data.UnavailableReason : string.Empty;
                SetVisible(reason, hasReason);
            }

            if (applyButton != null)
            {
                applyButton.userData = data;
                applyButton.text = string.IsNullOrWhiteSpace(data.ApplyActionLabel) ? "申请加入" : data.ApplyActionLabel;
                bool canApply = !_shell.IsPending && data.CanApply && !string.IsNullOrWhiteSpace(data.Id);
                applyButton.SetEnabled(canApply);
            }
        }

        private void UnbindDirectoryItem(VisualElement element, int index)
        {
            Button applyButton = element.Q<Button>("legionApplyButton");
            if (applyButton != null)
            {
                applyButton.userData = null;
            }
        }

        private VisualElement CreateMemberRow()
        {
            VisualElement row = new VisualElement();
            row.AddToClassList("player-hub-row");

            VisualElement top = new VisualElement();
            top.style.flexDirection = FlexDirection.Row;
            top.style.alignItems = Align.Center;

            Label nameLabel = new Label { name = "name" };
            nameLabel.AddToClassList("player-hub-heading");
            top.Add(nameLabel);

            Label officeBadge = new Label { name = "office" };
            officeBadge.AddToClassList("player-hub-badge");
            top.Add(officeBadge);

            Label metaLabel = new Label { name = "meta" };
            metaLabel.AddToClassList("player-hub-caption");

            row.Add(top);
            row.Add(metaLabel);
            return row;
        }

        private VisualElement CreateApplicationRow()
        {
            VisualElement row = new VisualElement();
            row.AddToClassList("player-hub-row");
            row.style.flexDirection = FlexDirection.Row;
            row.style.alignItems = Align.Center;

            VisualElement info = new VisualElement();
            info.style.flexGrow = 1f;

            Label nameLabel = new Label { name = "name" };
            nameLabel.AddToClassList("player-hub-heading");
            info.Add(nameLabel);

            Label timeLabel = new Label { name = "time" };
            timeLabel.AddToClassList("player-hub-caption");
            info.Add(timeLabel);

            Label reasonLabel = new Label { name = "reason" };
            reasonLabel.AddToClassList("player-hub-caption");
            info.Add(reasonLabel);

            Button approveButton = new Button { name = "legionApproveButton", text = "批准" };
            approveButton.AddToClassList("player-hub-button");
            approveButton.AddToClassList("player-hub-button--primary");
            approveButton.style.flexShrink = 0f;
            approveButton.clicked += () => OnApproveClicked(approveButton);

            row.Add(info);
            row.Add(approveButton);
            return row;
        }

        private void RenderState()
        {
            bool hasCurrent = _state?.Current != null;
            SetVisible(_directorySplit, !hasCurrent);
            SetVisible(_currentRoot, hasCurrent);

            if (hasCurrent)
            {
                RenderCurrentView();
            }
            else
            {
                RenderDirectoryView();
            }
        }

        private void RenderDirectoryView()
        {
            string pendingText = _state?.PendingApplicationText;
            _pendingApplicationLabel.text = pendingText ?? string.Empty;
            SetVisible(_pendingApplicationLabel, !string.IsNullOrWhiteSpace(pendingText));

            ScrollView directoryScroll = _directoryListView.Q<ScrollView>();
            Vector2 savedOffset = directoryScroll != null ? directoryScroll.scrollOffset : Vector2.zero;

            _directoryRows.Clear();
            IReadOnlyList<LegionDirectoryRow> rows = _state?.Directory;
            if (rows != null)
            {
                for (int i = 0; i < rows.Count; i++)
                {
                    if (rows[i] != null)
                    {
                        _directoryRows.Add(rows[i]);
                    }
                }
            }

            bool hasRows = _directoryRows.Count > 0;
            SetVisible(_directoryEmptyLabel, !hasRows);
            SetVisible(_directoryListView, hasRows);
            _directoryListView.RefreshItems();

            if (directoryScroll != null)
            {
                directoryScroll.scrollOffset = savedOffset;
            }

            bool canLoadMore = _state != null && _state.CanLoadMoreDirectory;
            SetVisible(_loadMoreButton, canLoadMore);
            _loadMoreButton.SetEnabled(canLoadMore && !_shell.IsPending);

            UpdateCreateSection();
        }

        private void RenderCurrentView()
        {
            LegionSummaryView current = _state.Current;
            _currentNameLabel.text = string.IsNullOrWhiteSpace(current.Name) ? "未命名军团" : current.Name;

            bool hasOffice = !string.IsNullOrWhiteSpace(current.OfficeLabel);
            _currentOfficeBadge.text = hasOffice ? current.OfficeLabel : string.Empty;
            SetVisible(_currentOfficeBadge, hasOffice);

            string metaText = JoinNonEmpty(current.PowerText, current.OccupancyText, current.AdmissionText);
            _currentMetaLabel.text = metaText;
            SetVisible(_currentMetaLabel, !string.IsNullOrEmpty(metaText));

            _currentAnnouncementLabel.text = string.IsNullOrWhiteSpace(current.Announcement)
                ? "暂无军团公告"
                : current.Announcement;

            UpdateLeaveSection();
            RenderMembers(_state.Members);
            RenderApplications(_state.Applications);
        }

        private void RenderMembers(IReadOnlyList<LegionMemberView> members)
        {
            Vector2 savedOffset = _membersScrollView.scrollOffset;
            VisualElement container = _membersScrollView.contentContainer;
            int validCount = 0;

            if (members != null)
            {
                for (int i = 0; i < members.Count; i++)
                {
                    LegionMemberView member = members[i];
                    if (member == null)
                    {
                        continue;
                    }

                    VisualElement row = validCount < container.childCount
                        ? container[validCount]
                        : AddRow(container, CreateMemberRow());

                    Label nameLabel = row.Q<Label>("name");
                    Label officeBadge = row.Q<Label>("office");
                    Label metaLabel = row.Q<Label>("meta");

                    if (nameLabel != null)
                    {
                        nameLabel.text = string.IsNullOrWhiteSpace(member.Name) ? "未知成员" : member.Name;
                    }

                    bool hasOffice = !string.IsNullOrWhiteSpace(member.OfficeLabel);
                    if (officeBadge != null)
                    {
                        officeBadge.text = hasOffice ? member.OfficeLabel : string.Empty;
                        SetVisible(officeBadge, hasOffice);
                    }

                    if (metaLabel != null)
                    {
                        string levelText = member.Level > 0 ? $"Lv.{member.Level}" : null;
                        string metaText = JoinNonEmpty(levelText, member.PowerText);
                        metaLabel.text = metaText;
                        SetVisible(metaLabel, !string.IsNullOrEmpty(metaText));
                    }

                    validCount++;
                }
            }

            while (container.childCount > validCount)
            {
                container.RemoveAt(container.childCount - 1);
            }

            SetVisible(_membersEmptyLabel, validCount == 0);
            SetVisible(_membersScrollView, validCount > 0);
            _membersScrollView.scrollOffset = savedOffset;
        }

        private void RenderApplications(IReadOnlyList<LegionApplicationView> applications)
        {
            Vector2 savedOffset = _applicationsScrollView.scrollOffset;
            VisualElement container = _applicationsScrollView.contentContainer;
            bool hasCurrentId = !string.IsNullOrWhiteSpace(_state?.Current?.Id);
            int validCount = 0;

            if (applications != null)
            {
                for (int i = 0; i < applications.Count; i++)
                {
                    LegionApplicationView application = applications[i];
                    if (application == null)
                    {
                        continue;
                    }

                    VisualElement row = validCount < container.childCount
                        ? container[validCount]
                        : AddRow(container, CreateApplicationRow());

                    Label nameLabel = row.Q<Label>("name");
                    Label timeLabel = row.Q<Label>("time");
                    Label reasonLabel = row.Q<Label>("reason");
                    Button approveButton = row.Q<Button>("legionApproveButton");

                    if (nameLabel != null)
                    {
                        nameLabel.text = string.IsNullOrWhiteSpace(application.Name) ? "未知玩家" : application.Name;
                    }

                    bool hasTime = !string.IsNullOrWhiteSpace(application.TimeText);
                    if (timeLabel != null)
                    {
                        timeLabel.text = hasTime ? application.TimeText : string.Empty;
                        SetVisible(timeLabel, hasTime);
                    }

                    bool hasReason = !application.CanApprove && !string.IsNullOrWhiteSpace(application.UnavailableReason);
                    if (reasonLabel != null)
                    {
                        reasonLabel.text = hasReason ? application.UnavailableReason : string.Empty;
                        SetVisible(reasonLabel, hasReason);
                    }

                    if (approveButton != null)
                    {
                        approveButton.userData = application;
                        bool canApprove = !_shell.IsPending &&
                                          hasCurrentId &&
                                          application.CanApprove &&
                                          !string.IsNullOrWhiteSpace(application.Id);
                        approveButton.SetEnabled(canApprove);
                    }

                    validCount++;
                }
            }

            while (container.childCount > validCount)
            {
                VisualElement trailing = container[container.childCount - 1];
                Button trailingButton = trailing.Q<Button>("legionApproveButton");
                if (trailingButton != null)
                {
                    trailingButton.userData = null;
                }

                container.RemoveAt(container.childCount - 1);
            }

            SetVisible(_applicationsEmptyLabel, validCount == 0);
            SetVisible(_applicationsScrollView, validCount > 0);
            _applicationsScrollView.scrollOffset = savedOffset;
        }

        private void UpdateCreateSection()
        {
            bool canCreate = _state != null && _state.Current == null && _state.CanCreate;
            string trimmedName = (_createNameField.value ?? string.Empty).Trim();

            string costText = _state?.CreateCostText;
            _createCostLabel.text = costText ?? string.Empty;
            SetVisible(_createCostLabel, !string.IsNullOrWhiteSpace(costText));

            string feedback = null;
            if (!canCreate)
            {
                feedback = _state?.CreateLockReason;
            }
            else if (string.IsNullOrEmpty(trimmedName))
            {
                feedback = "请输入军团名称";
            }

            _createFeedbackLabel.text = feedback ?? string.Empty;
            SetVisible(_createFeedbackLabel, !string.IsNullOrWhiteSpace(feedback));

            bool interactive = !_shell.IsPending && canCreate;
            _createNameField.SetEnabled(interactive);
            _createFreeJoinToggle.SetEnabled(interactive);
            _createButton.SetEnabled(interactive && !string.IsNullOrEmpty(trimmedName));
        }

        private void UpdateLeaveSection()
        {
            bool hasCurrentId = !string.IsNullOrWhiteSpace(_state?.Current?.Id);
            bool canLeave = _state != null && _state.CanLeave && hasCurrentId;
            if (!canLeave)
            {
                _confirmingLeave = false;
            }

            bool showLockReason = !canLeave && !string.IsNullOrWhiteSpace(_state?.LeaveLockReason);
            _leaveLockLabel.text = showLockReason ? _state.LeaveLockReason : string.Empty;
            SetVisible(_leaveLockLabel, showLockReason);

            SetVisible(_leaveButton, !_confirmingLeave);
            SetVisible(_leaveConfirmGroup, _confirmingLeave);

            bool interactive = !_shell.IsPending && canLeave;
            _leaveButton.SetEnabled(interactive);
            _leaveConfirmButton.SetEnabled(interactive);
            _leaveCancelButton.SetEnabled(!_shell.IsPending);
        }

        private void UpdateInteractivity()
        {
            if (_state == null)
            {
                _loadMoreButton.SetEnabled(false);
                _createButton.SetEnabled(false);
                _dailyButton.SetEnabled(false);
                _leaveButton.SetEnabled(false);
                _leaveConfirmButton.SetEnabled(false);
                _leaveCancelButton.SetEnabled(false);
                return;
            }

            if (_state.Current == null)
            {
                ScrollView directoryScroll = _directoryListView.Q<ScrollView>();
                Vector2 savedOffset = directoryScroll != null ? directoryScroll.scrollOffset : Vector2.zero;
                _directoryListView.RefreshItems();
                if (directoryScroll != null)
                {
                    directoryScroll.scrollOffset = savedOffset;
                }

                _loadMoreButton.SetEnabled(_state.CanLoadMoreDirectory && !_shell.IsPending);
                _dailyButton.SetEnabled(false);
                UpdateCreateSection();
                return;
            }

            _dailyButton.SetEnabled(!_shell.IsPending);
            UpdateLeaveSection();

            bool hasCurrentId = !string.IsNullOrWhiteSpace(_state.Current.Id);
            VisualElement container = _applicationsScrollView.contentContainer;
            for (int i = 0; i < container.childCount; i++)
            {
                Button approveButton = container[i].Q<Button>("legionApproveButton");
                if (approveButton == null)
                {
                    continue;
                }

                LegionApplicationView application = approveButton.userData as LegionApplicationView;
                bool canApprove = !_shell.IsPending &&
                                  hasCurrentId &&
                                  application != null &&
                                  application.CanApprove &&
                                  !string.IsNullOrWhiteSpace(application.Id);
                approveButton.SetEnabled(canApprove);
            }
        }

        private void OnDailyClicked()
        {
            if (_disposed || _shell.IsPending || _state?.Current == null)
            {
                return;
            }

            DailyRequested?.Invoke();
        }

        private void OnCreateNameChanged(ChangeEvent<string> evt)
        {
            if (!_disposed)
            {
                UpdateCreateSection();
            }
        }

        private void OnCreateClicked()
        {
            if (_disposed || _shell.IsPending || _state == null || _state.Current != null || !_state.CanCreate)
            {
                return;
            }

            string trimmedName = (_createNameField.value ?? string.Empty).Trim();
            if (string.IsNullOrEmpty(trimmedName))
            {
                UpdateCreateSection();
                return;
            }

            ActionRequested?.Invoke(new LegionIntent(
                LegionAction.Create,
                name: trimmedName,
                freeJoin: _createFreeJoinToggle.value));
        }

        private void OnApplyClicked(Button button)
        {
            if (_disposed || _shell.IsPending || _state == null || _state.Current != null)
            {
                return;
            }

            LegionDirectoryRow row = button?.userData as LegionDirectoryRow;
            if (row == null || !row.CanApply || string.IsNullOrWhiteSpace(row.Id))
            {
                return;
            }

            for (int i = 0; i < _directoryRows.Count; i++)
            {
                LegionDirectoryRow candidate = _directoryRows[i];
                if (string.Equals(candidate.Id, row.Id, StringComparison.Ordinal) && candidate.CanApply)
                {
                    ActionRequested?.Invoke(new LegionIntent(LegionAction.Apply, legionId: candidate.Id));
                    return;
                }
            }
        }

        private void OnApproveClicked(Button button)
        {
            if (_disposed || _shell.IsPending || _state?.Current == null || string.IsNullOrWhiteSpace(_state.Current.Id))
            {
                return;
            }

            LegionApplicationView application = button?.userData as LegionApplicationView;
            if (application == null || !application.CanApprove || string.IsNullOrWhiteSpace(application.Id))
            {
                return;
            }

            IReadOnlyList<LegionApplicationView> applications = _state.Applications;
            if (applications == null)
            {
                return;
            }

            for (int i = 0; i < applications.Count; i++)
            {
                LegionApplicationView candidate = applications[i];
                if (candidate != null &&
                    candidate.CanApprove &&
                    string.Equals(candidate.Id, application.Id, StringComparison.Ordinal))
                {
                    ActionRequested?.Invoke(new LegionIntent(
                        LegionAction.Approve,
                        legionId: _state.Current.Id,
                        targetRoleId: candidate.Id));
                    return;
                }
            }
        }

        private void OnLeaveClicked()
        {
            if (_disposed || _shell.IsPending || _state?.Current == null || !_state.CanLeave || string.IsNullOrWhiteSpace(_state.Current.Id))
            {
                return;
            }

            _confirmingLeave = true;
            UpdateLeaveSection();
        }

        private void OnLeaveConfirmClicked()
        {
            if (_disposed || _shell.IsPending || !_confirmingLeave || _state?.Current == null || !_state.CanLeave || string.IsNullOrWhiteSpace(_state.Current.Id))
            {
                return;
            }

            _confirmingLeave = false;
            UpdateLeaveSection();
            ActionRequested?.Invoke(new LegionIntent(LegionAction.Leave, legionId: _state.Current.Id));
        }

        private void OnLeaveCancelClicked()
        {
            if (_disposed || _shell.IsPending)
            {
                return;
            }

            _confirmingLeave = false;
            UpdateLeaveSection();
        }

        private void OnLoadMoreClicked()
        {
            if (_disposed || _shell.IsPending || _state == null || _state.Current != null || !_state.CanLoadMoreDirectory)
            {
                return;
            }

            LoadMoreRequested?.Invoke();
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

        private void ClearApplicationBindings()
        {
            VisualElement container = _applicationsScrollView.contentContainer;
            for (int i = 0; i < container.childCount; i++)
            {
                Button approveButton = container[i].Q<Button>("legionApproveButton");
                if (approveButton != null)
                {
                    approveButton.userData = null;
                }
            }
        }

        private static VisualElement AddRow(VisualElement container, VisualElement row)
        {
            container.Add(row);
            return row;
        }

        private static void SetVisible(VisualElement element, bool visible)
        {
            if (element != null)
            {
                element.style.display = visible ? DisplayStyle.Flex : DisplayStyle.None;
            }
        }

        private static string JoinNonEmpty(params string[] parts)
        {
            string result = string.Empty;
            for (int i = 0; i < parts.Length; i++)
            {
                string part = parts[i];
                if (string.IsNullOrWhiteSpace(part))
                {
                    continue;
                }

                result = string.IsNullOrEmpty(result) ? part.Trim() : $"{result} · {part.Trim()}";
            }

            return result;
        }
    }
}
