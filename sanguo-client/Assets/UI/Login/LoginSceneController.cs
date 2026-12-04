using System;
using System.Collections;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Security.Cryptography;
using System.Text;
using System.Text.RegularExpressions;
using Newtonsoft.Json;
using Newtonsoft.Json.Linq;
using Sanguo.App.HotUpdate;
using UnityEngine;
using UnityEngine.Networking;
using UnityEngine.SceneManagement;
using UnityEngine.UIElements;

namespace Sanguo.UI
{
    public enum LoginServerStatus
    {
        New,
        Hot,
        Smooth,
        Maintenance
    }

    public enum LoginServerCategory
    {
        Recommend,
        Range1To10,
        Range11To20,
        MyRoles
    }

    public sealed class LoginServerInfo
    {
        public long Id;
        public string Code;
        public string Name;
        public LoginServerStatus Status;
        public string RoleSummary;
        public bool Recommended;
    }

    /// <summary>
    /// 横屏登录画面、区服选择和资源版本提示。
    /// </summary>
    [RequireComponent(typeof(UIDocument))]
    public sealed partial class LoginSceneController : MonoBehaviour
    {
        private const string HiddenClass = "sg-hidden";
        private const string PrefAccountsKey = "sanguo_login_accounts_v1";
        private const string PrefLastAccountKey = "sanguo_login_last_account_v1";
        private const string PrefRememberKey = "sanguo_login_remember_v1";
        private const string PrefCredentialKey = "sanguo_login_credential_v1";
        private const string PrefCredentialExpKey = "sanguo_login_credential_exp_v1";
        private const string PrefLastServerKey = "sanguo_login_last_server_v1";
        private static bool ShouldAutoRestoreLogin =>
            !string.Equals(Environment.GetEnvironmentVariable("SANGUO_RUN_LOCAL_DELIVERY_SMOKE"), "1", StringComparison.Ordinal);
        private const string PrefResVersionKey = "sanguo_hotfix_res_ver_v1";
        private const string AppVersionConst = "3.7.0";
        private const string DefaultResVersionConst = "3.7.0.100";
        private static readonly Regex AccountPattern = new Regex("^[A-Za-z0-9_]{4,20}$", RegexOptions.Compiled);

        private sealed class HotfixBundleEntry
        {
            public string Name;
            public string Url;
            public string Sha256;
            public long SizeBytes;
        }

        [SerializeField] private string apiBaseUrl = "http://127.0.0.1:18080";


        private sealed class EmberParticle
        {
            public VisualElement Element;
            public float X;
            public float Y;
            public float Size;
            public float RiseSpeed;
            public float DriftSpeed;
            public float SwayAmp;
            public float SwayFreq;
            public float Phase;
            public float BaseAlpha;
        }

        private UIDocument _doc;
        private VisualElement _root;

        // 动态背景元素
        private VisualElement _bgImage;
        private VisualElement _smokeBack;
        private VisualElement _smokeFront;
        private VisualElement _emberHost;
        private VisualElement _titleWrap;
        private VisualElement _enterGlow;
        private readonly List<EmberParticle> _embers = new List<EmberParticle>(40);

        // 主画面元素
        private Label _topAccountStatusLabel;
        private Button _btnOpenAuth;
        private Button _btnToggleAudio;
        private VisualElement _currentServerDot;
        private Label _currentServerName;
        private Label _currentServerTag;

        // 弹窗 1：登录/注册二合一
        private VisualElement _authModal;
        private VisualElement _authWindow;
        private Label _authModalTitle;
        private Button _tabAuthLogin;
        private Button _tabAuthRegister;
        private TextField _authAccountInput;
        private TextField _authPasswordInput;
        private Button _btnTogglePassword;
        private VisualElement _authConfirmRow;
        private TextField _authConfirmInput;
        private VisualElement _authRememberRow;
        private Toggle _authRememberToggle;
        private Label _authFeedbackLabel;
        private Button _btnAuthSubmit;

        // 弹窗 2：选服窗口
        private VisualElement _serverModal;
        private VisualElement _serverWindow;
        private Button _srvCatRecommend;
        private Button _srvCat1To10;
        private Button _srvCat11To20;
        private Button _srvCatMyRoles;
        private ScrollView _serverGridScroll;
        private VisualElement _serverGridContainer;

        // 弹窗 3 & 4：公告、热更新与 Toast
        private VisualElement _noticeModal;
        private VisualElement _updateModal;
        private VisualElement _updateWindow;
        private VisualElement _updateRedDot;
        private Label _loginVersionLabel;
        private Label _updateCurVerLabel;
        private Label _updatePlatformLabel;
        private Label _updateLatestVerLabel;
        private Label _updateStatusHeadline;
        private VisualElement _updateNotesList;
        private VisualElement _updateBarFill;
        private Label _updateBarText;
        private Button _btnUpdateAction;
        private VisualElement _toastBanner;
        private Label _toastText;

        private string _currentResVersion = DefaultResVersionConst;
        private string _latestAppVersion = AppVersionConst;
        private string _latestResVersion = DefaultResVersionConst;
        private string _updateStatus = "up_to_date";
        private string _packageDownloadUrl;
        private readonly List<HotfixBundleEntry> _pendingBundles = new List<HotfixBundleEntry>();
        private bool _isUpdating;

        private readonly List<LoginServerInfo> _servers = new List<LoginServerInfo>();
        private Dictionary<string, string> _accounts = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);

        private bool _isRegisterMode;
        private bool _showPassword;
        private bool _audioEnabled = true;
        private bool _isBusy;
        private string _loggedInAccount;
        private string _issuedCredential;
        private LoginServerInfo _selectedServer;
        private LoginServerCategory _activeServerCat = LoginServerCategory.Recommend;

        private float _animTime;
        private float _smokeBackX;
        private float _smokeFrontX;
        private float _toastTimer;
        private float _modalPopTimer;
        private VisualElement _animatingWindow;

        public bool IsLoggedIn => !string.IsNullOrEmpty(_loggedInAccount);
        public string LoggedInAccount => _loggedInAccount;
        public string IssuedCredential => _issuedCredential;
        public LoginServerInfo SelectedServer => _selectedServer;
        public bool IsRegisterMode => _isRegisterMode;
        public bool LastOnlineSucceeded { get; private set; }
        public int LastApiCode { get; private set; }
        public string LastApiMessage { get; private set; }
        public string CurrentAppVersion => AppVersionConst;
        public string CurrentResVersion => _currentResVersion;
        public string UpdateStatus => _updateStatus;
        public int PendingHotfixCount => _pendingBundles.Count;
        public string HotfixDirectory => Path.Combine(Application.persistentDataPath, "Hotfix");

        public void ResetLocalResVersionForTest(string resVersion = DefaultResVersionConst)
        {
            _currentResVersion = string.IsNullOrWhiteSpace(resVersion) ? DefaultResVersionConst : resVersion;
            PlayerPrefs.SetString(PrefResVersionKey, _currentResVersion);
            PlayerPrefs.Save();
            RefreshFooterVersionLabel();
        }

        public void SetApiBaseUrl(string url)
        {
            if (!string.IsNullOrWhiteSpace(url))
            {
                apiBaseUrl = url.TrimEnd('/');

            }

        }

        private void Awake()
        {
            string envUrl = Environment.GetEnvironmentVariable("SANGUO_API_BASE_URL");
            if (!string.IsNullOrWhiteSpace(envUrl))
            {
                apiBaseUrl = envUrl.TrimEnd('/');
            }
            else if (!Application.isEditor && Resources.Load<TextAsset>(Sanguo.Core.GameEnvironment.BuildEndpointResource) is { } endpoint)
            {
                apiBaseUrl = endpoint.text.Trim();
            }

            _currentResVersion = PlayerPrefs.GetString(PrefResVersionKey, DefaultResVersionConst);
            if (Application.isPlaying)
            {
                HotUpdateRuntimeLoader.ApplyLocalPatches(HotfixDirectory, _currentResVersion);
            }
            _audioEnabled = !LocalPlayerSettings.IsMuted;
            if (!Application.isPlaying) SeedServers();
            if (!Application.isPlaying) LoadLocalAccounts();
        }

        private void OnEnable()
        {
            _doc = GetComponent<UIDocument>();
            if (_doc == null) return;
            _root = _doc.rootVisualElement;
            if (_root == null) return;
            UiScrollDragHelper.InstallGlobal(_root);

            BindElements();
            BindSafeArea();
            if (_btnToggleAudio != null) _btnToggleAudio.text = _audioEnabled ? "音效: 开" : "音效: 关";
            InitEmberParticles();
            RestoreLastState();
            RefreshTopAccountState();
            RefreshCurrentServerBar();
            RefreshFooterVersionLabel();
            SetAuthMode(false);
            AdvanceAnimation(0f);

            // 启动时尝试从真实后端拉取最新区服列表与热更状态（发现热更自动点亮右上红点）
            if (Application.isPlaying)
            {
                StartCoroutine(FetchServersOnlineCoroutine());
                StartCoroutine(CheckForUpdatesCoroutine(false));
            }
        }

        private void Update()
        {
            AdvanceAnimation(Time.deltaTime);
            if (_toastTimer > 0f)
            {
                _toastTimer -= Time.deltaTime;
                if (_toastTimer <= 0f) SetVisible(_toastBanner, false);
            }
        }

        public void AdvanceAnimation(float dt)
        {
            _animTime += Math.Max(0f, dt);

            if (_bgImage != null)
            {
                float breath = 1.055f + 0.032f * Mathf.Sin(_animTime * 0.42f);
                float dx = Mathf.Sin(_animTime * 0.31f) * 28f;
                float dy = Mathf.Cos(_animTime * 0.24f) * 12f;
                _bgImage.style.scale = new Scale(new Vector3(breath, breath, 1f));
                _bgImage.style.translate = new Translate(dx, dy, 0f);
            }

            _smokeBackX = (_smokeBackX + dt * 46f) % 1920f;
            _smokeFrontX = (_smokeFrontX + dt * 84f) % 1920f;
            if (_smokeBack != null) _smokeBack.style.left = -1920f + _smokeBackX;
            if (_smokeFront != null) _smokeFront.style.left = -_smokeFrontX;

            for (int i = 0; i < _embers.Count; i++)
            {
                var p = _embers[i];
                p.Y -= p.RiseSpeed * dt;
                p.X += p.DriftSpeed * dt;
                if (p.Y < -40f)
                {
                    p.Y = 1090f + (i * 19f) % 80f;
                    p.X = ((i * 173f + _animTime * 97f) % 1980f) - 30f;
                }
                if (p.X > 1960f) p.X -= 2000f;
                if (p.X < -40f) p.X += 2000f;

                float sway = Mathf.Sin(_animTime * p.SwayFreq + p.Phase) * p.SwayAmp;
                float flicker = 0.55f + 0.45f * Mathf.Sin(_animTime * (2.6f + p.SwayFreq) + p.Phase);
                float heightFade = Mathf.Clamp01(p.Y / 260f) * Mathf.Clamp01((1120f - p.Y) / 140f);
                p.Element.style.left = p.X + sway;
                p.Element.style.top = p.Y;
                p.Element.style.opacity = p.BaseAlpha * flicker * heightFade;
            }

            if (_titleWrap != null)
            {
                float hoverY = Mathf.Sin(_animTime * 1.45f) * 6.5f;
                float hoverS = 1.0f + Mathf.Sin(_animTime * 1.45f + 0.6f) * 0.014f;
                _titleWrap.style.translate = new Translate(0f, hoverY, 0f);
                _titleWrap.style.scale = new Scale(new Vector3(hoverS, hoverS, 1f));
            }

            if (_enterGlow != null)
            {
                float pulse = 0.5f + 0.5f * Mathf.Sin(_animTime * 3.1f);
                float s = 1.0f + pulse * 0.032f;
                _enterGlow.style.opacity = 0.35f + pulse * 0.55f;
                _enterGlow.style.scale = new Scale(new Vector3(s, s, 1f));
            }

            if (_animatingWindow != null && _modalPopTimer < 0.22f)
            {
                _modalPopTimer += dt;
                float k = Mathf.Clamp01(_modalPopTimer / 0.22f);
                float ease = 1f - Mathf.Pow(1f - k, 3f);
                float s = Mathf.Lerp(0.92f, 1f, ease);
                _animatingWindow.style.scale = new Scale(new Vector3(s, s, 1f));
                _animatingWindow.style.opacity = ease;
            }
        }

        private void BindElements()
        {
            _bgImage = _root.Q<VisualElement>("loginBgImage");
            _smokeBack = _root.Q<VisualElement>("loginSmokeBack");
            _smokeFront = _root.Q<VisualElement>("loginSmokeFront");
            _emberHost = _root.Q<VisualElement>("loginEmberHost");
            _titleWrap = _root.Q<VisualElement>("loginTitleWrap");
            _enterGlow = _root.Q<VisualElement>("enterGameGlow");

            _topAccountStatusLabel = _root.Q<Label>("topAccountStatusLabel");
            _btnOpenAuth = _root.Q<Button>("btnOpenAuth");
            _btnToggleAudio = _root.Q<Button>("btnToggleAudio");
            _currentServerDot = _root.Q<VisualElement>("currentServerDot");
            _currentServerName = _root.Q<Label>("currentServerName");
            _currentServerTag = _root.Q<Label>("currentServerTag");

            BindClick(_btnOpenAuth, () => OpenAuthModal(false));
            BindClick(_root.Q<Button>("btnCheckUpdate"), OpenUpdateModal);
            BindClick(_root.Q<Button>("btnOpenNotice"), OpenNoticeModal);
            BindClick(_btnToggleAudio, ToggleAudio);
            BindClick(_root.Q<Button>("btnOpenServerModal"), OpenServerModal);
            BindClick(_root.Q<Button>("btnEnterGame"), OnEnterGameClicked);

            _updateRedDot = _root.Q<VisualElement>("updateRedDot");
            _loginVersionLabel = _root.Q<Label>("loginVersionLabel");
            _updateModal = _root.Q<VisualElement>("loginUpdateModal");
            _updateWindow = _root.Q<VisualElement>("loginUpdateWindow");
            _updateCurVerLabel = _root.Q<Label>("updateCurVerLabel");
            _updatePlatformLabel = _root.Q<Label>("updatePlatformLabel");
            _updateLatestVerLabel = _root.Q<Label>("updateLatestVerLabel");
            _updateStatusHeadline = _root.Q<Label>("updateStatusHeadline");
            _updateNotesList = _root.Q<VisualElement>("updateNotesList");
            _updateBarFill = _root.Q<VisualElement>("updateBarFill");
            _updateBarText = _root.Q<Label>("updateBarText");
            _btnUpdateAction = _root.Q<Button>("btnUpdateAction");
            BindClick(_root.Q<Button>("btnCloseUpdateModal"), CloseUpdateModal);
            BindClick(_root.Q<Button>("btnRecheckUpdate"), () => StartCoroutine(CheckForUpdatesCoroutine(true)));
            BindClick(_btnUpdateAction, OnUpdateActionClicked);

            _authModal = _root.Q<VisualElement>("loginAuthModal");
            _authWindow = _root.Q<VisualElement>("loginAuthWindow");
            _authModalTitle = _root.Q<Label>("authModalTitle");
            _tabAuthLogin = _root.Q<Button>("tabAuthLogin");
            _tabAuthRegister = _root.Q<Button>("tabAuthRegister");
            _authAccountInput = _root.Q<TextField>("authAccountInput");
            _authPasswordInput = _root.Q<TextField>("authPasswordInput");
            _btnTogglePassword = _root.Q<Button>("btnTogglePassword");
            _authConfirmRow = _root.Q<VisualElement>("authConfirmRow");
            _authConfirmInput = _root.Q<TextField>("authConfirmInput");
            _authRememberRow = _root.Q<VisualElement>("authRememberRow");
            _authRememberToggle = _root.Q<Toggle>("authRememberToggle");
            _authFeedbackLabel = _root.Q<Label>("authFeedbackLabel");
            _btnAuthSubmit = _root.Q<Button>("btnAuthSubmit");

            BindClick(_root.Q<Button>("btnCloseAuthModal"), CloseAuthModal);
            BindClick(_tabAuthLogin, () => SetAuthMode(false));
            BindClick(_tabAuthRegister, () => SetAuthMode(true));
            BindClick(_root.Q<Button>("btnSwitchToRegister"), () => SetAuthMode(true));
            BindClick(_btnTogglePassword, TogglePasswordMask);
            BindClick(_btnAuthSubmit, SubmitAuthForm);

            _serverModal = _root.Q<VisualElement>("loginServerModal");
            _serverWindow = _root.Q<VisualElement>("loginServerWindow");
            _srvCatRecommend = _root.Q<Button>("srvCatRecommend");
            _srvCat1To10 = _root.Q<Button>("srvCat1To10");
            _srvCat11To20 = _root.Q<Button>("srvCat11To20");
            _srvCatMyRoles = _root.Q<Button>("srvCatMyRoles");
            _serverGridScroll = _root.Q<ScrollView>("serverGridScroll");
            UiScrollDragHelper.Attach(_serverGridScroll);
            _serverGridContainer = _root.Q<VisualElement>("serverGridContainer");
            if (_serverGridScroll != null)
            {
                _serverGridScroll.verticalScrollerVisibility = ScrollerVisibility.Hidden;
                _serverGridScroll.horizontalScrollerVisibility = ScrollerVisibility.Hidden;
            }
            BindClick(_root.Q<Button>("btnCloseServerModal"), CloseServerModal);
            BindClick(_srvCatRecommend, () => SelectServerCategory(LoginServerCategory.Recommend));
            BindClick(_srvCat1To10, () => SelectServerCategory(LoginServerCategory.Range1To10));
            BindClick(_srvCat11To20, () => SelectServerCategory(LoginServerCategory.Range11To20));
            BindClick(_srvCatMyRoles, () => SelectServerCategory(LoginServerCategory.MyRoles));

            _noticeModal = _root.Q<VisualElement>("loginNoticeModal");
            BindClick(_root.Q<Button>("btnCloseNoticeModal"), () => SetVisible(_noticeModal, false));
            BindClick(_root.Q<Button>("btnConfirmNotice"), () => SetVisible(_noticeModal, false));

            _toastBanner = _root.Q<VisualElement>("loginToastBanner");
            _toastText = _root.Q<Label>("loginToastText");
        }

        private void InitEmberParticles()
        {
            if (_emberHost == null) return;
            _emberHost.Clear();
            _embers.Clear();

            var rng = new System.Random(202603);
            for (int i = 0; i < 38; i++)
            {
                float size = 10f + (float)rng.NextDouble() * 20f;
                var dot = new VisualElement { pickingMode = PickingMode.Ignore };
                dot.AddToClassList("lg-ember-dot");
                dot.style.width = size;
                dot.style.height = size;
                _emberHost.Add(dot);

                _embers.Add(new EmberParticle
                {
                    Element = dot,
                    X = (float)rng.NextDouble() * 1920f,
                    Y = (float)rng.NextDouble() * 1080f,
                    Size = size,
                    RiseSpeed = 48f + (float)rng.NextDouble() * 88f,
                    DriftSpeed = 16f + (float)rng.NextDouble() * 44f,
                    SwayAmp = 14f + (float)rng.NextDouble() * 28f,
                    SwayFreq = 1.1f + (float)rng.NextDouble() * 1.9f,
                    Phase = (float)rng.NextDouble() * Mathf.PI * 2f,
                    BaseAlpha = 0.52f + (float)rng.NextDouble() * 0.48f
                });
            }
        }

        // ==================== 弹窗控制 ====================
        public void OpenAuthModal(bool registerMode = false)
        {
            CloseServerModal();
            SetVisible(_noticeModal, false);
            SetAuthMode(registerMode);
            SetVisible(_authModal, true);
            TriggerPop(_authWindow);
        }

        public void CloseAuthModal() => SetVisible(_authModal, false);

        public void SetAuthMode(bool registerMode)
        {
            _isRegisterMode = registerMode;
            SetClass(_tabAuthLogin, "lg-auth-tab-active", !registerMode);
            SetClass(_tabAuthRegister, "lg-auth-tab-active", registerMode);
            SetVisible(_authConfirmRow, registerMode);
            SetVisible(_authRememberRow, !registerMode);

            if (_authModalTitle != null) _authModalTitle.text = registerMode ? "账号注册" : "主公登录";
            if (_btnAuthSubmit != null) _btnAuthSubmit.text = registerMode ? "立即注册并登录" : "立即登录";

            SetAuthFeedback(
                registerMode
                    ? "请设置 4-20 位字母或数字账号与 6-24 位密码，注册成功后将自动登录。"
                    : "请输入已注册的账号和密码。",
                0);
        }

        public void OpenServerModal()
        {
            CloseAuthModal();
            SetVisible(_noticeModal, false);
            SetVisible(_serverModal, true);
            SelectServerCategory(_activeServerCat);
            TriggerPop(_serverWindow);
        }

        public void CloseServerModal() => SetVisible(_serverModal, false);

        public void OpenNoticeModal()
        {
            CloseAuthModal();
            CloseServerModal();
            CloseUpdateModal();
            SetVisible(_noticeModal, true);
        }

        // ==================== 检查更新与真实热更新下载校验引擎 ====================
        public void OpenUpdateModal()
        {
            CloseAuthModal();
            CloseServerModal();
            SetVisible(_noticeModal, false);
            SetVisible(_updateModal, true);
            TriggerPop(_updateWindow);
            RefreshUpdateModalHeader();
            StartCoroutine(CheckForUpdatesCoroutine(true));
        }

        public void CloseUpdateModal()
        {
            SetVisible(_updateModal, false);
        }

        private static string CurrentPlatformKey()
        {
            if (Application.platform == RuntimePlatform.Android) return "android";
            if (Application.platform == RuntimePlatform.IPhonePlayer) return "ios";
            return "windows";
        }

        private static string CurrentPlatformLabel() => CurrentPlatformKey() switch
        {
            "android" => "Android APK",
            "ios" => "iOS",
            _ => "Windows 桌面端"
        };

        private void RefreshFooterVersionLabel()
        {
            if (_loginVersionLabel != null)
            {
                _loginVersionLabel.text = $"客户端 v{AppVersionConst}  |  资源 {_currentResVersion}  |  {CurrentPlatformLabel()}";
            }
        }

        private void RefreshUpdateModalHeader()
        {
            if (_updateCurVerLabel != null) _updateCurVerLabel.text = $"v{AppVersionConst}  (资源 {_currentResVersion})";
            if (_updatePlatformLabel != null) _updatePlatformLabel.text = $"最新线上版本 ({CurrentPlatformLabel()})";
        }

        public IEnumerator CheckForUpdatesCoroutine(bool showFeedback = true)
        {
            if (showFeedback && !_isBusy) LastOnlineSucceeded = false;
            RefreshUpdateModalHeader();
            if (showFeedback)
            {
                if (_updateLatestVerLabel != null) _updateLatestVerLabel.text = "检查中...";
                if (_updateStatusHeadline != null) _updateStatusHeadline.text = "正在连接更新服务器检查最新热更新补丁...";
                SetUpdateProgress(0f, "正在检查版本...");
            }

            string body = JsonConvert.SerializeObject(new
            {
                platform = CurrentPlatformKey(),
                app_version = AppVersionConst,
                res_version = _currentResVersion
            });

            yield return PostJsonCoroutine("/api/game/v1/client.version", body, (connected, code, msg, data) =>
            {
                if (showFeedback && !_isBusy) LastApiCode = code;
                if (!connected || code != 0 || data == null)
                {
                    if (showFeedback)
                    {
                        if (_updateLatestVerLabel != null) _updateLatestVerLabel.text = $"v{AppVersionConst} (本地)";
                        if (_updateStatusHeadline != null) _updateStatusHeadline.text = "暂时无法获取更新信息，请稍后重试。";
                        SetUpdateProgress(100f, "本地资源已就绪");
                        if (_btnUpdateAction != null) _btnUpdateAction.text = "已是最新";
                    }
                    return;
                }

                if (showFeedback && !_isBusy) LastOnlineSucceeded = true;
                _updateStatus = (string)data["status"] ?? "up_to_date";
                _latestAppVersion = (string)data["latest_app_version"] ?? AppVersionConst;
                _latestResVersion = (string)data["latest_res_version"] ?? _currentResVersion;
                _packageDownloadUrl = (string)data["package_url"] ?? string.Empty;

                _pendingBundles.Clear();
                if (data["bundles"] is JArray arr)
                {
                    foreach (var b in arr)
                    {
                        _pendingBundles.Add(new HotfixBundleEntry
                        {
                            Name = (string)b["name"],
                            Url = (string)b["url"],
                            Sha256 = (string)b["sha256"],
                            SizeBytes = (long?)b["size_bytes"] ?? 0
                        });
                    }
                }

                bool hasUpdate = _updateStatus == "hotfix_available" || _updateStatus == "force_app_update";
                SetVisible(_updateRedDot, hasUpdate);

                if (_updateLatestVerLabel != null)
                {
                    _updateLatestVerLabel.text = $"v{_latestAppVersion}  (资源 {_latestResVersion})";
                }

                if (_updateNotesList != null)
                {
                    _updateNotesList.Clear();
                    if (data["release_notes"] is JArray notes)
                    {
                        foreach (var n in notes)
                        {
                            var lbl = new Label((string)n) { pickingMode = PickingMode.Ignore };
                            lbl.AddToClassList("lg-update-note-line");
                            _updateNotesList.Add(lbl);
                        }
                    }
                }

                if (_updateStatus == "force_app_update")
                {
                    if (_updateStatusHeadline != null) _updateStatusHeadline.text = $"检测到新大版本 v{_latestAppVersion}，需要下载安装最新客户端包。";
                    SetUpdateProgress(0f, "需更新安装包");
                    if (_btnUpdateAction != null) _btnUpdateAction.text = "下载最新安装包";
                }
                else if (_updateStatus == "hotfix_available")
                {
                    long totalBytes = (long?)data["total_bytes"] ?? 0;
                    string sizeText = totalBytes >= 1024 ? $"{totalBytes / 1024.0:F1} KB" : $"{totalBytes} B";
                    if (_updateStatusHeadline != null) _updateStatusHeadline.text = $"发现 {_pendingBundles.Count} 个热更新补丁包（共 {sizeText}），无需重装即可秒更！";
                    SetUpdateProgress(0f, $"待下载 {_pendingBundles.Count} 个热更补丁 ({sizeText})");
                    if (_btnUpdateAction != null) _btnUpdateAction.text = "立即热更新";
                }
                else
                {
                    if (_updateStatusHeadline != null) _updateStatusHeadline.text = "当前客户端与热更资源均为最新版本，主公可直接入主中原！";
                    SetUpdateProgress(100f, "已是最新版本 (100%)");
                    if (_btnUpdateAction != null) _btnUpdateAction.text = "确定";
                }
            });
        }

        private void OnUpdateActionClicked()
        {
            if (_isUpdating) return;
            if (_updateStatus == "hotfix_available" && _pendingBundles.Count > 0)
            {
                StartCoroutine(DownloadAndApplyHotfixCoroutine());
            }
            else if (_updateStatus == "force_app_update" && !string.IsNullOrEmpty(_packageDownloadUrl))
            {
                Application.OpenURL(_packageDownloadUrl);
                ShowToast($"正在前往下载最新 {CurrentPlatformLabel()} 安装包");
            }
            else
            {
                CloseUpdateModal();
            }
        }

        public IEnumerator DownloadAndApplyHotfixCoroutine()
        {
            LastOnlineSucceeded = false;
            if (_pendingBundles.Count == 0)
            {
                LastOnlineSucceeded = true;
                yield break;
            }

            _isUpdating = true;
            Directory.CreateDirectory(HotfixDirectory);
            int total = _pendingBundles.Count;

            for (int i = 0; i < total; i++)
            {
                var bundle = _pendingBundles[i];
                string url = bundle.Url.StartsWith("http", StringComparison.OrdinalIgnoreCase)
                    ? bundle.Url
                    : $"{apiBaseUrl.TrimEnd('/')}{bundle.Url}";

                SetUpdateProgress((i / (float)total) * 100f, $"正在下载 ({i + 1}/{total}): {bundle.Name}");
                using var req = UnityWebRequest.Get(url);
                req.timeout = 60;
                yield return req.SendWebRequest();

                if (req.result != UnityWebRequest.Result.Success)
                {
                    _isUpdating = false;
                    LastApiMessage = $"下载补丁 {bundle.Name} 失败: {req.error}";
                    if (_updateStatusHeadline != null) _updateStatusHeadline.text = LastApiMessage;
                    SetUpdateProgress(0f, "热更新中断，请重试");
                    yield break;
                }

                byte[] payload = req.downloadHandler.data;
                string actualSha = ComputeSha256Hex(payload);
                if (!string.Equals(actualSha, bundle.Sha256, StringComparison.OrdinalIgnoreCase))
                {
                    _isUpdating = false;
                    LastApiMessage = $"补丁 {bundle.Name} SHA-256 校验失败，已拦截！";
                    if (_updateStatusHeadline != null) _updateStatusHeadline.text = LastApiMessage;
                    SetUpdateProgress(0f, "完整性校验失败");
                    yield break;
                }

                string localPath = Path.Combine(HotfixDirectory, bundle.Name);
                File.WriteAllBytes(localPath, payload);
                SetUpdateProgress(((i + 1) / (float)total) * 100f, $"校验通过并写入 ({i + 1}/{total}): {bundle.Name}");
            }

            _currentResVersion = _latestResVersion;
            PlayerPrefs.SetString(PrefResVersionKey, _currentResVersion);
            PlayerPrefs.Save();
            HotUpdateApplyReport applyReport = HotUpdateRuntimeLoader.ApplyLocalPatches(HotfixDirectory, _currentResVersion);
            _pendingBundles.Clear();
            _updateStatus = "up_to_date";
            _isUpdating = false;
            LastOnlineSucceeded = true;
            LastApiMessage = $"热更新完成！已升级至资源 v{_currentResVersion} ({applyReport.BuildSummary()})";

            SetVisible(_updateRedDot, false);
            RefreshFooterVersionLabel();
            RefreshUpdateModalHeader();
            if (_updateStatusHeadline != null) _updateStatusHeadline.text = LastApiMessage;
            SetUpdateProgress(100f, $"热更新完成 - 资源 v{_currentResVersion} (100%)");
            if (_btnUpdateAction != null) _btnUpdateAction.text = "进入游戏";
            ShowToast(LastApiMessage);
        }

        private void SetUpdateProgress(float percent, string label)
        {
            if (_updateBarFill != null) _updateBarFill.style.width = Length.Percent(Mathf.Clamp(percent, 0f, 100f));
            if (_updateBarText != null) _updateBarText.text = label ?? string.Empty;
        }

        private static string ComputeSha256Hex(byte[] data)
        {
            using var sha = SHA256.Create();
            byte[] hash = sha.ComputeHash(data ?? Array.Empty<byte>());
            var sb = new StringBuilder(hash.Length * 2);
            for (int i = 0; i < hash.Length; i++) sb.Append(hash[i].ToString("x2"));
            return sb.ToString();
        }

        private IEnumerator PostJsonCoroutine(string path, string jsonBody, Action<bool, int, string, JObject> onDone)
        {
            string url = $"{apiBaseUrl.TrimEnd('/')}{path}";
            byte[] bodyBytes = Encoding.UTF8.GetBytes(jsonBody ?? "{}");
            using var req = new UnityWebRequest(url, UnityWebRequest.kHttpVerbPOST);
            req.uploadHandler = new UploadHandlerRaw(bodyBytes);
            req.downloadHandler = new DownloadHandlerBuffer();
            req.SetRequestHeader("Content-Type", "application/json");
            req.timeout = 4;

            yield return req.SendWebRequest();

            if (req.result == UnityWebRequest.Result.ConnectionError)
            {
                onDone?.Invoke(false, -1, req.error, null);
                yield break;
            }

            string text = req.downloadHandler != null ? req.downloadHandler.text : string.Empty;
            try
            {
                var env = JObject.Parse(text);
                int code = (int?)env["code"] ?? -1;
                string msg = (string)env["msg"] ?? string.Empty;
                var data = env["data"] as JObject;
                onDone?.Invoke(true, code, msg, data);
            }
            catch
            {
                onDone?.Invoke(true, (int)req.responseCode, $"服务端响应异常 ({req.responseCode})", null);
            }
        }

        // ==================== 本地离线兜底校验（同时供单元测试直接调用） ====================
        public bool TryRegister(string account, string password, string confirmPassword, out string message)
        {
            account = (account ?? string.Empty).Trim();
            password = password ?? string.Empty;
            confirmPassword = confirmPassword ?? string.Empty;

            if (!AccountPattern.IsMatch(account))
            {
                message = "账号格式不正确：需为 4-20 位字母、数字或下划线。";
                return false;
            }
            if (password.Length < 6 || password.Length > 24)
            {
                message = "密码长度需为 6-24 位字符。";
                return false;
            }
            if (!string.Equals(password, confirmPassword, StringComparison.Ordinal))
            {
                message = "两次输入的密码不一致，请重新确认。";
                return false;
            }
            if (_accounts.ContainsKey(account))
            {
                message = $"账号「{account}」已被注册，请更换账号或切回登录页。";
                return false;
            }

            _accounts[account] = HashPassword(account, password);
            SaveLocalAccounts();
            CompleteSignIn(account, true);
            message = $"注册成功！欢迎主公「{account}」入主中原。";
            return true;
        }

        public bool TryLogin(string account, string password, bool remember, out string message)
        {
            account = (account ?? string.Empty).Trim();
            password = password ?? string.Empty;

            if (!AccountPattern.IsMatch(account))
            {
                message = "请输入 4-20 位有效账号。";
                return false;
            }
            if (string.IsNullOrEmpty(password))
            {
                message = "请输入登录密码。";
                return false;
            }
            if (!_accounts.TryGetValue(account, out string savedHash))
            {
                message = $"账号「{account}」尚未注册，请先切换至「账号注册」。";
                return false;
            }
            if (!string.Equals(savedHash, HashPassword(account, password), StringComparison.Ordinal))
            {
                message = "密码错误，请检查后重试。";
                return false;
            }

            CompleteSignIn(account, remember);
            message = $"登录成功！欢迎归来，主公「{account}」。";
            return true;
        }

        private void SubmitAuthForm()
        {
            if (_isBusy) return;
            string acc = _authAccountInput != null ? _authAccountInput.value : string.Empty;
            string pwd = _authPasswordInput != null ? _authPasswordInput.value : string.Empty;
            string confirm = _authConfirmInput != null ? _authConfirmInput.value : string.Empty;
            bool remember = _authRememberToggle == null || _authRememberToggle.value;

            if (_isRegisterMode)
            {
                StartCoroutine(RegisterOnlineCoroutine(acc, pwd, confirm));
            }
            else
            {
                StartCoroutine(LoginOnlineCoroutine(acc, pwd, remember));
            }
        }

        private void CompleteSignIn(string account, bool remember, string credential = null, DateTimeOffset expiresAt = default)
        {
            _loggedInAccount = account;

            PlayerPrefs.SetInt(PrefRememberKey, remember ? 1 : 0);
            PlayerPrefs.SetString(PrefLastAccountKey, remember ? account : string.Empty);
            if (remember && !string.IsNullOrEmpty(credential))
            {
                PlayerPrefs.SetString(PrefCredentialKey, credential);
                long expUnix = expiresAt != default ? expiresAt.ToUnixTimeSeconds() : 0L;
                PlayerPrefs.SetString(PrefCredentialExpKey, expUnix.ToString(CultureInfo.InvariantCulture));
            }
            else if (!remember)
            {
                PlayerPrefs.DeleteKey(PrefCredentialKey);
                PlayerPrefs.DeleteKey(PrefCredentialExpKey);
            }
            PlayerPrefs.Save();
            RefreshTopAccountState();
        }

        private void ClearSavedCredential()
        {
            _loggedInAccount = null;
            _issuedCredential = null;
            PlayerPrefs.DeleteKey(PrefCredentialKey);
            PlayerPrefs.DeleteKey(PrefCredentialExpKey);
            PlayerPrefs.Save();
            RefreshTopAccountState();
        }

        private void OnEnterGameClicked()
        {
            if (_isBusy) return;
            if (!IsLoggedIn)
            {
                OpenAuthModal(false);
                SetAuthFeedback("请先登录或注册账号。", -1);
                return;
            }
            if (_selectedServer == null || _selectedServer.Status == LoginServerStatus.Maintenance)
            {
                OpenServerModal();
                ShowToast("请选择可用区服。");
                return;
            }

            StartCoroutine(EnterGameOnlineCoroutine(true));
        }

        private void TogglePasswordMask()
        {
            _showPassword = !_showPassword;
            if (_authPasswordInput != null) _authPasswordInput.isPasswordField = !_showPassword;
            if (_authConfirmInput != null) _authConfirmInput.isPasswordField = !_showPassword;
            if (_btnTogglePassword != null) _btnTogglePassword.text = _showPassword ? "隐藏" : "显示";
        }

        private void ToggleAudio()
        {
            _audioEnabled = !_audioEnabled;
            LocalPlayerSettings.SetMuted(!_audioEnabled);
            if (_btnToggleAudio != null) _btnToggleAudio.text = _audioEnabled ? "音效: 开" : "音效: 关";
            ShowToast(_audioEnabled ? "背景战鼓与界面音效已开启" : "已静音");
        }

        // ==================== 区服选择逻辑 ====================
        public void SelectServerCategory(LoginServerCategory cat)
        {
            _activeServerCat = cat;
            SetClass(_srvCatRecommend, "lg-srv-cat-active", cat == LoginServerCategory.Recommend);
            SetClass(_srvCat1To10, "lg-srv-cat-active", cat == LoginServerCategory.Range1To10);
            SetClass(_srvCat11To20, "lg-srv-cat-active", cat == LoginServerCategory.Range11To20);
            SetClass(_srvCatMyRoles, "lg-srv-cat-active", cat == LoginServerCategory.MyRoles);
            RenderServerGrid();
        }

        private void RenderServerGrid()
        {
            if (_serverGridContainer == null) return;
            _serverGridContainer.Clear();

            for (int i = 0; i < _servers.Count; i++)
            {
                var srv = _servers[i];
                bool match = _activeServerCat switch
                {
                    LoginServerCategory.Recommend => srv.Recommended,
                    LoginServerCategory.Range1To10 => i < 10,
                    LoginServerCategory.Range11To20 => i >= 10 && i < 20,
                    LoginServerCategory.MyRoles => !string.IsNullOrEmpty(srv.RoleSummary),
                    _ => true
                };
                if (!match) continue;

                var captured = srv;
                var card = new Button(() =>
                {
                    if (captured.Status == LoginServerStatus.Maintenance)
                    {
                        ShowToast($"{captured.Code} {captured.Name} 正在例行维护中，请稍候");
                        return;
                    }
                    _selectedServer = captured;
                    SaveLastServer(captured.Id);
                    PlayerPrefs.Save();
                    RefreshCurrentServerBar();
                    CloseServerModal();
                    ShowToast($"已切换至 {captured.Code} {captured.Name}");
                });
                card.AddToClassList("lg-srv-card");
                if (_selectedServer != null && _selectedServer.Id == srv.Id)
                {
                    card.AddToClassList("lg-srv-card-selected");
                }

                var left = new VisualElement { pickingMode = PickingMode.Ignore };
                left.AddToClassList("lg-srv-card-left");
                var dot = new VisualElement { pickingMode = PickingMode.Ignore };
                dot.AddToClassList("lg-status-dot");
                dot.AddToClassList(GetDotClass(srv.Status));
                left.Add(dot);

                var info = new VisualElement { pickingMode = PickingMode.Ignore };
                var nameLbl = new Label($"{srv.Code} {srv.Name}") { pickingMode = PickingMode.Ignore };
                nameLbl.AddToClassList("lg-srv-card-name");
                info.Add(nameLbl);
                if (!string.IsNullOrEmpty(srv.RoleSummary))
                {
                    var roleLbl = new Label(srv.RoleSummary) { pickingMode = PickingMode.Ignore };
                    roleLbl.AddToClassList("lg-srv-card-role");
                    info.Add(roleLbl);
                }
                left.Add(info);
                card.Add(left);

                var tag = new Label(GetStatusLabel(srv.Status)) { pickingMode = PickingMode.Ignore };
                tag.AddToClassList("lg-server-bar-tag");
                tag.AddToClassList(GetTagClass(srv.Status));
                card.Add(tag);

                _serverGridContainer.Add(card);
            }
        }

        private void RefreshTopAccountState()
        {
            if (_topAccountStatusLabel != null)
            {
                _topAccountStatusLabel.text = IsLoggedIn ? $"主公: {_loggedInAccount}" : "未登录账号";
            }
            if (_btnOpenAuth != null)
            {
                _btnOpenAuth.text = IsLoggedIn ? "切换账号" : "登录 / 注册";
            }
        }

        private void RefreshCurrentServerBar()
        {
            if (_selectedServer == null) return;
            if (_currentServerName != null) _currentServerName.text = $"{_selectedServer.Code} {_selectedServer.Name}";
            if (_currentServerDot != null)
            {
                _currentServerDot.RemoveFromClassList("lg-dot-new");
                _currentServerDot.RemoveFromClassList("lg-dot-hot");
                _currentServerDot.RemoveFromClassList("lg-dot-smooth");
                _currentServerDot.RemoveFromClassList("lg-dot-maint");
                _currentServerDot.AddToClassList(GetDotClass(_selectedServer.Status));
            }
            if (_currentServerTag != null)
            {
                _currentServerTag.text = GetStatusLabel(_selectedServer.Status);
                _currentServerTag.RemoveFromClassList("lg-tag-new");
                _currentServerTag.RemoveFromClassList("lg-tag-hot");
                _currentServerTag.RemoveFromClassList("lg-tag-smooth");
                _currentServerTag.RemoveFromClassList("lg-tag-maint");
                _currentServerTag.AddToClassList(GetTagClass(_selectedServer.Status));
            }
        }

        private void SetAuthFeedback(string text, int level)
        {
            if (_authFeedbackLabel == null) return;
            _authFeedbackLabel.text = text ?? string.Empty;
            SetClass(_authFeedbackLabel, "lg-auth-feedback-err", level < 0);
            SetClass(_authFeedbackLabel, "lg-auth-feedback-ok", level > 0);
        }

        private void ShowToast(string msg)
        {
            if (_toastBanner == null || _toastText == null) return;
            _toastText.text = msg;
            SetVisible(_toastBanner, true);
            _toastTimer = 2.4f;
        }

        private void TriggerPop(VisualElement win)
        {
            _animatingWindow = win;
            _modalPopTimer = 0f;
            if (win != null)
            {
                win.style.scale = new Scale(new Vector3(0.92f, 0.92f, 1f));
                win.style.opacity = 0f;
            }
        }

        private void SeedServers()
        {
            _servers.Clear();
            _servers.AddRange(new[]
            {
                new LoginServerInfo { Id = 1,  Code = "S1",  Name = "官渡争雄", Status = LoginServerStatus.Hot,         RoleSummary = "汉室主公 Lv.25", Recommended = true },
                new LoginServerInfo { Id = 2,  Code = "S2",  Name = "赤壁烽火", Status = LoginServerStatus.New,         RoleSummary = "",               Recommended = true },
                new LoginServerInfo { Id = 3,  Code = "S3",  Name = "虎牢扬威", Status = LoginServerStatus.Hot,         RoleSummary = "乱世枭雄 Lv.12", Recommended = true },
                new LoginServerInfo { Id = 4,  Code = "S4",  Name = "夷陵星火", Status = LoginServerStatus.New,         RoleSummary = "",               Recommended = true },
                new LoginServerInfo { Id = 5,  Code = "S5",  Name = "襄樊铁壁", Status = LoginServerStatus.Smooth,      RoleSummary = "",               Recommended = true },
                new LoginServerInfo { Id = 6,  Code = "S6",  Name = "汉中定鼎", Status = LoginServerStatus.Smooth,      RoleSummary = "",               Recommended = true },
                new LoginServerInfo { Id = 7,  Code = "S7",  Name = "街亭奇谋", Status = LoginServerStatus.Smooth,      RoleSummary = "" },
                new LoginServerInfo { Id = 8,  Code = "S8",  Name = "濡须听潮", Status = LoginServerStatus.Hot,         RoleSummary = "" },
                new LoginServerInfo { Id = 9,  Code = "S9",  Name = "白帝托孤", Status = LoginServerStatus.Smooth,      RoleSummary = "" },
                new LoginServerInfo { Id = 10, Code = "S10", Name = "定军斩将", Status = LoginServerStatus.Maintenance, RoleSummary = "" },
                new LoginServerInfo { Id = 11, Code = "S11", Name = "长坂七进", Status = LoginServerStatus.New,         RoleSummary = "" },
                new LoginServerInfo { Id = 12, Code = "S12", Name = "合肥破阵", Status = LoginServerStatus.Smooth,      RoleSummary = "" }
            });
            _selectedServer = _servers[0];
        }

        private void LoadLocalAccounts()
        {
            _accounts.Clear();
            string raw = PlayerPrefs.GetString(PrefAccountsKey, string.Empty);
            if (!string.IsNullOrEmpty(raw))
            {
                try
                {
                    var loaded = JsonConvert.DeserializeObject<Dictionary<string, string>>(raw);
                    if (loaded != null)
                    {
                        foreach (var kv in loaded) _accounts[kv.Key] = kv.Value;
                    }
                }
                catch { /* ignore corrupted local cache */ }
            }

            if (!_accounts.ContainsKey("sanguo01"))
            {
                _accounts["sanguo01"] = HashPassword("sanguo01", "123456");
            }
        }

        private void SaveLocalAccounts()
        {
            PlayerPrefs.SetString(PrefAccountsKey, JsonConvert.SerializeObject(_accounts));
            PlayerPrefs.Save();
        }

        private void RestoreLastState()
        {
            long lastSrvId = ReadLastServer();
            for (int i = 0; i < _servers.Count; i++)
            {
                if (_servers[i].Id == lastSrvId && _servers[i].Status != LoginServerStatus.Maintenance)
                {
                    _selectedServer = _servers[i];
                    break;
                }
            }

            bool remember = PlayerPrefs.GetInt(PrefRememberKey, 1) == 1;
            if (_authRememberToggle != null) _authRememberToggle.value = remember;
            string lastAcc = PlayerPrefs.GetString(PrefLastAccountKey, string.Empty);
            if (remember && !string.IsNullOrEmpty(lastAcc))
            {
                if (_authAccountInput != null) _authAccountInput.value = lastAcc;
                if (Application.isPlaying && ShouldAutoRestoreLogin)
                {
                    string savedCred = PlayerPrefs.GetString(PrefCredentialKey, string.Empty);
                    if (!string.IsNullOrEmpty(savedCred))
                    {
                        bool expired = false;
                        string expRaw = PlayerPrefs.GetString(PrefCredentialExpKey, string.Empty);
                        if (long.TryParse(expRaw, NumberStyles.Integer, CultureInfo.InvariantCulture, out long expUnix) && expUnix > 0L)
                        {
                            expired = DateTimeOffset.UtcNow.ToUnixTimeSeconds() >= expUnix - 30L;
                        }

                        if (expired)
                        {
                            PlayerPrefs.DeleteKey(PrefCredentialKey);
                            PlayerPrefs.DeleteKey(PrefCredentialExpKey);
                            PlayerPrefs.Save();
                        }
                        else
                        {
                            _loggedInAccount = lastAcc;
                            _issuedCredential = savedCred;
                        }
                    }
                }
            }
        }

        private static string HashPassword(string account, string password)
        {
            using var sha = SHA256.Create();
            byte[] bytes = Encoding.UTF8.GetBytes($"sg_v37:{account.ToLowerInvariant()}:{password}");
            byte[] hash = sha.ComputeHash(bytes);
            var sb = new StringBuilder(hash.Length * 2);
            for (int i = 0; i < hash.Length; i++) sb.Append(hash[i].ToString("x2"));
            return sb.ToString();
        }

        private static string GetDotClass(LoginServerStatus s) => s switch
        {
            LoginServerStatus.New => "lg-dot-new",
            LoginServerStatus.Hot => "lg-dot-hot",
            LoginServerStatus.Maintenance => "lg-dot-maint",
            _ => "lg-dot-smooth"
        };

        private static string GetTagClass(LoginServerStatus s) => s switch
        {
            LoginServerStatus.New => "lg-tag-new",
            LoginServerStatus.Hot => "lg-tag-hot",
            LoginServerStatus.Maintenance => "lg-tag-maint",
            _ => "lg-tag-smooth"
        };

        private static string GetStatusLabel(LoginServerStatus s) => s switch
        {
            LoginServerStatus.New => "新服",
            LoginServerStatus.Hot => "火爆",
            LoginServerStatus.Maintenance => "维护",
            _ => "流畅"
        };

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
}
