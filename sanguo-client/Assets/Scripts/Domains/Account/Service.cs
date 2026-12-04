using System;
using System.Collections.Generic;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Core;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.Account
{
    public sealed class AccountService
    {
        private readonly GameHttpClient _http;
        private readonly ServerClock _clock;
        private readonly long _recoveryIntervalMilliseconds;
        private readonly AccountApi _api;
        private readonly RoleOperationGate _roleGate;
        private readonly SemaphoreSlim _entryQueue = new SemaphoreSlim(1, 1);
        private readonly object _sessionLock = new object();
        private long _sessionGeneration;

        public AccountService(GameHttpClient http, ServerClock clock, TimeSpan staminaRecoveryInterval)
        {
            _http = http ?? throw new ArgumentNullException(nameof(http));
            _clock = clock ?? throw new ArgumentNullException(nameof(clock));
            _recoveryIntervalMilliseconds = checked((long)staminaRecoveryInterval.TotalMilliseconds);
            if (_recoveryIntervalMilliseconds <= 0) throw new ArgumentOutOfRangeException(nameof(staminaRecoveryInterval));

            _api = new AccountApi(http);
            _roleGate = new RoleOperationGate(http);
        }

        public AccountStore Store { get; } = new AccountStore();
        public ProfileAppearance Appearance { get; private set; }
        public event Action<AccountSession> RoleChanged;
        public event Action<ProfileAppearance> AppearanceChanged;

        public Task<AccountLogin> LoginAsync(string credential, CancellationToken cancellationToken = default) =>
            RunEntryAsync(() => _api.LoginAsync(credential, cancellationToken), Store.SetLogin, cancellationToken);

        public Task<IReadOnlyList<ServerEntry>> ListServersAsync(CancellationToken cancellationToken = default) =>
            _api.ListServersAsync(cancellationToken);

        public Task<PasswordAccountLogin> RegisterAsync(string account, string password,
            CancellationToken cancellationToken = default) => PasswordAsync(account, password, true, cancellationToken);

        public Task<PasswordAccountLogin> LoginWithPasswordAsync(string account, string password,
            CancellationToken cancellationToken = default) => PasswordAsync(account, password, false, cancellationToken);

        private Task<PasswordAccountLogin> PasswordAsync(string account, string password, bool register,
            CancellationToken cancellationToken) => RunEntryAsync(
                () => _api.PasswordAsync(account, password, register, cancellationToken), result =>
                {
                    if (result == null || string.IsNullOrWhiteSpace(result.Account) ||
                        string.IsNullOrWhiteSpace(result.Credential) || result.ExpiresAt == default)
                        throw new InvalidOperationException("账号响应缺少有效的登录凭证。");
                    ResetRole();
                    Store.SetLogin(result);
                }, cancellationToken);

        public Task<RoleCard> CreateRoleAsync(string credential, long originServerId, string nickname,
            string requestId = null, CancellationToken cancellationToken = default)
        {
            var id = requestId ?? _http.NewRequestId();
            return RunEntryAsync(() => _api.CreateRoleAsync(credential, originServerId, nickname, id, cancellationToken),
                Store.UpsertRole, cancellationToken);
        }

        public async Task<AccountSession> SelectRoleAsync(string credential, long originServerId,
            CancellationToken cancellationToken = default)
        {
            AccountSession session = null;
            await RunEntryAsync(() => _api.SelectRoleAsync(credential, originServerId, cancellationToken), response =>
            {
                if (response?.Role == null || string.IsNullOrEmpty(response.Token))
                    throw new InvalidOperationException("选角响应缺少角色或令牌。");
                session = new AccountSession(response.Role, response.ExpiresAt);
                SetSession(session, response.Token);
            }, cancellationToken);
            return session;
        }

        public Task<AccountStatus> RefreshAsync(CancellationToken cancellationToken = default) =>
            _roleGate.RunAsync(RefreshStatusAsync, cancellationToken);

        public Task<RoleCard> RenameAsync(string nickname, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            if (string.IsNullOrWhiteSpace(nickname)) throw new ArgumentException("请输入新昵称。", nameof(nickname));
            var id = requestId ?? _http.NewRequestId();
            return _roleGate.RunAsync(async scope =>
            {
                var role = await _api.RenameAsync(scope, id, nickname);
                scope.Commit(() => Store.UpsertRole(role));
                await RefreshStatusAsync(scope);
                return role;
            }, cancellationToken);
        }

        public Task<AvatarOptions> GetAvatarsAsync(CancellationToken cancellationToken = default) =>
            _roleGate.RunAsync(_api.AvatarsAsync, cancellationToken);

        public Task<ProfileAppearance> GetAppearanceAsync(CancellationToken cancellationToken = default) =>
            _roleGate.RunAsync(async scope =>
            {
                var appearance = await _api.AppearanceAsync(scope);
                scope.Commit(() => SetAppearance(appearance));
                return appearance;
            }, cancellationToken);

        public async Task<ProfileAppearance> RefreshAppearanceIfAvailableAsync(CancellationToken cancellationToken = default)
        {
            try { return await GetAppearanceAsync(cancellationToken); }
            catch (GameApiException error) when (error.HttpStatus == 404 && error.Code == 0) { return null; }
        }

        public Task<ProfileAppearanceSelection> SetAppearanceAsync(string frameId = null, string titleId = null,
            string requestId = null, CancellationToken cancellationToken = default)
        {
            if (frameId == null && titleId == null) throw new ArgumentException("请选择头像框或展示称号。");
            var id = requestId ?? _http.NewRequestId();
            return _roleGate.RunAsync(scope => _api.SetAppearanceAsync(scope, id, frameId, titleId), cancellationToken);
        }

        public Task<RoleCard> SetAvatarAsync(string avatar, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            if (string.IsNullOrEmpty(avatar)) throw new ArgumentException("请选择一项头像。", nameof(avatar));
            var id = requestId ?? _http.NewRequestId();
            return _roleGate.RunAsync(async scope =>
            {
                var role = await _api.SetAvatarAsync(scope, id, avatar);
                scope.Commit(() => Store.UpsertRole(role));
                await RefreshStatusAsync(scope);
                return role;
            }, cancellationToken);
        }

        public Task<AccountMutation> ClaimMealAsync(int meal, string requestId = null,
            CancellationToken cancellationToken = default) =>
            ApplyAsync((scope, id) => _api.ClaimMealAsync(scope, id, meal), requestId, cancellationToken);

        public Task<AccountMutation> BuyStaminaAsync(string requestId = null, CancellationToken cancellationToken = default) =>
            ApplyAsync((scope, id) => _api.BuyStaminaAsync(scope, id, null), requestId, cancellationToken);

        public Task<AccountMutation> BuyStaminaAtPriceAsync(long expectedGold, string requestId = null,
            CancellationToken cancellationToken = default) =>
            ApplyAsync((scope, id) => _api.BuyStaminaAsync(scope, id, expectedGold), requestId, cancellationToken);

        public Task<AccountMutation> SkipTutorialAsync(string requestId = null, CancellationToken cancellationToken = default) =>
            ApplyAsync(_api.SkipTutorialAsync, requestId, cancellationToken);

        public Task<AccountMutation> AcknowledgeOpeningOfferAsync(string requestId = null,
            CancellationToken cancellationToken = default) =>
            ApplyAsync(_api.AcknowledgeOfferAsync, requestId, cancellationToken);

        public void ResetRole()
        {
            lock (_sessionLock)
            {
                _sessionGeneration++;
                SetSession(null, null);
            }
        }

        public StaminaReading ReadStamina()
        {
            var snapshot = Store.Snapshot;
            var status = snapshot.Status;
            if (status == null) return default;
            var points = snapshot.RequiresRefresh && snapshot.LastMutation != null
                ? snapshot.LastMutation.Stamina : status.Stamina;
            var cap = status.StaminaCap;
            if (snapshot.RequiresRefresh || points >= cap || !status.NextStaminaAt.HasValue)
                return new StaminaReading(points, cap, 0, 0);

            var now = _clock.UnixTimeMilliseconds;
            var next = status.NextStaminaAt.Value.ToUnixTimeMilliseconds();
            if (now >= next)
            {
                var elapsed = now - next;
                var recovered = 1 + elapsed / _recoveryIntervalMilliseconds;
                points += Math.Min(cap - points, recovered);
                if (points >= cap) return new StaminaReading(points, cap, 0, 0);
                next = now + _recoveryIntervalMilliseconds - elapsed % _recoveryIntervalMilliseconds;
            }

            var remaining = next - now;
            var progress = Math.Max(0, 1d - (double)remaining / _recoveryIntervalMilliseconds);
            return new StaminaReading(points, cap, remaining, progress);
        }

        private void SetSession(AccountSession session, string token)
        {
            _roleGate.Reset(() =>
            {
                _http.AccessToken = token;
                Store.SetSession(session);
                SetAppearance(null);
            });
            RoleChanged?.Invoke(session);
        }

        private void SetAppearance(ProfileAppearance appearance)
        {
            Appearance = appearance;
            AppearanceChanged?.Invoke(appearance);
        }

        private async Task<T> RunEntryAsync<T>(Func<Task<T>> request, Action<T> commit, CancellationToken ct)
        {
            long generation;
            lock (_sessionLock) generation = _sessionGeneration;
            await _entryQueue.WaitAsync(ct);
            try
            {
                lock (_sessionLock)
                {
                    if (generation != _sessionGeneration) throw new OperationCanceledException("账号会话已重置。");
                }

                var result = await request();
                lock (_sessionLock)
                {
                    ct.ThrowIfCancellationRequested();
                    if (generation != _sessionGeneration) throw new OperationCanceledException("账号会话已重置。");
                    commit(result);
                }
                return result;
            }
            finally
            {
                _entryQueue.Release();
            }
        }

        private async Task<AccountStatus> RefreshStatusAsync(RoleOperationGate.Scope scope)
        {
            var status = await _api.StatusAsync(scope);
            scope.Commit(() => Store.SetStatus(status));
            return status;
        }

        private Task<AccountMutation> ApplyAsync(Func<RoleOperationGate.Scope, string, Task<AccountMutation>> request,
            string requestId, CancellationToken ct)
        {
            var id = requestId ?? _http.NewRequestId();
            return _roleGate.RunAsync(async scope =>
            {
                var mutation = await request(scope, id);
                scope.Commit(() => Store.SetMutation(mutation));
                await RefreshStatusAsync(scope);
                return mutation;
            }, ct);
        }
    }
}
