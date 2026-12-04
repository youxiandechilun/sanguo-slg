using System;
using System.Collections.Generic;
using System.Globalization;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.BattlePlayer;
using Sanguo.Domains.Imperial;
using Sanguo.Domains.Shared;
using Sanguo.Pve;
using Sanguo.UI.PlayerHub.Legion;
using LegionRecord = Sanguo.Domains.Imperial.Legion;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        public void OpenLegion(Action<BattleReplay, BattlePresentation, string, IReadOnlyList<AssetAmount>> showReplay,
            Action<Func<CancellationToken, Task>> configureTeam)
        {
            var panel = LegionPanel.TryMount(_host);
            if (panel == null) { _feedback("军团页面资源尚未就绪。"); return; }
            Attach(panel, panel.ShowError, panel.SetPending, isSubPage: true);

            var directory = new List<LegionRecord>();
            var rules = _app.Config.GetTable("legion_operations")["legion"];
            LegionStatus status = null;
            LegionApplicationsPage applications = null;
            bool hasNext = false;

            void Render()
            {
                var self = status.Self;
                var team = status.Legion;
                var player = _app.Account.Store.Snapshot.Status;
                long pending = self?.ApplicationLegionId ?? 0;
                var balance = _app.Inventory.Store.Snapshot.QuantityOf("gold");
                long cost = player?.VipLevel >= (int)rules["create_vip_discount_level"]
                    ? (long)rules["discounted_create_gold"] : (long)rules["create_gold"];
                int level = (int)rules["create_level"];
                bool cooldown = self?.JoinAfter > _app.Clock.UnixTimeMilliseconds / 1000;
                string createReason = player?.Level < level ? $"主公 Lv.{level} 后可创建" :
                    cooldown ? $"可于 {BeijingTime(DateTimeOffset.FromUnixTimeSeconds(self.JoinAfter))} 再入军团" :
                    balance < cost ? "元宝不足" : null;
                var rows = new LegionDirectoryRow[directory.Count];
                for (int i = 0; i < rows.Length; i++)
                {
                    var entry = directory[i];
                    string reason = pending == entry.Id ? "申请待处理" : cooldown ? createReason : null;
                    rows[i] = new LegionDirectoryRow
                    {
                        Id = LegionIdentity(entry.Id), Name = entry.Name, PowerText = $"战力 {entry.Power:N0}",
                        OccupancyText = $"容量 {entry.Capacity} 人", CanApply = team == null && reason == null,
                        UnavailableReason = reason
                    };
                }

                var state = new LegionViewState
                {
                    Directory = rows, CanLoadMoreDirectory = hasNext,
                    CanCreate = team == null && createReason == null, CreateLockReason = createReason, CreateCostText = $"{cost:N0} 元宝",
                    PendingApplicationText = pending > 0 ? $"等待军团 {LegionIdentity(pending)} 审批" : null
                };
                if (team != null)
                {
                    long viewer = _app.Account.Store.Snapshot.Session?.Role.RoleId ?? 0;
                    int office = self?.Office ?? (team.LeaderId == viewer ? 3 : 1);
                    state.Current = new LegionSummaryView
                    {
                        Id = LegionIdentity(team.Id), Name = team.Name, PowerText = $"战力 {team.Power:N0}",
                        OccupancyText = $"{status.Members.Count}/{team.Capacity} 人", OfficeLabel = OfficeLabel(office),
                        Announcement = status.Info?.Announcement, AdmissionText = status.Info?.FreeJoin == true ? "自由加入" : "需审批"
                    };
                    state.CanLeave = office is 1 or 2;
                    state.LeaveLockReason = office == 3 ? "团长须先移交职务" : null;
                    var members = new LegionMemberView[status.Members.Count];
                    for (int i = 0; i < members.Length; i++)
                    {
                        var member = status.Members[i];
                        string id = LegionIdentity(member.RoleId);
                        members[i] = new LegionMemberView
                        {
                            Id = id, Name = string.IsNullOrEmpty(member.Nickname) ? $"主公 {id}" : member.Nickname,
                            Level = member.Level, OfficeLabel = OfficeLabel(member.Office), PowerText = $"战力 {member.Power:N0}"
                        };
                    }
                    state.Members = members;
                    if (applications != null)
                    {
                        var applicants = new LegionApplicationView[applications.Applications.Count];
                        for (int i = 0; i < applicants.Length; i++)
                        {
                            var playerApplication = applications.Applications[i];
                            string id = LegionIdentity(playerApplication.RoleId);
                            applicants[i] = new LegionApplicationView { Id = id, Name = playerApplication.Nickname, CanApprove = true };
                        }
                        state.Applications = applicants;
                    }
                }
                panel.Show(state);
            }

            async Task LoadDirectory(long cursor, CancellationToken token)
            {
                var page = await _app.Imperial.ListAsync(cursor, token);
                if (cursor == 0) directory.Clear();
                directory.AddRange(page);
                hasNext = page.Count == 100;
            }

            async Task Refresh(CancellationToken token)
            {
                status = await _app.Imperial.StatusAsync(token);
                applications = status.Self?.CanReviewApplications == true
                    ? await _app.Imperial.ApplicationsAsync(cancellationToken: token) : null;
                await LoadDirectory(0, token);
                await Task.WhenAll(_app.Inventory.RefreshAsync(token), _app.Tasks.RefreshRedPointsAsync(token));
                Render();
            }

            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.DailyRequested += () => OpenLegionDaily(showReplay, configureTeam);
            panel.LoadMoreRequested += () => Run(async token =>
            {
                if (!hasNext || directory.Count == 0) return;
                await LoadDirectory(directory[directory.Count - 1].Id, token);
                Render();
            });
            panel.ActionRequested += intent =>
            {
                string id = _app.NewRequestId();
                Run(async token =>
                {
                    switch (intent.Action)
                    {
                        case LegionAction.Create: await _app.Imperial.CreateAsync(intent.Name, intent.FreeJoin, id, token); break;
                        case LegionAction.Apply: await _app.Imperial.ApplyAsync(ParseIdentity(intent.LegionId), id, token); break;
                        case LegionAction.Approve: await _app.Imperial.ApproveAsync(ParseIdentity(intent.TargetRoleId), id, token); break;
                        case LegionAction.Leave: await _app.Imperial.LeaveAsync(id, token); break;
                    }
                    await Refresh(token);
                });
            };
            panel.ShowLoading("正在读取军团名录…");
            Run(Refresh);
        }

        private static string LegionIdentity(long id) => id.ToString(CultureInfo.InvariantCulture);

        private static string OfficeLabel(int office) => office switch
        {
            3 => "团长", 2 => "副团长", 1 => "团员", _ => string.Empty
        };
    }
}
