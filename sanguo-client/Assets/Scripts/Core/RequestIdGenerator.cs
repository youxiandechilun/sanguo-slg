using System;
using System.Globalization;
using System.Threading;

namespace Sanguo.Core
{
    public sealed class RequestIdGenerator
    {
        private readonly string _sessionPrefix;
        private long _sequence;

        public RequestIdGenerator() : this(Guid.NewGuid().ToString("N"))
        {
        }

        public RequestIdGenerator(string sessionPrefix)
        {
            if (string.IsNullOrEmpty(sessionPrefix) || sessionPrefix.Length > 32)
                throw new ArgumentException("请求号前缀须为 1 至 32 个 ASCII 标识字符。", nameof(sessionPrefix));
            foreach (char c in sessionPrefix)
            {
                if (!((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
                    (c >= '0' && c <= '9') || c == '_' || c == '-' || c == ':' || c == '.'))
                    throw new ArgumentException("请求号前缀含不支持的字符。", nameof(sessionPrefix));
            }
            _sessionPrefix = sessionPrefix;
        }

        public string Next() => _sessionPrefix + "-" +
            Interlocked.Increment(ref _sequence).ToString("x16", CultureInfo.InvariantCulture);
    }
}
