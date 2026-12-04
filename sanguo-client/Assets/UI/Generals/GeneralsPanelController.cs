using System;
using System.Collections.Generic;
using System.IO;
using System.Text;
using Newtonsoft.Json.Linq;
using Sanguo.Domains.Formation;
using Sanguo.Domains.Growth;
using Sanguo.UI.Growth.Hero;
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
        // 右翼 5 枚（高频主力）
        Stats,      // 养成（等级 + 技能一键升级 + 本体碎片升星 三合一）
        Gear,       // 战装（自带四件套 36 阶×10 级 + 唯一自由锦囊 二合一）
        Potential,  // 潜力（资质潜力 20 级训练）
        Talent,     // 天赋（三分支天赋树）
        Bond,       // 羁绊（双将羁绊）

        // 左翼 5 枚（深度进阶与重生）
        Awaken,     // 进阶（神将 18 阶 + 觉醒 15 阶）
        Jade,       // 灵玉（自带 36 阶×10 级）
        Weapon,     // 神器（自带 36 阶×10 级）
        Seal,       // 将印（自带 36 阶×10 级）
        Rebirth     // 重生（100% 返材料，仅拆回锦囊）
    }

    /// <summary>
    /// 原创三国两层武将系统控制器（严格铺设在永久常驻顶部横栏正下方）：
    /// - 第 1 层（武将库）：左侧 5 枚 3D 台阶耳形纯兵种书签 + 居中暗调柔焦双列斜切卡片（无滚动条、支持滚轮/拖拽/触屏上下滑动）；
    /// - 第 2 层（武将养成详情）：居中双栏 3D 暗古铜大框（左固定名将档案卡 + 右动态养成主区）+ 左右对称 5+5 双翼书签 + 左右切将大箭头；
    /// - 严格遵循 v3.7 规则：四件套/灵玉/神器/将印均为武将天生自带、最高 36 阶×10 级（360 级）外观随阶演进；仅自由锦囊为收集与自由装卸位。
    /// </summary>
    public sealed partial class GeneralsPanelController
    {
        private const string HiddenClass = "sg-hidden";
        private const string TroopActiveClass = "gen-troop-btn-active";
        private const string WingActiveLeftClass = "gen-d2-wing-active-left";
        private const string WingActiveRightClass = "gen-d2-wing-active-right";
        private const string OnlineGrowthNotice = "此养成页正在接入正式服。";

        private static readonly string[] GearSlotNames = { "武器", "头盔", "铠甲", "战靴" };
        private static readonly string[] GearSlotStatNames = { "攻击", "血量", "防御", "速度" };
        private static readonly string[] GearSlotIconClasses =
        {
            "gen-d2-ic-gear-weapon", "gen-d2-ic-gear-helm", "gen-d2-ic-gear-armor", "gen-d2-ic-gear-boots"
        };
        private static readonly (int Id, string Name, string Quality, string QualityCls, int Stars, int Qty, string Desc)[] CollectibleStratagems =
        {
            (101, "先声夺人", "传说", "gen-d2-strat-q-red",    5, 1, "开场获得额外怒气 +180，首回合攻速 +22%"),
            (102, "轻骑劫粮", "传说", "gen-d2-strat-q-red",    4, 1, "攻打粮仓与渡口时伤害 +28%，行军加速 +15%"),
            (104, "背水一战", "传说", "gen-d2-strat-q-red",    5, 1, "生命低于 45% 时触发 30% 护盾并吸血 +18%"),
            (105, "以逸待劳", "传说", "gen-d2-strat-q-red",    3, 1, "驻守城池时全队最终减伤 +16%，每回合回血 8%"),
            (106, "火烧连营", "传说", "gen-d2-strat-q-red",    5, 1, "大招命中附加 2 回合灼烧，每回合造成 45% 攻击真伤"),
            (107, "奇门遁甲", "史诗", "gen-d2-strat-q-orange", 4, 1, "开场闪避 +18%，闪避成功后回复 80 点怒气"),
            (108, "十面埋伏", "史诗", "gen-d2-strat-q-orange", 4, 1, "敌方兵力低于 50% 时斩杀伤害 +24%，无视部分护盾"),
            (109, "暗度陈仓", "史诗", "gen-d2-strat-q-orange", 3, 1, "首回合免控并突袭后排，破甲穿透额外 +16%"),
            (103, "急行千里", "史诗", "gen-d2-strat-q-orange", 4, 1, "沙盘行军速度 +25%，首次交锋破甲 +12%"),
            (110, "草船借箭", "精良", "gen-d2-strat-q-purple", 3, 1, "受到弓兵与技能伤害降低 18%，受击反补 30 怒气"),
            (111, "铁索连环", "精良", "gen-d2-strat-q-purple", 3, 1, "普攻有 35% 概率溅射相邻目标，传递 25% 伤害"),
            (112, "固若金汤", "精良", "gen-d2-strat-q-purple", 2, 1, "全军初始防御 +14%，受到暴击伤害降低 20%")
        };
        private static readonly string[] GemStreams =
        {
            "赤玉-主攻", "翡翠-主血", "蓝宝石-主防", "曜石-暴击", "寒铁-格挡", "紫晶-技伤"
        };
        private static readonly (string Id, string Name, string Desc)[] SealKinds =
        {
            ("vajra", "金刚印", "个人控制抵抗 + 全队抗暴光环"),
            ("tiger", "伏虎符", "个人破甲抵抗 + 全队防御光环"),
            ("jade",  "青玉印", "个人技伤减免 + 全队生命光环")
        };

        private readonly VisualElement _root;
        private readonly GeneralRosterRepository _repo;
        private readonly Action<long, long, string> _onGrowthApplied;
        private readonly Action<string> _onToast;
        private readonly Action _onNavigationChanged;
        private readonly Action<HeroUpgradeIntent> _onOnlineGrowthAction;
        private readonly Action<int> _onOnlineUnlockGeneral;
        private Button _passiveUpgradeButton, _ultimateUpgradeButton;
        private Button _divineUpgradeButton, _awakenUpgradeButton, _weaponUpgradeButton, _weaponStageUpgradeButton;
        private int _onlineServerDay;
        private readonly Action<GeneralRecord> _onOnlineHeroDetailOpened;
        private readonly HashSet<int> _serverProgress = new HashSet<int>();
        private readonly List<Button> _previewActionButtons = new List<Button>();
        private HashSet<int> _onlineOwned;
        private int _onlineAccountLevel;
        private bool _onlineRosterLoading;
        private bool _onlineUnlockPending;
        private int _cachedUnlockRequiredShards;
        private long[] _cachedLevelExpBookCosts;
        private bool _levelExpBookCostsLoaded;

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
        private ScrollView _rosterScroll;
        private VisualElement _rosterGrid;
        private bool _isDraggingRoster;
        private bool _suppressNextCardClick;
        private float _dragStartY;
        private float _dragStartScrollY;

        // 第 2 层：左侧固定名将档案卡
        private VisualElement _detailHeroPortrait;
        private GeneralPortraitView _generalPortraitView;
        private Label _detailFactionBadge;
        private VisualElement _detailStarCol;
        private Label _detailAptNum;
        private Label _detailNameVertical;
        private Label _detailPowerLabel;
        private Label _cardStatAtk;
        private Label _cardStatDef;
        private Label _cardStatHp;
        private Label _cardStatSpd;
        private Button _btnDeployToggle;

        // 第 2 层：右栏主头与 10 枚（5+5）双翼书签
        private Label _detailPaneTitle;
        private readonly Dictionary<GeneralDetailTab, (Button Btn, bool IsLeft)> _wingTabs =
            new Dictionary<GeneralDetailTab, (Button, bool)>();

        private VisualElement _paneStats;
        private VisualElement _paneAwaken;
        private VisualElement _paneWeapon;
        private VisualElement _paneDynamic;
        private Label _onlineGrowthNoticeLabel;
        private VisualElement _gearView;
        private GeneralRecord _gearViewGeneral;
        private (int Weapon, int Helm, int Armor, int Boots, int Jade, string JadeStream, int StratagemId, string StratagemName) _gearViewProgress;

        // 「养成」三合一默认页字段（单钮直点升级 + 技能 + 升星）
        private Label _statsLvLabel;
        private VisualElement _statsLvBarFill;
        private Label _statsExpBookCost;
        private Label _statsNextPowerHint;
        private Label _statsLevelUpBtnText;
        private Button _statsLevelUpButton;
        private Label _skillPassiveLvBadge;
        private Label _skillUltLvBadge;
        private Label _skillPassivePlusBadge;
        private Label _skillUltPlusBadge;
        private Label _skillPassiveTitle;
        private Label _skillUltTitle;
        private Label _skillPassiveSub;
        private Label _skillUltSub;
        private Label _skillCostHint;
        private VisualElement _starBarFill;
        private Label _starBarStatusText;
        private Button _btnGeneralStarUp;

        // 横屏自由锦囊网格弹窗 & 战装36阶演进浮层
        private VisualElement _stratagemModal;
        private ScrollView _stratagemModalScroll;
        private VisualElement _stratagemModalGrid;
        private Label _stratagemPreviewTitle;
        private Label _stratagemPreviewDesc;
        private Button _btnStratagemUnequip;
        private Button _btnStratagemConfirm;
        private int _previewStratagemId = 101;

        private VisualElement _gearEvoModal;
        private Label _gearEvoModalTitle;
        private VisualElement _gearEvoModalBody;

        private VisualElement _heroInfoModal;
        private Label _heroInfoModalTitle;
        private VisualElement _heroInfoLeftCol;
        private ScrollView _heroInfoRightScroll;
        private VisualElement _heroInfoRightCol;
        private GeneralRecord _heroInfoGeneral;
        private bool _heroInfoOpen;

        // 「进阶」页字段
        private Label _divineStageLabel;
        private VisualElement _divineBarFill;
        private Label _divineBonusDesc;
        private Label _awakenStageLabel;
        private Label _awakenNextStageLabel;
        private Label _awakenCurBonusLabel;
        private Label _awakenNextBonusLabel;
        private VisualElement _awakenBarFill;
        private Label _awakenCostLabel;

        // 「神器」页字段
        private Label _weaponNameLabel;
        private Label _weaponCurStageText;
        private Label _weaponNextStageText;
        private VisualElement _weaponEvoBarFill;
        private Label _weaponLevelLabel;
        private Label _weaponCostLabel;

        private GeneralsViewLayer _currentLayer = GeneralsViewLayer.Closed;
        private GeneralTroopFilter _activeFilter = GeneralTroopFilter.All;
        private GeneralDetailTab _activeDetailTab = GeneralDetailTab.Stats;
        private int _selectedGearSlot;
        private int _gearSubTab; // 0:强化 1:精炼 2:洗练
        private bool _onlineUpgradePending;
        private List<GeneralRecord> _filteredList = new List<GeneralRecord>();
        private GeneralRecord _selectedGeneral;

        public bool IsOpen => _currentLayer != GeneralsViewLayer.Closed;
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
            Action onNavigationChanged,
            Action<HeroUpgradeIntent> onOnlineGrowthAction = null,
            Action<GeneralRecord> onOnlineHeroDetailOpened = null,
            Action<int> onOnlineUnlockGeneral = null)
        {
            _root = root;
            _repo = repository ?? GeneralRosterRepository.LoadDefault();
            _onGrowthApplied = onGrowthApplied;
            _onToast = onToast;
            _onNavigationChanged = onNavigationChanged;
            _onOnlineGrowthAction = onOnlineGrowthAction;
            _onOnlineHeroDetailOpened = onOnlineHeroDetailOpened;
            _onOnlineUnlockGeneral = onOnlineUnlockGeneral;

            BindElements();
            RefreshTroopCounts();
        }

        public void SetOnlineOwned(IReadOnlyList<OwnedGeneral> owned)
        {
            bool resetProgress = owned == null || _onlineOwned == null;
            if (resetProgress)
            {
                _serverProgress.Clear();
                _onlineAccountLevel = 0;
                _onlineServerDay = 0;
                _gearView?.RemoveFromHierarchy();
                _gearView = null;
                _gearViewGeneral = null;
                _heroInfoLeftCol?.Clear();
                _heroInfoRightCol?.Clear();
            }
            _heroInfoGeneral = null;
            _onlineRosterLoading = owned == null;
            _onlineOwned = new HashSet<int>();
            if (owned != null)
            {
                foreach (var entry in owned)
                {
                    if (entry == null || entry.GeneralId <= 0) continue;
                    _onlineOwned.Add(entry.GeneralId);
                    var target = FindGeneral(entry.GeneralId);
                    if (target != null) target.StarLevel = Math.Clamp(entry.Stars, 1, 5);
                }
            }
            _serverProgress.RemoveWhere(id => !_onlineOwned.Contains(id));
            foreach (var button in _previewActionButtons) button.SetEnabled(false);
            CloseHeroInfoModal();
            CloseGearEvoModal();
            CloseStratagemModal();
            if (_currentLayer == GeneralsViewLayer.HeroDetail)
            {
                if (_selectedGeneral == null || !_onlineOwned.Contains(_selectedGeneral.Id))
                {
                    _selectedGeneral = null;
                    OpenRosterLayer();
                    return;
                }
                SelectDetailTab(_activeDetailTab);
                RefreshDetailView();
            }
            SelectTroopFilter(_activeFilter);
        }

        public void ApplyServerHeroProgress(HeroGrowth hero, int accountLevel, int serverDay = 0)
        {
            if (hero == null || hero.Level < 1 || _onlineOwned == null || !_onlineOwned.Contains(hero.GeneralId)) return;
            var target = FindGeneral(hero.GeneralId);
            if (target == null) return;
            bool accountLevelChanged = accountLevel > 0 && accountLevel != _onlineAccountLevel;
            if (accountLevel > 0) _onlineAccountLevel = accountLevel;
            if (serverDay > 0) _onlineServerDay = serverDay;
            bool firstSnapshot = _serverProgress.Add(hero.GeneralId);
            int stars = hero.Stars > 0 ? hero.Stars : target.StarLevel;
            if (_heroInfoGeneral == target &&
                (firstSnapshot || target.Level != hero.Level || target.StarLevel != stars || target.Cultivation != hero.Awakening))
                _heroInfoGeneral = null;
            target.Level = hero.Level;
            target.Cultivation = hero.Awakening;
            target.DivineRank = hero.Divine;
            target.PotentialLevel = hero.Potential;
            target.WeaponLevel = hero.WeaponRank;
            target.SealRank = hero.SealRank;
            if (!string.IsNullOrEmpty(hero.SealId)) target.SealKind = hero.SealId;
            for (int i = 0; i < FormalEquipmentSlots.Length; i++)
                target.GearEnhance[i] = hero.Equipment.TryGetValue(FormalEquipmentSlots[i], out var item) ? item.Enhance : 0;
            target.StarLevel = stars;
            target.PassiveLevel = Math.Max(1, hero.PassiveLevel);
            target.UltimateLevel = Math.Max(1, hero.UltimateLevel);
            if (_currentLayer == GeneralsViewLayer.HeroDetail && (_selectedGeneral == target || accountLevelChanged))
                RefreshDetailView(growthChanged: false);
            else if (_currentLayer == GeneralsViewLayer.RosterList)
                RenderRosterGrid();
        }

        private GeneralRecord FindGeneral(int generalId)
        {
            foreach (var general in _repo.All)
                if (general.Id == generalId) return general;
            return null;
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
            _rosterScroll = _root.Q<ScrollView>("generalsRosterScroll");
            _rosterGrid = _root.Q<VisualElement>("generalsRosterGrid");

            if (_rosterScroll != null)
            {
                _rosterScroll.mode = ScrollViewMode.Vertical;
                _rosterScroll.verticalScrollerVisibility = ScrollerVisibility.Hidden;
                _rosterScroll.horizontalScrollerVisibility = ScrollerVisibility.Hidden;
                UiScrollDragHelper.Attach(_rosterScroll, 320f);
            }

            BindClick(_btnTroopAll, () => SelectTroopFilter(GeneralTroopFilter.All));
            BindClick(_btnTroopSpear, () => SelectTroopFilter(GeneralTroopFilter.Spear));
            BindClick(_btnTroopShield, () => SelectTroopFilter(GeneralTroopFilter.Shield));
            BindClick(_btnTroopCav, () => SelectTroopFilter(GeneralTroopFilter.Cavalry));
            BindClick(_btnTroopArcher, () => SelectTroopFilter(GeneralTroopFilter.Archer));

            // 第 2 层：固定名将档案卡
            _detailHeroPortrait = _root.Q<VisualElement>("detailHeroPortrait");
            _detailFactionBadge = _root.Q<Label>("detailFactionBadge");
            _detailStarCol = _root.Q<VisualElement>("detailStarCol");
            _detailAptNum = _root.Q<Label>("detailAptNum");
            _detailNameVertical = _root.Q<Label>("detailNameVertical");
            _detailPowerLabel = _root.Q<Label>("detailPowerLabel");
            _cardStatAtk = _root.Q<Label>("cardStatAtk");
            _cardStatDef = _root.Q<Label>("cardStatDef");
            _cardStatHp = _root.Q<Label>("cardStatHp");
            _cardStatSpd = _root.Q<Label>("cardStatSpd");
            _btnDeployToggle = _root.Q<Button>("btnGeneralDeploy");

            BindClick(_root.Q<Button>("detailPrevHeroBtn"), () => StepHero(-1));
            BindClick(_root.Q<Button>("detailNextHeroBtn"), () => StepHero(1));
            BindClick(_root.Q<Button>("btnHeroPortraitInspect"), OpenHeroInfoModal);
            BindPreviewAction(_btnDeployToggle, ToggleDeploySelected);
            BindClick(_root.Q<Button>("detailHelpBtn"), () =>
                _onToast?.Invoke("四件套/灵玉/神器/将印均为武将天生自带（最高36阶10级，外观随阶演进）；仅自由锦囊需收集装卸"));

            // 第 2 层：右栏主头与 10 枚（5+5）左右对称双翼书签
            _detailPaneTitle = _root.Q<Label>("detailPaneTitle");
            RegisterWingTab(GeneralDetailTab.Stats, "detailTabStats", false);
            RegisterWingTab(GeneralDetailTab.Gear, "detailTabGear", false);
            RegisterWingTab(GeneralDetailTab.Potential, "detailTabPotential", false);
            RegisterWingTab(GeneralDetailTab.Talent, "detailTabTalent", false);
            RegisterWingTab(GeneralDetailTab.Bond, "detailTabBond", false);

            RegisterWingTab(GeneralDetailTab.Awaken, "detailTabAwaken", true);
            RegisterWingTab(GeneralDetailTab.Jade, "detailTabJade", true);
            RegisterWingTab(GeneralDetailTab.Weapon, "detailTabWeapon", true);
            RegisterWingTab(GeneralDetailTab.Seal, "detailTabSeal", true);
            RegisterWingTab(GeneralDetailTab.Rebirth, "detailTabRebirth", true);

            _paneStats = _root.Q<VisualElement>("detailPaneStats");
            _paneAwaken = _root.Q<VisualElement>("detailPaneAwaken");
            _paneWeapon = _root.Q<VisualElement>("detailPaneWeapon");
            _paneDynamic = _root.Q<VisualElement>("detailPaneDynamic");

            // 养成三合一默认页（单按钮消耗经验书升级 + 技能 + 升星）
            _statsLvLabel = _root.Q<Label>("statsLvLabel");
            _statsLvBarFill = _root.Q<VisualElement>("statsLvBarFill");
            _statsExpBookCost = _root.Q<Label>("statsExpBookCost");
            _statsNextPowerHint = _root.Q<Label>("statsNextPowerHint");
            _statsLevelUpBtnText = _root.Q<Label>("statsLevelUpBtnText");
            _statsLevelUpButton = _root.Q<Button>("btnGeneralLevelUp1");
            _skillPassiveLvBadge = _root.Q<Label>("skillPassiveLvBadge");
            _skillUltLvBadge = _root.Q<Label>("skillUltLvBadge");
            _skillPassivePlusBadge = _root.Q<Label>("skillPassivePlusBadge");
            _skillUltPlusBadge = _root.Q<Label>("skillUltPlusBadge");
            _skillPassiveTitle = _root.Q<Label>("skillPassiveTitle");
            _skillUltTitle = _root.Q<Label>("skillUltTitle");
            _skillPassiveSub = _root.Q<Label>("skillPassiveSub");
            _skillUltSub = _root.Q<Label>("skillUltSub");
            _skillCostHint = _root.Q<Label>("skillCostHint");
            _starBarFill = _root.Q<VisualElement>("starBarFill");
            _starBarStatusText = _root.Q<Label>("starBarStatusText");
            _btnGeneralStarUp = _root.Q<Button>("btnGeneralStarUp");

            BindClick(_statsLevelUpButton, () => ApplyLevelUp(1));
            _passiveUpgradeButton = _root.Q<Button>("btnUpgradePassiveSkill");
            _ultimateUpgradeButton = _root.Q<Button>("btnUpgradeUltSkill");
            BindClick(_passiveUpgradeButton, ApplyUpgradePassiveSkill);
            BindClick(_ultimateUpgradeButton, ApplyUpgradeUltSkill);
            BindPreviewAction(_root.Q<Button>("btnOneKeySkillUpgrade"), ApplyOneKeySkillUpgrade);
            BindClick(_btnGeneralStarUp, ApplyStarUp);

            // 横屏自由锦囊网格弹窗 & 战装36阶演进浮层
            _stratagemModal = _root.Q<VisualElement>("detailStratagemModal");
            _stratagemModalScroll = _root.Q<ScrollView>("stratagemModalScroll");
            UiScrollDragHelper.Attach(_stratagemModalScroll);
            _stratagemModalGrid = _root.Q<VisualElement>("stratagemModalGrid");
            _stratagemPreviewTitle = _root.Q<Label>("stratagemPreviewTitle");
            _stratagemPreviewDesc = _root.Q<Label>("stratagemPreviewDesc");
            _btnStratagemUnequip = _root.Q<Button>("btnStratagemUnequip");
            _btnStratagemConfirm = _root.Q<Button>("btnStratagemConfirm");
            if (_stratagemModalScroll != null)
            {
                _stratagemModalScroll.verticalScrollerVisibility = ScrollerVisibility.Hidden;
                _stratagemModalScroll.horizontalScrollerVisibility = ScrollerVisibility.Hidden;
            }
            BindClick(_root.Q<Button>("btnCloseStratagemModal"), CloseStratagemModal);
            BindClick(_btnStratagemUnequip, ApplyUnequipCurrentStratagem);
            BindClick(_btnStratagemConfirm, ApplyConfirmSelectedStratagem);

            _gearEvoModal = _root.Q<VisualElement>("detailGearEvoModal");
            _gearEvoModalTitle = _root.Q<Label>("gearEvoModalTitle");
            _gearEvoModalBody = _root.Q<VisualElement>("gearEvoModalBody");
            BindClick(_root.Q<Button>("btnCloseGearEvoModal"), CloseGearEvoModal);

            _heroInfoModal = _root.Q<VisualElement>("detailHeroInfoModal");
            _heroInfoModalTitle = _root.Q<Label>("heroInfoModalTitle");
            _heroInfoLeftCol = _root.Q<VisualElement>("heroInfoLeftCol");
            _heroInfoRightScroll = _root.Q<ScrollView>("heroInfoRightScroll");
            UiScrollDragHelper.Attach(_heroInfoRightScroll);
            _heroInfoRightCol = _root.Q<VisualElement>("heroInfoRightCol");
            if (_heroInfoRightScroll != null)
            {
                _heroInfoRightScroll.verticalScrollerVisibility = ScrollerVisibility.Hidden;
                _heroInfoRightScroll.horizontalScrollerVisibility = ScrollerVisibility.Hidden;
            }
            BindClick(_root.Q<Button>("btnCloseHeroInfoModal"), CloseHeroInfoModal);

            // 进阶页（图 6 左右觉醒对比 + 神将突破）
            _divineStageLabel = _root.Q<Label>("divineStageLabel");
            _divineBarFill = _root.Q<VisualElement>("divineBarFill");
            _divineBonusDesc = _root.Q<Label>("divineBonusDesc");
            _awakenStageLabel = _root.Q<Label>("awakenStageLabel");
            _awakenNextStageLabel = _root.Q<Label>("awakenNextStageLabel");
            _awakenCurBonusLabel = _root.Q<Label>("awakenCurBonusLabel");
            _awakenNextBonusLabel = _root.Q<Label>("awakenNextBonusLabel");
            _awakenBarFill = _root.Q<VisualElement>("awakenBarFill");
            _awakenCostLabel = _root.Q<Label>("awakenCostLabel");
            _divineUpgradeButton = _root.Q<Button>("btnGeneralDivine");
            _awakenUpgradeButton = _root.Q<Button>("btnGeneralAwaken");
            BindClick(_divineUpgradeButton, ApplyDivineBreak);
            BindClick(_awakenUpgradeButton, ApplyAwaken);

            // 神器页
            _weaponNameLabel = _root.Q<Label>("weaponNameLabel");
            _weaponCurStageText = _root.Q<Label>("weaponCurStageText");
            _weaponNextStageText = _root.Q<Label>("weaponNextStageText");
            _weaponEvoBarFill = _root.Q<VisualElement>("weaponEvoBarFill");
            _weaponLevelLabel = _root.Q<Label>("weaponLevelLabel");
            _weaponCostLabel = _root.Q<Label>("weaponCostLabel");
            _weaponUpgradeButton = _root.Q<Button>("btnGeneralForgeWeapon");
            _weaponStageUpgradeButton = _root.Q<Button>("btnGeneralForgeWeaponStage");
            BindClick(_weaponUpgradeButton, () => ApplyForgeWeapon(1));
            BindClick(_weaponStageUpgradeButton, () => ApplyForgeWeapon(10));
        }

        private void RegisterWingTab(GeneralDetailTab tab, string elementName, bool isLeft)
        {
            var btn = _root.Q<Button>(elementName);
            _wingTabs[tab] = (btn, isLeft);
            BindClick(btn, () => SelectDetailTab(tab));
        }

        public void OpenRosterLayer()
        {
            _currentLayer = GeneralsViewLayer.RosterList;
            RefreshAwakeningStoneExchange();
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
                if (_filteredList.Count == 0) _filteredList = FilterRoster(_activeFilter);
                for (int i = 0; i < _filteredList.Count; i++)
                {
                    if (IsGeneralOwned(_filteredList[i]))
                    {
                        general = _filteredList[i];
                        break;
                    }
                }
                if (general == null) return;
            }
            if (!IsGeneralOwned(general)) return;

            _selectedGeneral = general;
            _currentLayer = GeneralsViewLayer.HeroDetail;
            SetVisible(_subPageHost, true);
            SetVisible(_layer1Roster, false);
            SetVisible(_layer2Detail, true);

            SelectDetailTab(GeneralDetailTab.Stats);
            RefreshDetailView(growthChanged: false);
            UiScrollDragHelper.AttachAllInSubtree(_layer2Detail);
            _onNavigationChanged?.Invoke();
            _onOnlineHeroDetailOpened?.Invoke(_selectedGeneral);
        }

        public bool HandleBackNavigation() => HandleBackButton();

        public bool HandleBackButton()
        {
            if (_heroInfoOpen)
            {
                CloseHeroInfoModal();
                return true;
            }
            if (_stratagemModal != null && !_stratagemModal.ClassListContains(HiddenClass))
            {
                CloseStratagemModal();
                return true;
            }
            if (_gearEvoModal != null && !_gearEvoModal.ClassListContains(HiddenClass))
            {
                CloseGearEvoModal();
                return true;
            }
            if (_currentLayer == GeneralsViewLayer.HeroDetail)
            {
                OpenRosterLayer();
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
            CloseHeroInfoModal();
            CloseStratagemModal();
            CloseGearEvoModal();
            _currentLayer = GeneralsViewLayer.Closed;
            RefreshAwakeningStoneExchange();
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
            _filteredList = FilterRoster(filter);
            RefreshTroopCounts();
            RenderRosterGrid();
            if (_rosterScroll != null) _rosterScroll.scrollOffset = Vector2.zero;
        }

        private List<GeneralRecord> FilterRoster(GeneralTroopFilter filter)
        {
            var roster = _repo.FilterByTroop(filter);
            if (_onlineOwned != null)
            {
                int required = GetUnlockRequiredShards();
                roster.Sort((a, b) =>
                {
                    bool aOwned = _onlineOwned.Contains(a.Id);
                    bool bOwned = _onlineOwned.Contains(b.Id);
                    if (aOwned != bOwned) return bOwned.CompareTo(aOwned);

                    if (!aOwned)
                    {
                        long aShards = GetOwnedShardCount(a);
                        long bShards = GetOwnedShardCount(b);
                        bool aReady = aShards >= required;
                        bool bReady = bShards >= required;
                        if (aReady != bReady) return bReady.CompareTo(aReady);
                        int shardCmp = bShards.CompareTo(aShards);
                        if (shardCmp != 0) return shardCmp;
                    }

                    int dep = b.Deployed.CompareTo(a.Deployed);
                    if (dep != 0) return dep;
                    int q = b.QualityRank.CompareTo(a.QualityRank);
                    if (q != 0) return q;
                    int lv = b.Level.CompareTo(a.Level);
                    if (lv != 0) return lv;
                    return a.Id.CompareTo(b.Id);
                });
            }
            return roster;
        }

        private bool IsGeneralOwned(GeneralRecord general) =>
            general != null && (_onlineOwned == null || _onlineOwned.Contains(general.Id));

        private int GetUnlockRequiredShards()
        {
            if (_cachedUnlockRequiredShards > 0) return _cachedUnlockRequiredShards;
            try
            {
                var token = _formalGrowthApp?.Config?.GetTable("hero_growth")?["stars"]?["unlock_same_hero_shards"];
                if (token != null)
                {
                    int val = (int)token;
                    if (val > 0)
                    {
                        _cachedUnlockRequiredShards = val;
                        return val;
                    }
                }
            }
            catch (Exception) { }
            return 100;
        }

        private long GetOwnedShardCount(GeneralRecord general)
        {
            if (general == null) return 0;
            if (_onlineOwned != null)
            {
                var inv = _formalGrowthApp?.Inventory?.Store?.Snapshot;
                return inv != null ? inv.QuantityOf($"general_shard_{general.Id}") : 0;
            }
            return general.OwnedShards;
        }

        internal void SetOnlineUnlockPending(bool pending)
        {
            _onlineUnlockPending = pending;
        }

        internal void RefreshInventoryVisuals()
        {
            if (_currentLayer == GeneralsViewLayer.RosterList)
            {
                _filteredList = FilterRoster(_activeFilter);
                RenderRosterGrid();
            }
            else if (_currentLayer == GeneralsViewLayer.HeroDetail && _selectedGeneral != null)
            {
                bool online = _onlineOwned != null;
                bool progressReady = !online || _serverProgress.Contains(_selectedGeneral.Id);
                RefreshLevelControls(_selectedGeneral, online, progressReady);
            }
        }

        public void SelectDetailTab(GeneralDetailTab tab)
        {
            _activeDetailTab = tab;
            foreach (var kv in _wingTabs)
            {
                bool active = kv.Key == tab;
                string activeCls = kv.Value.IsLeft ? WingActiveLeftClass : WingActiveRightClass;
                SetClass(kv.Value.Btn, activeCls, active);
            }

            if (_detailPaneTitle != null)
            {
                _detailPaneTitle.text = tab switch
                {
                    GeneralDetailTab.Stats => "武将养成",
                    GeneralDetailTab.Gear => _selectedGearSlot == 4 ? "战装与锦囊" : "战装与锦囊",
                    GeneralDetailTab.Potential => "资质潜力",
                    GeneralDetailTab.Talent => "武将天赋",
                    GeneralDetailTab.Bond => "武将羁绊",
                    GeneralDetailTab.Awaken => "神将觉醒",
                    GeneralDetailTab.Jade => "自带灵玉",
                    GeneralDetailTab.Weapon => "本命神器",
                    GeneralDetailTab.Seal => "自带将印",
                    GeneralDetailTab.Rebirth => "重生继承",
                    _ => "武将养成"
                };
            }

            bool isStaticStats = tab == GeneralDetailTab.Stats;
            bool isStaticAwaken = tab == GeneralDetailTab.Awaken;
            bool isStaticWeapon = tab == GeneralDetailTab.Weapon;
            bool isDynamic = !(isStaticStats || isStaticAwaken || isStaticWeapon);

            SetVisible(_paneStats, isStaticStats);
            SetVisible(_paneAwaken, isStaticAwaken);
            SetVisible(_paneWeapon, isStaticWeapon);
            SetVisible(_paneDynamic, isDynamic);
            RefreshAwakeningStoneExchange();

            if (isDynamic) RebuildDynamicTabPane();
            if (tab == GeneralDetailTab.Bond && _formalGrowthApp != null) RefreshFormalBondFormation();
        }

        public void SelectGearSlot(int slotIndex)
        {
            _selectedGearSlot = Mathf.Clamp(slotIndex, 0, 4);
            if (_activeDetailTab != GeneralDetailTab.Gear)
            {
                SelectDetailTab(GeneralDetailTab.Gear);
            }
            else
            {
                RebuildDynamicTabPane();
            }
        }

        private void StepHero(int delta)
        {
            if (_filteredList.Count == 0 || _selectedGeneral == null) return;
            var ownedList = new List<GeneralRecord>(_filteredList.Count);
            for (int i = 0; i < _filteredList.Count; i++)
            {
                if (IsGeneralOwned(_filteredList[i])) ownedList.Add(_filteredList[i]);
            }
            if (ownedList.Count == 0) return;
            int idx = ownedList.IndexOf(_selectedGeneral);
            if (idx < 0) idx = 0;
            _selectedGeneral = ownedList[(idx + delta + ownedList.Count) % ownedList.Count];
            RefreshDetailView(growthChanged: false);
            _onOnlineHeroDetailOpened?.Invoke(_selectedGeneral);
        }

        // ==================== 各类养成交互 ====================
        public void ApplyLevelUp(int steps)
        {
            if (_selectedGeneral == null) return;
            if (_onlineOwned != null)
            {
                int generalId = _selectedGeneral.Id;
                if (!_onlineOwned.Contains(generalId) || !_serverProgress.Contains(generalId) || _onlineAccountLevel <= 0) return;
                int remaining = LevelLimit(_selectedGeneral) - _selectedGeneral.Level;
                if (remaining <= 0)
                {
                    _onToast?.Invoke("武将等级已达到当前上限");
                    return;
                }
                if (TryGetOnlineCostShortage(1, _selectedGeneral.Level, out string shortage))
                {
                    _onToast?.Invoke(shortage);
                    return;
                }
                _onOnlineGrowthAction?.Invoke(new HeroUpgradeIntent(1, generalId, Math.Clamp(steps, 1, remaining)));
                return;
            }
            if (_repo.TryLevelUp(_selectedGeneral, steps, out long copperSpent, out long powerDelta))
            {
                RefreshDetailView();
                _onGrowthApplied?.Invoke(copperSpent, powerDelta, $"{_selectedGeneral.DisplayName} 升至 Lv.{_selectedGeneral.Level}");
            }
            else _onToast?.Invoke("该武将已达最高等级 Lv.200");
        }

        private int LevelLimit(GeneralRecord general) =>
            _onlineOwned == null ? general.MaxLevel : Math.Min(general.MaxLevel, _onlineAccountLevel);

        private bool HandleOnlineUpgrade(int moduleId, int steps = 1, string key = null)
        {
            if (_onlineOwned == null) return false;
            if (_formalGrowthPending || _onlineUpgradePending) return true;
            var hero = _selectedGeneral;
            if (hero != null && _onlineOwned.Contains(hero.Id) && _serverProgress.Contains(hero.Id))
            {
                int rank = moduleId switch
                {
                    2 => hero.DivineRank,
                    3 => hero.Cultivation,
                    4 => key == "ultimate" ? hero.UltimateLevel : hero.PassiveLevel,
                    11 => hero.WeaponLevel,
                    26 => hero.StarLevel,
                    _ => hero.Level
                };
                if (TryGetOnlineCostShortage(moduleId, rank, out string shortage, hero.Id))
                {
                    _onToast?.Invoke(shortage);
                    return true;
                }
                _onOnlineGrowthAction?.Invoke(new HeroUpgradeIntent(moduleId, hero.Id, steps, key));
            }
            return true;
        }

        private bool TryGetOnlineCostShortage(int moduleId, int currentRank, out string message, int generalId = 0)
        {
            message = null;
            var app = _formalGrowthApp;
            var inv = app?.Inventory?.Store?.Snapshot;
            if (app == null || inv == null) return false;

            try
            {
                if (moduleId == 26)
                {
                    var starRows = app.Config.GetTable("hero_growth")?["stars"]?["rank_rows"] as JArray;
                    if (starRows != null && currentRank >= 1 && currentRank < starRows.Count)
                    {
                        long need = (long?)starRows[currentRank]?["cost"] ?? 0;
                        string shardId = $"general_shard_{generalId}";
                        if (need > 0 && inv.QuantityOf(shardId) < need)
                        {
                            message = "本体碎片不足";
                            return true;
                        }
                    }
                    return false;
                }

                if (moduleId is 2 or 3)
                {
                    string keyName = moduleId == 2 ? "divine" : "awakening";
                    var rows = app.Config.GetTable("hero_growth")?[keyName]?["rank_rows"] as JArray;
                    if (rows != null && currentRank >= 0 && currentRank < rows.Count && rows[currentRank]?["cost"] is JArray costs)
                    {
                        return CheckCostArrayShortage(costs, inv, out message);
                    }
                    return false;
                }

                var table = FormalGrowthModuleTable(moduleId);
                if (table != null)
                {
                    var costs = FormalRankCosts(table, currentRank);
                    return CheckCostArrayShortage(costs, inv, out message);
                }
            }
            catch (Exception) { }
            return false;
        }

        private bool CheckCostArrayShortage(JArray costs, Sanguo.Domains.Inventory.InventorySnapshot inv, out string message)
        {
            message = null;
            if (costs == null || inv == null) return false;
            foreach (var cost in costs)
            {
                string itemId = (string)cost["item_id"];
                long need = (long?)cost["quantity"] ?? 0;
                if (string.IsNullOrEmpty(itemId) || need <= 0) continue;
                if (inv.QuantityOf(itemId) < need)
                {
                    string itemName = itemId == "expbook"
                        ? "经验书"
                        : (_formalGrowthApp.Config.Items.TryGetValue(itemId, out var cfg) && !string.IsNullOrEmpty(cfg.Name)
                            ? cfg.Name
                            : itemId);
                    message = $"{itemName}不足";
                    return true;
                }
            }
            return false;
        }

        internal void SetOnlineUpgradePending(bool pending)
        {
            if (_onlineUpgradePending == pending) return;
            _onlineUpgradePending = pending;
            _paneStats?.SetEnabled(!pending);
            _paneAwaken?.SetEnabled(!pending);
            _paneWeapon?.SetEnabled(!pending);
            RefreshAwakeningStoneExchange();
        }

        private void ApplyTrainPotential()
        {
            if (_selectedGeneral == null) return;
            if (_repo.TryTrainPotential(_selectedGeneral, out long copperSpent, out long powerDelta))
            {
                RefreshDetailView();
                _onGrowthApplied?.Invoke(copperSpent, powerDelta, $"{_selectedGeneral.DisplayName} 资质潜力提升至 {_selectedGeneral.PotentialLevel}/20");
            }
            else _onToast?.Invoke("资质潜力已训练至满级 20/20");
        }

        private void ApplyUpgradePassiveSkill()
        {
            if (HandleOnlineUpgrade(4, key: "passive")) return;
            var g = _selectedGeneral;
            if (g == null) return;
            if (g.PassiveLevel < 15)
            {
                g.PassiveLevel++;
                RefreshDetailView();
                _onGrowthApplied?.Invoke(18000, 14000, $"被动技【{g.PassiveName}】升至 Lv.{g.PassiveLevel}");
            }
            else _onToast?.Invoke("被动技已满 Lv.15");
        }

        private void ApplyUpgradeUltSkill()
        {
            if (HandleOnlineUpgrade(4, key: "ultimate")) return;
            var g = _selectedGeneral;
            if (g == null) return;
            if (g.UltimateLevel < 15)
            {
                g.UltimateLevel++;
                RefreshDetailView();
                _onGrowthApplied?.Invoke(22000, 19500, $"专属大招【{g.UltName}】升至 Lv.{g.UltimateLevel}");
            }
            else _onToast?.Invoke("专属大招已满 Lv.15");
        }

        private void ApplyOneKeySkillUpgrade()
        {
            var g = _selectedGeneral;
            if (g == null) return;
            long copper = 0;
            long power = 0;
            bool upgraded = false;
            if (g.PassiveLevel < 15)
            {
                g.PassiveLevel++;
                copper += 18000;
                power += 14000;
                upgraded = true;
            }
            if (g.UltimateLevel < 15)
            {
                g.UltimateLevel++;
                copper += 22000;
                power += 19500;
                upgraded = true;
            }
            if (upgraded)
            {
                RefreshDetailView();
                _onGrowthApplied?.Invoke(copper, power, $"{g.DisplayName} 技能一键升级：被动 Lv.{g.PassiveLevel} / 大招 Lv.{g.UltimateLevel}");
            }
            else _onToast?.Invoke("被动与专属大招均已满 Lv.15");
        }

        private void ApplyStarUp()
        {
            if (HandleOnlineUpgrade(26)) return;
            var g = _selectedGeneral;
            if (g == null) return;
            if (_repo.TryStarUp(g, out long dp))
            {
                RefreshDetailView();
                _onGrowthApplied?.Invoke(0, dp, $"{g.DisplayName} 本体碎片升至 {g.StarLevel} 星！");
            }
            else _onToast?.Invoke(g.StarLevel >= 5 ? "该武将星级已满 (5/5星)" : $"同名本体碎片不足 ({g.OwnedShards}/{g.ShardsForNextStar})");
        }

        private void ApplyDivineBreak()
        {
            if (HandleOnlineUpgrade(2)) return;
            if (_selectedGeneral == null) return;
            if (_repo.TryDivineBreak(_selectedGeneral, out long copperSpent, out long powerDelta))
            {
                RefreshDetailView();
                _onGrowthApplied?.Invoke(copperSpent, powerDelta, $"{_selectedGeneral.DisplayName} 神将突破至 {_selectedGeneral.DivineRank}/18 阶");
            }
            else _onToast?.Invoke("神将突破已达最高 18 阶");
        }

        public void ApplyAwaken()
        {
            if (HandleOnlineUpgrade(3) || _selectedGeneral == null) return;
            if (_repo.TryAwaken(_selectedGeneral, out long copperSpent, out long powerDelta))
            {
                RefreshDetailView();
                _onGrowthApplied?.Invoke(copperSpent, powerDelta, $"{_selectedGeneral.DisplayName} 觉醒至 {_selectedGeneral.Cultivation}/15 阶");
            }
            else _onToast?.Invoke("武将觉醒已达最高 15 阶");
        }

        public void ApplyForgeWeapon(int steps = 1)
        {
            if (HandleOnlineUpgrade(11, steps) || _selectedGeneral == null) return;
            if (_repo.TryUpgradeWeapon(_selectedGeneral, steps, out long copperSpent, out long powerDelta))
            {
                RefreshDetailView();
                _onGrowthApplied?.Invoke(copperSpent, powerDelta, $"{_selectedGeneral.WeaponName} 升至 {_selectedGeneral.WeaponAppearanceName}");
            }
            else _onToast?.Invoke("本命神器已达最高 36阶 10级");
        }

        private void ToggleDeploySelected()
        {
            if (_selectedGeneral == null) return;
            _selectedGeneral.Deployed = !_selectedGeneral.Deployed;
            RefreshDetailView();
            _onToast?.Invoke(_selectedGeneral.Deployed ? $"已派遣 {_selectedGeneral.DisplayName} 上阵" : $"已撤下 {_selectedGeneral.DisplayName}");
        }

        // ==================== 第 1 层武将库渲染 ====================
        private void RefreshTroopCounts()
        {
            if (_onlineOwned != null)
            {
                int spear = 0, shield = 0, cavalry = 0, archer = 0, total = 0;
                foreach (var general in _repo.All)
                {
                    if (!_onlineOwned.Contains(general.Id)) continue;
                    total++;
                    switch (general.Troop)
                    {
                        case "spear": spear++; break;
                        case "shield": shield++; break;
                        case "cav": cavalry++; break;
                        case "archer": archer++; break;
                    }
                }
                if (_countAllLabel != null) _countAllLabel.text = total.ToString();
                if (_countSpearLabel != null) _countSpearLabel.text = spear.ToString();
                if (_countShieldLabel != null) _countShieldLabel.text = shield.ToString();
                if (_countCavLabel != null) _countCavLabel.text = cavalry.ToString();
                if (_countArcherLabel != null) _countArcherLabel.text = archer.ToString();
                return;
            }
            if (_countAllLabel != null) _countAllLabel.text = _repo.CountByTroop(GeneralTroopFilter.All).ToString();
            if (_countSpearLabel != null) _countSpearLabel.text = _repo.CountByTroop(GeneralTroopFilter.Spear).ToString();
            if (_countShieldLabel != null) _countShieldLabel.text = _repo.CountByTroop(GeneralTroopFilter.Shield).ToString();
            if (_countCavLabel != null) _countCavLabel.text = _repo.CountByTroop(GeneralTroopFilter.Cavalry).ToString();
            if (_countArcherLabel != null) _countArcherLabel.text = _repo.CountByTroop(GeneralTroopFilter.Archer).ToString();
        }

        private void RenderRosterGrid()
        {
            if (_rosterGrid == null) return;
            _rosterGrid.Clear();
            int renderLimit = _filteredList.Count;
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
                _rosterScroll.scrollOffset = new Vector2(0f, Mathf.Max(0f, _dragStartScrollY - dy));
            }
        }

        private Button BuildGeneralCard(GeneralRecord g)
        {
            bool isOwned = IsGeneralOwned(g);
            bool progressReady = _onlineOwned == null || _serverProgress.Contains(g.Id);
            long shards = isOwned ? 0 : GetOwnedShardCount(g);
            int requiredShards = isOwned ? 100 : GetUnlockRequiredShards();
            bool canUnlock = !isOwned && shards >= requiredShards;

            var card = new Button();
            card.AddToClassList("gen-card");
            if (isOwned)
            {
                card.clicked += () =>
                {
                    if (_suppressNextCardClick) { _suppressNextCardClick = false; return; }
                    OpenHeroDetail(g);
                };
            }
            else
            {
                card.AddToClassList("gen-card-locked");
                if (canUnlock)
                {
                    card.AddToClassList("gen-card-unlockable");
                    card.clicked += () =>
                    {
                        if (_suppressNextCardClick) { _suppressNextCardClick = false; return; }
                        if (_onlineUnlockPending) return;
                        _onOnlineUnlockGeneral?.Invoke(g.Id);
                    };
                }
                else
                {
                    card.AddToClassList("gen-card-locked-disabled");
                    card.focusable = false;
                }
            }

            var left = new VisualElement { pickingMode = PickingMode.Ignore };
            left.AddToClassList("gen-card-left");
            var avatarBox = new VisualElement { pickingMode = PickingMode.Ignore };
            avatarBox.AddToClassList("gen-avatar-box");
            var avatarImg = new VisualElement { pickingMode = PickingMode.Ignore };
            avatarImg.AddToClassList("gen-avatar-placeholder");
            GeneralPortraitView.ApplyRosterAvatar(avatarImg, g.Id);
            var avatarFrame = new VisualElement { pickingMode = PickingMode.Ignore };
            avatarFrame.AddToClassList("gen-avatar-frame");
            avatarBox.Add(avatarImg);
            avatarBox.Add(avatarFrame);
            if (isOwned)
            {
                var lvCircle = new Label(progressReady ? g.Level.ToString() : "—") { pickingMode = PickingMode.Ignore };
                lvCircle.AddToClassList("gen-avatar-lv-circle");
                avatarBox.Add(lvCircle);
            }

            var aptLabel = new Label($"资质 {g.Aptitude}") { pickingMode = PickingMode.Ignore };
            aptLabel.AddToClassList("gen-card-aptitude");
            left.Add(avatarBox);
            left.Add(aptLabel);
            card.Add(left);

            var notchIcon = new VisualElement { pickingMode = PickingMode.Ignore };
            notchIcon.AddToClassList("gen-card-notch-icon");
            notchIcon.AddToClassList(GetTroopIconClass(g.Troop));
            card.Add(notchIcon);

            var right = new VisualElement { pickingMode = PickingMode.Ignore };
            right.AddToClassList("gen-card-right");
            var nameRibbon = new VisualElement { pickingMode = PickingMode.Ignore };
            nameRibbon.AddToClassList("gen-card-name-ribbon");
            if (isOwned)
            {
                if (g.Quality == "gold") nameRibbon.AddToClassList("gen-ribbon-gold");
                else if (g.Quality == "red") nameRibbon.AddToClassList("gen-ribbon-red");
            }
            string displayTitle = isOwned && progressReady && g.Cultivation > 0 ? $"{g.DisplayName} +{g.Cultivation}" : g.DisplayName;
            var nameLabel = new Label(displayTitle) { pickingMode = PickingMode.Ignore };
            nameLabel.AddToClassList("gen-card-name");
            nameRibbon.Add(nameLabel);
            right.Add(nameRibbon);

            if (isOwned)
            {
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
            }
            else
            {
                var collectWrap = new VisualElement { pickingMode = PickingMode.Ignore };
                collectWrap.AddToClassList("gen-card-collect-wrap");
                var collectTrack = new VisualElement { pickingMode = PickingMode.Ignore };
                collectTrack.AddToClassList("gen-card-collect-track");
                var collectFill = new VisualElement { pickingMode = PickingMode.Ignore };
                collectFill.AddToClassList("gen-card-collect-fill");
                if (canUnlock) collectFill.AddToClassList("gen-card-collect-fill-ready");
                float pct = Mathf.Clamp01(shards / (float)Math.Max(1, requiredShards)) * 100f;
                collectFill.style.width = Length.Percent(pct);
                string progressText = canUnlock
                    ? $"可解锁 点击解锁 ({shards}/{requiredShards})"
                    : $"收集进度 {shards} / {requiredShards}";
                var collectText = new Label(progressText) { pickingMode = PickingMode.Ignore };
                collectText.AddToClassList("gen-card-collect-text");
                if (canUnlock) collectText.AddToClassList("gen-card-collect-text-ready");
                collectTrack.Add(collectFill);
                collectTrack.Add(collectText);
                collectWrap.Add(collectTrack);
                right.Add(collectWrap);
            }
            card.Add(right);

            if ((_onlineOwned == null && g.CanStarUp) || canUnlock)
            {
                var redDot = new VisualElement { pickingMode = PickingMode.Ignore };
                redDot.AddToClassList("gen-card-red-dot");
                card.Add(redDot);
            }
            return card;
        }

        // ==================== 第 2 层刷新与动态页签构建 ====================
        private void RefreshDetailView(bool growthChanged = true)
        {
            var g = _selectedGeneral;
            if (g == null) return;
            if (growthChanged && _heroInfoGeneral == g) _heroInfoGeneral = null;
            bool online = _onlineOwned != null;
            bool progressReady = !online || _serverProgress.Contains(g.Id);

            // 1. 左侧固定名将档案卡（优先显示动态立绘，其次显示静态立绘，无资源时保留默认占位）
            GeneralPortraitView portraitView = GetOrCreateGeneralPortraitView();
            if (portraitView != null)
            {
                portraitView.ShowHero(g.Id);
            }
            if (_detailFactionBadge != null)
            {
                _detailFactionBadge.text = g.FactionLabel;
                _detailFactionBadge.RemoveFromClassList("gen-d2-faction-wei");
                _detailFactionBadge.RemoveFromClassList("gen-d2-faction-shu");
                _detailFactionBadge.RemoveFromClassList("gen-d2-faction-wu");
                _detailFactionBadge.RemoveFromClassList("gen-d2-faction-qun");
                _detailFactionBadge.AddToClassList($"gen-d2-faction-{g.Faction}");
            }
            if (_detailStarCol != null)
            {
                _detailStarCol.Clear();
                for (int s = 1; s <= 5; s++)
                {
                    var st = new VisualElement { pickingMode = PickingMode.Ignore };
                    st.AddToClassList("gen-d2-card-star");
                    st.AddToClassList(s <= g.StarLevel ? "gen-star-on" : "gen-star-off");
                    _detailStarCol.Add(st);
                }
            }
            if (_detailAptNum != null) _detailAptNum.text = g.Aptitude.ToString();
            if (_detailNameVertical != null)
            {
                _detailNameVertical.text = BuildVerticalTitle(g.DisplayName, progressReady ? g.Cultivation : 0);
            }
            if (_detailPowerLabel != null) _detailPowerLabel.text = online ? "战斗力: —" : $"战斗力: {FormatCompactPower(g.CombatPower)}";
            if (_cardStatAtk != null) _cardStatAtk.text = online ? "攻: —" : $"攻: {FormatCompactPower(g.CurrentAtk)}";
            if (_cardStatDef != null) _cardStatDef.text = online ? "防: —" : $"防: {FormatCompactPower(g.CurrentDef)}";
            if (_cardStatHp != null) _cardStatHp.text = online ? "血: —" : $"血: {FormatCompactPower(g.CurrentHp)}";
            if (_cardStatSpd != null) _cardStatSpd.text = online ? "速: —" : $"速: {g.CurrentSpd}";
            if (_btnDeployToggle != null) _btnDeployToggle.text = online ? "待开放" : (g.Deployed ? "已上阵" : "出阵");

            // 2. 养成三合一默认页（单按钮消耗经验书升级 + 技能 + 升星）
            RefreshLevelControls(g, online, progressReady);

            if (_skillPassiveLvBadge != null) _skillPassiveLvBadge.text = progressReady ? g.PassiveLevel.ToString() : "—";
            if (_skillUltLvBadge != null) _skillUltLvBadge.text = progressReady ? g.UltimateLevel.ToString() : "—";
            int skillCap = online ? Math.Min(15, _onlineAccountLevel) : 15;
            bool canUpgradePassive = progressReady && g.PassiveLevel < skillCap;
            bool canUpgradeUltimate = progressReady && g.UltimateLevel < skillCap;
            SetVisible(_skillPassivePlusBadge, canUpgradePassive);
            SetVisible(_skillUltPlusBadge, canUpgradeUltimate);
            _passiveUpgradeButton?.SetEnabled(!online || canUpgradePassive);
            _ultimateUpgradeButton?.SetEnabled(!online || canUpgradeUltimate);
            if (_skillPassiveTitle != null) _skillPassiveTitle.text = $"被动: {g.PassiveName}";
            if (_skillUltTitle != null) _skillUltTitle.text = $"大招: {g.UltName}";
            if (_skillPassiveSub != null) _skillPassiveSub.text = SkillUpgradeText(g.PassiveLevel, online, canUpgradePassive);
            if (_skillUltSub != null) _skillUltSub.text = SkillUpgradeText(g.UltimateLevel, online, canUpgradeUltimate);
            if (_skillCostHint != null) _skillCostHint.text = online ? "按当前等级消耗技能书" : $"倍率 {g.UltRatioLv1:P0}~{g.UltRatioMax:P0}  上限 Lv.15";

            if (_starBarFill != null)
            {
                float starPct = online ? g.StarLevel * 20f : (g.StarLevel >= 5 ? 100f : Mathf.Clamp01(g.OwnedShards / (float)Math.Max(1, g.ShardsForNextStar)) * 100f);
                _starBarFill.style.width = Length.Percent(starPct);
            }
            if (_starBarStatusText != null)
            {
                _starBarStatusText.text = online ? $"当前星级 {g.StarLevel} / 5" : g.StarLevel >= 5
                    ? "星级已满 (5/5星)"
                    : $"本体碎片: {g.OwnedShards} / {g.ShardsForNextStar} (升至 {g.StarLevel + 1}星)";
            }
            if (_btnGeneralStarUp != null)
            {
                _btnGeneralStarUp.text = g.StarLevel >= 5 ? "已满星" : "升星";
                _btnGeneralStarUp.SetEnabled(!online || progressReady && g.StarLevel < 5);
            }

            // 3. 进阶页（参考图 6：武将觉醒左右属性对比 + 晋升神将突破）
            RefreshAwakenAndDivineView(g, online, progressReady);

            // 4. 本命神器 36 阶页
            var (wStage, wSub) = GeneralRecord.ToStageSub(g.WeaponLevel);
            int nextWStage = Math.Min(GeneralRecord.InnateMaxStage, wStage + 1);
            if (_weaponNameLabel != null) _weaponNameLabel.text = $"自带本命神器 - {g.WeaponName}";
            if (_weaponCurStageText != null) _weaponCurStageText.text = $"{wStage}阶-{GeneralRecord.RealmName(wStage)}神兵";
            if (_weaponNextStageText != null) _weaponNextStageText.text = wStage >= 36 ? "已达巅峰36阶" : $"{nextWStage}阶-{GeneralRecord.RealmName(nextWStage)}流光兵";
            if (_weaponEvoBarFill != null) _weaponEvoBarFill.style.width = Length.Percent((wSub / 10f) * 100f);
            if (_weaponLevelLabel != null) _weaponLevelLabel.text = $"当前 {wStage}阶 {wSub}/10级 (满10级外观进化)";
            bool weaponUnlocked = !online || _onlineServerDay >= 11;
            if (_weaponCostLabel != null) _weaponCostLabel.text = online
                ? weaponUnlocked ? "按当前神器规则消耗锻造石或专武兵魂" : "开服第 11 日开放"
                : $"强化消耗: 锻造石 x{10 + g.WeaponLevel * 4}  铜钱 x{g.NextWeaponCopperCost:N0}";
            bool canForge = progressReady && weaponUnlocked && g.WeaponLevel < GeneralRecord.InnateMaxLevel;
            _weaponUpgradeButton?.SetEnabled(!online || canForge);
            _weaponStageUpgradeButton?.SetEnabled(!online || canForge);

            // 5. 若当前处于动态页签或打开了弹窗，同步刷新
            if (_paneDynamic != null && !_paneDynamic.ClassListContains(HiddenClass))
            {
                RebuildDynamicTabPane();
            }
            if (_stratagemModal != null && !_stratagemModal.ClassListContains(HiddenClass))
            {
                RefreshStratagemModal();
            }
            if (_gearEvoModal != null && !_gearEvoModal.ClassListContains(HiddenClass))
            {
                RefreshGearEvoModal();
            }
            if (_heroInfoOpen)
            {
                RefreshHeroInfoModal();
            }
        }

        private void RefreshAwakenAndDivineView(GeneralRecord g, bool online, bool progressReady)
        {
            int curAwaken = progressReady ? g.Cultivation : 0;
            int maxAwaken = Math.Max(1, g.MaxCultivation);
            bool awakenMaxed = curAwaken >= maxAwaken;
            int nextAwaken = Math.Min(maxAwaken, curAwaken + 1);

            if (_awakenStageLabel != null) _awakenStageLabel.text = $"当前等级: {curAwaken}";
            if (_awakenNextStageLabel != null) _awakenNextStageLabel.text = awakenMaxed ? "觉醒等级: MAX" : $"觉醒等级: {nextAwaken}";
            if (_awakenBarFill != null) _awakenBarFill.style.width = Length.Percent(Mathf.Clamp01(curAwaken / (float)maxAwaken) * 100f);

            double curMul = ReadAwakeningMultiplier(g, curAwaken);
            double nextMul = ReadAwakeningMultiplier(g, nextAwaken);
            int curPct = (int)Math.Round((curMul - 1.0) * 100.0);
            int nextPct = (int)Math.Round((nextMul - 1.0) * 100.0);
            long curHpBonus = (long)Math.Round(g.BaseHp * (curMul - 1.0) * 4.0);
            long nextHpBonus = (long)Math.Round(g.BaseHp * (nextMul - 1.0) * 4.0);
            long curAtkBonus = (long)Math.Round(g.BaseAtk * (curMul - 1.0) * 4.0);
            long nextAtkBonus = (long)Math.Round(g.BaseAtk * (nextMul - 1.0) * 4.0);
            long curDefBonus = (long)Math.Round(g.BaseDef * (curMul - 1.0) * 4.0);
            long nextDefBonus = (long)Math.Round(g.BaseDef * (nextMul - 1.0) * 4.0);

            if (_awakenCurBonusLabel != null)
            {
                _awakenCurBonusLabel.text = $"兵力 +{curPct}%\n攻击 +{curAtkBonus:N0}\n防御 +{curDefBonus:N0}\n生命 +{curHpBonus:N0}";
            }
            if (_awakenNextBonusLabel != null)
            {
                _awakenNextBonusLabel.text = awakenMaxed
                    ? $"已达巅峰 {maxAwaken} 阶\n全属性倍率 x{curMul:F2}"
                    : $"兵力 +{nextPct}%\n攻击 +{nextAtkBonus:N0}\n防御 +{nextDefBonus:N0}\n生命 +{nextHpBonus:N0}";
            }

            if (_awakenCostLabel != null)
            {
                if (awakenMaxed)
                {
                    _awakenCostLabel.text = "觉醒已达最高阶，属性加成已全部生效。";
                }
                else if (online && TryFormatHeroGrowthRowCost("awakening", curAwaken, out string awakenCostText))
                {
                    _awakenCostLabel.text = $"觉醒消耗: {awakenCostText}";
                }
                else
                {
                    _awakenCostLabel.text = $"觉醒消耗: 无双石 x{2 + curAwaken}  铜钱 x{g.NextCultivationCopperCost:N0}";
                }
            }

            if (_divineStageLabel != null) _divineStageLabel.text = $"{g.DivineRank} / 18 阶";
            if (_divineBarFill != null) _divineBarFill.style.width = Length.Percent(Mathf.Clamp01(g.DivineRank / 18f) * 100f);
            if (_divineBonusDesc != null)
            {
                if (g.DivineRank >= 18)
                {
                    _divineBonusDesc.text = "神将突破已达最高 18 阶，属性加成已并入觉醒属性中。";
                }
                else if (online && TryFormatHeroGrowthRowCost("divine", g.DivineRank, out string divineCostText))
                {
                    _divineBonusDesc.text = $"属性加成已并入觉醒属性中  消耗: {divineCostText}";
                }
                else
                {
                    _divineBonusDesc.text = "属性加成已并入觉醒属性中，消耗突破丹晋升。";
                }
            }

            _divineUpgradeButton?.SetEnabled(!online || (progressReady && g.DivineRank < 18 && g.Level >= (g.DivineRank + 1) * 10));
            _awakenUpgradeButton?.SetEnabled(!online || (progressReady && !awakenMaxed));
        }

        private double ReadAwakeningMultiplier(GeneralRecord g, int rank)
        {
            try
            {
                var table = _formalGrowthApp?.Config?.GetTable("hero_growth")?["qualities"]?[g.Quality]?["awakening_multipliers"] as JArray;
                if (table != null && table.Count > 0)
                {
                    int idx = Math.Clamp(rank, 0, table.Count - 1);
                    return (double)table[idx];
                }
            }
            catch (Exception) { }
            return 1.0 + rank * (0.12 + g.QualityRank * 0.04);
        }

        private bool TryFormatHeroGrowthRowCost(string section, int rank, out string text)
        {
            text = null;
            var app = _formalGrowthApp;
            var inv = app?.Inventory?.Store?.Snapshot;
            if (app == null) return false;
            try
            {
                var rows = app.Config.GetTable("hero_growth")?[section]?["rank_rows"] as JArray;
                if (rows == null || rank < 0 || rank >= rows.Count) return false;
                if (rows[rank]?["cost"] is not JArray costs || costs.Count == 0) return false;
                var parts = new List<string>(costs.Count);
                foreach (var c in costs)
                {
                    string itemId = (string)c["item_id"];
                    long need = (long?)c["quantity"] ?? 0;
                    if (string.IsNullOrEmpty(itemId) || need <= 0) continue;
                    string name = app.Config.Items.TryGetValue(itemId, out var cfg) && !string.IsNullOrEmpty(cfg.Name) ? cfg.Name : itemId;
                    if (inv != null)
                        parts.Add($"{name} {inv.QuantityOf(itemId):N0}/{need:N0}");
                    else
                        parts.Add($"{name} x{need:N0}");
                }
                if (parts.Count == 0) return false;
                text = string.Join("  ", parts);
                return true;
            }
            catch (Exception) { return false; }
        }

        private static string SkillUpgradeText(int level, bool online, bool canUpgrade) =>
            online ? (canUpgrade ? $"升级至 Lv.{level + 1}" : "已达到当前上限")
                : level >= 15 ? "已满级 (Lv.15/15)" : $"点击升级 (Lv.{level}/15)";

        private void RefreshLevelControls(GeneralRecord general, bool online, bool progressReady)
        {
            int cap = LevelLimit(general);
            bool capKnown = cap > 0;
            bool atCap = progressReady && capKnown && general.Level >= cap;
            if (_statsLvLabel != null)
            {
                string levelText = capKnown ? $"Lv.{general.Level} / {cap}" : $"Lv.{general.Level}";
                _statsLvLabel.text = progressReady ? levelText : "正在读取等级…";
            }
            if (_statsLvBarFill != null)
            {
                float progress = progressReady && capKnown ? Mathf.Clamp01(general.Level / (float)cap) : 0f;
                _statsLvBarFill.style.width = Length.Percent(progress * 100f);
            }
            if (_statsLevelUpBtnText != null)
                _statsLevelUpBtnText.text = atCap ? (online ? "已达上限" : "已满级") : "升级";

            long expBookCost = GetNextLevelExpBookCost(general.Level);
            SetVisible(_statsExpBookCost?.parent, true);
            if (_statsExpBookCost != null)
            {
                _statsExpBookCost.text = !progressReady ? "—" : (atCap ? "MAX" : $"x{FormatCompactCost(expBookCost)}");
            }

            if (online)
            {
                _statsLevelUpButton?.SetEnabled(progressReady && capKnown && !atCap && _onOnlineGrowthAction != null);
                long ownedBooks = _formalGrowthApp?.Inventory?.Store?.Snapshot?.QuantityOf("expbook") ?? 0;
                bool hasSnapshot = _formalGrowthApp?.Inventory?.Store?.Snapshot != null;
                bool insufficient = progressReady && !atCap && hasSnapshot && expBookCost > 0 && ownedBooks < expBookCost;
                SetClass(_statsExpBookCost, "gen-d2-cost-insufficient", insufficient);
                if (_statsNextPowerHint != null)
                {
                    if (!progressReady)
                        _statsNextPowerHint.text = "正在读取升级消耗…";
                    else if (atCap)
                        _statsNextPowerHint.text = "已达到当前等级上限";
                    else
                        _statsNextPowerHint.text = hasSnapshot
                            ? $"消耗经验书 x{expBookCost:N0} 升1级（持有 {ownedBooks:N0}）"
                            : $"消耗经验书 x{expBookCost:N0} 升1级";
                }
            }
            else
            {
                SetClass(_statsExpBookCost, "gen-d2-cost-insufficient", false);
                if (_statsNextPowerHint != null)
                    _statsNextPowerHint.text = atCap ? "已达到最高等级" : $"消耗经验书 x{expBookCost:N0} 升1级";
            }
        }

        private long GetNextLevelExpBookCost(int currentLevel)
        {
            long[] table = GetLevelExpBookCosts();
            int idx = Math.Max(0, currentLevel - 1);
            if (table != null && idx < table.Length && table[idx] > 0)
            {
                return table[idx];
            }
            // 公式兜底：随等级递增的固定经验书消耗公式，确保任意等级均有严格上涨的固定需求
            int lv = Math.Max(1, currentLevel);
            return (long)Math.Round(150.0 * Math.Pow(lv, 1.85));
        }

        private long[] GetLevelExpBookCosts()
        {
            if (_cachedLevelExpBookCosts != null) return _cachedLevelExpBookCosts;
            if (_levelExpBookCostsLoaded && _formalGrowthApp == null) return null;

            JToken root = null;
            try
            {
                root = _formalGrowthApp?.Config?.GetTable("growth_upgrades");
            }
            catch (Exception) { }

            if (root == null)
            {
                _levelExpBookCostsLoaded = true;
                try
                {
                    string editorPath = Path.Combine(Application.dataPath, "Configs", "growth_upgrades.json");
                    string raw = File.Exists(editorPath)
                        ? File.ReadAllText(editorPath)
                        : Resources.Load<TextAsset>("Configs/growth_upgrades")?.text;
                    if (!string.IsNullOrEmpty(raw))
                        root = JToken.Parse(raw);
                }
                catch (Exception) { }
            }

            if (root?["modules"] is JArray modules)
            {
                foreach (var module in modules)
                {
                    if ((int?)module["module_id"] != 1) continue;
                    if (module["costs"] is not JArray costs) break;
                    foreach (var cost in costs)
                    {
                        if (!string.Equals((string)cost["item_id"], "expbook", StringComparison.Ordinal)) continue;
                        if (cost["quantities"] is not JArray quantities) break;
                        var result = new long[quantities.Count];
                        for (int i = 0; i < quantities.Count; i++) result[i] = (long)quantities[i];
                        _cachedLevelExpBookCosts = result;
                        _levelExpBookCostsLoaded = true;
                        return _cachedLevelExpBookCosts;
                    }
                }
            }
            return null;
        }

        private static string FormatCompactCost(long amount)
        {
            if (amount >= 100000000L) return $"{amount / 100000000.0:0.##}亿";
            if (amount >= 100000L) return $"{amount / 10000.0:0.#}万";
            return amount.ToString("N0");
        }

        private GeneralPortraitView GetOrCreateGeneralPortraitView()
        {
            if (_detailHeroPortrait == null)
            {
                return null;
            }

            if (_generalPortraitView == null)
            {
                _generalPortraitView = new GeneralPortraitView(_detailHeroPortrait);
            }

            return _generalPortraitView;
        }

        /// <summary>
        /// 预留后期接入 Spine / Live2D / 3D RenderTexture 动态立绘的直接挂载口。
        /// </summary>
        public void SetDynamicPortraitTexture(RenderTexture livePortraitRt)
        {
            GeneralPortraitView portraitView = GetOrCreateGeneralPortraitView();
            if (portraitView == null)
            {
                return;
            }

            portraitView.SetDynamicTexture(livePortraitRt);
        }

        // ==================== 横屏「武将介绍与全属性档案」详情弹窗 ====================
        public void OpenHeroInfoModal()
        {
            if (_selectedGeneral == null || _heroInfoModal == null) return;
            RefreshHeroInfoModal();
            _heroInfoOpen = true;
            _heroInfoModal.style.display = DisplayStyle.Flex;
        }

        public void CloseHeroInfoModal()
        {
            if (!_heroInfoOpen) return;
            _heroInfoOpen = false;
            if (_heroInfoModal.focusController?.focusedElement is VisualElement focused && _heroInfoModal.Contains(focused))
                focused.Blur();
            // 保持档案样式类稳定，隐藏后移出布局和指针拾取。
            _heroInfoModal.style.display = DisplayStyle.None;
        }

        private void RefreshHeroInfoModal()
        {
            var g = _selectedGeneral;
            if (g == null || g == _heroInfoGeneral || _heroInfoLeftCol == null || _heroInfoRightCol == null) return;

            _heroInfoLeftCol.Clear();
            _heroInfoRightCol.Clear();

            bool online = _onlineOwned != null;
            bool progressReady = !online || _serverProgress.Contains(g.Id);
            string titleName = progressReady && g.Cultivation > 0 ? $"{g.DisplayName} +{g.Cultivation}" : g.DisplayName;
            if (_heroInfoModalTitle != null) _heroInfoModalTitle.text = $"{g.DisplayName} - 武将档案";

            // ---------- 左栏 1：名将身份卡 ----------
            var idCard = new VisualElement { pickingMode = PickingMode.Ignore };
            idCard.AddToClassList("gen-d2-info-card");
            var head = new VisualElement { pickingMode = PickingMode.Ignore };
            head.AddToClassList("gen-d2-info-hero-head");
            var miniAvatar = new VisualElement { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-info-mini-avatar");
            GeneralPortraitView.ApplyRosterAvatar(miniAvatar, g.Id);
            head.Add(miniAvatar);

            var headMeta = new VisualElement { pickingMode = PickingMode.Ignore };
            headMeta.style.flexGrow = 1;
            headMeta.Add(new Label(titleName) { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-info-hero-name"));
            headMeta.Add(new Label($"{g.FactionLabel}国 | {g.TroopLabel} | {g.QualityLabel} | 资质 {g.Aptitude}") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-info-hero-tags"));
            string summary = progressReady ? $"{g.StarLevel}星  Lv.{g.Level}" : $"{g.StarLevel}星";
            if (!online) summary = $"战斗力: {g.CombatPower:N0}   {summary}";
            headMeta.Add(new Label(summary) { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-info-hero-power"));
            head.Add(headMeta);
            idCard.Add(head);
            _heroInfoLeftCol.Add(idCard);

            // ---------- 左栏 2：武将生平列传与战场定位 ----------
            var bioCard = new VisualElement { pickingMode = PickingMode.Ignore };
            bioCard.AddToClassList("gen-d2-info-card");
            bioCard.Add(new Label($"武将介绍  ({GetTroopRoleTag(g.Troop)})") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-info-sec-title"));
            bioCard.Add(new Label(BuildHeroBiography(g)) { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-info-bio-text"));
            _heroInfoLeftCol.Add(bioCard);

            if (online)
            {
                var baseStats = new VisualElement { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-info-card");
                baseStats.Add(new Label("武将初始属性").WithClass("gen-d2-info-sec-title"));
                var row = new VisualElement { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-corestat-row");
                AddCoreStatCell(row, "攻击", g.BaseAtk.ToString("N0"), "");
                AddCoreStatCell(row, "防御", g.BaseDef.ToString("N0"), "");
                AddCoreStatCell(row, "兵力(生命)", g.BaseHp.ToString("N0"), "");
                AddCoreStatCell(row, "行军速度", g.BaseSpd.ToString("N0"), "");
                baseStats.Add(row);
                _heroInfoRightCol.Add(baseStats);
                _heroInfoGeneral = g;
                return;
            }

            // ---------- 左栏 3：固有被动 & 专属大招全参数 ----------
            var skCard = new VisualElement { pickingMode = PickingMode.Ignore };
            skCard.AddToClassList("gen-d2-info-card");
            skCard.AddToClassList("gen-d2-info-card-last");
            skCard.Add(new Label("专属技能详录") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-info-sec-title"));

            float curUltRatio = Mathf.Lerp(g.UltRatioLv1, g.UltRatioMax, Mathf.Clamp01((g.UltimateLevel - 1) / 14f));
            var pBlk = new VisualElement { pickingMode = PickingMode.Ignore };
            pBlk.AddToClassList("gen-d2-info-skill-block");
            pBlk.Add(new Label($"[固有被动] {g.PassiveName}  (Lv.{g.PassiveLevel}/15)") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-info-skill-name"));
            pBlk.Add(new Label($"常驻触发：提升本阵{g.TroopLabel}生存与攻防连携效果 +{10 + g.PassiveLevel * 2}%，与本命神器共鸣额外增幅。") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-info-skill-desc"));
            skCard.Add(pBlk);

            var uBlk = new VisualElement { pickingMode = PickingMode.Ignore };
            uBlk.AddToClassList("gen-d2-info-skill-block");
            uBlk.Add(new Label($"[专属大招] {g.UltName}  (Lv.{g.UltimateLevel}/15)") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-info-skill-name"));
            uBlk.Add(new Label($"怒气满释放绝技，当前倍率 {curUltRatio:P0}（Lv.1 {g.UltRatioLv1:P0} -> 满级 {g.UltRatioMax:P0}），附带兵种克制破甲。") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-info-skill-desc"));
            skCard.Add(uBlk);
            _heroInfoLeftCol.Add(skCard);

            // ---------- 右栏 1：基础四维面板 ----------
            var coreCard = new VisualElement { pickingMode = PickingMode.Ignore };
            coreCard.AddToClassList("gen-d2-info-card");
            coreCard.Add(new Label("基础四维面板") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-info-sec-title"));
            var coreRow = new VisualElement { pickingMode = PickingMode.Ignore };
            coreRow.AddToClassList("gen-d2-corestat-row");
            AddCoreStatCell(coreRow, "攻击", g.CurrentAtk.ToString("N0"), $"原生 {g.BaseAtk:N0}");
            AddCoreStatCell(coreRow, "防御", g.CurrentDef.ToString("N0"), $"原生 {g.BaseDef:N0}");
            AddCoreStatCell(coreRow, "兵力(生命)", g.CurrentHp.ToString("N0"), $"原生 {g.BaseHp:N0}");
            AddCoreStatCell(coreRow, "行军速度", g.CurrentSpd.ToString("N0"), $"原生 {g.BaseSpd:N0}");
            coreCard.Add(coreRow);
            _heroInfoRightCol.Add(coreCard);

            // ---------- 右栏 2：全部 15 项战斗高级属性（基于所有养成模块实时演算） ----------
            int gearAvg = (g.GearEnhance[0] + g.GearEnhance[1] + g.GearEnhance[2] + g.GearEnhance[3]) / 4;
            int totalTalent = g.TalentBranchLv[0] + g.TalentBranchLv[1] + g.TalentBranchLv[2];
            float critRate = 12.0f + g.QualityRank * 1.8f + g.TalentBranchLv[0] * 0.45f + g.GemAverageLevel * 0.04f;
            float critDmg = 150.0f + g.StarLevel * 6.0f + g.WeaponLevel * 0.15f + g.TalentBranchLv[0] * 0.9f;
            float antiCrit = 8.0f + (g.Troop == "shield" ? 8.5f : 2.5f) + g.SealRank * 0.05f + g.TalentBranchLv[1] * 0.4f;
            float blockRate = 6.0f + (g.Troop == "shield" ? 14.0f : 4.0f) + g.GearEnhance[2] * 0.04f;
            float pierceRate = 8.0f + (g.Troop == "spear" || g.Troop == "cav" ? 9.5f : 4.5f) + g.GearEnhance[0] * 0.04f;
            float hitRate = 95.0f + g.PotentialLevel * 0.45f + g.GearEnhance[3] * 0.02f;
            float dodgeRate = 6.0f + (g.Troop == "archer" || g.Troop == "cav" ? 6.5f : 2.5f) + g.TalentBranchLv[2] * 0.35f;
            float finalDmgUp = g.DivineRank * 1.6f + g.Cultivation * 2.2f + g.StarLevel * 2.0f + gearAvg * 0.05f;
            float finalDmgDown = g.DivineRank * 1.2f + g.Cultivation * 1.8f + g.SealRank * 0.04f + g.TalentBranchLv[1] * 0.5f;
            float skillDmgUp = 10.0f + g.UltimateLevel * 1.5f + g.WeaponLevel * 0.12f;
            float skillDmgDown = 8.0f + g.PassiveLevel * 1.1f + g.SealRank * 0.035f;
            float armorPen = 8.5f + g.WeaponLevel * 0.08f + g.TalentBranchLv[0] * 0.4f;
            float ctrlResist = 10.0f + g.Cultivation * 1.5f + g.SealRank * 0.06f;
            float healBonus = 5.0f + g.PotentialLevel * 0.5f + g.StarLevel * 1.5f;
            int initRage = 50 + g.TalentBranchLv[2] * 8 + (g.EquippedStratagemId == 101 ? 180 : 0);

            var advCard = new VisualElement { pickingMode = PickingMode.Ignore };
            advCard.AddToClassList("gen-d2-info-card");
            advCard.Add(new Label("全部战斗属性 (15项实时汇总)") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-info-sec-title"));
            var advGrid = new VisualElement { pickingMode = PickingMode.Ignore };
            advGrid.AddToClassList("gen-d2-attr-grid");
            AddAttrCell(advGrid, "暴击率", $"{critRate:F1}%");
            AddAttrCell(advGrid, "暴击伤害", $"{critDmg:F1}%");
            AddAttrCell(advGrid, "抗暴率", $"{antiCrit:F1}%");
            AddAttrCell(advGrid, "格挡率", $"{blockRate:F1}%");
            AddAttrCell(advGrid, "破击率", $"{pierceRate:F1}%");
            AddAttrCell(advGrid, "命中率", $"{hitRate:F1}%");
            AddAttrCell(advGrid, "闪避率", $"{dodgeRate:F1}%");
            AddAttrCell(advGrid, "最终增伤", $"+{finalDmgUp:F1}%");
            AddAttrCell(advGrid, "最终减伤", $"+{finalDmgDown:F1}%");
            AddAttrCell(advGrid, "技能增伤", $"+{skillDmgUp:F1}%");
            AddAttrCell(advGrid, "技能减伤", $"+{skillDmgDown:F1}%");
            AddAttrCell(advGrid, "破甲穿透", $"{armorPen:F1}%");
            AddAttrCell(advGrid, "控制抵抗", $"{ctrlResist:F1}%");
            AddAttrCell(advGrid, "受疗加成", $"+{healBonus:F1}%");
            AddAttrCell(advGrid, "初始怒气", $"{initRage}");
            advCard.Add(advGrid);
            _heroInfoRightCol.Add(advCard);

            // ---------- 右栏 3：全模块养成进度与自带装备总览 ----------
            var growCard = new VisualElement { pickingMode = PickingMode.Ignore };
            growCard.AddToClassList("gen-d2-info-card");
            growCard.AddToClassList("gen-d2-info-card-last");
            growCard.Add(new Label("养成与自带武装总览") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-info-sec-title"));
            var growGrid = new VisualElement { pickingMode = PickingMode.Ignore };
            growGrid.AddToClassList("gen-d2-growth-grid");
            AddGrowthSummaryCell(growGrid, "资质潜力", $"{g.PotentialLevel}/20 级 (成长 +{g.PotentialLevel * 1.5f:F1}%)");
            AddGrowthSummaryCell(growGrid, "神将 / 觉醒", $"神将 {g.DivineRank}/18阶  觉醒 {g.Cultivation}/{g.MaxCultivation}阶");
            AddGrowthSummaryCell(growGrid, "自带四件套", $"{GeneralRecord.FormatStageShort(gearAvg)} ({GeneralRecord.RealmName(GeneralRecord.ToStageSub(gearAvg).Stage)}套装 4/4)");
            AddGrowthSummaryCell(growGrid, "自带灵玉", $"{GeneralRecord.FormatStageShort(g.GemAverageLevel)} ({g.GemStream})");
            AddGrowthSummaryCell(growGrid, "本命神器", $"{g.WeaponName} ({GeneralRecord.FormatStageShort(g.WeaponLevel)})");
            AddGrowthSummaryCell(growGrid, "自带将印", $"{GeneralRecord.FormatStageShort(g.SealRank)} (光环 +{g.SealRank * 0.04f:F2}%)");
            AddGrowthSummaryCell(growGrid, "自由锦囊", g.EquippedStratagemId > 0 ? $"《{g.EquippedStratagemName}》" : "未佩戴");
            AddGrowthSummaryCell(growGrid, "武将天赋", $"破军{g.TalentBranchLv[0]} / 铁壁{g.TalentBranchLv[1]} / 奇谋{g.TalentBranchLv[2]} (共{totalTalent})");
            growCard.Add(growGrid);
            _heroInfoRightCol.Add(growCard);
            _heroInfoGeneral = g;
        }

        private static void AddCoreStatCell(VisualElement parent, string name, string val, string baseInfo)
        {
            var c = new VisualElement { pickingMode = PickingMode.Ignore };
            c.AddToClassList("gen-d2-corestat-card");
            c.Add(new Label(name) { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-corestat-label"));
            c.Add(new Label(val) { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-corestat-val"));
            c.Add(new Label(baseInfo) { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-corestat-base"));
            parent.Add(c);
        }

        private static void AddAttrCell(VisualElement parent, string name, string val)
        {
            var cell = new VisualElement { pickingMode = PickingMode.Ignore };
            cell.AddToClassList("gen-d2-attr-cell");
            cell.Add(new Label(name) { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-attr-name"));
            cell.Add(new Label(val) { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-attr-val"));
            parent.Add(cell);
        }

        private static void AddGrowthSummaryCell(VisualElement parent, string k, string v)
        {
            var cell = new VisualElement { pickingMode = PickingMode.Ignore };
            cell.AddToClassList("gen-d2-growth-cell");
            cell.Add(new Label(k) { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-growth-k"));
            cell.Add(new Label(v) { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-growth-v"));
            parent.Add(cell);
        }

        private static string GetTroopRoleTag(string troop) => troop switch
        {
            "shield" => "前排铁壁承伤",
            "spear"  => "中军破甲攻坚",
            "cav"    => "突骑斩将先登",
            "archer" => "后排远程爆发",
            _ => "全能军阵统帅"
        };

        private static string BuildHeroBiography(GeneralRecord g)
        {
            string n = g.DisplayName ?? string.Empty;
            if (n.Contains("曹仁")) return "曹魏宗室铁壁大将，善守坚城、临危不乱。樊城血战数月而军心不摇，被誉为魏军第一守城柱石；战场中以重盾立阵，稳稳护住全军前排。";
            if (n.Contains("曹操")) return "乱世枭雄、魏武帝，文韬武略兼备，挟天子以令诸侯、平定北方群雄。统御全军时能大幅抬升全阵攻防与怒气周转，是魏国绝对核心统帅。";
            if (n.Contains("张郃")) return "曹魏五子良将之一，用兵巧变善察地形，街亭一役奇兵破蜀。作战灵动迅捷，擅长利用破甲与连击瓦解敌军防线。";
            if (n.Contains("徐晃")) return "曹魏五子良将之一，治军严整如周亚夫，长驱直入解樊城之围。攻守俱佳，越战越勇，专克坚固步盾阵型。";
            if (n.Contains("夏侯渊")) return "曹魏虎步关右先锋，素以「三日五百、六日一千」神速奔袭著称。战场起手极快，擅长抢占先机一击破阵。";
            if (n.Contains("赵云")) return "常山赵子龙，长坂坡七进七出护主突围，一生忠勇无双。枪法凌厉绵密，兼具高机动突进与残血反杀续航能力。";
            if (n.Contains("吕布")) return "飞将吕奉先，人中吕布、马中赤兔，虎牢关独战群雄威震天下。手持本命方天画戟，拥有全三国顶尖的单体与横扫爆发杀伤。";
            if (n.Contains("关羽")) return "蜀汉五虎上将之首，威震华夏、过五关斩六将。青龙偃月刀势大力沉，擅长高暴击斩杀与压制敌军士气。";
            if (n.Contains("诸葛亮")) return "卧龙先生，鞠躬尽瘁、运筹帷幄之中决胜千里之外。精通奇门八卦与火攻连携，掌控全场节奏并强化全军技伤。";
            if (n.Contains("周瑜")) return "江东大都督，雄姿英发、羽扇纶巾，赤壁一战火烧连营定鼎三分。擅长大范围灼烧持续真伤与先手团队增益。";

            return $"{g.FactionLabel}国{g.QualityLabel}{g.TroopLabel}名将（资质 {g.Aptitude}），擅使本命神兵【{g.WeaponName}】。率军冲阵时依托【{g.PassiveName}】稳固军阵，蓄满怒气施放【{g.UltName}】撕裂敌方防线，是{g.FactionLabel}阵营中坚战力。";
        }

        private void RebuildDynamicTabPane()
        {
            if (_paneDynamic == null || _selectedGeneral == null) return;
            if (_onlineOwned != null)
            {
                if (TryShowFormalGrowth()) return;
                _onlineGrowthNoticeLabel ??= new Label(OnlineGrowthNotice).WithClass("gen-d2-sub-hint");
                ShowCachedDynamicView(_onlineGrowthNoticeLabel);
                return;
            }
            var g = _selectedGeneral;
            if (_activeDetailTab == GeneralDetailTab.Gear)
            {
                var progress = (g.GearEnhance[0], g.GearEnhance[1], g.GearEnhance[2], g.GearEnhance[3],
                    g.GemAverageLevel, g.GemStream, g.EquippedStratagemId, g.EquippedStratagemName);
                if (_gearView == null || _gearViewGeneral != g || !_gearViewProgress.Equals(progress))
                {
                    _gearView = BuildGear36Pane(g);
                    _gearViewGeneral = g;
                    _gearViewProgress = progress;
                }
                ShowCachedDynamicView(_gearView);
                return;
            }

            _paneDynamic.Clear();
            switch (_activeDetailTab)
            {
                case GeneralDetailTab.Potential: BuildPotentialPane(g); break;
                case GeneralDetailTab.Talent: BuildTalentPane(g); break;
                case GeneralDetailTab.Bond: BuildBondPane(g); break;
                case GeneralDetailTab.Jade: BuildJade36Pane(g); break;
                case GeneralDetailTab.Seal: BuildSeal36Pane(g); break;
                case GeneralDetailTab.Rebirth: BuildRebirthPane(g); break;
            }
        }

        private void ShowCachedDynamicView(VisualElement view)
        {
            if (view.parent == _paneDynamic) return;
            _paneDynamic.Clear();
            _paneDynamic.Add(view);
        }

        private VisualElement BuildGear36Pane(GeneralRecord g)
        {
            // 参考图 1 的横屏写实暗古铜总览：一屏 6 行竖排卡片（4件自带战装 + 自带灵玉直通 + 自由锦囊位）
            var listWrap = new VisualElement { pickingMode = PickingMode.Ignore };
            listWrap.AddToClassList("gen-d2-gear-list-wrap");

            int minGearLv = Math.Min(Math.Min(g.GearEnhance[0], g.GearEnhance[1]), Math.Min(g.GearEnhance[2], g.GearEnhance[3]));
            var (minStage, _) = GeneralRecord.ToStageSub(minGearLv);
            string setTitle = $"{GeneralRecord.RealmName(minStage)}套装";

            // 第 1~4 行：自带四件套（武器/头盔/铠甲/战靴），左侧点图标可看36阶外观进化与精炼洗练，右侧直接一键升级/升阶
            for (int i = 0; i < 4; i++)
            {
                int slotIdx = i;
                int lv = g.GearEnhance[slotIdx];
                var (st, sub) = GeneralRecord.ToStageSub(lv);
                string slotName = GearSlotNames[slotIdx];
                string statName = GearSlotStatNames[slotIdx];
                long statBonus = slotIdx switch
                {
                    0 => lv * 240L,
                    1 => lv * 1080L,
                    2 => lv * 185L,
                    _ => 24L + lv / 2L
                };
                bool willEvolve = sub == 9 && lv < GeneralRecord.InnateMaxLevel;

                var row = new VisualElement { pickingMode = PickingMode.Ignore };
                row.AddToClassList("gen-d2-gear-row");

                // 左：装备图标按钮（左上 3 颗洗练词条品质菱钻 + 居中图标 + 左下部位名 + 右下阶数等级）
                var iconBtn = new Button(() => OpenGearEvoModal(slotIdx));
                iconBtn.AddToClassList("gen-d2-gear-row-iconbtn");
                var dmRow = new VisualElement { pickingMode = PickingMode.Ignore };
                dmRow.AddToClassList("gen-d2-diamond-row");
                dmRow.Add(new VisualElement { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-diamond").WithClass("gen-d2-dm-gold"));
                dmRow.Add(new VisualElement { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-diamond").WithClass("gen-d2-dm-purple"));
                dmRow.Add(new VisualElement { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-diamond").WithClass("gen-d2-dm-jade"));
                iconBtn.Add(dmRow);

                var ic = new VisualElement { pickingMode = PickingMode.Ignore };
                ic.AddToClassList("gen-d2-gear-row-iconimg");
                ic.AddToClassList(GearSlotIconClasses[slotIdx]);
                iconBtn.Add(ic);
                iconBtn.Add(new Label(slotName) { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-gear-row-slotname"));
                iconBtn.Add(new Label($"{st}阶{sub}级") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-gear-row-lvtag"));
                row.Add(iconBtn);

                // 中：主属性名 + 加成数值
                var mid = new VisualElement { pickingMode = PickingMode.Ignore };
                mid.AddToClassList("gen-d2-gear-row-mid");
                mid.Add(new Label(statName) { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-gear-stat-tag"));
                mid.Add(new Label($"+{statBonus:N0}") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-gear-stat-val"));
                row.Add(mid);

                // 套装共鸣牌（点它也可看 36 阶外观与洗练）
                var setPill = new VisualElement { pickingMode = PickingMode.Ignore };
                setPill.AddToClassList("gen-d2-gear-set-pill");
                setPill.Add(new Label(setTitle) { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-gear-set-title"));
                setPill.Add(new Label("4 / 4") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-gear-set-cnt"));
                row.Add(setPill);

                // 右：单个双行直点升级按钮（内置消耗，一点即升）
                var upBtn = new Button(() =>
                {
                    if (_onlineOwned != null || _selectedGeneral != g) return;
                    if (_repo.TryUpgradeGear(g, slotIdx, 1, false, out long cp, out long dp))
                    {
                        RefreshDetailView();
                        _onGrowthApplied?.Invoke(cp, dp, willEvolve
                            ? $"自带{slotName}突破至 {GeneralRecord.FormatStageShort(g.GearEnhance[slotIdx])}，外观进化！"
                            : $"自带{slotName}升至 {GeneralRecord.FormatStageShort(g.GearEnhance[slotIdx])}");
                    }
                    else _onToast?.Invoke("已达最高 36阶 10级");
                });
                upBtn.AddToClassList(willEvolve ? "gen-d2-gold-btn" : "gen-d2-bronze-btn");
                upBtn.AddToClassList("gen-d2-gear-act-btn");
                upBtn.Add(new Label(lv >= GeneralRecord.InnateMaxLevel ? "MAX" : $"强化石 x{20 + lv}") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-gear-act-cost"));
                upBtn.Add(new Label(lv >= GeneralRecord.InnateMaxLevel ? "已满阶" : (willEvolve ? "升阶" : "升级")) { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-gear-act-txt"));
                row.Add(upBtn);

                listWrap.Add(row);
            }

            // 第 5 行：自带灵玉直通条（对应参考图 1 水晶槽，一键跳左翼灵玉 36 阶养成）
            var (jSt, jSub) = GeneralRecord.ToStageSub(g.GemAverageLevel);
            var jadeRow = new VisualElement { pickingMode = PickingMode.Ignore };
            jadeRow.AddToClassList("gen-d2-gear-row");
            jadeRow.AddToClassList("gen-d2-gear-row-jade");
            var jadeIconBtn = new Button(() => SelectDetailTab(GeneralDetailTab.Jade));
            jadeIconBtn.AddToClassList("gen-d2-gear-row-iconbtn");
            var jadeIc = new VisualElement { pickingMode = PickingMode.Ignore };
            jadeIc.AddToClassList("gen-d2-gear-row-iconimg");
            jadeIc.AddToClassList("gen-d2-ic-evo-next");
            jadeIconBtn.Add(jadeIc);
            jadeIconBtn.Add(new Label("灵玉") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-gear-row-slotname"));
            jadeIconBtn.Add(new Label($"{jSt}阶{jSub}级") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-gear-row-lvtag"));
            jadeRow.Add(jadeIconBtn);

            var jadeMid = new VisualElement { pickingMode = PickingMode.Ignore };
            jadeMid.AddToClassList("gen-d2-gear-row-mid");
            jadeMid.Add(new Label($"自带灵玉 - {g.GemStream}") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-gear-stat-tag"));
            jadeMid.Add(new Label($"全属性 +{g.GemAverageLevel * 180:N0}  (加成 +{g.GemAverageLevel * 0.15f:F1}%)") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-gear-stat-sub"));
            jadeRow.Add(jadeMid);

            var jadeBtn = new Button(() => SelectDetailTab(GeneralDetailTab.Jade));
            jadeBtn.AddToClassList("gen-d2-bronze-btn");
            jadeBtn.AddToClassList("gen-d2-gear-act-btn");
            jadeBtn.Add(new Label("去升级") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-gear-act-txt"));
            jadeRow.Add(jadeBtn);
            listWrap.Add(jadeRow);

            // 第 6 行：自由锦囊位（等同参考图 1「鱼灵附身」，点击弹出横屏 4 列锦囊网格弹窗）
            bool hasStrat = g.EquippedStratagemId > 0;
            var stratRow = new VisualElement { pickingMode = PickingMode.Ignore };
            stratRow.AddToClassList("gen-d2-gear-row");
            stratRow.AddToClassList("gen-d2-gear-row-stratagem");

            var stratIconBtn = new Button(OpenStratagemModal);
            stratIconBtn.AddToClassList("gen-d2-gear-row-iconbtn");
            if (hasStrat)
            {
                var stIc = new VisualElement { pickingMode = PickingMode.Ignore };
                stIc.AddToClassList("gen-d2-gear-row-iconimg");
                stIc.AddToClassList("gen-d2-ic-stratagem");
                stratIconBtn.Add(stIc);
                stratIconBtn.Add(new Label("锦囊") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-gear-row-slotname"));
            }
            else
            {
                stratIconBtn.Add(new Label("?") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-gear-row-empty-q"));
            }
            stratRow.Add(stratIconBtn);

            var stratMid = new VisualElement { pickingMode = PickingMode.Ignore };
            stratMid.AddToClassList("gen-d2-gear-row-mid");
            stratMid.Add(new Label("自由锦囊 (唯一可穿脱位)") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-gear-stat-tag"));
            stratMid.Add(new Label(hasStrat ? $"《{g.EquippedStratagemName}》" : "暂无锦囊佩戴") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-gear-stat-val"));
            stratRow.Add(stratMid);

            var stratBtn = new Button(OpenStratagemModal);
            stratBtn.AddToClassList("gen-d2-gold-btn");
            stratBtn.AddToClassList("gen-d2-gear-act-btn");
            stratBtn.Add(new Label(hasStrat ? "更换" : "佩戴") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-gear-act-txt"));
            if (!hasStrat)
            {
                stratBtn.Add(new VisualElement { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-row-reddot"));
            }
            stratRow.Add(stratBtn);
            listWrap.Add(stratRow);

            return listWrap;
        }

        // ==================== 横屏 4 列自由锦囊网格弹窗（参考图 2 横屏宽幅版） ====================
        public void OpenStratagemModal()
        {
            if (_onlineOwned != null)
            {
                SelectGearSlot(4);
                if (_formalGrowthApp?.Growth.Store.Snapshot.RequiresItemRefresh == true)
                    SubmitFormalGrowth(new HeroGrowthIntent(6, HeroGrowthAction.LoadMore, 0, null, 0));
                return;
            }
            if (_selectedGeneral == null) return;
            _previewStratagemId = _selectedGeneral.EquippedStratagemId > 0
                ? _selectedGeneral.EquippedStratagemId
                : CollectibleStratagems[0].Id;
            SetVisible(_stratagemModal, true);
            RefreshStratagemModal();
        }

        public void CloseStratagemModal()
        {
            SetVisible(_stratagemModal, false);
        }

        private void RefreshStratagemModal()
        {
            var g = _selectedGeneral;
            if (g == null || _stratagemModalGrid == null) return;

            _stratagemModalGrid.Clear();
            var selectedMeta = CollectibleStratagems[0];
            foreach (var item in CollectibleStratagems)
            {
                if (item.Id == _previewStratagemId) { selectedMeta = item; break; }
            }

            foreach (var st in CollectibleStratagems)
            {
                var item = st;
                var owner = _repo.FindStratagemOwner(item.Id);
                bool isSelf = owner == g;
                bool isSelected = item.Id == _previewStratagemId;

                var card = new Button(() =>
                {
                    _previewStratagemId = item.Id;
                    RefreshStratagemModal();
                });
                card.AddToClassList("gen-d2-strat-card");
                card.AddToClassList(item.QualityCls);
                if (isSelected) card.AddToClassList("gen-d2-strat-card-selected");

                var body = new VisualElement { pickingMode = PickingMode.Ignore };
                body.AddToClassList("gen-d2-strat-body");
                var ic = new VisualElement { pickingMode = PickingMode.Ignore };
                ic.AddToClassList("gen-d2-strat-icon");
                ic.AddToClassList("gen-d2-ic-stratagem");
                body.Add(ic);
                card.Add(body);

                var metaRow = new VisualElement { pickingMode = PickingMode.Ignore };
                metaRow.AddToClassList("gen-d2-strat-meta-row");
                var stars = new VisualElement { pickingMode = PickingMode.Ignore };
                stars.AddToClassList("gen-d2-strat-stars");
                for (int s = 0; s < item.Stars; s++)
                {
                    stars.Add(new VisualElement { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-strat-star"));
                }
                metaRow.Add(stars);
                metaRow.Add(new Label($"x{item.Qty}") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-strat-qty"));
                card.Add(metaRow);

                card.Add(new Label(item.Name) { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-strat-name"));

                // 顶部归属横幅（还原图 2「已附身 · 诸葛亮+12」的跨将清晰归属提示）
                if (owner != null)
                {
                    string shortName = owner.DisplayName.Contains("-")
                        ? owner.DisplayName.Substring(owner.DisplayName.IndexOf('-') + 1)
                        : owner.DisplayName;
                    string ownerText = isSelf
                        ? "当前已佩戴"
                        : $"已佩戴 - {shortName}+{owner.Cultivation}";
                    var ownerBar = new Label(ownerText) { pickingMode = PickingMode.Ignore };
                    ownerBar.AddToClassList("gen-d2-strat-owner-bar");
                    if (isSelf) ownerBar.AddToClassList("gen-d2-strat-owner-self");
                    card.Add(ownerBar);
                }

                _stratagemModalGrid.Add(card);
            }

            var selOwner = _repo.FindStratagemOwner(selectedMeta.Id);
            if (_stratagemPreviewTitle != null)
            {
                string ownerSuffix = selOwner == null
                    ? "空闲可用"
                    : (selOwner == g ? "当前武将已佩戴" : $"当前归属: {selOwner.DisplayName} (点击可无损换装)");
                _stratagemPreviewTitle.text = $"[{selectedMeta.Quality}] 《{selectedMeta.Name}》   -   {ownerSuffix}";
            }
            if (_stratagemPreviewDesc != null) _stratagemPreviewDesc.text = selectedMeta.Desc;

            SetVisible(_btnStratagemUnequip, g.EquippedStratagemId > 0);
            if (_btnStratagemConfirm != null)
            {
                if (selOwner == g) _btnStratagemConfirm.text = "已佩戴";
                else if (selOwner != null) _btnStratagemConfirm.text = "无损换装";
                else _btnStratagemConfirm.text = "佩戴";
            }
        }

        private void ApplyUnequipCurrentStratagem()
        {
            var g = _selectedGeneral;
            if (g == null || g.EquippedStratagemId <= 0) return;
            string old = g.EquippedStratagemName;
            g.EquippedStratagemId = 0;
            g.EquippedStratagemName = "未装配";
            RefreshDetailView();
            _onToast?.Invoke($"已将《{old}》卸回锦囊库");
        }

        private void ApplyConfirmSelectedStratagem()
        {
            var g = _selectedGeneral;
            if (g == null) return;
            foreach (var item in CollectibleStratagems)
            {
                if (item.Id != _previewStratagemId) continue;
                if (g.EquippedStratagemId == item.Id)
                {
                    CloseStratagemModal();
                    return;
                }
                var prevOwner = _repo.EquipStratagemTransfer(g, item.Id, item.Name);
                CloseStratagemModal();
                RefreshDetailView();
                _onToast?.Invoke(prevOwner != null
                    ? $"已从 {prevOwner.DisplayName} 处无损换装《{item.Name}》给 {g.DisplayName}"
                    : $"已为 {g.DisplayName} 佩戴自由锦囊《{item.Name}》");
                return;
            }
        }

        // ==================== 横屏自带战装 36 阶外观演进 & 精炼/洗练浮层 ====================
        public void OpenGearEvoModal(int slotIndex)
        {
            if (_onlineOwned != null) return;
            _selectedGearSlot = Mathf.Clamp(slotIndex, 0, 3);
            SetVisible(_gearEvoModal, true);
            RefreshGearEvoModal();
        }

        public void CloseGearEvoModal()
        {
            SetVisible(_gearEvoModal, false);
        }

        private void RefreshGearEvoModal()
        {
            var g = _selectedGeneral;
            if (g == null || _gearEvoModalBody == null) return;
            _gearEvoModalBody.Clear();

            string slotName = GearSlotNames[_selectedGearSlot];
            if (_gearEvoModalTitle != null) _gearEvoModalTitle.text = $"自带{slotName} - 36阶演进";

            var subRow = new VisualElement { pickingMode = PickingMode.Ignore };
            subRow.AddToClassList("gen-d2-subtab-row");
            string[] subNames = { "强化", "精炼", "洗练" };
            for (int i = 0; i < 3; i++)
            {
                int idx = i;
                var btn = new Button(() => { _gearSubTab = idx; RefreshGearEvoModal(); }) { text = subNames[i] };
                btn.AddToClassList("gen-d2-subtab-btn");
                if (_gearSubTab == idx) btn.AddToClassList("gen-d2-subtab-active");
                subRow.Add(btn);
            }
            _gearEvoModalBody.Add(subRow);

            int[] arr = _gearSubTab == 1 ? g.GearRefine : g.GearEnhance;
            int curLv = arr[_selectedGearSlot];
            var (st, sub) = GeneralRecord.ToStageSub(curLv);
            int nextSt = Math.Min(GeneralRecord.InnateMaxStage, st + 1);

            if (_gearSubTab == 2)
            {
                var washBox = new VisualElement { pickingMode = PickingMode.Ignore };
                washBox.AddToClassList("gen-d2-evo-card");
                washBox.Add(new Label($"自带{slotName} - 4 条洗练词条 (可锁定 2 条)") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-evo-title"));
                washBox.Add(new Label("词条1 [红]: 最终增伤 +5.2%    词条2 [橙]: 暴击伤害 +14.5%") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-sub-hint"));
                washBox.Add(new Label("词条3 [紫]: 攻击加成 +9.8%    词条4 [蓝]: 破甲穿透 +4.6%") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-sub-hint"));
                _gearEvoModalBody.Add(washBox);

                var wRow = new VisualElement { pickingMode = PickingMode.Ignore };
                wRow.AddToClassList("gen-d2-bottom-btn-row");
                var wb1 = new Button(() => _onToast?.Invoke($"已对自带{slotName}执行词条洗练（消耗洗练石 x10）")) { text = "洗练1次" };
                wb1.AddToClassList("gen-d2-bronze-btn"); wb1.AddToClassList("gen-d2-wide-btn");
                var wb2 = new Button(() => _onToast?.Invoke($"已对自带{slotName}批量洗练10次并预览极品词条")) { text = "批量洗练" };
                wb2.AddToClassList("gen-d2-gold-btn"); wb2.AddToClassList("gen-d2-wide-btn");
                wRow.Add(wb1); wRow.Add(wb2);
                _gearEvoModalBody.Add(wRow);
                return;
            }

            AddEvolutionShowcase(
                $"自带{slotName} - 36阶外观演进",
                $"{st}阶-{GeneralRecord.RealmName(st)}{slotName}",
                st >= 36 ? "已达满阶36阶" : $"{nextSt}阶-{GeneralRecord.RealmName(nextSt)}流光{slotName}",
                st, sub, _gearEvoModalBody);

            string matName = _gearSubTab == 1 ? "精炼铁" : "强化石";
            _gearEvoModalBody.Add(new Label($"属性加成: +{curLv * 240:N0} -> +{(curLv + 1) * 240:N0}    消耗 {matName} x{20 + curLv}  铜钱 x{18500 + curLv * 120:N0}") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-sub-hint"));

            var btnRow = new VisualElement { pickingMode = PickingMode.Ignore };
            btnRow.AddToClassList("gen-d2-bottom-btn-row");
            var btn1 = new Button(() =>
            {
                if (_repo.TryUpgradeGear(g, _selectedGearSlot, 1, _gearSubTab == 1, out long cp, out long dp))
                {
                    RefreshDetailView();
                    _onGrowthApplied?.Invoke(cp, dp, $"自带{slotName}升至 {GeneralRecord.FormatStageShort(arr[_selectedGearSlot])}");
                }
                else _onToast?.Invoke("已达最高 36阶 10级");
            }) { text = _gearSubTab == 1 ? "精炼1级" : "强化1级" };
            btn1.AddToClassList("gen-d2-bronze-btn"); btn1.AddToClassList("gen-d2-wide-btn");

            int toNextStage = Math.Max(1, 10 - (sub % 10));
            var btnStage = new Button(() =>
            {
                if (_repo.TryUpgradeGear(g, _selectedGearSlot, toNextStage, _gearSubTab == 1, out long cp, out long dp))
                {
                    RefreshDetailView();
                    _onGrowthApplied?.Invoke(cp, dp, $"自带{slotName}突破至 {GeneralRecord.FormatStageShort(arr[_selectedGearSlot])}，外观进化！");
                }
                else _onToast?.Invoke("已达最高 36阶 10级");
            }) { text = "一键升阶" };
            btnStage.AddToClassList("gen-d2-gold-btn"); btnStage.AddToClassList("gen-d2-wide-btn");
            btnRow.Add(btn1); btnRow.Add(btnStage);
            _gearEvoModalBody.Add(btnRow);
        }

        private void BuildJade36Pane(GeneralRecord g)
        {
            var (st, sub) = GeneralRecord.ToStageSub(g.GemAverageLevel);
            int nextSt = Math.Min(GeneralRecord.InnateMaxStage, st + 1);
            AddEvolutionShowcase(
                $"自带灵玉 (18槽全自带，当前流派: {g.GemStream})",
                $"{st}阶-{GeneralRecord.RealmName(st)}灵玉",
                st >= 36 ? "已达巅峰36阶帝玉" : $"{nextSt}阶-{GeneralRecord.RealmName(nextSt)}流光玉",
                st, sub);

            var streamRow = new VisualElement { pickingMode = PickingMode.Ignore };
            streamRow.AddToClassList("gen-d2-subtab-row");
            for (int i = 0; i < 4; i++)
            {
                string stName = GemStreams[i];
                var sb = new Button(() => { g.GemStream = stName; RebuildDynamicTabPane(); _onToast?.Invoke($"已免费切换自带灵玉流派为【{stName}】，保留当前阶数"); }) { text = stName.Split('-')[0] };
                sb.AddToClassList("gen-d2-subtab-btn");
                if (g.GemStream == stName) sb.AddToClassList("gen-d2-subtab-active");
                streamRow.Add(sb);
            }
            _paneDynamic.Add(streamRow);
            _paneDynamic.Add(new Label($"无需收集实体宝石，消耗研磨砂 x{10 + g.GemAverageLevel} 直接升级，免费切换流派") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-sub-hint"));

            var btnRow = new VisualElement { pickingMode = PickingMode.Ignore };
            btnRow.AddToClassList("gen-d2-bottom-btn-row");
            var b1 = new Button(() =>
            {
                if (_repo.TryUpgradeGem(g, 1, out long cp, out long dp))
                {
                    RefreshDetailView();
                    _onGrowthApplied?.Invoke(cp, dp, $"自带灵玉升至 {g.GemAppearanceName}");
                }
                else _onToast?.Invoke("灵玉已达最高 36阶 10级");
            }) { text = "打磨1级" };
            b1.AddToClassList("gen-d2-bronze-btn"); b1.AddToClassList("gen-d2-wide-btn");
            var b2 = new Button(() =>
            {
                if (_repo.TryUpgradeGem(g, 10, out long cp, out long dp))
                {
                    RefreshDetailView();
                    _onGrowthApplied?.Invoke(cp, dp, $"自带灵玉跃升至 {g.GemAppearanceName}");
                }
                else _onToast?.Invoke("灵玉已达最高 36阶 10级");
            }) { text = "一键升阶" };
            b2.AddToClassList("gen-d2-gold-btn"); b2.AddToClassList("gen-d2-wide-btn");
            btnRow.Add(b1); btnRow.Add(b2);
            _paneDynamic.Add(btnRow);
        }

        private void BuildSeal36Pane(GeneralRecord g)
        {
            var (st, sub) = GeneralRecord.ToStageSub(g.SealRank);
            int nextSt = Math.Min(GeneralRecord.InnateMaxStage, st + 1);
            AddEvolutionShowcase(
                $"自带本命将印兵符 (36阶全队光环)",
                $"{st}阶-{GeneralRecord.RealmName(st)}将印",
                st >= 36 ? "已达巅峰36阶传国龙玺" : $"{nextSt}阶-{GeneralRecord.RealmName(nextSt)}帅印",
                st, sub);

            var kindRow = new VisualElement { pickingMode = PickingMode.Ignore };
            kindRow.AddToClassList("gen-d2-subtab-row");
            foreach (var sk in SealKinds)
            {
                var captured = sk;
                var kb = new Button(() => { g.SealKind = captured.Id; RebuildDynamicTabPane(); _onToast?.Invoke($"已免费切换将印形态为【{captured.Name}】：{captured.Desc}"); }) { text = captured.Name };
                kb.AddToClassList("gen-d2-subtab-btn");
                if (g.SealKind == captured.Id) kb.AddToClassList("gen-d2-subtab-active");
                kindRow.Add(kb);
            }
            _paneDynamic.Add(kindRow);
            _paneDynamic.Add(new Label($"全队光环加成: +{g.SealRank * 0.04f:F2}%    消耗将印碎片 x{20 + g.SealRank * 5}  铸魂粉 x{10 + g.SealRank * 3}") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-sub-hint"));

            var btnRow = new VisualElement { pickingMode = PickingMode.Ignore };
            btnRow.AddToClassList("gen-d2-bottom-btn-row");
            var b1 = new Button(() =>
            {
                if (_repo.TryUpgradeSeal(g, 1, out long cp, out long dp))
                {
                    RefreshDetailView();
                    _onGrowthApplied?.Invoke(cp, dp, $"自带将印升至 {g.SealAppearanceName}");
                }
                else _onToast?.Invoke("将印已达最高 36阶 10级");
            }) { text = "进阶1级" };
            b1.AddToClassList("gen-d2-bronze-btn"); b1.AddToClassList("gen-d2-wide-btn");
            var b2 = new Button(() =>
            {
                if (_repo.TryUpgradeSeal(g, 10, out long cp, out long dp))
                {
                    RefreshDetailView();
                    _onGrowthApplied?.Invoke(cp, dp, $"自带将印跃升至 {g.SealAppearanceName}");
                }
                else _onToast?.Invoke("将印已达最高 36阶 10级");
            }) { text = "一键升阶" };
            b2.AddToClassList("gen-d2-gold-btn"); b2.AddToClassList("gen-d2-wide-btn");
            btnRow.Add(b1); btnRow.Add(b2);
            _paneDynamic.Add(btnRow);
        }

        private void BuildPotentialPane(GeneralRecord g)
        {
            var box = new VisualElement { pickingMode = PickingMode.Ignore };
            box.AddToClassList("gen-d2-recess-box");
            var left = new VisualElement { pickingMode = PickingMode.Ignore };
            left.AddToClassList("gen-d2-box-left");

            var titleLine = new VisualElement { pickingMode = PickingMode.Ignore };
            titleLine.AddToClassList("gen-d2-title-line");
            titleLine.Add(new Label("资质潜力") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-box-title"));
            titleLine.Add(new Label($"{g.PotentialLevel} / 20") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-box-val-gold"));
            left.Add(titleLine);

            var track = new VisualElement { pickingMode = PickingMode.Ignore };
            track.AddToClassList("gen-d2-bar-track");
            var fill = new VisualElement { pickingMode = PickingMode.Ignore };
            fill.AddToClassList("gen-d2-bar-fill");
            fill.style.width = Length.Percent(Mathf.Clamp01(g.PotentialLevel / 20f) * 100f);
            track.Add(fill);
            left.Add(track);

            left.Add(new Label($"原生资质 {g.Aptitude}  |  升级四维成长 +{g.PotentialLevel * 1.5f:F1}%") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-sub-hint"));
            left.Add(new Label($"下次训练消耗: 练兵令 x{4 + g.PotentialLevel}  铜钱 x{16000 + g.PotentialLevel * 1400:N0}") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-sub-hint"));
            box.Add(left);

            var actions = new VisualElement { pickingMode = PickingMode.Ignore };
            actions.AddToClassList("gen-d2-box-actions");
            var trainBtn = new Button(ApplyTrainPotential) { text = "潜力训练" };
            trainBtn.AddToClassList("gen-d2-gold-btn");
            actions.Add(trainBtn);
            box.Add(actions);
            _paneDynamic.Add(box);

            var detailCard = new VisualElement { pickingMode = PickingMode.Ignore };
            detailCard.AddToClassList("gen-d2-evo-card");
            detailCard.Add(new Label("资质成长深度增益预览") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-evo-title"));
            detailCard.Add(new Label($"当前四维成长系数: 1.{g.PotentialLevel * 15:D3}x   (每级永久抬升全等级成长 1.5%)") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-sub-hint"));
            detailCard.Add(new Label("满 20 级可永久放大攻/防/血/速全维度成长，免费重生时 100% 返还全部练兵令。") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-sub-hint"));
            _paneDynamic.Add(detailCard);
        }

        private void BuildBondPane(GeneralRecord g)
        {
            var bondView = new GeneralBondView();
            var cards = new List<GeneralBondCardData>();
            var partner1 = _repo.All.Count > 1 ? _repo.All[(_repo.All.Count + g.Id) % _repo.All.Count] : g;
            var partner2 = _repo.All.Count > 2 ? _repo.All[(_repo.All.Count + g.Id + 3) % _repo.All.Count] : g;

            var primaryChip = new GeneralBondHeroChip { GeneralId = g.Id, Name = g.DisplayName, Stars = g.StarLevel, Level = g.Level, Owned = true };
            cards.Add(new GeneralBondCardData
            {
                Id = "bond_1", Name = "同僚之谊", IsActive = true, ActiveStars = g.StarLevel,
                StatusText = $"已激活 {g.StarLevel}星",
                SummaryLine = $"{g.StarLevel}星羁绊: 攻击提升 +{g.StarLevel * 2.5f:F1}%",
                PrimaryHero = primaryChip,
                PartnerHero = new GeneralBondHeroChip { GeneralId = partner1.Id, Name = partner1.DisplayName, Stars = partner1.StarLevel, Level = partner1.Level, Owned = true },
                TierLines = new[]
                {
                    "一星羁绊: 攻击提升 +2.5%", "二星羁绊: 攻击提升 +5.0%", "三星羁绊: 攻击提升 +7.5%",
                    "四星羁绊: 攻击提升 +10.0%", "五星羁绊: 攻击提升 +12.5%"
                }
            });
            cards.Add(new GeneralBondCardData
            {
                Id = "bond_2", Name = "并肩破阵", IsActive = g.StarLevel >= 3, ActiveStars = Math.Min(g.StarLevel, partner2.StarLevel),
                StatusText = g.StarLevel >= 3 ? $"已激活 {Math.Min(g.StarLevel, partner2.StarLevel)}星" : "未激活",
                SummaryLine = "一星羁绊: 兵力提升 +3.0%  防御提升 +2.0%",
                PrimaryHero = primaryChip,
                PartnerHero = new GeneralBondHeroChip { GeneralId = partner2.Id, Name = partner2.DisplayName, Stars = partner2.StarLevel, Level = partner2.Level, Owned = g.StarLevel >= 3 },
                TierLines = new[]
                {
                    "一星羁绊: 兵力提升 +3.0%  防御提升 +2.0%", "二星羁绊: 兵力提升 +5.5%  防御提升 +3.5%",
                    "三星羁绊: 兵力提升 +8.0%  防御提升 +5.0%", "四星羁绊: 兵力提升 +11.0%  防御提升 +7.0%",
                    "五星羁绊: 兵力提升 +15.0%  防御提升 +10.0%"
                }
            });
            bondView.Show(cards);
            _paneDynamic.Add(bondView);
        }

        private void BuildTalentPane(GeneralRecord g)
        {
            var talentView = new GeneralTalentView();
            string[] branchKeys = { "pojun", "tiebi", "qimou" };
            string[] branchTitles = { "破\n军\n重\n天", "铁\n壁\n重\n天", "奇\n谋\n重\n天" };
            int bi = Array.IndexOf(branchKeys, _formalTalentBranch);
            if (bi < 0) bi = 0;

            void RenderOfflineTalent()
            {
                int totalInBranch = g.TalentBranchLv[bi];
                var nodes = new List<GeneralTalentNodeData>(5);
                for (int i = 0; i < 5; i++)
                {
                    int nodeLv = Mathf.Clamp(totalInBranch - i * 5, 0, 5);
                    bool unlocked = i == 0 || Mathf.Clamp(totalInBranch - (i - 1) * 5, 0, 5) >= 3;
                    string bonus = bi switch
                    {
                        0 => i == 4 ? "破军终极+12%" : $"攻击+{(i + 1) * 450}",
                        1 => i == 4 ? "铁壁终极+12%" : $"防御+{(i + 1) * 320}",
                        _ => i == 4 ? "奇谋终极+12%" : $"兵力+{(i + 1) * 2800}"
                    };
                    nodes.Add(new GeneralTalentNodeData
                    {
                        BranchKey = branchKeys[bi], NodeIndex = i + 1, Level = nodeLv, MaxLevel = 5,
                        Unlocked = unlocked, BonusLabel = bonus, IsUltimate = i == 4
                    });
                }
                int sel = Mathf.Clamp(_formalTalentNode, 1, 5);
                var selNode = nodes[sel - 1];
                talentView.Show(new GeneralTalentBranchState
                {
                    SelectedBranch = branchKeys[bi], BranchVerticalTitle = branchTitles[bi], SelectedNodeIndex = sel,
                    Nodes = nodes, PrimaryCostName = "天赋石", PrimaryCostNeed = selNode.Level >= 5 ? 0 : 10 + sel * 5,
                    CopperCostNeed = selNode.Level >= 5 ? 0 : 12000 * sel, HasOwnedCounts = false,
                    CanActivate = selNode.Unlocked && selNode.Level < 5,
                    BlockReason = !selNode.Unlocked ? "前一节点达到 3 级后开放" : "该节点已满级",
                    TotalBonusSummary = $"破军 {g.TalentBranchLv[0]}/25  铁壁 {g.TalentBranchLv[1]}/25  奇谋 {g.TalentBranchLv[2]}/25"
                });
            }

            talentView.BranchSelected += b =>
            {
                _formalTalentBranch = b;
                _formalTalentNode = 1;
                bi = Math.Max(0, Array.IndexOf(branchKeys, b));
                RenderOfflineTalent();
            };
            talentView.NodeSelected += (_, idx) => { _formalTalentNode = idx; RenderOfflineTalent(); };
            talentView.ActivateRequested += (_, _) =>
            {
                if (g.TalentBranchLv[bi] < 25)
                {
                    g.TalentBranchLv[bi]++;
                    RefreshDetailView();
                    _onGrowthApplied?.Invoke(0, 12500, $"激活天赋节点至 {g.TalentBranchLv[bi]}/25");
                }
                else _onToast?.Invoke("该分支天赋已满级");
            };
            talentView.BlockedActionClicked += msg => _onToast?.Invoke(msg);
            talentView.SummaryClicked += summary => _onToast?.Invoke($"当前天赋总加成: {summary}");
            RenderOfflineTalent();
            _paneDynamic.Add(talentView);
        }

        private void BuildRebirthPane(GeneralRecord g)
        {
            var box = new VisualElement { pickingMode = PickingMode.Ignore };
            box.AddToClassList("gen-d2-evo-card");
            box.Add(new Label("武将免费重生与无损继承") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-evo-title"));
            box.Add(new Label("1. 自带四件套、灵玉、神器、将印、等级、潜力、神将、觉醒、技能、天赋全部复位至初始状态；") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-sub-hint"));
            box.Add(new Label("2. 100% 按真实消耗流水返还全部道具与铜钱，星级与本体碎片完整保留；") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-sub-hint"));
            box.Add(new Label($"3. 唯一拆回背包的穿戴实体: {(g.EquippedStratagemId > 0 ? $"《{g.EquippedStratagemName}》" : "无")}") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-sub-hint"));
            _paneDynamic.Add(box);

            var rbBtn = new Button(() =>
            {
                _repo.FreeRebirth(g, out string detached);
                RefreshDetailView();
                _onToast?.Invoke(detached != null
                    ? $"{g.DisplayName} 免费重生完成！已全额返还材料，并将锦囊《{detached}》退回背包"
                    : $"{g.DisplayName} 免费重生完成！已全额返还全部养成材料");
            }) { text = "免费重生 (100%返还材料)" };
            rbBtn.AddToClassList("gen-d2-gold-btn");
            _paneDynamic.Add(rbBtn);
        }

        private void AddEvolutionShowcase(string title, string curName, string nextName, int stage, int sub, VisualElement host = null)
        {
            var card = new VisualElement { pickingMode = PickingMode.Ignore };
            card.AddToClassList("gen-d2-evo-card");
            card.Add(new Label(title) { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-evo-title"));

            var cmp = new VisualElement { pickingMode = PickingMode.Ignore };
            cmp.AddToClassList("gen-d2-evo-compare");

            var leftSlot = new VisualElement { pickingMode = PickingMode.Ignore };
            leftSlot.AddToClassList("gen-d2-evo-slot");
            var lImg = new VisualElement { pickingMode = PickingMode.Ignore };
            lImg.AddToClassList("gen-d2-evo-img"); lImg.AddToClassList("gen-d2-ic-evo-cur");
            leftSlot.Add(lImg);
            leftSlot.Add(new Label(curName) { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-evo-caption"));

            var arrow = new Label(">>") { pickingMode = PickingMode.Ignore };
            arrow.AddToClassList("gen-d2-evo-arrow");

            var rightSlot = new VisualElement { pickingMode = PickingMode.Ignore };
            rightSlot.AddToClassList("gen-d2-evo-slot");
            var rImg = new VisualElement { pickingMode = PickingMode.Ignore };
            rImg.AddToClassList("gen-d2-evo-img"); rImg.AddToClassList("gen-d2-ic-evo-next");
            rightSlot.Add(rImg);
            rightSlot.Add(new Label(nextName) { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-evo-caption-gold"));

            cmp.Add(leftSlot); cmp.Add(arrow); cmp.Add(rightSlot);
            card.Add(cmp);

            var track = new VisualElement { pickingMode = PickingMode.Ignore };
            track.AddToClassList("gen-d2-evo-bar-track");
            var fill = new VisualElement { pickingMode = PickingMode.Ignore };
            fill.AddToClassList("gen-d2-evo-bar-fill");
            fill.style.width = Length.Percent((sub / 10f) * 100f);
            track.Add(fill);
            track.Add(new Label($"当前 {stage}阶 {sub}/10级 (满10级外观进化)") { pickingMode = PickingMode.Ignore }.WithClass("gen-d2-evo-bar-text"));
            card.Add(track);
            (host ?? _paneDynamic).Add(card);
        }

        private static string BuildVerticalTitle(string name, int cult)
        {
            var sb = new StringBuilder();
            string clean = (name ?? string.Empty).Replace(" ", "");
            for (int i = 0; i < clean.Length; i++)
            {
                if (i > 0) sb.Append('\n');
                sb.Append(clean[i]);
            }
            if (cult > 0)
            {
                sb.Append("\n+").Append(cult);
            }
            return sb.ToString();
        }

        private static string GetTroopIconClass(string troop) => troop switch
        {
            "spear" => "gen-troop-ic-spear",
            "shield" => "gen-troop-ic-shield",
            "cav" => "gen-troop-ic-cav",
            "archer" => "gen-troop-ic-archer",
            _ => "gen-troop-ic-all"
        };

        private static string GetPortraitClass(string troop) => troop switch
        {
            "shield" => "gen-portrait-shield",
            "cav" => "gen-portrait-cav",
            "archer" => "gen-portrait-archer",
            _ => "gen-portrait-spear"
        };

        private static string FormatCompactPower(long v)
        {
            if (v >= 100000000L) return $"{v / 100000000.0:F2}亿";
            if (v >= 10000L) return $"{v / 10000.0:F1}万";
            return v.ToString("N0");
        }

        private void BindPreviewAction(Button button, Action action)
        {
            if (button == null) return;
            _previewActionButtons.Add(button);
            BindClick(button, () =>
            {
                if (_onlineOwned == null) action();
            });
        }

        private static void BindClick(Button btn, Action action)
        {
            if (btn != null && action != null) btn.clicked += action;
        }

        private static void SetVisible(VisualElement el, bool visible)
        {
            if (el == null) return;
            if (visible) el.RemoveFromClassList(HiddenClass);
            else el.AddToClassList(HiddenClass);
        }

        private static void SetClass(VisualElement el, string cls, bool enabled)
        {
            if (el == null) return;
            if (enabled) el.AddToClassList(cls);
            else el.RemoveFromClassList(cls);
        }
    }

    internal static class VisualElementClassExt
    {
        public static T WithClass<T>(this T el, string cls) where T : VisualElement
        {
            el.AddToClassList(cls);
            return el;
        }
    }
}
