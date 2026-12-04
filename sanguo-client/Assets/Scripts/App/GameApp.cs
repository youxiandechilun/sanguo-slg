using System;
using System.Collections.Generic;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using Sanguo.Arena;
using Sanguo.BattlePlayer;
using Sanguo.Config;
using Sanguo.Core;
using Sanguo.Domains.Account;
using Sanguo.Domains.Activity;
using Sanguo.Domains.Formation;
using Sanguo.Domains.Growth;
using Sanguo.Domains.Imperial;
using Sanguo.Domains.Inventory;
using Sanguo.Domains.LiveOps.Chat;
using Sanguo.Domains.LiveOps.Commercial;
using Sanguo.Domains.LiveOps.Tasks;
using Sanguo.Domains.Mail;
using Sanguo.Domains.Preview;
using Sanguo.Domains.Recruit;
using Sanguo.Domains.Sandtable;
using Sanguo.Domains.Sheji;
using Sanguo.Network;
using Sanguo.Pve;

namespace Sanguo.App
{
    public sealed class GameApp : IDisposable
    {
        private readonly GameHttpClient _http;
        private bool _noticesEnabled = true;
        private bool _disposed;

        public GameApp(GameEnvironment environment, ConfigRepository config, IGameHttpTransport httpTransport = null,
            IGameStreamTransport streamTransport = null, ServerClock clock = null, RequestIdGenerator requestIds = null)
        {
            Environment = environment ?? throw new ArgumentNullException(nameof(environment));
            Config = config ?? throw new ArgumentNullException(nameof(config));
            Clock = clock ?? new ServerClock();
            _http = new GameHttpClient(Environment, Clock, httpTransport ?? new UnityWebRequestTransport(), requestIds);
            Stream = new GameStreamClient(Environment, streamTransport);
            var formation = Config.GetTable("formation_rules");
            Account = new AccountService(_http, Clock, Config.Pve.StaminaRecoveryInterval);
            Inventory = new InventoryService(_http);
            Mail = new MailService(_http);
            Recruit = new RecruitService(_http);
            Growth = new GrowthService(_http);
            Formation = new FormationService(_http, ReadFormationIds(formation));
            Pve = new PveService(_http);
            CompetitiveHistory = new CompetitiveBattleHistoryService(_http);
            Arena = new ArenaService(_http, Clock);
            Sheji = new ShejiService(_http, Clock, Config);
            Sandtable = new SandtableService(_http, Clock, Config);
            Imperial = new ImperialService(_http, Clock, Config);
            Commercial = new CommercialService(_http);
            Leaderboards = new LeaderboardService(_http);
            Tasks = new TasksService(_http);
            Chat = new ChatService(_http);
            Activity = new ActivityService(_http, Clock, Config);
            Preview = new GamePreviewService(_http);

            var noticeRules = Config.GetTable("legion_operations")["notices"];
            Marquee = new MarqueeQueue((int)noticeRules["max_visible_queue"], (int)noticeRules["display_seconds"],
                (int)noticeRules["collapse_same_subject_seconds"]);
            var grid = formation["grid"];
            Replay = new BattleReplayController(new LandscapeGridMapper(1200, 900,
                grid["attacker_x"].ToObject<double[]>(), grid["defender_x"].ToObject<double[]>(),
                grid["lane_y"].ToObject<double[]>()));
            Lifecycle = new AppLifecycleCoordinator(OnForegroundChanged, RefreshSessionAsync);

            Chat.BindStream(Stream);
            Stream.NoticeReceived += Marquee.Enqueue;
            Activity.Store.ClaimableCountChanged += RedPoints.SetActivityClaimable;
            Pve.ReplayPresented += SetPresentedReplay;
            Arena.ReplayReady += SetReplay;
            Account.RoleChanged += OnRoleChanged;
            _http.TokenExpired += OnTokenExpired;
        }

        public GameEnvironment Environment { get; }
        public ConfigRepository Config { get; }
        public ServerClock Clock { get; }
        public GameStreamClient Stream { get; }
        public AppLifecycleCoordinator Lifecycle { get; }
        public AccountService Account { get; }
        public InventoryService Inventory { get; }
        public MailService Mail { get; }
        public RecruitService Recruit { get; }
        public GrowthService Growth { get; }
        public FormationService Formation { get; }
        public PveService Pve { get; }
        public CompetitiveBattleHistoryService CompetitiveHistory { get; }
        public ArenaService Arena { get; }
        public ShejiService Sheji { get; }
        public SandtableService Sandtable { get; }
        public ImperialService Imperial { get; }
        public CommercialService Commercial { get; }
        public LeaderboardService Leaderboards { get; }
        public TasksService Tasks { get; }
        public RedPointStore RedPoints => Tasks.RedPoints;
        public ChatService Chat { get; }
        public ActivityService Activity { get; }
        public GamePreviewService Preview { get; }
        public MarqueeQueue Marquee { get; }
        public BattleReplayController Replay { get; }
        public ViewportMetrics Viewport { get; private set; }
        public event Action<ViewportMetrics> ViewportChanged;
        public event Action SessionExpired;

        public static async Task<GameApp> CreateAsync(GameEnvironment environment, IConfigSource configSource,
            CancellationToken token = default)
        {
            var config = await ConfigRepository.LoadAsync(configSource, token);
            token.ThrowIfCancellationRequested();
            return new GameApp(environment, config);
        }

        public string NewRequestId()
        {
            if (_disposed) throw new ObjectDisposedException(nameof(GameApp));
            return _http.NewRequestId();
        }

        public void Tick(double unscaledDeltaSeconds)
        {
            if (_disposed || !Lifecycle.IsForeground) return;
            Activity.Tick();
            Marquee.Tick(unscaledDeltaSeconds);
            Replay.Tick(unscaledDeltaSeconds);
        }

        public void UpdateViewport(int width, int height, ViewportRect safeArea)
        {
            var next = SafeAreaViewport.Calculate(width, height, safeArea);
            if (next.Screen.Equals(Viewport.Screen) && next.SafeArea.Equals(Viewport.SafeArea)) return;
            Viewport = next;
            ViewportChanged?.Invoke(next);
        }

        public void SetNoticesEnabled(bool enabled)
        {
            if (_noticesEnabled == enabled) return;
            _noticesEnabled = enabled;
            if (!enabled) Marquee.Reset();
            StartStreamIfReady();
        }

        public async Task RefreshSessionAsync(CancellationToken token = default)
        {
            if (Account.Store.Snapshot.Session == null) return;
            await Task.WhenAll(Account.RefreshAsync(token), Tasks.RefreshAsync(token), Activity.RefreshAsync(token));
        }

        private void OnRoleChanged(AccountSession session)
        {
            Stream.Reset();
            Inventory.ResetRole();
            Mail.ResetRole();
            Recruit.ResetRole();
            Growth.ResetRole();
            Formation.ResetRole();
            Pve.Reset();
            CompetitiveHistory.Reset();
            Arena.Reset();
            Sheji.Reset();
            Sandtable.Reset();
            Imperial.Reset();
            Commercial.Reset();
            Leaderboards.Reset();
            Tasks.Reset();
            Activity.Reset();
            Chat.Reset(session?.Role.RoleId ?? 0);
            Marquee.Reset();
            Replay.Reset();

            if (session == null) return;
            StartStreamIfReady();
            Lifecycle.RefreshForeground();
        }

        private void OnForegroundChanged(bool foreground)
        {
            Activity.SetForeground(foreground);
            if (foreground) StartStreamIfReady();
            else Stream.Stop();
        }

        private void StartStreamIfReady()
        {
            if (!_disposed && Lifecycle.IsForeground && !string.IsNullOrEmpty(_http.AccessToken))
                Stream.Start(_http.AccessToken, _noticesEnabled);
        }

        private void OnTokenExpired()
        {
            Account.ResetRole();
            SessionExpired?.Invoke();
        }

        private void SetReplay(BattleReplay replay) => Replay.Load(replay);
        private void SetPresentedReplay(BattleReplay replay, BattlePresentation presentation) =>
            Replay.Load(replay, presentation?.CreateInitialUnits(replay));

        private static IEnumerable<int> ReadFormationIds(JToken table)
        {
            foreach (var item in table["formations"])
                yield return (int)item["id"];
        }

        public void Dispose()
        {
            if (_disposed) return;

            _disposed = true;
            Lifecycle.Dispose();
            Activity.SetForeground(false);
            Account.ResetRole();
            Account.RoleChanged -= OnRoleChanged;
            _http.TokenExpired -= OnTokenExpired;
            Pve.ReplayPresented -= SetPresentedReplay;
            Arena.ReplayReady -= SetReplay;
            Activity.Store.ClaimableCountChanged -= RedPoints.SetActivityClaimable;
            Chat.UnbindStream(Stream);
            Stream.NoticeReceived -= Marquee.Enqueue;
            Stream.Dispose();
        }
    }
}
