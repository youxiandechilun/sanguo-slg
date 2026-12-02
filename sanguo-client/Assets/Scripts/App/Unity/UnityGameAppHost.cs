using System;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Config;
using Sanguo.Core;
using UnityEngine;

namespace Sanguo.App
{
    [DisallowMultipleComponent]
    public sealed class UnityGameAppHost : MonoBehaviour
    {
        private readonly CancellationTokenSource _lifetime = new CancellationTokenSource();
        private bool _initializing;
        private bool _paused;

        public GameApp App { get; private set; }

        public async Task<GameApp> InitializeAsync(GameEnvironment environment, IConfigSource source = null)
        {
            if (App != null || _initializing)
                throw new InvalidOperationException("客户端已初始化或正在初始化。");

            _initializing = true;
            try
            {
                App = await GameApp.CreateAsync(environment, source ?? StreamingConfigSource.CreateForCurrentPlayer(),
                    _lifetime.Token);
                if (Application.isMobilePlatform) Application.targetFrameRate = 60;
                App.Lifecycle.SetPaused(_paused);
                RefreshViewport();
                return App;
            }
            finally
            {
                _initializing = false;
            }
        }

        private void Update()
        {
            if (App == null) return;
            RefreshViewport();
            App.Tick(Time.unscaledDeltaTime);
        }

        private void OnApplicationPause(bool paused)
        {
            _paused = paused;
            App?.Lifecycle.SetPaused(paused);
        }

        private void RefreshViewport()
        {
            var safe = Screen.safeArea;
            App.UpdateViewport(Screen.width, Screen.height, new ViewportRect(safe.x, safe.y, safe.width, safe.height));
        }

        private void OnDestroy()
        {
            _lifetime.Cancel();
            _lifetime.Dispose();
            App?.Dispose();
            App = null;
        }
    }
}
