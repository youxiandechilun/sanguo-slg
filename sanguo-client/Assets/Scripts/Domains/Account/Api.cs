using System;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.Account
{
    internal sealed class AccountApi
    {
        private readonly GameHttpClient _http;

        public AccountApi(GameHttpClient http) => _http = http;

        public Task<AccountLogin> LoginAsync(string credential, CancellationToken ct) =>
            _http.PostAsync<AccountLogin>("account.login", new { credential }, ct);

        public Task<RoleCard> CreateRoleAsync(string credential, long originServerId, string nickname,
            string requestId, CancellationToken ct) =>
            _http.PostAsync<RoleCard>("account.role.create",
                new { credential, origin_server_id = originServerId, nickname, request_id = requestId }, ct);

        public Task<SelectionResponse> SelectRoleAsync(string credential, long originServerId, CancellationToken ct) =>
            _http.PostAsync<SelectionResponse>("account.role.select", new { credential, origin_server_id = originServerId }, ct);

        public Task<AccountStatus> StatusAsync(RoleOperationGate.Scope scope) =>
            scope.PostAsync<AccountStatus>("account.status", new { });

        public Task<AccountMutation> ClaimMealAsync(RoleOperationGate.Scope scope, string requestId, int meal) =>
            scope.PostAsync<AccountMutation>("account.stamina.meal", new { request_id = requestId, meal });

        public Task<AccountMutation> BuyStaminaAsync(RoleOperationGate.Scope scope, string requestId) =>
            scope.PostAsync<AccountMutation>("account.stamina.buy", new { request_id = requestId });

        public Task<AccountMutation> SkipTutorialAsync(RoleOperationGate.Scope scope, string requestId) =>
            scope.PostAsync<AccountMutation>("account.tutorial.skip", new { request_id = requestId });

        public Task<AccountMutation> AcknowledgeOfferAsync(RoleOperationGate.Scope scope, string requestId) =>
            scope.PostAsync<AccountMutation>("account.opening_offer.ack", new { request_id = requestId });

        [JsonObject(MemberSerialization.OptIn)]
        internal sealed class SelectionResponse
        {
            [JsonProperty("role")]
            public RoleCard Role { get; private set; }

            [JsonProperty("token")]
            public string Token { get; private set; }

            [JsonProperty("expires_at")]
            public DateTimeOffset ExpiresAt { get; private set; }
        }
    }
}
