using System;
using System.Threading;
using System.Threading.Tasks;

namespace Sanguo.Core
{
    public sealed class AppLifecycleCoordinator : IDisposable
    {
        private readonly Action<bool> _foregroundChanged;
        private readonly Func<CancellationToken, Task> _resume;
        private CancellationTokenSource _foreground = new CancellationTokenSource();
        private bool _disposed;

        public AppLifecycleCoordinator(Action<bool> foregroundChanged, Func<CancellationToken, Task> resume)
        {
            _foregroundChanged = foregroundChanged ?? throw new ArgumentNullException(nameof(foregroundChanged));
            _resume = resume ?? throw new ArgumentNullException(nameof(resume));
        }

        public bool IsForeground => _foreground != null;
        public event Action<Exception> ResumeFailed;

        public void SetPaused(bool paused)
        {
            if (_disposed || paused == !IsForeground)
                return;

            if (paused)
            {
                StopForeground();
                _foregroundChanged(false);
                return;
            }

            _foreground = new CancellationTokenSource();
            _foregroundChanged(true);
            RefreshForeground();
        }

        public void RefreshForeground()
        {
            if (!_disposed && _foreground != null)
                _ = ResumeAsync(_foreground.Token);
        }

        private async Task ResumeAsync(CancellationToken token)
        {
            try
            {
                await _resume(token);
            }
            catch (OperationCanceledException) when (token.IsCancellationRequested)
            {
            }
            catch (Exception error)
            {
                if (!token.IsCancellationRequested)
                    ResumeFailed?.Invoke(error);
            }
        }

        private void StopForeground()
        {
            var foreground = _foreground;
            _foreground = null;
            foreground?.Cancel();
            foreground?.Dispose();
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;
            StopForeground();
        }
    }
}
