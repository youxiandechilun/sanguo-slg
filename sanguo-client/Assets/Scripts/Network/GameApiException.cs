using System;
using Newtonsoft.Json;

namespace Sanguo.Network
{
    public enum GameApiFailure
    {
        Protocol,
        InvalidRequest,
        Unauthorized,
        TokenExpired,
        Forbidden,
        NotFound,
        Unprocessable,
        Conflict,
        MergeMaintenance,
        RateLimited,
        Maintenance,
        ServerError
    }

    public sealed class GameApiException : Exception
    {
        public GameApiException(long httpStatus, int code, string message, string route, string requestId = null,
            Exception inner = null) : base(message, inner)
        {
            HttpStatus = httpStatus;
            Code = code;
            Route = route;
            RequestId = requestId;
            Kind = Classify(httpStatus, code);
        }

        public long HttpStatus { get; }
        public int Code { get; }
        public string Route { get; }
        public string RequestId { get; }
        public GameApiFailure Kind { get; }

        private static GameApiFailure Classify(long status, int code)
        {
            if (code == 40101) return GameApiFailure.TokenExpired;
            if (code == 40902) return GameApiFailure.MergeMaintenance;
            if (status == 429 || code / 100 == 429) return GameApiFailure.RateLimited;
            if (status == 503 || code / 100 == 503) return GameApiFailure.Maintenance;
            if (status == 409 || code / 100 == 409) return GameApiFailure.Conflict;
            if (status == 401 || code / 100 == 401) return GameApiFailure.Unauthorized;
            if (status == 403 || code / 100 == 403) return GameApiFailure.Forbidden;
            if (status == 404 || code / 100 == 404) return GameApiFailure.NotFound;
            if (status == 422 || code / 100 == 422) return GameApiFailure.Unprocessable;
            if (status == 400 || status == 413 || code / 100 == 400 || code == 41301)
                return GameApiFailure.InvalidRequest;
            if (status >= 500 || code / 100 == 500) return GameApiFailure.ServerError;
            return GameApiFailure.Protocol;
        }
    }

    public sealed class ApiEnvelope<T>
    {
        [JsonProperty("code", Required = Required.Always)] public int Code { get; private set; }
        [JsonProperty("msg")] public string Message { get; private set; }
        [JsonProperty("server_time", Required = Required.Always)] public long ServerTime { get; private set; }
        [JsonProperty("data")] public T Data { get; private set; }
    }
}
