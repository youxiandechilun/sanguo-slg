using System;
using UnityEngine;

namespace Sanguo.WorldMap
{
    /// <summary>在地图平面内拖动，并以手指中点为中心缩放正交镜头。</summary>
    public sealed class WorldMapCameraController : MonoBehaviour
    {
        private Camera _camera;
        private WorldMapCoord _coord;
        private Rect _viewport;
        private float _aspect;
        private float _fullMapSize;
        private float _detailSize;
        private int _previousTouchCount;
        private bool _mouseDragging;
        private Vector2 _previousMouse;
        private Vector2 _pressedAt;
        private bool _tapCandidate;

        public Func<Vector2, bool> IsPointerBlockedByUi;
        public event Action<Vector2> MapTapped;

        public void Initialize(Camera target, WorldMapCoord coord)
        {
            _camera = target;
            _coord = coord;
            _camera.orthographic = true;
            _fullMapSize = 0f;
            _previousTouchCount = 0;
            _mouseDragging = false;
            _tapCandidate = false;
            RefreshViewportBounds();
        }

        public void ShowFullMap()
        {
            RefreshViewportBounds();
            _camera.orthographicSize = _fullMapSize;
            _camera.transform.position = ClampPosition(_camera.transform.position);
        }

        public void ShowDetail()
        {
            RefreshViewportBounds();
            _camera.orthographicSize = _detailSize;
            _camera.transform.position = ClampPosition(_camera.transform.position);
        }

        public void ClampView()
        {
            RefreshViewportBounds();
            _camera.orthographicSize = Mathf.Clamp(_camera.orthographicSize, _detailSize, _fullMapSize);
            _camera.transform.position = ClampPosition(_camera.transform.position);
        }

        public Vector3 ClampPosition(Vector3 position)
        {
            float insetX = Mathf.Min(_camera.orthographicSize * _camera.aspect, _coord.WorldWidth * 0.5f);
            float insetY = Mathf.Min(_camera.orthographicSize, _coord.WorldHeight * 0.5f);
            position.x = Mathf.Clamp(position.x, insetX, _coord.WorldWidth - insetX);
            position.y = Mathf.Clamp(position.y, insetY, _coord.WorldHeight - insetY);
            return position;
        }

        // 两个位置使用 Unity 屏幕坐标。倍率为上一帧与当前帧两指间距的比值。
        public void ApplyGesture(Vector2 previousCenter, Vector2 currentCenter, float sizeRatio)
        {
            RefreshViewportBounds();
            var anchor = _camera.ScreenToWorldPoint(previousCenter);
            _camera.orthographicSize = Mathf.Clamp(_camera.orthographicSize * sizeRatio, _detailSize, _fullMapSize);
            var movedAnchor = _camera.ScreenToWorldPoint(currentCenter);
            _camera.transform.position = ClampPosition(_camera.transform.position + (anchor - movedAnchor));
        }

        private void RefreshViewportBounds()
        {
            var viewport = _camera.pixelRect;
            float aspect = Mathf.Max(0.001f, _camera.aspect);
            if (_fullMapSize > 0f && viewport == _viewport && aspect == _aspect) return;

            bool wasFullMap = _fullMapSize > 0f && Mathf.Approximately(_camera.orthographicSize, _fullMapSize);
            _viewport = viewport;
            _aspect = aspect;
            _fullMapSize = 0.5f * Mathf.Max(_coord.WorldHeight, _coord.WorldWidth / aspect);
            // 近景最多按原图一像素对应一个屏幕像素，避免在高分辨率设备继续插值放大。
            float pixelsHigh = Mathf.Max(1f, Mathf.Max(viewport.height, viewport.width / aspect));
            _detailSize = Mathf.Min(_fullMapSize, pixelsHigh / (2f * _coord.PixelsPerUnit));
            _camera.orthographicSize = wasFullMap
                ? _fullMapSize
                : Mathf.Clamp(_camera.orthographicSize, _detailSize, _fullMapSize);
            _camera.transform.position = ClampPosition(_camera.transform.position);
            _previousTouchCount = 0;
            _mouseDragging = false;
            _tapCandidate = false;
        }

        private void Update()
        {
            if (_camera == null) return;
            RefreshViewportBounds();
            int count = Input.touchCount;
            if (count > 0)
            {
                _mouseDragging = false;
                if (count == 1) TrackTap(Input.GetTouch(0));
                else _tapCandidate = false;
                if (count == _previousTouchCount && count <= 2) ApplyTouches(count);
            }
            else if (_previousTouchCount == 0)
            {
                ApplyMouse();
            }
            _previousTouchCount = count;
        }

        private void ApplyTouches(int count)
        {
            Touch first = Input.GetTouch(0);
            if (!IsActive(first)) return;
            Vector2 firstPrevious = first.position - first.deltaPosition;
            if (count == 1)
            {
                if (first.deltaPosition != Vector2.zero && _viewport.Contains(firstPrevious)
                    && (IsPointerBlockedByUi == null || !IsPointerBlockedByUi(firstPrevious)))
                    ApplyGesture(firstPrevious, first.position, 1f);
                return;
            }

            Touch second = Input.GetTouch(1);
            if (!IsActive(second) || (first.deltaPosition == Vector2.zero && second.deltaPosition == Vector2.zero)) return;
            Vector2 secondPrevious = second.position - second.deltaPosition;
            Vector2 previousCenter = (firstPrevious + secondPrevious) * 0.5f;
            Vector2 currentCenter = (first.position + second.position) * 0.5f;
            float oldDistance = Vector2.Distance(firstPrevious, secondPrevious);
            float newDistance = Vector2.Distance(first.position, second.position);
            if (oldDistance >= 1f && newDistance >= 1f && _viewport.Contains(previousCenter))
                ApplyGesture(previousCenter, currentCenter, oldDistance / newDistance);
        }

        private static bool IsActive(Touch touch)
        {
            return touch.phase == TouchPhase.Moved || touch.phase == TouchPhase.Stationary;
        }

        private void ApplyMouse()
        {
            Vector2 position = Input.mousePosition;
            if (Input.GetMouseButtonDown(0))
            {
                StartTap(position);
                _mouseDragging = _tapCandidate;
            }
            if (Input.GetMouseButton(0)) RejectMovedTap(position);
            if (_mouseDragging && Input.GetMouseButton(0) && !Input.GetMouseButtonDown(0) && position != _previousMouse)
                ApplyGesture(_previousMouse, position, 1f);
            if (Input.GetMouseButtonUp(0)) EndTap(position);
            if (!Input.GetMouseButton(0)) _mouseDragging = false;
            _previousMouse = position;
            float scroll = Input.mouseScrollDelta.y;
            if (scroll != 0f && IsMapPosition(position))
                ApplyGesture(position, position, Mathf.Pow(0.85f, scroll));
        }

        private void TrackTap(Touch touch)
        {
            switch (touch.phase)
            {
                case TouchPhase.Began:
                    if (_previousTouchCount == 0) StartTap(touch.position);
                    break;
                case TouchPhase.Moved:
                    RejectMovedTap(touch.position);
                    break;
                case TouchPhase.Ended:
                    EndTap(touch.position);
                    break;
                case TouchPhase.Canceled:
                    _tapCandidate = false;
                    break;
            }
        }

        private void StartTap(Vector2 position)
        {
            _pressedAt = position;
            _tapCandidate = IsMapPosition(position);
        }

        private void RejectMovedTap(Vector2 position)
        {
            if ((position - _pressedAt).sqrMagnitude > 100f) _tapCandidate = false;
        }

        private void EndTap(Vector2 position)
        {
            RejectMovedTap(position);
            bool emit = _tapCandidate && IsMapPosition(position);
            _tapCandidate = false;
            if (emit) MapTapped?.Invoke(position);
        }

        private bool IsMapPosition(Vector2 position) =>
            _viewport.Contains(position) && (IsPointerBlockedByUi == null || !IsPointerBlockedByUi(position));
    }
}
