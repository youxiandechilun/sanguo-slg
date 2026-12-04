using System;
using System.Threading.Tasks;
using Sanguo.App;
using Sanguo.Core;
using UnityEngine;
using UnityEngine.SceneManagement;

namespace Sanguo.UI
{
    public static class LoginSessionState
    {
        private static UnityGameAppHost _host;
        private static Task<GameApp> _initialization;

        public static GameApp App => _host == null ? null : _host.App;
        public static bool IsOnlineSession => App?.Account.Store.Snapshot.Session != null;
        internal static LocalPlayerSettings Settings { get; private set; }

        public static async Task<GameApp> GetAppAsync(string address)
        {
            if (App != null && App.Environment.HttpBase != new Uri(address, UriKind.Absolute))
                throw new InvalidOperationException("服务器地址已变更，请重新启动客户端。");
            if (_initialization == null) _initialization = InitializeAsync(address);

            try
            {
                return await _initialization;
            }
            catch
            {
                _initialization = null;
                throw;
            }
        }

        private static async Task<GameApp> InitializeAsync(string address)
        {
            bool isLoopback = Uri.TryCreate(address, UriKind.Absolute, out var uri) && uri.IsLoopback;
            var environment = Debug.isDebugBuild || Application.isEditor || isLoopback
                ? GameEnvironment.Development(address)
                : GameEnvironment.Production(address);
            var owner = new GameObject(nameof(UnityGameAppHost));
            UnityEngine.Object.DontDestroyOnLoad(owner);
            _host = owner.AddComponent<UnityGameAppHost>();
            try
            {
                var app = await _host.InitializeAsync(environment);
                Settings = new LocalPlayerSettings(app.Config);
                Settings.Apply();
                app.SessionExpired += ReturnToLogin;
                return app;
            }
            catch
            {
                if (owner != null && Application.isPlaying) UnityEngine.Object.Destroy(owner);
                throw;
            }
        }

        private static void ReturnToLogin()
        {
            if (SceneManager.GetActiveScene().name != "Login" && Application.CanStreamedLevelBeLoaded("Login"))
                SceneManager.LoadScene("Login", LoadSceneMode.Single);
        }

        public static void SignOut()
        {
            PlayerPrefs.DeleteKey("sanguo_login_credential_v1");
            PlayerPrefs.DeleteKey("sanguo_login_credential_exp_v1");
            PlayerPrefs.Save();

            var host = _host;
            if (host != null && host.App != null)
            {
                host.App.SessionExpired -= ReturnToLogin;
            }
            _host = null;
            _initialization = null;
            Settings = null;
            if (host != null && Application.isPlaying)
            {
                UnityEngine.Object.Destroy(host.gameObject);
            }
            ReturnToLogin();
        }

        [RuntimeInitializeOnLoadMethod(RuntimeInitializeLoadType.SubsystemRegistration)]
        private static void Reset()
        {
            _host = null;
            _initialization = null;
            Settings = null;
        }
    }
}
