using System;
using System.Collections.Generic;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using NUnit.Framework;
using Sanguo.BattlePlayer;
using Sanguo.Core;
using Sanguo.Domains.Preview;
using Sanguo.Network;

namespace Sanguo.Tests.Batch4Preview
{
    public sealed class PreviewProtocolTests
    {
        [Test]
        public async Task StaticRoutesReturnReadOnlyRosterAndCityTiers()
        {
            var transport = new PreviewTransport();
            var service = NewService(transport);
            transport.Queue(@"{""1101"":{""id"":1101,""name"":""偏将·李典"",""faction"":""wei"",""quality"":""white"",
                ""base_hp"":735.5,""quality_label"":""偏将"",""can_upgrade_quality"":false,""weapon_name"":""""}}");
            transport.Queue(@"{""server_id"":9223372036854775807,""max_city_per_uid"":1,""shield_minutes"":30,""fatigue_hours"":4,
                ""tiers"":[{""tier"":""mythic"",""count"":3,""id_start"":1,""id_end"":3,""npc_power_ratio"":7.5,
                ""resource_per_hour"":4000000000,""fatigue_enabled"":true,""fatigue_def_drop_cap"":0.48}]}");
            transport.Queue(@"{""tiers"":null}");

            IReadOnlyDictionary<int, PreviewGeneral> roster = await service.GetGeneralsAsync();
            Assert.That(roster[1101].Name, Is.EqualTo("偏将·李典"));
            Assert.That(roster[1101].BaseHp, Is.EqualTo(735.5));
            Assert.That(roster[1101].CanUpgradeQuality, Is.False);
            Assert.Throws<NotSupportedException>(() => ((IDictionary<int, PreviewGeneral>)roster).Clear());

            ShejiCitiesConfig cities = await service.GetShejiCitiesAsync();
            Assert.That(cities.ServerId, Is.EqualTo(long.MaxValue));
            Assert.That(cities.ShieldMinutes, Is.EqualTo(30));
            Assert.That(cities.Tiers[0].ResourcesPerHour, Is.EqualTo(4000000000L));
            Assert.That(cities.Tiers[0].FatigueDefenseDropCap, Is.EqualTo(.48));
            Assert.That((await service.GetShejiCitiesAsync()).Tiers, Is.Empty);
            transport.Check(0, "config.generals", "{}", null);
            transport.Check(1, "sheji.cities", "{}", null);
            transport.Check(2, "sheji.cities", "{}", null);
        }

        [Test]
        public async Task PreviewAndSavedRequestsUseSeparateFieldsAndAuthentication()
        {
            var transport = new PreviewTransport();
            var service = NewService(transport);
            transport.Queue(@"{""seed"":9223372036854775807,""tick_rate_hz"":10,""total_ticks"":1,
                ""scene_type"":""sandtable"",""source"":""preview"",""config_version"":""fixture"",
                ""events"":null,""final_units"":[{""unit_id"":""a"",""side"":0,""hp"":0,""rage"":0}]}");
            transport.Queue(@"{""seed"":-71,""tick_rate_hz"":10,""total_ticks"":0,""source"":""saved""}");

            var attackers = new[]
            {
                new BattlePreviewUnit("a", 3201, 0, 2, level: 30, stratagemId: 201, stratagemLevel: 10,
                    passiveLevel: 2, ultimateLevel: 3, weaponRank: 4, commander: true, carry: new BattlePreviewCarry(0, 0))
            };
            var defenders = new[] { new BattlePreviewUnit("d", 3101, 1, 3) };
            var request = new BattlePreviewRequest(attackers, defenders, long.MaxValue, "sandtable", "forest",
                "southeast_wind", 0, 1);
            attackers[0] = new BattlePreviewUnit("changed", 9999, 2, 3);
            BattleReplay preview = await service.SimulateAsync(request);
            BattleReplay saved = await service.SimulateSavedAsync(9223372036854775806L, -71, "arena");

            Assert.That(preview.ConfigVersion, Is.EqualTo("fixture"));
            Assert.That(preview.FinalUnits[0].Hp, Is.Zero);
            Assert.That(preview.Events, Is.Empty);
            Assert.That(saved.Source, Is.EqualTo("saved"));
            var controller = new BattleReplayController();
            controller.Load(preview, request.InitialUnits);
            Assert.That(controller.GetUnitFrame(0).Position.X, Is.LessThan(.5));
            Assert.That(controller.GetUnitFrame(1).Position.X, Is.GreaterThan(.5));

            transport.Check(0, "battle.simulate",
                @"{""source"":""preview"",""seed"":9223372036854775807,""scene_type"":""sandtable"",""terrain"":""forest"",
                   ""weather"":""southeast_wind"",""ambush_side"":0,""supply_cut_side"":1,
                   ""attackers"":[{""unit_id"":""a"",""general_id"":3201,""row"":0,""col"":2,""level"":30,
                     ""stratagem_id"":201,""stratagem_level"":10,""passive_level"":2,""ult_level"":3,
                     ""weapon_rank"":4,""is_commander"":true,""carry"":{""hp"":0,""rage"":0.0}}],
                   ""defenders"":[{""unit_id"":""d"",""general_id"":3101,""row"":1,""col"":3}]}",
                null);
            transport.Check(1, "battle.simulate",
                @"{""source"":""saved"",""seed"":-71,""scene_type"":""arena"",""defender_player_id"":9223372036854775806}",
                "test-role-token");
        }

        [Test]
        public void PreviewValidatesUnitIdentitySlotsAndCarryScene()
        {
            var attackers = new[] { new BattlePreviewUnit("a", 3201, 0, 2) };
            var repeatedId = new[] { new BattlePreviewUnit("a", 3101, 2, 3) };
            var defenders = new[] { new BattlePreviewUnit("d", 3101, 2, 3) };
            var occupiedSlot = new[] { attackers[0], new BattlePreviewUnit("a2", 3202, 0, 2) };
            var carry = new[] { new BattlePreviewUnit("c", 3101, 0, 2, carry: new BattlePreviewCarry(0, 0)) };
            Assert.Throws<ArgumentException>(() => new BattlePreviewRequest(attackers, repeatedId));
            Assert.Throws<ArgumentException>(() => new BattlePreviewRequest(occupiedSlot, defenders));
            Assert.Throws<ArgumentException>(() => new BattlePreviewRequest(carry, defenders));
            Assert.Throws<ArgumentOutOfRangeException>(() => new BattlePreviewRequest(attackers, defenders, ambushSide: 2));
        }

        private static GamePreviewService NewService(PreviewTransport transport) =>
            new GamePreviewService(new GameHttpClient(GameEnvironment.Dev, new ServerClock(), transport)
            {
                AccessToken = "test-role-token"
            });

        private sealed class PreviewTransport : IGameHttpTransport
        {
            private readonly Queue<string> _responses = new Queue<string>();
            private readonly List<GameHttpRequest> _requests = new List<GameHttpRequest>();

            public void Queue(string data) => _responses.Enqueue(data);

            public Task<GameHttpResponse> SendAsync(GameHttpRequest request, CancellationToken cancellationToken)
            {
                _requests.Add(request);
                string envelope = "{\"code\":0,\"msg\":\"ok\",\"server_time\":1796180000000,\"data\":" +
                    _responses.Dequeue() + "}";
                return Task.FromResult(new GameHttpResponse(200, envelope));
            }

            public void Check(int index, string route, string body, string token)
            {
                GameHttpRequest request = _requests[index];
                Assert.That(request.Uri.AbsolutePath, Is.EqualTo("/api/game/v1/" + route));
                Assert.That(request.AccessToken, Is.EqualTo(token));
                JToken expected = JToken.Parse(body);
                JToken actual = JToken.Parse(Encoding.UTF8.GetString(request.Body.ToArray()));
                Assert.That(JToken.DeepEquals(expected, actual), Is.True, actual.ToString());
            }
        }
    }
}
