using System;
using System.Collections.Generic;
using System.Threading.Tasks;
using Sanguo.Domains.LiveOps.Tasks;
using Sanguo.UI.PlayerHub.Mail;
using Sanguo.UI.PlayerHub.Tasks;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        public void OpenMail()
        {
            var panel = MailPanel.TryMount(_host);
            if (panel == null)
            {
                _feedback("邮件页面资源尚未就绪。");
                return;
            }
            Attach(panel, panel.ShowError, panel.SetPending);

            string selected = null;
            void Render()
            {
                var snapshot = _app.Mail.Store.Snapshot;
                var letters = new MailLetterView[snapshot.Letters.Count];
                for (int i = 0; i < letters.Length; i++)
                {
                    var letter = snapshot.Letters[i];
                    letters[i] = new MailLetterView
                    {
                        MailId = letter.MailId.ToString(),
                        Subject = letter.Subject,
                        CreatedAt = BeijingTime(letter.CreatedAt),
                        ClaimedAt = letter.ClaimedAt.HasValue ? BeijingTime(letter.ClaimedAt.Value) : null,
                        Ranked = letter.Ranked,
                        CategoryLabel = letter.Category switch
                        {
                            "system" => "系统",
                            "rank_reward" => "排行奖励",
                            "purchase" => "购买权益",
                            "social" => "社交",
                            "merge" => "合服",
                            _ => null
                        },
                        ExpiresAt = letter.ExpiresAt.HasValue ? BeijingTime(letter.ExpiresAt.Value) : null,
                        Rewards = Rewards(letter.Grants)
                    };
                }
                panel.Show(new MailViewState { Letters = letters, HasMore = snapshot.Next != 0, SelectedMailId = selected });
            }

            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.MailSelected += id => { selected = id; Render(); };
            panel.ClaimRequested += id => Run(async token =>
            {
                var claimed = await _app.Mail.ClaimAsync(ParseIdentity(id), token);
                Render();
                if (claimed.ClaimedAt.HasValue)
                {
                    var granted = Rewards(claimed.Grants);
                    if (granted.Count > 0)
                    {
                        panel.ShowClaimedRewards(granted, "已领取「" + claimed.Subject + "」附件道具");
                    }
                    await Task.WhenAll(_app.Inventory.RefreshAsync(token), _app.Tasks.RefreshRedPointsAsync(token));
                }
            });
            panel.ClaimAllRequested += ids => Run(async token =>
            {
                var allGranted = new List<PlayerHub.PlayerHubReward>();
                int claimedCount = 0;
                for (int i = 0; i < ids.Count; i++)
                {
                    var claimed = await _app.Mail.ClaimAsync(ParseIdentity(ids[i]), token);
                    if (claimed.ClaimedAt.HasValue)
                    {
                        claimedCount++;
                        var granted = Rewards(claimed.Grants);
                        for (int k = 0; k < granted.Count; k++) allGranted.Add(granted[k]);
                    }
                }
                Render();
                if (allGranted.Count > 0)
                {
                    panel.ShowClaimedRewards(allGranted, "一键领取了 " + claimedCount + " 封邮件的全部附件");
                }
                if (claimedCount > 0)
                {
                    await Task.WhenAll(_app.Inventory.RefreshAsync(token), _app.Tasks.RefreshRedPointsAsync(token));
                }
            });
            panel.LoadMoreRequested += () => Run(async token => { await _app.Mail.LoadMoreAsync(token); Render(); });
            panel.ShowLoading("正在读取服务器邮件…");
            Run(async token => { await _app.Mail.RefreshAsync(token); Render(); });
        }

        public void OpenTasks(TaskTab initialTab = TaskTab.Daily)
        {
            var panel = TaskPanel.TryMount(_host);
            if (panel == null)
            {
                _feedback("任务页面资源尚未就绪。");
                return;
            }
            Attach(panel, panel.ShowError, panel.SetPending);

            var tab = initialTab;
            void Render(TasksStatus status)
            {
                if (status == null) return;
                panel.Show(new TaskViewState
                {
                    BusinessDay = status.BusinessDay,
                    DailyPoints = status.DailyPoints,
                    OpeningDay = status.OpeningDay,
                    OpeningEndsAt = BeijingTime(status.OpeningEnd),
                    OpeningClosed = status.OpeningEnd != default && _app.Clock.ShanghaiNow >= status.OpeningEnd,
                    Tab = tab,
                    DailyTasks = TaskRows(status.DailyTasks),
                    DailyChests = TaskRows(status.DailyChests),
                    OpeningTasks = TaskRows(status.OpeningTasks),
                    OpeningMilestones = TaskRows(status.OpeningMilestones),
                    Achievements = TaskRows(status.Achievements)
                });
            }

            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.TabSelected += next => { tab = next; Render(_app.Tasks.Store.Snapshot.Status); };
            panel.ClaimRequested += intent =>
            {
                var requestId = _app.NewRequestId();
                Run(async token =>
                {
                    await _app.Tasks.ClaimAsync(ToTaskScope(intent.Scope), intent.Key, requestId, intent.BusinessDay, token);
                    var status = _app.Tasks.Store.Snapshot;
                    Render(status.RefreshPending ? await _app.Tasks.RefreshAsync(token) : status.Status);
                    await _app.Inventory.RefreshAsync(token);
                });
            };
            panel.ShowLoading("正在读取任务进度…");
            Run(async token => Render(await _app.Tasks.RefreshAsync(token)));
        }

        private IReadOnlyList<TaskRowView> TaskRows(IReadOnlyList<TaskProgress> rows)
        {
            var result = new TaskRowView[rows.Count];
            for (int i = 0; i < result.Length; i++)
            {
                var row = rows[i];
                result[i] = new TaskRowView
                {
                    Id = row.Id, Name = row.Name, Progress = row.Progress, Target = row.Target, Points = row.Points,
                    OpensDay = row.OpensDay, IsOpen = row.Open, IsComplete = row.Complete, IsClaimed = row.Claimed,
                    Rewards = Rewards(row.Grants)
                };
            }
            return result;
        }

        private static TaskRewardScope ToTaskScope(TaskClaimScope scope) => scope switch
        {
            TaskClaimScope.DailyChest => TaskRewardScope.DailyChest,
            TaskClaimScope.OpeningTask => TaskRewardScope.OpeningTask,
            TaskClaimScope.OpeningMilestone => TaskRewardScope.OpeningMilestone,
            TaskClaimScope.Achievement => TaskRewardScope.Achievement,
            _ => throw new ArgumentOutOfRangeException(nameof(scope))
        };
    }
}
