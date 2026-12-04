using System;
using System.Collections;
using System.Collections.Generic;
using System.Globalization;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.App;
using Sanguo.Domains.Account;
using Sanguo.Network;
using UnityEngine;
using UnityEngine.SceneManagement;

namespace Sanguo.UI
{
    public sealed partial class LoginSceneController
    {
        private readonly CancellationTokenSource _onlineLifetime = new CancellationTokenSource();
        private const string LastServerIdentityKey = "sanguo_login_last_server_id";

        private void OnDestroy()
        {
            _onlineLifetime.Cancel();
            _onlineLifetime.Dispose();
        }

        public IEnumerator FetchServersOnlineCoroutine()
        {
            if (!string.IsNullOrEmpty(_issuedCredential))
            {
                string restoredCred = _issuedCredential;
                var resume = ResumeSessionAsync(restoredCred);
                while (!resume.IsCompleted) yield return null;
                if (resume.Status == TaskStatus.RanToCompletion && resume.Result != null)
                {
                    if (string.Equals(_issuedCredential, restoredCred, StringComparison.Ordinal))
                    {
                        ApplyServerList(resume.Result.Servers, resume.Result.Roles);
                        RefreshCurrentServerBar();
                        RefreshTopAccountState();
                        ShowToast($"欢迎归来，已自动保持登录：{_loggedInAccount}");
                    }
                    yield break;
                }

                // 若服务端拒绝该旧凭证（如已过期或服务端密钥变更），清除旧凭证并退回未登录态
                var inner = resume.Exception?.GetBaseException();
                if (inner is GameApiException && string.Equals(_issuedCredential, restoredCred, StringComparison.Ordinal))
                {
                    ClearSavedCredential();
                    ShowToast("登录状态已过期，请重新登录。");
                }
            }

            var fetch = FetchServersAsync();
            while (!fetch.IsCompleted) yield return null;
            if (fetch.Status != TaskStatus.RanToCompletion)
            {
                var error = fetch.Exception?.GetBaseException();
                Debug.LogWarning($"[LoginScene] 拉取区服列表失败 ({apiBaseUrl}): {error?.Message}");
                ShowToast($"获取区服列表失败：{error?.Message ?? "网络异常"}");
                yield break;
            }
            if (!string.IsNullOrEmpty(_issuedCredential)) yield break;
            ApplyServerList(fetch.Result, Array.Empty<RoleCard>());
            RefreshCurrentServerBar();
        }

        private async Task<AccountLogin> ResumeSessionAsync(string credential)
        {
            var token = _onlineLifetime.Token;
            var app = await LoginSessionState.GetAppAsync(apiBaseUrl);
            return await app.Account.LoginAsync(credential, token);
        }

        private async Task<IReadOnlyList<ServerEntry>> FetchServersAsync()
        {
            var token = _onlineLifetime.Token;
            var app = await LoginSessionState.GetAppAsync(apiBaseUrl);
            return await app.Account.ListServersAsync(token);
        }

        public IEnumerator RegisterOnlineCoroutine(string account, string password, string confirmPassword) =>
            AuthenticateOnline(account, password, confirmPassword, true, true);

        public IEnumerator LoginOnlineCoroutine(string account, string password, bool remember) =>
            AuthenticateOnline(account, password, null, remember, false);

        private IEnumerator AuthenticateOnline(string account, string password, string confirmation, bool remember,
            bool register)
        {
            if (_isBusy) yield break;
            account = (account ?? string.Empty).Trim();
            string validation = ValidateCredentials(account, password, confirmation, register);
            LastOnlineSucceeded = false;
            LastApiCode = -1;
            if (validation != null)
            {
                LastApiMessage = validation;
                SetAuthFeedback(validation, -1);
                yield break;
            }

            _isBusy = true;
            SetAuthFeedback(register ? "正在注册账号…" : "正在验证账号密码…", 0);
            var auth = AuthenticateAsync(account, password, register);
            while (!auth.IsCompleted) yield return null;
            _isBusy = false;
            if (!ReadResult(auth, out var result))
            {
                SetAuthFeedback(LastApiMessage, -1);
                yield break;
            }

            _issuedCredential = result.Credential;
            CompleteSignIn(result.Account, remember, result.Credential, result.ExpiresAt);
            ApplyServerList(result.Servers, result.Roles);
            RefreshCurrentServerBar();
            LastOnlineSucceeded = true;
            LastApiMessage = register ? "账号注册成功，请选择区服。" : "账号登录成功，请选择区服。";
            CloseAuthModal();
            ShowToast(LastApiMessage);
        }

        private async Task<PasswordAccountLogin> AuthenticateAsync(string account, string password, bool register)
        {
            var token = _onlineLifetime.Token;
            var app = await LoginSessionState.GetAppAsync(apiBaseUrl);
            return register
                ? await app.Account.RegisterAsync(account, password, token)
                : await app.Account.LoginWithPasswordAsync(account, password, token);
        }

        public IEnumerator EnterGameOnlineCoroutine(bool loadMainCityScene = true)
        {
            if (_isBusy) yield break;
            LastOnlineSucceeded = false;
            LastApiCode = -1;
            if (_selectedServer == null || string.IsNullOrEmpty(_issuedCredential))
            {
                LastApiMessage = "请先登录账号并选择区服。";
                ShowToast(LastApiMessage);
                yield break;
            }

            _isBusy = true;
            var server = _selectedServer;
            var entry = EnterRoleAsync(server);
            while (!entry.IsCompleted) yield return null;
            _isBusy = false;
            if (!ReadResult(entry, out var session))
            {
                if (entry.Exception?.GetBaseException() is GameApiException apiErr && apiErr.HttpStatus == 401)
                {
                    ClearSavedCredential();
                    OpenAuthModal(false);
                    SetAuthFeedback("登录凭证已过期，请重新输入密码登录。", -1);
                }
                else
                {
                    ShowToast(LastApiMessage);
                }
                yield break;
            }

            server.RoleSummary = $"{session.Role.Nickname} Lv.{session.Role.Level}";
            SaveLastServer(server.Id);
            LastOnlineSucceeded = true;
            LastApiMessage = "角色登录成功。";
            if (loadMainCityScene) SceneManager.LoadScene("MainCity", LoadSceneMode.Single);
        }

        private async Task<AccountSession> EnterRoleAsync(LoginServerInfo server)
        {
            var token = _onlineLifetime.Token;
            var app = await LoginSessionState.GetAppAsync(apiBaseUrl);
            if (string.IsNullOrEmpty(server.RoleSummary))
            {
                string nickname = "主公_" + _loggedInAccount;
                if (nickname.Length > 12) nickname = nickname.Substring(0, 12);
                try
                {
                    var created = await app.Account.CreateRoleAsync(_issuedCredential, server.Id, nickname,
                        cancellationToken: token);
                    server.RoleSummary = $"{created.Nickname} Lv.{created.Level}";
                }
                catch (GameApiException conflict) when (conflict.Code == 1106)
                {
                    var login = await app.Account.LoginAsync(_issuedCredential, token);
                    bool hasRole = false;
                    foreach (var role in login.Roles)
                        hasRole |= role.OriginServerId == server.Id && !role.Archived;
                    if (!hasRole) throw;
                }
            }

            var session = await app.Account.SelectRoleAsync(_issuedCredential, server.Id, token);
            try
            {
                await Task.WhenAll(app.Account.RefreshAsync(token), app.Inventory.RefreshAsync(token));
                if (app.Account.Store.Snapshot.Session != session)
                    throw new InvalidOperationException("角色会话已结束，请重新选角。");
                return session;
            }
            catch
            {
                app.Account.ResetRole();
                throw;
            }
        }

        private void ApplyServerList(IReadOnlyList<ServerEntry> entries, IReadOnlyList<RoleCard> roles)
        {
            var activeRoles = new Dictionary<long, RoleCard>();
            foreach (var role in roles)
                if (!role.Archived) activeRoles[role.OriginServerId] = role;

            long preferredId = _selectedServer?.Id ?? ReadLastServer();
            _servers.Clear();
            foreach (var entry in entries)
            {
                var code = $"S{entry.ServerId}";
                var name = entry.Name ?? string.Empty;
                if (name.StartsWith(code + " ", StringComparison.OrdinalIgnoreCase))
                    name = name.Substring(code.Length + 1);
                activeRoles.TryGetValue(entry.ServerId, out var role);
                var status = entry.Status switch
                {
                    1 => LoginServerStatus.Smooth,
                    3 when role != null => LoginServerStatus.Smooth,
                    4 => LoginServerStatus.Hot,
                    _ => LoginServerStatus.Maintenance
                };
                _servers.Add(new LoginServerInfo
                {
                    Id = entry.ServerId, Code = code, Name = name, Status = status,
                    RoleSummary = role == null ? string.Empty : $"{role.Nickname} Lv.{role.Level}",
                    Recommended = entry.Status == 4 || role != null
                });
            }

            _selectedServer = _servers.Find(server => server.Id == preferredId && server.Status != LoginServerStatus.Maintenance)
                ?? _servers.Find(server => server.Status != LoginServerStatus.Maintenance);
            if (_selectedServer != null) _selectedServer.Recommended = true;
            if (_serverModal != null && !_serverModal.ClassListContains(HiddenClass)) RenderServerGrid();
        }

        private bool ReadResult<T>(Task<T> task, out T result)
        {
            result = default;
            try
            {
                result = task.GetAwaiter().GetResult();
                LastApiCode = 0;
                return true;
            }
            catch (GameApiException error)
            {
                LastApiCode = error.Code;
                LastApiMessage = error.Message;
            }
            catch (GameTransportException)
            {
                LastApiMessage = "无法连接游戏服务器，请稍后重试。";
            }
            catch (OperationCanceledException)
            {
                LastApiMessage = "操作已取消，请重试。";
            }
            catch (Exception error)
            {
                Debug.LogWarning($"联机操作失败：{error.GetType().Name}");
                LastApiMessage = "游戏连接尚未就绪，请重新尝试。";
            }
            return false;
        }

        private static string ValidateCredentials(string account, string password, string confirmation, bool register)
        {
            if (!AccountPattern.IsMatch(account)) return "请输入 4 至 20 位字母、数字或下划线组成的账号。";
            if (string.IsNullOrEmpty(password)) return "请输入登录密码。";
            if (!register) return null;
            if (password.Length < 6 || password.Length > 24) return "密码长度需为 6 至 24 位字符。";
            return string.Equals(password, confirmation, StringComparison.Ordinal) ? null : "两次输入的密码不一致。";
        }

        private static long ReadLastServer() => long.TryParse(PlayerPrefs.GetString(LastServerIdentityKey, string.Empty),
            NumberStyles.None, CultureInfo.InvariantCulture, out var id) ? id : PlayerPrefs.GetInt(PrefLastServerKey, 1);

        private static void SaveLastServer(long id)
        {
            PlayerPrefs.SetString(LastServerIdentityKey, id.ToString(CultureInfo.InvariantCulture));
            PlayerPrefs.Save();
        }
    }
}
