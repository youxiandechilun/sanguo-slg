using System;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.App;
using Sanguo.Arena;
using Sanguo.Domains.Shared;
using Sanguo.Network;
using Sanguo.UI.Chat.Contacts;

namespace Sanguo.UI
{
    public sealed partial class MainCityHudController
    {
        private void BindFriendSpar(ChatContactsPanel panel, GameApp app, CancellationToken token)
        {
            long retryPeer = 0;
            string retryId = null;
            ArenaResult receipt = null;

            panel.SparRequested += async peer =>
            {
                if (_contactsPending != null)
                {
                    panel.ShowSparError(peer, "好友列表更新中，请稍候再试。");
                    return;
                }
                receipt = null;
                if (retryPeer != peer || retryId == null)
                {
                    retryPeer = peer;
                    retryId = app.NewRequestId();
                }

                Task<ArenaResult> pending = null;
                try
                {
                    pending = app.Arena.SparFriendAsync(retryId, peer, token);
                    _contactsPending = pending;
                    var result = await pending;
                    if (panel != _contactsPanel) return;
                    receipt = result;
                    retryId = null;
                    string summary = receipt.Replay.WinnerSide switch
                    {
                        0 => "切磋胜利",
                        1 => "切磋未获胜",
                        _ => "切磋平局"
                    };
                    panel.ShowSparResult(new ChatSparResultViewState
                    {
                        PeerRoleId = peer,
                        Summary = summary,
                        ReportId = receipt.SparRequestId
                    });
                }
                catch (OperationCanceledException) when (token.IsCancellationRequested) { }
                catch (Exception error)
                {
                    if (panel == _contactsPanel)
                        panel.ShowSparError(peer, error is GameApiException ? error.Message : "未能读取切磋战报，请重试。");
                }
                finally
                {
                    if (panel == _contactsPanel && ReferenceEquals(_contactsPending, pending))
                        _contactsPending = null;
                }
            };
            panel.SparReplayRequested += key =>
            {
                if (receipt == null || key != receipt.SparRequestId) return;
                ShowEncounterReport(receipt.Replay, receipt.Presentation, "好友切磋", Array.Empty<AssetAmount>());
            };
        }
    }
}
