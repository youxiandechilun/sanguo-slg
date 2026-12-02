using System;
using System.Globalization;

namespace Sanguo.Core
{
    public sealed class BigNumberFormatter
    {
        private long _lastValue;
        private string _lastText;

        public string Format(long value)
        {
            if (_lastText != null && value == _lastValue)
                return _lastText;

            Span<char> buffer = stackalloc char[32];
            TryFormat(value, buffer, out int written);
            _lastValue = value;
            return _lastText = new string(buffer.Slice(0, written));
        }

        public static bool TryFormat(long value, Span<char> destination, out int written)
        {
            written = 0;
            ulong absolute = value < 0 ? (ulong)(-(value + 1)) + 1 : (ulong)value;
            ulong unit = 1;
            string suffix = "";
            if (absolute >= 1_000_000_000_000)
            {
                unit = 1_000_000_000_000;
                suffix = "万亿";
            }
            else if (absolute >= 100_000_000)
            {
                unit = 100_000_000;
                suffix = "亿";
            }
            else if (absolute >= 10_000)
            {
                unit = 10_000;
                suffix = "万";
            }

            Span<char> buffer = stackalloc char[32];
            int offset = 0;
            if (value < 0)
                buffer[offset++] = '-';
            (absolute / unit).TryFormat(buffer.Slice(offset), out int digits, provider: CultureInfo.InvariantCulture);
            offset += digits;
            uint hundredths = (uint)((absolute % unit) * 100 / unit);
            if (hundredths != 0)
            {
                buffer[offset++] = '.';
                buffer[offset++] = (char)('0' + hundredths / 10);
                if (hundredths % 10 != 0)
                    buffer[offset++] = (char)('0' + hundredths % 10);
            }
            suffix.AsSpan().CopyTo(buffer.Slice(offset));
            offset += suffix.Length;
            if (!buffer.Slice(0, offset).TryCopyTo(destination))
                return false;
            written = offset;
            return true;
        }
    }
}
