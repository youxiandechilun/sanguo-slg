using System;
using System.Collections.Generic;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using NUnit.Framework;
using Sanguo.Config;
using Sanguo.Core;
using Sanguo.Domains.Activity;
using Sanguo.Network;

namespace Sanguo.Tests.Batch4.Activity
{
    public sealed class ActivityTests
    {
        private const string Window = "{\"key\":\"daily:20261202\",\"start_at\":\"2026-12-02T00:00:00+08:00\",\"end_at\":\"2026-12-03T00:00:00+08:00\"}";
        private const string OnlineId = "daily_online_welfare";
        private const long UnixTime = 1796180000000L;
        private static Task<ConfigRepository> _config;

        [Test]
        public async Task ListDecodesAllTemplateModelsAndNestedConditionOperators()
        {
            var transport = new ActivityTransport();
            var service = await NewServiceAsync(transport);
            const string sum = "{\"operator\":\"sum\",\"metric\":\"battle_win\",\"value\":9007199254740993,\"target\":9007199254740994,\"met\":false}";
            const string count = "{\"operator\":\"count\",\"metric\":\"battle_damage\",\"subject\":\"demon_boss\",\"value\":2,\"target\":2,\"met\":true}";
            const string max = "{\"operator\":\"max\",\"metric\":\"battle_damage\",\"value\":99,\"target\":90,\"met\":true}";
            const string days = "{\"operator\":\"distinct_days\",\"metric\":\"sign_in\",\"value\":1,\"target\":3,\"met\":false}";
            const string state = "{\"operator\":\"state\",\"metric\":\"account_level\",\"value\":15,\"target\":10,\"met\":true}";
            const string condition = "{\"value\":0,\"met\":false,\"all\":[" + sum + ",{\"value\":0,\"met\":true,\"any\":[" + count + "," + max + "," + days + "," + state + "]}]}";
            var list = "{\"activities\":[" +
                "{\"id\":\"ladder\",\"name\":\"悬赏\",\"template\":\"task_ladder\",\"window\":" + Window +
                ",\"claimable_count\":0,\"data\":{\"sign_in\":true,\"signed_today\":false,\"tasks\":[{\"id\":\"task\",\"condition\":" + condition +
                ",\"rewards\":null,\"claimed\":false}]}}," + OnlineEntry(300, 1) + "," +
                "{\"id\":\"wheel\",\"template\":\"wheel\",\"window\":" + Window + ",\"activity_gate\":" + state +
                ",\"claimable_count\":0,\"data\":{\"draws\":4,\"free_remaining\":1,\"pity_in\":6,\"cost\":{\"item_id\":\"copper\",\"quantity\":2500},\"pool\":null,\"pity_pool\":null,\"milestones\":[]}}," +
                "{\"id\":\"shop\",\"template\":\"exchange_shop\",\"window\":" + Window +
                ",\"claimable_count\":0,\"data\":{\"offers\":[{\"id\":\"merit_training\",\"available\":true,\"limit\":3,\"remaining\":1,\"costs\":null,\"rewards\":null}]}}],\"claimable_count\":1}";
            transport.Expect("{\"action\":\"list\"}", list);

            var snapshot = await service.RefreshAsync();
            var ladder = (TaskLadderDetails)snapshot.Find("ladder").Details;
            var tree = ladder.Tasks[0].Condition;
            var any = tree.All[1];

            Assert.That(snapshot.ClaimableCount, Is.EqualTo(1));
            Assert.That(ladder.SignIn, Is.True);
            Assert.That(ladder.Tasks[0].Rewards, Is.Empty);
            Assert.That(tree.Operator, Is.EqualTo(ActivityConditionOperator.All));
            Assert.That(any.Operator, Is.EqualTo(ActivityConditionOperator.Any));
            Assert.That(tree.All[0].Operator, Is.EqualTo(ActivityConditionOperator.Sum));
            Assert.That(tree.All[0].Value, Is.EqualTo(9007199254740993L));
            Assert.That(any.Any[0].Operator, Is.EqualTo(ActivityConditionOperator.Count));
            Assert.That(any.Any[1].Operator, Is.EqualTo(ActivityConditionOperator.Max));
            Assert.That(any.Any[2].Operator, Is.EqualTo(ActivityConditionOperator.DistinctDays));
            Assert.That(any.Any[3].Operator, Is.EqualTo(ActivityConditionOperator.State));
            Assert.That(((OnlineRewardDetails)snapshot.Find(OnlineId).Details).Tiers[0].Claimable, Is.True);
            Assert.That(((WheelDetails)snapshot.Find("wheel").Details).PityPool, Is.Empty);
            Assert.That(((ExchangeShopDetails)snapshot.Find("shop").Details).Offers[0].Available, Is.True);
            Assert.That(snapshot.Find("ladder").Window.Contains(UnixTime), Is.True);
            transport.VerifyComplete();
        }

        [Test]
        public async Task WritesSendOnlyActionFieldsAndReceiptUsesOriginalActionType()
        {
            var transport = new ActivityTransport();
            var service = await NewServiceAsync(transport);
            transport.Expect("{\"action\":\"claim\",\"activity_id\":\"ladder\",\"request_id\":\"claim\",\"key\":\"task\"}",
                Receipt("claim", "ladder", "claim", "{\"id\":\"task\",\"rewards\":[{\"item_id\":\"copper\",\"quantity\":9007199254740993}]}"));
            transport.Expect("{\"action\":\"check_in\",\"activity_id\":\"ladder\",\"request_id\":\"sign\"}",
                Receipt("check_in", "ladder", "sign", "{\"signed_today\":true}"));
            transport.Expect("{\"action\":\"heartbeat\",\"activity_id\":\"daily_online_welfare\",\"request_id\":\"online\"}",
                Receipt("heartbeat", OnlineId, "online", "{\"seconds\":0,\"credited_seconds\":0}"));
            transport.Expect("{\"action\":\"draw\",\"activity_id\":\"wheel\",\"request_id\":\"draw\"}",
                Receipt("draw", "wheel", "draw", "{\"draws\":1,\"free_remaining\":0,\"outcomes\":[{\"draw\":1,\"pity\":false,\"rewards\":null}]}"));
            const string exchange = "{\"id\":\"offer\",\"quantity\":2,\"remaining\":1,\"costs\":null,\"rewards\":null}";
            transport.Expect("{\"action\":\"exchange\",\"activity_id\":\"shop\",\"request_id\":\"exchange\",\"key\":\"offer\",\"quantity\":2}",
                Receipt("exchange", "shop", "exchange", exchange));
            transport.Expect("{\"action\":\"receipt\",\"request_id\":\"exchange\"}",
                Receipt("exchange", "shop", "exchange", exchange));

            var claim = await service.ClaimAsync("ladder", "task", "claim");
            var sign = await service.CheckInAsync("ladder", "sign");
            var heartbeat = await service.HeartbeatAsync(OnlineId, "online");
            var draw = await service.DrawAsync("wheel", requestId: "draw");
            var purchase = await service.ExchangeAsync("shop", "offer", 2, "exchange");
            var replay = await service.GetReceiptAsync("exchange");

            Assert.That(claim.Data.Rewards[0].Quantity, Is.EqualTo(9007199254740993L));
            Assert.That(sign.Data.SignedToday, Is.True);
            Assert.That(heartbeat.Data.CreditedSeconds, Is.Zero);
            Assert.That(draw.Data.Outcomes[0].Rewards, Is.Empty);
            Assert.That(purchase.Data.Remaining, Is.EqualTo(1L));
            Assert.That(replay.Action, Is.EqualTo(ActivityAction.Exchange));
            Assert.That(((ActivityExchange)replay.Result).Quantity, Is.EqualTo(2L));
            Assert.That(service.Store.Snapshot.LastReceipt, Is.SameAs(purchase));
            Assert.That(service.Store.Snapshot.RequiresRefresh, Is.True);
            transport.VerifyComplete();
        }

        [Test]
        public async Task ForegroundHeartbeatHonorsIntervalPauseAndResumeAndUpdatesClaimability()
        {
            long elapsed = 0;
            var transport = new ActivityTransport(() => UnixTime + elapsed);
            var service = await NewServiceAsync(transport, new ServerClock(() => UnixTime, () => elapsed));
            transport.Expect("{\"action\":\"list\"}", "{\"activities\":[" + OnlineEntry(270, 0) + "],\"claimable_count\":0}");
            transport.ExpectAutomaticHeartbeat(270, 0);
            transport.ExpectAutomaticHeartbeat(300, 30);

            var countChanges = 0;
            service.Store.ClaimableCountChanged += _ => countChanges++;
            await service.RefreshAsync();
            service.Tick();
            Assert.That(transport.Calls, Is.EqualTo(2));
            elapsed = 29999;
            service.Tick();
            Assert.That(transport.Calls, Is.EqualTo(2));
            elapsed++;
            service.Tick();
            Assert.That(transport.Calls, Is.EqualTo(3));
            Assert.That(service.Store.Snapshot.ClaimableCount, Is.EqualTo(1));
            Assert.That(countChanges, Is.EqualTo(1));

            service.SetForeground(false);
            elapsed += 60000;
            service.Tick();
            Assert.That(transport.Calls, Is.EqualTo(3));

            transport.Expect("{\"action\":\"list\"}", "{\"activities\":[" + OnlineEntry(300, 1) + "],\"claimable_count\":1}");
            transport.ExpectAutomaticHeartbeat(360, 60);
            service.SetForeground(true);
            service.Tick();
            service.Tick();

            Assert.That(transport.Calls, Is.EqualTo(5));
            Assert.That(((OnlineRewardDetails)service.Store.Snapshot.Find(OnlineId).Details).Seconds, Is.EqualTo(360L));
            Assert.That(countChanges, Is.EqualTo(1));
            transport.VerifyComplete();
        }

        [Test]
        public async Task ServerHeartbeatCapOverridesBundledScheduleAfterProgressChanges()
        {
            long elapsed = 0;
            var transport = new ActivityTransport(() => UnixTime + elapsed);
            var service = await NewServiceAsync(transport, new ServerClock(() => UnixTime, () => elapsed));
            transport.Expect("{\"action\":\"list\"}", "{\"activities\":[" + OnlineEntry(270, 0, 6) + "],\"claimable_count\":0}");
            transport.ExpectAutomaticHeartbeat(270, 0);
            transport.ExpectAutomaticHeartbeat(276, 6);
            transport.Expect("{\"action\":\"list\"}", "{\"activities\":[" + OnlineEntry(276, 0, 6) + "],\"claimable_count\":0}");
            transport.ExpectAutomaticHeartbeat(282, 6);

            await service.RefreshAsync();
            service.Tick();
            elapsed = 5999;
            service.Tick();
            Assert.That(transport.Calls, Is.EqualTo(2));
            elapsed++;
            service.Tick();
            var online = (OnlineRewardDetails)service.Store.Snapshot.Find(OnlineId).Details;
            Assert.That(online.Seconds, Is.EqualTo(276L));
            Assert.That(online.MaxStepSeconds, Is.EqualTo(6L));
            service.Tick();
            elapsed = 11999;
            service.Tick();
            Assert.That(transport.Calls, Is.EqualTo(4));
            elapsed++;
            service.Tick();
            Assert.That(((OnlineRewardDetails)service.Store.Snapshot.Find(OnlineId).Details).Seconds, Is.EqualTo(282L));
            transport.VerifyComplete();
        }

        [Test]
        public async Task BackgroundCancelsInFlightAutomaticHeartbeat()
        {
            var transport = new ActivityTransport();
            var service = await NewServiceAsync(transport);
            transport.Expect("{\"action\":\"list\"}", "{\"activities\":[" + OnlineEntry(0, 0) + "],\"claimable_count\":0}");
            transport.ExpectPendingHeartbeat();

            await service.RefreshAsync();
            service.Tick();
            Assert.That(transport.PendingCancellation.CanBeCanceled, Is.True);
            service.SetForeground(false);
            Assert.That(transport.PendingCancellation.IsCancellationRequested, Is.True);
            Assert.That(service.Store.Snapshot.LastReceipt, Is.Null);
            transport.VerifyComplete();
        }

        private static Task<ConfigRepository> LoadConfigAsync()
        {
            if (_config == null)
            {
                var source = StreamingConfigSource.CreateForCurrentPlayer();
                _config = Task.Run(() => ConfigRepository.LoadAsync(source));
            }
            return _config;
        }

        private static Task<ActivityService> NewServiceAsync(ActivityTransport transport, ServerClock clock = null)
        {
            clock ??= new ServerClock(() => UnixTime, () => 0);
            var http = new GameHttpClient(GameEnvironment.Dev, clock, transport, maxAttempts: 1) { AccessToken = "gs1.mock" };
            return Task.FromResult(new ActivityService(http, clock, LoadConfigAsync().GetAwaiter().GetResult()));
        }

        private static string OnlineEntry(long seconds, int claimable, int? maxStep = null)
        {
            var ready = claimable > 0 ? "true" : "false";
            var cap = maxStep.HasValue ? ",\"max_step_seconds\":" + maxStep.Value : string.Empty;
            return "{\"id\":\"daily_online_welfare\",\"template\":\"online_reward\",\"window\":" + Window +
                ",\"claimable_count\":" + claimable + ",\"data\":{\"seconds\":" + seconds + cap +
                ",\"tiers\":[{\"id\":\"online_5m\",\"seconds\":300,\"rewards\":null,\"claimed\":false,\"claimable\":" + ready + "}]}}";
        }

        private static string Receipt(string action, string activityId, string requestId, string data) =>
            "{\"action\":\"" + action + "\",\"activity_id\":\"" + activityId + "\",\"request_id\":\"" + requestId +
            "\",\"cycle_key\":\"daily:20261202\",\"data\":" + data + "}";

        private sealed class ActivityTransport : IGameHttpTransport
        {
            private readonly Func<long> _now;
            private readonly Queue<Func<JObject, CancellationToken, Task<GameHttpResponse>>> _steps =
                new Queue<Func<JObject, CancellationToken, Task<GameHttpResponse>>>();

            public ActivityTransport(Func<long> now = null) => _now = now ?? (() => UnixTime);
            public int Calls { get; private set; }
            public CancellationToken PendingCancellation { get; private set; }

            public void Expect(string body, string responseData) => _steps.Enqueue((actual, _) =>
            {
                Match(body, actual);
                return Task.FromResult(Response(responseData));
            });

            public void ExpectAutomaticHeartbeat(long seconds, long credit) => _steps.Enqueue((actual, _) =>
            {
                var id = MatchHeartbeat(actual);
                return Task.FromResult(Response(Receipt("heartbeat", OnlineId, id,
                    "{\"seconds\":" + seconds + ",\"credited_seconds\":" + credit + "}")));
            });

            public void ExpectPendingHeartbeat() => _steps.Enqueue((actual, cancellationToken) =>
            {
                MatchHeartbeat(actual);
                PendingCancellation = cancellationToken;
                var pending = new TaskCompletionSource<GameHttpResponse>();
                cancellationToken.Register(() => pending.TrySetCanceled());
                return pending.Task;
            });

            public Task<GameHttpResponse> SendAsync(GameHttpRequest request, CancellationToken cancellationToken)
            {
                Calls++;
                Assert.That(request.Uri.AbsolutePath, Is.EqualTo("/api/game/v1/activity.command"));
                Assert.That(request.AccessToken, Is.EqualTo("gs1.mock"));
                Assert.That(_steps.Count, Is.Positive, "收到未预期的活动请求。");
                return _steps.Dequeue()(JObject.Parse(Encoding.UTF8.GetString(request.Body.ToArray())), cancellationToken);
            }

            public void VerifyComplete() => Assert.That(_steps.Count, Is.Zero);

            private static string MatchHeartbeat(JObject actual)
            {
                var id = (string)actual["request_id"];
                Assert.That(id, Is.Not.Empty);
                Match("{\"action\":\"heartbeat\",\"activity_id\":\"daily_online_welfare\",\"request_id\":\"" + id + "\"}", actual);
                return id;
            }

            private static void Match(string expected, JObject actual) =>
                Assert.That(JToken.DeepEquals(JObject.Parse(expected), actual), Is.True, actual.ToString());

            private GameHttpResponse Response(string data) =>
                new GameHttpResponse(200, "{\"code\":0,\"server_time\":" + _now() + ",\"data\":" + data + "}");
        }
    }
}
