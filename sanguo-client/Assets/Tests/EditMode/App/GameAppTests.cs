using System;
using System.Collections.Generic;
using System.IO;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using NUnit.Framework;
using Sanguo.App;
using Sanguo.BattlePlayer;
using Sanguo.Config;
using Sanguo.Core;
using Sanguo.Domains.LiveOps.Chat;
using Sanguo.Domains.LiveOps.Tasks;
using Sanguo.Network;
using UnityEditor;
using UnityEditor.Build;
using UnityEngine;

namespace Sanguo.Tests.App
{
    public sealed class GameAppTests
    {
        private const string Role = "{\"server_id\":1001,\"origin_server_id\":1001,\"role_id\":701234567890123456,\"nickname\":\"角色甲\",\"level\":23}";
        private const string TaskStatus = "{\"business_day\":20261202,\"daily_chests\":null,\"red_points\":{\"version\":1,\"groups\":[{\"id\":\"daily\",\"count\":1,\"children\":[{\"key\":\"daily_chests\",\"count\":1}]}]}}";
        private const string GameplayReplay = "{\"tick_rate_hz\":10,\"total_ticks\":10,\"events\":[],\"final_units\":[]}";
        private ConfigRepository _config;

        [OneTimeSetUp]
        public void LoadConfiguration()
        {
            var source = new DirectoryConfigSource(Path.Combine(Application.dataPath, "Configs"));
            _config = Task.Run(() => ConfigRepository.LoadAsync(source)).GetAwaiter().GetResult();
        }

        [Test]
        public void MobileSettingsPermitBothLandscapeDirectionsWithIl2Cpp()
        {
            Assert.That((int)PlayerSettings.defaultInterfaceOrientation, Is.EqualTo(4));
            Assert.That(PlayerSettings.allowedAutorotateToPortrait, Is.False);
            Assert.That(PlayerSettings.allowedAutorotateToPortraitUpsideDown, Is.False);
            Assert.That(PlayerSettings.allowedAutorotateToLandscapeLeft, Is.True);
            Assert.That(PlayerSettings.allowedAutorotateToLandscapeRight, Is.True);
            Assert.That(PlayerSettings.defaultScreenWidth, Is.EqualTo(1920));
            Assert.That(PlayerSettings.defaultScreenHeight, Is.EqualTo(1080));
            Assert.That(PlayerSettings.GetScriptingBackend(NamedBuildTarget.Android), Is.EqualTo(ScriptingImplementation.IL2CPP));
            Assert.That(PlayerSettings.GetScriptingBackend(NamedBuildTarget.iOS), Is.EqualTo(ScriptingImplementation.IL2CPP));
        }

        [Test]
        public async Task LoginSelectionHydratesRoleAndResumeRestoresStreamAndClock()
        {
            var socket = new PushFixture();
            var transport = new HttpFixture();
            var clock = new ServerClock(() => 0, () => 0);
            using var app = new GameApp(GameEnvironment.Dev, _config, transport, socket, clock, new RequestIdGenerator("app"));
            var login = await app.Account.LoginAsync("test-credential");
            Assert.That(login.Roles, Is.Empty);
            var created = await app.Account.CreateRoleAsync("test-credential", 1001, "角色甲", "create-1");
            Assert.That(created.RoleId, Is.EqualTo(701234567890123456L));
            var selected = await app.Account.SelectRoleAsync("test-credential", 1001);
            Assert.That(selected.Role.RoleId, Is.EqualTo(created.RoleId));
            Assert.That(app.Account.Store.Snapshot.Status.Stamina, Is.EqualTo(95L));
            Assert.That(clock.IsCalibrated, Is.True);
            Assert.That(socket.Token, Is.EqualTo("gs1.app"));
            Assert.That(app.RedPoints.GetCount("daily.daily_chests"), Is.EqualTo(1));
            Assert.That(app.RedPoints.GetCount(RedPointStore.ActivityKey), Is.EqualTo(2));

            await app.Arena.PracticeAsync("practice-1");
            Assert.That(app.Replay.State, Is.EqualTo(BattlePlaybackState.Ready));
            app.Replay.Play();
            app.Tick(0.1);
            Assert.That(app.Replay.ElapsedSeconds, Is.EqualTo(0.1).Within(1e-7));

            app.Lifecycle.SetPaused(true);
            Assert.That(app.Stream.IsConnected, Is.False);
            app.Tick(1);
            Assert.That(app.Replay.ElapsedSeconds, Is.EqualTo(0.1).Within(1e-7));
            app.Lifecycle.SetPaused(false);
            Assert.That(app.Stream.IsConnected, Is.True);
            Assert.That(socket.Starts, Is.EqualTo(2));
            Assert.That(transport.StatusReads, Is.EqualTo(2));

            transport.ExpireSession = true;
            int expired = 0;
            app.SessionExpired += () => expired++;
            try
            {
                await app.Account.RefreshAsync();
                Assert.Fail("会话已过期，预期业务错误 40101。");
            }
            catch (GameApiException error)
            {
                Assert.That(error.Code, Is.EqualTo(40101));
            }
            Assert.That(expired, Is.EqualTo(1));
            Assert.That(app.Account.Store.Snapshot.Session, Is.Null);
            Assert.That(app.RedPoints.GetCount("daily.daily_chests"), Is.Zero);
            Assert.That(app.RedPoints.GetCount(RedPointStore.ActivityKey), Is.Zero);
            Assert.That(app.Replay.State, Is.EqualTo(BattlePlaybackState.Empty));
            Assert.That(app.Stream.IsConnected, Is.False);
        }

        [Test]
        public async Task ChatHistorySendPushContactsAppealAndMarqueeUseTheSameRoleSession()
        {
            var stream = new PushFixture();
            var http = new HttpFixture();
            using var app = new GameApp(GameEnvironment.Dev, _config, http, stream);
            await app.Account.SelectRoleAsync("test-credential", 1001);

            var world = new ChatThread(ChatChannel.World);
            var sent = await app.Chat.SendAsync(world, "  你好  ", "chat-1");
            Assert.That(sent.MessageId, Is.EqualTo(9007199254740999L));
            stream.Receive(HttpFixture.WorldMessage);
            Assert.That(app.Chat.Store.GetThread(world).Messages.Count, Is.EqualTo(1));

            var whisper = new ChatThread(ChatChannel.Whisper, 800000000000000005L);
            var history = await app.Chat.HistoryAsync(whisper, 9007199254740999L);
            Assert.That(app.Chat.Store.GetThread(whisper).Next, Is.EqualTo(9007199254740990L));
            Assert.That(app.Chat.Store.GetThread(whisper).HistoryPage, Is.SameAs(history));
            foreach (ContactAction action in Enum.GetValues(typeof(ContactAction)))
                await app.Chat.EditContactAsync(action, whisper.PeerRoleId.Value, "contact-" + (int)action);
            Assert.That((await app.Chat.ContactsAsync()).Contacts, Is.Empty);
            Assert.That(app.Chat.Store.Contacts, Is.Empty);
            Assert.That((await app.Chat.AppealAsync(sent.MessageId, "appeal-1")).Status, Is.EqualTo("appealed"));

            stream.Receive("{\"message_id\":\"9007199254741001\",\"channel\":\"system\",\"text\":\"公告\",\"notice\":{\"kind\":\"recruit_red\",\"subject\":\"one\",\"display_seconds\":2}}");
            stream.Receive("{\"message_id\":\"9007199254741002\",\"channel\":\"system\",\"text\":\"重复主题\",\"notice\":{\"kind\":\"recruit_red\",\"subject\":\"one\",\"display_seconds\":2}}");
            app.Tick(0);
            Assert.That(app.Marquee.Current.Text, Is.EqualTo("公告"));
            Assert.That(app.Chat.Store.GetThread(new ChatThread(ChatChannel.System)).Messages.Count, Is.EqualTo(2));
            app.Tick(2);
            Assert.That(app.Marquee.Current, Is.Null);
            app.SetNoticesEnabled(false);
            Assert.That(stream.LastUri.Query, Is.EqualTo("?notices=0"));
        }

        [Test]
        public async Task TaskClaimUsesMinimalFieldsAndRedPointEventsTrackChanges()
        {
            var transport = new HttpFixture();
            using var app = new GameApp(GameEnvironment.Dev, _config, transport, new PushFixture());
            await app.Account.SelectRoleAsync("test-credential", 1001);
            var changes = new List<(string, int)>();
            app.RedPoints.CountChanged += (key, count) => changes.Add((key, count));

            try
            {
                await app.Tasks.ClaimAsync(TaskRewardScope.DailyChest, "20", "bad-day", -1);
                Assert.Fail("负数日期应在发送前拒绝。");
            }
            catch (ArgumentOutOfRangeException)
            {
                Assert.That(transport.ClaimCalls, Is.Zero);
            }
            var receipt = await app.Tasks.ClaimAsync(TaskRewardScope.DailyChest, "20", "task-1", 20261202);
            Assert.That(receipt.Grants[0].Quantity, Is.EqualTo(50L));
            Assert.That(app.Tasks.Store.Snapshot.RefreshPending, Is.False);
            Assert.That(changes, Does.Contain(("daily.daily_chests", 0)));
            await app.Tasks.RefreshRedPointsAsync();
            Assert.That(app.RedPoints.GetCount("daily"), Is.Zero);
            Assert.That(app.RedPoints.GetCount(RedPointStore.ActivityKey), Is.EqualTo(2));
        }

        private sealed class HttpFixture : IGameHttpTransport
        {
            internal const string WorldMessage = "{\"message_id\":\"9007199254740999\",\"channel\":\"world\",\"text\":\"你好\"}";
            internal bool ExpireSession;
            internal int StatusReads;
            internal int ClaimCalls;
            private bool _claimed;

            public Task<GameHttpResponse> SendAsync(GameHttpRequest request, CancellationToken token)
            {
                token.ThrowIfCancellationRequested();
                var body = JObject.Parse(Encoding.UTF8.GetString(request.Body.ToArray()));
                string route = request.Uri.AbsolutePath.Substring(GameHttpClient.ApiPrefix.Length);
                Assert.That(request.AccessToken, Is.EqualTo(route.StartsWith("account.role.", StringComparison.Ordinal) ||
                    route == "account.login" ? null : "gs1.app"));
                string data;
                switch (route)
                {
                    case "account.login":
                        data = "{\"servers\":null,\"roles\":[]}";
                        break;
                    case "account.role.create":
                        data = Role;
                        break;
                    case "account.role.select":
                        data = "{\"role\":" + Role + ",\"token\":\"gs1.app\",\"expires_at\":\"2026-12-03T00:00:00Z\"}";
                        break;
                    case "account.status":
                        StatusReads++;
                        if (ExpireSession)
                            return Task.FromResult(new GameHttpResponse(401, "{\"code\":40101,\"server_time\":1796180000000}"));
                        data = Role.TrimEnd('}') + ",\"stamina\":95,\"stamina_cap\":120}";
                        break;
                    case "arena.practice":
                        data = "{\"practice\":true,\"replay\":" + GameplayReplay + "}";
                        break;
                    case "activity.command":
                        Assert.That((string)body["action"], Is.EqualTo("list"));
                        data = "{\"activities\":[],\"claimable_count\":2}";
                        break;
                    case "liveops.tasks.status":
                        data = _claimed ? TaskStatus.Replace("\"count\":1", "\"count\":0") : TaskStatus;
                        break;
                    case "liveops.redpoints.status":
                        Assert.That(body.Count, Is.Zero);
                        data = "{\"version\":2,\"groups\":null}";
                        break;
                    case "liveops.tasks.claim":
                        ClaimCalls++;
                        Assert.That(JToken.DeepEquals(body, JObject.Parse("{\"scope\":\"daily_chest\",\"key\":\"20\",\"request_id\":\"task-1\",\"day\":20261202}")), Is.True);
                        _claimed = true;
                        data = "{\"scope\":\"daily_chest\",\"key\":\"20\",\"day\":20261202,\"grants\":[{\"item_id\":\"gold\",\"quantity\":50}]}";
                        break;
                    case "liveops.chat":
                        data = ChatResponse(body);
                        break;
                    default:
                        throw new AssertionException("意外的 Mock 请求 " + route);
                }
                return Task.FromResult(new GameHttpResponse(200, "{\"code\":0,\"server_time\":1796180000000,\"data\":" + data + "}"));
            }

            private static string ChatResponse(JObject body)
            {
                switch ((string)body["action"])
                {
                    case "send":
                        Assert.That(JToken.DeepEquals(body, JObject.Parse("{\"action\":\"send\",\"request_id\":\"chat-1\",\"channel\":\"world\",\"text\":\"你好\"}")), Is.True);
                        return "{\"message\":" + WorldMessage + "}";
                    case "history":
                        Assert.That(body["before"].Type, Is.EqualTo(JTokenType.String));
                        Assert.That((string)body["peer_role_id"], Is.EqualTo("800000000000000005"));
                        return "{\"messages\":null,\"next\":\"9007199254740990\"}";
                    case "contacts":
                        Assert.That(body.Count, Is.EqualTo(1));
                        return "{}";
                    case "appeal":
                        Assert.That((string)body["message_id"], Is.EqualTo("9007199254740999"));
                        return "{\"status\":\"appealed\"}";
                    default:
                        Assert.That((string)body["peer_role_id"], Is.EqualTo("800000000000000005"));
                        Assert.That(body.Count, Is.EqualTo(3));
                        return "{\"contacts\":[{\"peer_role_id\":\"800000000000000005\",\"friend\":false}]}";
                }
            }
        }

        private sealed class PushFixture : IGameStreamTransport
        {
            internal string Token;
            internal Uri LastUri;
            internal Action<string> Receive;
            internal int Starts;

            public Task RunAsync(Uri uri, string accessToken, Action connected, Action<string> message, CancellationToken token)
            {
                Starts++;
                LastUri = uri;
                Token = accessToken;
                Receive = message;
                connected();
                return Task.Delay(Timeout.Infinite, token);
            }
        }
    }
}
