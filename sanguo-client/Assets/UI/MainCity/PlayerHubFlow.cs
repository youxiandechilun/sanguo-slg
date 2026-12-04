using System;
using System.Collections.Generic;
using System.Globalization;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.App;
using Sanguo.Domains.Shared;
using Sanguo.Network;
using Sanguo.UI.PlayerHub;
using Recruit = Sanguo.UI.PlayerHub.Recruit;
using UnityEngine.UIElements;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow : IDisposable
    {
        private readonly GameApp _app;
        private readonly VisualElement _host;
        private readonly Action<string> _feedback;
        private IDisposable _panel;
        private CancellationTokenSource _panelLifetime;
        private Task _pending;
        private Action<string> _showError;
        private Action<bool, string> _setPending;
        private Func<CancellationToken, Task> _retry;
        private Action _onClose;
        private Recruit.RecruitPanel _activeRecruitPanel;
        private bool _activeSubPage;

        public bool IsRecruitOpen => _activeRecruitPanel != null && _activeRecruitPanel.IsVisible;
        public bool IsSubPageOpen => IsRecruitOpen || (_activeSubPage && _panel != null);
        public event Action SubPageStateChanged;

        public bool HandleRecruitBackNavigation()
        {
            if (_activeRecruitPanel != null && _activeRecruitPanel.HandleBackNavigation()) return true;
            if (_activeSubPage && _panel != null)
            {
                Close();
                return true;
            }
            return false;
        }

        public PlayerHubFlow(GameApp app, VisualElement host, Action<string> feedback)
        {
            _app = app;
            _host = host;
            _feedback = feedback;
        }

        private void Attach(IDisposable panel, Action<string> showError, Action<bool, string> setPending, Action onClose = null, bool isSubPage = false)
        {
            Close();
            _panel = panel;
            _activeSubPage = isSubPage;
            _panelLifetime = new CancellationTokenSource();
            _showError = showError;
            _setPending = setPending;
            _onClose = onClose;
            if (isSubPage) SubPageStateChanged?.Invoke();
        }

        private void Close()
        {
            bool wasSubPage = _activeSubPage;
            _activeSubPage = false;
            _panelLifetime?.Cancel();
            _panelLifetime?.Dispose();
            _panelLifetime = null;
            _onClose?.Invoke();
            _onClose = null;
            _panel?.Dispose();
            _panel = null;
            _pending = null;
            _retry = null;
            if (wasSubPage) SubPageStateChanged?.Invoke();
        }

        private async void Run(Func<CancellationToken, Task> operation)
        {
            if (_panelLifetime == null || (_pending != null && !_pending.IsCompleted)) return;
            var owner = _panelLifetime;
            var token = owner.Token;
            _retry = operation;
            _setPending(true, null);
            try
            {
                _pending = operation(token);
                await _pending;
            }
            catch (OperationCanceledException) when (token.IsCancellationRequested) { }
            catch (Exception error)
            {
                if (owner == _panelLifetime)
                    _showError(error is GameApiException or ArgumentException ? error.Message : "无法完成这次请求，请重试。");
            }
            finally
            {
                if (owner == _panelLifetime)
                {
                    _pending = null;
                    _setPending(false, null);
                }
            }
        }

        private void Retry()
        {
            if (_retry != null) Run(_retry);
        }

        private string ItemName(string itemId)
        {
            if (itemId == "account_exp") return "主公经验";
            return _app.Config.Items.TryGetValue(itemId, out var item) ? item.Name : itemId;
        }

        private IReadOnlyList<PlayerHubReward> Rewards(IReadOnlyList<AssetAmount> amounts)
        {
            var rewards = new PlayerHubReward[amounts.Count];
            for (int i = 0; i < rewards.Length; i++)
                rewards[i] = new PlayerHubReward(ItemName(amounts[i].ItemId), amounts[i].Quantity);
            return rewards;
        }

        private static long ParseIdentity(string text)
        {
            if (long.TryParse(text, NumberStyles.None, CultureInfo.InvariantCulture, out long id) && id > 0)
                return id;
            throw new ArgumentException("无效的记录编号。");
        }

        private static string BeijingTime(DateTimeOffset moment) => moment == default
            ? string.Empty : moment.ToOffset(TimeSpan.FromHours(8)).ToString("MM-dd HH:mm", CultureInfo.InvariantCulture);

        public void Dispose() => Close();
    }
}
