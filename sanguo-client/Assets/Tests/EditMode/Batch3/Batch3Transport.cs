using System;
using System.Collections.Generic;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using NUnit.Framework;
using Sanguo.Network;

namespace Sanguo.Tests.Batch3
{
    internal sealed class Batch3Transport : IGameHttpTransport
    {
        private readonly Queue<Func<Task<GameHttpResponse>>> _responses = new Queue<Func<Task<GameHttpResponse>>>();
        public List<GameHttpRequest> Requests { get; } = new List<GameHttpRequest>();

        public void Queue(string data) => Queue(() => Task.FromResult(Response(data)));

        public void Queue(Func<Task<GameHttpResponse>> response) => _responses.Enqueue(response);

        public Task<GameHttpResponse> SendAsync(GameHttpRequest request, CancellationToken cancellationToken)
        {
            Requests.Add(request);
            return _responses.Dequeue()();
        }

        public static GameHttpResponse Response(string data) =>
            new GameHttpResponse(200, "{\"code\":0,\"msg\":\"ok\",\"server_time\":1796180000000,\"data\":" + data + "}");

        public void Check(int index, string route, string body)
        {
            GameHttpRequest request = Requests[index];
            Assert.That(request.Uri.AbsolutePath, Is.EqualTo("/api/game/v1/" + route));
            JToken expected = JToken.Parse(body);
            JToken actual = JToken.Parse(Encoding.UTF8.GetString(request.Body.ToArray()));
            Assert.That(JToken.DeepEquals(expected, actual), Is.True, actual.ToString());
        }
    }
}
