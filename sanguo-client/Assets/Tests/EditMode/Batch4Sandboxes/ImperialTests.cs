using System.Threading.Tasks;
using NUnit.Framework;
using Sanguo.Domains.Imperial;

namespace Sanguo.Tests.Batch4Sandboxes
{
    public sealed class ImperialTests : SandboxFixture
    {
        private const string Route = "imperial.command";
        private const string NoLegion = "{\"data\":{\"legion_id\":0}}";
        private const string Legion = "{\"data\":{\"legion_id\":\"9007199254740993\",\"leader_id\":\"9007199254740994\",\"power\":9007199254740993}}";
        private const string Role = "{\"data\":{\"server_id\":1,\"origin_server_id\":1,\"role_id\":9007199254740993}}";
        private const string NoItems = "{\"data\":null}";
        private const string Team = "{\"data\":{\"Role\":{\"role_id\":9007199254740993},\"Legion\":700,\"At\":\"camp1\",\"Units\":null,\"Conditions\":null}}";

        [Test]
        public async Task AllLegionCommandsUseTheCorrectIdEncoding()
        {
            var service = new ImperialService(Http, Clock, Configs);
            await AssertCommand(Route, "{\"action\":\"list\",\"target_role_id\":\"9007199254740993\"}", NoItems, () => service.ListAsync(Snowflake));
            Assert.That(service.Store.Snapshot.Directory, Is.Empty);
            await AssertCommand(Route, "{\"action\":\"status\"}", NoLegion, () => service.StatusAsync());
            await AssertCommand(Route, "{\"action\":\"event\"}", "{\"data\":{\"week\":20261130}}", () => service.EventAsync());
            await AssertCommand(Route, "{\"action\":\"create\",\"request_id\":\"c1\",\"name\":\"群雄\",\"open\":true}",
                Legion, () => service.CreateAsync("群雄", true, "c1"));
            Assert.That(service.Store.Snapshot.Legion.Id, Is.EqualTo(Snowflake));
            Assert.That(service.Store.Snapshot.Legion.Power, Is.EqualTo(Snowflake));
            await AssertCommand(Route, "{\"action\":\"apply\",\"request_id\":\"c2\",\"legion_id\":\"9007199254740993\"}",
                "{\"data\":{\"application\":9007199254740993,\"donated\":20}}", () => service.ApplyAsync(Snowflake, "c2"));
            Assert.That(service.Store.Snapshot.Application.Application, Is.EqualTo(Snowflake));
            await AssertCommand(Route, "{\"action\":\"approve\",\"request_id\":\"c3\",\"target_role_id\":\"9007199254740993\"}",
                Legion, () => service.ApproveAsync(Snowflake, "c3"));
            await AssertCommand(Route, "{\"action\":\"leave\",\"request_id\":\"c4\"}", Role, () => service.LeaveAsync("c4"));
            Assert.That(service.Store.Snapshot.Legion, Is.Null);
            await AssertCommand(Route, "{\"action\":\"remove\",\"request_id\":\"c5\",\"target_role_id\":\"9007199254740993\"}",
                Role, () => service.RemoveAsync(Snowflake, "c5"));
            await AssertCommand(Route, "{\"action\":\"disband\",\"request_id\":\"c6\"}", Role, () => service.DisbandAsync("c6"));
            await AssertCommand(Route, "{\"action\":\"promote\",\"request_id\":\"c7\",\"target_role_id\":\"9007199254740993\",\"open\":false}",
                Legion, () => service.PromoteAsync(Snowflake, false, "c7"));
            await AssertCommand(Route, "{\"action\":\"transfer\",\"request_id\":\"c8\",\"target_role_id\":\"9007199254740993\"}",
                Legion, () => service.TransferAsync(Snowflake, "c8"));
            await AssertCommand(Route, "{\"action\":\"announce\",\"request_id\":\"c9\",\"text\":\"\"}", "{\"data\":{\"free_join\":true}}",
                () => service.AnnounceAsync("", "c9"));
            await AssertCommand(Route, "{\"action\":\"admission\",\"request_id\":\"c10\",\"open\":false}",
                "{\"data\":{\"free_join\":false}}", () => service.AdmissionAsync(false, "c10"));
        }

        [Test]
        public async Task LegionDailyCommandsUnwrapNestedDataAndBossReplay()
        {
            var service = new ImperialService(Http, Clock, Configs);
            await AssertCommand(Route, "{\"action\":\"checkin\",\"request_id\":\"d1\",\"index\":2}", "{\"data\":35}",
                () => service.CheckInAsync(2, "d1"));
            Assert.That(service.Store.Snapshot.CheckInProgress, Is.EqualTo(35));
            await AssertCommand(Route, "{\"action\":\"claim_checkin\",\"request_id\":\"d2\",\"index\":3}", NoItems,
                () => service.ClaimCheckInAsync(3, "d2"));
            await AssertCommand(Route, "{\"action\":\"research\",\"request_id\":\"d3\",\"amount\":15,\"key\":\"siege\"}",
                "{\"data\":{\"Level\":5,\"Extra\":9007199254740993}}", () => service.ResearchAsync(LegionResearchBranch.Siege, 15, "d3"));
            Assert.That(service.Store.Snapshot.Research["siege"].Extra, Is.EqualTo(Snowflake));
            await AssertCommand(Route, "{\"action\":\"boss\",\"request_id\":\"d4\"}",
                "{\"data\":{\"remaining_hp\":1,\"damage\":9007199254740993,\"remaining_attempts\":2}," +
                "\"replay\":{\"seed\":71,\"tick_rate_hz\":10,\"total_ticks\":1,\"events\":null,\"final_units\":null}}",
                () => service.BossAsync("d4"));
            Assert.That(service.Store.Snapshot.Boss.Damage, Is.EqualTo(Snowflake));
            Assert.That(service.Store.Snapshot.BossReplay, Is.Not.Null);
            await AssertCommand(Route, "{\"action\":\"boss_claim\",\"request_id\":\"d5\",\"key\":\"clear\"}", NoItems,
                () => service.ClaimBossAsync(LegionBossReward.Clear, "d5"));
            Assert.That(service.Store.Snapshot.LastRewards, Is.Empty);
        }

        [Test]
        public async Task LegionStatusRestoresSelfAndDailyAfterRoleReset()
        {
            var service = new ImperialService(Http, Clock, Configs);
            service.Reset();
            const string memberStatus = @"{""data"":{""legion"":{""legion_id"":""9007199254740993"",""leader_id"":""9007199254740994""},
                ""self"":{""office"":2},""daily"":{""day"":20261204,
                ""checkin"":{""legion_id"":""9007199254740993"",""signed"":true,""progress"":40,""chests"":[
                    {""index"":1,""required_progress"":20,""claimed"":true,""claimable"":false},
                    {""index"":2,""required_progress"":40,""claimed"":false,""claimable"":true}]},
                ""research"":{""donated"":15,""daily_limit"":30,""remaining"":15,""branches"":{""attack"":{""level"":1,""extra"":9007199254740993}}},
                ""boss"":{""open"":true,""attempts_used"":1,""attempts_limit"":2,""remaining_attempts"":1,""hits"":1,
                    ""damage"":9007199254740993,""max_hp"":9007199254740994,""remaining_hp"":1,
                    ""participation_claimed"":true,""clear_claimed"":false,""participation_claimable"":false,""clear_claimable"":false}}}}";
            await AssertCommand(Route, "{\"action\":\"status\"}", memberStatus, () => service.StatusAsync());
            var restored = service.Store.Snapshot;
            Assert.That(restored.Self.CanReviewApplications, Is.True);
            Assert.That(restored.Daily.Day, Is.EqualTo(20261204));
            Assert.That(restored.Daily.CheckIn.LegionId, Is.EqualTo(Snowflake));
            Assert.That(restored.Daily.CheckIn.Signed, Is.True);
            Assert.That(restored.Daily.CheckIn.Chests[0].Claimed, Is.True);
            Assert.That(restored.Daily.CheckIn.Chests[1].Claimable, Is.True);
            Assert.That(restored.CheckInProgress, Is.EqualTo(40L));
            Assert.That(restored.Daily.Research.Donated, Is.EqualTo(15L));
            Assert.That(restored.Daily.Research.Remaining, Is.EqualTo(15L));
            Assert.That(restored.Research["attack"].Level, Is.EqualTo(1));
            Assert.That(restored.Research["attack"].Extra, Is.EqualTo(Snowflake));
            Assert.That(restored.Daily.Boss.Open, Is.True);
            Assert.That(restored.Daily.Boss.RemainingAttempts, Is.EqualTo(1));
            Assert.That(restored.Daily.Boss.MaxHp, Is.EqualTo(Snowflake + 1));
            Assert.That(restored.Daily.Boss.Damage, Is.EqualTo(Snowflake));
            Assert.That(restored.Daily.Boss.ParticipationClaimed, Is.True);
            Assert.That(restored.RequiresDailyRefresh, Is.False);

            await AssertCommand(Route, "{\"action\":\"claim_checkin\",\"request_id\":\"daily-claim\",\"index\":2}", NoItems,
                () => service.ClaimCheckInAsync(2, "daily-claim"));
            Assert.That(service.Store.Snapshot.RequiresDailyRefresh, Is.True);
            Assert.That(restored.RequiresDailyRefresh, Is.False);

            service.Reset();
            Assert.That(service.Store.Snapshot.Self, Is.Null);
            Assert.That(service.Store.Snapshot.Daily, Is.Null);
            const string formerMemberStatus = @"{""data"":{""legion_id"":0,
                ""self"":{""office"":0,""application_legion_id"":""9007199254740994"",""join_after"":1796180400},
                ""daily"":{""day"":20261204,""checkin"":{""legion_id"":""9007199254740993"",""signed"":true,
                    ""progress"":40,""chests"":[{""index"":2,""required_progress"":40,""claimed"":false,""claimable"":true}]}}}}";
            await AssertCommand(Route, "{\"action\":\"status\"}", formerMemberStatus, () => service.StatusAsync());
            var former = service.Store.Snapshot;
            Assert.That(former.Legion, Is.Null);
            Assert.That(former.PendingApplicationLegionId, Is.EqualTo(Snowflake + 1));
            Assert.That(former.Self.JoinAfter, Is.EqualTo(1796180400L));
            Assert.That(former.Daily.CheckIn.LegionId, Is.EqualTo(Snowflake));
            Assert.That(former.Daily.CheckIn.Chests[0].Claimable, Is.True);
            Assert.That(former.Daily.Boss, Is.Null);
            Assert.That(former.Daily.Research, Is.Null);
            Assert.That(former.CheckInProgress, Is.EqualTo(40L));
        }

        [Test]
        public async Task LegionApplicationsUseExactIdsAndClearWhenOfficeChanges()
        {
            var service = new ImperialService(Http, Clock, Configs);
            const string officerStatus = @"{""data"":{""legion"":{""legion_id"":""9007199254740993"",""leader_id"":""9007199254740994""},""self"":{""office"":2}}}";
            const string firstPage = @"{""data"":{""applications"":[{""role_id"":""9007199254740993"",""server_id"":1001,
                ""origin_server_id"":999,""nickname"":""申请者"",""level"":25,""power"":9007199254740994}],""next_after_id"":""9007199254740993""}}";
            await AssertCommand(Route, "{\"action\":\"status\"}", officerStatus, () => service.StatusAsync());
            await AssertCommand(Route, "{\"action\":\"applications\"}", firstPage, () => service.ApplicationsAsync());
            var previous = service.Store.Snapshot;
            var applicant = previous.ApplicationPage.Applications[0];
            Assert.That(applicant.RoleId, Is.EqualTo(Snowflake));
            Assert.That(applicant.OriginServerId, Is.EqualTo(999L));
            Assert.That(applicant.Power, Is.EqualTo(Snowflake + 1));
            Assert.That(previous.ApplicationPage.NextAfterId, Is.EqualTo(Snowflake));
            await AssertCommand(Route, "{\"action\":\"applications\",\"target_role_id\":\"9007199254740993\"}",
                "{\"data\":{\"applications\":[]}}", () => service.ApplicationsAsync(previous.ApplicationPage.NextAfterId));
            Assert.That(service.Store.Snapshot.ApplicationPage.Applications, Is.Empty);
            Assert.That(service.Store.Snapshot.ApplicationPage.NextAfterId, Is.Zero);
            Assert.That(previous.ApplicationPage.Applications.Count, Is.EqualTo(1));

            await AssertCommand(Route, "{\"action\":\"applications\"}", firstPage, () => service.ApplicationsAsync());
            await AssertCommand(Route, "{\"action\":\"status\"}", officerStatus.Replace("\"office\":2", "\"office\":1"),
                () => service.StatusAsync());
            Assert.That(service.Store.Snapshot.Self.CanReviewApplications, Is.False);
            Assert.That(service.Store.Snapshot.ApplicationPage, Is.Null);
        }

        [Test]
        public async Task EveryWarCommandAndAuctionUpdateUsesItsDocumentedShape()
        {
            var service = new ImperialService(Http, Clock, Configs);
            Assert.That(service.Map.Nodes.Count, Is.EqualTo(37));
            Assert.That(service.Map.AreAdjacent("camp1", "supply1"), Is.True);
            Assert.That(service.Map.AreAdjacent("camp1", "hall"), Is.False);
            await AssertCommand(Route, "{\"action\":\"register\",\"request_id\":\"w1\",\"members\":[9007199254740993,2,3,4,5]}",
                "{\"data\":{\"Legion\":9007199254740993,\"Signed\":1796180000000000,\"Seed\":1,\"Roster\":null}}",
                () => service.RegisterAsync(new[] { Snowflake, 2L, 3L, 4L, 5L }, "w1"));
            Assert.That(service.Store.Snapshot.Registration.Roster, Is.Empty);
            await AssertCommand(Route, "{\"action\":\"camp\",\"request_id\":\"w2\",\"index\":1}",
                "{\"data\":{\"9007199254740993\":\"camp1\"}}", () => service.CampAsync(1, "w2"));
            Assert.That(service.Store.Snapshot.Camps[Snowflake], Is.EqualTo("camp1"));
            await AssertCommand(Route, "{\"action\":\"deploy\",\"request_id\":\"w3\"}", Team, () => service.DeployAsync("w3"));
            await AssertCommand(Route, "{\"action\":\"march\",\"request_id\":\"w4\",\"key\":\"supply1\"}", Team, () => service.MarchAsync("supply1", "w4"));
            await AssertCommand(Route, "{\"action\":\"place\",\"request_id\":\"w5\",\"key\":\"supply1\"}", Team, () => service.PlaceAsync("supply1", "w5"));
            await AssertCommand(Route, "{\"action\":\"hit_gate\",\"request_id\":\"w6\",\"key\":\"gate1\"}", Team, () => service.HitGateAsync("gate1", "w6"));
            await AssertCommand(Route, "{\"action\":\"repair\",\"request_id\":\"w7\"}", Team, () => service.RepairAsync("w7"));
            await AssertCommand(Route, "{\"action\":\"accelerate\",\"request_id\":\"w8\"}", Team, () => service.AccelerateAsync("w8"));
            await AssertCommand(Route, "{\"action\":\"equip\",\"request_id\":\"w9\",\"key\":\"ram\"}", Team, () => service.EquipAsync(SiegeEquipment.Ram, "w9"));
            Assert.That(service.Store.Snapshot.Teams[Snowflake].Units, Is.Empty);
            Assert.That(service.Store.Snapshot.Teams[Snowflake].Conditions, Is.Empty);
            await AssertCommand(Route, "{\"action\":\"prediction\",\"request_id\":\"w10\",\"legion_id\":\"9007199254740993\",\"amount\":20}",
                "{\"data\":{\"remaining_tickets\":980,\"odds_bp\":{\"9007199254740993\":25000}}}", () => service.PredictAsync(Snowflake, 20, "w10"));
            Assert.That(service.Store.Snapshot.OddsBasisPoints[Snowflake], Is.EqualTo(25000));

            Transport.Reply = @"{""data"":{""week"":20261130,""regent"":""9007199254740993"",
                ""auction"":{""Legion"":9007199254740993,""Eligible"":[{""Role"":{""role_id"":9007199254740993},""Points"":2}],
                ""Lots"":[{""ID"":""tally"",""Buyer"":{""role_id"":0},""Price"":0,""Done"":false}]}}}";
            await service.EventAsync();
            var previous = service.Store.Snapshot;
            Assert.That(previous.Event.Regent, Is.EqualTo(Snowflake));
            Assert.That(service.GetAuctionLotState(1, Snowflake).CanBid, Is.True);
            Assert.That(service.GetAuctionLotState(1, Snowflake).MinimumBid, Is.EqualTo(300));
            await AssertCommand(Route, "{\"action\":\"bid\",\"request_id\":\"w11\",\"amount\":300,\"index\":1}",
                "{\"data\":{\"ID\":\"tally\",\"Buyer\":{\"role_id\":9007199254740993},\"Price\":300,\"Done\":false}}",
                () => service.BidAsync(1, 300, requestId: "w11"));
            Assert.That(service.Store.Snapshot.Auction.Lots[0].Price, Is.EqualTo(300));
            Assert.That(previous.Auction.Lots[0].Price, Is.Zero);
            Assert.That(service.GetAuctionLotState(1, Snowflake).MinimumBid, Is.EqualTo(330));
            Assert.That(service.GetAuctionLotState(1, Snowflake).Dividend, Is.EqualTo(270));

            await AssertCommand(Route, "{\"action\":\"bid\",\"request_id\":\"w12\",\"legion_id\":\"9007199254740993\",\"index\":1,\"buyout\":true}",
                "{\"data\":{\"ID\":\"tally\",\"Buyer\":{\"role_id\":9007199254740993},\"Price\":1200,\"Done\":true}}",
                () => service.BuyoutAsync(1, Snowflake, "w12"));
            Assert.That(service.GetAuctionLotState(1, Snowflake).CanBid, Is.False);
            Assert.That(service.GetAuctionLotState(1, Snowflake).DividendState, Is.EqualTo(AuctionDividendState.Settled));
            service.Reset();
            Assert.That(service.Store.Snapshot.Auction, Is.Null);
        }
    }
}
