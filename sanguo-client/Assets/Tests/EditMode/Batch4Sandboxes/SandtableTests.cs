using System.Threading.Tasks;
using NUnit.Framework;
using Sanguo.Domains.Sandtable;

namespace Sanguo.Tests.Batch4Sandboxes
{
    public sealed class SandtableTests : SandboxFixture
    {
        private const string Route = "sandtable.command";
        private const string Season = "{\"phase\":\"frontier\",\"window\":{\"week\":20261130},\"map_id\":\"jiuzhou_180\",\"registered\":true}";

        [Test]
        public async Task AllFourteenActionsUseOnlyDocumentedParameters()
        {
            var service = new SandtableService(Http, Clock, Configs);
            await AssertCommand(Route, "{\"action\":\"status\"}", Season, () => service.StatusAsync());
            await AssertCommand(Route, "{\"action\":\"forecast\"}", Season, () => service.ForecastAsync());
            await AssertCommand(Route, "{\"action\":\"rank\"}", Season, () => service.RankAsync());
            await AssertCommand(Route, "{\"action\":\"route\",\"team\":1,\"node\":180,\"target_seat\":6}",
                Season, () => service.RouteAsync(1, 180, 6));
            await AssertCommand(Route, "{\"action\":\"report\",\"report_id\":\"9007199254740993\"}",
                Season, () => service.ReportAsync(Snowflake));
            await AssertCommand(Route, "{\"action\":\"reports\"}", Season, () => service.ReportsAsync());
            await AssertCommand(Route, "{\"action\":\"reports\",\"report_id\":\"9007199254740993\"}",
                Season, () => service.ReportsAsync(Snowflake));
            await AssertCommand(Route, "{\"action\":\"register\",\"request_id\":\"a1\"}", Season, () => service.RegisterAsync("a1"));
            await AssertCommand(Route, "{\"action\":\"march\",\"request_id\":\"a2\",\"team\":2,\"node\":180}",
                Season, () => service.MarchAsync(2, 180, requestId: "a2"));
            await AssertCommand(Route, "{\"action\":\"recall\",\"request_id\":\"a3\",\"team\":1}", Season, () => service.RecallAsync(1, "a3"));
            await AssertCommand(Route, "{\"action\":\"scout\",\"request_id\":\"a4\",\"team\":1,\"node\":3}", Season, () => service.ScoutAsync(1, 3, "a4"));
            await AssertCommand(Route, "{\"action\":\"build_camp\",\"request_id\":\"a5\",\"team\":1,\"node\":3}",
                Season, () => service.BuildCampAsync(1, 3, "a5"));
            await AssertCommand(Route, "{\"action\":\"abandon_camp\",\"request_id\":\"a6\",\"team\":1,\"node\":3}",
                Season, () => service.AbandonCampAsync(1, 3, "a6"));
            await AssertCommand(Route, "{\"action\":\"resupply\",\"request_id\":\"a7\",\"team\":1}", Season, () => service.ResupplyAsync(1, "a7"));
            await AssertCommand(Route, "{\"action\":\"tactic\",\"request_id\":\"a8\",\"team\":1,\"node\":3,\"tactic\":\"flood\"}",
                Season, () => service.TacticAsync(1, 3, SandtableTactic.Flood, "a8"));
        }

        [Test]
        public async Task WeatherPathAndArmyRemainVisibleAcrossPartialResponses()
        {
            var service = new SandtableService(Http, Clock, Configs);
            var nowSeconds = Now / 1000;
            Transport.Reply = $@"{{""phase"":""frontier"",""window"":{{""week"":20261130,""starts_at"":""2026-12-06T10:00:00+08:00""}},
                ""map_id"":""jiuzhou_180"",""registered"":true,""shard"":1,""revision"":99,""seat"":6,
                ""nodes"":[{{""id"":2,""kind"":2,""flood_until"":{nowSeconds + 100},""exile_camps"":""AQID""}}],
                ""player"":{{""teams"":[{{""position"":1,""units"":null,""arrival_at"":{nowSeconds + 40},
                    ""cut_until"":{nowSeconds + 60},""path"":""AgM=""}}],""first_captures"":[18446744073709551615]}},
                ""forecast"":[{{""from"":""2026-12-06T21:00:00+08:00"",""until"":""2026-12-07T00:00:00+08:00"",""weather"":""rain""}}]}}";
            await service.StatusAsync();
            var snapshot = service.Store.Snapshot;
            Assert.That(snapshot.GetNode(2).ExileCamps, Is.EqualTo(new byte[] { 1, 2, 3 }));
            Assert.That(snapshot.Player.Teams[0].Path, Is.EqualTo(new byte[] { 2, 3 }));
            Assert.That(snapshot.Player.Teams[0].Units, Is.Empty);
            Assert.That(snapshot.Player.FirstCaptures[0], Is.EqualTo(ulong.MaxValue));
            Assert.That(service.GetTeamTimers(1).ArrivalSeconds, Is.EqualTo(40));
            Assert.That(service.GetTeamTimers(1).DefenseBreakSeconds, Is.EqualTo(60));
            Assert.That(service.GetWeatherQueue()[0].Weather, Is.EqualTo("rain"));
            var path = new byte[180];
            Assert.That(service.TryPreviewPath(1, 2, path, out var result), Is.True);
            Assert.That(path[result.NodeCount - 1], Is.EqualTo(2));
            Assert.That(result.TravelSeconds, Is.GreaterThanOrEqualTo(129));
            Assert.That(service.TryPreviewPath(1, 180, path, out _), Is.False);

            Transport.Reply = @"{""phase"":""frontier"",""window"":{""week"":20261130},""map_id"":""jiuzhou_180"",
                ""registered"":false,""reports"":{""entries"":null,""next_before"":""9007199254740993""}}";
            await service.ReportsAsync();
            Assert.That(service.Store.Snapshot.GetNode(2), Is.SameAs(snapshot.GetNode(2)));
            Assert.That(service.Store.Snapshot.Player, Is.SameAs(snapshot.Player));
            Assert.That(service.Store.Snapshot.ReportPage.Entries, Is.Empty);
            Assert.That(service.Store.Snapshot.ReportPage.NextBefore, Is.EqualTo(Snowflake));
            Assert.That(service.Store.Snapshot.Revision, Is.EqualTo(99));
            Elapsed = 60_000;
            Assert.That(service.GetTeamTimers(1).DefenseBreakSeconds, Is.Zero);
        }
    }
}
