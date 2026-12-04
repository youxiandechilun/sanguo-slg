using System;
using System.Collections.Generic;
using System.Globalization;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.App;
using Sanguo.BattlePlayer;
using Sanguo.Domains.Shared;
using Sanguo.Network;
using Sanguo.Pve;
using Sanguo.UI.PlayerHub.BattleHistory;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        private readonly struct HistoryEntry
        {
            public readonly long Id;
            public readonly string Mode;
            public readonly DateTimeOffset PlayedAt;
            public readonly int Winner;
            public readonly int ViewerSide;
            public readonly CompetitiveReportSource? CompetitiveSource;

            public HistoryEntry(long id, string mode, DateTimeOffset playedAt, int winner, CompetitiveReportSource? source = null, int viewerSide = 0)
            {
                Id = id; Mode = mode; PlayedAt = playedAt; Winner = winner; CompetitiveSource = source; ViewerSide = viewerSide;
            }
        }

        private void OpenBattleHistory(Action<BattleReplay, BattlePresentation, string, IReadOnlyList<AssetAmount>> showReplay)
        {
            var panel = BattleHistoryPanel.TryMount(_host);
            if (panel == null)
            {
                _feedback("战报页面资源尚未就绪。");
                return;
            }
            Attach(panel, panel.ShowError, panel.SetPending);

            var settings = _app.Config.GetTable("account_home")["settings"];
            var retentionDays = (int)settings["report_retention_days"];
            var limit = (int)settings["recent_reports_per_player"];
            var reports = new Dictionary<string, HistoryEntry>(StringComparer.Ordinal);
            panel.ReplayRequested += text => Run(async token =>
            {
                if (!reports.TryGetValue(text, out var row)) throw new ArgumentException("战报已离开最近记录。");
                if (row.Mode == "sandtable")
                {
                    var detail = (await _app.Sandtable.ReportAsync(row.Id, token)).Report;
                    if (detail?.Replay == null) throw new ArgumentException("九州战报缺少回放数据。");
                    showReplay?.Invoke(detail.Replay.WithSceneFallback("sandtable"), detail.Presentation,
                        ReportMode(row.Mode), Array.Empty<AssetAmount>());
                    return;
                }
                var receipt = row.CompetitiveSource is { } source
                    ? await _app.CompetitiveHistory.ReadReportAsync(source, row.Id, token)
                    : await _app.Pve.ReadReportAsync(row.Id, token);
                if (receipt?.Replay == null) throw new ArgumentException("此战报缺少回放数据。");
                string scene = row.CompetitiveSource switch
                {
                    CompetitiveReportSource.Arena => "arena",
                    CompetitiveReportSource.Sheji => "sheji",
                    CompetitiveReportSource.Imperial => "imperial",
                    _ => null
                };
                showReplay?.Invoke(receipt.Replay.WithSceneFallback(scene), receipt.Presentation,
                    ReportMode(row.Mode), receipt.Rewards);
            });
            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.ShowLoading("正在读取服务端战报…");
            Run(async token =>
            {
                var pve = _app.Pve.ReadReportsAsync(token);
                var arena = TryCompetitiveList(CompetitiveReportSource.Arena, token);
                var sheji = TryCompetitiveList(CompetitiveReportSource.Sheji, token);
                var imperial = TryCompetitiveList(CompetitiveReportSource.Imperial, token);
                bool canReadSandtable = _app.Account.Store.Snapshot.Status?.Level >= 25;
                var sandtable = canReadSandtable ? ReadSandHistory(token) : Task.FromResult(Array.Empty<HistoryEntry>());
                await Task.WhenAll(pve, arena, sheji, imperial, sandtable);
                var all = new List<HistoryEntry>();
                AddHistoryEntries(all, pve.Result, null);
                AddHistoryEntries(all, arena.Result, CompetitiveReportSource.Arena);
                AddHistoryEntries(all, sheji.Result, CompetitiveReportSource.Sheji);
                AddHistoryEntries(all, imperial.Result, CompetitiveReportSource.Imperial);
                all.AddRange(sandtable.Result);
                all.Sort((a, b) => a.PlayedAt == b.PlayedAt ? b.Id.CompareTo(a.Id) : b.PlayedAt.CompareTo(a.PlayedAt));
                var rows = new BattleHistoryRow[Math.Min(all.Count, limit)];
                reports.Clear();
                long duplicateKey = long.MaxValue;
                for (int i = 0; i < rows.Length; i++)
                {
                    var report = all[i];
                    string id = report.Id.ToString(CultureInfo.InvariantCulture);
                    while (reports.ContainsKey(id)) id = (duplicateKey--).ToString(CultureInfo.InvariantCulture);
                    reports.Add(id, report);
                    rows[i] = new BattleHistoryRow
                    {
                        Id = id,
                        ModeName = ReportMode(report.Mode),
                        TimeText = BeijingTime(report.PlayedAt),
                        OutcomeText = HistoryOutcome(report),
                        CanReplay = true
                    };
                }
                panel.Show(new BattleHistoryViewState { Reports = rows, RetentionDays = retentionDays, Limit = limit });
            });
        }

        private async Task<PveReportList> TryCompetitiveList(CompetitiveReportSource source, CancellationToken token)
        {
            try { return await _app.CompetitiveHistory.ReadReportsAsync(source, token); }
            catch (GameApiException error) when (error.HttpStatus == 404 && error.Code == 0) { return null; }
        }

        private async Task<HistoryEntry[]> ReadSandHistory(CancellationToken token)
        {
            try
            {
                var pages = (await _app.Sandtable.ReportsAsync(cancellationToken: token)).Reports?.Entries;
                if (pages == null || pages.Count == 0) return Array.Empty<HistoryEntry>();
                var rows = new HistoryEntry[pages.Count];
                for (int i = 0; i < rows.Length; i++)
                {
                    var entry = pages[i];
                    rows[i] = new HistoryEntry(entry.Id, "sandtable", DateTimeOffset.FromUnixTimeSeconds(entry.ResolvedAt), entry.WinnerSide);
                }
                return rows;
            }
            catch (GameApiException error) when (error.HttpStatus is 404 or 409) { return Array.Empty<HistoryEntry>(); }
        }

        private static void AddHistoryEntries(List<HistoryEntry> all, PveReportList list, CompetitiveReportSource? source)
        {
            if (list == null) return;
            foreach (var report in list.Reports)
                all.Add(new HistoryEntry(report.ReportId, report.Mode, report.PlayedAt, report.WinnerSide, source, report.ViewerSide));
        }

        private static string HistoryOutcome(HistoryEntry report)
        {
            if (report.Winner is not (0 or 1)) return "平局";
            if (report.Mode == "sandtable") return report.Winner == 0 ? "攻方胜" : "守方胜";
            return report.Winner == report.ViewerSide ? "胜利" : "未获胜";
        }

        private static string ReportMode(string mode) => mode switch
        {
            "campaign" => "主线征战",
            "elite" => "精英征讨",
            "daily" => "日常副本",
            "tower" => "过关斩将",
            "demon_boss" => "魔将讨伐",
            "bagua_maze" => "八卦奇门",
            "arena" => "校场排位",
            "arena_practice" => "校场练习",
            "sheji" => "社稷百城",
            "sandtable" => "九州沙盘",
            "imperial" => "洛阳皇城战",
            _ => "战报"
        };
    }
}
