using System;
using System.Collections;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Domains.Growth;
using Sanguo.Domains.LiveOps.Chat;
using Sanguo.Network;
using UnityEngine;

namespace Sanguo.UI
{
    public sealed partial class MainCityHudController
    {
        private CancellationTokenSource _onlineLifetime;
        private bool _growthPending;
        private bool _unlockGeneralPending;

        private void ApplyMarqueeNotice(GameStreamMessage message)
        {
            if (_marqueeLabel != null)
                _marqueeLabel.text = string.IsNullOrEmpty(message?.Text) ? _marqueeIdleText : message.Text;
        }

        private void ClearOnlineChat()
        {
            _privateChatPeer = 0;
            CloseChatContacts();
            foreach (var channel in _chatMessages.Values) channel.Clear();
            if (_chatPreviewLabel != null) _chatPreviewLabel.text = "暂无世界消息";
            if (_chatOpen) RenderChatMessages();
        }

        private void OnChatConnectionChanged(bool connected)
        {
            if (!connected || !OnlineSynced || _onlineLifetime == null) return;
            StartCoroutine(FetchChatHistoryOnlineCoroutine(MainCityChatChannel.World, false));
            if (_chatOpen && _activeChannel != MainCityChatChannel.World)
                StartCoroutine(FetchChatHistoryOnlineCoroutine(_activeChannel, false));
        }

        public IEnumerator SyncOnlineSessionCoroutine()
        {
            var app = LoginSessionState.App;
            if (!LoginSessionState.IsOnlineSession || _onlineLifetime == null) yield break;
            var token = _onlineLifetime.Token;
            var owned = app.Formation.RefreshOwnedAsync(token);
            var core = Task.WhenAll(app.Account.RefreshAsync(token), app.Inventory.RefreshAsync(token),
                app.Tasks.RefreshRedPointsAsync(token), owned);
            yield return AwaitHud(core, () =>
            {
                _generalsPanel?.SetOnlineOwned(owned.Result);
                _generalsPanel?.RefreshInventoryVisuals();
                OnlineSynced = true;
            });
            var appearance = app.Account.RefreshAppearanceIfAvailableAsync(token);
            yield return FetchChatHistoryOnlineCoroutine(_activeChannel);
            yield return AwaitHud(appearance, showError: false);
        }

        public IEnumerator FetchChatHistoryOnlineCoroutine(MainCityChatChannel channel, bool showError = true)
        {
            if (!LoginSessionState.IsOnlineSession || _onlineLifetime == null || !TryThread(channel, out var thread))
                yield break;

            var app = LoginSessionState.App;
            var task = app.Chat.HistoryAsync(thread, token: _onlineLifetime.Token);
            yield return AwaitHud(task, () =>
            {
                if (!_boundToApp) ApplyChatThread(thread, app.Chat.Store.GetThread(thread));
            }, showError);
        }

        public IEnumerator SendChatOnlineCoroutine(MainCityChatChannel channel, string text)
        {
            if (!LoginSessionState.IsOnlineSession || _onlineLifetime == null) yield break;
            if (channel == MainCityChatChannel.System || !TryThread(channel, out var thread))
            {
                ShowToast(channel == MainCityChatChannel.System ? "系统频道仅接收消息。" : "请先选择私聊对象。");
                yield break;
            }

            var app = LoginSessionState.App;
            Task<GameStreamMessage> task;
            try
            {
                task = app.Chat.SendAsync(thread, text, app.NewRequestId(), _onlineLifetime.Token);
            }
            catch (ArgumentException error)
            {
                ShowToast(error.Message);
                yield break;
            }

            yield return AwaitHud(task, () =>
            {
                LastOnlineChatSentId = task.Result?.MessageId ?? 0;
                if (_chatInputField != null && string.Equals(_chatInputField.value?.Trim(), text, StringComparison.Ordinal))
                    _chatInputField.value = string.Empty;
            });
        }

        private void ApplyChatThread(ChatThread thread, ChatThreadSnapshot snapshot)
        {
            var channel = thread.Channel switch
            {
                ChatChannel.System => MainCityChatChannel.System,
                ChatChannel.Legion => MainCityChatChannel.Legion,
                ChatChannel.Whisper => MainCityChatChannel.Friends,
                _ => MainCityChatChannel.World
            };
            if (channel == MainCityChatChannel.Friends && thread.PeerRoleId != _privateChatPeer) return;

            var list = _chatMessages[channel];
            list.Clear();
            for (int i = snapshot.Messages.Count - 1; i >= 0; i--)
            {
                var message = snapshot.Messages[i];
                var name = string.IsNullOrEmpty(message.Nickname) ? "系统" : message.Nickname;
                list.Add(new ChatEntry
                {
                    Sender = name,
                    AvatarGlyph = name.Substring(0, 1),
                    Nation = string.Empty,
                    Time = message.SentAt.ToOffset(TimeSpan.FromHours(8)).ToString("HH:mm"),
                    Body = message.Text
                });
            }

            if (channel == MainCityChatChannel.World && _chatPreviewLabel != null)
            {
                if (list.Count == 0)
                    _chatPreviewLabel.text = "暂无世界消息";
                else
                {
                    var latest = list[list.Count - 1];
                    _chatPreviewLabel.text = $"[世界] {latest.Sender}: {latest.Body}";
                }
            }
            if (_chatOpen && _activeChannel == channel) RenderChatMessages();
        }

        private bool TryThread(MainCityChatChannel channel, out ChatThread thread)
        {
            if (channel == MainCityChatChannel.Friends)
            {
                thread = _privateChatPeer > 0 ? new ChatThread(ChatChannel.Whisper, _privateChatPeer) : default;
                return _privateChatPeer > 0 && _contactsPanel == null;
            }
            thread = channel switch
            {
                MainCityChatChannel.System => new ChatThread(ChatChannel.System),
                MainCityChatChannel.Legion => new ChatThread(ChatChannel.Legion),
                _ => new ChatThread(ChatChannel.World)
            };
            return true;
        }

        private void OnOnlineGrowthActionRequested(HeroUpgradeIntent intent)
        {
            if (!LoginSessionState.IsOnlineSession) return;
            if (!_growthPending) StartCoroutine(SubmitOnlineUpgrade(intent));
        }

        private void OnOnlineHeroDetailOpened(GeneralRecord hero)
        {
            if (hero != null && LoginSessionState.IsOnlineSession)
                StartCoroutine(SyncHeroFromServerCoroutine(hero.Id));
        }

        private void OnOnlineUnlockGeneralRequested(int generalId)
        {
            if (!LoginSessionState.IsOnlineSession || generalId <= 0) return;
            if (!_unlockGeneralPending) StartCoroutine(SubmitOnlineUnlockGeneral(generalId));
        }

        private IEnumerator SubmitOnlineUnlockGeneral(int generalId)
        {
            var app = LoginSessionState.App;
            if (!LoginSessionState.IsOnlineSession || _onlineLifetime == null) yield break;
            _unlockGeneralPending = true;
            _generalsPanel?.SetOnlineUnlockPending(true);
            var token = _onlineLifetime.Token;
            try
            {
                var requestId = app.NewRequestId();
                var synthesize = app.Recruit.SynthesizeAsync(generalId, requestId, token);
                yield return AwaitHud(synthesize);
                if (synthesize.Status != TaskStatus.RanToCompletion) yield break;

                var ownedTask = app.Formation.RefreshOwnedAsync(token);
                yield return AwaitHud(Task.WhenAll(app.Inventory.RefreshAsync(token), ownedTask, app.Tasks.RefreshRedPointsAsync(token)), () =>
                {
                    _generalsPanel?.SetOnlineOwned(ownedTask.Result);
                    _generalsPanel?.RefreshInventoryVisuals();
                });

                string heroName = app.Config.Generals.TryGetValue(generalId, out var catalog) && !string.IsNullOrEmpty(catalog.Name)
                    ? catalog.Name.Replace('·', '-')
                    : $"武将 {generalId}";
                ShowToast($"已解锁武将【{heroName}】！");
            }
            finally
            {
                _unlockGeneralPending = false;
                _generalsPanel?.SetOnlineUnlockPending(false);
            }
        }

        public IEnumerator SyncHeroFromServerCoroutine(int generalId)
        {
            var app = LoginSessionState.App;
            if (!LoginSessionState.IsOnlineSession || _onlineLifetime == null) yield break;
            var task = app.Growth.RefreshAsync(generalId, cancellationToken: _onlineLifetime.Token);
            yield return AwaitHud(task, () =>
            {
                LastGrowthSyncVersion = task.Result.Version;
                var growth = task.Result.Growth;
                _generalsPanel?.ApplyServerHeroProgress(growth?.Hero, growth?.Account?.Level ?? 1,
                    growth?.Account?.ServerDay ?? 0);
            }, false);
        }

        private IEnumerator SubmitOnlineUpgrade(HeroUpgradeIntent intent)
        {
            var app = LoginSessionState.App;
            if (!LoginSessionState.IsOnlineSession || _onlineLifetime == null) yield break;
            _growthPending = true;
            _generalsPanel?.SetOnlineUpgradePending(true);
            var token = _onlineLifetime.Token;
            try
            {
                var read = app.Growth.RefreshAsync(intent.GeneralId, cancellationToken: token);
                yield return AwaitHud(read);
                if (read.Status != TaskStatus.RanToCompletion) yield break;

                var hero = read.Result.Growth?.Hero;
                int accountLevel = read.Result.Growth?.Account?.Level ?? 1;
                if (hero == null || hero.GeneralId != intent.GeneralId)
                {
                    ShowToast("请先获得这名武将。");
                    yield break;
                }

                int target = 0;
                if (intent.ModuleId == 1)
                {
                    target = Math.Min(hero.Level + Math.Clamp(intent.Steps, 1, 200), Math.Min(accountLevel, 200));
                    if (target <= hero.Level)
                    {
                        ShowToast("武将等级已达到主公等级上限。");
                        yield break;
                    }
                }
                else if (intent.ModuleId == 11 && intent.Steps > 1)
                    target = Math.Min(hero.WeaponRank + intent.Steps, GeneralRecord.InnateMaxLevel);

                var requestId = app.NewRequestId();
                var operation = new GrowthOperation(GrowthAction.Upgrade, read.Result.Version, intent.ModuleId, intent.GeneralId,
                    targetRank: target, key: intent.Key, slot: intent.Slot);
                var submit = app.Growth.ApplyAsync(operation, requestId, token);
                while (!submit.IsCompleted) yield return null;
                var receipt = submit.Status == TaskStatus.RanToCompletion ? submit.Result : app.Growth.Store.Snapshot.LastReceipt;
                if (receipt?.RequestId != requestId)
                {
                    yield return AwaitHud(submit);
                    yield break;
                }

                _ = submit.Exception;
                LastGrowthSyncVersion = receipt.Version;
                _generalsPanel?.ApplyServerHeroProgress(receipt.Hero, accountLevel, read.Result.Growth?.Account?.ServerDay ?? 0);
                ShowToast(intent.ModuleId == 1 ? $"武将升至 Lv.{receipt.Hero?.Level ?? target}。" : "养成已生效。");
                yield return AwaitHud(Task.WhenAll(app.Inventory.RefreshAsync(token), app.Tasks.RefreshRedPointsAsync(token)), () =>
                {
                    _generalsPanel?.RefreshInventoryVisuals();
                }, showError: false);
            }
            finally
            {
                _growthPending = false;
                _generalsPanel?.SetOnlineUpgradePending(false);
            }
        }

        private IEnumerator AwaitHud(Task task, Action completed = null, bool showError = true)
        {
            while (!task.IsCompleted) yield return null;
            if (task.IsCanceled) yield break;
            if (task.IsFaulted)
            {
                var error = task.Exception.GetBaseException();
                LastOnlineError = error is GameApiException ? error.Message : "游戏连接暂时不可用，请重试。";
                if (showError) ShowToast(LastOnlineError);
                yield break;
            }
            LastOnlineError = null;
            completed?.Invoke();
        }
    }
}
