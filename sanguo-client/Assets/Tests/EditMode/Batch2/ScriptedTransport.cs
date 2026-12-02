using System.Collections.Generic;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using NUnit.Framework;
using Sanguo.Core;
using Sanguo.Network;

namespace Sanguo.Tests.Batch2
{
    internal sealed class ScriptedTransport : IGameHttpTransport
    {
        internal const long ServerTime = 1796200000000;
        private readonly Queue<Step> _steps = new Queue<Step>();

        public GameHttpClient CreateClient(ServerClock clock = null, string token = "gs1.mock")
        {
            var http = new GameHttpClient(GameEnvironment.Dev, clock ?? new ServerClock(), this, maxAttempts: 1);
            http.AccessToken = token;
            return http;
        }

        public void Expect(string route, string expectedBody, string data, string expectedToken = "gs1.mock")
        {
            var response = new GameHttpResponse(200, "{\"code\":0,\"server_time\":" + ServerTime +
                (data == null ? "" : ",\"data\":" + data) + "}");
            _steps.Enqueue(new Step(route, expectedBody, expectedToken, Task.FromResult(response)));
        }

        public void ExpectPending(string route, string expectedBody, Task<GameHttpResponse> response,
            string expectedToken = "gs1.mock") =>
            _steps.Enqueue(new Step(route, expectedBody, expectedToken, response));

        public void VerifyComplete() => Assert.That(_steps.Count, Is.Zero, "还有尚未调用的路由。");

        public Task<GameHttpResponse> SendAsync(GameHttpRequest request, CancellationToken cancellationToken)
        {
            Assert.That(_steps.Count, Is.GreaterThan(0), "收到未预期的请求。");
            var step = _steps.Dequeue();
            Assert.That(request.Uri.AbsolutePath, Is.EqualTo("/api/game/v1/" + step.Route));
            Assert.That(request.AccessToken, Is.EqualTo(step.Token));
            var actual = JToken.Parse(Encoding.UTF8.GetString(request.Body.ToArray()));
            var expected = JToken.Parse(step.Body);
            Assert.That(JToken.DeepEquals(actual, expected), Is.True,
                $"路由 {step.Route} 的请求字段或 JSON 类型不匹配。实际请求 {actual}");
            return step.Response;
        }

        private sealed class Step
        {
            public Step(string route, string body, string token, Task<GameHttpResponse> response)
            {
                Route = route;
                Body = body;
                Token = token;
                Response = response;
            }

            public string Route { get; }
            public string Body { get; }
            public string Token { get; }
            public Task<GameHttpResponse> Response { get; }
        }
    }
}
