using System;
using System.Collections.Generic;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI
{
    public enum GeneralsViewLayer
    {
        Closed,
        RosterList,
        HeroDetail
    }

    public enum GeneralDetailTab
    {
        Stats,
        Skills,
        Awaken,
        Weapon
    }

    /// <summary>
    /// 武将双层 UI 控制器（位于永久常驻顶部通栏正下方）：
    /// - 第 1 层（RosterList）：左侧纯兵种竖排筛选（全部/枪兵/盾兵/骑兵/弓兵）+ 右侧 280 名将卡牌网格；
    /// - 第 2 层（HeroDetail）：左侧点将台名将大舞台与 6 槽装备 + 右侧暖棕战国卷轴（属性/技能/觉醒/神兵）与真实养成联动；
    /// - 返回逻辑完全交给顶部常驻通栏最右上角「返回」按钮逐级弹出（第 2 层 → 第 1 层 → 主城/世界地图）。
    /// </summary>
    public sealed class GeneralsPanelController
    {
        private const string HiddenClass = "sg-hidden";
        private const string TroopActiveClass = "gen-troop-btn-active";
        private const string DetailTabActiveClass = "gen-detail-tab-active";

        private readonly VisualElement _root;
        private readonly GeneralRosterRepository _repo;
        private readonly Action<long, long, string> _onGrowthApplied;
        private readonly Action<string> _onToast;
        private readonly Action _onNavigationChanged;

        private VisualElement _subPageHost;
        private VisualElement _layer1Roster;
        private VisualElement _layer2Detail;

        // 第 1 层元素
        private Button _btnTroopAll;
        private Button _btnTroopSpear;
        private Button _btnTroopShield;
        private Button _btnTroopCav;
        private Button _btnTroopArcher;
        private Label _countAllLabel;
        private Label _countSpearLabel;
        private Label _countShieldLabel;
        private Label _countCavLabel;
        private Label _countArcherLabel;
        private Label _rosterSummaryCount;
        private Label _rosterSummaryPower;
        private Label _rosterTitleLabel;
        private Button _rosterToggleDeployedBtn;
        private ScrollView _rosterScroll;
        private VisualElement _rosterGrid;
        private bool _onlyShowDeployed;
        private bool _isDraggingRoster;
        private bool _suppressNextCardClick;
        private float _dragStartY;
        private float _dragStartScrollY;

        // 第 2 层元素
        private VisualElement _detailHeroPortrait;
        private Label _detailQualityBadge;
        private Label _detailNameLabel;
        private Label _detailTroopChip;
        private Label _detailFactionChip;
        private Label _detailPowerLabel;
        private Label _detailCultLabel;
        private Label _equipWeaponSlotName;

        private Button _tabStats;
        private Button _tabSkills;
        private Button _tabAwaken;
        private Button _tabWeapon;
        private VisualElement _paneStats;
        private VisualElement _paneSkills;
        private VisualElement _paneAwaken;
        private VisualElement _paneWeapon;

        // 属性页
        private Label _statsLvLabel;
        private Label _statsAptLabel;
        private VisualElement _statsLvBarFill;
        private Label _statHpVal;
        private Label _statAtkVal;
        private Label _statDefVal;
        private Label _statSpdVal;
        private Label _statsPreviewPassive;
        private Label _statsPreviewUlt;
        private Label _statsUpgradeCost;
        private Button _btnDeployToggle;

        // 技能页
        private Label _skillPassiveName;
        private Label _skillPassiveDesc;
        private Label _skillUltName;
        private Label _skillUltDesc;

        // 觉醒页
        private Label _awakenStageLabel;
        private Label _awakenBonusDesc;
        private Label _awakenCostLabel;

        // 神兵页
        private Label _weaponNameLabel;
        private Label _weaponLevelLabel;
        private Label _weaponBonusDesc;
        private Label _weaponCostLabel;

        private GeneralsViewLayer _currentLayer = GeneralsViewLayer.Closed;
        private GeneralTroopFilter _activeFilter = GeneralTroopFilter.All;
        private GeneralDetailTab _activeDetailTab = GeneralDetailTab.Stats;
        private List<GeneralRecord> _filteredList = new List<GeneralRecord>();
        private GeneralRecord _selectedGeneral;

        public GeneralsViewLayer CurrentLayer => _currentLayer;
        public GeneralTroopFilter ActiveFilter => _activeFilter;
        public GeneralDetailTab ActiveDetailTab => _activeDetailTab;
        public GeneralRecord SelectedGeneral => _selectedGeneral;
        public GeneralRosterRepository Repository => _repo;
        public int FilteredCount => _filteredList.Count;

        public GeneralsPanelController(
            VisualElement root,
            GeneralRosterRepository repository,
            Action<long, long, string> onGrowthApplied,
            Action<string> onToast,
            Action onNavigationChanged)
        {
            _root = root;
            _repo = repository ?? GeneralRosterRepository.LoadDefault();
            _onGrowthApplied = onGrowthApplied;
            _onToast = onToast;
            _onNavigationChanged = onNavigationChanged;

            BindElements();
            RefreshTroopCounts();
        }

        private void BindElements()
        {
            if (_root == null) return;

            _subPageHost = _root.Q<VisualElement>("subPageHost");
            _layer1Roster = _root.Q<VisualElement>("generalsLayer1Roster");
            _layer2Detail = _root.Q<VisualElement>("generalsLayer2Detail");

            // 第 1 层兵种筛选
            _btnTroopAll = _root.Q<Button>("troopFilterAll");
            _btnTroopSpear = _root.Q<Button>("troopFilterSpear");
            _btnTroopShield = _root.Q<Button>("troopFilterShield");
            _btnTroopCav = _root.Q<Button>("troopFilterCav");
            _btnTroopArcher = _root.Q<Button>("troopFilterArcher");

            _countAllLabel = _root.Q<Label>("troopCountAll");
            _countSpearLabel = _root.Q<Label>("troopCountSpear");
            _countShieldLabel = _root.Q<Label>("troopCountShield");
            _countCavLabel = _root.Q<Label>("troopCountCav");
            _countArcherLabel = _root.Q<Label>("troopCountArcher");

            _rosterSummaryCount = _root.Q<Label>("rosterSummaryCount");
            _rosterSummaryPower = _root.Q<Label>("rosterSummaryPower");
            _rosterTitleLabel = _root.Q<Label>("rosterTitleLabel");
            _rosterToggleDeployedBtn = _root.Q<Button>("rosterToggleDeployedBtn");
            _rosterScroll = _root.Q<ScrollView>("generalsRosterScroll");
            _rosterGrid = _root.Q<VisualElement>("generalsRosterGrid");

            if (_rosterScroll != null)
            {
                _rosterScroll.mode = ScrollViewMode.Vertical;
                _rosterScroll.verticalScrollerVisibility = ScrollerVisibility.Hidden;
                _rosterScroll.horizontalScrollerVisibility = ScrollerVisibility.Hidden;
                _rosterScroll.mouseWheelScrollSize = 420f;
                _rosterScroll.touchScrollBehavior = ScrollView.TouchScrollBehavior.Elastic;

                // 同时支持 PC 鼠标按住拖拽、滚轮与移动端触屏上下滑动（拖拽 > 8px 时自动防误触卡片点击）
                _rosterScroll.RegisterCallback<PointerDownEvent>(OnRosterPointerDown, TrickleDown.TrickleDown);
                _rosterScroll.RegisterCallback<PointerMoveEvent>(OnRosterPointerMove, TrickleDown.TrickleDown);
                _rosterScroll.RegisterCallback<PointerUpEvent>(OnRosterPointerUp, TrickleDown.TrickleDown);
                _rosterScroll.RegisterCallback<PointerCancelEvent>(_ => _isDraggingRoster = false, TrickleDown.TrickleDown);
            }

            BindClick(_btnTroopAll, () => SelectTroopFilter(GeneralTroopFilter.All));
            BindClick(_btnTroopSpear, () => SelectTroopFilter(GeneralTroopFilter.Spear));
            BindClick(_btnTroopShield, () => SelectTroopFilter(GeneralTroopFilter.Shield));
            BindClick(_btnTroopCav, () => SelectTroopFilter(GeneralTroopFilter.Cavalry));
            BindClick(_btnTroopArcher, () => SelectTroopFilter(GeneralTroopFilter.Archer));
            BindClick(_rosterToggleDeployedBtn, ToggleOnlyDeployedFilter);

            // 第 2 层点将舞台
            _detailHeroPortrait = _root.Q<VisualElement>("detailHeroPortrait");
            _detailQualityBadge = _root.Q<Label>("detailQualityBadge");
            _detailNameLabel = _root.Q<Label>("detailNameLabel");
            _detailTroopChip = _root.Q<Label>("detailTroopChip");
            _detailFactionChip = _root.Q<Label>("detailFactionChip");
            _detailPowerLabel = _root.Q<Label>("detailPowerLabel");
            _detailCultLabel = _root.Q<Label>("detailCultLabel");
            _equipWeaponSlotName = _root.Q<Label>("equipWeaponSlotName");

            BindClick(_root.Q<Button>("detailPrevHeroBtn"), () => StepHero(-1));
            BindClick(_root.Q<Button>("detailNextHeroBtn"), () => StepHero(1));
            BindClick(_root.Q<Button>("equipWeaponSlotBtn"), () => SelectDetailTab(GeneralDetailTab.Weapon));

            // 第 2 层外挂竖排页签
            _tabStats = _root.Q<Button>("detailTabStats");
            _tabSkills = _root.Q<Button>("detailTabSkills");
            _tabAwaken = _root.Q<Button>("detailTabAwaken");
            _tabWeapon = _root.Q<Button>("detailTabWeapon");

            _paneStats = _root.Q<VisualElement>("detailPaneStats");
            _paneSkills = _root.Q<VisualElement>("detailPaneSkills");
            _paneAwaken = _root.Q<VisualElement>("detailPaneAwaken");
            _paneWeapon = _root.Q<VisualElement>("detailPaneWeapon");

            BindClick(_tabStats, () => SelectDetailTab(GeneralDetailTab.Stats));
            BindClick(_tabSkills, () => SelectDetailTab(GeneralDetailTab.Skills));
            BindClick(_tabAwaken, () => SelectDetailTab(GeneralDetailTab.Awaken));
            BindClick(_tabWeapon, () => SelectDetailTab(GeneralDetailTab.Weapon));

            // 属性页字段
            _statsLvLabel = _root.Q<Label>("statsLvLabel");
            _statsAptLabel = _root.Q<Label>("statsAptLabel");
            _statsLvBarFill = _root.Q<VisualElement>("statsLvBarFill");
            _statHpVal = _root.Q<Label>("statHpVal");
            _statAtkVal = _root.Q<Label>("statAtkVal");
            _statDefVal = _root.Q<Label>("statDefVal");
            _statSpdVal = _root.Q<Label>("statSpdVal");
            _statsPreviewPassive = _root.Q<Label>("statsPreviewPassive");
            _statsPreviewUlt = _root.Q<Label>("statsPreviewUlt");
            _statsUpgradeCost = _root.Q<Label>("statsUpgradeCost");
            _btnDeployToggle = _root.Q<Button>("btnGeneralDeploy");

            BindClick(_root.Q<Button>("btnGeneralLevelUp1"), () => ApplyLevelUp(1));
            BindClick(_root.Q<Button>("btnGeneralLevelUp5"), () => ApplyLevelUp(5));
            BindClick(_btnDeployToggle, ToggleDeploySelected);

            // 技能 / 觉醒 / 神兵页字段
            _skillPassiveName = _root.Q<Label>("skillPassiveName");
            _skillPassiveDesc = _root.Q<Label>("skillPassiveDesc");
            _skillUltName = _root.Q<Label>("skillUltName");
            _skillUltDesc = _root.Q<Label>("skillUltDesc");

            _awakenStageLabel = _root.Q<Label>("awakenStageLabel");
            _awakenBonusDesc = _root.Q<Label>("awakenBonusDesc");
            _awakenCostLabel = _root.Q<Label>("awakenCostLabel");
            BindClick(_root.Q<Button>("btnGeneralAwaken"), ApplyAwaken);

            _weaponNameLabel = _root.Q<Label>("weaponNameLabel");
            _weaponLevelLabel = _root.Q<Label>("weaponLevelLabel");
            _weaponBonusDesc = _root.Q<Label>("weaponBonusDesc");
            _weaponCostLabel = _root.Q<Label>("weaponCostLabel");
            BindClick(_root.Q<Button>("btnGeneralForgeWeapon"), ApplyForgeWeapon);
        }

        public void OpenRosterLayer()
        {
            _currentLayer = GeneralsViewLayer.RosterList;
            SetVisible(_subPageHost, true);
            SetVisible(_layer1Roster, true);
            SetVisible(_layer2Detail, false);
            SelectTroopFilter(_activeFilter);
            _onNavigationChanged?.Invoke();
        }

        public void OpenHeroDetail(GeneralRecord general)
        {
            if (general == null)
            {
                if (_filteredList.Count == 0) _filteredList = _repo.FilterByTroop(_activeFilter);
                if (_filteredList.Count == 0) return;
                general = _filteredList[0];
            }

            _selectedGeneral = general;
            _currentLayer = GeneralsViewLayer.HeroDetail;
            SetVisible(_subPageHost, true);
            SetVisible(_layer1Roster, false);
            SetVisible(_layer2Detail, true);
            SelectDetailTab(_activeDetailTab);
            RefreshDetailView();
            _onNavigationChanged?.Invoke();
        }

        /// <summary>
        /// 逐级返回：第 2 层（养成详情）→ 第 1 层（兵种武将列表）→ 关闭回到主城/世界地图。
        /// </summary>
        public bool HandleBackNavigation()
        {
            if (_currentLayer == GeneralsViewLayer.HeroDetail)
            {
                _currentLayer = GeneralsViewLayer.RosterList;
                SetVisible(_layer1Roster, true);
                SetVisible(_layer2Detail, false);
                RenderRosterGrid();
                _onNavigationChanged?.Invoke();
                return true;
            }

            if (_currentLayer == GeneralsViewLayer.RosterList)
            {
                CloseAll();
                return true;
            }

            return false;
        }

        public void CloseAll()
        {
            _currentLayer = GeneralsViewLayer.Closed;
            SetVisible(_subPageHost, false);
            SetVisible(_layer1Roster, false);
            SetVisible(_layer2Detail, false);
            _onNavigationChanged?.Invoke();
        }

        public void SelectTroopFilter(GeneralTroopFilter filter)
        {
            _activeFilter = filter;
            SetClass(_btnTroopAll, TroopActiveClass, filter == GeneralTroopFilter.All);
            SetClass(_btnTroopSpear, TroopActiveClass, filter == GeneralTroopFilter.Spear);
            SetClass(_btnTroopShield, TroopActiveClass, filter == GeneralTroopFilter.Shield);
            SetClass(_btnTroopCav, TroopActiveClass, filter == GeneralTroopFilter.Cavalry);
            SetClass(_btnTroopArcher, TroopActiveClass, filter == GeneralTroopFilter.Archer);

            _repo.SortRoster();
            var raw = _repo.FilterByTroop(filter);
            if (_onlyShowDeployed)
            {
                _filteredList = new List<GeneralRecord>();
                for (int i = 0; i < raw.Count; i++)
                {
                    if (raw[i].Deployed) _filteredList.Add(raw[i]);
                }
            }
            else
            {
                _filteredList = raw;
            }

            if (_rosterTitleLabel != null)
            {
                _rosterTitleLabel.text = filter switch
                {
                    GeneralTroopFilter.Spear => "枪兵",
                    GeneralTroopFilter.Shield => "盾兵",
                    GeneralTroopFilter.Cavalry => "骑兵",
                    GeneralTroopFilter.Archer => "弓兵",
                    _ => "武将库"
                };
            }

            RefreshTroopCounts();
            RenderRosterGrid();
            if (_rosterScroll != null)
            {
                _rosterScroll.scrollOffset = Vector2.zero;
            }
        }

        private void ToggleOnlyDeployedFilter()
        {
            _onlyShowDeployed = !_onlyShowDeployed;
            if (_rosterToggleDeployedBtn != null)
            {
                _rosterToggleDeployedBtn.text = _onlyShowDeployed ? "仅看上阵" : "全部武将";
            }
            SelectTroopFilter(_activeFilter);
        }

        public void SelectDetailTab(GeneralDetailTab tab)
        {
            _activeDetailTab = tab;
            SetClass(_tabStats, DetailTabActiveClass, tab == GeneralDetailTab.Stats);
            SetClass(_tabSkills, DetailTabActiveClass, tab == GeneralDetailTab.Skills);
            SetClass(_tabAwaken, DetailTabActiveClass, tab == GeneralDetailTab.Awaken);
            SetClass(_tabWeapon, DetailTabActiveClass, tab == GeneralDetailTab.Weapon);

            SetVisible(_paneStats, tab == GeneralDetailTab.Stats);
            SetVisible(_paneSkills, tab == GeneralDetailTab.Skills);
            SetVisible(_paneAwaken, tab == GeneralDetailTab.Awaken);
            SetVisible(_paneWeapon, tab == GeneralDetailTab.Weapon);
        }

        private void StepHero(int delta)
        {
            if (_filteredList.Count == 0 || _selectedGeneral == null) return;
            int idx = _filteredList.IndexOf(_selectedGeneral);
            if (idx < 0) idx = 0;
            int next = (idx + delta + _filteredList.Count) % _filteredList.Count;
            _selectedGeneral = _filteredList[next];
            RefreshDetailView();
        }

        public void ApplyLevelUp(int steps)
        {
            if (_selectedGeneral == null) return;
            if (_repo.TryLevelUp(_selectedGeneral, steps, out long copperSpent, out long powerDelta))
            {
                RefreshDetailView();
                RefreshTroopCounts();
                _onGrowthApplied?.Invoke(copperSpent, powerDelta, $"{_selectedGeneral.DisplayName} 升至 Lv.{_selectedGeneral.Level} (战力 +{powerDelta:N0})");
            }
            else
            {
                _onToast?.Invoke("该武将已达最高等级");
            }
        }

        public void ApplyAwaken()
        {
            if (_selectedGeneral == null) return;
            if (_repo.TryAwaken(_selectedGeneral, out long copperSpent, out long powerDelta))
            {
                RefreshDetailView();
                RefreshTroopCounts();
                _onGrowthApplied?.Invoke(copperSpent, powerDelta, $"{_selectedGeneral.DisplayName} 觉醒突破至 {_selectedGeneral.Cultivation} 阶 (战力 +{powerDelta:N0})");
            }
            else
            {
                _onToast?.Invoke("该武将已达最高觉醒阶");
            }
        }

        public void ApplyForgeWeapon()
        {
            if (_selectedGeneral == null) return;
            if (_repo.TryForgeWeapon(_selectedGeneral, out long copperSpent, out long powerDelta))
            {
                RefreshDetailView();
                RefreshTroopCounts();
                _onGrowthApplied?.Invoke(copperSpent, powerDelta, $"{_selectedGeneral.WeaponName} 锻造至 +{_selectedGeneral.WeaponLevel} (战力 +{powerDelta:N0})");
            }
            else
            {
                _onToast?.Invoke("专属神兵已锻造至满阶");
            }
        }

        private void ToggleDeploySelected()
        {
            if (_selectedGeneral == null) return;
            _selectedGeneral.Deployed = !_selectedGeneral.Deployed;
            RefreshDetailView();
            RefreshTroopCounts();
            _onToast?.Invoke(_selectedGeneral.Deployed
                ? $"已派遣 {_selectedGeneral.DisplayName} 上阵出征"
                : $"已将 {_selectedGeneral.DisplayName} 撤回点将台");
        }

        private void RefreshTroopCounts()
        {
            if (_countAllLabel != null) _countAllLabel.text = _repo.CountByTroop(GeneralTroopFilter.All).ToString();
            if (_countSpearLabel != null) _countSpearLabel.text = _repo.CountByTroop(GeneralTroopFilter.Spear).ToString();
            if (_countShieldLabel != null) _countShieldLabel.text = _repo.CountByTroop(GeneralTroopFilter.Shield).ToString();
            if (_countCavLabel != null) _countCavLabel.text = _repo.CountByTroop(GeneralTroopFilter.Cavalry).ToString();
            if (_countArcherLabel != null) _countArcherLabel.text = _repo.CountByTroop(GeneralTroopFilter.Archer).ToString();

            int deployed = 0;
            for (int i = 0; i < _repo.All.Count; i++)
            {
                if (_repo.All[i].Deployed) deployed++;
            }
            if (_rosterSummaryCount != null) _rosterSummaryCount.text = $"在阵 {deployed}/5 | 共 {_repo.Count} 将";
            if (_rosterSummaryPower != null) _rosterSummaryPower.text = $"总战力: {FormatWan(_repo.ComputeTotalRosterPower())}";
        }

        private void RenderRosterGrid()
        {
            if (_rosterGrid == null) return;
            _rosterGrid.Clear();

            // 为移动端 60fps 流畅渲染，每页展示当前兵种前 60 名高阶名将
            int renderLimit = Mathf.Min(_filteredList.Count, 60);
            for (int i = 0; i < renderLimit; i++)
            {
                _rosterGrid.Add(BuildGeneralCard(_filteredList[i]));
            }
        }

        private void OnRosterPointerDown(PointerDownEvent evt)
        {
            if (evt.button != 0 || _rosterScroll == null) return;
            _isDraggingRoster = true;
            _suppressNextCardClick = false;
            _dragStartY = evt.position.y;
            _dragStartScrollY = _rosterScroll.scrollOffset.y;
        }

        private void OnRosterPointerMove(PointerMoveEvent evt)
        {
            if (!_isDraggingRoster || _rosterScroll == null) return;
            float dy = evt.position.y - _dragStartY;
            if (Mathf.Abs(dy) > 8f)
            {
                _suppressNextCardClick = true;
                float targetY = Mathf.Max(0f, _dragStartScrollY - dy);
                _rosterScroll.scrollOffset = new Vector2(0f, targetY);
            }
        }

        private void OnRosterPointerUp(PointerUpEvent evt)
        {
            _isDraggingRoster = false;
        }

        private Button BuildGeneralCard(GeneralRecord g)
        {
            var card = new Button();
            card.AddToClassList("gen-card");
            card.clicked += () =>
            {
                if (_suppressNextCardClick)
                {
                    _suppressNextCardClick = false;
                    return;
                }
                OpenHeroDetail(g);
            };

            // 左侧：左右放大占满暗槽的通用名将头像占位符（后续按 general.Id 统一替换）+ 等级圆徽 + 底部资质压印
            var left = new VisualElement { pickingMode = PickingMode.Ignore };
            left.AddToClassList("gen-card-left");

            var avatarBox = new VisualElement { pickingMode = PickingMode.Ignore };
            avatarBox.AddToClassList("gen-avatar-box");

            var avatarImg = new VisualElement { pickingMode = PickingMode.Ignore };
            avatarImg.AddToClassList("gen-avatar-placeholder");
            var avatarFrame = new VisualElement { pickingMode = PickingMode.Ignore };
            avatarFrame.AddToClassList("gen-avatar-frame");
            var lvCircle = new Label(g.Level.ToString()) { pickingMode = PickingMode.Ignore };
            lvCircle.AddToClassList("gen-avatar-lv-circle");

            avatarBox.Add(avatarImg);
            avatarBox.Add(avatarFrame);
            avatarBox.Add(lvCircle);

            var aptLabel = new Label($"资质 {g.Aptitude}") { pickingMode = PickingMode.Ignore };
            aptLabel.AddToClassList("gen-card-aptitude");

            left.Add(avatarBox);
            left.Add(aptLabel);
            card.Add(left);

            // 斜切角精致 3D 兵种武器浮雕图标
            var notchIcon = new VisualElement { pickingMode = PickingMode.Ignore };
            notchIcon.AddToClassList("gen-card-notch-icon");
            notchIcon.AddToClassList(GetTroopIconClass(g.Troop));
            card.Add(notchIcon);

            // 右侧：极简暗调金属铭牌 + 5 颗进阶星（已按需求移除品质与本体碎片文本行）
            var right = new VisualElement { pickingMode = PickingMode.Ignore };
            right.AddToClassList("gen-card-right");

            var nameRibbon = new VisualElement { pickingMode = PickingMode.Ignore };
            nameRibbon.AddToClassList("gen-card-name-ribbon");
            if (g.Quality == "gold") nameRibbon.AddToClassList("gen-ribbon-gold");
            else if (g.Quality == "red") nameRibbon.AddToClassList("gen-ribbon-red");
            string displayTitle = g.Cultivation > 0 ? $"{g.DisplayName} +{g.Cultivation}" : g.DisplayName;
            var nameLabel = new Label(displayTitle) { pickingMode = PickingMode.Ignore };
            nameLabel.AddToClassList("gen-card-name");
            nameRibbon.Add(nameLabel);
            right.Add(nameRibbon);

            // 5 颗进阶星
            var starRow = new VisualElement { pickingMode = PickingMode.Ignore };
            starRow.AddToClassList("gen-star-row");
            for (int s = 1; s <= 5; s++)
            {
                var star = new VisualElement { pickingMode = PickingMode.Ignore };
                star.AddToClassList("gen-star-icon");
                star.AddToClassList(s <= g.StarLevel ? "gen-star-on" : "gen-star-off");
                starRow.Add(star);
            }
            right.Add(starRow);

            card.Add(right);

            if (g.CanStarUp)
            {
                var dot = new VisualElement { pickingMode = PickingMode.Ignore };
                dot.AddToClassList("gen-card-red-dot");
                card.Add(dot);
            }

            return card;
        }

        private void RefreshDetailView()
        {
            var g = _selectedGeneral;
            if (g == null) return;

            if (_detailHeroPortrait != null)
            {
                _detailHeroPortrait.RemoveFromClassList("gen-portrait-spear");
                _detailHeroPortrait.RemoveFromClassList("gen-portrait-shield");
                _detailHeroPortrait.RemoveFromClassList("gen-portrait-cav");
                _detailHeroPortrait.RemoveFromClassList("gen-portrait-archer");
                _detailHeroPortrait.AddToClassList(GetPortraitClass(g.Troop));
            }

            if (_detailQualityBadge != null) _detailQualityBadge.text = g.QualityLabel;
            if (_detailNameLabel != null) _detailNameLabel.text = g.DisplayName;
            if (_detailTroopChip != null) _detailTroopChip.text = g.TroopLabel;
            if (_detailFactionChip != null) _detailFactionChip.text = $"{g.FactionLabel}阵营";
            if (_detailPowerLabel != null) _detailPowerLabel.text = $"单将战力: {FormatWan(g.CombatPower)}";
            if (_detailCultLabel != null) _detailCultLabel.text = $"觉醒 {g.Cultivation}/{g.MaxCultivation}阶  神兵 +{g.WeaponLevel}";
            if (_equipWeaponSlotName != null) _equipWeaponSlotName.text = g.WeaponName;

            // 属性页
            if (_statsLvLabel != null) _statsLvLabel.text = $"等级 Lv.{g.Level} / {g.MaxLevel}";
            if (_statsAptLabel != null) _statsAptLabel.text = $"资质 {g.Aptitude}";
            if (_statsLvBarFill != null)
            {
                float pct = Mathf.Clamp(g.Level / (float)Math.Max(1, g.MaxLevel) * 100f, 4f, 100f);
                _statsLvBarFill.style.width = Length.Percent(pct);
            }
            if (_statHpVal != null) _statHpVal.text = g.CurrentHp.ToString("N0");
            if (_statAtkVal != null) _statAtkVal.text = g.CurrentAtk.ToString("N0");
            if (_statDefVal != null) _statDefVal.text = g.CurrentDef.ToString("N0");
            if (_statSpdVal != null) _statSpdVal.text = g.CurrentSpd.ToString("N0");
            if (_statsPreviewPassive != null) _statsPreviewPassive.text = $"被动技: {g.PassiveName}";
            if (_statsPreviewUlt != null) _statsPreviewUlt.text = $"必杀技: {g.UltName} ({Mathf.RoundToInt(g.UltRatioLv1 * 100)}% - {Mathf.RoundToInt(g.UltRatioMax * 100)}%)";
            if (_statsUpgradeCost != null) _statsUpgradeCost.text = $"下次升级消耗铜钱: {g.NextLevelCopperCost:N0}";
            if (_btnDeployToggle != null) _btnDeployToggle.text = g.Deployed ? "撤下阵位" : "派遣上阵";

            // 技能页
            if (_skillPassiveName != null) _skillPassiveName.text = g.PassiveName;
            if (_skillPassiveDesc != null) _skillPassiveDesc.text = $"{g.TroopLabel}专属军阵被动，随武将觉醒阶数持续提升攻防与统帅抗性，当前生效加成 +{g.Cultivation * 4}%。";
            if (_skillUltName != null) _skillUltName.text = g.UltName;
            if (_skillUltDesc != null) _skillUltDesc.text = $"怒气蓄满施放强力绝技，造成 {Mathf.RoundToInt(g.UltRatioLv1 * 100)}% 至 {Mathf.RoundToInt(g.UltRatioMax * 100)}% 伤害并附带兵种克制压制效果。";

            // 觉醒页
            if (_awakenStageLabel != null) _awakenStageLabel.text = $"当前觉醒: {g.Cultivation} / {g.MaxCultivation} 阶";
            if (_awakenBonusDesc != null) _awakenBonusDesc.text = $"觉醒突破大幅放大生命、攻击、防御与技能威力。当前总属性放大约 {Mathf.RoundToInt((1f + g.Cultivation * (0.045f + g.QualityRank * 0.012f)) * 100)}%，下一阶继续跃升!";
            if (_awakenCostLabel != null) _awakenCostLabel.text = g.Cultivation < g.MaxCultivation
                ? $"突破消耗铜钱: {g.NextCultivationCopperCost:N0}"
                : "已突破至满阶巅峰";

            // 神兵页
            if (_weaponNameLabel != null) _weaponNameLabel.text = g.WeaponName;
            if (_weaponLevelLabel != null) _weaponLevelLabel.text = $"锻造阶级: +{g.WeaponLevel} / 10";
            if (_weaponBonusDesc != null) _weaponBonusDesc.text = $"{g.DisplayName} 专属神兵，当前提供全基础四维 +{g.WeaponLevel * 3.5f:0.0}% 及额外战力 +{g.WeaponLevel * 3200:N0}。";
            if (_weaponCostLabel != null) _weaponCostLabel.text = g.WeaponLevel < 10
                ? $"锻造消耗铜钱: {g.NextWeaponCopperCost:N0}"
                : "专属神兵已达满级";
        }

        private static string GetTroopIconClass(string troop)
        {
            return troop switch
            {
                "spear" => "gen-troop-ic-spear",
                "shield" => "gen-troop-ic-shield",
                "cav" => "gen-troop-ic-cav",
                "archer" => "gen-troop-ic-archer",
                _ => "gen-troop-ic-all"
            };
        }

        private static string GetPortraitClass(string troop)
        {
            return troop switch
            {
                "spear" => "gen-portrait-spear",
                "shield" => "gen-portrait-shield",
                "cav" => "gen-portrait-cav",
                "archer" => "gen-portrait-archer",
                _ => "gen-portrait-spear"
            };
        }

        private static string FormatWan(long value)
        {
            if (value >= 100000000L) return $"{value / 100000000.0:0.00}亿";
            if (value >= 10000L) return $"{value / 10000.0:0.0}万";
            return value.ToString("N0");
        }

        private static void BindClick(Button btn, Action handler)
        {
            if (btn != null && handler != null) btn.clicked += handler;
        }

        private static void SetVisible(VisualElement el, bool visible)
        {
            if (el == null) return;
            if (visible) el.RemoveFromClassList(HiddenClass);
            else el.AddToClassList(HiddenClass);
        }

        private static void SetClass(VisualElement el, string className, bool on)
        {
            if (el == null) return;
            if (on) el.AddToClassList(className);
            else el.RemoveFromClassList(className);
        }
    }
}
