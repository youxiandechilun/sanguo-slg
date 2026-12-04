using System;
using System.Threading.Tasks;
using Sanguo.Domains.LiveOps.Chat;
using Sanguo.Network;
using Sanguo.UI.Chat.Contacts;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI
{
    public sealed partial class MainCityHudController
    {
        private ChatContactsPanel _contactsPanel;
        private VisualElement _chatInputBar;
        private Task _contactsPending;
        private long _privateChatPeer;

        private void OpenChatContacts(ChatContactsTab tab)
        {
            if (!Application.isPlaying || !LoginSessionState.IsOnlineSession || _onlineLifetime == null)
            {
                ShowToast("请先登录角色。");
                return;
            }
            if (_chatMessageList?.parent is not { } host) return;
            if (_contactsPanel != null)
            {
                _contactsPanel.SelectTab(tab);
                return;
            }

            var panel = ChatContactsPanel.TryMount(host);
            if (panel == null) return;
            var app = LoginSessionState.App;
            var token = _onlineLifetime.Token;
            _contactsPanel = panel;
            SetVisible(_chatMessageList, false);
            _chatInputBar = host.Q<VisualElement>(className: "mc-chat-input-bar");
            SetVisible(_chatInputBar, false);
            ApplyChatChannel(MainCityChatChannel.Friends);
            panel.SelectTab(tab);
            panel.CloseRequested += () =>
            {
                CloseChatContacts();
                if (_privateChatPeer <= 0) SelectChatChannel(MainCityChatChannel.World);
            };
            panel.RetryRequested += () => RunChatContacts(() => app.Chat.ContactsAsync(token));
            panel.OpenPrivateRequested += peer =>
            {
                CloseChatContacts();
                _privateChatPeer = peer;
                var thread = new ChatThread(ChatChannel.Whisper, peer);
                ApplyChatThread(thread, app.Chat.Store.GetThread(thread));
                StartCoroutine(FetchChatHistoryOnlineCoroutine(MainCityChatChannel.Friends));
            };
            panel.ContactRequested += (action, peer) =>
            {
                string requestId = app.NewRequestId();
                RunChatContacts(async () =>
                {
                    await app.Chat.EditContactAsync(action, peer, requestId, token);
                    if ((action is ContactAction.Block or ContactAction.Remove) && peer == _privateChatPeer)
                    {
                        _privateChatPeer = 0;
                        _chatMessages[MainCityChatChannel.Friends].Clear();
                    }
                    await app.Tasks.RefreshRedPointsAsync(token);
                    return await app.Chat.ContactsAsync(token);
                });
            };
            BindFriendSpar(panel, app, token);
            panel.ShowLoading("正在读取好友与屏蔽列表…");
            RunChatContacts(() => app.Chat.ContactsAsync(token));
        }

        private async void RunChatContacts(Func<Task<ChatContacts>> action)
        {
            if (_contactsPanel == null || _contactsPending != null) return;
            var panel = _contactsPanel;
            panel.SetPending(true);
            try
            {
                var pending = action();
                _contactsPending = pending;
                var contacts = await pending;
                if (panel == _contactsPanel) panel.Show(contacts);
            }
            catch (OperationCanceledException) { }
            catch (Exception error)
            {
                if (panel == _contactsPanel)
                    panel.ShowError(error is GameApiException or ArgumentException ? error.Message : "读取关系失败，请重试。");
            }
            finally
            {
                if (panel == _contactsPanel)
                {
                    _contactsPending = null;
                    panel.SetPending(false);
                }
            }
        }

        private void CloseChatContacts()
        {
            if (_contactsPanel == null) return;
            _contactsPanel.Dispose();
            _contactsPanel = null;
            _contactsPending = null;
            SetVisible(_chatMessageList, true);
            SetVisible(_chatInputBar, true);
            _chatInputBar = null;
        }
    }
}
