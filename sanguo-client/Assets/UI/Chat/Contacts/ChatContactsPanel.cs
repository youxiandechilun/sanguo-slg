using System;
using System.Collections.Generic;
using System.Globalization;
using Sanguo.Domains.LiveOps.Chat;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.Chat.Contacts
{
    public enum ChatContactsTab
    {
        Friends,
        Blocked
    }

    public sealed partial class ChatContactsPanel : IDisposable
    {
        private const string StyleSheetResourcePath = "SanguoChatContacts";

        private const string RootClassName = "chat-contacts";
        private const string HeaderClassName = "chat-contacts-header";
        private const string TabsClassName = "chat-contacts-tabs";
        private const string TabClassName = "chat-contacts-tab";
        private const string TabActiveClassName = "chat-contacts-tab--active";
        private const string StatusClassName = "chat-contacts-status";
        private const string RowClassName = "chat-contacts-row";
        private const string LabelClassName = "chat-contacts-label";
        private const string ActionsClassName = "chat-contacts-actions";
        private const string ButtonClassName = "chat-contacts-button";
        private const string InputClassName = "chat-contacts-input";

        private const string RoleIdFieldName = "chatContactsRoleId";
        private const string InviteButtonName = "chatContactsInviteButton";
        private const string ContactsListName = "chatContactsList";
        private const string AcceptButtonName = "chatContactsAcceptButton";
        private const string UnblockButtonName = "chatContactsUnblockButton";
        private const string OpenPrivateButtonName = "chatContactsOpenPrivateButton";
        private const string RemoveButtonName = "chatContactsRemoveButton";
        private const string BlockButtonName = "chatContactsBlockButton";
        private const string CloseButtonName = "chatContactsCloseButton";
        private const string RetryButtonName = "chatContactsRetryButton";
        private const string FriendsTabButtonName = "chatContactsFriendsTab";
        private const string BlockedTabButtonName = "chatContactsBlockedTab";

        private const float DefaultRowHeight = 44f;

        private enum PanelViewState
        {
            Ready,
            Loading,
            Error
        }

        private readonly VisualElement root;
        private readonly Button closeButton;
        private readonly Button friendsTabButton;
        private readonly Button blockedTabButton;
        private readonly TextField roleIdField;
        private readonly Button inviteButton;
        private readonly VisualElement statusContainer;
        private readonly Label statusLabel;
        private readonly Button retryButton;
        private readonly ListView listView;

        private readonly List<ChatContact> filteredContacts = new List<ChatContact>();
        private readonly List<RowView> createdRows = new List<RowView>();

        private ChatContacts currentContacts;
        private ChatContactsTab activeTab = ChatContactsTab.Friends;
        private PanelViewState viewState = PanelViewState.Ready;
        private bool isPending;
        private bool isDisposed;
        private string statusMessage;
        private string pendingMessage;
        private string validationMessage;

        public event Action<ContactAction, long> ContactRequested;
        public event Action<long> OpenPrivateRequested;
        public event Action CloseRequested;
        public event Action RetryRequested;

        public static ChatContactsPanel TryMount(VisualElement host)
        {
            if (host == null)
            {
                return null;
            }

            return new ChatContactsPanel(host);
        }

        private ChatContactsPanel(VisualElement host)
        {
            root = new VisualElement
            {
                name = "chatContactsRoot"
            };
            root.AddToClassList(RootClassName);
            root.style.display = DisplayStyle.None;

            StyleSheet styleSheet = Resources.Load<StyleSheet>(StyleSheetResourcePath);
            if (styleSheet != null)
            {
                root.styleSheets.Add(styleSheet);
            }

            VisualElement header = new VisualElement();
            header.AddToClassList(HeaderClassName);

            Label titleLabel = new Label("交游名录");
            titleLabel.AddToClassList(LabelClassName);

            closeButton = new Button(HandleCloseClicked)
            {
                name = CloseButtonName,
                text = "返回聊天"
            };
            closeButton.AddToClassList(ButtonClassName);

            header.Add(titleLabel);
            header.Add(closeButton);
            root.Add(header);

            VisualElement tabsContainer = new VisualElement();
            tabsContainer.AddToClassList(TabsClassName);

            friendsTabButton = new Button(HandleFriendsTabClicked)
            {
                name = FriendsTabButtonName,
                text = "好友"
            };
            friendsTabButton.AddToClassList(TabClassName);

            blockedTabButton = new Button(HandleBlockedTabClicked)
            {
                name = BlockedTabButtonName,
                text = "屏蔽"
            };
            blockedTabButton.AddToClassList(TabClassName);

            tabsContainer.Add(friendsTabButton);
            tabsContainer.Add(blockedTabButton);
            root.Add(tabsContainer);

            VisualElement inviteBar = new VisualElement();
            inviteBar.AddToClassList(ActionsClassName);

            roleIdField = new TextField("角色 ID")
            {
                name = RoleIdFieldName,
                isDelayed = false
            };
            roleIdField.AddToClassList(InputClassName);
            roleIdField.RegisterValueChangedCallback(HandleRoleIdChanged);

            inviteButton = new Button(HandleInviteClicked)
            {
                name = InviteButtonName,
                text = "邀请好友"
            };
            inviteButton.AddToClassList(ButtonClassName);

            inviteBar.Add(roleIdField);
            inviteBar.Add(inviteButton);
            root.Add(inviteBar);

            statusContainer = new VisualElement();
            statusContainer.AddToClassList(StatusClassName);

            statusLabel = new Label();
            statusLabel.AddToClassList(LabelClassName);

            retryButton = new Button(HandleRetryClicked)
            {
                name = RetryButtonName,
                text = "重试"
            };
            retryButton.AddToClassList(ButtonClassName);

            statusContainer.Add(statusLabel);
            statusContainer.Add(retryButton);
            root.Add(statusContainer);
            root.Add(CreateSparBanner());

            listView = new ListView
            {
                name = ContactsListName,
                selectionType = SelectionType.None,
                reorderable = false,
                virtualizationMethod = CollectionVirtualizationMethod.FixedHeight,
                fixedItemHeight = DefaultRowHeight,
                itemsSource = filteredContacts,
                makeItem = MakeRowItem,
                bindItem = BindRowItem,
                unbindItem = UnbindRowItem
            };
            root.Add(listView);

            host.Add(root);

            ReviseTabPresentation();
            ReviseStatusPresentation();
            ReviseInteractivity();
        }

        public void Show(ChatContacts contacts)
        {
            if (isDisposed)
            {
                return;
            }

            currentContacts = contacts;
            viewState = PanelViewState.Ready;
            statusMessage = null;
            validationMessage = null;
            root.style.display = DisplayStyle.Flex;

            ReviseFilteredContacts();
            ReviseTabPresentation();
            ReviseStatusPresentation();
            ReviseInteractivity();
            OnSparContactsRefreshed();
        }

        public void SelectTab(ChatContactsTab tab)
        {
            if (isDisposed || (sparIsPending && tab != activeTab))
            {
                return;
            }

            if (tab != activeTab)
            {
                ResetSpar();
            }

            activeTab = tab;
            ReviseTabPresentation();
            ReviseFilteredContacts();
            ReviseStatusPresentation();
            ReviseInteractivity();
        }

        public void ShowLoading(string message)
        {
            if (isDisposed)
            {
                return;
            }

            viewState = PanelViewState.Loading;
            statusMessage = string.IsNullOrWhiteSpace(message) ? "正在加载交游名录……" : message;
            validationMessage = null;
            root.style.display = DisplayStyle.Flex;

            ReviseStatusPresentation();
            ReviseInteractivity();
        }

        public void ShowError(string message)
        {
            if (isDisposed)
            {
                return;
            }

            viewState = PanelViewState.Error;
            statusMessage = string.IsNullOrWhiteSpace(message) ? "名录加载失败，请重试。" : message;
            validationMessage = null;
            root.style.display = DisplayStyle.Flex;

            ReviseStatusPresentation();
            ReviseInteractivity();
        }

        public void SetPending(bool pending, string message = null)
        {
            if (isDisposed)
            {
                return;
            }

            isPending = pending;
            if (pending)
            {
                pendingMessage = string.IsNullOrWhiteSpace(message) ? "正在处理，请稍候……" : message;
            }
            else
            {
                pendingMessage = null;
                if (!string.IsNullOrWhiteSpace(message))
                {
                    statusMessage = message;
                    validationMessage = null;
                }
            }

            ReviseStatusPresentation();
            ReviseInteractivity();
        }

        public void Hide()
        {
            if (isDisposed)
            {
                return;
            }

            root.style.display = DisplayStyle.None;
            ResetSpar();
        }

        public void Dispose()
        {
            if (isDisposed)
            {
                return;
            }

            isDisposed = true;

            ContactRequested = null;
            OpenPrivateRequested = null;
            CloseRequested = null;
            RetryRequested = null;

            closeButton.clicked -= HandleCloseClicked;
            friendsTabButton.clicked -= HandleFriendsTabClicked;
            blockedTabButton.clicked -= HandleBlockedTabClicked;
            inviteButton.clicked -= HandleInviteClicked;
            retryButton.clicked -= HandleRetryClicked;
            roleIdField.UnregisterValueChangedCallback(HandleRoleIdChanged);
            DisposeSpar();

            for (int i = 0; i < createdRows.Count; i++)
            {
                createdRows[i].Dispose();
            }
            createdRows.Clear();

            listView.makeItem = null;
            listView.bindItem = null;
            listView.unbindItem = null;
            listView.itemsSource = null;

            filteredContacts.Clear();
            currentContacts = null;

            root.RemoveFromHierarchy();
        }

        private VisualElement MakeRowItem()
        {
            RowView row = new RowView(this);
            createdRows.Add(row);
            return row.Root;
        }

        private void BindRowItem(VisualElement element, int index)
        {
            if (element == null || !(element.userData is RowView row))
            {
                return;
            }

            ChatContact contact = index >= 0 && index < filteredContacts.Count
                ? filteredContacts[index]
                : null;

            row.Bind(contact, isPending);
        }

        private void UnbindRowItem(VisualElement element, int index)
        {
            if (element != null && element.userData is RowView row)
            {
                row.Unbind();
            }
        }

        private void ReviseFilteredContacts()
        {
            filteredContacts.Clear();

            IReadOnlyList<ChatContact> source = currentContacts != null ? currentContacts.Contacts : null;
            if (source != null)
            {
                for (int i = 0; i < source.Count; i++)
                {
                    ChatContact contact = source[i];
                    if (contact == null)
                    {
                        continue;
                    }

                    if (activeTab == ChatContactsTab.Blocked)
                    {
                        if (contact.Blocked)
                        {
                            filteredContacts.Add(contact);
                        }
                    }
                    else
                    {
                        if (!contact.Blocked && (contact.IsFriend || contact.Incoming || contact.Outgoing))
                        {
                            filteredContacts.Add(contact);
                        }
                    }
                }
            }

            listView.itemsSource = filteredContacts;
            listView.Rebuild();
        }

        private void ReviseTabPresentation()
        {
            friendsTabButton.EnableInClassList(TabActiveClassName, activeTab == ChatContactsTab.Friends);
            blockedTabButton.EnableInClassList(TabActiveClassName, activeTab == ChatContactsTab.Blocked);
        }

        private void ReviseStatusPresentation()
        {
            if (sparIsPending)
            {
                statusContainer.style.display = DisplayStyle.None;
                return;
            }

            bool showRetry = false;
            string messageToShow = null;

            if (isPending)
            {
                messageToShow = string.IsNullOrWhiteSpace(pendingMessage) ? "正在处理，请稍候……" : pendingMessage;
            }
            else if (viewState == PanelViewState.Loading)
            {
                messageToShow = string.IsNullOrWhiteSpace(statusMessage) ? "正在加载交游名录……" : statusMessage;
            }
            else if (viewState == PanelViewState.Error)
            {
                messageToShow = string.IsNullOrWhiteSpace(statusMessage) ? "名录加载失败，请重试。" : statusMessage;
                showRetry = true;
            }
            else if (!string.IsNullOrWhiteSpace(validationMessage))
            {
                messageToShow = validationMessage;
            }
            else if (!string.IsNullOrWhiteSpace(statusMessage))
            {
                messageToShow = statusMessage;
            }
            else if (filteredContacts.Count == 0)
            {
                messageToShow = activeTab == ChatContactsTab.Blocked
                    ? "当前暂无屏蔽角色。"
                    : "当前暂无好友或邀请记录。";
            }

            bool hasStatus = !string.IsNullOrWhiteSpace(messageToShow);
            statusLabel.text = hasStatus ? messageToShow : string.Empty;
            retryButton.style.display = showRetry ? DisplayStyle.Flex : DisplayStyle.None;
            statusContainer.style.display = hasStatus ? DisplayStyle.Flex : DisplayStyle.None;
        }

        private void ReviseInteractivity()
        {
            bool canAct = !isPending && !isDisposed;
            roleIdField.SetEnabled(canAct);
            inviteButton.SetEnabled(canAct);
            retryButton.SetEnabled(canAct && viewState == PanelViewState.Error);
            listView.RefreshItems();
            RefreshSpar();
        }

        private void HandleCloseClicked()
        {
            if (isDisposed)
            {
                return;
            }

            Hide();
            CloseRequested?.Invoke();
        }

        private void HandleFriendsTabClicked()
        {
            SelectTab(ChatContactsTab.Friends);
        }

        private void HandleBlockedTabClicked()
        {
            SelectTab(ChatContactsTab.Blocked);
        }

        private void HandleRoleIdChanged(ChangeEvent<string> evt)
        {
            if (isDisposed || string.IsNullOrEmpty(validationMessage))
            {
                return;
            }

            validationMessage = null;
            ReviseStatusPresentation();
        }

        private void HandleInviteClicked()
        {
            if (isDisposed || isPending)
            {
                return;
            }

            string rawInput = roleIdField.value;
            string trimmed = rawInput == null ? string.Empty : rawInput.Trim();

            if (!long.TryParse(trimmed, NumberStyles.None, CultureInfo.InvariantCulture, out long peerRoleId) || peerRoleId <= 0L)
            {
                validationMessage = "请输入有效的正整数角色 ID。";
                ReviseStatusPresentation();
                return;
            }

            validationMessage = null;
            ReviseStatusPresentation();
            ContactRequested?.Invoke(ContactAction.Invite, peerRoleId);
        }

        private void HandleRetryClicked()
        {
            if (isDisposed || isPending || viewState != PanelViewState.Error)
            {
                return;
            }

            RetryRequested?.Invoke();
        }

        private void RequestContactAction(ContactAction action, long peerRoleId)
        {
            if (isDisposed || isPending || peerRoleId <= 0L)
            {
                return;
            }

            ContactRequested?.Invoke(action, peerRoleId);
        }

        private void RequestOpenPrivate(long peerRoleId)
        {
            if (isDisposed || isPending || peerRoleId <= 0L)
            {
                return;
            }

            OpenPrivateRequested?.Invoke(peerRoleId);
        }

        private sealed class RowView : IDisposable
        {
            private readonly ChatContactsPanel owner;
            private readonly Label infoLabel;
            private readonly VisualElement actionsContainer;
            private readonly Button openPrivateButton;
            private readonly Button sparButton;
            private readonly Button acceptButton;
            private readonly Button unblockButton;
            private readonly Button removeButton;
            private readonly Button blockButton;

            private ChatContact boundContact;
            private bool disposed;

            public VisualElement Root { get; }

            public RowView(ChatContactsPanel owner)
            {
                this.owner = owner;

                Root = new VisualElement
                {
                    userData = this
                };
                Root.AddToClassList(RowClassName);

                infoLabel = new Label();
                infoLabel.AddToClassList(LabelClassName);

                actionsContainer = new VisualElement();
                actionsContainer.AddToClassList(ActionsClassName);

                openPrivateButton = new Button(HandleOpenPrivateClicked)
                {
                    name = OpenPrivateButtonName,
                    text = "私聊"
                };
                openPrivateButton.AddToClassList(ButtonClassName);

                sparButton = new Button(HandleSparClicked)
                {
                    name = "chatContactsSparButton",
                    text = "切磋"
                };
                sparButton.AddToClassList(ButtonClassName);

                acceptButton = new Button(HandleAcceptClicked)
                {
                    name = AcceptButtonName,
                    text = "同意"
                };
                acceptButton.AddToClassList(ButtonClassName);

                unblockButton = new Button(HandleUnblockClicked)
                {
                    name = UnblockButtonName,
                    text = "解除屏蔽"
                };
                unblockButton.AddToClassList(ButtonClassName);

                removeButton = new Button(HandleRemoveClicked)
                {
                    name = RemoveButtonName,
                    text = "移除"
                };
                removeButton.AddToClassList(ButtonClassName);

                blockButton = new Button(HandleBlockClicked)
                {
                    name = BlockButtonName,
                    text = "屏蔽"
                };
                blockButton.AddToClassList(ButtonClassName);

                Root.Add(infoLabel);
                Root.Add(actionsContainer);
            }

            public void Bind(ChatContact contact, bool pending)
            {
                boundContact = contact;
                actionsContainer.Clear();

                if (contact == null)
                {
                    infoLabel.text = string.Empty;
                    return;
                }

                string roleIdText = contact.PeerRoleId.ToString(CultureInfo.InvariantCulture);
                bool canAct = !pending && contact.PeerRoleId > 0L;

                if (contact.Blocked)
                {
                    infoLabel.text = "已屏蔽 · 角色 ID " + roleIdText;
                    unblockButton.SetEnabled(canAct);
                    actionsContainer.Add(unblockButton);
                }
                else if (contact.IsFriend)
                {
                    infoLabel.text = "好友 · 角色 ID " + roleIdText;
                    openPrivateButton.SetEnabled(canAct);
                    removeButton.text = "移除";
                    removeButton.SetEnabled(canAct);
                    blockButton.SetEnabled(canAct);

                    actionsContainer.Add(openPrivateButton);
                    if (owner.CanRequestSpar)
                    {
                        sparButton.SetEnabled(canAct);
                        actionsContainer.Add(sparButton);
                    }

                    actionsContainer.Add(removeButton);
                    actionsContainer.Add(blockButton);
                }
                else if (contact.Incoming)
                {
                    infoLabel.text = "收到邀请 · 角色 ID " + roleIdText;
                    acceptButton.SetEnabled(canAct);
                    removeButton.text = "拒绝";
                    removeButton.SetEnabled(canAct);
                    blockButton.SetEnabled(canAct);

                    actionsContainer.Add(acceptButton);
                    actionsContainer.Add(removeButton);
                    actionsContainer.Add(blockButton);
                }
                else if (contact.Outgoing)
                {
                    infoLabel.text = "已发邀请 · 角色 ID " + roleIdText;
                    removeButton.text = "撤回";
                    removeButton.SetEnabled(canAct);
                    blockButton.SetEnabled(canAct);

                    actionsContainer.Add(removeButton);
                    actionsContainer.Add(blockButton);
                }
                else
                {
                    infoLabel.text = "角色 ID " + roleIdText;
                }
            }

            public void Unbind()
            {
                boundContact = null;
                infoLabel.text = string.Empty;
                actionsContainer.Clear();
            }

            public void Dispose()
            {
                if (disposed)
                {
                    return;
                }

                disposed = true;
                boundContact = null;
                openPrivateButton.clicked -= HandleOpenPrivateClicked;
                sparButton.clicked -= HandleSparClicked;
                acceptButton.clicked -= HandleAcceptClicked;
                unblockButton.clicked -= HandleUnblockClicked;
                removeButton.clicked -= HandleRemoveClicked;
                blockButton.clicked -= HandleBlockClicked;
                actionsContainer.Clear();
                Root.userData = null;
            }

            private void HandleOpenPrivateClicked()
            {
                if (disposed || boundContact == null || boundContact.Blocked || !boundContact.IsFriend)
                {
                    return;
                }

                owner.RequestOpenPrivate(boundContact.PeerRoleId);
            }

            private void HandleSparClicked()
            {
                if (disposed || boundContact == null || boundContact.Blocked || !boundContact.IsFriend)
                {
                    return;
                }

                owner.BeginSpar(boundContact);
            }

            private void HandleAcceptClicked()
            {
                if (disposed || boundContact == null || boundContact.Blocked || boundContact.IsFriend || !boundContact.Incoming)
                {
                    return;
                }

                owner.RequestContactAction(ContactAction.Accept, boundContact.PeerRoleId);
            }

            private void HandleUnblockClicked()
            {
                if (disposed || boundContact == null || !boundContact.Blocked)
                {
                    return;
                }

                owner.RequestContactAction(ContactAction.Unblock, boundContact.PeerRoleId);
            }

            private void HandleRemoveClicked()
            {
                if (disposed || boundContact == null || boundContact.Blocked)
                {
                    return;
                }

                if (!boundContact.IsFriend && !boundContact.Incoming && !boundContact.Outgoing)
                {
                    return;
                }

                owner.RequestContactAction(ContactAction.Remove, boundContact.PeerRoleId);
            }

            private void HandleBlockClicked()
            {
                if (disposed || boundContact == null || boundContact.Blocked)
                {
                    return;
                }

                if (!boundContact.IsFriend && !boundContact.Incoming && !boundContact.Outgoing)
                {
                    return;
                }

                owner.RequestContactAction(ContactAction.Block, boundContact.PeerRoleId);
            }
        }
    }
}
