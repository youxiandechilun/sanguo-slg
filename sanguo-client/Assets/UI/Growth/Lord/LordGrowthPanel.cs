using System;
using System.Collections.Generic;
using System.Globalization;
using Sanguo.Domains.Growth;
using Sanguo.UI.PlayerHub;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.Growth.Lord
{
    public enum LordGrowthAction
    {
        Upgrade,
        ExecuteOperation
    }

    public readonly struct LordGrowthIntent
    {
        public int ModuleId { get; }
        public LordGrowthAction Action { get; }
        public string Key { get; }
        public GrowthOperation Operation { get; }

        public LordGrowthIntent(int moduleId, LordGrowthAction action, string key)
        {
            ModuleId = moduleId;
            Action = action;
            Key = key;
            Operation = null;
        }

        public LordGrowthIntent(GrowthOperation operation)
        {
            if (operation == null) throw new ArgumentNullException(nameof(operation));
            ModuleId = operation.ModuleId;
            Action = LordGrowthAction.ExecuteOperation;
            Key = operation.Key;
            Operation = operation;
        }
    }

    public class LordGrowthViewState
    {
        public IReadOnlyList<LordGrowthModuleView> Modules { get; set; }
        public int SelectedModuleId { get; set; }
        public IReadOnlyList<LordGrowthOptionView> Options { get; set; }
        public string SelectedKey { get; set; }
        public IReadOnlyList<LordGrowthActionView> Actions { get; set; }
        public string StatusText { get; set; }
        internal LordCodexViewState Codex { get; set; }
    }

    public class LordGrowthModuleView
    {
        public int ModuleId { get; set; }
        public string Name { get; set; }
        public string Summary { get; set; }
        public string LockReason { get; set; }
        public bool IsOpen { get; set; }
    }

    public class LordGrowthOptionView
    {
        public string Key { get; set; }
        public string Name { get; set; }
        public string ProgressText { get; set; }
        public string LockReason { get; set; }
        public bool IsOpen { get; set; }
        public Texture2D Icon { get; set; }
    }

    public class LordGrowthActionView
    {
        public LordGrowthIntent Intent { get; set; }
        public string Name { get; set; }
        public string DetailText { get; set; }
        public string LockReason { get; set; }
        public bool CanExecute { get; set; }
        public bool RequiresConfirmation { get; set; }
        public IReadOnlyList<PlayerHubReward> Costs { get; set; }
    }

    /// <summary>
    /// 主公养成 UI 面板（支持全 17 个养成板块统一视觉、十格翠绿进度条、全板块四大分组总览弹窗与二次确认预览弹窗）。
    /// 所有图标资源均通过 LordGrowthIconCatalog 与 SanguoLordGrowth.uss 集中映射为占位图，后期可一键统一替换。
    /// </summary>
    public sealed class LordGrowthPanel : IDisposable
    {
        private const int ResidenceModuleId = 20;
        private const int CodexModuleId = 21;
        private const int ProgressSegmentCount = 10;
        private const string StyleSheetResourcePath = "SanguoLordGrowth";

        private readonly PlayerHubShell _shell;
        private readonly bool _standaloneResidence;
        private readonly VisualElement _root;
        private readonly VisualElement _navCol;
        private readonly ScrollView _navScroll;
        private readonly VisualElement _tabsContainer;
        private readonly Button _toggleAllButton;
        private readonly VisualElement _stageInner;
        private readonly VisualElement _headerRibbon;
        private readonly Label _headerTitleLabel;
        private readonly Label _headerMetaLabel;
        private readonly VisualElement _statusContainer;
        private readonly VisualElement _split;
        private readonly ScrollView _optionsScroll;
        private readonly VisualElement _optionsContainer;
        private readonly VisualElement _showcaseRow;
        private readonly VisualElement _blessSection;
        private readonly Label _blessHintLabel;
        private readonly VisualElement _progressTrack;
        private readonly VisualElement _progressFill;
        private readonly VisualElement[] _progressSegFills = new VisualElement[ProgressSegmentCount];
        private readonly Label _progressLabel;
        private readonly VisualElement _actionsContainer;
        private readonly LordCodexView _codex;
        private readonly LordResidenceView _residence;

        // 全 17 板块四大分组总览弹窗
        private readonly VisualElement _overviewMask;
        private readonly ScrollView _overviewScroll;
        private readonly Button _overviewFilterBtn;
        private readonly Button _overviewCloseBtn;
        private readonly Button _overviewBackBtn;

        // 二次确认预览弹窗浮层
        private readonly VisualElement _confirmMask;

        private readonly List<(Button Button, bool BaseEnabled)> _interactiveButtons = new List<(Button, bool)>();

        private Snapshot _snapshot;
        private int _confirmingActionIndex = -1;
        private bool _overviewVisible;
        private bool _showOpenOnly;
        private bool _isVisible;
        private bool _isLoaded;
        private bool _isLoading;
        private bool _isError;
        private bool _pending;
        private bool _inDispatch;
        private bool _disposed;

        public event Action CloseRequested;
        public event Action RetryRequested;
        public event Action<int> ModuleSelected;
        public event Action<string> OptionSelected;
        public event Action<LordGrowthIntent> ActionRequested;
        public event Action<string> BlockedActionClicked;

        private LordGrowthPanel(PlayerHubShell shell, bool standaloneResidence = false)
        {
            _shell = shell;
            _standaloneResidence = standaloneResidence;
            _shell.CloseRequested += OnShellCloseRequested;
            _shell.RetryRequested += OnShellRetryRequested;

            _root = new VisualElement { name = "lordGrowthRoot" };
            _root.AddToClassList("lord-growth-root");
            var styleSheet = Sanguo.App.HotUpdate.HotUpdateAssetProvider.LoadStyleSheet(StyleSheetResourcePath);
            if (styleSheet != null) _root.styleSheets.Add(styleSheet);

            // 1. 左侧：竖排圆形大图标导航 + 底部琥珀金「显示全部」按钮（独立后宫佳丽模式下隐藏）
            _navCol = new VisualElement { name = "lordGrowthNavCol" };
            _navCol.AddToClassList("lord-nav-col");
            if (_standaloneResidence) _navCol.style.display = DisplayStyle.None;

            _navScroll = new ScrollView(ScrollViewMode.Vertical)
            {
                name = "lordGrowthNavScroll",
                verticalScrollerVisibility = ScrollerVisibility.Hidden,
                horizontalScrollerVisibility = ScrollerVisibility.Hidden,
                touchScrollBehavior = ScrollView.TouchScrollBehavior.Elastic
            };
            _navScroll.AddToClassList("lord-nav-scroll");

            _tabsContainer = new VisualElement { name = "lordGrowthTabs" };
            _tabsContainer.AddToClassList("lord-nav-tabs");
            _navScroll.Add(_tabsContainer);
            _navCol.Add(_navScroll);

            _toggleAllButton = new Button(OnOpenOverviewClicked)
            {
                name = "lordGrowthToggleAll",
                text = "显示全部"
            };
            _toggleAllButton.AddToClassList("lord-nav-toggle-btn");
            _navCol.Add(_toggleAllButton);
            _root.Add(_navCol);

            // 2. 右侧：双层古铜主舞台
            var stageFrame = new VisualElement { name = "lordGrowthStageFrame" };
            stageFrame.AddToClassList("lord-stage-frame");

            _stageInner = new VisualElement { name = "lordGrowthStageInner" };
            _stageInner.AddToClassList("lord-stage-inner");

            // 顶部模块标题彩带
            _headerRibbon = new VisualElement { name = "lordGrowthHeader" };
            _headerRibbon.AddToClassList("lord-header-ribbon");
            var titleRow = new VisualElement();
            titleRow.AddToClassList("lord-header-title-row");
            _headerTitleLabel = CreateLabel("主公养成", "lord-header-title");
            _headerMetaLabel = CreateLabel(string.Empty, "lord-header-meta");
            titleRow.Add(_headerTitleLabel);
            titleRow.Add(_headerMetaLabel);
            _headerRibbon.Add(titleRow);
            _stageInner.Add(_headerRibbon);

            _statusContainer = new VisualElement { name = "lordGrowthStatus" };
            _statusContainer.AddToClassList("lord-status-banner");
            _statusContainer.style.display = DisplayStyle.None;
            _stageInner.Add(_statusContainer);

            _split = new VisualElement { name = "lordGrowthSplit" };
            _split.style.flexGrow = 1f;
            _split.style.minHeight = 0f;
            _split.style.flexDirection = FlexDirection.Column;
            _split.style.justifyContent = Justify.SpaceBetween;

            // 顶部横排演进链 / 多子项 / 十二装备格槽
            _optionsScroll = new ScrollView(ScrollViewMode.Horizontal)
            {
                name = "lordGrowthLeft",
                verticalScrollerVisibility = ScrollerVisibility.Hidden,
                horizontalScrollerVisibility = ScrollerVisibility.Hidden,
                touchScrollBehavior = ScrollView.TouchScrollBehavior.Elastic
            };
            _optionsScroll.AddToClassList("lord-strip-scroll");
            _optionsContainer = new VisualElement { name = "lordGrowthOptions" };
            _optionsContainer.AddToClassList("lord-strip-row");
            _optionsScroll.Add(_optionsContainer);
            _split.Add(_optionsScroll);

            // 中部三栏对比：当前效果 | 中央流光图腾台 | 强化效果
            _showcaseRow = new VisualElement { name = "lordGrowthRight" };
            _showcaseRow.AddToClassList("lord-showcase-row");
            _split.Add(_showcaseRow);

            // 十格分段式翠绿进度条
            _blessSection = new VisualElement { name = "lordGrowthBlessSection" };
            _blessSection.AddToClassList("lord-bless-section");
            _blessHintLabel = CreateLabel(string.Empty, "lord-bless-hint");
            _blessSection.Add(_blessHintLabel);

            _progressTrack = new VisualElement { name = "lordGrowthProgressTrack" };
            _progressTrack.AddToClassList("lord-progress-track");

            var segsRow = new VisualElement { pickingMode = PickingMode.Ignore };
            segsRow.AddToClassList("lord-progress-segments");
            for (int i = 0; i < ProgressSegmentCount; i++)
            {
                var seg = new VisualElement { pickingMode = PickingMode.Ignore };
                seg.AddToClassList("lord-progress-seg");
                var fill = new VisualElement { pickingMode = PickingMode.Ignore };
                fill.AddToClassList("lord-progress-seg-fill");
                seg.Add(fill);
                segsRow.Add(seg);
                _progressSegFills[i] = fill;
            }
            _progressTrack.Add(segsRow);

            _progressFill = new VisualElement { name = "lordGrowthProgressFill", pickingMode = PickingMode.Ignore };
            _progressFill.AddToClassList("lord-progress-fill");
            _progressTrack.Add(_progressFill);

            _progressLabel = new Label { name = "lordGrowthProgressLabel", pickingMode = PickingMode.Ignore };
            _progressLabel.AddToClassList("lord-progress-text");
            _progressTrack.Add(_progressLabel);
            _blessSection.Add(_progressTrack);
            _split.Add(_blessSection);

            // 底部三色按钮操作与占位道具消耗栏
            _actionsContainer = new VisualElement { name = "lordGrowthActions" };
            _actionsContainer.AddToClassList("lord-actions-bar");
            _split.Add(_actionsContainer);

            _stageInner.Add(_split);
            _codex = new LordCodexView();
            _stageInner.Add(_codex);
            _residence = new LordResidenceView();
            _residence.OptionSelected += OnResidenceOptionSelected;
            _residence.ActionTriggered += OnResidenceActionTriggered;
            _stageInner.Add(_residence);
            stageFrame.Add(_stageInner);
            _root.Add(stageFrame);

            // 3. 全 17 板块四大分组总览弹窗（点击左下「显示全部」弹出）
            _overviewMask = new VisualElement { name = "lordGrowthOverviewMask" };
            _overviewMask.AddToClassList("lord-modal-mask");
            _overviewMask.style.display = DisplayStyle.None;

            var overviewWindow = new VisualElement { name = "lordGrowthOverviewWindow" };
            overviewWindow.AddToClassList("lord-overview-window");

            var overviewHead = new VisualElement();
            overviewHead.AddToClassList("lord-modal-head");
            overviewHead.Add(CreateLabel("主公养成总览 · 全部板块", "lord-modal-title"));
            _overviewCloseBtn = new Button(CloseOverview) { name = "lordGrowthOverviewClose", text = "×" };
            _overviewCloseBtn.AddToClassList("lord-modal-close");
            overviewHead.Add(_overviewCloseBtn);
            overviewWindow.Add(overviewHead);

            _overviewScroll = new ScrollView(ScrollViewMode.Vertical)
            {
                name = "lordGrowthOverviewBody",
                verticalScrollerVisibility = ScrollerVisibility.Hidden,
                horizontalScrollerVisibility = ScrollerVisibility.Hidden
            };
            _overviewScroll.AddToClassList("lord-overview-scroll");
            overviewWindow.Add(_overviewScroll);

            var overviewFoot = new VisualElement();
            overviewFoot.AddToClassList("lord-overview-foot");
            overviewFoot.Add(CreateLabel("提示：点击任意板块卡片立即切换；所有道具与模块图标均为可统一替换占位图。", "lord-header-meta"));
            var footBtns = new VisualElement();
            footBtns.AddToClassList("lord-overview-foot-btns");
            _overviewFilterBtn = new Button(OnToggleFilterOpenOnly) { name = "lordGrowthOverviewFilter", text = "仅看已开放" };
            _overviewFilterBtn.AddToClassList("lord-action-btn");
            _overviewFilterBtn.AddToClassList("lord-action-btn--secondary");
            _overviewFilterBtn.AddToClassList("lord-overview-filter-btn");
            _overviewBackBtn = new Button(CloseOverview) { name = "lordGrowthOverviewBack", text = "返回当前" };
            _overviewBackBtn.AddToClassList("lord-action-btn");
            _overviewBackBtn.AddToClassList("lord-overview-filter-btn");
            footBtns.Add(_overviewFilterBtn);
            footBtns.Add(_overviewBackBtn);
            overviewFoot.Add(footBtns);
            overviewWindow.Add(overviewFoot);

            _overviewMask.Add(overviewWindow);
            _root.Add(_overviewMask);

            // 4. 二次确认预览弹窗浮层
            _confirmMask = new VisualElement { name = "lordGrowthConfirmMask" };
            _confirmMask.AddToClassList("lord-modal-mask");
            _confirmMask.style.display = DisplayStyle.None;
            _root.Add(_confirmMask);

            _shell.Body.Add(_root);
        }

        public static LordGrowthPanel TryMount(VisualElement host)
        {
            if (host == null) return null;
            var shell = PlayerHubShell.TryMount(host, "主公养成", PlayerHubPresentation.SubPage);
            return shell == null ? null : new LordGrowthPanel(shell, standaloneResidence: false);
        }

        /// <summary>挂载独立的「后宫佳丽（红颜）」界面（隐藏主公侧栏，全幅展示佳丽画卷与互动）。</summary>
        public static LordGrowthPanel TryMountResidence(VisualElement host)
        {
            if (host == null) return null;
            var shell = PlayerHubShell.TryMount(host, "后宫佳丽", PlayerHubPresentation.SubPage);
            return shell == null ? null : new LordGrowthPanel(shell, standaloneResidence: true);
        }

        public void Show(LordGrowthViewState state)
        {
            if (_disposed) return;
            _snapshot = Snapshot.From(state);
            _confirmingActionIndex = -1;
            _isVisible = true;
            _isLoaded = true;
            _isLoading = false;
            _isError = false;
            _shell.Show();
            _pending = _shell.IsPending;
            Render();
        }

        public void ShowLoading(string message)
        {
            if (_disposed) return;
            _isLoaded = false;
            _isLoading = true;
            _isError = false;
            _overviewVisible = false;
            ClearConfirmation(true);
            _shell.ShowLoading(string.IsNullOrWhiteSpace(message) ? "正在读取主公养成信息…" : message);
            UpdateInteractivity();
        }

        public void ShowError(string message)
        {
            if (_disposed) return;
            _isLoaded = false;
            _isLoading = false;
            _isError = true;
            _overviewVisible = false;
            ClearConfirmation(true);
            _shell.ShowError(string.IsNullOrWhiteSpace(message) ? "数据加载失败，请重试。" : message);
            UpdateInteractivity();
        }

        public void SetPending(bool pending, string message = null)
        {
            if (_disposed) return;
            _pending = pending;
            ClearConfirmation(true);
            _shell.SetPending(pending, message);
            UpdateInteractivity();
        }

        public void Hide()
        {
            if (_disposed) return;
            _isVisible = false;
            _overviewVisible = false;
            ClearConfirmation(true);
            _shell.Hide();
            UpdateInteractivity();
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;
            _isVisible = false;
            _isLoaded = false;
            _isLoading = false;
            _isError = false;
            _overviewVisible = false;
            _confirmingActionIndex = -1;
            _shell.CloseRequested -= OnShellCloseRequested;
            _shell.RetryRequested -= OnShellRetryRequested;
            _interactiveButtons.Clear();
            _root.RemoveFromHierarchy();
            _shell.Dispose();
            CloseRequested = null;
            RetryRequested = null;
            ModuleSelected = null;
            OptionSelected = null;
            ActionRequested = null;
            BlockedActionClicked = null;
        }

        public bool IsOverviewOpen => _overviewVisible;

        public void OpenOverviewModal()
        {
            if (_disposed || _snapshot == null || IsBusy) return;
            _overviewVisible = true;
            RenderOverviewModal(_snapshot);
            UpdateInteractivity();
        }

        public void CloseOverviewModal() => CloseOverview();

        private bool IsReady => !_disposed && _isVisible && _isLoaded && !_isLoading && !_isError && !_pending && !_shell.IsPending && !_inDispatch;
        private bool IsBusy => !IsReady;
        private void OnShellCloseRequested() => CloseRequested?.Invoke();
        private void OnShellRetryRequested() => RetryRequested?.Invoke();

        private void OnOpenOverviewClicked()
        {
            if (_disposed || _snapshot == null || IsBusy) return;
            _overviewVisible = !_overviewVisible;
            RenderOverviewModal(_snapshot);
            UpdateInteractivity();
        }

        private void CloseOverview()
        {
            if (!_overviewVisible) return;
            _overviewVisible = false;
            _overviewMask.style.display = DisplayStyle.None;
        }

        private void OnToggleFilterOpenOnly()
        {
            if (_disposed || _snapshot == null) return;
            _showOpenOnly = !_showOpenOnly;
            RenderOverviewModal(_snapshot);
            UpdateInteractivity();
        }

        private void Render()
        {
            _interactiveButtons.Clear();
            _tabsContainer.Clear();
            _statusContainer.Clear();
            _optionsContainer.Clear();
            _showcaseRow.Clear();
            _actionsContainer.Clear();
            _confirmMask.Clear();
            _confirmMask.style.display = DisplayStyle.None;

            var snapshot = _snapshot ?? Snapshot.Empty;
            var selectedModule = FindSelectedModule(snapshot);
            var selectedOption = FindSelectedOption(snapshot);

            int totalMods = snapshot.Modules.Length;
            _toggleAllButton.text = totalMods > 0 ? $"显示全部 ({totalMods})" : "显示全部";
            RegisterButton(_toggleAllButton, true);

            RenderTabs(snapshot);
            RenderHeader(snapshot, selectedModule);

            var showCodex = selectedModule != null
                && selectedModule.ModuleId == CodexModuleId
                && selectedModule.IsOpen
                && snapshot.Codex != null;
            if (showCodex)
            {
                RenderStatus(Snapshot.Empty);
                _headerRibbon.style.display = DisplayStyle.Flex;
                _split.style.display = DisplayStyle.None;
                _residence.Hide();
                _codex.Show(snapshot.Codex);
                RenderOverviewModal(snapshot);
                UpdateInteractivity();
                return;
            }

            var showResidence = selectedModule != null
                && selectedModule.ModuleId == ResidenceModuleId
                && selectedModule.IsOpen;
            if (showResidence)
            {
                RenderStatus(Snapshot.Empty);
                _headerRibbon.style.display = DisplayStyle.None;
                _split.style.display = DisplayStyle.None;
                _codex.Show(null);
                _residence.Show(snapshot.Options, snapshot.SelectedKey, snapshot.Actions, snapshot.StatusText, !IsBusy);
                if (_confirmingActionIndex >= 0 && _confirmingActionIndex < snapshot.Actions.Length)
                {
                    var confirmAct = snapshot.Actions[_confirmingActionIndex];
                    if (CanExecuteAction(confirmAct) && confirmAct.RequiresConfirmation)
                    {
                        RenderConfirmModal(snapshot, _confirmingActionIndex, Fallback(confirmAct.Name, "互动"), confirmAct);
                    }
                }
                RenderOverviewModal(snapshot);
                UpdateInteractivity();
                return;
            }

            _headerRibbon.style.display = DisplayStyle.Flex;
            _codex.Show(null);
            _residence.Hide();
            _split.style.display = DisplayStyle.Flex;
            RenderStatus(snapshot);
            RenderOptions(snapshot, selectedModule);
            RenderShowcase(snapshot, selectedModule, selectedOption);
            RenderProgress(selectedModule, selectedOption);
            RenderActions(snapshot, selectedModule, selectedOption);
            RenderOverviewModal(snapshot);
            UpdateInteractivity();
        }

        private void RenderHeader(Snapshot snapshot, LordGrowthModuleView selectedModule)
        {
            if (selectedModule == null)
            {
                _headerTitleLabel.text = "主公养成";
                _headerMetaLabel.text = $"共 {snapshot.Modules.Length} 个养成板块";
                return;
            }

            _headerTitleLabel.text = Fallback(selectedModule.Name, "主公养成");
            int openCount = 0;
            for (int i = 0; i < snapshot.Modules.Length; i++)
                if (snapshot.Modules[i].IsOpen) openCount++;

            string statusPart = selectedModule.IsOpen
                ? Fallback(selectedModule.Summary, "全账号全局生效 · 实时联动全军属性")
                : Fallback(selectedModule.LockReason, "暂未开放");
            _headerMetaLabel.text = $"已开放 {openCount}/{snapshot.Modules.Length} 板块 · {statusPart}";
        }

        private void RenderTabs(Snapshot snapshot)
        {
            if (snapshot.Modules.Length == 0)
            {
                _tabsContainer.Add(CreateLabel("暂无可用成长模块", "player-hub-empty"));
                return;
            }

            foreach (var module in snapshot.Modules)
            {
                var moduleId = module.ModuleId;
                var isSelected = moduleId == snapshot.SelectedModuleId;
                string labelText = module.IsOpen
                    ? Fallback(module.Name, "未命名模块")
                    : $"{Fallback(module.Name, "未命名模块")}\n({Fallback(module.LockReason, "未解锁")})";

                var tab = new Button(() => DispatchModuleSelected(snapshot, moduleId))
                {
                    name = $"lordGrowthModule_{moduleId}",
                    text = labelText
                };
                tab.AddToClassList("lord-nav-item");
                if (isSelected) tab.AddToClassList("lord-nav-item--active");
                if (!module.IsOpen) tab.AddToClassList("lord-nav-item--locked");

                var medallion = new VisualElement { pickingMode = PickingMode.Ignore };
                medallion.AddToClassList("lord-nav-medallion");
                var icon = new VisualElement { pickingMode = PickingMode.Ignore };
                icon.AddToClassList("lord-nav-icon");
                icon.AddToClassList(LordGrowthIconCatalog.GetModuleIconClass(moduleId));
                medallion.Add(icon);
                tab.Add(medallion);

                if (module.IsOpen)
                {
                    var dot = new VisualElement { pickingMode = PickingMode.Ignore };
                    dot.AddToClassList("lord-nav-dot");
                    tab.Add(dot);
                }

                RegisterButton(tab, true);
                _tabsContainer.Add(tab);
            }
        }

        private void RenderOverviewModal(Snapshot snapshot)
        {
            _overviewScroll.Clear();
            if (!_overviewVisible || snapshot == null)
            {
                _overviewMask.style.display = DisplayStyle.None;
                return;
            }

            _overviewMask.style.display = DisplayStyle.Flex;
            _overviewFilterBtn.text = _showOpenOnly ? "查看全部板块" : "仅看已开放";
            RegisterButton(_overviewCloseBtn, true);
            RegisterButton(_overviewFilterBtn, true);
            RegisterButton(_overviewBackBtn, true);

            var byId = new Dictionary<int, LordGrowthModuleView>(snapshot.Modules.Length);
            var used = new HashSet<int>();
            foreach (var m in snapshot.Modules) byId[m.ModuleId] = m;

            foreach (var group in LordGrowthIconCatalog.Groups)
            {
                var matched = new List<LordGrowthModuleView>();
                foreach (var id in group.ModuleIds)
                {
                    if (!byId.TryGetValue(id, out var mod)) continue;
                    used.Add(id);
                    if (_showOpenOnly && !mod.IsOpen && mod.ModuleId != snapshot.SelectedModuleId) continue;
                    matched.Add(mod);
                }
                if (matched.Count == 0) continue;
                AddOverviewGroup(snapshot, group.Title, matched);
            }

            // 兼容任何不在预设 17 分组中的扩展模块
            var extras = new List<LordGrowthModuleView>();
            foreach (var mod in snapshot.Modules)
            {
                if (used.Contains(mod.ModuleId)) continue;
                if (_showOpenOnly && !mod.IsOpen && mod.ModuleId != snapshot.SelectedModuleId) continue;
                extras.Add(mod);
            }
            if (extras.Count > 0) AddOverviewGroup(snapshot, "其他养成板块", extras);
        }

        private void AddOverviewGroup(Snapshot snapshot, string title, List<LordGrowthModuleView> modules)
        {
            var section = new VisualElement();
            section.AddToClassList("lord-overview-group");
            section.Add(CreateLabel(title, "lord-overview-group-title"));

            var grid = new VisualElement();
            grid.AddToClassList("lord-overview-grid");

            foreach (var mod in modules)
            {
                int id = mod.ModuleId;
                bool active = id == snapshot.SelectedModuleId;
                var card = new Button(() =>
                {
                    CloseOverview();
                    DispatchModuleSelected(snapshot, id);
                })
                {
                    name = $"lordGrowthOverviewCard_{id}",
                    text = string.Empty
                };
                card.AddToClassList("lord-overview-card");
                if (active) card.AddToClassList("lord-overview-card--active");
                if (!mod.IsOpen) card.AddToClassList("lord-overview-card--locked");

                var orb = new VisualElement { pickingMode = PickingMode.Ignore };
                orb.AddToClassList("lord-overview-orb");
                var ic = new VisualElement { pickingMode = PickingMode.Ignore };
                ic.AddToClassList("lord-overview-orb-icon");
                ic.AddToClassList(LordGrowthIconCatalog.GetModuleIconClass(id));
                orb.Add(ic);
                card.Add(orb);

                var txt = new VisualElement { pickingMode = PickingMode.Ignore };
                txt.AddToClassList("lord-overview-txt");
                txt.Add(CreateLabel(Fallback(mod.Name, "未命名模块"), "lord-overview-name"));
                string sub = mod.IsOpen
                    ? Fallback(mod.Summary, "已开放 · 点击进入")
                    : Fallback(mod.LockReason, "暂未开放");
                txt.Add(CreateLabel(sub, "lord-overview-sub"));
                card.Add(txt);

                RegisterButton(card, true);
                grid.Add(card);
            }

            section.Add(grid);
            _overviewScroll.Add(section);
        }

        private void RenderStatus(Snapshot snapshot)
        {
            if (string.IsNullOrWhiteSpace(snapshot.StatusText))
            {
                _statusContainer.style.display = DisplayStyle.None;
                return;
            }

            _statusContainer.style.display = DisplayStyle.Flex;
            var label = new Label(snapshot.StatusText);
            label.style.whiteSpace = WhiteSpace.Normal;
            _statusContainer.Add(label);
        }

        private void RenderOptions(Snapshot snapshot, LordGrowthModuleView selectedModule)
        {
            if (selectedModule == null || snapshot.Options.Length == 0)
            {
                _optionsScroll.style.display = DisplayStyle.None;
                return;
            }

            string layoutKind = LordGrowthIconCatalog.GetModuleLayoutKind(selectedModule.ModuleId);
            bool isCompactGrid = layoutKind == "equip" && snapshot.Options.Length > 6;
            bool isEvoChain = layoutKind == "evo";

            _optionsScroll.style.display = DisplayStyle.Flex;
            _optionsScroll.EnableInClassList("lord-strip-scroll--equip", isCompactGrid);
            _optionsScroll.mode = isCompactGrid ? ScrollViewMode.Vertical : ScrollViewMode.Horizontal;
            _optionsContainer.EnableInClassList("lord-strip-row--wrap", isCompactGrid);

            for (int i = 0; i < snapshot.Options.Length; i++)
            {
                var option = snapshot.Options[i];
                if (!isCompactGrid && i > 0)
                {
                    var arrow = new Label("▶") { pickingMode = PickingMode.Ignore };
                    arrow.AddToClassList("lord-strip-arrow");
                    if (!option.IsOpen) arrow.AddToClassList("lord-strip-arrow--locked");
                    _optionsContainer.Add(arrow);
                }

                var key = option.Key;
                var isSelected = string.Equals(key, snapshot.SelectedKey, StringComparison.Ordinal);

                var card = new Button(() => DispatchOptionSelected(snapshot, key)) { text = string.Empty };
                card.AddToClassList("lord-option-card");
                if (isCompactGrid) card.AddToClassList("lord-option-card--compact");
                if (isSelected) card.AddToClassList("lord-option-card--selected");
                if (!option.IsOpen) card.AddToClassList("lord-option-card--locked");

                if (isEvoChain && !isCompactGrid && (i == 0 || i == snapshot.Options.Length - 1))
                {
                    var skillBadge = CreateLabel("技", "lord-option-skill-badge");
                    skillBadge.pickingMode = PickingMode.Ignore;
                    card.Add(skillBadge);
                }

                var ic = new VisualElement { pickingMode = PickingMode.Ignore };
                ic.AddToClassList("lord-option-icon");
                if (option.Icon != null)
                {
                    ic.style.backgroundImage = new StyleBackground(option.Icon);
                }
                else
                {
                    ic.AddToClassList(LordGrowthIconCatalog.GetOptionIconClass(selectedModule.ModuleId, option.Key));
                }
                card.Add(ic);

                var textHolder = isCompactGrid ? new VisualElement { pickingMode = PickingMode.Ignore } : card;
                if (isCompactGrid)
                {
                    textHolder.AddToClassList("lord-option-text-col");
                    card.Add(textHolder);
                }

                var nameLbl = new Label(Fallback(option.Name, "未命名条目")) { pickingMode = PickingMode.Ignore };
                nameLbl.AddToClassList("lord-option-name");
                textHolder.Add(nameLbl);

                if (!string.IsNullOrWhiteSpace(option.ProgressText))
                {
                    var progLbl = new Label(option.ProgressText) { pickingMode = PickingMode.Ignore };
                    progLbl.AddToClassList("lord-option-progress");
                    textHolder.Add(progLbl);
                }

                RegisterButton(card, true);
                _optionsContainer.Add(card);
            }
        }

        private void RenderShowcase(Snapshot snapshot, LordGrowthModuleView module, LordGrowthOptionView option)
        {
            if (module == null)
            {
                _showcaseRow.Add(CreateLabel("请选择左侧主公养成板块", "player-hub-empty"));
                return;
            }

            // 左栏：当前效果
            var leftBox = new VisualElement();
            leftBox.AddToClassList("lord-effect-box");
            leftBox.Add(CreateLabel("当前效果", "lord-effect-title"));
            string curRankText = option != null
                ? Fallback(option.ProgressText, "当前已解锁")
                : (module.IsOpen ? "已开放" : Fallback(module.LockReason, "未解锁"));
            leftBox.Add(CreateLabel(curRankText, "lord-effect-rank"));
            leftBox.Add(CreateLabel($"所属板块：{Fallback(module.Name, "主公养成")}", "lord-effect-line"));
            if (option != null)
            {
                leftBox.Add(CreateLabel($"当前条目：{Fallback(option.Name, "未命名")}", "lord-effect-line"));
                if (!option.IsOpen && !string.IsNullOrWhiteSpace(option.LockReason))
                    leftBox.Add(CreateLabel(option.LockReason, "lord-cost-reason"));
            }
            if (!string.IsNullOrWhiteSpace(module.Summary))
                leftBox.Add(CreateLabel(module.Summary, "lord-effect-line"));
            if (!module.IsOpen)
                leftBox.Add(CreateLabel($"开放条件：{Fallback(module.LockReason, "暂未开放")}", "lord-cost-reason"));
            _showcaseRow.Add(leftBox);

            // 中栏：流光悬浮神物/图腾展示台
            var center = new VisualElement();
            center.AddToClassList("lord-center-pedestal");
            var aura = new VisualElement { pickingMode = PickingMode.Ignore };
            aura.AddToClassList("lord-center-aura");
            var halo = new VisualElement { pickingMode = PickingMode.Ignore };
            halo.AddToClassList("lord-center-halo");
            var bigIcon = new VisualElement { pickingMode = PickingMode.Ignore };
            bigIcon.AddToClassList("lord-center-icon");
            if (option?.Icon != null)
            {
                bigIcon.style.backgroundImage = new StyleBackground(option.Icon);
            }
            else
            {
                bigIcon.AddToClassList(option != null
                    ? LordGrowthIconCatalog.GetOptionIconClass(module.ModuleId, option.Key)
                    : LordGrowthIconCatalog.GetModuleIconClass(module.ModuleId));
            }
            halo.Add(bigIcon);
            aura.Add(halo);
            center.Add(aura);

            string titleName = option != null ? Fallback(option.Name, module.Name) : Fallback(module.Name, "主公养成");
            center.Add(CreateLabel(titleName, "lord-center-name"));
            string badgeText = !module.IsOpen
                ? Fallback(module.LockReason, "未开放")
                : (option == null || option.IsOpen ? "全账号共享生效" : Fallback(option.LockReason, "未解锁"));
            center.Add(CreateLabel(badgeText, "lord-center-badge"));
            _showcaseRow.Add(center);

            // 右栏：强化效果
            var rightBox = new VisualElement();
            rightBox.AddToClassList("lord-effect-box");
            rightBox.AddToClassList("lord-effect-box--next");
            rightBox.Add(CreateLabel("强化效果", "lord-effect-title"));
            if (!module.IsOpen)
            {
                rightBox.Add(CreateLabel("等待解锁", "lord-effect-rank"));
                rightBox.Add(CreateLabel(Fallback(module.LockReason, "满足开放条件后即可培养"), "lord-effect-line"));
            }
            else if (snapshot.Actions.Length > 0)
            {
                var primary = snapshot.Actions[0];
                string nextRankText = TryFormatNextRank(option?.ProgressText) ?? Fallback(primary.Name, "下一阶提升");
                var rankLbl = CreateLabel(nextRankText, "lord-effect-rank");
                rankLbl.AddToClassList("lord-effect-rank--next");
                rightBox.Add(rankLbl);

                string detailText = !string.IsNullOrWhiteSpace(primary.DetailText)
                    ? primary.DetailText
                    : "强化后永久提升全军基础攻击、防御与兵力属性";
                var lineLbl = CreateLabel(detailText, "lord-effect-line");
                lineLbl.AddToClassList("lord-effect-line--next");
                rightBox.Add(lineLbl);

                if (snapshot.Actions.Length > 1 && !string.IsNullOrWhiteSpace(snapshot.Actions[1].DetailText))
                {
                    rightBox.Add(CreateLabel(snapshot.Actions[1].DetailText, "lord-effect-line"));
                }
            }
            else
            {
                rightBox.Add(CreateLabel("已达当前巅峰", "lord-effect-rank"));
                rightBox.Add(CreateLabel("当前模块或条目已培养至当前上限", "lord-effect-line"));
            }
            _showcaseRow.Add(rightBox);
        }

        private void RenderProgress(LordGrowthModuleView module, LordGrowthOptionView option)
        {
            if (module == null || !module.IsOpen)
            {
                _blessSection.style.display = DisplayStyle.None;
                return;
            }

            _blessSection.style.display = DisplayStyle.Flex;
            string progressText = option != null && !string.IsNullOrWhiteSpace(option.ProgressText)
                ? option.ProgressText
                : $"{Fallback(module.Name, "主公养成")} 已开放";

            float ratio = TryParseProgressRatio(option?.ProgressText, out float parsed) ? parsed : 1f;
            float clamped = Mathf.Clamp01(ratio);
            _progressFill.style.width = Length.Percent(clamped * 100f);

            // 更新 10 格独立分段式翠绿祝福条
            float scaled = clamped * ProgressSegmentCount;
            for (int i = 0; i < ProgressSegmentCount; i++)
            {
                float segFill = Mathf.Clamp01(scaled - i) * 100f;
                _progressSegFills[i].style.width = Length.Percent(segFill);
            }

            _blessHintLabel.text = option != null
                ? $"当前【{Fallback(option.Name, module.Name)}】成长进度"
                : $"【{Fallback(module.Name, "主公养成")}】养成进度";
            _progressLabel.text = progressText;
        }

        private void RenderActions(Snapshot snapshot, LordGrowthModuleView module, LordGrowthOptionView option)
        {
            if (module == null || !module.IsOpen || (option != null && !option.IsOpen))
            {
                _confirmingActionIndex = -1;
                _actionsContainer.style.display = DisplayStyle.None;
                return;
            }

            _actionsContainer.style.display = DisplayStyle.Flex;
            if (snapshot.Actions.Length == 0)
            {
                _confirmingActionIndex = -1;
                _actionsContainer.Add(CreateLabel("当前暂无可执行培养操作", "lord-effect-line"));
                return;
            }

            if (_confirmingActionIndex >= snapshot.Actions.Length)
                _confirmingActionIndex = -1;

            for (var i = 0; i < snapshot.Actions.Length; i++)
            {
                var actionIndex = i;
                var action = snapshot.Actions[actionIndex];
                var canExecute = CanExecuteAction(action);
                var isShortage = !canExecute && IsResourceShortage(action?.LockReason);
                var defaultActionName = action.Intent.Action == LordGrowthAction.Upgrade ? "升级" : "强化";
                var actionName = Fallback(action.Name, defaultActionName);

                var group = new VisualElement();
                group.AddToClassList("lord-action-group");

                var button = new Button(() => RequestAction(snapshot, actionIndex))
                {
                    name = $"lordGrowthAction_{action.Intent.Action}",
                    text = actionName
                };
                button.AddToClassList("lord-action-btn");
                if (i == 0 && canExecute)
                    button.AddToClassList("lord-action-btn--primary");
                else if (!canExecute && !isShortage)
                    button.AddToClassList("lord-action-btn--secondary");
                if (isShortage)
                    button.AddToClassList("lord-action-btn--shortage");

                // 道具不足时依然允许点击并触发欠缺提示；真正锁定/满级时禁用
                bool clickable = canExecute || isShortage;
                RegisterButton(button, clickable);
                group.Add(button);

                if (action.Costs != null && action.Costs.Count > 0)
                {
                    var costRow = new VisualElement();
                    costRow.AddToClassList("lord-action-costs");
                    foreach (var cost in action.Costs)
                        costRow.Add(BuildCostPill(cost));
                    group.Add(costRow);
                }

                if (!canExecute && !string.IsNullOrWhiteSpace(action.LockReason))
                {
                    group.Add(CreateLabel(action.LockReason, "lord-cost-reason"));
                }

                _actionsContainer.Add(group);

                // 二次确认以古风居中浮层弹窗呈现（保持 lordGrowthConfirmPanel / lordGrowthConfirm / lordGrowthCancel 元素名）
                if (canExecute && action.RequiresConfirmation && _confirmingActionIndex == actionIndex)
                {
                    RenderConfirmModal(snapshot, actionIndex, actionName, action);
                }
            }
        }

        private void RenderConfirmModal(Snapshot snapshot, int actionIndex, string actionName, LordGrowthActionView action)
        {
            _confirmMask.Clear();
            _confirmMask.style.display = DisplayStyle.Flex;

            var confirmBox = new VisualElement { name = "lordGrowthConfirmPanel" };
            confirmBox.AddToClassList("lord-confirm-panel");
            confirmBox.Add(CreateLabel($"确认执行「{actionName}」？", "lord-modal-title"));

            if (!string.IsNullOrWhiteSpace(action.DetailText))
            {
                confirmBox.Add(CreateLabel(action.DetailText, "lord-effect-line"));
            }

            if (action.Costs != null && action.Costs.Count > 0)
            {
                var confirmCosts = new VisualElement();
                confirmCosts.AddToClassList("lord-action-costs");
                foreach (var cost in action.Costs)
                    confirmCosts.Add(BuildCostPill(cost, "消耗 "));
                confirmBox.Add(confirmCosts);
            }

            var confirmActions = new VisualElement();
            confirmActions.AddToClassList("lord-confirm-row");

            var confirmButton = new Button(() => ConfirmAction(snapshot, actionIndex))
            {
                name = "lordGrowthConfirm",
                text = "确认"
            };
            confirmButton.AddToClassList("lord-action-btn");
            confirmButton.AddToClassList("lord-action-btn--primary");
            confirmButton.AddToClassList("lord-confirm-btn");
            RegisterButton(confirmButton, true);

            var cancelButton = new Button(CancelConfirmation)
            {
                name = "lordGrowthCancel",
                text = "取消"
            };
            cancelButton.AddToClassList("lord-action-btn");
            cancelButton.AddToClassList("lord-action-btn--secondary");
            cancelButton.AddToClassList("lord-confirm-btn");
            RegisterButton(cancelButton, true);

            confirmActions.Add(confirmButton);
            confirmActions.Add(cancelButton);
            confirmBox.Add(confirmActions);
            _confirmMask.Add(confirmBox);
        }

        private static VisualElement BuildCostPill(PlayerHubReward cost, string prefix = "")
        {
            var pill = new VisualElement();
            pill.AddToClassList("lord-cost-pill");

            var icon = new VisualElement { pickingMode = PickingMode.Ignore };
            icon.AddToClassList("lord-cost-icon");
            icon.AddToClassList(LordGrowthIconCatalog.GetCostIconClass(cost.Name));
            pill.Add(icon);

            var lbl = CreateLabel($"{prefix}{Fallback(cost.Name, "道具")} x{cost.Quantity:N0}", "lord-cost-text");
            pill.Add(lbl);
            return pill;
        }

        private void DispatchModuleSelected(Snapshot expectedSnapshot, int moduleId)
        {
            if (!IsReady || !ReferenceEquals(_snapshot, expectedSnapshot) || _snapshot.SelectedModuleId == moduleId)
                return;
            _inDispatch = true;
            try
            {
                ClearConfirmation(true);
                ModuleSelected?.Invoke(moduleId);
            }
            finally
            {
                _inDispatch = false;
                UpdateInteractivity();
            }
        }

        private void DispatchOptionSelected(Snapshot expectedSnapshot, string key)
        {
            if (!IsReady || !ReferenceEquals(_snapshot, expectedSnapshot) || string.Equals(_snapshot.SelectedKey, key, StringComparison.Ordinal))
                return;
            _inDispatch = true;
            try
            {
                ClearConfirmation(true);
                OptionSelected?.Invoke(key);
            }
            finally
            {
                _inDispatch = false;
                UpdateInteractivity();
            }
        }

        private void RequestAction(Snapshot expectedSnapshot, int actionIndex)
        {
            if (!IsReady) return;
            if (!TryGetExecutableAction(expectedSnapshot, actionIndex, out var action))
            {
                if (expectedSnapshot != null && ReferenceEquals(_snapshot, expectedSnapshot)
                    && actionIndex >= 0 && actionIndex < expectedSnapshot.Actions.Length)
                {
                    var blocked = expectedSnapshot.Actions[actionIndex];
                    if (blocked != null && !string.IsNullOrWhiteSpace(blocked.LockReason))
                    {
                        BlockedActionClicked?.Invoke(blocked.LockReason);
                    }
                }
                ClearConfirmation(true);
                return;
            }

            if (action.RequiresConfirmation)
            {
                if (_confirmingActionIndex != actionIndex)
                {
                    _confirmingActionIndex = actionIndex;
                    Render();
                }
                return;
            }

            _inDispatch = true;
            try
            {
                ClearConfirmation(true);
                ActionRequested?.Invoke(action.Intent);
            }
            finally
            {
                _inDispatch = false;
                UpdateInteractivity();
            }
        }

        private void ConfirmAction(Snapshot expectedSnapshot, int actionIndex)
        {
            if (!IsReady || _confirmingActionIndex != actionIndex) return;
            if (!TryGetExecutableAction(expectedSnapshot, actionIndex, out var action))
            {
                ClearConfirmation(true);
                return;
            }

            _confirmingActionIndex = -1;
            _inDispatch = true;
            try
            {
                Render();
                ActionRequested?.Invoke(action.Intent);
            }
            finally
            {
                _inDispatch = false;
                UpdateInteractivity();
            }
        }

        private void CancelConfirmation()
        {
            if (!IsReady) return;
            ClearConfirmation(true);
        }

        private void ClearConfirmation(bool rerender)
        {
            if (_confirmingActionIndex < 0) return;
            _confirmingActionIndex = -1;
            if (rerender && !_disposed && _snapshot != null)
                Render();
        }

        private bool TryGetExecutableAction(Snapshot expectedSnapshot, int actionIndex, out LordGrowthActionView action)
        {
            action = null;
            if (expectedSnapshot == null || !ReferenceEquals(_snapshot, expectedSnapshot)) return false;
            var module = FindSelectedModule(expectedSnapshot);
            if (module == null || !module.IsOpen) return false;
            var option = FindSelectedOption(expectedSnapshot);
            if (option != null && !option.IsOpen) return false;
            if (actionIndex < 0 || actionIndex >= expectedSnapshot.Actions.Length) return false;
            var candidate = expectedSnapshot.Actions[actionIndex];
            if (!CanExecuteAction(candidate)) return false;
            action = candidate;
            return true;
        }

        private static bool CanExecuteAction(LordGrowthActionView action)
        {
            if (action == null || !action.CanExecute) return false;
            if (action.Intent.Action == LordGrowthAction.ExecuteOperation && action.Intent.Operation == null)
                return false;
            return true;
        }

        private static bool IsResourceShortage(string reason)
        {
            return !string.IsNullOrWhiteSpace(reason)
                && (reason.IndexOf("不足", StringComparison.Ordinal) >= 0
                    || reason.IndexOf("缺少", StringComparison.Ordinal) >= 0);
        }

        private void RegisterButton(Button button, bool baseEnabled) => _interactiveButtons.Add((button, baseEnabled));

        private void OnResidenceOptionSelected(string key)
        {
            if (_snapshot != null) DispatchOptionSelected(_snapshot, key);
        }

        private void OnResidenceActionTriggered(int actionIndex)
        {
            if (_snapshot != null) RequestAction(_snapshot, actionIndex);
        }

        private void UpdateInteractivity()
        {
            var allow = !IsBusy;
            foreach (var item in _interactiveButtons)
                item.Button.SetEnabled(allow && item.BaseEnabled);
            _residence?.SetInteractive(allow);
        }

        private static LordGrowthModuleView FindSelectedModule(Snapshot snapshot)
        {
            foreach (var m in snapshot.Modules)
                if (m.ModuleId == snapshot.SelectedModuleId) return m;
            return null;
        }

        private static LordGrowthOptionView FindSelectedOption(Snapshot snapshot)
        {
            if (snapshot.SelectedKey == null) return null;
            foreach (var o in snapshot.Options)
                if (string.Equals(o.Key, snapshot.SelectedKey, StringComparison.Ordinal)) return o;
            return null;
        }

        private static bool TryParseProgressRatio(string text, out float ratio)
        {
            ratio = 0f;
            if (string.IsNullOrWhiteSpace(text)) return false;
            int slash = text.IndexOf('/');
            if (slash <= 0 || slash >= text.Length - 1) return false;

            string leftNum = ExtractTrailingDigits(text.Substring(0, slash));
            string rightNum = ExtractLeadingDigits(text.Substring(slash + 1));
            if (double.TryParse(leftNum, NumberStyles.Integer, CultureInfo.InvariantCulture, out double cur)
                && double.TryParse(rightNum, NumberStyles.Integer, CultureInfo.InvariantCulture, out double max)
                && max > 0d)
            {
                ratio = Mathf.Clamp01((float)(cur / max));
                return true;
            }
            return false;
        }

        private static string TryFormatNextRank(string text)
        {
            if (string.IsNullOrWhiteSpace(text)) return null;
            int slash = text.IndexOf('/');
            if (slash <= 0 || slash >= text.Length - 1) return null;
            string leftNum = ExtractTrailingDigits(text.Substring(0, slash));
            string rightNum = ExtractLeadingDigits(text.Substring(slash + 1));
            if (long.TryParse(leftNum, NumberStyles.Integer, CultureInfo.InvariantCulture, out long cur)
                && long.TryParse(rightNum, NumberStyles.Integer, CultureInfo.InvariantCulture, out long max)
                && cur < max)
            {
                return $"{cur + 1} / {max}";
            }
            return null;
        }

        private static string ExtractTrailingDigits(string s)
        {
            int end = s.Length - 1;
            while (end >= 0 && !char.IsDigit(s[end])) end--;
            if (end < 0) return string.Empty;
            int start = end;
            while (start >= 0 && (char.IsDigit(s[start]) || s[start] == ',')) start--;
            return s.Substring(start + 1, end - start).Replace(",", string.Empty);
        }

        private static string ExtractLeadingDigits(string s)
        {
            int start = 0;
            while (start < s.Length && !char.IsDigit(s[start])) start++;
            if (start >= s.Length) return string.Empty;
            int end = start;
            while (end < s.Length && (char.IsDigit(s[end]) || s[end] == ',')) end++;
            return s.Substring(start, end - start).Replace(",", string.Empty);
        }

        private static Label CreateLabel(string text, string className)
        {
            var label = new Label(text ?? string.Empty);
            label.AddToClassList(className);
            return label;
        }

        private static string Fallback(string value, string fallback) =>
            string.IsNullOrWhiteSpace(value) ? fallback : value;

        private sealed class Snapshot
        {
            public static readonly Snapshot Empty = new Snapshot(
                Array.Empty<LordGrowthModuleView>(), 0, Array.Empty<LordGrowthOptionView>(), null, Array.Empty<LordGrowthActionView>(), null, null);

            public LordGrowthModuleView[] Modules { get; }
            public int SelectedModuleId { get; }
            public LordGrowthOptionView[] Options { get; }
            public string SelectedKey { get; }
            public LordGrowthActionView[] Actions { get; }
            public string StatusText { get; }
            public LordCodexViewState Codex { get; }

            private Snapshot(
                LordGrowthModuleView[] modules,
                int selectedModuleId,
                LordGrowthOptionView[] options,
                string selectedKey,
                LordGrowthActionView[] actions,
                string statusText,
                LordCodexViewState codex)
            {
                Modules = modules;
                SelectedModuleId = selectedModuleId;
                Options = options;
                SelectedKey = selectedKey;
                Actions = actions;
                StatusText = statusText;
                Codex = codex;
            }

            public static Snapshot From(LordGrowthViewState state)
            {
                if (state == null) return Empty;
                return new Snapshot(
                    CloneModules(state.Modules),
                    state.SelectedModuleId,
                    CloneOptions(state.Options),
                    state.SelectedKey,
                    CloneActions(state.Actions),
                    state.StatusText,
                    state.Codex);
            }

            private static LordGrowthModuleView[] CloneModules(IReadOnlyList<LordGrowthModuleView> source)
            {
                if (source == null || source.Count == 0) return Array.Empty<LordGrowthModuleView>();
                var list = new List<LordGrowthModuleView>(source.Count);
                for (var i = 0; i < source.Count; i++)
                {
                    var m = source[i];
                    if (m == null) continue;
                    list.Add(new LordGrowthModuleView
                    {
                        ModuleId = m.ModuleId,
                        Name = m.Name,
                        Summary = m.Summary,
                        LockReason = m.LockReason,
                        IsOpen = m.IsOpen
                    });
                }
                return list.ToArray();
            }

            private static LordGrowthOptionView[] CloneOptions(IReadOnlyList<LordGrowthOptionView> source)
            {
                if (source == null || source.Count == 0) return Array.Empty<LordGrowthOptionView>();
                var list = new List<LordGrowthOptionView>(source.Count);
                for (var i = 0; i < source.Count; i++)
                {
                    var o = source[i];
                    if (o == null) continue;
                    list.Add(new LordGrowthOptionView
                    {
                        Key = o.Key,
                        Name = o.Name,
                        ProgressText = o.ProgressText,
                        LockReason = o.LockReason,
                        IsOpen = o.IsOpen,
                        Icon = o.Icon
                    });
                }
                return list.ToArray();
            }

            private static LordGrowthActionView[] CloneActions(IReadOnlyList<LordGrowthActionView> source)
            {
                if (source == null || source.Count == 0) return Array.Empty<LordGrowthActionView>();
                var list = new List<LordGrowthActionView>(source.Count);
                for (var i = 0; i < source.Count; i++)
                {
                    var a = source[i];
                    if (a == null) continue;
                    list.Add(new LordGrowthActionView
                    {
                        Intent = a.Intent,
                        Name = a.Name,
                        DetailText = a.DetailText,
                        LockReason = a.LockReason,
                        CanExecute = a.CanExecute,
                        RequiresConfirmation = a.RequiresConfirmation,
                        Costs = a.Costs == null ? null : new List<PlayerHubReward>(a.Costs)
                    });
                }
                return list.ToArray();
            }
        }
    }
}
