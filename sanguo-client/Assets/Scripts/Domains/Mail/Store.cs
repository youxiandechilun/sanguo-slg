using System;
using System.Collections.Generic;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Mail
{
    public sealed class MailSnapshot
    {
        internal MailSnapshot(IReadOnlyList<MailLetter> letters, long next)
        {
            Letters = letters;
            Next = next;
        }

        public IReadOnlyList<MailLetter> Letters { get; }
        public long Next { get; }
    }

    public sealed class MailStore
    {
        private static readonly MailSnapshot Empty = new MailSnapshot(Array.Empty<MailLetter>(), 0);
        private static readonly IComparer<long> NewestFirst = Comparer<long>.Create((left, right) => right.CompareTo(left));

        public MailSnapshot Snapshot { get; private set; } = Empty;
        public event Action<MailSnapshot> Changed;

        internal void SetPage(MailPage page, bool append) =>
            Set(new MailSnapshot(append ? Merge(page.Letters) : page.Letters, page.Next));

        internal void Upsert(MailLetter letter)
        {
            if (letter == null) return;
            Set(new MailSnapshot(Merge(new[] { letter }), Snapshot.Next));
        }

        internal void Reset() => Set(Empty);

        private IReadOnlyList<MailLetter> Merge(IReadOnlyList<MailLetter> letters)
        {
            var index = new SortedDictionary<long, MailLetter>(NewestFirst);
            foreach (var letter in Snapshot.Letters) index[letter.MailId] = letter;
            foreach (var letter in letters) index[letter.MailId] = letter;
            return DomainCollections.FreezeList(index.Values);
        }

        private void Set(MailSnapshot snapshot)
        {
            Snapshot = snapshot;
            Changed?.Invoke(snapshot);
        }
    }
}
