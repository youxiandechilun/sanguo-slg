using System;
using System.Collections;
using System.Globalization;
using System.IO;
using System.Threading.Tasks;
using NUnit.Framework;
using Sanguo.App;
using Sanguo.Domains.LiveOps.Chat;
using Sanguo.Network;
using Sanguo.UI;
using UnityEngine;
using UnityEngine.SceneManagement;
using UnityEngine.TestTools;
using UnityEngine.UIElements;

namespace Sanguo.Tests.Integration
{
    public sealed partial class FormalLoginSmokeTests
    {
        private const string LocalSeasonServer = "http://127.0.0.1:18084";

        [UnityTest]
        public IEnumerator FriendSparringUsesPublishedDefenseAndOpensTheFormalReport()
        {
            VisualElement root = null;
            yield return SignInPreparedRole("SANGUO_FRIEND_SPAR_FIXTURE", "http://127.0.0.1:18115", value => root = value);
            var app = LoginSessionState.App;
            long copper = app.Inventory.Store.Snapshot.QuantityOf("copper");
            long gold = app.Inventory.Store.Snapshot.QuantityOf("gold");

            Click(root, "chatOpenBtn");
            Click(root, "chatTabFriends");
            yield return WaitUntil(() => IsUsable(root, "chatContactsSparButton"), "已确认的正式好友未显示切磋入口");
            Click(root, "chatContactsSparButton");
            Assert.That(IsUsable(root, "chatContactsSparConfirm"), Is.True);
            Click(root, "chatContactsSparConfirm");
            yield return WaitUntil(() => IsUsable(root, "chatContactsSparReplay"), "正式切磋未返回可回放战报");
            Click(root, "chatContactsSparReplay");
            yield return WaitUntil(() => IsShown(root, "playbackPage"), "切磋回执未打开共用战斗回放");
            Assert.That(root.Q<Label>("playbackTitle").text, Is.EqualTo("好友切磋"));
            Assert.That(app.Replay.UnitCount, Is.EqualTo(7));
            app.Replay.Tick(app.Replay.DurationSeconds);
            yield return WaitUntil(() => IsUsable(root, "closeButton"), "好友切磋权威回放未到结算");
            Click(root, "closeButton");
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("copper"), Is.EqualTo(copper));
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("gold"), Is.EqualTo(gold));
        }

        [Serializable]
        private sealed class ChatFixture
        {
            public string game_url;
            public ChatFixturePlayer[] players;
        }

        [Serializable]
        private sealed class ChatFixturePlayer
        {
            public string account;
            public string password;
            public long origin_server_id;
        }

        [UnityTest]
        public IEnumerator WorldAndLegionChatUseFormalStreamAndRecoverMissedMessage()
        {
            string fixturePath = Environment.GetEnvironmentVariable("SANGUO_CHAT_DELIVERY_FIXTURE");
            if (Environment.GetEnvironmentVariable("SANGUO_API_BASE_URL") != LocalSeasonServer || string.IsNullOrEmpty(fixturePath))
                Assert.Ignore("聊天回归仅使用已显式提供夹具的本机隔离赛季服。");
            Assert.That(File.Exists(fixturePath), Is.True, "缺少隔离聊天夹具");
            var fixture = JsonUtility.FromJson<ChatFixture>(File.ReadAllText(fixturePath));
            Assert.That(fixture.game_url, Is.EqualTo(LocalSeasonServer));
            Assert.That(fixture.players, Has.Length.EqualTo(2));

            yield return SceneManager.LoadSceneAsync("Login");
            yield return WaitUntil(LoginUiReady, "聊天联测无法加载登录界面");
            var loginUi = UnityEngine.Object.FindFirstObjectByType<LoginSceneController>();
            var root = loginUi.GetComponent<UIDocument>().rootVisualElement;
            var first = fixture.players[0];
            Submit(root, first.account, first.password, false);
            yield return WaitUntil(() => loginUi.IsLoggedIn, "聊天联测角色登录失败");
            Assert.That(loginUi.SelectedServer.Id, Is.EqualTo(first.origin_server_id), "聊天联测必须选择夹具区服");
            Click(root, "btnEnterGame");
            yield return WaitUntil(() => SceneManager.GetActiveScene().name == "MainCity", "聊天联测无法进入主城");

            var hud = UnityEngine.Object.FindFirstObjectByType<MainCityHudController>();
            var app = LoginSessionState.App;
            yield return WaitUntil(() => hud.OnlineSynced && app.Stream.IsConnected, "主城角色未连接正式实时流");
            root = hud.GetComponent<UIDocument>().rootVisualElement;

            using var peerApp = new GameApp(app.Environment, app.Config);
            var second = fixture.players[1];
            var peerLogin = peerApp.Account.LoginWithPasswordAsync(second.account, second.password);
            yield return AwaitChatFixture(peerLogin, "第二名角色无法登录");
            yield return AwaitChatFixture(peerApp.Account.SelectRoleAsync(peerLogin.Result.Credential, second.origin_server_id), "第二名角色无法选角");
            yield return WaitUntil(() => peerApp.Stream.IsConnected, "第二名角色未连接正式实时流");

            Click(root, "chatOpenBtn");
            var world = new ChatThread(ChatChannel.World);
            string worldText = ChatFixtureText("世界");
            root.Q<TextField>("chatInputField").value = worldText;
            Click(root, "chatSendBtn");
            yield return WaitUntil(() => hud.LastOnlineChatSentId > 0 && HasStreamText(peerApp, world, worldText),
                "主城发送的世界聊天未收到正式回执和跨角色推送");
            long worldId = hud.LastOnlineChatSentId;
            Assert.That(root.Q<Label>("chatPreviewLabel").text, Does.Contain(worldText));

            Click(root, "chatTabLegion");
            var legion = new ChatThread(ChatChannel.Legion);
            string legionText = ChatFixtureText("军团");
            root.Q<TextField>("chatInputField").value = legionText;
            Click(root, "chatSendBtn");
            yield return WaitUntil(() => hud.LastOnlineChatSentId != worldId && HasStreamText(peerApp, legion, legionText),
                "同军团角色未收到军团消息");
            string replyText = ChatFixtureText("军团回复");
            yield return AwaitChatFixture(peerApp.Chat.SendAsync(legion, replyText, peerApp.NewRequestId()), "军团回复未提交");
            yield return WaitUntil(() => root.Q<ScrollView>("chatMessageList").Query<Label>(className: "mc-chat-msg-text").ToList()
                .Exists(label => label.text == replyText), "主城实际聊天列表未显示跨角色军团回复");

            app.Lifecycle.SetPaused(true);
            try
            {
                Assert.That(app.Stream.IsConnected, Is.False);
                string missedText = ChatFixtureText("离线补读");
                yield return AwaitChatFixture(peerApp.Chat.SendAsync(legion, missedText, peerApp.NewRequestId()), "离线期间军团消息未提交");
                Assert.That(HasStreamText(app, legion, missedText), Is.False);
                app.Lifecycle.SetPaused(false);
                yield return WaitUntil(() => app.Stream.IsConnected && HasStreamText(app, legion, missedText),
                    "重连后未从服务器补读离线期间的频道消息");
            }
            finally
            {
                app.Lifecycle.SetPaused(false);
            }

            yield return VerifyContactsAndWhisper(root, app, peerApp);
            Click(root, "chatCloseBtn");
            yield return OpenPlayerHub(root, "btnLegion", "军团");
            yield return WaitUntil(() => IsUsable(root, "legionLeaveButton") ||
                root.Q<VisualElement>("playerHubBody").Query<Label>().ToList().Exists(label => label.text == "团长"),
                "军团页面未根据正式角色职务渲染");
            Click(root, "playerHubClose");
        }

        private static IEnumerator VerifyContactsAndWhisper(VisualElement root, GameApp app, GameApp peerApp)
        {
            long localId = app.Account.Store.Snapshot.Session.Role.RoleId;
            long peerId = peerApp.Account.Store.Snapshot.Session.Role.RoleId;
            yield return AwaitChatFixture(app.Chat.ContactsAsync(), "无法读取好友夹具状态");
            if (app.Chat.Store.Contacts.TryGetValue(peerId, out var existing))
            {
                if (existing.Blocked)
                    yield return AwaitChatFixture(app.Chat.EditContactAsync(ContactAction.Unblock, peerId, app.NewRequestId()), "无法恢复夹具屏蔽关系");
                if (existing.IsFriend || existing.Incoming || existing.Outgoing)
                    yield return AwaitChatFixture(app.Chat.EditContactAsync(ContactAction.Remove, peerId, app.NewRequestId()), "无法恢复夹具好友关系");
            }

            Click(root, "chatTabFriends");
            yield return WaitUntil(() => IsUsable(root, "chatContactsCloseButton"), "好友名录未读取正式数据");
            root.Q<TextField>("chatContactsRoleId").value = peerId.ToString(CultureInfo.InvariantCulture);
            yield return WaitUntil(() => IsUsable(root, "chatContactsInviteButton"), "可用角色编号无法发好友申请");
            Click(root, "chatContactsInviteButton");
            yield return WaitUntil(() => app.Chat.Store.Contacts.TryGetValue(peerId, out var contact) && contact.Outgoing,
                "好友申请未入正式状态");
            yield return AwaitChatFixture(peerApp.Chat.ContactsAsync(), "对方无法收到好友申请");
            Assert.That(peerApp.Chat.Store.Contacts[localId].Incoming, Is.True);
            yield return AwaitChatFixture(peerApp.Chat.EditContactAsync(ContactAction.Accept, localId, peerApp.NewRequestId()), "对方无法批准好友申请");

            Click(root, "chatContactsCloseButton");
            Click(root, "chatTabFriends");
            yield return WaitUntil(() => IsUsable(root, "chatContactsOpenPrivateButton"), "接受申请后无私聊入口");
            Click(root, "chatContactsOpenPrivateButton");
            string whisperText = ChatFixtureText("好友私聊");
            root.Q<TextField>("chatInputField").value = whisperText;
            Click(root, "chatSendBtn");
            var peerThread = new ChatThread(ChatChannel.Whisper, localId);
            yield return WaitUntil(() => HasStreamText(peerApp, peerThread, whisperText), "好友未收到 Unity 私聊");

            Click(root, "chatTabFriends");
            yield return WaitUntil(() => IsUsable(root, "chatContactsBlockButton"), "好友行无屏蔽入口");
            Click(root, "chatContactsBlockButton");
            yield return WaitUntil(() => app.Chat.Store.Contacts.TryGetValue(peerId, out var contact) && contact.Blocked,
                "屏蔽未写入服务器");
            var rejected = peerApp.Chat.SendAsync(peerThread, ChatFixtureText("屏蔽后发送"), peerApp.NewRequestId());
            yield return WaitUntil(() => rejected.IsCompleted, "屏蔽消息未获得正式响应");
            Assert.That(rejected.Exception?.GetBaseException(), Is.TypeOf<GameApiException>());

            Click(root, "chatBlockListBtn");
            yield return WaitUntil(() => IsUsable(root, "chatContactsUnblockButton"), "屏蔽列表无法读取已屏蔽角色");
            Click(root, "chatContactsUnblockButton");
            yield return WaitUntil(() => !app.Chat.Store.Contacts.TryGetValue(peerId, out var contact) || !contact.Blocked,
                "解除屏蔽未写入服务器");
        }

        private static bool HasStreamText(GameApp app, ChatThread thread, string text)
        {
            foreach (var message in app.Chat.Store.GetThread(thread).Messages)
                if (message.Text == text) return true;
            return false;
        }

        private static string ChatFixtureText(string prefix) => $"{prefix}联测 {Guid.NewGuid():N}";

        private static IEnumerator AwaitChatFixture(Task task, string message)
        {
            yield return WaitUntil(() => task.IsCompleted, message);
            Assert.That(task.Status, Is.EqualTo(TaskStatus.RanToCompletion), message);
        }
    }
}
