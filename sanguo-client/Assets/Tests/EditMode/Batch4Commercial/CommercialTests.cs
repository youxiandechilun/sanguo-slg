using System;
using System.Collections.Generic;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using NUnit.Framework;
using Sanguo.Core;
using Sanguo.Domains.LiveOps.Commercial;
using Sanguo.Network;

namespace Sanguo.Tests.Batch4Commercial
{
    public sealed class CommercialTests
    {
        private const long LargeNumber = 9007199254740993L;
        private ScriptedTransport transport;
        private GameHttpClient http;
        private CommercialService service;

        [SetUp]
        public void Setup()
        {
            transport = new ScriptedTransport();
            http = new GameHttpClient(GameEnvironment.Dev, new ServerClock(), transport, new RequestIdGenerator("commercial"));
            http.AccessToken = "selected-role";
            service = new CommercialService(http);
        }

        [Test]
        public async Task ProductsLoadTypedMilestonesAndNormalizeOptionalLists()
        {
            await AssertCommand("{\"action\":\"products\"}", @"[{""sku_id"":""growth_fund"",""name"":""成长基金"",
                ""price_fen"":9800,""purchase_period"":""lifetime"",""purchase_limit"":1,""server_day"":0,""days"":0,
                ""track"":"""",""prerequisite_sku"":"""",""excludes_same_day_skus"":null,""on_purchase"":null,
                ""active_effect"":{""city_resources_bp"":1500},
                ""milestones"":[{""account_level"":30,""Grants"":[{""item_id"":""dragon_jade"",""quantity"":9007199254740993}]}]}]",
                () => service.ProductsAsync());
            var product = service.Store.Snapshot.Products[0];
            Assert.That(product.SkuId, Is.EqualTo("growth_fund"));
            Assert.That(product.ActiveEffect.CityResourcesBasisPoints, Is.EqualTo(1500));
            Assert.That(product.ExcludedSameDaySkus, Is.Empty);
            Assert.That(product.OnPurchase, Is.Empty);
            Assert.That(product.Daily, Is.Empty);
            Assert.That(product.Milestones[0].AccountLevel, Is.EqualTo(30));
            Assert.That(product.Milestones[0].Grants[0].Quantity, Is.EqualTo(LargeNumber));
        }

        [Test]
        public async Task StatusReadsLongPassBucketsVipUnlocksAndMonthlyCardWindows()
        {
            await AssertCommand("{\"action\":\"status\"}", @"{""net_paid_fen"":9007199254740993,
                ""vip"":{""vip"":2,""rmb"":100,""afk_bonus"":0.15,""unlocks"":{""playback_speed"":3,""pvp_skip_sec"":0},
                    ""free_once"":null,""vip_offer"":{""Currency"":""gold"",""Price"":12,""Limit"":1,""Period"":""daily"",""Grants"":null}},
                ""pass"":{""experience"":9007199254740993,""sku:season_pass_upgrade"":1,""pass:plus:2"":1,""new_counter"":42},
                ""Silver"":[{""Start"":""2026-12-01T00:00:00+08:00"",""End"":""2027-01-01T00:00:00+08:00"",""BonusBP"":600}],
                ""Supreme"":null}", () => service.StatusAsync());
            var status = service.Store.Snapshot.Status;
            Assert.That(status.NetPaidFen, Is.EqualTo(LargeNumber));
            Assert.That(status.Vip.Offer.Grants, Is.Empty);
            Assert.That(status.Vip.Unlocks.PlaybackSpeed, Is.EqualTo(3));
            Assert.That(status.Vip.Unlocks.PvpSkipSeconds, Is.Zero);
            Assert.That(status.PassExperience, Is.EqualTo(LargeNumber));
            Assert.That(status.Pass["new_counter"], Is.EqualTo(42));
            Assert.That(status.HasPremiumPass && status.HasPlusPass, Is.True);
            Assert.That(status.HasClaimedPassReward(CommercialPassTrack.Plus, 2), Is.True);
            Assert.That(status.HasClaimedPassReward(CommercialPassTrack.Free, 2), Is.False);
            Assert.That(status.Supreme, Is.Empty);
            var window = status.Silver[0];
            Assert.That(status.GetActiveCard(CommercialCard.Silver, window.StartMilliseconds), Is.SameAs(window));
            Assert.That(status.GetActiveCard(CommercialCard.Silver, window.EndMilliseconds), Is.Null);
        }

        [Test]
        public async Task ShopAndRankingUseOptionalFiltersAndPurchaseStoresReceipt()
        {
            await AssertCommand("{\"action\":\"shop\"}", "[]", () => service.ShopAsync());
            await AssertCommand("{\"action\":\"shop\",\"key\":\"general\"}", @"[{""shop_id"":""general"",""min_vip"":0,
                ""offers"":[{""offer_id"":""token"",""limit"":9007199254740993,""remaining"":44,""available"":true,""price"":null}]}]",
                () => service.ShopAsync("general"));
            var browsed = service.Store.Snapshot;
            Assert.That(browsed.ShopFilter, Is.EqualTo("general"));
            Assert.That(browsed.Shops[0].Offers[0].Limit, Is.EqualTo(LargeNumber));
            Assert.That(browsed.Shops[0].Offers[0].Price, Is.Empty);

            await AssertCommand("{\"action\":\"shop_buy\",\"key\":\"token\",\"request_id\":\"v:1\",\"count\":9007199254740993}",
                "{\"remaining\":9,\"grants\":[{\"item_id\":\"normal_recruit_token\",\"quantity\":1}]}",
                () => service.ShopBuyAsync("token", LargeNumber, "v:1"));
            Assert.That(service.Store.Snapshot.LastPurchase.Result.Remaining, Is.EqualTo(9));
            Assert.That(service.Store.Snapshot.ShopsNeedRefresh, Is.True);
            Assert.That(browsed.LastPurchase, Is.Null);

            await AssertCommand("{\"action\":\"ranking\"}", "null", () => service.RankingAsync());
            Assert.That(service.Store.Snapshot.Rankings, Is.Empty);
            await AssertCommand("{\"action\":\"ranking\",\"key\":\"opening_day_7\"}", @"[{""board"":""opening_day_7"",
                ""period"":""w7"",""starts_at"":""2026-12-07T00:00:00+08:00"",""ends_at"":""2026-12-08T00:00:00+08:00"",
                ""settles_after"":""2026-12-08T00:15:00+08:00"",""metric"":""power"",""featured"":[3201],
                ""leaders"":[{""role"":{""server_id"":1,""origin_server_id"":2,""role_id"":9007199254740993},
                ""score"":9007199254740993,""reached_micros"":1796180000000000,""rank"":1}]}]", () => service.RankingAsync("opening_day_7"));
            var first = service.Store.Snapshot.Rankings[0].Leaders[0];
            Assert.That(first.Role.RoleId, Is.EqualTo(LargeNumber));
            Assert.That(first.Score, Is.EqualTo(LargeNumber));
            Assert.That(first.ReachedMicroseconds, Is.EqualTo(1796180000000000L));
        }

        [Test]
        public async Task ClaimBranchesSendExactlyTheirOwnFieldsAndAcceptNullGrantArrays()
        {
            await AssertCommand("{\"action\":\"claim\",\"request_id\":\"vip\",\"kind\":\"vip\",\"tier\":1}",
                "null", () => service.ClaimVipAsync(1, "vip"));
            await AssertCommand("{\"action\":\"claim\",\"request_id\":\"first\",\"kind\":\"first\",\"tier\":2}",
                "null", () => service.ClaimFirstRechargeAsync(2, "first"));
            await AssertCommand("{\"action\":\"claim\",\"request_id\":\"first_day\",\"kind\":\"first_day\",\"tier\":2,\"day\":3}",
                "null", () => service.ClaimFirstRechargeDayAsync(2, 3, "first_day"));
            await AssertCommand("{\"action\":\"claim\",\"request_id\":\"card\",\"kind\":\"card\",\"key\":\"silver_card\"}",
                "null", () => service.ClaimCardAsync(CommercialCard.Silver, "card"));
            await AssertCommand("{\"action\":\"claim\",\"request_id\":\"fund\",\"kind\":\"fund\",\"tier\":30}",
                "null", () => service.ClaimFundAsync(30, "fund"));
            await AssertCommand("{\"action\":\"claim\",\"request_id\":\"pass\",\"kind\":\"pass\",\"tier\":10,\"key\":\"premium\"}",
                "null", () => service.ClaimPassAsync(CommercialPassTrack.Premium, 10, "pass"));
            await AssertCommand("{\"action\":\"claim\",\"request_id\":\"days\",\"kind\":\"consecutive\",\"key\":\"mount_chitu\"}",
                "null", () => service.ClaimConsecutiveAsync(CommercialConsecutiveReward.Chitu, "days"));
            Assert.That(service.Store.Snapshot.StatusNeedsRefresh, Is.True);
            Assert.That(service.Store.Snapshot.LastClaim.Grants, Is.Empty);
            Assert.That(service.Store.Snapshot.LastClaim.Kind, Is.EqualTo(CommercialClaimKind.Consecutive));
        }

        [Test]
        public async Task RetryReusesExactCommandAndBusinessConflictKeepsConfirmedSnapshot()
        {
            var changes = 0;
            service.Store.Changed += _ => changes++;
            transport.Handler = _ => transport.Bodies.Count == 1
                ? throw new GameTransportException("temporarily unavailable")
                : Task.FromResult(Success("[]"));
            var id = service.NewRequestId();
            Task.Run(() => service.ClaimVipAsync(1, id)).GetAwaiter().GetResult();
            Assert.That(transport.Bodies.Count, Is.EqualTo(2));
            Assert.That(transport.Bodies[0], Is.EqualTo(transport.Bodies[1]));
            Assert.That(service.Store.Snapshot.LastClaim.RequestId, Is.EqualTo(id));
            Assert.That(changes, Is.EqualTo(1));

            var confirmed = service.Store.Snapshot;
            transport.Handler = _ => Task.FromResult(new GameHttpResponse(409,
                "{\"code\":40992,\"msg\":\"已领取\",\"server_time\":1}"));
            try
            {
                await service.ClaimVipAsync(1, service.NewRequestId());
                Assert.Fail("40992 应作为协议业务错误返回。");
            }
            catch (GameApiException error)
            {
                Assert.That(error.Code, Is.EqualTo(40992));
            }
            Assert.That(service.Store.Snapshot, Is.SameAs(confirmed));
            Assert.That(changes, Is.EqualTo(1));
        }

        [Test]
        public async Task ResetPreventsInFlightResponseFromPopulatingNewRole()
        {
            var pending = new TaskCompletionSource<GameHttpResponse>(TaskCreationOptions.RunContinuationsAsynchronously);
            transport.Handler = _ => pending.Task;
            var old = service.StatusAsync();
            service.Reset();
            http.AccessToken = "replacement-role";
            pending.SetResult(Success("{\"net_paid_fen\":500}"));
            try
            {
                await old;
                Assert.Fail("角色切换后原请求不能写入新快照。");
            }
            catch (OperationCanceledException)
            {
                Assert.That(service.Store.Snapshot.Status, Is.Null);
            }
            transport.Handler = _ => Task.FromResult(Success("{\"net_paid_fen\":800,\"pass\":null}"));
            Assert.That((await service.StatusAsync()).NetPaidFen, Is.EqualTo(800));
            Assert.That(service.Store.Snapshot.Status.Pass, Is.Empty);
        }

        private async Task AssertCommand<T>(string request, string data, Func<Task<T>> execute)
        {
            transport.Handler = _ => Task.FromResult(Success(data));
            await execute();
            Assert.That(transport.LastRequest.Uri.AbsolutePath, Is.EqualTo("/api/game/v1/liveops.commercial"));
            Assert.That(transport.LastRequest.AccessToken, Is.EqualTo("selected-role"));
            var actual = transport.Bodies[transport.Bodies.Count - 1];
            Assert.That(JToken.DeepEquals(JToken.Parse(actual), JToken.Parse(request)), Is.True, actual);
        }

        private static GameHttpResponse Success(string literal) =>
            new GameHttpResponse(200, "{\"code\":0,\"msg\":\"ok\",\"server_time\":1,\"data\":" + literal + "}");

        private sealed class ScriptedTransport : IGameHttpTransport
        {
            public Func<GameHttpRequest, Task<GameHttpResponse>> Handler { get; set; }
            public List<string> Bodies { get; } = new List<string>();
            public GameHttpRequest LastRequest { get; private set; }

            public Task<GameHttpResponse> SendAsync(GameHttpRequest request, CancellationToken cancellationToken)
            {
                LastRequest = request;
                Bodies.Add(Encoding.UTF8.GetString(request.Body.ToArray()));
                return Handler(request);
            }
        }
    }
}
