using UnityEngine;
using UnityEngine.UIElements;
#if UNITY_ANDROID && !UNITY_EDITOR
using UnityEngine.Android;
#endif

namespace Sanguo.UI
{
    public partial class LoginSceneController
    {
        private VisualElement _safeAreaMainUi;
        private VisualElement _safeAreaToastHost;
        private VisualElement[] _safeAreaModals;
        private IVisualElementScheduledItem _safeAreaRefresh;
        private Vector4 _appliedSafeAreaInsets;

        private void BindSafeArea()
        {
            if (!Application.isPlaying) return;

            _safeAreaMainUi = _root.Q<VisualElement>("loginMainUi");
            _safeAreaToastHost = _root.Q<VisualElement>("loginToastHost");
            _safeAreaModals = new[] { _authModal, _serverModal, _noticeModal, _updateModal };
            _appliedSafeAreaInsets = new Vector4(-1f, -1f, -1f, -1f);
            _safeAreaRefresh = _root.schedule.Execute(RefreshSafeArea).Every(250);
            RefreshSafeArea();
        }

        private void OnDisable()
        {
            _safeAreaRefresh?.Pause();
            _safeAreaRefresh = null;
#if UNITY_ANDROID && !UNITY_EDITOR
            _androidSafeAreaBinding++;
            _androidSafeAreaPending = false;
            _androidSafeAreaDirty = true;
            _androidSafeArea = default;
#endif
        }

        private void RefreshSafeArea()
        {
            IPanel panel = _root.panel;
            int width = Screen.width;
            int height = Screen.height;
            if (panel == null || width <= 0 || height <= 0) return;

            Rect screenSafeArea = Screen.safeArea;
            Rect safeArea = screenSafeArea.width > 0f && screenSafeArea.height > 0f
                ? Rect.MinMaxRect(screenSafeArea.xMin, height - screenSafeArea.yMax,
                    screenSafeArea.xMax, height - screenSafeArea.yMin)
                : new Rect(0f, 0f, width, height);
#if UNITY_ANDROID && !UNITY_EDITOR
            safeArea = ApplyAndroidSafeArea(safeArea, new Vector2Int(width, height));
#endif

            Vector2 origin = RuntimePanelUtils.ScreenToPanel(panel, Vector2.zero);
            Vector2 end = RuntimePanelUtils.ScreenToPanel(panel, new Vector2(width, height));
            Vector2 safeOrigin = RuntimePanelUtils.ScreenToPanel(panel, safeArea.min);
            Vector2 safeEnd = RuntimePanelUtils.ScreenToPanel(panel, safeArea.max);
            var insets = new Vector4(
                Mathf.Max(0f, safeOrigin.x - origin.x),
                Mathf.Max(0f, safeOrigin.y - origin.y),
                Mathf.Max(0f, end.x - safeEnd.x),
                Mathf.Max(0f, end.y - safeEnd.y));
            if (insets == _appliedSafeAreaInsets) return;

            _appliedSafeAreaInsets = insets;
            ApplyPositionInsets(_safeAreaMainUi, insets);
            ApplyPositionInsets(_safeAreaToastHost, insets);
            foreach (VisualElement modal in _safeAreaModals)
            {
                if (modal == null) continue;
                // 遮罩仍覆盖整个屏幕，仅对弹窗内容区域预留边距。
                modal.style.paddingLeft = insets.x;
                modal.style.paddingTop = insets.y;
                modal.style.paddingRight = insets.z;
                modal.style.paddingBottom = insets.w;
            }
        }

        private static void ApplyPositionInsets(VisualElement element, Vector4 insets)
        {
            if (element == null) return;
            element.style.left = insets.x;
            element.style.top = insets.y;
            element.style.right = insets.z;
            element.style.bottom = insets.w;
        }

#if UNITY_ANDROID && !UNITY_EDITOR
        private Vector2Int _androidSafeAreaScreenSize;
        private Rect _lastUnitySafeArea;
        private Rect _androidSafeArea;
        private int _androidSafeAreaBinding;
        private bool _androidSafeAreaPending;
        private bool _androidSafeAreaDirty = true;
        private bool _androidSafeAreaUnavailable;

        private void OnApplicationPause(bool paused)
        {
            if (paused || _safeAreaRefresh == null) return;
            _androidSafeAreaDirty = true;
            RefreshSafeArea();
        }

        private Rect ApplyAndroidSafeArea(Rect unitySafeArea, Vector2Int screenSize)
        {
            if (screenSize != _androidSafeAreaScreenSize)
            {
                _androidSafeAreaScreenSize = screenSize;
                _androidSafeArea = default;
                _androidSafeAreaDirty = true;
            }
            if (unitySafeArea != _lastUnitySafeArea)
            {
                _lastUnitySafeArea = unitySafeArea;
                _androidSafeAreaDirty = true;
            }
            if (_androidSafeAreaDirty && !_androidSafeAreaPending && !_androidSafeAreaUnavailable)
                RequestAndroidSafeArea();
            if (_androidSafeArea.width <= 0f || _androidSafeArea.height <= 0f) return unitySafeArea;

            // 原生 Surface 像素与 Unity 渲染分辨率可能不同，按各边比例映射后取交集。
            Rect combined = Rect.MinMaxRect(
                Mathf.Max(unitySafeArea.xMin, _androidSafeArea.xMin * screenSize.x),
                Mathf.Max(unitySafeArea.yMin, _androidSafeArea.yMin * screenSize.y),
                Mathf.Min(unitySafeArea.xMax, _androidSafeArea.xMax * screenSize.x),
                Mathf.Min(unitySafeArea.yMax, _androidSafeArea.yMax * screenSize.y));
            return combined.width > 0f && combined.height > 0f ? combined : unitySafeArea;
        }

        private void RequestAndroidSafeArea()
        {
            _androidSafeAreaDirty = false;
            _androidSafeAreaPending = true;
            int binding = _androidSafeAreaBinding;

            AndroidApplication.InvokeOnUIThread(() =>
            {
                int[] snapshot = null;
                string error = null;
                try
                {
                    AndroidJavaObject activity = AndroidApplication.currentActivity;
                    AndroidJavaObject player = AndroidApplication.unityPlayer;
                    if (activity != null && player != null)
                    {
                        using var surface = player.Call<AndroidJavaObject>("getSurfaceView");
                        if (surface != null)
                        {
                            using var bridge = new AndroidJavaClass("com.sanguo.slg.LoginWindowInsets");
                            snapshot = bridge.CallStatic<int[]>("read", activity, surface);
                        }
                    }
                }
                catch (AndroidJavaException exception)
                {
                    error = exception.Message;
                }

                AndroidApplication.InvokeOnUnityMainThread(() => ReceiveAndroidSafeArea(binding, snapshot, error));
            });
        }

        private void ReceiveAndroidSafeArea(int binding, int[] snapshot, string error)
        {
            if (binding != _androidSafeAreaBinding) return;
            _androidSafeAreaPending = false;
            if (error != null)
            {
                _androidSafeAreaUnavailable = true;
                Debug.LogWarning($"Android 登录窗口安全区读取失败。{error}");
                return;
            }
            if (snapshot == null || snapshot.Length != 6 || snapshot[0] <= 0 || snapshot[1] <= 0)
            {
                _androidSafeAreaDirty = true;
                return;
            }
            if (_androidSafeAreaDirty) return;

            _androidSafeArea = Rect.MinMaxRect(
                (float)snapshot[2] / snapshot[0], (float)snapshot[3] / snapshot[1],
                (float)snapshot[4] / snapshot[0], (float)snapshot[5] / snapshot[1]);
            RefreshSafeArea();
        }
#endif
    }
}
