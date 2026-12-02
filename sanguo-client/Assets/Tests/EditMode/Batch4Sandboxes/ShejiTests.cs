using System.Threading.Tasks;
using NUnit.Framework;
using Sanguo.Domains.Sheji;

namespace Sanguo.Tests.Batch4Sandboxes
{
    public sealed class ShejiTests : SandboxFixture
    {
        private const string Week = "{\"week\":20261130}";
        private const string Route = "sheji.command";

        [Test]
        public async Task AllNineActionsUseOnlyDocumentedParameters()
        {
            var service = new ShejiService(Http, Clock, Configs);
            await AssertCommand(Route, "{\"action\":\"list\"}", Week, () => service.ListAsync());
            await AssertCommand(Route, "{\"action\":\"city\",\"city_id\":1}", Week, () => service.CityAsync(1));
            await AssertCommand(Route, "{\"action\":\"status\"}", Week, () => service.StatusAsync());
            await AssertCommand(Route, "{\"action\":\"rank\",\"week\":20261123}", "{\"week\":20261123}", () => service.RankAsync(20261123));
            await AssertCommand(Route, "{\"action\":\"challenge\",\"request_id\":\"s:1\",\"city_id\":100,\"version\":\"9007199254740993\"}",
                Week, () => service.ChallengeAsync(100, Snowflake, "s:1"));
            await AssertCommand(Route, "{\"action\":\"claim\",\"request_id\":\"s:2\"}",
                Week, () => service.ClaimAsync(requestId: "s:2"));
            await AssertCommand(Route, "{\"action\":\"leave\",\"request_id\":\"s:3\",\"city_id\":1,\"version\":\"0\"}",
                Week, () => service.LeaveAsync(1, 0, "s:3"));
            await AssertCommand(Route, "{\"action\":\"defend\",\"request_id\":\"s:4\"}",
                Week, () => service.DefendAsync(requestId: "s:4"));
            await AssertCommand(Route, "{\"action\":\"receipt\",\"request_id\":\"s:1\"}",
                Week, () => service.ReceiptAsync("s:1"));
        }

        [Test]
        public async Task CastleTimersUseClockAndProductionUsesSharedCycle()
        {
            var service = new ShejiService(Http, Clock, Configs);
            var changed = 0;
            service.Store.Changed += _ => changed++;
            Transport.Reply = @"{""week"":20261130,""order_cap"":6,""orders"":{""quantity"":4},
                ""city"":{""city_id"":1,""tier"":""mythic"",""version"":""9007199254740993"",
                ""shield_until"":""2026-12-06T21:35:00+08:00"",""fatigue_at"":""2026-12-07T01:05:00+08:00"",
                ""defense_power"":9007199254740993,""copper_per_hour"":100,""material_each_per_hour"":40,
                ""score_per_hour"":10,""rare_per_cycle"":[{""item_id"":""wash_stone"",""quantity"":8}]},
                ""rewards"":null,""rankings"":null}";
            var data = await service.StatusAsync();
            var snapshot = service.Store.Snapshot;
            Assert.That(snapshot.OwnedCity.Version, Is.EqualTo(Snowflake));
            Assert.That(snapshot.OwnedCity.DefensePower, Is.EqualTo(Snowflake));
            Assert.That(snapshot.ClaimPreview, Is.Empty);
            Assert.That(data.Rankings, Is.Empty);
            Assert.That(service.GetTimers(snapshot.OwnedCity).ShieldSeconds, Is.EqualTo(29 * 60));
            Assert.That(service.GetTimers(snapshot.OwnedCity).FatigueSeconds, Is.EqualTo(239 * 60));
            Assert.That(service.GetTimers(snapshot.OwnedCity).RareCycleSeconds, Is.EqualTo(239 * 60));
            var production = service.GetProductionPreview(snapshot.OwnedCity);
            Assert.That(production.Hours, Is.EqualTo(4));
            Assert.That(production.Copper, Is.EqualTo(400));
            Assert.That(production.MaterialEach, Is.EqualTo(160));
            Assert.That(production.CityCoins, Is.EqualTo(40));
            Assert.That(production.RareItems[0].Quantity, Is.EqualTo(8));

            Elapsed = 29 * 60 * 1000;
            Assert.That(service.GetTimers(snapshot.OwnedCity).ShieldSeconds, Is.Zero);
            Transport.Reply = "{\"week\":20261130,\"outcome\":\"leave\"}";
            await service.LeaveAsync(requestId: "leave");
            Assert.That(service.Store.Snapshot.OwnedCity, Is.Null);
            Assert.That(snapshot.OwnedCity, Is.Not.Null);
            Assert.That(changed, Is.EqualTo(2));
        }
    }
}
