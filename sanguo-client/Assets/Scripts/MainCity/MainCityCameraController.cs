using System;
using UnityEngine;

namespace Sanguo.MainCity
{
    /// <summary>
    /// 手机横屏主城微幅平移镜头控制器：
    /// - 基于单张主城底图与当前屏幕宽高比，按可配置比例略微放大显示，允许玩家上下左右平滑微移且绝不露黑边；
    /// - 内置丝滑拖拽惯性与点击/滑动位移阈值分离，避免拖动地图时误点建筑；
    /// - 全程零每帧 GC 分配。
    /// </summary>
    public sealed class MainCityCameraController : MonoBehaviour
    {
        private const float TapMaxTravelPixels = 16f;
        private const float InertiaDamping = 9f;
        private const float StopSpeedSq = 0.0004f;
        private const float FocusLerpSpeed = 10f;
        // 严格贴合主城底图边界，避免向上滚屏超出贴图顶部产生 UV Clamp 拉丝
        private const float TopHudOverscanRatio = 0f;

        private Camera _camera;
        private MainCityCoord _coord;
        private float _zoomRatio = 0.82f;
        private float _minZoomRatio = 0.72f;
        private float _maxZoomRatio = 0.92f;
        private Rect _viewport;
        private float _aspect;
        private float _coverSize;

        private bool _pointerDown;
        private bool _isDragging;
        private bool _isHovering;
        private int _activeFingerId = -1;
        private Vector2 _pointerDownScreen;
        private Vector2 _lastPointerScreen;
        private Vector2 _velocityWorld;

        private bool _hasFocusTarget;
        private Vector3 _focusTargetWorld;

        public event Action<Vector2> MapTapped;
        public event Action<Vector2> PointerHoverMoved;
        public event Action PointerHoverCleared;
        public event Action<Vector2> PointerPressed;
        public event Action PointerReleased;
        public Func<Vector2, bool> IsPointerBlockedByUi;

        public float MinX { get; private set; }
        public float MaxX { get; private set; }
        public float MinY { get; private set; }
        public float MaxY { get; private set; }
        public float PanRangeX => Mathf.Max(0f, MaxX - MinX);
        public float PanRangeY => Mathf.Max(0f, MaxY - MinY);

        public void Initialize(Camera target, MainCityCoord coord, float zoomRatio = 0.82f, float minZoomRatio = 0.72f, float maxZoomRatio = 0.92f)
        {
            _camera = target;
            _coord = coord;
            _minZoomRatio = Mathf.Clamp(minZoomRatio, 0.5f, 0.98f);
            _maxZoomRatio = Mathf.Clamp(maxZoomRatio, _minZoomRatio, 1.0f);
            _zoomRatio = Mathf.Clamp(zoomRatio, _minZoomRatio, _maxZoomRatio);
            _camera.orthographic = true;
            _coverSize = 0f;
            _pointerDown = false;
            _isDragging = false;
            _activeFingerId = -1;
            _velocityWorld = Vector2.zero;
            _hasFocusTarget = false;
            RefreshViewportBounds(force: true);
        }

        public void FocusWorldPoint(float worldX, float worldY, bool immediate = true)
        {
            if (_camera == null) return;
            RefreshViewportBounds(force: false);
            var target = ClampPosition(new Vector3(worldX, worldY, _camera.transform.position.z));
            _velocityWorld = Vector2.zero;
            if (immediate)
            {
                _hasFocusTarget = false;
                _camera.transform.position = target;
            }
            else
            {
                _focusTargetWorld = target;
                _hasFocusTarget = true;
            }
        }

        public Vector3 ClampPosition(Vector3 position)
        {
            position.x = Mathf.Clamp(position.x, MinX, MaxX);
            position.y = Mathf.Clamp(position.y, MinY, MaxY);
            return position;
        }

        public void ApplyPanDelta(Vector2 previousScreen, Vector2 currentScreen)
        {
            if (_camera == null) return;
            RefreshViewportBounds(force: false);
            Vector3 prevWorld = _camera.ScreenToWorldPoint(previousScreen);
            Vector3 currWorld = _camera.ScreenToWorldPoint(currentScreen);
            Vector3 delta = prevWorld - currWorld;
            delta.z = 0f;
            _camera.transform.position = ClampPosition(_camera.transform.position + delta);
        }

        public void RefreshViewportBounds(bool force = false)
        {
            if (_camera == null) return;
            Rect viewport = _camera.pixelRect;
            float aspect = Mathf.Max(0.001f, _camera.aspect);
            if (!force && _coverSize > 0f && viewport == _viewport && Mathf.Approximately(aspect, _aspect))
            {
                return;
            }

            _viewport = viewport;
            _aspect = aspect;
            // 确保镜头完全铺满底图且四边无黑边：coverSize 为铺满整张图的最小正交半高
            _coverSize = 0.5f * Mathf.Min(_coord.WorldHeight, _coord.WorldWidth / aspect);
            _camera.orthographicSize = _coverSize * _zoomRatio;

            float halfHeight = _camera.orthographicSize;
            float halfWidth = halfHeight * aspect;
            float topOverscan = halfHeight * 2f * TopHudOverscanRatio;
            MinX = Mathf.Min(halfWidth, _coord.WorldWidth * 0.5f);
            MaxX = Mathf.Max(MinX, _coord.WorldWidth - halfWidth);
            MinY = Mathf.Min(halfHeight, _coord.WorldHeight * 0.5f);
            MaxY = Mathf.Max(MinY, _coord.WorldHeight - halfHeight + topOverscan);

            _camera.transform.position = ClampPosition(_camera.transform.position);
        }

        private void Update()
        {
            if (_camera == null) return;
            RefreshViewportBounds(force: false);

            if (Input.touchCount > 0)
            {
                ProcessTouch();
            }
            else
            {
                ProcessMouse();
            }

            UpdateMotion(Time.unscaledDeltaTime);
        }

        private void ProcessTouch()
        {
            Touch touch = default;
            bool found = false;
            int count = Input.touchCount;
            for (int i = 0; i < count; i++)
            {
                var candidate = Input.GetTouch(i);
                if (_activeFingerId < 0 || candidate.fingerId == _activeFingerId)
                {
                    touch = candidate;
                    found = true;
                    break;
                }
            }
            if (!found) return;

            if (touch.phase == TouchPhase.Began)
            {
                if (_viewport.Contains(touch.position) && !IsBlocked(touch.position))
                {
                    _activeFingerId = touch.fingerId;
                    BeginPointer(touch.position);
                }
                return;
            }

            if (touch.fingerId != _activeFingerId) return;

            if (touch.phase == TouchPhase.Moved)
            {
                MovePointer(touch.position, Time.unscaledDeltaTime);
            }
            else if (touch.phase == TouchPhase.Ended || touch.phase == TouchPhase.Canceled)
            {
                EndPointer(touch.position, touch.phase == TouchPhase.Ended);
                _activeFingerId = -1;
            }
        }

        private void ProcessMouse()
        {
            _activeFingerId = -1;
            Vector2 pos = Input.mousePosition;

            if (Input.GetMouseButtonDown(0))
            {
                if (_viewport.Contains(pos) && !IsBlocked(pos)) BeginPointer(pos);
            }
            else if (_pointerDown && Input.GetMouseButton(0))
            {
                MovePointer(pos, Time.unscaledDeltaTime);
            }
            else if (_pointerDown && Input.GetMouseButtonUp(0))
            {
                EndPointer(pos, allowTap: true);
            }
            else if (_pointerDown && !Input.GetMouseButton(0))
            {
                _pointerDown = false;
                _isDragging = false;
                PointerReleased?.Invoke();
            }
            else if (!_pointerDown)
            {
                if (_viewport.Contains(pos) && !IsBlocked(pos))
                {
                    _isHovering = true;
                    PointerHoverMoved?.Invoke(pos);
                }
                else if (_isHovering)
                {
                    _isHovering = false;
                    PointerHoverCleared?.Invoke();
                }
            }
        }

        private bool IsBlocked(Vector2 screenPos)
        {
            return IsPointerBlockedByUi != null && IsPointerBlockedByUi(screenPos);
        }

        private void BeginPointer(Vector2 screenPos)
        {
            _pointerDown = true;
            _isDragging = false;
            _pointerDownScreen = screenPos;
            _lastPointerScreen = screenPos;
            _velocityWorld = Vector2.zero;
            _hasFocusTarget = false;
            PointerPressed?.Invoke(screenPos);
        }

        private void MovePointer(Vector2 screenPos, float dt)
        {
            if (!_pointerDown || screenPos == _lastPointerScreen) return;
            if (!_isDragging && Vector2.Distance(_pointerDownScreen, screenPos) >= TapMaxTravelPixels)
            {
                _isDragging = true;
                PointerReleased?.Invoke();
            }

            if (_isDragging)
            {
                Vector3 before = _camera.transform.position;
                ApplyPanDelta(_lastPointerScreen, screenPos);
                if (dt > 0.0001f)
                {
                    Vector3 moved = _camera.transform.position - before;
                    Vector2 instantVel = new Vector2(moved.x / dt, moved.y / dt);
                    _velocityWorld = Vector2.Lerp(_velocityWorld, instantVel, 0.55f);
                }
            }
            _lastPointerScreen = screenPos;
        }

        private void EndPointer(Vector2 screenPos, bool allowTap)
        {
            bool wasTap = allowTap && !_isDragging && Vector2.Distance(_pointerDownScreen, screenPos) < TapMaxTravelPixels;
            _pointerDown = false;
            _isDragging = false;
            PointerReleased?.Invoke();
            if (wasTap)
            {
                _velocityWorld = Vector2.zero;
                MapTapped?.Invoke(screenPos);
            }
        }

        private void UpdateMotion(float dt)
        {
            if (_pointerDown || dt <= 0f) return;

            if (_hasFocusTarget)
            {
                Vector3 pos = _camera.transform.position;
                Vector3 next = Vector3.Lerp(pos, _focusTargetWorld, 1f - Mathf.Exp(-FocusLerpSpeed * dt));
                if ((next - _focusTargetWorld).sqrMagnitude < 0.0001f)
                {
                    _camera.transform.position = _focusTargetWorld;
                    _hasFocusTarget = false;
                }
                else
                {
                    _camera.transform.position = ClampPosition(next);
                }
                return;
            }

            if (_velocityWorld.sqrMagnitude > StopSpeedSq)
            {
                Vector3 pos = _camera.transform.position;
                pos.x += _velocityWorld.x * dt;
                pos.y += _velocityWorld.y * dt;
                Vector3 clamped = ClampPosition(pos);
                // 撞边时立即清零该轴惯性
                if (!Mathf.Approximately(clamped.x, pos.x)) _velocityWorld.x = 0f;
                if (!Mathf.Approximately(clamped.y, pos.y)) _velocityWorld.y = 0f;
                _camera.transform.position = clamped;

                float damp = Mathf.Exp(-InertiaDamping * dt);
                _velocityWorld *= damp;
                if (_velocityWorld.sqrMagnitude <= StopSpeedSq)
                {
                    _velocityWorld = Vector2.zero;
                }
            }
        }
    }
}
