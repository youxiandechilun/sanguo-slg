using System;
using System.Globalization;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.App;
using Sanguo.UI.PlayerHub.Leaderboard;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        public void OpenLeaderboards()
        {
            var panel = LeaderboardPanel.TryMount(_host);
            if (panel == null) { _feedback("排行榜界面资源尚未就绪。"); return; }
            Attach(panel, panel.ShowError, panel.SetPending);
            const int pageSize = 20;
            var kind = LeaderboardKind.Sheji;
            PlayerLeaderboardSnapshot snapshot = null;
            int page = 0;

            void Render()
            {
                if (snapshot == null) return;
                int pages = Math.Max(1, (snapshot.Entries.Count + pageSize - 1) / pageSize);
                page = Math.Clamp(page, 0, pages - 1);
                int start = page * pageSize;
                var rows = new LeaderboardRow[Math.Min(pageSize, snapshot.Entries.Count - start)];
                for (int i = 0; i < rows.Length; i++) rows[i] = PresentLeaderboardRow(snapshot.Entries[start + i], snapshot.Mine?.Id);
                var locked = snapshot.LockedReason switch
                {
                    "not_registered" => "尚未报名本期九州沙盘", "waiting_for_shard" => "已报名，等待分配赛区",
                    null or "" => null, _ => snapshot.LockedReason
                };
                string period = snapshot.Week > 0 ? FormatWeek(snapshot.Week) : "本服实时";
                if (snapshot.Shard > 0) period += $" · 赛区 {snapshot.Shard}";
                panel.Show(new LeaderboardViewState
                {
                    Kind = kind, Rows = rows, ValueLabel = kind is LeaderboardKind.Power or LeaderboardKind.Legion ? "战力" : "积分",
                    CurrentRow = snapshot.Mine == null ? null : PresentLeaderboardRow(snapshot.Mine, snapshot.Mine.Id),
                    CurrentStatusText = kind == LeaderboardKind.Legion ? "本团暂无排名" : "暂无个人排名",
                    StatusText = locked ?? (snapshot.Frozen ? "本期已结算" : null), IsLocked = locked != null,
                    ServerTime = snapshot.UpdatedAt, PeriodLabel = period, PeriodStart = snapshot.StartsAt, PeriodEnd = snapshot.EndsAt,
                    PageText = $"{page + 1} / {pages}", CanPrevious = page > 0, CanNext = page + 1 < pages,
                    PreviousCursor = page > 0 ? (page - 1).ToString(CultureInfo.InvariantCulture) : null,
                    NextCursor = page + 1 < pages ? (page + 1).ToString(CultureInfo.InvariantCulture) : null
                });
            }

            async Task Refresh(CancellationToken token)
            {
                var board = kind switch
                {
                    LeaderboardKind.Sheji => PlayerLeaderboard.Sheji, LeaderboardKind.Sandtable => PlayerLeaderboard.Sandtable,
                    LeaderboardKind.Power => PlayerLeaderboard.Power, LeaderboardKind.Legion => PlayerLeaderboard.Legion,
                    _ => throw new ArgumentException("未知排行榜。")
                };
                snapshot = await _app.Leaderboards.ListAsync(board, cancellationToken: token);
                token.ThrowIfCancellationRequested();
                Render();
            }

            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.RefreshRequested += () => Run(Refresh);
            panel.BoardSelected += next =>
            {
                kind = next;
                page = 0;
                panel.ShowLoading("正在读取排行榜…");
                Run(Refresh);
            };
            panel.PageRequested += request =>
            {
                if (request.Kind != kind || !int.TryParse(request.Cursor, NumberStyles.None, CultureInfo.InvariantCulture, out page)) return;
                Render();
            };
            panel.ShowLoading("正在读取排行榜…");
            Run(Refresh);
        }

        private static LeaderboardRow PresentLeaderboardRow(PlayerLeaderboardEntry entry, string current) => new LeaderboardRow
        {
            SubjectId = entry.Id, Name = entry.Name, Position = entry.Rank, Value = entry.Score, IsCurrent = entry.Id == current,
            Detail = entry.OriginServerId > 0 ? $"原区 {entry.OriginServerId}" : null
        };
    }
}
