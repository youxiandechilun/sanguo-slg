using System;
using System.IO;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Newtonsoft.Json.Linq;
using NUnit.Framework;
using Sanguo.Config;
using Sanguo.Core;
using Sanguo.Network;
using UnityEngine;

namespace Sanguo.Tests.Batch4Sandboxes
{
    public abstract class SandboxFixture
    {
        protected const long Snowflake = 9007199254740993L;
        protected long Now;
        protected long Elapsed;
        protected ConfigRepository Configs;
        protected ServerClock Clock;
        protected ScriptedTransport Transport;
        protected GameHttpClient Http;

        [OneTimeSetUp]
        public void LoadConfigs()
        {
            var source = new DirectoryConfigSource(Path.Combine(Application.dataPath, "Configs"));
            Configs = Task.Run(() => ConfigRepository.LoadAsync(source)).GetAwaiter().GetResult();
        }

        [SetUp]
        public void CreateSession()
        {
            Now = new DateTimeOffset(2026, 12, 6, 21, 6, 0, TimeSpan.FromHours(8)).ToUnixTimeMilliseconds();
            Elapsed = 0;
            Clock = new ServerClock(() => Now, () => Elapsed);
            Transport = new ScriptedTransport();
            Http = new GameHttpClient(GameEnvironment.Dev, Clock, Transport);
            Http.AccessToken = "sandbox-token";
        }

        protected async Task AssertCommand<T>(string route, string request, string response, Func<Task<T>> command)
        {
            Transport.Reply = response;
            await command();
            Assert.That(Transport.LastRequest.Uri.AbsolutePath, Is.EqualTo("/api/game/v1/" + route));
            Assert.That(Transport.LastRequest.AccessToken, Is.EqualTo("sandbox-token"));
            var actual = JToken.Parse(Encoding.UTF8.GetString(Transport.LastRequest.Body.ToArray()));
            Assert.That(JToken.DeepEquals(actual, JToken.Parse(request)), Is.True, actual.ToString(Formatting.None));
        }

        protected sealed class ScriptedTransport : IGameHttpTransport
        {
            public string Reply { get; set; }
            public GameHttpRequest LastRequest { get; private set; }
            public string LastBody => Encoding.UTF8.GetString(LastRequest.Body.ToArray());
            public int Calls { get; private set; }

            public Task<GameHttpResponse> SendAsync(GameHttpRequest request, CancellationToken cancellationToken)
            {
                cancellationToken.ThrowIfCancellationRequested();
                Calls++;
                LastRequest = request;
                return Task.FromResult(new GameHttpResponse(200, "{\"code\":0,\"msg\":\"ok\",\"server_time\":0,\"data\":" + Reply + "}"));
            }
        }
    }
}
