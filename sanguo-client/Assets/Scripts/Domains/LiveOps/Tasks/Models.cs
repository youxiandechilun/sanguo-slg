using System;
using System.Collections.Generic;
using System.Runtime.Serialization;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.LiveOps.Tasks
{
    public enum TaskRewardScope { DailyChest, OpeningTask, OpeningMilestone, Achievement }

    public sealed class TaskProgress
    {
        [JsonProperty("id")] public string Id { get; private set; }
        [JsonProperty("name")] public string Name { get; private set; }
        [JsonProperty("metric")] public string Metric { get; private set; }
        [JsonProperty("progress")] public long Progress { get; private set; }
        [JsonProperty("target")] public long Target { get; private set; }
        [JsonProperty("points")] public int Points { get; private set; }
        [JsonProperty("opens_day")] public int OpensDay { get; private set; }
        [JsonProperty("complete")] public bool Complete { get; private set; }
        [JsonProperty("open")] public bool Open { get; private set; }
        [JsonProperty("claimed")] public bool Claimed { get; private set; }
        [JsonProperty("grants")] public IReadOnlyList<AssetAmount> Grants { get; private set; } = Array.Empty<AssetAmount>();

        [OnDeserialized]
        private void Freeze(StreamingContext _) => Grants = DomainCollections.FreezeList(Grants);
    }

    public sealed class TasksStatus
    {
        [JsonProperty("business_day")] public int BusinessDay { get; private set; }
        [JsonProperty("daily_points")] public int DailyPoints { get; private set; }
        [JsonProperty("opening_day")] public int OpeningDay { get; private set; }
        [JsonProperty("opening_end")] public DateTimeOffset OpeningEnd { get; private set; }
        [JsonProperty("opening_completed")] public int OpeningCompleted { get; private set; }
        [JsonProperty("daily_tasks")] public IReadOnlyList<TaskProgress> DailyTasks { get; private set; } = Array.Empty<TaskProgress>();
        [JsonProperty("daily_chests")] public IReadOnlyList<TaskProgress> DailyChests { get; private set; } = Array.Empty<TaskProgress>();
        [JsonProperty("opening_tasks")] public IReadOnlyList<TaskProgress> OpeningTasks { get; private set; } = Array.Empty<TaskProgress>();
        [JsonProperty("opening_milestones")] public IReadOnlyList<TaskProgress> OpeningMilestones { get; private set; } = Array.Empty<TaskProgress>();
        [JsonProperty("achievements")] public IReadOnlyList<TaskProgress> Achievements { get; private set; } = Array.Empty<TaskProgress>();
        [JsonProperty("red_points")] public RedPointStatus RedPoints { get; private set; }

        [OnDeserialized]
        private void Freeze(StreamingContext _)
        {
            DailyTasks = DomainCollections.FreezeList(DailyTasks);
            DailyChests = DomainCollections.FreezeList(DailyChests);
            OpeningTasks = DomainCollections.FreezeList(OpeningTasks);
            OpeningMilestones = DomainCollections.FreezeList(OpeningMilestones);
            Achievements = DomainCollections.FreezeList(Achievements);
        }
    }

    public sealed class TaskClaim
    {
        [JsonProperty("scope")] public string Scope { get; private set; }
        [JsonProperty("key")] public string Key { get; private set; }
        [JsonProperty("day")] public int? Day { get; private set; }
        [JsonProperty("already_claimed")] public bool AlreadyClaimed { get; private set; }
        [JsonProperty("grants")] public IReadOnlyList<AssetAmount> Grants { get; private set; } = Array.Empty<AssetAmount>();
        [JsonProperty("claims")] public IReadOnlyList<string> Claims { get; private set; } = Array.Empty<string>();

        [OnDeserialized]
        private void Freeze(StreamingContext _)
        {
            Grants = DomainCollections.FreezeList(Grants);
            Claims = DomainCollections.FreezeList(Claims);
        }
    }

    public sealed class RedPointStatus
    {
        [JsonProperty("version")] public long Version { get; private set; }
        [JsonProperty("groups")] public IReadOnlyList<RedPointGroup> Groups { get; private set; } = Array.Empty<RedPointGroup>();

        [OnDeserialized]
        private void Freeze(StreamingContext _) => Groups = DomainCollections.FreezeList(Groups);
    }

    public sealed class RedPointGroup
    {
        [JsonProperty("id")] public string Id { get; private set; }
        [JsonProperty("count")] public int Count { get; private set; }
        [JsonProperty("children")] public IReadOnlyList<RedPointCount> Children { get; private set; } = Array.Empty<RedPointCount>();

        [OnDeserialized]
        private void Freeze(StreamingContext _) => Children = DomainCollections.FreezeList(Children);
    }

    public sealed class RedPointCount
    {
        [JsonProperty("key")] public string Key { get; private set; }
        [JsonProperty("count")] public int Count { get; private set; }
    }
}
