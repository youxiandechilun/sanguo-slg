using System;
using System.Collections.Generic;
using System.Threading.Tasks;
using NUnit.Framework;
using Sanguo.Core;
using Sanguo.Network;
using Sanguo.Pve;

namespace Sanguo.Tests.Batch3
{
    public sealed class PveProtocolTests
    {
        [Test]
        public async Task LegacySpecialPvePresentationUsesAuthoritativeBattleSide()
        {
            var transport = new Batch3Transport();
            transport.Queue(@"{""data"":{""attempts_used"":1},
                ""presentation"":{""scene_type"":""demon_boss"",""initial_units"":[
                    {""unit_id"":""boss"",""side"":0,""row"":1,""col"":2}]},
                ""replay"":{""tick_rate_hz"":10,""total_ticks"":600,""final_units"":[
                    {""unit_id"":""boss"",""side"":1}]} }");
            var result = await NewService(transport).ExecuteAsync(PveCommands.DemonChallenge("legacy-presentation"));
            var initial = result.Presentation.CreateInitialUnits(result.Replay)[0];
            Assert.That(initial.Side, Is.EqualTo(1));
            Assert.That(initial.Row, Is.EqualTo(1));
            Assert.That(initial.Column, Is.EqualTo(2));
            Assert.That(result.Presentation.InitialUnits[0].Side, Is.Zero);
        }

        [TestCaseSource(nameof(AllPveCommands))]
        public async Task SendsOnlyActionFields(Func<PveService, Task> run, string request, string data)
        {
            var transport = new Batch3Transport();
            transport.Queue("{\"data\":" + data + "}");
            await run(NewService(transport));
            transport.Check(0, "pve.command", request);
        }

        [Test]
        public async Task CampaignAttemptCanResumeAndReplayAReceiptWithoutReplacingNewProgress()
        {
            var transport = new Batch3Transport();
            var service = NewService(transport);
            transport.Queue(@"{""data"":{""reference"":""17"",""stage"":8,""loan"":true,""active"":true}}");
            transport.Queue(@"{""data"":{""reference"":""17"",""stage"":8,""loan"":true,""ignited"":true,""active"":true}}");
            transport.Queue(@"{""data"":{""reference"":""17"",""stage"":8,""loan"":true,""ignited"":true,""active"":true}}");
            transport.Queue(@"{""data"":{""stage"":8,""outcome"":""win"",""best_stars"":3,""first_clear"":true},
                ""rewards"":[{""item_id"":""copper"",""quantity"":4000000001}],
                ""replay"":{""tick_rate_hz"":10,""total_ticks"":1,""events"":null,""final_units"":null}}");
            transport.Queue(@"{""data"":{""stage"":9,""outcome"":""win"",""best_stars"":2}}");
            transport.Queue(@"{""data"":{""stage"":8,""outcome"":""win"",""best_stars"":3},
                ""replay"":{""tick_rate_hz"":10,""total_ticks"":1,""events"":null,""final_units"":null}}");

            int replays = 0;
            service.ReplayReady += replay => replays++;
            await service.ExecuteAsync(PveCommands.CampaignStart("start-id", 8));
            PveSnapshot started = service.Store.Current;
            Assert.That(started.ActiveCampaignAttempt.Reference, Is.EqualTo("17"));
            await service.ExecuteAsync(PveCommands.CampaignIgnite("ignite-id", 8, "17"));
            await service.ExecuteAsync(PveCommands.CampaignResume("17"));
            Assert.That(service.Store.Current.ActiveCampaignAttempt.Ignited, Is.True);
            Assert.That(started.ActiveCampaignAttempt.Ignited, Is.False);

            PveOperation<CampaignBattle> fight = PveCommands.CampaignFight("fight-id", 8, reference: "17");
            PveResult<CampaignBattle> settlement = await service.ExecuteAsync(fight);
            Assert.That(service.Store.Current.ActiveCampaignAttempt, Is.Null);
            Assert.That(settlement.Rewards[0].Quantity, Is.EqualTo(4000000001L));
            await service.ExecuteAsync(PveCommands.CampaignFight("newer", 9));
            PveResult<CampaignBattle> receipt = await service.ReadReceiptAsync(fight);

            Assert.That(receipt.Data.Stage, Is.EqualTo(8));
            Assert.That(receipt.Replay.Events, Is.Empty);
            Assert.That(service.Store.Current.LatestCampaignBattle.Stage, Is.EqualTo(9));
            Assert.That(replays, Is.EqualTo(2));
            transport.Check(5, "pve.command",
                @"{""mode"":""campaign"",""action"":""receipt"",""reference"":""fight-id""}");
        }

        [Test]
        public async Task DailyAcceptsBothShapesAndPreservesDetailedTiersInOldSnapshots()
        {
            var transport = new Batch3Transport();
            var service = NewService(transport);
            transport.Queue(@"{""data"":[{""dungeon"":""treasury"",""remaining_attempts"":5,
                ""tiers"":[{""tier"":1,""recommended_power"":5000000000,""drops"":null}]}]}");
            transport.Queue(@"{""data"":{""dungeon"":""treasury"",""remaining_attempts"":5}}");
            transport.Queue(@"{""data"":[{""dungeon"":""treasury"",""remaining_attempts"":4,
                ""highest_cleared_tier"":1,""completed_tier"":1}]}");

            PveResult<IReadOnlyList<DailyDungeon>> catalog = await service.ExecuteAsync(PveCommands.DailyList());
            PveResult<DailyChallengeData> loss =
                await service.ExecuteAsync(PveCommands.DailyChallenge("loss", "treasury", 1));
            PveResult<DailyChallengeData> victory =
                await service.ExecuteAsync(PveCommands.DailyChallenge("win", "treasury", 1));
            Assert.That(loss.Data.Won, Is.False);
            Assert.That(victory.Data.Won, Is.True);
            Assert.That(catalog.Data[0].Tiers[0].Cleared, Is.False);
            Assert.That(catalog.Data[0].Tiers[0].Drops, Is.Empty);
            Assert.That(service.Store.Current.DailyDungeons[0].Tiers[0].Cleared, Is.True);
            Assert.That(service.Store.Current.DailyDungeons[0].Tiers[0].RecommendedPower, Is.EqualTo(5000000000L));
            Assert.That(service.Store.Current.DailyDungeons[0].RemainingAttempts, Is.EqualTo(4));
        }

        [Test]
        public async Task LongValuesAndNullCollectionsStaySafeForAfkDemonAndMaze()
        {
            var transport = new Batch3Transport();
            var service = NewService(transport);
            transport.Queue(@"{""data"":{""seconds_limit"":86400,""available"":null},""rewards"":null}");
            transport.Queue(@"{""data"":[{""role_id"":""9223372036854775807"",""damage"":7000000000000000000}]}");
            transport.Queue(@"{""data"":{""claimed_mask"":5,""milestones"":null}}");
            transport.Queue(@"{""data"":{""floor"":15,""health"":{""3201"":{""hp"":0,""max_hp"":6000000000}},
                ""choices"":null,""relics"":null,""pending_relics"":[""r1""]}}");
            transport.Queue(@"{""data"":null}");
            PveResult<AfkStatus> afk = await service.ExecuteAsync(PveCommands.AfkStatus());
            PveResult<IReadOnlyList<DemonRank>> ranking = await service.ExecuteAsync(PveCommands.DemonRank());
            PveResult<DemonStatus> demon = await service.ExecuteAsync(PveCommands.DemonStatus());
            PveResult<MazeStatus> maze = await service.ExecuteAsync(PveCommands.BaguaStatus());
            PveResult<IReadOnlyList<EliteBoss>> elites = await service.ExecuteAsync(PveCommands.EliteList());

            Assert.That(afk.Data.SecondsLimit, Is.EqualTo(86400L));
            Assert.That(afk.Data.Available, Is.Empty);
            Assert.That(afk.Rewards, Is.Empty);
            Assert.That(ranking.Data[0].RoleId, Is.EqualTo(long.MaxValue));
            Assert.That(ranking.Data[0].Damage, Is.EqualTo(7000000000000000000L));
            Assert.That(demon.Data.IsClaimed(3), Is.True);
            Assert.That(demon.Data.IsClaimed(2), Is.False);
            Assert.That(demon.Data.Milestones, Is.Empty);
            Assert.That(maze.Data.Floor, Is.EqualTo(15));
            Assert.That(maze.Data.Health[3201].Hp, Is.Zero);
            Assert.That(maze.Data.Health[3201].MaxHp, Is.EqualTo(6000000000L));
            Assert.That(maze.Data.Choices, Is.Empty);
            Assert.That(maze.Data.Relics, Is.Empty);
            Assert.That(maze.Data.PendingRelics, Is.EqualTo(new[] { "r1" }));
            Assert.That(elites.Data, Is.Empty);
        }

        [Test]
        public async Task ChangingRolesDiscardsInFlightResponses()
        {
            var transport = new Batch3Transport();
            var service = NewService(transport);
            var response = new TaskCompletionSource<GameHttpResponse>(TaskCreationOptions.RunContinuationsAsynchronously);
            transport.Queue(() => response.Task);
            Task<PveResult<MazeStatus>> outdated = service.ExecuteAsync(PveCommands.BaguaStatus());
            service.Reset();
            response.SetResult(Batch3Transport.Response(@"{""data"":{""floor"":7}}"));

            bool cancelled = false;
            try
            {
                await outdated;
            }
            catch (OperationCanceledException)
            {
                cancelled = true;
            }
            Assert.That(cancelled, Is.True);
            Assert.That(service.Store.Current.Maze, Is.Null);
        }

        private static PveService NewService(Batch3Transport transport) =>
            new PveService(new GameHttpClient(GameEnvironment.Dev, new ServerClock(), transport));

        private static TestCaseData Case<T>(PveOperation<T> command, string request, string data) =>
            new TestCaseData(new Func<PveService, Task>(service => service.ExecuteAsync(command)), request, data)
                .SetName($"PveProtocol_{command.Mode}_{command.Action}");

        private static IEnumerable<TestCaseData> AllPveCommands()
        {
            yield return Case(PveCommands.CampaignList(),
                @"{""mode"":""campaign"",""action"":""list""}", @"[]");
            yield return Case(PveCommands.CampaignStatus(8),
                @"{""mode"":""campaign"",""action"":""status"",""stage"":8}", @"[]");
            yield return Case(PveCommands.CampaignStart("id", 8),
                @"{""mode"":""campaign"",""action"":""start"",""request_id"":""id"",""stage"":8}", @"{""stage"":8}");
            yield return Case(PveCommands.CampaignResume("17"),
                @"{""mode"":""campaign"",""action"":""resume"",""reference"":""17""}", @"{""stage"":8}");
            yield return Case(PveCommands.CampaignIgnite("id", 8, "17"),
                @"{""mode"":""campaign"",""action"":""ignite"",""request_id"":""id"",""stage"":8,""reference"":""17""}", @"{}");
            yield return Case(PveCommands.CampaignAbandon("id", 8, "17"),
                @"{""mode"":""campaign"",""action"":""abandon"",""request_id"":""id"",""stage"":8,""reference"":""17""}", @"{}");
            yield return Case(PveCommands.CampaignTrial("id"),
                @"{""mode"":""campaign"",""action"":""trial"",""request_id"":""id""}", @"{}");
            yield return Case(PveCommands.CampaignTrialSkip("id"),
                @"{""mode"":""campaign"",""action"":""trial_skip"",""request_id"":""id""}", @"{}");
            yield return Case(PveCommands.CampaignFight("id", 8, true, "17"),
                @"{""mode"":""campaign"",""action"":""fight"",""request_id"":""id"",""stage"":8,""choice"":1,""reference"":""17""}", @"{}");
            yield return Case(PveCommands.CampaignSweep("id", 8, 5),
                @"{""mode"":""campaign"",""action"":""sweep"",""request_id"":""id"",""stage"":8,""count"":5}", @"{}");
            yield return Case(PveCommands.AfkStatus(),
                @"{""mode"":""afk"",""action"":""status""}", @"{""seconds_limit"":86400,""available"":null}");
            yield return Case(PveCommands.AfkClaim("id"),
                @"{""mode"":""afk"",""action"":""claim"",""request_id"":""id""}", @"{}");
            yield return Case(PveCommands.AfkQuick("id"),
                @"{""mode"":""afk"",""action"":""quick"",""request_id"":""id""}", @"{}");
            yield return Case(PveCommands.EliteList(3201),
                @"{""mode"":""elite"",""action"":""list"",""general_id"":3201}", @"null");
            yield return Case(PveCommands.EliteChallenge("id", 7),
                @"{""mode"":""elite"",""action"":""challenge"",""request_id"":""id"",""stage"":7}", @"{""boss"":7}");
            yield return Case(PveCommands.EliteSweep("id", 7, 2),
                @"{""mode"":""elite"",""action"":""sweep"",""request_id"":""id"",""stage"":7,""count"":2}", @"{""boss"":7}");
            yield return Case(PveCommands.EliteReset("id", 7),
                @"{""mode"":""elite"",""action"":""reset"",""request_id"":""id"",""stage"":7}", @"{""boss"":7}");
            yield return Case(PveCommands.DailyList("treasury"),
                @"{""mode"":""daily"",""action"":""list"",""key"":""treasury""}", @"[]");
            yield return Case(PveCommands.DailyChallenge("id", "treasury", 2),
                @"{""mode"":""daily"",""action"":""challenge"",""request_id"":""id"",""key"":""treasury"",""difficulty"":2}", @"{""dungeon"":""treasury""}");
            yield return Case(PveCommands.DailySweep("id", "treasury", 2, 1),
                @"{""mode"":""daily"",""action"":""sweep"",""request_id"":""id"",""key"":""treasury"",""difficulty"":2}", @"[]");
            yield return Case(PveCommands.DailyBuy("id", "treasury", 2),
                @"{""mode"":""daily"",""action"":""buy"",""request_id"":""id"",""key"":""treasury"",""count"":2}", @"{""dungeon"":""treasury""}");
            yield return Case(PveCommands.DailySweepAll("id"),
                @"{""mode"":""daily"",""action"":""sweep_all"",""request_id"":""id""}", @"[]");
            yield return Case(PveCommands.TowerStatus(500),
                @"{""mode"":""tower"",""action"":""status"",""stage"":500}", @"{}");
            yield return Case(PveCommands.TowerChallenge("id", 500),
                @"{""mode"":""tower"",""action"":""challenge"",""request_id"":""id"",""stage"":500}", @"{}");
            yield return Case(PveCommands.TowerSweep("id"),
                @"{""mode"":""tower"",""action"":""sweep"",""request_id"":""id""}", @"{}");
            yield return Case(PveCommands.DemonStatus(),
                @"{""mode"":""demon_boss"",""action"":""status""}", @"{}");
            yield return Case(PveCommands.DemonRank(1),
                @"{""mode"":""demon_boss"",""action"":""rank"",""count"":1}", @"[{""role_id"":""9223372036854775807""}]");
            yield return Case(PveCommands.DemonBuy("id"),
                @"{""mode"":""demon_boss"",""action"":""buy"",""request_id"":""id""}", @"{}");
            yield return Case(PveCommands.DemonChallenge("id"),
                @"{""mode"":""demon_boss"",""action"":""challenge"",""request_id"":""id""}", @"{}");
            yield return Case(PveCommands.DemonClaim("id", 3),
                @"{""mode"":""demon_boss"",""action"":""claim"",""request_id"":""id"",""stage"":3}", @"{}");
            yield return Case(PveCommands.BaguaStatus(),
                @"{""mode"":""bagua_maze"",""action"":""status""}", @"{""health"":{""3201"":{""hp"":9223372036854775807,""max_hp"":9223372036854775807}}}");
            yield return Case(PveCommands.BaguaChoose("id", 3, 5, new[] { 3201 }),
                @"{""mode"":""bagua_maze"",""action"":""choose"",""request_id"":""id"",""choice"":3,""stage"":5,""general_ids"":[3201]}", @"{}");
            yield return Case(PveCommands.BaguaChallenge("id", 3, 5, new[] { 3201 }),
                @"{""mode"":""bagua_maze"",""action"":""challenge"",""request_id"":""id"",""choice"":3,""stage"":5,""general_ids"":[3201]}", @"{}");
            yield return Case(PveCommands.BaguaRelic("id", 3, 5),
                @"{""mode"":""bagua_maze"",""action"":""relic"",""request_id"":""id"",""choice"":3,""stage"":5}", @"{}");
            yield return Case(PveCommands.BaguaRevive("id", true),
                @"{""mode"":""bagua_maze"",""action"":""revive"",""request_id"":""id"",""key"":""paid""}", @"{}");
            yield return Case(PveCommands.BaguaBuy("id", "offer"),
                @"{""mode"":""bagua_maze"",""action"":""buy"",""request_id"":""id"",""key"":""offer""}", @"{}");
            yield return Case(PveCommands.BaguaSkip("id"),
                @"{""mode"":""bagua_maze"",""action"":""skip"",""request_id"":""id""}", @"{}");
        }
    }
}
