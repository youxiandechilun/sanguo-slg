using System;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub
{
    public readonly struct PlayerHubReward
    {
        public string Name { get; }
        public long Quantity { get; }

        public PlayerHubReward(string name, long quantity)
        {
            Name = name ?? string.Empty;
            Quantity = quantity;
        }
    }

    public enum PlayerHubPresentation
    {
        Modal,
        LargeModal,
        SubPage
    }

    public sealed class PlayerHubShell : IDisposable
    {
        private const string TemplateResourcePath = "SanguoPlayerHubShell";

        private const string RootElementName = "playerHubRoot";
        private const string ScrimElementName = "playerHubScrim";
        private const string FrameElementName = "playerHubFrame";
        private const string TitleElementName = "playerHubTitle";
        private const string CloseElementName = "playerHubClose";
        private const string StatusBoxElementName = "playerHubStatusBox";
        private const string StatusElementName = "playerHubStatus";
        private const string RetryElementName = "playerHubRetry";
        private const string BodyElementName = "playerHubBody";

        private const string RootClass = "player-hub-root";
        private const string ScrimClass = "player-hub-scrim";
        private const string FrameClass = "player-hub-frame";
        private const string TitleClass = "player-hub-title";
        private const string StatusClass = "player-hub-status";
        private const string StatusErrorClass = "player-hub-status--error";
        private const string BodyClass = "player-hub-body";
        private const string HiddenClass = "player-hub-hidden";
        private const string SubPageRootClass = "player-hub-root--subpage";
        private const string SubPageFrameClass = "player-hub-frame--subpage";
        private const string LargeModalFrameClass = "player-hub-frame--large";

        private const string DefaultCloseText = "关闭";
        private const string DefaultRetryText = "重试";
        private const string DefaultLoadingMessage = "正在加载……";
        private const string DefaultErrorMessage = "加载失败，请稍后重试。";
        private const string DefaultPendingMessage = "正在处理……";

        private readonly TemplateContainer _container;
        private readonly VisualElement _scrim;
        private readonly VisualElement _statusBox;
        private readonly VisualElement _statusStyleTarget;
        private readonly Label _statusLabel;
        private readonly Button _closeButton;
        private readonly Button _retryButton;
        private readonly VisualElement _body;

        private bool _isVisible;
        private bool _isPending;
        private bool _isLoading;
        private bool _isError;
        private bool _disposed;

        private string _pendingMessage;
        private string _loadingMessage;
        private string _errorMessage;

        public VisualElement Body => _body;
        public bool IsPending => _isPending;

        public event Action CloseRequested;
        public event Action RetryRequested;

        private PlayerHubShell(
            TemplateContainer container,
            VisualElement root,
            VisualElement scrim,
            VisualElement frame,
            Label titleLabel,
            Button closeButton,
            VisualElement statusBox,
            Label statusLabel,
            Button retryButton,
            VisualElement body,
            string title,
            PlayerHubPresentation presentation)
        {
            _container = container;
            _scrim = scrim;
            _statusBox = statusBox;
            _statusLabel = statusLabel;
            _closeButton = closeButton;
            _retryButton = retryButton;
            _body = body;

            _container.pickingMode = PickingMode.Ignore;
            _container.style.position = Position.Absolute;
            _container.style.left = 0f;
            _container.style.right = 0f;
            _container.style.top = 0f;
            _container.style.bottom = 0f;

            root.AddToClassList(RootClass);
            scrim.AddToClassList(ScrimClass);
            frame.AddToClassList(FrameClass);
            if (presentation == PlayerHubPresentation.SubPage)
            {
                root.AddToClassList(SubPageRootClass);
                frame.AddToClassList(SubPageFrameClass);
            }
            else if (presentation == PlayerHubPresentation.LargeModal)
            {
                frame.AddToClassList(LargeModalFrameClass);
            }
            titleLabel.AddToClassList(TitleClass);
            body.AddToClassList(BodyClass);

            if (statusLabel.ClassListContains(StatusClass))
            {
                _statusStyleTarget = statusLabel;
            }
            else
            {
                statusBox.AddToClassList(StatusClass);
                _statusStyleTarget = statusBox;
            }

            scrim.pickingMode = PickingMode.Position;
            frame.pickingMode = PickingMode.Position;

            titleLabel.text = title ?? string.Empty;
            if (string.IsNullOrEmpty(closeButton.text))
            {
                closeButton.text = DefaultCloseText;
            }

            if (string.IsNullOrEmpty(retryButton.text))
            {
                retryButton.text = DefaultRetryText;
            }

            _closeButton.clicked += OnCloseClicked;
            _retryButton.clicked += OnRetryClicked;
            _scrim.RegisterCallback<PointerDownEvent>(OnScrimPointerDown);
            _scrim.RegisterCallback<ClickEvent>(OnScrimClick);
            _scrim.RegisterCallback<WheelEvent>(OnScrimWheel);
            _body.RegisterCallback<GeometryChangedEvent>(OnBodyGeometryChanged);

            RefreshView();
        }

        public static PlayerHubShell TryMount(
            VisualElement host,
            string title,
            PlayerHubPresentation presentation = PlayerHubPresentation.Modal)
        {
            if (host == null)
            {
                return null;
            }

            VisualTreeAsset template = Resources.Load<VisualTreeAsset>(TemplateResourcePath);
            if (template == null)
            {
                return null;
            }

            TemplateContainer container = template.Instantiate();
            if (container == null)
            {
                return null;
            }

            VisualElement root = container.Q<VisualElement>(RootElementName);
            if (root == null)
            {
                return null;
            }

            VisualElement scrim = root.Q<VisualElement>(ScrimElementName);
            VisualElement frame = root.Q<VisualElement>(FrameElementName);
            Label titleLabel = root.Q<Label>(TitleElementName);
            Button closeButton = root.Q<Button>(CloseElementName);
            VisualElement statusBox = root.Q<VisualElement>(StatusBoxElementName);
            Label statusLabel = root.Q<Label>(StatusElementName);
            Button retryButton = root.Q<Button>(RetryElementName);
            VisualElement body = root.Q<VisualElement>(BodyElementName);

            if (scrim == null ||
                frame == null ||
                titleLabel == null ||
                closeButton == null ||
                statusBox == null ||
                statusLabel == null ||
                retryButton == null ||
                body == null)
            {
                return null;
            }

            PlayerHubShell shell = new PlayerHubShell(
                container,
                root,
                scrim,
                frame,
                titleLabel,
                closeButton,
                statusBox,
                statusLabel,
                retryButton,
                body,
                title,
                presentation);

            if (presentation == PlayerHubPresentation.SubPage)
            {
                var topBar = host.Q<VisualElement>("topBar");
                int topBarIndex = topBar != null ? host.IndexOf(topBar) : -1;
                if (topBarIndex >= 0) host.Insert(topBarIndex, container);
                else host.Add(container);
            }
            else
            {
                host.Add(container);
            }
            return shell;
        }

        public void Show()
        {
            if (_disposed)
            {
                return;
            }

            _isVisible = true;
            _isLoading = false;
            _isError = false;
            _loadingMessage = null;
            _errorMessage = null;
            UiScrollDragHelper.AttachAllInSubtree(_container);
            RefreshView();
        }

        public void ShowLoading(string message)
        {
            if (_disposed)
            {
                return;
            }

            _isVisible = true;
            _isLoading = true;
            _isError = false;
            _errorMessage = null;
            _loadingMessage = string.IsNullOrWhiteSpace(message) ? DefaultLoadingMessage : message;
            RefreshView();
        }

        public void ShowError(string message)
        {
            if (_disposed)
            {
                return;
            }

            _isVisible = true;
            _isError = true;
            _isLoading = false;
            _loadingMessage = null;
            _errorMessage = string.IsNullOrWhiteSpace(message) ? DefaultErrorMessage : message;
            RefreshView();
        }

        public void SetPending(bool isPending, string message = null)
        {
            if (_disposed)
            {
                return;
            }

            _isPending = isPending;
            if (isPending)
            {
                _isError = false;
                _isLoading = false;
                _errorMessage = null;
                _loadingMessage = null;
                _pendingMessage = string.IsNullOrWhiteSpace(message) ? DefaultPendingMessage : message;
            }
            else
            {
                _pendingMessage = null;
            }

            RefreshView();
        }

        public void Hide()
        {
            if (_disposed)
            {
                return;
            }

            _isVisible = false;
            _isPending = false;
            _isLoading = false;
            _isError = false;
            _pendingMessage = null;
            _loadingMessage = null;
            _errorMessage = null;
            UiScrollDragHelper.AttachAllInSubtree(_container);
            RefreshView();
        }

        public void Dispose()
        {
            if (_disposed)
            {
                return;
            }

            _disposed = true;
            _isVisible = false;
            _isPending = false;
            _isLoading = false;
            _isError = false;
            _pendingMessage = null;
            _loadingMessage = null;
            _errorMessage = null;

            _closeButton.clicked -= OnCloseClicked;
            _retryButton.clicked -= OnRetryClicked;
            _scrim.UnregisterCallback<PointerDownEvent>(OnScrimPointerDown);
            _scrim.UnregisterCallback<ClickEvent>(OnScrimClick);
            _scrim.UnregisterCallback<WheelEvent>(OnScrimWheel);
            _body.UnregisterCallback<GeometryChangedEvent>(OnBodyGeometryChanged);

            CloseRequested = null;
            RetryRequested = null;

            _container.RemoveFromHierarchy();
        }

        private void RefreshView()
        {
            _container.style.display = _isVisible ? DisplayStyle.Flex : DisplayStyle.None;
            ToggleClass(_container, HiddenClass, !_isVisible);

            _body.SetEnabled(!_isPending);

            bool showStatus = false;
            bool isErrorStyle = false;
            bool showRetry = false;
            string statusText = string.Empty;

            if (_isError)
            {
                showStatus = true;
                isErrorStyle = true;
                statusText = _errorMessage ?? DefaultErrorMessage;
                showRetry = !_isPending;
            }
            else if (_isPending)
            {
                showStatus = true;
                statusText = _pendingMessage ?? DefaultPendingMessage;
            }
            else if (_isLoading)
            {
                showStatus = true;
                statusText = _loadingMessage ?? DefaultLoadingMessage;
            }

            _statusLabel.text = statusText;
            SetElementVisible(_statusBox, showStatus);
            ToggleClass(_statusStyleTarget, StatusErrorClass, isErrorStyle);

            SetElementVisible(_retryButton, showRetry);
            _retryButton.SetEnabled(showRetry);
        }

        private void OnCloseClicked()
        {
            if (_disposed)
            {
                return;
            }

            CloseRequested?.Invoke();
        }

        private void OnRetryClicked()
        {
            if (_disposed || _isPending || !_isError)
            {
                return;
            }

            RetryRequested?.Invoke();
        }

        private static void OnScrimPointerDown(PointerDownEvent evt)
        {
            evt.StopPropagation();
        }

        private static void OnScrimClick(ClickEvent evt)
        {
            evt.StopPropagation();
        }

        private static void OnScrimWheel(WheelEvent evt)
        {
            evt.StopPropagation();
        }

        private void OnBodyGeometryChanged(GeometryChangedEvent evt)
        {
            if (!_disposed && _isVisible)
            {
                UiScrollDragHelper.AttachAllInSubtree(_body);
            }
        }

        private static void SetElementVisible(VisualElement element, bool visible)
        {
            element.style.display = visible ? StyleKeyword.Null : DisplayStyle.None;
            ToggleClass(element, HiddenClass, !visible);
        }

        private static void ToggleClass(VisualElement element, string className, bool active)
        {
            if (active)
            {
                element.AddToClassList(className);
            }
            else
            {
                element.RemoveFromClassList(className);
            }
        }
    }
}
