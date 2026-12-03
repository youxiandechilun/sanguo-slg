using System;
using System.Collections.Generic;
using Sanguo.App;
using Sanguo.Config;
using Sanguo.Core;
using Sanguo.Domains.Account;
using Sanguo.Domains.Inventory;
using Sanguo.MainCity;
using Sanguo.WorldMap;
using UnityEngine;
using UnityEngine.SceneManagement;
using UnityEngine.UIElements;

namespace Sanguo.UI
{
    public enum HudSceneMode
    {
        MainCity,
        WorldMap
    }

    public enum MainCityChatChannel
    {
        World,
        System,
        Legion,
        Friends
    }

    /// <summary>
    /// 主城与世界地图统一常驻原创三国 UI Toolkit 控制器：
    /// - 切换主城 / 世界地图时，顶部通栏、左侧活动抽屉、右下角 L 型菜单与左下角聊天条全程保持不变，
    ///   仅最右上角古铜祥云大钮在「世界」与「回城」之间切换；
    /// - 左侧「展开活动」抽屉采用轻薄微透底（无厚重黑框阴影），内含邮件与狂欢活动；
    /// - 新版左侧大聊天窗采用左全高消息面板（头像/阵营/贵族/时间）+ 底栏输入 + 右侧外挂竖排频道与屏蔽列表；
    /// - 同时支持对接 MainCitySceneRenderer 与 WorldMapStreamRenderer 防 UI 穿透拦截。
    /// </summary>
    [RequireComponent(typeof(UIDocument))]
    public sealed class MainCityHudController : MonoBehaviour
    {
        private const string MainCitySceneName = "MainCity";
        private const string WorldMapSceneName = "CampaignMap";
        private const string HiddenClass = "sg-hidden";
        private const string ToggleCollapsedClass = "mc-toggle-btn-collapsed";
        private const string ChatTabActiveClass = "mc-chat-tab-active";
        private const float ToastSeconds = 2.0f;

        private sealed class ChatEntry
        {
            public string Nation;
            public string AvatarGlyph;
            public string Sender;
            public int VipLevel;
            public string Time;
            public string Body;
        }

        [SerializeField] private HudSceneMode sceneMode = HudSceneMode.MainCity;
        [SerializeField] private MainCitySceneRenderer cityRenderer;
        [SerializeField] private WorldMapStreamRenderer worldMapRenderer;
        [SerializeField] private UnityGameAppHost appHost;

        private UIDocument _document;
        private VisualElement _root;

        private Label _lordNameLabel;
        private VisualElement _accountExpFill;
        private Label _lordVipLabel;
        private Label _lordLevelBadge;
        private Label _lordPowerLabel;
        private Label _copperLabel;
        private Label _staminaLabel;
        private Label _jadeLabel;
        private Label _worldCharLeft;
        private Label _worldCharRight;
        private Label _worldStageBadge;

        private VisualElement _eventsDrawer;
        private Label _eventsTabLabel;
        private VisualElement _rightIconCol;
        private VisualElement _bottomIconRow;
        private Button _toggleDockBtn;

        private VisualElement _chatDrawer;
        private Label _chatPreviewLabel;
        private ScrollView _chatMessageList;
        private TextField _chatInputField;
        private Button _tabWorld;
        private Button _tabSystem;
        private Button _tabLegion;
        private Button _tabFriends;

        private VisualElement _generalsRedDot;
        private VisualElement _tasksRedDot;
        private VisualElement _legionRedDot;
        private VisualElement _mailRedDot;
        private VisualElement _eventsRedDot;

        private VisualElement _toastBanner;
        private Label _toastText;
        private float _toastTimer;

        private VisualElement _powerFlameBg;
        private VisualElement _powerTitleWrap;
        private VisualElement _powerTitleGlow;
        private VisualElement _powerTitleSheen;

        private GeneralsPanelController _generalsPanel;
        private long _displayCopper = 248000000L;
        private long _displayTotalPower = 138070000L;

        private WorldMapCameraController _worldCameraController;
        private bool _boundToCityRenderer;
        private bool _boundToWorldMap;
        private bool _boundToApp;
        private bool _dockCollapsed;
        private bool _eventsOpen;
        private bool _chatOpen;
        private bool _worldFullMapView;
        private int _quickPhraseIdx;
        private int _emojiIdx;
        private MainCityChatChannel _activeChannel = MainCityChatChannel.World;
        private readonly char[] _numBuf = new char[24];

        private static readonly string[] QuickPhrases =
        {
            "诸位主公，晚上 8 点洛阳皇城赛准时集结!",
            "军团兄弟速来支援关隘攻城!",
            "求好友切磋演武阵容，互相点赞!"
        };

        private static readonly string[] TextEmotes =
        {
            "[抱拳]", "[大笑]", "[威武]", "[出征]"
        };

        private readonly Dictionary<MainCityChatChannel, List<ChatEntry>> _chatMessages =
            new Dictionary<MainCityChatChannel, List<ChatEntry>>
            {
                {
                    MainCityChatChannel.World,
                    new List<ChatEntry>
                    {
                        new ChatEntry { Nation = "蜀", AvatarGlyph = "剑", Sender = "剑道尘心", VipLevel = 15, Time = "20:29", Body = "诸位主公，今晚洛阳皇城赛大家记得提前补满兵力与粮草!" },
                        new ChatEntry { Nation = "汉", AvatarGlyph = "主", Sender = "汉室主公", VipLevel = 5, Time = "21:55", Body = "社稷驿站刚领完军饷，准备带队直取虎牢关!" },
                        new ChatEntry { Nation = "吴", AvatarGlyph = "谋", Sender = "江东周郎", VipLevel = 12, Time = "22:08", Body = "水军营已整备完毕，欢迎同盟军团协同推进!" }
                    }
                },
                {
                    MainCityChatChannel.System,
                    new List<ChatEntry>
                    {
                        new ChatEntry { Nation = "系", AvatarGlyph = "官", Sender = "三国军机处", VipLevel = 0, Time = "20:00", Body = "欢迎主公驾临三国主城，点击右上角「世界」可随时切换九州大地图，主界面常驻不变。" }
                    }
                },
                {
                    MainCityChatChannel.Legion,
                    new List<ChatEntry>
                    {
                        new ChatEntry { Nation = "军", AvatarGlyph = "帅", Sender = "大汉龙骧团长", VipLevel = 14, Time = "21:15", Body = "本周日 20:00 洛阳攻门战全员上线，攻破城门全团领元宝分红!" }
                    }
                },
                {
                    MainCityChatChannel.Friends,
                    new List<ChatEntry>
                    {
                        new ChatEntry { Nation = "蜀", AvatarGlyph = "赵", Sender = "常山赵子龙", VipLevel = 10, Time = "21:40", Body = "主公，校场切磋一局否? 刚升了七星龙胆枪。" }
                    }
                }
            };

        public HudSceneMode SceneMode => sceneMode;
        public GeneralsPanelController Generals => _generalsPanel;
        public bool IsSubPageOpen => _generalsPanel != null && _generalsPanel.CurrentLayer != GeneralsViewLayer.Closed;
        public bool IsDockCollapsed => _dockCollapsed;
        public bool IsEventsOpen => _eventsOpen;
        public bool IsChatOpen => _chatOpen;
        public MainCityChatChannel ActiveChatChannel => _activeChannel;

        private void OnEnable()
        {
            _document = GetComponent<UIDocument>();
            BindUiElements();
            ApplySceneModeVisuals();
            TryBindSceneRenderers();
            TryBindGameApp();
            RenderChatMessages();
        }

        private void Start()
        {
            TryBindSceneRenderers();
            TryBindGameApp();
        }

        private void Update()
        {
            TryBindSceneRenderers();
            if (!_boundToApp) TryBindGameApp();

            StepPowerCalligraphyShimmer(Time.unscaledTime);

            if (_toastTimer > 0f)
            {
                _toastTimer -= Time.unscaledDeltaTime;
                if (_toastTimer <= 0f && _toastBanner != null)
                {
                    _toastBanner.AddToClassList(HiddenClass);
                }
            }
        }

        /// <summary>
        /// 零 GC 驱动行楷江湖体「战斗力」动态闪烁呼吸、金光流转扫光与背后烈焰脉动。
        /// </summary>
        public void StepPowerCalligraphyShimmer(float timeSec)
        {
            // 纯基于字形 Alpha 的高频金光呼吸 + 烈焰闪烁（无生硬矩形扫光块）
            float pulse = 0.5f + 0.5f * Mathf.Sin(timeSec * 5.2f);
            float sparkle = 0.5f + 0.5f * Mathf.Sin(timeSec * 14.3f + 0.6f);
            float burst = Mathf.Pow(pulse, 1.8f);
            float glowAlpha = Mathf.Clamp01(0.08f + burst * 0.72f + sparkle * 0.20f);

            if (_powerTitleGlow != null)
            {
                _powerTitleGlow.style.opacity = glowAlpha;
            }

            if (_powerTitleWrap != null)
            {
                float s = 1.0f + burst * 0.038f;
                _powerTitleWrap.style.scale = new StyleScale(new Scale(new Vector3(s, s, 1f)));
            }

            if (_powerFlameBg != null)
            {
                _powerFlameBg.style.opacity = 0.72f + burst * 0.28f;
            }
        }

        private void OnDisable()
        {
            if (cityRenderer != null)
            {
                cityRenderer.BuildingClicked -= OnBuildingClicked;
                if (cityRenderer.CameraController != null)
                {
                    cityRenderer.CameraController.IsPointerBlockedByUi = null;
                }
            }
            _boundToCityRenderer = false;

            if (_worldCameraController != null)
            {
                _worldCameraController.IsPointerBlockedByUi = null;
            }
            _boundToWorldMap = false;

            if (_boundToApp && appHost != null && appHost.App != null)
            {
                appHost.App.Account.Store.Changed -= OnAccountChanged;
                appHost.App.Inventory.Store.Changed -= OnInventoryChanged;
                appHost.App.RedPoints.CountChanged -= OnRedPointChanged;
            }
            _boundToApp = false;
        }

        public void SetSceneMode(HudSceneMode mode)
        {
            sceneMode = mode;
            ApplySceneModeVisuals();
        }

        public void BindUiElements()
        {
            _root = _document != null ? _document.rootVisualElement : null;
            if (_root == null) return;

            _lordNameLabel = _root.Q<Label>("lordNameLabel");
            _accountExpFill = _root.Q<VisualElement>("accountExpFill");
            _lordVipLabel = _root.Q<Label>("lordVipLabel");
            _lordLevelBadge = _root.Q<Label>("lordLevelBadge");
            _lordPowerLabel = _root.Q<Label>("lordPowerLabel");
            _copperLabel = _root.Q<Label>("copperValueLabel");
            _staminaLabel = _root.Q<Label>("staminaValueLabel");
            _jadeLabel = _root.Q<Label>("jadeValueLabel");
            _worldCharLeft = _root.Q<Label>("worldCharLeft");
            _worldCharRight = _root.Q<Label>("worldCharRight");
            _worldStageBadge = _root.Q<Label>("worldStageBadge");

            _eventsDrawer = _root.Q<VisualElement>("eventsDrawer");
            _eventsTabLabel = _root.Q<Label>("eventsTabLabel");
            _rightIconCol = _root.Q<VisualElement>("rightIconCol");
            _bottomIconRow = _root.Q<VisualElement>("bottomIconRow");
            _toggleDockBtn = _root.Q<Button>("toggleDockBtn");

            _chatDrawer = _root.Q<VisualElement>("chatDrawer");
            _chatPreviewLabel = _root.Q<Label>("chatPreviewLabel");
            _chatMessageList = _root.Q<ScrollView>("chatMessageList");
            _chatInputField = _root.Q<TextField>("chatInputField");
            if (_chatInputField != null)
            {
                _chatInputField.textEdition.placeholder = "请输入内容:";
            }

            _tabWorld = _root.Q<Button>("chatTabWorld");
            _tabSystem = _root.Q<Button>("chatTabSystem");
            _tabLegion = _root.Q<Button>("chatTabLegion");
            _tabFriends = _root.Q<Button>("chatTabFriends");

            _generalsRedDot = _root.Q<VisualElement>("generalsRedDot");
            _tasksRedDot = _root.Q<VisualElement>("tasksRedDot");
            _legionRedDot = _root.Q<VisualElement>("legionRedDot");
            _mailRedDot = _root.Q<VisualElement>("mailRedDot");
            _eventsRedDot = _root.Q<VisualElement>("eventsRedDot");

            _toastBanner = _root.Q<VisualElement>("toastBanner");
            _toastText = _root.Q<Label>("toastText");

            _powerFlameBg = _root.Q<VisualElement>("powerFlameBg");
            _powerTitleWrap = _root.Q<VisualElement>("powerTitleWrap");
            _powerTitleGlow = _root.Q<VisualElement>("powerTitleGlow");
            _powerTitleSheen = _root.Q<VisualElement>("powerTitleSheen");
            StepPowerCalligraphyShimmer(0.35f);

            // 顶部按钮（右上角在「世界」与「回城」之间切换）
            BindButton("worldEmblemBtn", ToggleMainCityAndWorldMap);
            BindButton("vipButton", () => ShowToast("贵族 VIP 特权界面"));
            BindButton("addCopperBtn", () => ShowToast("铜钱获取入口"));
            BindButton("addStaminaBtn", () => ShowToast("体力补充与三餐领取"));
            BindButton("addJadeBtn", () => ShowToast("元宝充值商店"));

            // 左侧展开活动抽屉（含邮件）
            BindButton("eventsTabBtn", ToggleEventsDrawer);
            BindButton("mailBtn", () => ShowToast("打开邮箱（收件箱与战报奖励）"));
            BindButton("welfareBtn", () => ShowToast("打开开服狂欢与福利活动"));

            // 右下角 L 型菜单组 + 折叠圆钮
            BindButton("toggleDockBtn", ToggleDockCollapsed);
            BindButton("btnMinimap", OnMinimapButtonClicked);
            BindButton("btnGenerals", OpenGeneralsRoster);
            BindButton("btnTasks", () => ShowToast("打开【日常活跃与主线任务】"));
            BindButton("btnBag", () => ShowToast("打开【主公背包】"));
            BindButton("btnLord", () => FocusBuildingAndToast("generals", "打开【主公养成】"));
            BindButton("btnBeauties", () => ShowToast("打开【红颜府邸】"));
            BindButton("btnShop", () => ShowToast("打开【常设商城】"));
            BindButton("btnLegion", () => FocusBuildingAndToast("legion", "打开【军团与洛阳皇城赛】"));
            BindButton("btnDungeons", () => FocusBuildingAndToast("training", "打开【校场副本与爬塔】"));

            // 初始化二级页面：双层武将 UI（位于顶部永久常驻通栏正下方）
            var repo = GeneralRosterRepository.LoadDefault();
            _displayTotalPower = Math.Max(138070000L, repo.ComputeTotalRosterPower());
            _generalsPanel = new GeneralsPanelController(
                _root,
                repo,
                OnGeneralGrowthApplied,
                ShowToast,
                ApplySceneModeVisuals);
            RefreshDisplayedPowerAndCopper();

            // 左下角聊天条与新版全高大聊天窗
            BindButton("chatOpenBtn", ToggleChatDrawer);
            BindButton("chatCloseBtn", CloseChatDrawer);
            BindButton("chatSendBtn", SendCurrentChatInput);
            BindButton("chatVoiceBtn", InsertQuickPhrase);
            BindButton("chatEmojiBtn", InsertTextEmote);
            BindButton("chatBlockListBtn", () => ShowToast("当前屏蔽列表为空"));
            BindButton("chatTabWorld", () => SelectChatChannel(MainCityChatChannel.World));
            BindButton("chatTabSystem", () => SelectChatChannel(MainCityChatChannel.System));
            BindButton("chatTabLegion", () => SelectChatChannel(MainCityChatChannel.Legion));
            BindButton("chatTabFriends", () => SelectChatChannel(MainCityChatChannel.Friends));

            var strip = _root.Q<VisualElement>("chatPreviewStrip");
            if (strip != null) strip.RegisterCallback<ClickEvent>(_ => ToggleChatDrawer());

            var backdrop = _root.Q<VisualElement>("chatBackdropClose");
            if (backdrop != null) backdrop.RegisterCallback<ClickEvent>(_ => CloseChatDrawer());
        }

        private void ApplySceneModeVisuals()
        {
            if (IsSubPageOpen)
            {
                if (_worldCharLeft != null) _worldCharLeft.text = "返";
                if (_worldCharRight != null) _worldCharRight.text = "回";
                SetVisible(_worldStageBadge, false);
                return;
            }

            bool isWorld = sceneMode == HudSceneMode.WorldMap;
            if (_worldCharLeft != null) _worldCharLeft.text = isWorld ? "回" : "世";
            if (_worldCharRight != null) _worldCharRight.text = isWorld ? "城" : "界";
            SetVisible(_worldStageBadge, !isWorld);
        }

        public void ToggleMainCityAndWorldMap()
        {
            if (_generalsPanel != null && _generalsPanel.HandleBackNavigation())
            {
                return;
            }

            if (sceneMode == HudSceneMode.WorldMap)
            {
                OpenSceneOrToast(MainCitySceneName);
            }
            else
            {
                OpenSceneOrToast(WorldMapSceneName);
            }
        }

        public void OpenGeneralsRoster()
        {
            SetEventsOpen(false);
            SetChatOpen(false);
            _generalsPanel?.OpenRosterLayer();
        }

        private void OnGeneralGrowthApplied(long copperSpent, long powerDelta, string message)
        {
            _displayCopper = Math.Max(0L, _displayCopper - copperSpent);
            _displayTotalPower += powerDelta;
            RefreshDisplayedPowerAndCopper();
            ShowToast(message);
        }

        public void SetAccountExpProgress(float normalized01)
        {
            if (_accountExpFill == null) return;
            float clamped = Mathf.Clamp01(normalized01) * 100f;
            _accountExpFill.style.width = Length.Percent(clamped);
        }

        private void RefreshDisplayedPowerAndCopper()
        {
            if (_lordPowerLabel != null)
            {
                _lordPowerLabel.text = _displayTotalPower >= 10000L
                    ? $"{_displayTotalPower / 10000L}万"
                    : _displayTotalPower.ToString("N0");
            }

            if (_copperLabel != null && !_boundToApp)
            {
                _copperLabel.text = _displayCopper >= 100000000L
                    ? $"{_displayCopper / 100000000.0:0.00}亿"
                    : (_displayCopper >= 10000L ? $"{_displayCopper / 10000.0:0.0}万" : _displayCopper.ToString("N0"));
            }
        }

        public void OpenWorldMap()
        {
            OpenSceneOrToast(WorldMapSceneName);
        }

        private void OnMinimapButtonClicked()
        {
            if (sceneMode == HudSceneMode.MainCity)
            {
                OpenSceneOrToast(WorldMapSceneName);
                return;
            }

            if (worldMapRenderer == null) worldMapRenderer = FindFirstObjectByType<WorldMapStreamRenderer>();
            if (worldMapRenderer == null) return;

            _worldFullMapView = !_worldFullMapView;
            if (_worldFullMapView)
            {
                worldMapRenderer.ShowFullMap();
                ShowToast("已切换至九州全图视角");
            }
            else
            {
                worldMapRenderer.FocusStage(1);
                ShowToast("已定位至当前征战关卡");
            }
        }

        private void OpenSceneOrToast(string targetScene)
        {
            if (Application.CanStreamedLevelBeLoaded(targetScene))
            {
                SceneManager.LoadScene(targetScene);
            }
            else
            {
                ShowToast($"场景 {targetScene} 未加入 Build Settings");
            }
        }

        public void ToggleDockCollapsed()
        {
            SetDockCollapsed(!_dockCollapsed);
        }

        public void SetDockCollapsed(bool collapsed)
        {
            _dockCollapsed = collapsed;
            SetVisible(_rightIconCol, !collapsed);
            SetVisible(_bottomIconRow, !collapsed);
            if (_toggleDockBtn != null)
            {
                if (collapsed) _toggleDockBtn.AddToClassList(ToggleCollapsedClass);
                else _toggleDockBtn.RemoveFromClassList(ToggleCollapsedClass);
            }
        }

        public void ToggleEventsDrawer()
        {
            SetEventsOpen(!_eventsOpen);
        }

        public void SetEventsOpen(bool open)
        {
            _eventsOpen = open;
            SetVisible(_eventsDrawer, open);
            if (_eventsTabLabel != null)
            {
                _eventsTabLabel.text = open ? "收起活动" : "展开活动";
            }
        }

        public void ToggleChatDrawer()
        {
            SetChatOpen(!_chatOpen);
        }

        public void CloseChatDrawer()
        {
            SetChatOpen(false);
        }

        public void SetChatOpen(bool open)
        {
            _chatOpen = open;
            SetVisible(_chatDrawer, open);
            if (open) RenderChatMessages();
        }

        public void SelectChatChannel(MainCityChatChannel channel)
        {
            _activeChannel = channel;
            SetTabActive(_tabWorld, channel == MainCityChatChannel.World);
            SetTabActive(_tabSystem, channel == MainCityChatChannel.System);
            SetTabActive(_tabLegion, channel == MainCityChatChannel.Legion);
            SetTabActive(_tabFriends, channel == MainCityChatChannel.Friends);
            RenderChatMessages();
        }

        private void InsertQuickPhrase()
        {
            if (_chatInputField == null) return;
            _chatInputField.value = QuickPhrases[_quickPhraseIdx % QuickPhrases.Length];
            _quickPhraseIdx++;
        }

        private void InsertTextEmote()
        {
            if (_chatInputField == null) return;
            string emote = TextEmotes[_emojiIdx % TextEmotes.Length];
            _emojiIdx++;
            _chatInputField.value = (_chatInputField.value ?? string.Empty) + emote;
        }

        public void SendCurrentChatInput()
        {
            if (_chatInputField == null) return;
            string text = (_chatInputField.value ?? string.Empty).Trim();
            if (string.IsNullOrEmpty(text)) return;

            string sender = _lordNameLabel != null && !string.IsNullOrEmpty(_lordNameLabel.text)
                ? _lordNameLabel.text : "汉室主公";
            string timeText = DateTime.Now.ToString("HH:mm");

            var entry = new ChatEntry
            {
                Nation = "汉",
                AvatarGlyph = "将",
                Sender = sender,
                VipLevel = 5,
                Time = timeText,
                Body = text
            };
            _chatMessages[_activeChannel].Add(entry);
            _chatInputField.value = string.Empty;

            if (_activeChannel == MainCityChatChannel.World && _chatPreviewLabel != null)
            {
                _chatPreviewLabel.text = $"[世界] {sender}: {text}";
            }
            RenderChatMessages();
        }

        public void ShowToast(string message)
        {
            if (_toastBanner == null || _toastText == null) return;
            _toastText.text = message ?? string.Empty;
            _toastBanner.RemoveFromClassList(HiddenClass);
            _toastTimer = ToastSeconds;
        }

        private void FocusBuildingAndToast(string buildingId, string msg)
        {
            if (sceneMode == HudSceneMode.MainCity)
            {
                cityRenderer?.FocusBuilding(buildingId, immediate: false);
            }
            ShowToast(msg);
        }

        private void OnBuildingClicked(MainCityBuildingNode building)
        {
            if (building == null) return;
            if (string.Equals(building.Id, "gate", StringComparison.OrdinalIgnoreCase))
            {
                OpenWorldMap();
                return;
            }
            if (string.Equals(building.Id, "generals", StringComparison.OrdinalIgnoreCase))
            {
                OpenGeneralsRoster();
                return;
            }
            ShowToast($"进入主城建筑【{building.Name}】");
        }

        private void TryBindSceneRenderers()
        {
            if (sceneMode == HudSceneMode.MainCity)
            {
                if (_boundToCityRenderer) return;
                if (cityRenderer == null) cityRenderer = FindFirstObjectByType<MainCitySceneRenderer>();
                if (cityRenderer == null || cityRenderer.ActiveBuildingCount == 0) return;

                cityRenderer.BuildingClicked -= OnBuildingClicked;
                cityRenderer.BuildingClicked += OnBuildingClicked;
                if (cityRenderer.CameraController != null)
                {
                    cityRenderer.CameraController.IsPointerBlockedByUi = IsPointerBlocked;
                }
                _boundToCityRenderer = true;

                if (!_boundToApp)
                {
                    cityRenderer.SetBuildingRedDot("recruit", true);
                    cityRenderer.SetBuildingRedDot("generals", true);
                    cityRenderer.SetBuildingRedDot("gate", true);
                }
            }
            else
            {
                if (_boundToWorldMap) return;
                if (worldMapRenderer == null) worldMapRenderer = FindFirstObjectByType<WorldMapStreamRenderer>();
                if (worldMapRenderer != null)
                {
                    _worldCameraController = worldMapRenderer.GetComponent<WorldMapCameraController>();
                }
                if (_worldCameraController == null) _worldCameraController = FindFirstObjectByType<WorldMapCameraController>();
                if (_worldCameraController == null) return;

                _worldCameraController.IsPointerBlockedByUi = IsPointerBlocked;
                _boundToWorldMap = true;
            }
        }

        private bool IsPointerBlocked(Vector2 screenPosition)
        {
            return UiPointerUtility.IsScreenPointOverUi(_document, screenPosition);
        }

        private void TryBindGameApp()
        {
            if (_boundToApp) return;
            if (appHost == null) appHost = FindFirstObjectByType<UnityGameAppHost>();
            if (appHost == null || appHost.App == null) return;

            var app = appHost.App;
            app.Account.Store.Changed += OnAccountChanged;
            app.Inventory.Store.Changed += OnInventoryChanged;
            app.RedPoints.CountChanged += OnRedPointChanged;
            _boundToApp = true;
            RefreshFromGameApp();
        }

        private void OnAccountChanged(AccountSnapshot _) => RefreshFromGameApp();
        private void OnInventoryChanged(InventorySnapshot _) => RefreshFromGameApp();

        private void RefreshFromGameApp()
        {
            if (appHost == null || appHost.App == null) return;
            var app = appHost.App;
            var status = app.Account.Store.Snapshot?.Status;
            if (status == null) return;

            if (_lordNameLabel != null && !string.IsNullOrEmpty(status.Nickname)) _lordNameLabel.text = status.Nickname;
            if (_lordLevelBadge != null) _lordLevelBadge.text = status.Level.ToString();
            if (_lordVipLabel != null) _lordVipLabel.text = status.VipLevel.ToString();
            if (_worldStageBadge != null) _worldStageBadge.text = Mathf.Max(1, status.MainClears).ToString();

            float expProgress = status.NextLevelAt.HasValue && status.NextLevelAt.Value > 0
                ? Mathf.Clamp01((float)status.AccountExperience / status.NextLevelAt.Value)
                : 1f;
            SetAccountExpProgress(expProgress);

            var stamina = app.Account.ReadStamina();
            if (_staminaLabel != null) _staminaLabel.text = $"{stamina.Points}/{stamina.Cap}";

            var inv = app.Inventory.Store.Snapshot;
            if (inv != null)
            {
                if (_copperLabel != null) _copperLabel.text = FormatCompact(inv.QuantityOf("copper"));
                if (_jadeLabel != null) _jadeLabel.text = FormatCompact(inv.QuantityOf("jade"));
            }
        }

        private void OnRedPointChanged(string key, int count)
        {
            bool visible = count > 0;
            if (string.IsNullOrEmpty(key)) return;
            if (key.StartsWith("growth.", StringComparison.OrdinalIgnoreCase))
            {
                SetVisible(_generalsRedDot, visible);
                cityRenderer?.SetBuildingRedDot("generals", visible);
            }
            else if (key.StartsWith("daily.", StringComparison.OrdinalIgnoreCase))
            {
                SetVisible(_tasksRedDot, visible);
                cityRenderer?.SetBuildingRedDot("training", visible);
            }
            else if (key.StartsWith("social.mail", StringComparison.OrdinalIgnoreCase))
            {
                SetVisible(_mailRedDot, visible);
                SetVisible(_eventsRedDot, visible);
            }
            else if (key.StartsWith("social.legion", StringComparison.OrdinalIgnoreCase))
            {
                SetVisible(_legionRedDot, visible);
                cityRenderer?.SetBuildingRedDot("legion", visible);
            }
        }

        private void RenderChatMessages()
        {
            if (_chatMessageList == null) return;
            _chatMessageList.Clear();
            var list = _chatMessages[_activeChannel];
            for (int i = 0; i < list.Count; i++)
            {
                _chatMessageList.Add(BuildChatRow(list[i]));
            }
        }

        private static VisualElement BuildChatRow(ChatEntry item)
        {
            var row = new VisualElement();
            row.AddToClassList("mc-chat-msg-row");

            var avatarBox = new VisualElement();
            avatarBox.AddToClassList("mc-chat-avatar-box");

            var avatarInner = new VisualElement();
            avatarInner.AddToClassList("mc-chat-avatar-inner");
            var glyph = new Label(item.AvatarGlyph);
            glyph.AddToClassList("sg-gold-calligraphy");
            glyph.AddToClassList("mc-chat-avatar-glyph");
            avatarInner.Add(glyph);

            var frame = new VisualElement();
            frame.AddToClassList("mc-chat-avatar-frame");

            var nation = new Label(item.Nation);
            nation.AddToClassList("mc-chat-nation-tag");

            avatarBox.Add(avatarInner);
            avatarBox.Add(frame);
            avatarBox.Add(nation);

            var body = new VisualElement();
            body.AddToClassList("mc-chat-msg-body");

            var meta = new VisualElement();
            meta.AddToClassList("mc-chat-msg-meta");

            var senderGroup = new VisualElement();
            senderGroup.AddToClassList("mc-chat-sender-group");

            var senderLabel = new Label(item.Sender);
            senderLabel.AddToClassList("mc-chat-sender-name");
            senderGroup.Add(senderLabel);

            if (item.VipLevel > 0)
            {
                var vipLabel = new Label($"贵族 {item.VipLevel}");
                vipLabel.AddToClassList("mc-chat-sender-vip");
                senderGroup.Add(vipLabel);
            }

            var timeLabel = new Label(item.Time);
            timeLabel.AddToClassList("mc-chat-time");

            meta.Add(senderGroup);
            meta.Add(timeLabel);

            var msgText = new Label(item.Body);
            msgText.AddToClassList("mc-chat-msg-text");

            body.Add(meta);
            body.Add(msgText);

            row.Add(avatarBox);
            row.Add(body);
            return row;
        }

        private void BindButton(string name, Action handler)
        {
            var btn = _root?.Q<Button>(name);
            if (btn != null && handler != null) btn.clicked += handler;
        }

        private static void SetVisible(VisualElement el, bool visible)
        {
            if (el == null) return;
            if (visible) el.RemoveFromClassList(HiddenClass);
            else el.AddToClassList(HiddenClass);
        }

        private static void SetTabActive(Button btn, bool active)
        {
            if (btn == null) return;
            if (active) btn.AddToClassList(ChatTabActiveClass);
            else btn.RemoveFromClassList(ChatTabActiveClass);
        }

        private string FormatCompact(long value)
        {
            return BigNumberFormatter.TryFormat(value, _numBuf, out int written)
                ? new string(_numBuf, 0, written)
                : value.ToString();
        }
    }
}
