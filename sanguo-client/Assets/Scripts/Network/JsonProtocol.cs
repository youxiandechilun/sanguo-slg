using System;
using System.Collections;
using System.Collections.Generic;
using System.Globalization;
using Newtonsoft.Json;
using Newtonsoft.Json.Linq;
using Newtonsoft.Json.Serialization;

namespace Sanguo.Network
{
    public static class JsonProtocol
    {
        public static JsonSerializerSettings Settings { get; } = new JsonSerializerSettings
        {
            ContractResolver = new CollectionContractResolver(),
            NullValueHandling = NullValueHandling.Ignore,
            ObjectCreationHandling = ObjectCreationHandling.Replace,
            DateParseHandling = DateParseHandling.None,
            Culture = CultureInfo.InvariantCulture,
            MaxDepth = 64
        };

        public static T ConvertData<T>(JToken value)
        {
            if (value != null && value.Type != JTokenType.Null)
                return value.ToObject<T>(JsonSerializer.Create(Settings));
            if (CollectionContractResolver.TryEmpty(typeof(T), out object empty))
                return (T)empty;
            return default;
        }

        private sealed class CollectionContractResolver : DefaultContractResolver
        {
            protected override JsonObjectContract CreateObjectContract(Type objectType)
            {
                var contract = base.CreateObjectContract(objectType);
                var collections = new List<JsonProperty>();
                foreach (var property in contract.Properties)
                {
                    if (property.Readable && property.Writable && !property.Ignored &&
                        TryEmpty(property.PropertyType, out _))
                    {
                        collections.Add(property);
                    }
                }

                if (collections.Count > 0)
                {
                    contract.OnDeserializedCallbacks.Add((value, _) =>
                    {
                        foreach (var property in collections)
                        {
                            if (property.ValueProvider.GetValue(value) == null &&
                                TryEmpty(property.PropertyType, out object empty))
                                property.ValueProvider.SetValue(value, empty);
                        }
                    });
                }
                return contract;
            }

            internal static bool TryEmpty(Type type, out object empty)
            {
                empty = null;
                if (type.IsArray && type.GetArrayRank() == 1 && type != typeof(byte[]))
                {
                    empty = Array.CreateInstance(type.GetElementType(), 0);
                    return true;
                }
                if (!type.IsGenericType)
                    return false;

                var definition = type.GetGenericTypeDefinition();
                var arguments = type.GetGenericArguments();
                if (definition == typeof(IReadOnlyList<>) || definition == typeof(IReadOnlyCollection<>) ||
                    definition == typeof(IEnumerable<>))
                {
                    empty = Array.CreateInstance(arguments[0], 0);
                    return true;
                }
                if (definition == typeof(IReadOnlyDictionary<,>) || definition == typeof(IDictionary<,>))
                    type = typeof(Dictionary<,>).MakeGenericType(arguments);
                else if (definition == typeof(IList<>) || definition == typeof(ICollection<>))
                    type = typeof(List<>).MakeGenericType(arguments);
                else if (definition != typeof(List<>) && definition != typeof(Dictionary<,>))
                    return false;

                empty = Activator.CreateInstance(type);
                return true;
            }
        }
    }

    public sealed class Int64StringConverter : JsonConverter
    {
        public override bool CanConvert(Type objectType) => objectType == typeof(long) || objectType == typeof(long?);

        public override object ReadJson(JsonReader reader, Type objectType, object existingValue, JsonSerializer serializer)
        {
            if (reader.TokenType == JsonToken.Null && objectType == typeof(long?))
                return null;
            if (reader.TokenType == JsonToken.String && reader.Value is string value &&
                long.TryParse(value, NumberStyles.AllowLeadingSign, CultureInfo.InvariantCulture, out long parsed))
                return parsed;
            throw new JsonSerializationException("字段须为十进制 int64 字符串。");
        }

        public override void WriteJson(JsonWriter writer, object value, JsonSerializer serializer)
        {
            if (value == null)
                writer.WriteNull();
            else
                writer.WriteValue(((long)value).ToString(CultureInfo.InvariantCulture));
        }
    }
}
