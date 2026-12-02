using System;
using System.Collections.Generic;
using System.Collections.ObjectModel;
using Sanguo.Network;

namespace Sanguo.Domains.LiveOps.Chat
{
    public sealed class ChatThreadSnapshot
    {
        internal ChatThreadSnapshot(IReadOnlyList<GameStreamMessage> messages, ChatHistoryPage historyPage)
        {
            Messages = messages;
            HistoryPage = historyPage;
        }

        public IReadOnlyList<GameStreamMessage> Messages { get; }
        public ChatHistoryPage HistoryPage { get; }
        public long? Next => HistoryPage?.Next;
    }

    public sealed class ChatStore
    {
        private const int MaxMessages = 160;
        private const int MaxThreads = 40;

        private static readonly ChatThreadSnapshot Empty = new ChatThreadSnapshot(Array.Empty<GameStreamMessage>(), null);
        private readonly Dictionary<ChatThread, ChatThreadSnapshot> _threads = new Dictionary<ChatThread, ChatThreadSnapshot>();
        private readonly Queue<ChatThread> _threadOrder = new Queue<ChatThread>();

        public IReadOnlyDictionary<long, ChatContact> Contacts { get; private set; } =
            new ReadOnlyDictionary<long, ChatContact>(new Dictionary<long, ChatContact>());

        public ChatThreadSnapshot GetThread(ChatThread thread) => _threads.TryGetValue(thread, out var state) ? state : Empty;
        public event Action<ChatThread, ChatThreadSnapshot> ThreadChanged;
        public event Action<IReadOnlyDictionary<long, ChatContact>> ContactsChanged;
        public event Action Cleared;

        internal void Merge(ChatThread thread, IReadOnlyList<GameStreamMessage> messages, ChatHistoryPage page = null)
        {
            var old = GetThread(thread);
            var combined = new List<GameStreamMessage>(old.Messages.Count + messages.Count);
            var added = new HashSet<long>();
            foreach (var message in old.Messages)
            {
                added.Add(message.MessageId);
                combined.Add(message);
            }
            foreach (var message in messages)
            {
                if (added.Add(message.MessageId)) combined.Add(message);
            }
            if (page == null && combined.Count == old.Messages.Count) return;

            combined.Sort((left, right) => right.MessageId.CompareTo(left.MessageId));
            if (combined.Count > MaxMessages)
                combined.RemoveRange(MaxMessages, combined.Count - MaxMessages);

            if (!_threads.ContainsKey(thread))
            {
                if (_threadOrder.Count == MaxThreads)
                    _threads.Remove(_threadOrder.Dequeue());
                _threadOrder.Enqueue(thread);
            }
            var snapshot = new ChatThreadSnapshot(combined.AsReadOnly(), page ?? old.HistoryPage);
            _threads[thread] = snapshot;
            ThreadChanged?.Invoke(thread, snapshot);
        }

        internal void ApplyContacts(IReadOnlyList<ChatContact> contacts, bool replace, long? removedId = null)
        {
            var current = replace ? new Dictionary<long, ChatContact>() : new Dictionary<long, ChatContact>(Contacts);
            if (removedId.HasValue) current.Remove(removedId.Value);
            foreach (var contact in contacts)
            {
                if (contact.IsFriend || contact.Incoming || contact.Outgoing || contact.Blocked)
                    current[contact.PeerRoleId] = contact;
                else
                    current.Remove(contact.PeerRoleId);
            }

            Contacts = new ReadOnlyDictionary<long, ChatContact>(current);
            ContactsChanged?.Invoke(Contacts);
        }

        internal void Reset()
        {
            _threads.Clear();
            _threadOrder.Clear();
            ApplyContacts(Array.Empty<ChatContact>(), true);
            Cleared?.Invoke();
        }
    }
}
