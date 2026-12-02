using System;
using System.Collections.Generic;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json;
using NUnit.Framework;
using Sanguo.Core;
using Sanguo.Network;

namespace Sanguo.Tests.Foundation
{
    internal sealed class MockHttpTransport : IGameHttpTransport
    {
        internal readonly List<GameHttpRequest> Requests = new List<GameHttpRequest>();
        internal Func<int, GameHttpResponse> Handle;

        public Task<GameHttpResponse> SendAsync(GameHttpRequest request, CancellationToken token)
        {
            token.ThrowIfCancellationRequested();
            Requests.Add(request);
            return Task.FromResult(Handle(Requests.Count));
        }
    }

    public sealed class NetworkTests
    {
        private sealed class ProtocolData
        {
            [JsonProperty("number"), JsonConverter(typeof(Int64StringConverter))]
            public long Number { get; private set; }

            [JsonProperty("items")] public IReadOnlyList<int> Items { get; private set; }
            [JsonProperty("results")] public List<int> Results { get; private set; }
            [JsonProperty("dictionary")] public Dictionary<string, long> Dictionary { get; private set; }
        }

        [Test]
        public void ProtocolUsesExplicitInt64StringAndNormalizesNullAndAbsentCollections()
        {
            var data = JsonConvert.DeserializeObject<ProtocolData>(
                "{\"number\":\"9223372036854775807\",\"items\":null,\"dictionary\":{\"gold\":100}}", JsonProtocol.Settings);
            Assert.That(data.Number, Is.EqualTo(long.MaxValue));
            Assert.That(data.Items, Is.Empty);
            Assert.That(data.Results, Is.Empty);
            Assert.That(data.Dictionary["gold"], Is.EqualTo(100L));
            Assert.That(JsonConvert.SerializeObject(data, JsonProtocol.Settings), Does.Contain("\"9223372036854775807\""));
            Assert.Throws<JsonSerializationException>(() =>
                JsonConvert.DeserializeObject<ProtocolData>("{\"number\":123}", JsonProtocol.Settings));
        }

        [Test]
        public void RetryReusesOriginalBodyAndEnvelopeCalibratesClock()
        {
            var mock = new MockHttpTransport();
            mock.Handle = call =>
            {
                if (call == 1) throw new GameTransportException("connection reset after sending");
                return new GameHttpResponse(200,
                    "{\"code\":0,\"msg\":\"ok\",\"server_time\":1796180000000,\"data\":{\"number\":\"4242\"}}");
            };
            var clock = new ServerClock(() => 0, () => 10);
            var http = new GameHttpClient(GameEnvironment.Dev, clock, mock, new RequestIdGenerator("retry"));
            http.AccessToken = "test-token";
            var request = new { request_id = http.NewRequestId() };
            var result = Task.Run(() => http.PostAsync<ProtocolData>("account.stamina.buy", request))
                .GetAwaiter().GetResult();
            Assert.That(result.Number, Is.EqualTo(4242));
            Assert.That(clock.UnixTimeMilliseconds, Is.EqualTo(1796180000000L));
            Assert.That(mock.Requests.Count, Is.EqualTo(2));
            Assert.That(mock.Requests[1].Uri.AbsolutePath, Is.EqualTo("/api/game/v1/account.stamina.buy"));
            Assert.That(mock.Requests[1].AccessToken, Is.EqualTo("test-token"));
            CollectionAssert.AreEqual(mock.Requests[0].Body.ToArray(), mock.Requests[1].Body.ToArray());
            Assert.That(Encoding.UTF8.GetString(mock.Requests[1].Body.ToArray()),
                Is.EqualTo("{\"request_id\":\"retry-0000000000000001\"}"));
        }

        [TestCase(401, 40101, GameApiFailure.TokenExpired)]
        [TestCase(409, 40902, GameApiFailure.MergeMaintenance)]
        [TestCase(409, 48004, GameApiFailure.Conflict)]
        [TestCase(429, 46009, GameApiFailure.RateLimited)]
        [TestCase(503, 50391, GameApiFailure.Maintenance)]
        public void ErrorStatusMapsWithoutDroppingDomainCode(int status, int code, GameApiFailure failure)
        {
            var mock = new MockHttpTransport
            {
                Handle = _ => new GameHttpResponse(status,
                    "{\"code\":" + code + ",\"msg\":\"test\",\"server_time\":1796180000000}")
            };
            var http = new GameHttpClient(GameEnvironment.Dev, new ServerClock(), mock, maxAttempts: 1);
            http.AccessToken = "test-token";
            int expired = 0;
            http.TokenExpired += () => expired++;
            var error = Assert.ThrowsAsync<GameApiException>(async () =>
                await http.PostAsync<ProtocolData>("account.status", new {}));
            Assert.That(error.Code, Is.EqualTo(code));
            Assert.That(error.Kind, Is.EqualTo(failure));
            Assert.That(expired, Is.EqualTo(code == 40101 ? 1 : 0));
        }

        [Test]
        public void OversizedRequestsAndUnidentifiedWritesAreNotRetried()
        {
            var mock = new MockHttpTransport { Handle = _ => throw new GameTransportException("timeout") };
            var http = new GameHttpClient(GameEnvironment.Dev, new ServerClock(), mock);
            var overLimit = Assert.ThrowsAsync<GameApiException>(async () =>
                await http.PostAsync<ProtocolData>("account.login", new { value = new string('汉', 23000) }));
            Assert.That(overLimit.Code, Is.EqualTo(41301));
            Assert.That(mock.Requests, Is.Empty);
            Assert.ThrowsAsync<GameTransportException>(async () =>
                await http.PostAsync<ProtocolData>("account.login", new { test = true }));
            Assert.That(mock.Requests.Count, Is.EqualTo(1));
        }

        private sealed class StreamMock : IGameStreamTransport
        {
            public Uri Endpoint;
            public string AccessToken;
            public Action<string> Receive;

            public Task RunAsync(Uri uri, string accessToken, Action connected, Action<string> message, CancellationToken token)
            {
                Endpoint = uri;
                AccessToken = accessToken;
                Receive = message;
                connected();
                return Task.Delay(Timeout.Infinite, token);
            }
        }

        [Test]
        public void StreamSplitsNoticeAndChatAndDeduplicatesAcrossReconnect()
        {
            const string chat = "{\"message_id\":\"9007199254740999\",\"channel\":\"world\",\"text\":\"hi\"}";
            const string notice = "{\"message_id\":\"9007199254741000\",\"channel\":\"system\",\"notice\":{\"kind\":\"recruit_red\",\"display_seconds\":5}}";
            var mock = new StreamMock();
            using var stream = new GameStreamClient(GameEnvironment.Dev, mock, 2);
            int chats = 0;
            int notices = 0;
            stream.ChatReceived += message =>
            {
                Assert.That(message.MessageId, Is.EqualTo(9007199254740999L));
                chats++;
            };
            stream.NoticeReceived += message =>
            {
                Assert.That(message.Notice.DisplaySeconds, Is.EqualTo(5));
                notices++;
            };
            stream.Start("stream-token");
            Assert.That(mock.Endpoint.AbsolutePath, Is.EqualTo("/api/game/v1/liveops.stream"));
            Assert.That(mock.AccessToken, Is.EqualTo("stream-token"));
            mock.Receive(chat);
            mock.Receive(chat);
            mock.Receive(notice);
            stream.Stop();
            stream.Start("stream-token", false);
            Assert.That(mock.Endpoint.Query, Is.EqualTo("?notices=0"));
            mock.Receive(chat);
            mock.Receive(notice);
            Assert.That(chats, Is.EqualTo(1));
            Assert.That(notices, Is.EqualTo(1));
        }
    }
}
