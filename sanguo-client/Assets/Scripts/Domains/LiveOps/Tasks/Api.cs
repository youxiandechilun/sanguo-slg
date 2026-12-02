using System;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.LiveOps.Tasks
{
    internal static class TasksApi
    {
        internal static Task<TasksStatus> ReadAsync(RoleOperationGate.Scope scope) =>
            scope.PostAsync<TasksStatus>("liveops.tasks.status", null);

        internal static Task<RedPointStatus> ReadRedPointsAsync(RoleOperationGate.Scope scope) =>
            scope.PostAsync<RedPointStatus>("liveops.redpoints.status", null);

        internal static Task<TaskClaim> ClaimAsync(RoleOperationGate.Scope scope, TaskRewardScope type,
            string key, string requestId, int? day)
        {
            if (string.IsNullOrWhiteSpace(key)) throw new ArgumentException("奖励键为空。", nameof(key));
            if (day is < 0) throw new ArgumentOutOfRangeException(nameof(day));
            if (day.HasValue && type != TaskRewardScope.DailyChest)
                throw new ArgumentException("只有日常宝箱可指定业务日期。", nameof(day));

            var request = new ClaimRequest
            {
                Scope = type switch
                {
                    TaskRewardScope.DailyChest => "daily_chest",
                    TaskRewardScope.OpeningTask => "opening_task",
                    TaskRewardScope.OpeningMilestone => "opening_milestone",
                    TaskRewardScope.Achievement => "achievement",
                    _ => throw new ArgumentOutOfRangeException(nameof(type))
                },
                Key = key,
                RequestId = requestId,
                Day = day is > 0 ? day : null
            };
            return scope.PostAsync<TaskClaim>("liveops.tasks.claim", request);
        }

        private sealed class ClaimRequest
        {
            [JsonProperty("scope")] public string Scope { get; set; }
            [JsonProperty("key")] public string Key { get; set; }
            [JsonProperty("request_id")] public string RequestId { get; set; }
            [JsonProperty("day")] public int? Day { get; set; }
        }
    }
}
