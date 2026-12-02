using System;
using System.Threading.Tasks;
using NUnit.Framework;
using Sanguo.Domains.Inventory;
using Sanguo.Domains.Mail;
using Sanguo.Domains.Recruit;
using Sanguo.Network;

namespace Sanguo.Tests.Batch2
{
    public sealed class InventoryMailRecruitTests
    {
        private const long ParcelId = 701234567890123458;
        private const string BalanceData = "{\"item_id\":\"gold\",\"quantity\":9007199254740993}";
        private const string Parcel = "{\"parcel_id\":\"701234567890123458\",\"item_id\":\"copper\",\"quantity\":12,\"expires_at\":\"2026-12-03T10:00:00Z\"}";

        [Test]
        public async Task InventoryMergesOverflowPagesAndRefreshesAfterEachSuccessfulWrite()
        {
            var transport = new ScriptedTransport();
            var service = new InventoryService(transport.CreateClient());
            transport.Expect("inventory.list", "{}", "{\"balances\":[" + BalanceData + "],\"overflow_mail\":[" + Parcel + "],\"next_overflow\":\"701234567890123458\"}");
            transport.Expect("inventory.list", "{\"overflow_after_id\":\"701234567890123458\"}", "{\"balances\":[" + BalanceData + "],\"overflow_mail\":null}");

            var changes = 0;
            service.Store.Changed += _ => changes++;
            var first = await service.RefreshAsync();
            var second = await service.LoadMoreOverflowAsync();
            Assert.That(first.QuantityOf("gold"), Is.EqualTo(9007199254740993L));
            Assert.That(second.OverflowMail[0].ParcelId, Is.EqualTo(ParcelId));
            Assert.That(second.NextOverflow, Is.Zero);
            Assert.That(changes, Is.EqualTo(2));

            ExpectWrite("inventory.open", "{\"request_id\":\"bundle\",\"item_id\":\"copper_chest\",\"quantity\":1}");
            ExpectWrite("inventory.open", "{\"request_id\":\"select\",\"item_id\":\"choice_box\",\"quantity\":1,\"choice\":\"general_3401\"}");
            ExpectWrite("inventory.exchange", "{\"request_id\":\"exchange\",\"from\":\"dragon_jade\",\"to\":\"gold\",\"quantity\":5}");
            ExpectWrite("inventory.claim_overflow", "{\"request_id\":\"claim\",\"parcel_id\":\"701234567890123458\"}");

            await service.OpenAsync("copper_chest", 1, requestId: "bundle");
            await service.OpenAsync("choice_box", 1, "general_3401", "select");
            await service.ExchangeAsync("dragon_jade", "gold", 5, "exchange");
            await service.ClaimOverflowAsync(ParcelId, "claim");
            Assert.That(service.Store.Snapshot.OverflowMail, Is.Empty);
            Assert.That(service.Store.Snapshot.RequiresRefresh, Is.False);
            Assert.That(first.OverflowMail.Count, Is.EqualTo(1));
            transport.VerifyComplete();

            void ExpectWrite(string route, string body)
            {
                transport.Expect(route, body, null);
                transport.Expect("inventory.list", "{}", "{\"balances\":null,\"overflow_mail\":[]}");
            }
        }

        [Test]
        public async Task MailAppendsOlderPageAndReplacesOnlyClaimedLetter()
        {
            const long mailId = 701234567890123459;
            const string first = "{\"mail_id\":\"701234567890123459\",\"subject\":\"排名\",\"grants\":null,\"created_at\":\"2026-12-02T10:00:00Z\",\"ranked\":true";
            const string older = "{\"mail_id\":\"701234567890123450\",\"subject\":\"通知\",\"grants\":[],\"created_at\":\"2026-12-01T10:00:00Z\"}";
            var transport = new ScriptedTransport();
            var service = new MailService(transport.CreateClient());
            transport.Expect("mail.list", "{}", "{\"letters\":[" + first + "}],\"next\":\"701234567890123459\"}");
            transport.Expect("mail.list", "{\"before\":\"701234567890123459\"}", "{\"letters\":[" + older + "]}");
            transport.Expect("mail.claim", "{\"mail_id\":\"701234567890123459\"}", first + ",\"claimed_at\":\"2026-12-02T10:05:00Z\"}");

            var initial = await service.RefreshAsync();
            await service.LoadMoreAsync();
            var claimed = await service.ClaimAsync(mailId);

            Assert.That(initial.Letters[0].Grants, Is.Empty);
            Assert.That(initial.Letters[0].ClaimedAt, Is.Null);
            Assert.That(claimed.MailId, Is.EqualTo(mailId));
            Assert.That(claimed.ClaimedAt, Is.Not.Null);
            Assert.That(service.Store.Snapshot.Letters.Count, Is.EqualTo(2));
            Assert.That(service.Store.Snapshot.Letters[0], Is.SameAs(claimed));
            transport.VerifyComplete();
        }

        [Test]
        public async Task RecruitStoresPityByHallAndDeduplicatesReplayedDraw()
        {
            const string normal = "{\"request_id\":\"normal\",\"hall_id\":\"normal_recruit\",\"pity\":{\"blue\":8},\"results\":[{\"general_id\":3401,\"new\":false,\"quality\":\"blue\",\"shards\":90}]}";
            const string normalBody = "{\"request_id\":\"normal\",\"hall_id\":\"normal_recruit\",\"draw_count\":1,\"payment_method\":\"token\"}";
            var transport = new ScriptedTransport();
            var service = new RecruitService(transport.CreateClient());
            transport.Expect("recruit.draw", normalBody, normal);
            transport.Expect("recruit.draw", "{\"request_id\":\"advanced\",\"hall_id\":\"advanced_recruit\",\"draw_count\":10,\"payment_method\":\"gold\"}",
                "{\"request_id\":\"advanced\",\"hall_id\":\"advanced_recruit\",\"pity\":{\"purple\":2,\"red\":8},\"results\":null}");
            transport.Expect("recruit.draw", normalBody, normal);
            transport.Expect("recruit.synthesize", "{\"request_id\":\"synth\",\"general_id\":3401}",
                "{\"request_id\":\"synth\",\"general_id\":3401,\"star\":1,\"shards\":-100}");

            var events = 0;
            service.Store.Changed += _ => events++;
            var result = await service.DrawAsync(RecruitHall.Normal, 1, RecruitPayment.Token, requestId: "normal");
            await service.DrawAsync(RecruitHall.Advanced, 10, RecruitPayment.Gold, requestId: "advanced");
            await service.DrawAsync(RecruitHall.Normal, 1, RecruitPayment.Token, requestId: "normal");
            var synthesis = await service.SynthesizeAsync(3401, "synth");

            Assert.That(result.Results[0].IsDuplicate, Is.True);
            Assert.That(service.Store.Snapshot.Normal.Pity.Blue, Is.EqualTo(8));
            Assert.That(service.Store.Snapshot.Advanced.Pity.Red, Is.EqualTo(8));
            Assert.That(service.Store.Snapshot.Advanced.Results, Is.Empty);
            Assert.That(synthesis.Shards, Is.EqualTo(-100L));
            Assert.That(events, Is.EqualTo(3));
            Assert.Throws<ArgumentException>(() => service.DrawAsync(RecruitHall.Advanced, 1, RecruitPayment.Copper));
            transport.VerifyComplete();
        }

        [Test]
        public void RoleResetDiscardsDelayedResponses()
        {
            var pending = new TaskCompletionSource<GameHttpResponse>();
            var transport = new ScriptedTransport();
            var http = transport.CreateClient();
            var service = new InventoryService(http);
            transport.ExpectPending("inventory.list", "{}", pending.Task);

            var refresh = service.RefreshAsync();
            service.ResetRole();
            http.AccessToken = "gs1.next-role";
            pending.SetResult(new GameHttpResponse(200, "{\"code\":0,\"server_time\":" + ScriptedTransport.ServerTime +
                ",\"data\":{\"balances\":[" + BalanceData + "]}}"));

            Assert.CatchAsync<OperationCanceledException>(async () => await refresh);
            Assert.That(service.Store.Snapshot.Quantities, Is.Empty);
            transport.VerifyComplete();
        }
    }
}
