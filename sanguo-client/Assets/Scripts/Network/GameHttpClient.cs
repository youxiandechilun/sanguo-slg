using System;
using System.Collections.Generic;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Newtonsoft.Json.Linq;
using Sanguo.Core;

namespace Sanguo.Network
{
    public sealed class GameHttpClient
    {
        public const string ApiPrefix = "/api/game/v1/";
        public const int MaxRequestBytes = 64 * 1024;

        private static readonly HashSet<string> ReadRoutes = new HashSet<string>(StringComparer.Ordinal)
        {
            "config.generals", "sheji.cities", "battle.simulate", "account.servers", "account.status", "inventory.list", "mail.list", "mail.claim",
            "growth.status", "growth.items", "growth.rebirthPreview", "growth.inheritancePreview", "formation.list", "formation.owned",
            "formation.defense.get", "arena.status", "liveops.tasks.status", "liveops.redpoints.status",
            "account.profile.avatars", "account.profile.appearance", "recruit.status", "pve.reports", "pve.report", "leaderboard.list"
        };

        private readonly GameEnvironment _environment;
        private readonly ServerClock _clock;
        private readonly IGameHttpTransport _transport;
        private readonly RequestIdGenerator _requestIds;
        private readonly int _maxAttempts;

        public GameHttpClient(string baseUrl) :
            this(GameEnvironment.Development(baseUrl), new ServerClock(), new UnityWebRequestTransport())
        {
        }

        public GameHttpClient(GameEnvironment environment, ServerClock clock, IGameHttpTransport transport,
            RequestIdGenerator requestIds = null, int maxAttempts = 3)
        {
            _environment = environment ?? throw new ArgumentNullException(nameof(environment));
            _clock = clock ?? throw new ArgumentNullException(nameof(clock));
            _transport = transport ?? throw new ArgumentNullException(nameof(transport));
            _requestIds = requestIds ?? new RequestIdGenerator();
            if (maxAttempts < 1 || maxAttempts > 8) throw new ArgumentOutOfRangeException(nameof(maxAttempts));
            _maxAttempts = maxAttempts;
        }

        public string AccessToken { get; set; }
        public event Action TokenExpired;

        public void SetToken(string token) => AccessToken = token;
        public string NewRequestId() => _requestIds.Next();

        public async Task<T> PostAsync<T>(string route, object request, CancellationToken cancellationToken = default)
        {
            string json = request == null ? "{}" : JsonConvert.SerializeObject(request, JsonProtocol.Settings);
            var response = await SendAsync(route, json, cancellationToken);
            try
            {
                return JsonProtocol.ConvertData<T>(response.Envelope.Data);
            }
            catch (JsonException error)
            {
                throw new GameApiException(response.StatusCode, 0, "游戏服务响应数据不符合接口协议。", route,
                    response.RequestId, error);
            }
        }

        public async Task<string> PostJsonAsync(string path, string jsonBody)
        {
            var response = await SendAsync(path, string.IsNullOrEmpty(jsonBody) ? "{}" : jsonBody, default);
            return response.Body;
        }

        private async Task<(ApiEnvelope<JToken> Envelope, long StatusCode, string Body, string RequestId)> SendAsync(
            string route, string json, CancellationToken cancellationToken)
        {
            cancellationToken.ThrowIfCancellationRequested();
            string suffix = NormalizeRoute(route);
            if (Encoding.UTF8.GetByteCount(json) > MaxRequestBytes)
                throw new GameApiException(413, 41301, "请求体超过 64 KiB。", suffix);
            var body = JObject.Parse(json);
            string requestId = (string)body["request_id"];
            bool safeRetry = !string.IsNullOrEmpty(requestId) || ReadRoutes.Contains(suffix) ||
                IsCommandRead(suffix, (string)body["action"]);
            bool requiresRole = suffix != "account.login" && suffix != "account.servers" &&
                suffix != "account.register" && suffix != "account.password_login" && suffix != "account.role.create" &&
                suffix != "account.role.select" && suffix != "config.generals" && suffix != "sheji.cities" &&
                (suffix != "battle.simulate" || (string)body["source"] == "saved");
            var request = new GameHttpRequest(new Uri(_environment.HttpBase, ApiPrefix + suffix),
                Encoding.UTF8.GetBytes(json), requiresRole ? AccessToken : null);
            int attempts = safeRetry ? _maxAttempts : 1;
            for (int attempt = 1; ; attempt++)
            {
                if (attempt > 1 && requiresRole &&
                    !string.Equals(request.AccessToken, AccessToken, StringComparison.Ordinal))
                    throw new OperationCanceledException("游戏会话已切换，原请求已停止重试。");

                long started = _clock.MonotonicMilliseconds;
                GameHttpResponse response;
                try
                {
                    response = await _transport.SendAsync(request, cancellationToken);
                }
                catch (GameTransportException) when (attempt < attempts)
                {
                    await RetryDelay(attempt, cancellationToken);
                    continue;
                }
                cancellationToken.ThrowIfCancellationRequested();

                ApiEnvelope<JToken> envelope;
                try
                {
                    envelope = string.IsNullOrEmpty(response.Body) ? null :
                        JsonConvert.DeserializeObject<ApiEnvelope<JToken>>(response.Body, JsonProtocol.Settings);
                }
                catch (JsonException error)
                {
                    if (attempt < attempts && IsTransientStatus(response.StatusCode))
                    {
                        await RetryDelay(attempt, cancellationToken);
                        continue;
                    }
                    throw new GameApiException(response.StatusCode, 0, "游戏服务返回无效响应信封。", suffix, requestId, error);
                }

                if (envelope != null)
                    _clock.Calibrate(envelope.ServerTime, _clock.MonotonicMilliseconds - started);
                if (response.StatusCode >= 200 && response.StatusCode < 300 && envelope?.Code == 0)
                    return (envelope, response.StatusCode, response.Body, requestId);

                int code = envelope?.Code ?? 0;
                if (code == 40101 && !string.IsNullOrEmpty(request.AccessToken) &&
                    string.Equals(request.AccessToken, AccessToken, StringComparison.Ordinal))
                {
                    AccessToken = null;
                    TokenExpired?.Invoke();
                }
                if (attempt < attempts && IsTransientStatus(response.StatusCode))
                {
                    await RetryDelay(attempt, cancellationToken);
                    continue;
                }
                throw new GameApiException(response.StatusCode, code, envelope?.Message ?? "游戏服务请求失败。",
                    suffix, requestId);
            }
        }

        private static Task RetryDelay(int attempt, CancellationToken token) =>
            Task.Delay(100 << Math.Min(4, attempt - 1), token);

        private static bool IsTransientStatus(long status) => status == 502 || status == 503 || status == 504;

        private static string NormalizeRoute(string route)
        {
            if (string.IsNullOrEmpty(route)) throw new ArgumentException("接口路径为空。", nameof(route));
            if (route.StartsWith(ApiPrefix, StringComparison.Ordinal))
                route = route.Substring(ApiPrefix.Length);
            foreach (char c in route)
            {
                if (!((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
                    (c >= '0' && c <= '9') || c == '.' || c == '_'))
                    throw new ArgumentException("接口路径包含不支持的字符。", nameof(route));
            }
            if (route.Length == 0 || route == "." || route == "..")
                throw new ArgumentException("接口路径无效。", nameof(route));
            return route;
        }

        private static bool IsCommandRead(string route, string action)
        {
            switch (route)
            {
                case "liveops.chat":
                    return action == "history" || action == "contacts";
                case "liveops.commercial":
                    return action == "status" || action == "products" || action == "shop" || action == "ranking";
                case "activity.command":
                    return action == "list" || action == "receipt";
                case "pve.command":
                    return action == "list" || action == "status" || action == "receipt" ||
                        action == "resume" || action == "rank";
                case "sheji.command":
                    return action == "list" || action == "city" || action == "status" || action == "rank" ||
                        action == "receipt";
                case "sandtable.command":
                    return action == "status" || action == "forecast" || action == "rank" || action == "route" ||
                        action == "report" || action == "reports";
                case "imperial.command":
                    return action == "list" || action == "status" || action == "event";
                default:
                    return false;
            }
        }
    }
}
