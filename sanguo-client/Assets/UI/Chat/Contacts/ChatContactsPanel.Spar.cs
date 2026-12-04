using System;
using System.Globalization;
using Sanguo.Domains.LiveOps.Chat;
using UnityEngine.UIElements;

namespace Sanguo.UI.Chat.Contacts
{
    public sealed class ChatSparResultViewState
    {
        public long PeerRoleId { get; set; }
        public string Summary { get; set; }
        public string ReportId { get; set; }
    }

    public sealed partial class ChatContactsPanel
    {
        private const string SparConfirmNotice = "与好友的防守镜像切磋，无奖励。";
        private const string SparPendingNotice = "正在与好友防守镜像切磋，请稍候…";
        private const string SparDefaultResultSummary = "切磋已完成。";
        private const string SparDefaultErrorMessage = "切磋失败，请稍后重试。";

        private enum SparBannerState { None, Confirming, Pending, Result, Error }

        public event Action<long> SparRequested;
        public event Action<string> SparReplayRequested;

        private bool sparIsPending;
        private SparBannerState sparState;
        private long sparPeerRoleId;
        private long sparPendingPeerRoleId;
        private string sparSummary;
        private string sparReplayReportId;

        private VisualElement sparBanner;
        private Label sparHeaderLabel;
        private Label sparBodyLabel;
        private VisualElement sparActions;
        private Button sparConfirmButton;
        private Button sparCancelButton;
        private Button sparReplayButton;

        private bool CanRequestSpar =>
            !isDisposed && !isPending && !sparIsPending &&
            viewState == PanelViewState.Ready && activeTab == ChatContactsTab.Friends &&
            SparRequested != null;

        public void ShowSparResult(ChatSparResultViewState result)
        {
            if (isDisposed || !sparIsPending || result == null || result.PeerRoleId != sparPendingPeerRoleId)
                return;

            sparIsPending = false;
            sparPendingPeerRoleId = 0;
            sparPeerRoleId = result.PeerRoleId;
            sparSummary = string.IsNullOrWhiteSpace(result.Summary) ? SparDefaultResultSummary : result.Summary;
            sparReplayReportId = string.IsNullOrWhiteSpace(result.ReportId) ? null : result.ReportId;
            sparState = SparBannerState.Result;
            SetPending(false);
        }

        public void ShowSparError(long peerRoleId, string message)
        {
            if (isDisposed || !sparIsPending || peerRoleId != sparPendingPeerRoleId)
                return;

            sparIsPending = false;
            sparPendingPeerRoleId = 0;
            sparPeerRoleId = peerRoleId;
            sparSummary = string.IsNullOrWhiteSpace(message) ? SparDefaultErrorMessage : message;
            sparReplayReportId = null;
            sparState = SparBannerState.Error;
            SetPending(false);
        }

        private VisualElement CreateSparBanner()
        {
            sparBanner = new VisualElement { name = "chatContactsSparBanner" };
            sparBanner.AddToClassList("chat-contacts-spar-banner");
            sparBanner.style.display = DisplayStyle.None;

            sparHeaderLabel = new Label { name = "chatContactsSparHeader" };
            sparHeaderLabel.AddToClassList("chat-contacts-spar-header");
            sparBodyLabel = new Label { name = "chatContactsSparBody" };
            sparBodyLabel.AddToClassList("chat-contacts-spar-body");

            sparActions = new VisualElement { name = "chatContactsSparActions" };
            sparActions.AddToClassList(ActionsClassName);
            sparActions.AddToClassList("chat-contacts-spar-actions");

            sparConfirmButton = CreateSparButton("chatContactsSparConfirm", "确认切磋", OnSparConfirmClicked);
            sparCancelButton = CreateSparButton("chatContactsSparCancel", "取消", OnSparCancelClicked);
            sparReplayButton = CreateSparButton("chatContactsSparReplay", "查看战报", OnSparReplayClicked);

            sparActions.Add(sparConfirmButton);
            sparActions.Add(sparCancelButton);
            sparActions.Add(sparReplayButton);
            sparBanner.Add(sparHeaderLabel);
            sparBanner.Add(sparBodyLabel);
            sparBanner.Add(sparActions);
            return sparBanner;
        }

        private void BeginSpar(ChatContact contact)
        {
            if (contact == null || !CanRequestSpar || !IsEligibleFriend(contact.PeerRoleId))
                return;

            ClearSparState();
            sparPeerRoleId = contact.PeerRoleId;
            sparState = SparBannerState.Confirming;
            RefreshSpar();
        }

        private void OnSparContactsRefreshed()
        {
            if (isDisposed || sparIsPending)
                return;

            if (sparState == SparBannerState.Confirming && !IsEligibleFriend(sparPeerRoleId))
                ClearSparState();

            RefreshSpar();
        }

        private void ResetSpar()
        {
            var ownedPending = sparIsPending;
            ClearSparState();
            if (isDisposed)
                return;

            if (ownedPending)
                SetPending(false);
            else
                RefreshSpar();
        }

        private void DisposeSpar()
        {
            if (sparConfirmButton != null) sparConfirmButton.clicked -= OnSparConfirmClicked;
            if (sparCancelButton != null) sparCancelButton.clicked -= OnSparCancelClicked;
            if (sparReplayButton != null) sparReplayButton.clicked -= OnSparReplayClicked;

            SparRequested = null;
            SparReplayRequested = null;
            ClearSparState();

            sparBanner = null;
            sparHeaderLabel = null;
            sparBodyLabel = null;
            sparActions = null;
            sparConfirmButton = null;
            sparCancelButton = null;
            sparReplayButton = null;
        }

        private void RefreshSpar()
        {
            if (isDisposed || sparBanner == null)
                return;

            if (!sparIsPending && activeTab != ChatContactsTab.Friends)
                ClearSparState();
            else if (sparState == SparBannerState.Confirming && !IsEligibleFriend(sparPeerRoleId))
                ClearSparState();

            sparBanner.EnableInClassList("chat-contacts-spar-banner--error", sparState == SparBannerState.Error);
            if (sparState == SparBannerState.None)
            {
                sparBanner.style.display = DisplayStyle.None;
                return;
            }

            sparBanner.style.display = DisplayStyle.Flex;
            var peerText = (sparState == SparBannerState.Pending ? sparPendingPeerRoleId : sparPeerRoleId)
                .ToString(CultureInfo.InvariantCulture);

            switch (sparState)
            {
                case SparBannerState.Confirming:
                    sparHeaderLabel.text = "好友切磋 · ID " + peerText;
                    sparBodyLabel.text = SparConfirmNotice;
                    sparCancelButton.text = "取消";
                    SetButtonState(sparConfirmButton, true, CanRequestSpar);
                    SetButtonState(sparCancelButton, true, true);
                    SetButtonState(sparReplayButton, false, false);
                    sparActions.style.display = DisplayStyle.Flex;
                    break;
                case SparBannerState.Pending:
                    sparHeaderLabel.text = "正在切磋 · ID " + peerText;
                    sparBodyLabel.text = SparPendingNotice;
                    SetButtonState(sparConfirmButton, false, false);
                    SetButtonState(sparCancelButton, false, false);
                    SetButtonState(sparReplayButton, false, false);
                    sparActions.style.display = DisplayStyle.None;
                    break;
                case SparBannerState.Result:
                    var showReplay = !string.IsNullOrWhiteSpace(sparReplayReportId) && SparReplayRequested != null;
                    sparHeaderLabel.text = "切磋结果 · ID " + peerText;
                    sparBodyLabel.text = sparSummary ?? SparDefaultResultSummary;
                    sparCancelButton.text = "关闭";
                    SetButtonState(sparConfirmButton, false, false);
                    SetButtonState(sparCancelButton, true, !isPending);
                    SetButtonState(sparReplayButton, showReplay, showReplay && !isPending);
                    sparActions.style.display = DisplayStyle.Flex;
                    break;
                case SparBannerState.Error:
                    sparHeaderLabel.text = "切磋失败 · ID " + peerText;
                    sparBodyLabel.text = sparSummary ?? SparDefaultErrorMessage;
                    sparCancelButton.text = "关闭";
                    SetButtonState(sparConfirmButton, false, false);
                    SetButtonState(sparCancelButton, true, !isPending);
                    SetButtonState(sparReplayButton, false, false);
                    sparActions.style.display = DisplayStyle.Flex;
                    break;
            }
        }

        private void OnSparConfirmClicked()
        {
            if (isDisposed || sparState != SparBannerState.Confirming)
                return;

            var handler = SparRequested;
            if (!CanRequestSpar || handler == null || !IsEligibleFriend(sparPeerRoleId))
            {
                ClearSparState();
                RefreshSpar();
                return;
            }

            var targetPeerId = sparPeerRoleId;
            sparState = SparBannerState.Pending;
            sparPendingPeerRoleId = targetPeerId;
            sparIsPending = true;
            SetPending(true);
            handler.Invoke(targetPeerId);
        }

        private void OnSparCancelClicked()
        {
            if (isDisposed || sparIsPending)
                return;

            ClearSparState();
            RefreshSpar();
        }

        private void OnSparReplayClicked()
        {
            if (isDisposed || isPending || sparIsPending || sparState != SparBannerState.Result ||
                string.IsNullOrWhiteSpace(sparReplayReportId))
                return;

            SparReplayRequested?.Invoke(sparReplayReportId);
        }

        private bool IsEligibleFriend(long peerRoleId)
        {
            var contacts = currentContacts?.Contacts;
            if (contacts == null)
                return false;

            for (var i = 0; i < contacts.Count; i++)
            {
                var contact = contacts[i];
                if (contact != null && contact.PeerRoleId == peerRoleId)
                    return contact.IsFriend && !contact.Blocked;
            }

            return false;
        }

        private void ClearSparState()
        {
            sparIsPending = false;
            sparPendingPeerRoleId = 0;
            sparPeerRoleId = 0;
            sparSummary = null;
            sparReplayReportId = null;
            sparState = SparBannerState.None;
        }

        private Button CreateSparButton(string name, string text, Action onClick)
        {
            var button = new Button(onClick) { name = name, text = text };
            button.AddToClassList(ButtonClassName);
            return button;
        }

        private static void SetButtonState(Button button, bool visible, bool enabled)
        {
            button.style.display = visible ? DisplayStyle.Flex : DisplayStyle.None;
            button.SetEnabled(visible && enabled);
        }
    }
}
