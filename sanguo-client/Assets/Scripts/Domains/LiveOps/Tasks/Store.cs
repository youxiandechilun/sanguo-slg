using System;
using System.Collections.Generic;
using System.Collections.ObjectModel;

namespace Sanguo.Domains.LiveOps.Tasks
{
    public sealed class TasksSnapshot
    {
        internal TasksSnapshot(TasksStatus status, TaskClaim lastClaim, bool refreshPending)
        {
            Status = status;
            LastClaim = lastClaim;
            RefreshPending = refreshPending;
        }

        public TasksStatus Status { get; }
        public TaskClaim LastClaim { get; }
        public bool RefreshPending { get; }
    }

    public sealed class TasksStore
    {
        public TasksSnapshot Snapshot { get; private set; } = new TasksSnapshot(null, null, false);
        public event Action<TasksSnapshot> Changed;

        internal void Publish(TasksStatus status, TaskClaim claim, bool refreshPending)
        {
            Snapshot = new TasksSnapshot(status, claim, refreshPending);
            Changed?.Invoke(Snapshot);
        }
    }

    public sealed class RedPointStore
    {
        public const string ActivityKey = "activity.claimable";

        private Dictionary<string, int> _counts = new Dictionary<string, int>(StringComparer.Ordinal);
        private RedPointStatus _server;
        private int _activities;

        public IReadOnlyDictionary<string, int> Snapshot { get; private set; } =
            new ReadOnlyDictionary<string, int>(new Dictionary<string, int>());
        public event Action<string, int> CountChanged;

        public int GetCount(string key) => _counts.TryGetValue(key, out int count) ? count : 0;

        internal void Apply(RedPointStatus snapshot)
        {
            if (snapshot == null || (_server != null && snapshot.Version < _server.Version))
                return;
            _server = snapshot;
            Update();
        }

        public void SetActivityClaimable(int count)
        {
            if (_activities == count) return;
            _activities = count;
            Update();
        }

        internal void Reset()
        {
            _server = null;
            _activities = 0;
            Update();
        }

        private void Update()
        {
            var current = new Dictionary<string, int>(StringComparer.Ordinal);
            if (_server != null)
            {
                foreach (var group in _server.Groups)
                {
                    current[group.Id] = group.Count;
                    foreach (var child in group.Children)
                        current[group.Id + "." + child.Key] = child.Count;
                }
            }
            current[ActivityKey] = _activities;
            var previous = _counts;
            _counts = current;
            Snapshot = new ReadOnlyDictionary<string, int>(current);
            foreach (var item in current)
            {
                previous.TryGetValue(item.Key, out int oldCount);
                if (oldCount != item.Value)
                    CountChanged?.Invoke(item.Key, item.Value);
            }
            foreach (var item in previous)
            {
                if (item.Value != 0 && !current.ContainsKey(item.Key))
                    CountChanged?.Invoke(item.Key, 0);
            }
        }
    }
}
