using System;
using System.Collections.Generic;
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

        public async Task<IReadOnlyList<ServerEntry>> ListServersAsync(CancellationToken ct)
        {
            var response = await _http.PostAsync<AccountLogin>("account.servers", null, ct);
            return response.Servers;
        }

        public Task<PasswordAccountLogin> PasswordAsync(string account, string password, bool register,
            CancellationToken ct) => _http.PostAsync<PasswordAccountLogin>(
                register ? "account.register" : "account.password_login", new PasswordRequest(account, password), ct);

        private readonly struct PasswordRequest
        {
            public PasswordRequest(string account, string password)
            {
                Account = account;
                Password = password;
            }

            [JsonProperty("account")] public string Account { get; }
            [JsonProperty("password")] public string Password { get; }
        }

        public Task<RoleCard> CreateRoleAsync(string credential, long originServerId, string nickname,
            string requestId, CancellationToken ct) =>
            _http.PostAsync<RoleCard>("account.role.create",
                new { credential, origin_server_id = originServerId, nickname, request_id = requestId }, ct);

        public Task<SelectionResponse> SelectRoleAsync(string credential, long originServerId, CancellationToken ct) =>
            _http.PostAsync<SelectionResponse>("account.role.select", new { credential, origin_server_id = originServerId }, ct);

        public Task<AccountStatus> StatusAsync(RoleOperationGate.Scope scope) =>
            scope.PostAsync<AccountStatus>("account.status", new { });

        public Task<RoleCard> RenameAsync(RoleOperationGate.Scope scope, string requestId, string nickname) =>
            scope.PostAsync<RoleCard>("account.profile.rename", new RenameRequest(requestId, nickname));

        public Task<AvatarOptions> AvatarsAsync(RoleOperationGate.Scope scope) =>
            scope.PostAsync<AvatarOptions>("account.profile.avatars", new { });

        public Task<RoleCard> SetAvatarAsync(RoleOperationGate.Scope scope, string requestId, string avatar) =>
            scope.PostAsync<RoleCard>("account.profile.avatar", new AvatarRequest(requestId, avatar));

        public Task<ProfileAppearance> AppearanceAsync(RoleOperationGate.Scope scope) =>
            scope.PostAsync<ProfileAppearance>("account.profile.appearance", new { });

        public Task<ProfileAppearanceSelection> SetAppearanceAsync(RoleOperationGate.Scope scope, string requestId,
            string frameId, string titleId) => scope.PostAsync<ProfileAppearanceSelection>("account.profile.appearance.set",
                new AppearanceRequest { RequestId = requestId, FrameId = frameId, TitleId = titleId });

        [JsonObject(MemberSerialization.OptIn)]
        private sealed class AppearanceRequest
        {
            [JsonProperty("request_id")] public string RequestId { get; set; }
            [JsonProperty("frame_id", NullValueHandling = NullValueHandling.Ignore)] public string FrameId { get; set; }
            [JsonProperty("title_id", NullValueHandling = NullValueHandling.Ignore)] public string TitleId { get; set; }
        }

        private readonly struct AvatarRequest
        {
            public AvatarRequest(string requestId, string avatar)
            {
                RequestId = requestId;
                Avatar = avatar;
            }

            [JsonProperty("request_id")] public string RequestId { get; }
            [JsonProperty("avatar")] public string Avatar { get; }
        }

        private readonly struct RenameRequest
        {
            public RenameRequest(string requestId, string nickname)
            {
                RequestId = requestId;
                Nickname = nickname;
            }

            [JsonProperty("request_id")] public string RequestId { get; }
            [JsonProperty("nickname")] public string Nickname { get; }
        }

        public Task<AccountMutation> ClaimMealAsync(RoleOperationGate.Scope scope, string requestId, int meal) =>
            scope.PostAsync<AccountMutation>("account.stamina.meal", new { request_id = requestId, meal });

        public Task<AccountMutation> BuyStaminaAsync(RoleOperationGate.Scope scope, string requestId, long? expectedGold) =>
            scope.PostAsync<AccountMutation>("account.stamina.buy", new StaminaPurchaseRequest(requestId, expectedGold));

        private sealed class StaminaPurchaseRequest
        {
            public StaminaPurchaseRequest(string requestId, long? expectedGold)
            {
                RequestId = requestId;
                ExpectedGold = expectedGold;
            }

            [JsonProperty("request_id")] public string RequestId { get; }
            [JsonProperty("expected_gold", NullValueHandling = NullValueHandling.Ignore)] public long? ExpectedGold { get; }
        }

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
