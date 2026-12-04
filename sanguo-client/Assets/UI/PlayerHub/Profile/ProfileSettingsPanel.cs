using System;
using System.Collections.Generic;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Profile
{
    public sealed class ProfileSettingsPanel : IDisposable
    {
        private const string StyleSheetResourcePath = "SanguoProfileSettings";
        private const float VolumeTolerance = 0.0001f;
        private const string DefaultSupportStatusText = "未配置客服入口";

        private static readonly (DesktopWindowMode Mode, string Label)[] WindowModeOptions =
        {
            (DesktopWindowMode.Windowed1280x720, "1280×720"),
            (DesktopWindowMode.Windowed1600x900, "1600×900"),
            (DesktopWindowMode.Windowed1920x1080, "1920×1080"),
            (DesktopWindowMode.FullScreen, "全屏")
        };

        private readonly PlayerHubShell _shell;
        private readonly VisualElement _root;
        private readonly Button _profileTabButton;
        private readonly Button _settingsTabButton;

        // 左侧常驻栏：人物头像、战斗力（复用顶部横栏）、更换头像
        private readonly VisualElement _avatarFrame;
        private readonly Label _avatarLabel;
        private readonly Label _combatPowerLabel;
        private readonly Button _changeAvatarButton;
        private readonly VisualElement _avatarDrawer;
        private readonly ProfileAvatarPicker _avatarPicker;

        // 右侧页签 1：主公档案
        private readonly ScrollView _profilePage;
        private readonly VisualElement _profileEmpty;
        private readonly Label _currentNicknameLabel;
        private readonly Label _levelLabel;
        private readonly Label _experienceLabel;
        private readonly Label _vipLevelLabel;
        private readonly Label _legionNameLabel;
        private readonly VisualElement _appearanceSummaryRow;
        private readonly Label _appearanceSummaryLabel;
        private readonly Button _toggleRenameButton;
        private readonly Button _appearanceButton;
        private readonly VisualElement _renameDrawer;
        private readonly Label _renameCardLabel;
        private readonly TextField _renameInput;
        private readonly Label _renameLengthHint;
        private readonly Label _renameStatusLabel;
        private readonly Button _renameButton;
        private readonly VisualElement _cdkDrawer;
        private readonly TextField _cdkInput;
        private readonly Label _cdkStatusLabel;
        private readonly Button _cdkSubmitButton;
        private readonly Button _cdkToggleButton;
        private readonly Button _logoutButton;

        // 右侧页签 2：系统设置
        private readonly ScrollView _settingsPage;
        private readonly VisualElement _settingsEmpty;
        private readonly Button _effectsToggleButton;
        private readonly Button _musicToggleButton;
        private readonly VisualElement _windowSizeSection;
        private readonly Button[] _windowModeButtons;
        private readonly Action[] _windowModeHandlers;
        private readonly Slider _masterVolumeSlider;
        private readonly Label _masterVolumePercent;
        private readonly Slider _musicVolumeSlider;
        private readonly Label _musicVolumePercent;
        private readonly Slider _effectsVolumeSlider;
        private readonly Label _effectsVolumePercent;
        private readonly Label _audioGroupStatusLabel;
        private readonly Button[] _graphicsButtons;
        private readonly Action[] _graphicsHandlers;
        private readonly VisualElement _playbackRow;
        private readonly Button[] _playbackButtons;
        private readonly Action[] _playbackHandlers;
        private readonly Label _playbackLockHint;
        private readonly Label _settingsStatusLabel;
        private readonly Button _defaultsButton;
        private readonly Button _saveButton;
        private readonly Button _supportButton;
        private readonly Label _supportStatusLabel;

        private ProfileSettingsViewState _state;
        private ProfileSettingsTab _activeTab = ProfileSettingsTab.Profile;
        private bool _avatarPickerOpen;
        private bool _renameDrawerOpen;
        private bool _cdkDrawerOpen;
        private bool _hasAuthoritativeProfile;
        private string _lastAuthoritativeNickname = string.Empty;
        private string _renameDraft = string.Empty;
        private string _cdkDraft = string.Empty;
        private bool _hasAuthoritativeSettings;
        private LocalSettingsValues _lastAuthoritativeSettings;
        private LocalSettingsValues _settingsDraft;
        private bool _isReady;
        private bool _disposed;

        public event Action<string> RenameRequested;
        public event Action<string> AvatarRequested;
        public event Action AppearanceRequested;
        public event Action<string> CdkRedeemRequested;
        public event Action LogoutRequested;
        public event Action<bool> MusicToggleRequested;
        public event Action<bool> EffectsToggleRequested;
        public event Action<DesktopWindowMode> WindowModeRequested;
        public event Action<LocalSettingsValues> SaveSettingsRequested;
        public event Action SupportRequested;
        public event Action CloseRequested;
        public event Action RetryRequested;

        private ProfileSettingsPanel(PlayerHubShell shell)
        {
            _shell = shell;
            _shell.CloseRequested += OnShellCloseRequested;
            _shell.RetryRequested += OnShellRetryRequested;

            _root = new VisualElement();
            _root.AddToClassList("profile-panel");
            var styleSheet = Resources.Load<StyleSheet>(StyleSheetResourcePath);
            if (styleSheet != null)
            {
                _root.styleSheets.Add(styleSheet);
            }

            // ================= 左侧常驻栏：头像 + 战斗力 + 更换头像 =================
            var sidebar = new VisualElement { name = "profileHeroSidebar" };
            sidebar.AddToClassList("profile-hero-sidebar");

            _avatarFrame = new VisualElement { name = "profileAvatarStage" };
            _avatarFrame.AddToClassList("profile-avatar-stage");
            _avatarLabel = new Label { name = "profileAvatarLabel" };
            _avatarFrame.Add(_avatarLabel);
            sidebar.Add(_avatarFrame);

            var powerBanner = new VisualElement { name = "profilePowerBanner" };
            powerBanner.AddToClassList("profile-power-banner");
            powerBanner.Add(CreateLabel("战斗力:", "profile-power-title"));
            _combatPowerLabel = CreateLabel("--", "profile-power-value");
            _combatPowerLabel.name = "profileCombatPower";
            powerBanner.Add(_combatPowerLabel);
            sidebar.Add(powerBanner);

            _changeAvatarButton = CreateButton("更换头像", "profile-change-avatar-btn");
            _changeAvatarButton.name = "profileChangeAvatarButton";
            _changeAvatarButton.clicked += OnChangeAvatarToggleClicked;
            sidebar.Add(_changeAvatarButton);

            _avatarDrawer = new VisualElement { name = "profileAvatarDrawer" };
            _avatarDrawer.AddToClassList("profile-avatar-drawer");
            _avatarDrawer.style.display = DisplayStyle.None;
            _avatarPicker = new ProfileAvatarPicker();
            _avatarPicker.Requested += OnAvatarRequested;
            _avatarDrawer.Add(_avatarPicker);
            sidebar.Add(_avatarDrawer);

            _root.Add(sidebar);

            // ================= 右侧主区：两枚标签（主公档案 / 系统设置，无世界加成） =================
            var mainPane = new VisualElement { name = "profileMainPane" };
            mainPane.AddToClassList("profile-main-pane");

            var tabsBar = new VisualElement();
            tabsBar.AddToClassList("player-hub-tabs");
            _profileTabButton = CreateButton("主公档案", "player-hub-tab");
            _profileTabButton.name = "profileTabProfile";
            _settingsTabButton = CreateButton("系统设置", "player-hub-tab");
            _settingsTabButton.name = "profileTabSettings";
            _profileTabButton.clicked += OnProfileTabClicked;
            _settingsTabButton.clicked += OnSettingsTabClicked;
            tabsBar.Add(_profileTabButton);
            tabsBar.Add(_settingsTabButton);
            mainPane.Add(tabsBar);

            // ---------------- 页签 1：主公档案 ----------------
            _profilePage = new ScrollView(ScrollViewMode.Vertical) { name = "profileInfoPage" };
            _profilePage.AddToClassList("profile-page-scroll");

            var infoCard = new VisualElement();
            infoCard.AddToClassList("profile-card");

            var infoTop = new VisualElement();
            infoTop.AddToClassList("profile-info-top");

            var infoRows = new VisualElement();
            infoRows.AddToClassList("profile-info-rows");
            infoRows.Add(CreateInfoRow("主公名称:", "profileCurrentNickname", false, out _currentNicknameLabel));
            infoRows.Add(CreateInfoRow("主公等级:", "profileLevel", true, out _levelLabel));
            infoRows.Add(CreateInfoRow("主公经验:", "profileExperience", false, out _experienceLabel));
            infoRows.Add(CreateInfoRow("贵族等级:", "profileVipLevel", true, out _vipLevelLabel));
            infoRows.Add(CreateInfoRow("所属军团:", "profileLegionName", false, out _legionNameLabel));
            _appearanceSummaryRow = CreateInfoRow("当前装扮:", "profileAppearanceSummary", false, out _appearanceSummaryLabel);
            _appearanceSummaryRow.style.display = DisplayStyle.None;
            infoRows.Add(_appearanceSummaryRow);
            infoTop.Add(infoRows);

            var sideActions = new VisualElement();
            sideActions.AddToClassList("profile-info-side-actions");
            _toggleRenameButton = CreateButton("修改名称", "profile-side-btn");
            _toggleRenameButton.name = "profileToggleRenameButton";
            _toggleRenameButton.clicked += OnToggleRenameDrawerClicked;
            sideActions.Add(_toggleRenameButton);

            _appearanceButton = CreateButton("外观装扮", "profile-side-btn", "profile-side-btn--accent");
            _appearanceButton.name = "profileAppearanceButton";
            _appearanceButton.clicked += OnAppearanceClicked;
            sideActions.Add(_appearanceButton);
            infoTop.Add(sideActions);
            infoCard.Add(infoTop);

            // 改名展开区
            _renameDrawer = new VisualElement { name = "profileRenameDrawer" };
            _renameDrawer.AddToClassList("profile-inline-drawer");
            _renameDrawer.style.display = DisplayStyle.None;
            _renameDrawer.Add(CreateLabel("修改主公名称", "player-hub-heading"));
            _renameCardLabel = CreateLabel(string.Empty, "player-hub-caption");
            _renameDrawer.Add(_renameCardLabel);

            var renameField = new VisualElement();
            renameField.AddToClassList("profile-field");
            renameField.Add(CreateLabel("新昵称", "player-hub-caption"));
            _renameInput = new TextField { name = "profileRenameInput" };
            _renameInput.RegisterValueChangedCallback(OnRenameInputChanged);
            _renameLengthHint = CreateLabel(string.Empty, "player-hub-caption");
            renameField.Add(_renameInput);
            renameField.Add(_renameLengthHint);
            _renameDrawer.Add(renameField);

            _renameStatusLabel = CreateLabel(string.Empty, "player-hub-caption");
            _renameDrawer.Add(_renameStatusLabel);

            var renameActions = new VisualElement();
            renameActions.AddToClassList("player-hub-actions");
            _renameButton = CreateButton("确认改名", "player-hub-button", "player-hub-button--primary");
            _renameButton.name = "profileRenameButton";
            _renameButton.clicked += OnRenameClicked;
            renameActions.Add(_renameButton);
            _renameDrawer.Add(renameActions);
            infoCard.Add(_renameDrawer);

            // CDK 兑换展开区
            _cdkDrawer = new VisualElement { name = "profileCdkDrawer" };
            _cdkDrawer.AddToClassList("profile-inline-drawer");
            _cdkDrawer.style.display = DisplayStyle.None;
            _cdkDrawer.Add(CreateLabel("CDK 礼包兑换", "player-hub-heading"));

            var cdkField = new VisualElement();
            cdkField.AddToClassList("profile-field");
            cdkField.Add(CreateLabel("请输入礼包兑换码（CDK）", "player-hub-caption"));
            _cdkInput = new TextField { name = "profileCdkInput" };
            _cdkInput.RegisterValueChangedCallback(OnCdkInputChanged);
            cdkField.Add(_cdkInput);
            _cdkDrawer.Add(cdkField);

            _cdkStatusLabel = CreateLabel("输入有效兑换码后点击确认兑换", "player-hub-caption");
            _cdkStatusLabel.name = "profileCdkStatus";
            _cdkDrawer.Add(_cdkStatusLabel);

            var cdkActions = new VisualElement();
            cdkActions.AddToClassList("player-hub-actions");
            _cdkSubmitButton = CreateButton("确认兑换", "player-hub-button", "player-hub-button--primary");
            _cdkSubmitButton.name = "profileCdkSubmitButton";
            _cdkSubmitButton.clicked += OnCdkSubmitClicked;
            cdkActions.Add(_cdkSubmitButton);
            _cdkDrawer.Add(cdkActions);
            infoCard.Add(_cdkDrawer);

            // 底部核心操作栏：CDK兑换 + 退出登录
            var bottomBar = new VisualElement { name = "profileBottomBar" };
            bottomBar.AddToClassList("profile-bottom-bar");
            _cdkToggleButton = CreateButton("CDK兑换", "profile-pill-btn");
            _cdkToggleButton.name = "profileCdkButton";
            _cdkToggleButton.clicked += OnToggleCdkDrawerClicked;
            _logoutButton = CreateButton("退出登录", "profile-pill-btn", "profile-pill-btn--logout");
            _logoutButton.name = "profileLogoutButton";
            _logoutButton.clicked += OnLogoutClicked;
            bottomBar.Add(_cdkToggleButton);
            bottomBar.Add(_logoutButton);
            infoCard.Add(bottomBar);

            _profilePage.Add(infoCard);
            _profileEmpty = CreateLabel("暂无主公档案数据", "player-hub-empty");
            mainPane.Add(_profilePage);
            mainPane.Add(_profileEmpty);

            // ---------------- 页签 2：系统设置 ----------------
            _settingsPage = new ScrollView(ScrollViewMode.Vertical) { name = "profileSettingsPage" };
            _settingsPage.AddToClassList("profile-page-scroll");

            var settingsCard = new VisualElement();
            settingsCard.AddToClassList("profile-card");

            // 背景音效 & 背景音乐一键开关
            var audioToggles = new VisualElement { name = "profileAudioToggles" };
            audioToggles.AddToClassList("profile-audio-toggles");

            var effectsToggleItem = new VisualElement();
            effectsToggleItem.AddToClassList("profile-toggle-item");
            effectsToggleItem.Add(CreateLabel("背景音效:", "profile-toggle-label"));
            _effectsToggleButton = CreateButton("已开启", "profile-round-toggle", "profile-round-toggle--on");
            _effectsToggleButton.name = "profileEffectsToggle";
            _effectsToggleButton.clicked += OnEffectsToggleClicked;
            effectsToggleItem.Add(_effectsToggleButton);
            audioToggles.Add(effectsToggleItem);

            var musicToggleItem = new VisualElement();
            musicToggleItem.AddToClassList("profile-toggle-item");
            musicToggleItem.Add(CreateLabel("背景音乐:", "profile-toggle-label"));
            _musicToggleButton = CreateButton("已开启", "profile-round-toggle", "profile-round-toggle--on");
            _musicToggleButton.name = "profileMusicToggle";
            _musicToggleButton.clicked += OnMusicToggleClicked;
            musicToggleItem.Add(_musicToggleButton);
            audioToggles.Add(musicToggleItem);
            settingsCard.Add(audioToggles);

            // 电脑端专属窗口大小配置（APK / 移动端隐藏）
            _windowSizeSection = new VisualElement { name = "profileWindowSizeSection" };
            _windowSizeSection.AddToClassList("profile-window-section");
            _windowSizeSection.style.display = DisplayStyle.None;
            _windowSizeSection.Add(CreateLabel("窗口大小（仅电脑端）", "player-hub-heading"));
            var windowRow = new VisualElement();
            windowRow.AddToClassList("profile-option-row");
            _windowModeButtons = new Button[WindowModeOptions.Length];
            _windowModeHandlers = new Action[WindowModeOptions.Length];
            for (int i = 0; i < WindowModeOptions.Length; i++)
            {
                var option = WindowModeOptions[i];
                var button = CreateButton(option.Label, "player-hub-button");
                button.name = "profileWindowMode_" + option.Mode;
                Action handler = () => OnWindowModeClicked(option.Mode);
                button.clicked += handler;
                _windowModeButtons[i] = button;
                _windowModeHandlers[i] = handler;
                windowRow.Add(button);
            }
            _windowSizeSection.Add(windowRow);
            settingsCard.Add(_windowSizeSection);

            // 精细音频与画面战斗设置
            var advancedSection = new VisualElement();
            advancedSection.AddToClassList("profile-advanced-section");
            advancedSection.Add(CreateLabel("高级音频与画面设置", "player-hub-heading"));
            advancedSection.Add(CreateVolumeField("主音量", "profileMasterVolume", OnMasterVolumeChanged, out _masterVolumeSlider, out _masterVolumePercent));
            advancedSection.Add(CreateVolumeField("背景音乐音量", "profileMusicVolume", OnMusicVolumeChanged, out _musicVolumeSlider, out _musicVolumePercent));
            advancedSection.Add(CreateVolumeField("战斗音效音量", "profileEffectsVolume", OnEffectsVolumeChanged, out _effectsVolumeSlider, out _effectsVolumePercent));
            _audioGroupStatusLabel = CreateLabel(string.Empty, "player-hub-caption");
            _audioGroupStatusLabel.name = "profileAudioGroupStatus";
            _audioGroupStatusLabel.style.display = DisplayStyle.None;
            advancedSection.Add(_audioGroupStatusLabel);

            var graphicsField = new VisualElement();
            graphicsField.AddToClassList("profile-field");
            graphicsField.Add(CreateLabel("画质预设", "player-hub-caption"));
            var graphicsRow = new VisualElement();
            graphicsRow.AddToClassList("profile-option-row");
            _graphicsButtons = new Button[3];
            _graphicsHandlers = new Action[3];
            string[] graphicsLabels = { "低", "中", "高" };
            for (int i = 0; i < 3; i++)
            {
                var preset = (GraphicsPreset)i;
                var button = CreateButton(graphicsLabels[i], "player-hub-button");
                Action handler = () => SelectGraphicsDraft(preset);
                button.clicked += handler;
                _graphicsButtons[i] = button;
                _graphicsHandlers[i] = handler;
                graphicsRow.Add(button);
            }
            graphicsField.Add(graphicsRow);
            advancedSection.Add(graphicsField);

            var playbackField = new VisualElement();
            playbackField.AddToClassList("profile-field");
            playbackField.Add(CreateLabel("战斗倍速", "player-hub-caption"));
            _playbackRow = new VisualElement();
            _playbackRow.AddToClassList("profile-option-row");
            _playbackButtons = new Button[3];
            _playbackHandlers = new Action[3];
            for (int i = 0; i < 3; i++)
            {
                int multiplier = i + 1;
                var button = CreateButton(multiplier + "x", "player-hub-button");
                Action handler = () => SelectPlaybackDraft(multiplier);
                button.clicked += handler;
                _playbackButtons[i] = button;
                _playbackHandlers[i] = handler;
            }
            _playbackLockHint = CreateLabel(string.Empty, "player-hub-caption");
            playbackField.Add(_playbackRow);
            playbackField.Add(_playbackLockHint);
            advancedSection.Add(playbackField);

            _settingsStatusLabel = CreateLabel(string.Empty, "player-hub-caption");
            advancedSection.Add(_settingsStatusLabel);

            var settingsActions = new VisualElement();
            settingsActions.AddToClassList("player-hub-actions");
            _defaultsButton = CreateButton("恢复预设", "player-hub-button");
            _defaultsButton.name = "profileDefaultsButton";
            _defaultsButton.clicked += OnRestoreDefaultsClicked;
            _saveButton = CreateButton("保存", "player-hub-button", "player-hub-button--primary");
            _saveButton.name = "profileSaveButton";
            _saveButton.clicked += OnSaveSettingsClicked;
            settingsActions.Add(_defaultsButton);
            settingsActions.Add(_saveButton);
            advancedSection.Add(settingsActions);

            var supportRow = new VisualElement();
            supportRow.AddToClassList("player-hub-actions");
            _supportButton = CreateButton("客服", "player-hub-button");
            _supportButton.name = "profileSupportButton";
            _supportButton.clicked += OnSupportClicked;
            _supportStatusLabel = CreateLabel(DefaultSupportStatusText, "player-hub-caption");
            _supportStatusLabel.name = "profileSupportStatus";
            supportRow.Add(_supportButton);
            supportRow.Add(_supportStatusLabel);
            advancedSection.Add(supportRow);

            settingsCard.Add(advancedSection);
            _settingsPage.Add(settingsCard);

            _settingsEmpty = CreateLabel("暂无本地设置数据", "player-hub-empty");
            mainPane.Add(_settingsPage);
            mainPane.Add(_settingsEmpty);

            _root.Add(mainPane);
            _shell.Body.Add(_root);
            SelectTab(ProfileSettingsTab.Profile);
            RefreshAll();
        }

        public static ProfileSettingsPanel TryMount(VisualElement host)
        {
            if (host == null)
            {
                return null;
            }

            var shell = PlayerHubShell.TryMount(host, "档案与设置");
            return shell != null ? new ProfileSettingsPanel(shell) : null;
        }

        public void Show(ProfileSettingsViewState state)
        {
            if (_disposed)
            {
                return;
            }

            _state = state;
            _isReady = true;
            SyncProfileDraft(state != null ? state.Profile : null);
            SyncSettingsDraft(state != null ? state.Settings : null);
            _shell.Show();
            RefreshAll();
        }

        public void SelectTab(ProfileSettingsTab tab)
        {
            if (_disposed)
            {
                return;
            }

            _activeTab = tab;
            _profileTabButton.EnableInClassList("player-hub-tab--active", tab == ProfileSettingsTab.Profile);
            _settingsTabButton.EnableInClassList("player-hub-tab--active", tab == ProfileSettingsTab.Settings);
            UpdateTabVisibility();
        }

        public void SetCdkStatus(string message)
        {
            if (_disposed) return;
            _cdkStatusLabel.text = string.IsNullOrWhiteSpace(message) ? "输入有效兑换码后点击确认兑换" : message;
        }

        public void ShowLoading(string message)
        {
            if (!_disposed)
            {
                _isReady = false;
                _shell.ShowLoading(message);
                RefreshAppearanceControls();
                RefreshSupportControls();
            }
        }

        public void ShowError(string message)
        {
            if (!_disposed)
            {
                _isReady = false;
                _shell.ShowError(message);
                RefreshAppearanceControls();
                RefreshSupportControls();
            }
        }

        public void SetPending(bool pending, string message = null)
        {
            if (_disposed)
            {
                return;
            }

            _shell.SetPending(pending, message);
            RefreshRenameControls();
            RefreshCdkControls();
            RefreshSettingsControls();
        }

        public void Hide()
        {
            if (!_disposed)
            {
                _isReady = false;
                _shell.Hide();
                RefreshAppearanceControls();
                RefreshSupportControls();
            }
        }

        public void Dispose()
        {
            if (_disposed)
            {
                return;
            }

            _disposed = true;
            _isReady = false;
            _shell.CloseRequested -= OnShellCloseRequested;
            _shell.RetryRequested -= OnShellRetryRequested;
            _profileTabButton.clicked -= OnProfileTabClicked;
            _settingsTabButton.clicked -= OnSettingsTabClicked;
            _changeAvatarButton.clicked -= OnChangeAvatarToggleClicked;
            _avatarPicker.Requested -= OnAvatarRequested;
            _toggleRenameButton.clicked -= OnToggleRenameDrawerClicked;
            _appearanceButton.clicked -= OnAppearanceClicked;
            _renameInput.UnregisterValueChangedCallback(OnRenameInputChanged);
            _renameButton.clicked -= OnRenameClicked;
            _cdkInput.UnregisterValueChangedCallback(OnCdkInputChanged);
            _cdkSubmitButton.clicked -= OnCdkSubmitClicked;
            _cdkToggleButton.clicked -= OnToggleCdkDrawerClicked;
            _logoutButton.clicked -= OnLogoutClicked;
            _effectsToggleButton.clicked -= OnEffectsToggleClicked;
            _musicToggleButton.clicked -= OnMusicToggleClicked;
            _masterVolumeSlider.UnregisterValueChangedCallback(OnMasterVolumeChanged);
            _musicVolumeSlider.UnregisterValueChangedCallback(OnMusicVolumeChanged);
            _effectsVolumeSlider.UnregisterValueChangedCallback(OnEffectsVolumeChanged);
            _defaultsButton.clicked -= OnRestoreDefaultsClicked;
            _saveButton.clicked -= OnSaveSettingsClicked;
            _supportButton.clicked -= OnSupportClicked;

            for (int i = 0; i < _windowModeButtons.Length; i++)
            {
                _windowModeButtons[i].clicked -= _windowModeHandlers[i];
            }

            for (int i = 0; i < 3; i++)
            {
                _graphicsButtons[i].clicked -= _graphicsHandlers[i];
                _playbackButtons[i].clicked -= _playbackHandlers[i];
            }

            _avatarPicker.Dispose();
            _root.RemoveFromHierarchy();
            _shell.Dispose();
            RenameRequested = null;
            AvatarRequested = null;
            AppearanceRequested = null;
            CdkRedeemRequested = null;
            LogoutRequested = null;
            MusicToggleRequested = null;
            EffectsToggleRequested = null;
            WindowModeRequested = null;
            SaveSettingsRequested = null;
            SupportRequested = null;
            CloseRequested = null;
            RetryRequested = null;
        }

        private void SyncProfileDraft(ProfileViewState profile)
        {
            if (profile == null)
            {
                return;
            }

            string incomingNickname = profile.Nickname ?? string.Empty;
            if (!_hasAuthoritativeProfile)
            {
                _hasAuthoritativeProfile = true;
                _lastAuthoritativeNickname = incomingNickname;
                _renameDraft = string.Empty;
                _renameInput.SetValueWithoutNotify(_renameDraft);
                return;
            }

            if (!string.Equals(incomingNickname, _lastAuthoritativeNickname, StringComparison.Ordinal))
            {
                _lastAuthoritativeNickname = incomingNickname;
                _renameDraft = string.Empty;
                _renameInput.SetValueWithoutNotify(_renameDraft);
            }
        }

        private void SyncSettingsDraft(LocalSettingsViewState settings)
        {
            if (settings == null)
            {
                return;
            }

            if (!_hasAuthoritativeSettings || !AreSettingsEqual(settings.Current, _lastAuthoritativeSettings))
            {
                _hasAuthoritativeSettings = true;
                _lastAuthoritativeSettings = settings.Current;
                _settingsDraft = settings.Current;
            }
        }

        private void RefreshAll()
        {
            UpdateTabVisibility();
            RefreshProfileView();
            RefreshSettingsView();
        }

        private void UpdateTabVisibility()
        {
            bool isProfile = _activeTab == ProfileSettingsTab.Profile;
            bool hasProfile = _state != null && _state.Profile != null;
            bool hasSettings = _state != null && _state.Settings != null;

            _profilePage.style.display = isProfile && hasProfile ? DisplayStyle.Flex : DisplayStyle.None;
            _profileEmpty.style.display = isProfile && !hasProfile ? DisplayStyle.Flex : DisplayStyle.None;
            _settingsPage.style.display = !isProfile && hasSettings ? DisplayStyle.Flex : DisplayStyle.None;
            _settingsEmpty.style.display = !isProfile && !hasSettings ? DisplayStyle.Flex : DisplayStyle.None;
        }

        private void RefreshProfileView()
        {
            var profile = _state != null ? _state.Profile : null;
            _avatarPicker.Show(profile != null ? profile.AvatarOptions : null);
            bool hasAvatarChoices = profile?.AvatarOptions != null && profile.AvatarOptions.Count > 0;
            _changeAvatarButton.SetEnabled(!_disposed && _isReady && !_shell.IsPending && hasAvatarChoices);
            if (!hasAvatarChoices) _avatarPickerOpen = false;
            _avatarDrawer.style.display = _avatarPickerOpen && hasAvatarChoices ? DisplayStyle.Flex : DisplayStyle.None;
            _changeAvatarButton.text = _avatarPickerOpen && hasAvatarChoices ? "收起头像列表" : "更换头像";

            if (profile == null)
            {
                _combatPowerLabel.text = "--";
                _appearanceSummaryLabel.text = string.Empty;
                _appearanceSummaryRow.style.display = DisplayStyle.None;
                RefreshAppearanceControls();
                RefreshRenameControls();
                RefreshCdkControls();
                return;
            }

            if (profile.AvatarTexture != null)
            {
                _avatarFrame.style.backgroundImage = new StyleBackground(profile.AvatarTexture);
                _avatarLabel.text = string.Empty;
                _avatarLabel.style.display = DisplayStyle.None;
            }
            else
            {
                _avatarFrame.style.backgroundImage = StyleKeyword.None;
                _avatarLabel.text = profile.AvatarLabel ?? string.Empty;
                _avatarLabel.style.display = DisplayStyle.Flex;
            }

            _combatPowerLabel.text = string.IsNullOrWhiteSpace(profile.CombatPowerText) ? "--" : profile.CombatPowerText;
            _currentNicknameLabel.text = profile.Nickname ?? string.Empty;
            _levelLabel.text = "Lv." + profile.RoleLevel;
            _experienceLabel.text = FormatExperience(profile.AccountExperience, profile.NextLevelAt);
            _vipLevelLabel.text = "贵族 " + Math.Max(0, profile.VipLevel);
            _legionNameLabel.text = string.IsNullOrWhiteSpace(profile.LegionName) ? "暂未加入军团" : profile.LegionName;

            string appearanceSummary = FormatAppearanceSummary(profile.AvatarFrameName, profile.DisplayTitle);
            _appearanceSummaryLabel.text = appearanceSummary;
            _appearanceSummaryRow.style.display = string.IsNullOrEmpty(appearanceSummary) ? DisplayStyle.None : DisplayStyle.Flex;

            _renameCardLabel.text = "改名卡：" + profile.RenameCardCount + "（消耗 " + profile.RenameCardCost + "）";
            _renameLengthHint.text = FormatNicknameLengthHint(profile.MinimumNicknameLength, profile.MaximumNicknameLength);
            _renameInput.SetValueWithoutNotify(_renameDraft);

            _renameDrawer.style.display = _renameDrawerOpen ? DisplayStyle.Flex : DisplayStyle.None;
            _cdkDrawer.style.display = _cdkDrawerOpen ? DisplayStyle.Flex : DisplayStyle.None;

            _cdkToggleButton.style.display = profile.CanRedeemCdk ? DisplayStyle.Flex : DisplayStyle.None;
            _logoutButton.style.display = profile.CanLogout ? DisplayStyle.Flex : DisplayStyle.None;

            RefreshAppearanceControls();
            RefreshRenameControls();
            RefreshCdkControls();
        }

        private void RefreshAppearanceControls()
        {
            var profile = _state != null ? _state.Profile : null;
            bool canOpenAppearance = profile != null && profile.CanOpenAppearance;
            _appearanceButton.style.display = canOpenAppearance ? DisplayStyle.Flex : DisplayStyle.None;
            _appearanceButton.SetEnabled(!_disposed && _isReady && !_shell.IsPending && canOpenAppearance);
        }

        private void RefreshRenameControls()
        {
            var profile = _state != null ? _state.Profile : null;
            if (profile == null)
            {
                _toggleRenameButton.SetEnabled(false);
                _renameInput.SetEnabled(false);
                _renameButton.SetEnabled(false);
                _renameStatusLabel.text = string.Empty;
                return;
            }

            bool pending = _shell.IsPending;
            string trimmed = (_renameDraft ?? string.Empty).Trim();
            string actual = profile.Nickname ?? string.Empty;
            bool canSubmit = CanSubmitRename(profile, trimmed, pending);

            _toggleRenameButton.SetEnabled(!pending);
            _renameInput.SetEnabled(!pending);
            _renameButton.SetEnabled(canSubmit);

            if (!profile.CanRename)
            {
                _renameStatusLabel.text = string.IsNullOrWhiteSpace(profile.RenameUnavailableReason)
                    ? "当前暂不可改名"
                    : profile.RenameUnavailableReason;
            }
            else if (profile.RenameCardCost > profile.RenameCardCount)
            {
                _renameStatusLabel.text = "改名卡不足，无法修改名号";
            }
            else if (trimmed.Length > 0 && string.Equals(trimmed, actual, StringComparison.Ordinal))
            {
                _renameStatusLabel.text = "新昵称与当前名号一致";
            }
            else
            {
                _renameStatusLabel.text = "提交后由服务器校验并生效";
            }
        }

        private void RefreshCdkControls()
        {
            var profile = _state != null ? _state.Profile : null;
            bool pending = _shell.IsPending;
            bool ready = !_disposed && _isReady && !pending && profile != null;
            _cdkToggleButton.SetEnabled(ready && profile.CanRedeemCdk);
            _logoutButton.SetEnabled(!_disposed && !pending && profile != null && profile.CanLogout);
            _cdkInput.SetEnabled(!pending);
            _cdkSubmitButton.SetEnabled(ready && profile.CanRedeemCdk && !string.IsNullOrWhiteSpace(_cdkDraft));
        }

        private void RefreshSettingsView()
        {
            var settings = _state != null ? _state.Settings : null;
            if (settings == null)
            {
                RefreshSettingsControls();
                return;
            }

            _masterVolumeSlider.SetValueWithoutNotify(ClampVolume(_settingsDraft.MasterVolume));
            _masterVolumePercent.text = FormatPercent(_settingsDraft.MasterVolume);
            _musicVolumeSlider.SetValueWithoutNotify(ClampVolume(_settingsDraft.MusicVolume));
            _musicVolumePercent.text = FormatPercent(_settingsDraft.MusicVolume);
            _effectsVolumeSlider.SetValueWithoutNotify(ClampVolume(_settingsDraft.EffectsVolume));
            _effectsVolumePercent.text = FormatPercent(_settingsDraft.EffectsVolume);

            RefreshSettingsControls();
        }

        private void RefreshSettingsControls()
        {
            RefreshAppearanceControls();
            RefreshSupportControls();

            var settings = _state != null ? _state.Settings : null;
            if (settings == null)
            {
                _effectsToggleButton.SetEnabled(false);
                _musicToggleButton.SetEnabled(false);
                _windowSizeSection.style.display = DisplayStyle.None;
                _defaultsButton.SetEnabled(false);
                _saveButton.SetEnabled(false);
                _audioGroupStatusLabel.text = string.Empty;
                _audioGroupStatusLabel.style.display = DisplayStyle.None;
                return;
            }

            bool pending = _shell.IsPending;
            _effectsToggleButton.SetEnabled(!pending);
            _effectsToggleButton.text = settings.EffectsEnabled ? "音效：开" : "音效：关";
            _effectsToggleButton.EnableInClassList("profile-round-toggle--on", settings.EffectsEnabled);

            _musicToggleButton.SetEnabled(!pending);
            _musicToggleButton.text = settings.MusicEnabled ? "音乐：开" : "音乐：关";
            _musicToggleButton.EnableInClassList("profile-round-toggle--on", settings.MusicEnabled);

            _windowSizeSection.style.display = settings.ShowWindowSizeOptions ? DisplayStyle.Flex : DisplayStyle.None;
            for (int i = 0; i < WindowModeOptions.Length; i++)
            {
                var button = _windowModeButtons[i];
                button.SetEnabled(!pending && settings.ShowWindowSizeOptions);
                button.EnableInClassList("player-hub-button--primary", settings.WindowMode == WindowModeOptions[i].Mode);
            }

            bool musicAvailable = settings.MusicGroupAvailable;
            bool effectsAvailable = settings.EffectsGroupAvailable;
            _masterVolumeSlider.SetEnabled(!pending);
            _musicVolumeSlider.SetEnabled(!pending && musicAvailable);
            _effectsVolumeSlider.SetEnabled(!pending && effectsAvailable);
            _musicVolumeSlider.style.opacity = musicAvailable ? 1f : 0.5f;
            _musicVolumePercent.style.opacity = musicAvailable ? 1f : 0.5f;
            _effectsVolumeSlider.style.opacity = effectsAvailable ? 1f : 0.5f;
            _effectsVolumePercent.style.opacity = effectsAvailable ? 1f : 0.5f;
            _musicVolumeSlider.tooltip = musicAvailable ? string.Empty : "背景音乐分组未配置";
            _effectsVolumeSlider.tooltip = effectsAvailable ? string.Empty : "战斗音效分组未配置";

            string audioGroupStatus = FormatAudioGroupStatus(musicAvailable, effectsAvailable);
            _audioGroupStatusLabel.text = audioGroupStatus;
            _audioGroupStatusLabel.style.display = string.IsNullOrEmpty(audioGroupStatus) ? DisplayStyle.None : DisplayStyle.Flex;

            for (int i = 0; i < 3; i++)
            {
                var preset = (GraphicsPreset)i;
                bool available = IsGraphicsAvailable(settings, preset);
                var button = _graphicsButtons[i];
                button.SetEnabled(!pending && available);
                button.EnableInClassList("player-hub-button--primary", _settingsDraft.Graphics == preset);
                button.tooltip = available ? string.Empty : "当前设备未开放该画质";
            }

            _playbackRow.Clear();
            var lockHints = new List<string>(3);
            var seenMultipliers = new HashSet<int>();
            if (settings.PlaybackSpeeds != null)
            {
                for (int i = 0; i < settings.PlaybackSpeeds.Count; i++)
                {
                    var choice = settings.PlaybackSpeeds[i];
                    if (choice == null || choice.Multiplier < 1 || choice.Multiplier > 3 || !seenMultipliers.Add(choice.Multiplier))
                    {
                        continue;
                    }

                    var button = _playbackButtons[choice.Multiplier - 1];
                    button.SetEnabled(!pending && choice.IsAvailable);
                    button.EnableInClassList("player-hub-button--primary", _settingsDraft.PlaybackSpeed == choice.Multiplier);
                    string lockReason = !choice.IsAvailable ? (choice.LockReason ?? string.Empty).Trim() : string.Empty;
                    button.tooltip = lockReason;
                    if (!choice.IsAvailable)
                    {
                        lockHints.Add(lockReason.Length > 0 ? choice.Multiplier + "x：" + lockReason : choice.Multiplier + "x：暂未解锁");
                    }

                    _playbackRow.Add(button);
                }
            }

            bool hasLockHint = lockHints.Count > 0;
            _playbackLockHint.text = hasLockHint ? string.Join("；", lockHints) : string.Empty;
            _playbackLockHint.style.display = hasLockHint ? DisplayStyle.Flex : DisplayStyle.None;

            bool changed = !AreSettingsEqual(_settingsDraft, settings.Current);
            bool validDraft = IsSettingsDraftValid(settings, _settingsDraft);
            bool canSave = !pending && settings.CanSave && changed && validDraft;

            _defaultsButton.SetEnabled(!pending && !AreSettingsEqual(_settingsDraft, BuildRestoredSettingsDraft(settings)));
            _saveButton.SetEnabled(canSave);

            if (!settings.CanSave)
            {
                _settingsStatusLabel.text = "当前暂不可保存设置";
            }
            else if (!validDraft)
            {
                _settingsStatusLabel.text = "所选画质或倍速暂不可用";
            }
            else if (changed)
            {
                _settingsStatusLabel.text = "设置已更改，点击保存生效";
            }
            else
            {
                _settingsStatusLabel.text = "当前设置已同步";
            }
        }

        private void OnShellCloseRequested() => CloseRequested?.Invoke();

        private void OnShellRetryRequested() => RetryRequested?.Invoke();

        private void OnProfileTabClicked() => SelectTab(ProfileSettingsTab.Profile);

        private void OnSettingsTabClicked() => SelectTab(ProfileSettingsTab.Settings);

        private void OnChangeAvatarToggleClicked()
        {
            if (_disposed || _shell.IsPending) return;
            _avatarPickerOpen = !_avatarPickerOpen;
            RefreshProfileView();
        }

        private void OnToggleRenameDrawerClicked()
        {
            if (_disposed || _shell.IsPending) return;
            _renameDrawerOpen = !_renameDrawerOpen;
            if (_renameDrawerOpen) _cdkDrawerOpen = false;
            RefreshProfileView();
        }

        private void OnToggleCdkDrawerClicked()
        {
            if (_disposed || _shell.IsPending) return;
            _cdkDrawerOpen = !_cdkDrawerOpen;
            if (_cdkDrawerOpen) _renameDrawerOpen = false;
            RefreshProfileView();
        }

        private void OnAvatarRequested(string avatarId)
        {
            if (_disposed || _shell.IsPending || string.IsNullOrWhiteSpace(avatarId))
            {
                return;
            }

            AvatarRequested?.Invoke(avatarId);
        }

        private void OnRenameInputChanged(ChangeEvent<string> evt)
        {
            _renameDraft = evt.newValue ?? string.Empty;
            RefreshRenameControls();
        }

        private void OnRenameClicked()
        {
            var profile = _state != null ? _state.Profile : null;
            string trimmed = (_renameDraft ?? string.Empty).Trim();
            if (profile == null || !CanSubmitRename(profile, trimmed, _shell.IsPending))
            {
                return;
            }

            RenameRequested?.Invoke(trimmed);
        }

        private void OnCdkInputChanged(ChangeEvent<string> evt)
        {
            _cdkDraft = evt.newValue ?? string.Empty;
            RefreshCdkControls();
        }

        private void OnCdkSubmitClicked()
        {
            string code = (_cdkDraft ?? string.Empty).Trim();
            if (_disposed || !_isReady || _shell.IsPending || string.IsNullOrEmpty(code))
            {
                return;
            }

            CdkRedeemRequested?.Invoke(code);
        }

        private void OnLogoutClicked()
        {
            var profile = _state != null ? _state.Profile : null;
            if (_disposed || _shell.IsPending || profile == null || !profile.CanLogout)
            {
                return;
            }

            LogoutRequested?.Invoke();
        }

        private void OnEffectsToggleClicked()
        {
            var settings = _state != null ? _state.Settings : null;
            if (_disposed || _shell.IsPending || settings == null) return;
            EffectsToggleRequested?.Invoke(!settings.EffectsEnabled);
        }

        private void OnMusicToggleClicked()
        {
            var settings = _state != null ? _state.Settings : null;
            if (_disposed || _shell.IsPending || settings == null) return;
            MusicToggleRequested?.Invoke(!settings.MusicEnabled);
        }

        private void OnWindowModeClicked(DesktopWindowMode mode)
        {
            var settings = _state != null ? _state.Settings : null;
            if (_disposed || _shell.IsPending || settings == null || !settings.ShowWindowSizeOptions) return;
            WindowModeRequested?.Invoke(mode);
        }

        private void OnMasterVolumeChanged(ChangeEvent<float> evt)
        {
            _settingsDraft = new LocalSettingsValues(evt.newValue, _settingsDraft.MusicVolume, _settingsDraft.EffectsVolume, _settingsDraft.Graphics, _settingsDraft.PlaybackSpeed);
            _masterVolumePercent.text = FormatPercent(evt.newValue);
            RefreshSettingsControls();
        }

        private void RefreshSupportControls()
        {
            bool canOpenSupport = _state != null && _state.CanOpenSupport;
            string statusText = _state != null && !string.IsNullOrWhiteSpace(_state.SupportStatusText)
                ? _state.SupportStatusText
                : (canOpenSupport ? string.Empty : DefaultSupportStatusText);
            _supportStatusLabel.text = statusText;
            _supportStatusLabel.style.display = string.IsNullOrEmpty(statusText) ? DisplayStyle.None : DisplayStyle.Flex;
            _supportButton.SetEnabled(!_disposed && _isReady && !_shell.IsPending && canOpenSupport);
        }

        private void OnAppearanceClicked()
        {
            var profile = _state != null ? _state.Profile : null;
            if (_disposed || !_isReady || _shell.IsPending || profile == null || !profile.CanOpenAppearance)
            {
                return;
            }

            AppearanceRequested?.Invoke();
        }

        private void OnSupportClicked()
        {
            if (_disposed || !_isReady || _shell.IsPending || _state == null || !_state.CanOpenSupport)
            {
                return;
            }

            SupportRequested?.Invoke();
        }

        private void OnMusicVolumeChanged(ChangeEvent<float> evt)
        {
            var settings = _state != null ? _state.Settings : null;
            if (_disposed || !_isReady || _shell.IsPending || settings == null || !settings.MusicGroupAvailable)
            {
                _musicVolumeSlider.SetValueWithoutNotify(ClampVolume(_settingsDraft.MusicVolume));
                _musicVolumePercent.text = FormatPercent(_settingsDraft.MusicVolume);
                return;
            }

            _settingsDraft = new LocalSettingsValues(_settingsDraft.MasterVolume, evt.newValue, _settingsDraft.EffectsVolume, _settingsDraft.Graphics, _settingsDraft.PlaybackSpeed);
            _musicVolumePercent.text = FormatPercent(evt.newValue);
            RefreshSettingsControls();
        }

        private void OnEffectsVolumeChanged(ChangeEvent<float> evt)
        {
            var settings = _state != null ? _state.Settings : null;
            if (_disposed || !_isReady || _shell.IsPending || settings == null || !settings.EffectsGroupAvailable)
            {
                _effectsVolumeSlider.SetValueWithoutNotify(ClampVolume(_settingsDraft.EffectsVolume));
                _effectsVolumePercent.text = FormatPercent(_settingsDraft.EffectsVolume);
                return;
            }

            _settingsDraft = new LocalSettingsValues(_settingsDraft.MasterVolume, _settingsDraft.MusicVolume, evt.newValue, _settingsDraft.Graphics, _settingsDraft.PlaybackSpeed);
            _effectsVolumePercent.text = FormatPercent(evt.newValue);
            RefreshSettingsControls();
        }

        private void SelectGraphicsDraft(GraphicsPreset preset)
        {
            var settings = _state != null ? _state.Settings : null;
            if (settings == null || _shell.IsPending || !IsGraphicsAvailable(settings, preset))
            {
                return;
            }

            _settingsDraft = new LocalSettingsValues(_settingsDraft.MasterVolume, _settingsDraft.MusicVolume, _settingsDraft.EffectsVolume, preset, _settingsDraft.PlaybackSpeed);
            RefreshSettingsControls();
        }

        private void SelectPlaybackDraft(int multiplier)
        {
            var settings = _state != null ? _state.Settings : null;
            if (settings == null || _shell.IsPending || !IsPlaybackAvailable(settings, multiplier))
            {
                return;
            }

            _settingsDraft = new LocalSettingsValues(_settingsDraft.MasterVolume, _settingsDraft.MusicVolume, _settingsDraft.EffectsVolume, _settingsDraft.Graphics, multiplier);
            RefreshSettingsControls();
        }

        private void OnRestoreDefaultsClicked()
        {
            var settings = _state != null ? _state.Settings : null;
            if (_disposed || settings == null || _shell.IsPending)
            {
                return;
            }

            _settingsDraft = BuildRestoredSettingsDraft(settings);
            RefreshSettingsView();
        }

        private static LocalSettingsValues BuildRestoredSettingsDraft(LocalSettingsViewState settings)
        {
            var defaults = settings.Defaults;
            var current = settings.Current;
            return new LocalSettingsValues(
                defaults.MasterVolume,
                settings.MusicGroupAvailable ? defaults.MusicVolume : current.MusicVolume,
                settings.EffectsGroupAvailable ? defaults.EffectsVolume : current.EffectsVolume,
                defaults.Graphics,
                defaults.PlaybackSpeed);
        }

        private static string FormatExperience(long currentExp, long? nextLevelAt)
        {
            if (nextLevelAt.HasValue && nextLevelAt.Value > 0)
            {
                return $"{Math.Max(0L, currentExp):N0} / {nextLevelAt.Value:N0}";
            }

            return $"{Math.Max(0L, currentExp):N0}（已满级）";
        }

        private static string FormatAppearanceSummary(string avatarFrameName, string displayTitle)
        {
            string frame = string.IsNullOrWhiteSpace(avatarFrameName) ? null : avatarFrameName.Trim();
            string title = string.IsNullOrWhiteSpace(displayTitle) ? null : displayTitle.Trim();
            if (frame != null && title != null)
            {
                return "头像框：" + frame + " · 称号：" + title;
            }

            if (frame != null)
            {
                return "头像框：" + frame;
            }

            if (title != null)
            {
                return "称号：" + title;
            }

            return string.Empty;
        }

        private static string FormatAudioGroupStatus(bool musicAvailable, bool effectsAvailable)
        {
            if (musicAvailable && effectsAvailable)
            {
                return string.Empty;
            }

            if (!musicAvailable && !effectsAvailable)
            {
                return "背景音乐、战斗音效独立音量通道未配置，可使用上方总开关或主音量控制";
            }

            return !musicAvailable
                ? "背景音乐独立音量分组未配置，可使用上方开关控制"
                : "战斗音效独立音量分组未配置，可使用上方开关控制";
        }

        private void OnSaveSettingsClicked()
        {
            var settings = _state != null ? _state.Settings : null;
            if (settings == null || _shell.IsPending || !settings.CanSave || AreSettingsEqual(_settingsDraft, settings.Current) || !IsSettingsDraftValid(settings, _settingsDraft))
            {
                return;
            }

            SaveSettingsRequested?.Invoke(_settingsDraft);
        }

        private static bool CanSubmitRename(ProfileViewState profile, string trimmedNickname, bool isPending)
        {
            if (isPending || !profile.CanRename || profile.RenameCardCost > profile.RenameCardCount)
            {
                return false;
            }

            if (string.IsNullOrEmpty(trimmedNickname))
            {
                return false;
            }

            return !string.Equals(trimmedNickname, profile.Nickname ?? string.Empty, StringComparison.Ordinal);
        }

        private static bool IsSettingsDraftValid(LocalSettingsViewState settings, LocalSettingsValues values)
        {
            return IsValidVolume(values.MasterVolume)
                && IsValidVolume(values.MusicVolume)
                && IsValidVolume(values.EffectsVolume)
                && IsGraphicsAvailable(settings, values.Graphics)
                && IsPlaybackAvailable(settings, values.PlaybackSpeed);
        }

        private static bool IsGraphicsAvailable(LocalSettingsViewState settings, GraphicsPreset preset)
        {
            var choices = settings.GraphicsChoices;
            if (choices == null)
            {
                return false;
            }

            for (int i = 0; i < choices.Count; i++)
            {
                if (choices[i] == preset)
                {
                    return true;
                }
            }

            return false;
        }

        private static bool IsPlaybackAvailable(LocalSettingsViewState settings, int multiplier)
        {
            if (multiplier < 1 || multiplier > 3 || settings.PlaybackSpeeds == null)
            {
                return false;
            }

            for (int i = 0; i < settings.PlaybackSpeeds.Count; i++)
            {
                var choice = settings.PlaybackSpeeds[i];
                if (choice != null && choice.Multiplier == multiplier)
                {
                    return choice.IsAvailable;
                }
            }

            return false;
        }

        private static bool AreSettingsEqual(LocalSettingsValues a, LocalSettingsValues b)
        {
            return Mathf.Abs(a.MasterVolume - b.MasterVolume) <= VolumeTolerance
                && Mathf.Abs(a.MusicVolume - b.MusicVolume) <= VolumeTolerance
                && Mathf.Abs(a.EffectsVolume - b.EffectsVolume) <= VolumeTolerance
                && a.Graphics == b.Graphics
                && a.PlaybackSpeed == b.PlaybackSpeed;
        }

        private static bool IsValidVolume(float value) => !float.IsNaN(value) && !float.IsInfinity(value) && value >= 0f && value <= 1f;

        private static float ClampVolume(float value) => Mathf.Clamp01(float.IsNaN(value) || float.IsInfinity(value) ? 0f : value);

        private static string FormatPercent(float value) => Mathf.RoundToInt(ClampVolume(value) * 100f) + "%";

        private static string FormatNicknameLengthHint(int minLength, int maxLength)
        {
            if (minLength > 0 && maxLength > 0)
            {
                return "昵称长度：" + minLength + "-" + maxLength + " 字";
            }

            if (maxLength > 0)
            {
                return "昵称最多 " + maxLength + " 字";
            }

            return minLength > 0 ? "昵称至少 " + minLength + " 字" : string.Empty;
        }

        private static VisualElement CreateInfoRow(string labelText, string valueName, bool highlightGold, out Label valueLabel)
        {
            var row = new VisualElement();
            row.AddToClassList("profile-info-row");
            row.Add(CreateLabel(labelText, "profile-info-label"));

            var box = new VisualElement();
            box.AddToClassList("profile-info-box");
            valueLabel = CreateLabel(string.Empty, "profile-info-value");
            valueLabel.name = valueName;
            if (highlightGold) valueLabel.AddToClassList("profile-info-value--gold");
            box.Add(valueLabel);
            row.Add(box);
            return row;
        }

        private static VisualElement CreateVolumeField(
            string label,
            string sliderName,
            EventCallback<ChangeEvent<float>> callback,
            out Slider slider,
            out Label percentLabel)
        {
            var field = new VisualElement();
            field.AddToClassList("profile-field");
            field.AddToClassList("profile-slider");
            field.Add(CreateLabel(label, "player-hub-caption"));

            var row = new VisualElement();
            row.AddToClassList("profile-option-row");
            slider = new Slider(0f, 1f) { name = sliderName };
            slider.RegisterValueChangedCallback(callback);
            percentLabel = CreateLabel("0%", "player-hub-badge");
            row.Add(slider);
            row.Add(percentLabel);
            field.Add(row);
            return field;
        }

        private static Label CreateLabel(string text, string className)
        {
            var label = new Label(text);
            label.AddToClassList(className);
            return label;
        }

        private static Button CreateButton(string text, params string[] classNames)
        {
            var button = new Button { text = text };
            for (int i = 0; i < classNames.Length; i++)
            {
                button.AddToClassList(classNames[i]);
            }

            return button;
        }
    }
}
