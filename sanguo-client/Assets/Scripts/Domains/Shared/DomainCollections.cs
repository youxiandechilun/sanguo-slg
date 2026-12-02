using System;
using System.Collections.Generic;
using System.Collections.ObjectModel;
using System.Linq;

namespace Sanguo.Domains.Shared
{
    public static class DomainCollections
    {
        private static class EmptyCache<T>
        {
            public static readonly IReadOnlyDictionary<string, T> Value =
                new ReadOnlyDictionary<string, T>(new Dictionary<string, T>(StringComparer.Ordinal));
        }

        public static IReadOnlyDictionary<string, T> EmptyMap<T>() => EmptyCache<T>.Value;

        public static IReadOnlyList<T> FreezeList<T>(IEnumerable<T> source)
        {
            if (source == null) return Array.Empty<T>();
            var copy = source.ToArray();
            return copy.Length == 0 ? Array.Empty<T>() : Array.AsReadOnly(copy);
        }

        public static IReadOnlyDictionary<string, T> FreezeMap<T>(IReadOnlyDictionary<string, T> source)
        {
            if (source == null || source.Count == 0) return EmptyMap<T>();
            var copy = new Dictionary<string, T>(source.Count, StringComparer.Ordinal);
            foreach (var entry in source) copy.Add(entry.Key, entry.Value);
            return new ReadOnlyDictionary<string, T>(copy);
        }
    }
}
