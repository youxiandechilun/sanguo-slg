using System;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Sanguo.Network;
using Sanguo.Domains.Shared;

namespace Sanguo.Arena
{
    internal enum ArenaAction
    {
        Status, Enter, Refresh, Challenge, Practice, Spar
    }

    internal static class ArenaApi
    {
        public static Task<ArenaResult> ExecuteAsync(RoleOperationGate.Scope scope, ArenaAction action,
            string requestId, long targetRoleId)
        {
            string route = action switch
            {
                ArenaAction.Status => "arena.status",
                ArenaAction.Enter => "arena.enter",
                ArenaAction.Refresh => "arena.refresh",
                ArenaAction.Challenge => "arena.challenge",
                ArenaAction.Practice => "arena.practice",
                ArenaAction.Spar => "arena.spar",
                _ => throw new ArgumentOutOfRangeException(nameof(action))
            };
            if (action != ArenaAction.Status)
                ValidateRequestId(requestId);
            if (((action is ArenaAction.Challenge or ArenaAction.Spar) && targetRoleId <= 0) || targetRoleId < 0)
                throw new ArgumentOutOfRangeException(nameof(targetRoleId));

            return scope.PostAsync<ArenaResult>(route, new ArenaRequest(requestId, targetRoleId));
        }

        private static void ValidateRequestId(string requestId)
        {
            if (string.IsNullOrEmpty(requestId) || requestId.Length > 64)
                throw new ArgumentException("校场请求号须为 1 至 64 字符。", nameof(requestId));
            for (int i = 0; i < requestId.Length; i++)
            {
                char c = requestId[i];
                if (!(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
                      c == ':' || c == '_' || c == '.' || c == '-'))
                    throw new ArgumentException("校场请求号含服务端不接受的字符。", nameof(requestId));
            }
        }

        [JsonObject(MemberSerialization.OptIn)]
        private sealed class ArenaRequest
        {
            public ArenaRequest(string requestId, long targetRoleId)
            {
                RequestId = requestId;
                TargetRoleId = targetRoleId;
            }

            [JsonProperty("request_id", NullValueHandling = NullValueHandling.Ignore)]
            public string RequestId { get; }
            [JsonProperty("target_role_id", DefaultValueHandling = DefaultValueHandling.Ignore)]
            [JsonConverter(typeof(Int64StringConverter))]
            public long TargetRoleId { get; }
        }
    }
}
