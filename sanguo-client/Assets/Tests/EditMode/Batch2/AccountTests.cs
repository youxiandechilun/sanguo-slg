using System;
using System.Threading.Tasks;
using NUnit.Framework;
using Sanguo.Core;
using Sanguo.Domains.Account;

namespace Sanguo.Tests.Batch2
{
    public sealed class AccountTests
    {
        private const long RoleId = 701234567890123456;
        private const string RoleJson =
            "{\"server_id\":1001,\"origin_server_id\":1000,\"role_id\":701234567890123456,\"nickname\":\"清风\",\"level\":17}";
        private const string MutationJson = "{\"level\":17,\"account_exp\":10,\"main_clears\":9,\"stamina\":180,\"stamina_buys\":1}";
        private static readonly TimeSpan RecoveryInterval = TimeSpan.FromMinutes(6);

        [Test]
        public async Task LoginCreateSelectAndRefreshUseExactFieldsAndInstallRoleToken()
        {
            var transport = new ScriptedTransport();
            var http = transport.CreateClient(token: null);
            var service = new AccountService(http, new ServerClock(), RecoveryInterval);
            transport.Expect("account.login", "{\"credential\":\"ch1.mock\"}",
                "{\"servers\":[{\"server_id\":1000,\"name\":\"原区\",\"status\":3,\"target_server_id\":1001,\"opened_at\":\"2026-12-02T00:00:00Z\"}],\"roles\":null}", null);
            transport.Expect("account.role.create", "{\"credential\":\"ch1.mock\",\"origin_server_id\":1000,\"nickname\":\"清风\",\"request_id\":\"create-01\"}",
                RoleJson, null);
            transport.Expect("account.role.select", "{\"credential\":\"ch1.mock\",\"origin_server_id\":1000}",
                "{\"role\":" + RoleJson + ",\"token\":\"gs1.mock\",\"expires_at\":\"2026-12-03T10:00:00Z\"}", null);
            transport.Expect("account.status", "{}", StatusWith(
                ",\"home\":[{\"id\":\"recruit\",\"unlocked\":true,\"destinations\":[{\"id\":\"normal_recruit\",\"unlocked\":true}]}]"));

            AccountSession observed = null;
            service.RoleChanged += session => observed = session;
            var login = await service.LoginAsync("ch1.mock");
            Assert.That(login.Roles.Count, Is.Zero);
            Assert.That(login.Servers[0].TargetServerId, Is.EqualTo(1001));
            await service.CreateRoleAsync("ch1.mock", 1000, "清风", "create-01");
            var selected = await service.SelectRoleAsync("ch1.mock", 1000);
            var status = await service.RefreshAsync();

            Assert.That(observed, Is.SameAs(selected));
            Assert.That(selected.Role.RoleId, Is.EqualTo(RoleId));
            Assert.That(http.AccessToken, Is.EqualTo("gs1.mock"));
            Assert.That(status.IsBuildingUnlocked("recruit"), Is.True);
            Assert.That(status.IsDestinationUnlocked("recruit", "normal_recruit"), Is.True);
            Assert.That(service.Store.Snapshot.Roles[0].RoleId, Is.EqualTo(RoleId));

            service.ResetRole();
            Assert.That(observed, Is.Null);
            Assert.That(http.AccessToken, Is.Null);
            Assert.That(service.Store.Snapshot.Status, Is.Null);
            Assert.That(service.Store.Snapshot.Roles.Count, Is.EqualTo(1));
            transport.VerifyComplete();
        }

        [Test]
        public async Task StaminaPredictionClampsAtCapAndMutationRequestsRefreshAuthoritativeStatus()
        {
            var transport = new ScriptedTransport();
            long elapsed = 0;
            var clock = new ServerClock(() => ScriptedTransport.ServerTime, () => elapsed);
            var service = new AccountService(transport.CreateClient(clock), clock, RecoveryInterval);
            var at = DateTimeOffset.FromUnixTimeMilliseconds(ScriptedTransport.ServerTime + 1000).ToString("O");
            transport.Expect("account.status", "{}", StatusWith(",\"stamina\":118,\"stamina_cap\":120,\"next_stamina_at\":\"" + at + "\""));
            await service.RefreshAsync();

            Assert.That(service.ReadStamina().Points, Is.EqualTo(118));
            Assert.That(service.ReadStamina().RemainingMilliseconds, Is.EqualTo(1000));
            elapsed = 1000;
            Assert.That(service.ReadStamina().Points, Is.EqualTo(119));
            Assert.That(service.ReadStamina().RemainingMilliseconds, Is.EqualTo(360000));
            elapsed += 360000;
            Assert.That(service.ReadStamina().Points, Is.EqualTo(120));
            Assert.That(service.ReadStamina().RemainingMilliseconds, Is.Zero);

            ExpectMutation("account.stamina.meal", "{\"request_id\":\"meal\",\"meal\":2}");
            ExpectMutation("account.stamina.buy", "{\"request_id\":\"buy\"}");
            ExpectMutation("account.tutorial.skip", "{\"request_id\":\"tutorial\"}");
            ExpectMutation("account.opening_offer.ack", "{\"request_id\":\"offer\"}");

            await service.ClaimMealAsync(2, "meal");
            await service.BuyStaminaAsync("buy");
            await service.SkipTutorialAsync("tutorial");
            await service.AcknowledgeOpeningOfferAsync("offer");

            Assert.That(service.Store.Snapshot.LastMutation.StaminaBuys, Is.EqualTo(1));
            Assert.That(service.ReadStamina().Points, Is.EqualTo(180));
            Assert.That(service.Store.Snapshot.RequiresRefresh, Is.False);
            transport.VerifyComplete();

            void ExpectMutation(string route, string body)
            {
                transport.Expect(route, body, MutationJson);
                transport.Expect("account.status", "{}", StatusWith(",\"stamina\":180,\"stamina_cap\":120,\"meals\":null"));
            }
        }

        private static string StatusWith(string fields) => RoleJson.Substring(0, RoleJson.Length - 1) + fields + "}";
    }
}
