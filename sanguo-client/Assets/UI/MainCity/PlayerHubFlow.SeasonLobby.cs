using System;
using System.Collections.Generic;
using System.Globalization;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using Sanguo.BattlePlayer;
using Sanguo.Domains.Formation;
using Sanguo.Domains.Imperial;
using Sanguo.Domains.Sandtable;
using Sanguo.Domains.Shared;
using Sanguo.Pve;
using Sanguo.UI.PlayerHub.Seasons;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        public void OpenSeasonLobby(SeasonLobbyMode mode, Action<FormationMode, Func<CancellationToken, Task>> openFormation,
            Action<BattleReplay, BattlePresentation, string, IReadOnlyList<AssetAmount>> showReplay)
        {
            var panel = SeasonLobbyPanel.TryMount(_host, mode);
            if (panel == null) { _feedback("赛季页面资源尚未就绪。"); return; }
            Attach(panel, panel.ShowError, panel.SetPending);
            bool imperial = mode == SeasonLobbyMode.Imperial;
            var formationMode = imperial ? FormationMode.Imperial : FormationMode.Sandtable;
            var configuration = _app.Config.GetTable("imperial_rules");
            var schedule = configuration["schedule"];
            int size = (int)configuration["bracket"]["min_registered_members"];
            int sandLevel = (int)_app.Config.GetTable("sandtable_rules")["unlock_level"];
            long viewer = _app.Account.Store.Snapshot.Session?.Role.RoleId ?? 0;
            LegionStatus legion = null;
            ImperialEvent war = null;
            SandtableResult sand = null;
            long[] imperialRoster = Array.Empty<long>();
            string receipt = null;

            void Render()
            {
                var saved = _app.Formation.Store.Snapshot.PresetFor(formationMode).Draft.Squads;
                var teams = new List<SeasonLobbyRow>();
                for (int i = 0; i < saved.Count; i++)
                {
                    var squad = saved[i];
                    teams.Add(new SeasonLobbyRow($"第 {i + 1} 队", $"{squad.Slots.Count} 名武将",
                        squad.CommanderInstanceId > 0 ? "已配置主将" : "待配置主将", true));
                }
                var now = _app.Clock.ShanghaiNow;
                bool hasFormation = saved.Count > 0 && saved[0].CommanderInstanceId > 0;
                var state = new SeasonLobbyViewState
                {
                    CanEditFormation = true, Teams = teams, LastReceipt = receipt,
                    Formation = hasFormation ? $"已保存 {saved.Count} 队" : "请配置出战编队"
                };
                if (imperial)
                {
                    var monday = now.Date.AddDays(-((int)now.DayOfWeek + 6) % 7);
                    var registrationStart = ImperialScheduleMoment(monday, (string)schedule["registration"][0]);
                    var registrationEnd = ImperialScheduleMoment(monday, (string)schedule["registration"][1]);
                    bool registrationOpen = now >= registrationStart && now < registrationEnd;
                    bool canRegister = CanRegisterLegion(legion, viewer) && imperialRoster.Length >= size;
                    bool registered = war?.Registration?.SignedAtMicroseconds > 0;
                    var room = war?.Room;
                    long legionId = legion?.LegionId ?? 0;
                    var finalRoom = ImperialFinalRoom(war, legionId, viewer,
                        (long)configuration["final"]["contribution"]["min_points_for_reward"]);
                    bool canEnter = room != null || finalRoom != null || war?.OddsBasisPoints.Count > 0 || war?.Auction != null;
                    state.ImperialFinalRoom = finalRoom;
                    state.Season = FormatWeek(war?.Week ?? 0);
                    state.Phase = finalRoom?.SettledRank > 0 ? "本周已结算" : room?.Phase switch
                    {
                        "friday" => "资格赛", "saturday" => "半决赛", "practice" => "练习赛",
                        "final" => room.StartRank > (int)configuration["bracket"]["final_size"] ? "郡王城" : "决赛",
                        null => registrationOpen ? "报名中" : "等待赛程", _ => "皇城赛"
                    };
                    state.Schedule = $"报名 {BeijingTime(registrationStart)} 至 {BeijingTime(registrationEnd)}";
                    state.Registration = registered ? "已报名" : "尚未报名";
                    state.Roster = $"本团 {imperialRoster.Length} 人 · 正式赛至少 {size} 人";
                    state.Room = room != null ? $"战场 {room.Index} · {room.Teams.Count} 支已部署队伍" :
                        finalRoom != null ? $"决赛房间 {finalRoom.RoomIndex}" : "尚未分配房间";
                    state.Camp = room != null && room.Camps.TryGetValue(legionId, out string camp) ? camp : "尚未分配阵营";
                    state.CanRegister = registrationOpen && canRegister && !registered;
                    state.CanEnterRoom = canEnter;
                    state.UnavailableReason = legionId <= 0 ? "加入军团后可报名" : registrationOpen && !canRegister ? "团长或副团长使用满足人数要求的本团名单报名" : null;
                    state.ScheduleRows = new[]
                    {
                        ImperialScheduleRow(monday, schedule, "qualifier", "资格赛"),
                        ImperialScheduleRow(monday, schedule, "semifinal", "半决赛"),
                        new SeasonLobbyRow("皇城决赛", $"{BeijingTime(ImperialScheduleMoment(monday, (string)schedule["gate_start"]))} 开战", null),
                        ImperialScheduleRow(monday, schedule, "auction", "军团拍卖")
                    };
                }
                else
                {
                    var window = sand?.Window;
                    bool levelMet = _app.Account.Store.Snapshot.Status?.Level >= sandLevel;
                    bool registrationOpen = window != null && now >= window.RegistrationOpensAt && now < window.RegistrationClosesAt;
                    state.Season = FormatWeek(window?.Week ?? 0);
                    state.Phase = sand?.Phase switch
                    {
                        "registration" => "报名中", "preparing" => "准备中", "settled" => "本周已结算", "cancelled" => "本周取消",
                        "territory" => "领土争夺", "throne_open_last_life" => "王座争夺", _ => registrationOpen ? "报名中" : "赛季开放情况以服务器为准"
                    };
                    state.Schedule = window == null ? null : $"{BeijingTime(window.StartsAt)} 至 {BeijingTime(window.EndsAt)}";
                    state.Registration = sand?.Registered == true ? "已报名" : "尚未报名";
                    state.Roster = "最多保存三队，武将与实物锦囊不可跨队重复";
                    state.Room = sand?.Shard > 0 ? $"赛区 {sand.Shard} · 席位 {sand.Seat}" : "尚未分配赛区";
                    state.CanEnterRoom = sand?.Shard > 0 && sand.Seat > 0;
                    state.CanRegister = levelMet && registrationOpen && hasFormation && sand?.Registered != true;
                    state.UnavailableReason = !levelMet ? $"主公 Lv.{sandLevel} 开放报名" : registrationOpen && !hasFormation ? "请先配置九州编队" : null;
                    if (window != null)
                        state.ScheduleRows = new[]
                        {
                            new SeasonLobbyRow("报名开启", BeijingTime(window.RegistrationOpensAt), null),
                            new SeasonLobbyRow("报名截止", BeijingTime(window.RegistrationClosesAt), null),
                            new SeasonLobbyRow("开战", BeijingTime(window.StartsAt), null),
                            new SeasonLobbyRow("结算", BeijingTime(window.EndsAt), null)
                        };
                }
                panel.Show(state);
            }

            async Task Refresh(CancellationToken token)
            {
                if (imperial)
                {
                    legion = await _app.Imperial.StatusAsync(token);
                    war = await _app.Imperial.EventAsync(token);
                    imperialRoster = new long[legion.Members.Count];
                    for (int i = 0; i < imperialRoster.Length; i++) imperialRoster[i] = legion.Members[i].RoleId;
                }
                else sand = await _app.Sandtable.StatusAsync(token);
                await _app.Formation.RefreshAsync(token);
                Render();
            }

            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.RefreshRequested += () => Run(Refresh);
            panel.FormationRequested += () => openFormation(formationMode, Refresh);
            panel.RegisterRequested += () =>
            {
                string id = _app.NewRequestId();
                Run(async token =>
                {
                    if (imperial) await _app.Imperial.RegisterAsync(imperialRoster, id, token);
                    else await _app.Sandtable.RegisterAsync(id, token);
                    receipt = imperial ? $"本团 {imperialRoster.Length} 人已报名" : "九州报名已提交";
                    await Refresh(token);
                });
            };
            panel.RoomRequested += () =>
            {
                if (imperial) OpenImperialField(openFormation, showReplay);
                else OpenSandtableField(openFormation, showReplay);
            };
            panel.ShowLoading("正在读取正式赛季进度…");
            Run(Refresh);
        }

        private static bool CanRegisterLegion(LegionStatus legion, long viewer)
        {
            if (legion?.Self != null) return legion.Self.CanReviewApplications;
            if (legion?.Members == null) return false;
            foreach (var member in legion.Members)
                if (member.RoleId == viewer) return member.Office >= 2;
            return false;
        }

        private static SeasonLobbyRow ImperialScheduleRow(DateTime monday, JToken schedule, string phase, string name) =>
            new SeasonLobbyRow(name, $"{BeijingTime(ImperialScheduleMoment(monday, (string)schedule[phase][0]))} 至 " +
                BeijingTime(ImperialScheduleMoment(monday, (string)schedule[phase][1])), null);

        private static DateTimeOffset ImperialScheduleMoment(DateTime monday, string text)
        {
            int day = text.Substring(0, 3) switch
            {
                "MON" => 0, "TUE" => 1, "WED" => 2, "THU" => 3, "FRI" => 4, "SAT" => 5, "SUN" => 6,
                _ => throw new ArgumentException("皇城赛程配置的星期无效。")
            };
            var moment = monday.AddDays(day).Add(TimeSpan.ParseExact(text.Substring(4), @"hh\:mm", CultureInfo.InvariantCulture));
            return new DateTimeOffset(moment, TimeSpan.FromHours(8));
        }
    }
}
