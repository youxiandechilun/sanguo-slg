using System;
using System.Collections.Generic;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Activity
{
    public sealed class ActivitySnapshot
    {
        internal ActivitySnapshot(IReadOnlyList<ActivityEntry> activities, int claimableCount, ActivityReceipt lastReceipt,
            int businessDay, bool requiresRefresh)
        {
            Activities = activities;
            ClaimableCount = claimableCount;
            LastReceipt = lastReceipt;
            BusinessDay = businessDay;
            RequiresRefresh = requiresRefresh;
        }

        public IReadOnlyList<ActivityEntry> Activities { get; }
        public int ClaimableCount { get; }
        public ActivityReceipt LastReceipt { get; }
        public int BusinessDay { get; }
        public bool RequiresRefresh { get; }

        public ActivityEntry Find(string activityId)
        {
            for (var i = 0; i < Activities.Count; i++)
                if (Activities[i].Id == activityId) return Activities[i];
            return null;
        }
    }

    public sealed class ActivityStore
    {
        private static readonly ActivitySnapshot Empty =
            new ActivitySnapshot(Array.Empty<ActivityEntry>(), 0, null, 0, true);

        public ActivitySnapshot Snapshot { get; private set; } = Empty;
        public event Action<ActivitySnapshot> Changed;
        public event Action<int> ClaimableCountChanged;

        internal void SetList(ActivityList list, int businessDay) =>
            Set(new ActivitySnapshot(list.Activities, list.ClaimableCount, Snapshot.LastReceipt, businessDay, false));

        internal void SetWriteReceipt(ActivityReceipt receipt) =>
            Set(new ActivitySnapshot(Snapshot.Activities, Snapshot.ClaimableCount, receipt, Snapshot.BusinessDay, true));

        internal void SetHeartbeat(ActivityReceipt<ActivityHeartbeat> receipt, int businessDay)
        {
            var previous = Snapshot;
            var activities = previous.Activities;
            var claimableCount = previous.ClaimableCount;
            if (previous.BusinessDay == businessDay)
            {
                for (var i = 0; i < activities.Count; i++)
                {
                    var entry = activities[i];
                    if (entry.Id != receipt.ActivityId || entry.Window.Key != receipt.CycleKey ||
                        entry.Details is not OnlineRewardDetails online || receipt.Data.Seconds < online.Seconds)
                        continue;

                    var updated = entry.WithOnlineProgress(receipt.Data.Seconds);
                    if (ReferenceEquals(updated, entry)) break;

                    var copy = new ActivityEntry[activities.Count];
                    for (var j = 0; j < activities.Count; j++) copy[j] = j == i ? updated : activities[j];
                    activities = Array.AsReadOnly(copy);
                    claimableCount += updated.ClaimableCount - entry.ClaimableCount;
                    break;
                }
            }

            Set(new ActivitySnapshot(activities, claimableCount, receipt, previous.BusinessDay,
                previous.RequiresRefresh || receipt.Data.CreditedSeconds > 0));
        }

        internal void Reset() => Set(Empty);

        private void Set(ActivitySnapshot snapshot)
        {
            var previousCount = Snapshot.ClaimableCount;
            Snapshot = snapshot;
            Changed?.Invoke(snapshot);
            if (previousCount != snapshot.ClaimableCount) ClaimableCountChanged?.Invoke(snapshot.ClaimableCount);
        }
    }
}
