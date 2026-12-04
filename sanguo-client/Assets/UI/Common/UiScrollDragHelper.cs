using System;
using System.Collections.Generic;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI
{
    /// <summary>
    /// 统一桌面端与移动端 ScrollView 鼠标点击按住拖拽滚动辅助器：
    /// - 支持在 UIDocument 根节点通过 InstallGlobal 自动覆盖全游戏所有静态与动态 ScrollView / ListView；
    /// - 修复 Unity 6 UI Toolkit 两大核心桌面端拖拽痛点：
    ///   1) 当用户在 ScrollView 内的 Button/卡片上按下时，Button.clickable 会立即 CapturePointer，
    ///      导致 PointerMoveEvent 由 PointerCaptureDispatchingStrategy 直发给捕获者而跳过祖先 ScrollView；
    ///      本辅助器会在按下期间沿目标祖先链临时监听 Move/Up/Cancel，一旦位移达到阈值立即由 ScrollView
    ///      接管 CapturePointer 并取消子按钮误点击；
    ///   2) 修复 Windows Standalone 下 PointerMoveEvent.pressedButtons 可能为 0 导致拖拽被误中断的问题，
    ///      结合 Input.GetMouseButton(0) 确保“按住必可拖、松手必停止”，杜绝悬停自动滑动；
    /// - 放行 TextField / Slider / Scroller 原生交互，既可按住内容区拖拽，也可拖动可见滚动条滑块与音量条。
    /// </summary>
    public static class UiScrollDragHelper
    {
        private const string AttachedClass = "sg-scroll-drag-attached";
        private const string GlobalInstalledClass = "sg-scroll-drag-global";
        private const float DragThresholdPixels = 6f;
        private const float DefaultWheelSize = 260f;

        /// <summary>
        /// 仅供 EditMode 单元测试覆写鼠标左键按住状态（生产运行时恒为 null）。
        /// </summary>
        public static Func<bool> MouseButtonZeroHeldOverride;

        /// <summary>
        /// 在场景 UI 根节点安装全局懒绑定：每当用户在任意 ScrollView（含 ListView 内部与动态新挂载面板）
        /// 上按下左键或触摸时，自动补挂 DragScrollManipulator 并让本次按住立即生效。
        /// </summary>
        public static void InstallGlobal(VisualElement root, float wheelScrollSize = DefaultWheelSize)
        {
            if (root == null) return;
            if (root.ClassListContains(GlobalInstalledClass)) return;

            root.AddToClassList(GlobalInstalledClass);
            AttachAllInSubtree(root, wheelScrollSize);
            root.RegisterCallback<PointerDownEvent>(evt =>
            {
                if (evt.button != 0) return;
                var ve = evt.target as VisualElement;
                if (ve == null) return;

                // 向上查找目标所在的所有 ScrollView；若先命中 Scroller / Slider / TextField 则不干预
                for (var cur = ve; cur != null; cur = cur.parent)
                {
                    if (cur is TextField or Slider or Scroller)
                    {
                        return;
                    }

                    if (cur is ScrollView sv)
                    {
                        var manipulator = EnsureAttached(sv, wheelScrollSize, out bool newlyAttached);
                        if (newlyAttached && manipulator != null)
                        {
                            manipulator.BeginFromGlobalDown(evt);
                        }
                        return;
                    }
                }
            }, TrickleDown.TrickleDown);
        }

        public static void Attach(ScrollView scrollView, float wheelScrollSize = DefaultWheelSize)
        {
            EnsureAttached(scrollView, wheelScrollSize, out _);
        }

        public static void AttachAllInSubtree(VisualElement root, float wheelScrollSize = DefaultWheelSize)
        {
            if (root == null) return;
            root.Query<ScrollView>().ForEach(sv => Attach(sv, wheelScrollSize));
        }

        private static DragScrollManipulator EnsureAttached(ScrollView scrollView, float wheelScrollSize, out bool newlyAttached)
        {
            newlyAttached = false;
            if (scrollView == null) return null;
            if (scrollView.ClassListContains(AttachedClass)) return null;

            scrollView.AddToClassList(AttachedClass);
            scrollView.mouseWheelScrollSize = wheelScrollSize;
            scrollView.touchScrollBehavior = ScrollView.TouchScrollBehavior.Clamped;
            var manipulator = new DragScrollManipulator(scrollView);
            scrollView.AddManipulator(manipulator);
            newlyAttached = true;
            return manipulator;
        }

        private sealed class DragScrollManipulator : Manipulator
        {
            private readonly ScrollView _scroll;
            private readonly List<VisualElement> _trackedTargets = new List<VisualElement>(6);
            private bool _pointerDown;
            private bool _dragging;
            private bool _suppressClick;
            private int _pointerId = -1;
            private bool _isTouchPointer;
            private Vector2 _startPos;
            private Vector2 _startOffset;

            public DragScrollManipulator(ScrollView scroll)
            {
                _scroll = scroll;
            }

            internal void BeginFromGlobalDown(PointerDownEvent evt)
            {
                OnPointerDown(evt);
            }

            protected override void RegisterCallbacksOnTarget()
            {
                target.RegisterCallback<PointerDownEvent>(OnPointerDown, TrickleDown.TrickleDown);
                target.RegisterCallback<PointerMoveEvent>(OnPointerMove, TrickleDown.TrickleDown);
                target.RegisterCallback<PointerUpEvent>(OnPointerUp, TrickleDown.TrickleDown);
                target.RegisterCallback<PointerCancelEvent>(OnPointerCancel, TrickleDown.TrickleDown);
                target.RegisterCallback<PointerCaptureOutEvent>(OnPointerCaptureOut);
                target.RegisterCallback<ClickEvent>(OnClick, TrickleDown.TrickleDown);
            }

            protected override void UnregisterCallbacksFromTarget()
            {
                UnbindTrackedTargets();
                target.UnregisterCallback<PointerDownEvent>(OnPointerDown, TrickleDown.TrickleDown);
                target.UnregisterCallback<PointerMoveEvent>(OnPointerMove, TrickleDown.TrickleDown);
                target.UnregisterCallback<PointerUpEvent>(OnPointerUp, TrickleDown.TrickleDown);
                target.UnregisterCallback<PointerCancelEvent>(OnPointerCancel, TrickleDown.TrickleDown);
                target.UnregisterCallback<PointerCaptureOutEvent>(OnPointerCaptureOut);
                target.UnregisterCallback<ClickEvent>(OnClick, TrickleDown.TrickleDown);
            }

            private void OnPointerDown(PointerDownEvent evt)
            {
                if (evt.button != 0) return;
                if (evt.target is VisualElement ve && IsInteractiveControl(ve))
                {
                    ReleaseAndReset();
                    return;
                }

                UnbindTrackedTargets();
                _pointerDown = true;
                _dragging = false;
                _suppressClick = false;
                _pointerId = evt.pointerId;
                _isTouchPointer = evt.pointerType == UnityEngine.UIElements.PointerType.touch;
                _startPos = evt.position;
                _startOffset = _scroll.scrollOffset;

                if (evt.target is VisualElement pressed && pressed != target)
                {
                    BindTrackedTargets(pressed);
                }
            }

            private void OnPointerMove(PointerMoveEvent evt)
            {
                if (!_pointerDown || evt.pointerId != _pointerId) return;

                if (!IsPointerStillHeld(evt))
                {
                    ReleaseAndReset();
                    return;
                }

                Vector2 delta = (Vector2)evt.position - _startPos;
                bool canH = _scroll.mode is ScrollViewMode.Horizontal or ScrollViewMode.VerticalAndHorizontal;
                bool canV = _scroll.mode is ScrollViewMode.Vertical or ScrollViewMode.VerticalAndHorizontal;
                float moveMag = (canH ? Mathf.Abs(delta.x) : 0f) + (canV ? Mathf.Abs(delta.y) : 0f);

                if (!_dragging && moveMag >= DragThresholdPixels)
                {
                    _dragging = true;
                    _suppressClick = true;
                    UnbindTrackedTargets();
                    if (!target.HasPointerCapture(_pointerId))
                    {
                        target.CapturePointer(_pointerId);
                    }
                }

                if (!_dragging) return;

                float nextX = _scroll.scrollOffset.x;
                float nextY = _scroll.scrollOffset.y;

                if (canH)
                {
                    float maxX = ComputeMaxOffset(
                        _scroll.horizontalScroller.highValue,
                        _scroll.contentContainer.layout.width,
                        _scroll.contentViewport.layout.width,
                        ComputeChildExtent(_scroll.contentContainer, horizontal: true));
                    if (maxX > 0f && (_scroll.horizontalScroller.highValue < maxX || float.IsNaN(_scroll.horizontalScroller.highValue)))
                    {
                        _scroll.horizontalScroller.highValue = maxX;
                    }
                    nextX = Mathf.Clamp(_startOffset.x - delta.x, 0f, maxX);
                }

                if (canV)
                {
                    float maxY = ComputeMaxOffset(
                        _scroll.verticalScroller.highValue,
                        _scroll.contentContainer.layout.height,
                        _scroll.contentViewport.layout.height,
                        ComputeChildExtent(_scroll.contentContainer, horizontal: false));
                    if (maxY > 0f && (_scroll.verticalScroller.highValue < maxY || float.IsNaN(_scroll.verticalScroller.highValue)))
                    {
                        _scroll.verticalScroller.highValue = maxY;
                    }
                    nextY = Mathf.Clamp(_startOffset.y - delta.y, 0f, maxY);
                }

                _scroll.scrollOffset = new Vector2(nextX, nextY);
                evt.StopPropagation();
            }

            private void OnPointerUp(PointerUpEvent evt)
            {
                if (evt.pointerId != _pointerId) return;
                bool wasDragging = _dragging;
                UnbindTrackedTargets();
                if (target.HasPointerCapture(_pointerId))
                {
                    target.ReleasePointer(_pointerId);
                }
                _pointerDown = false;
                _dragging = false;
                _pointerId = -1;
                if (wasDragging) evt.StopPropagation();
            }

            private void OnPointerCancel(PointerCancelEvent evt)
            {
                if (evt.pointerId != _pointerId) return;
                ReleaseAndReset();
            }

            private void OnPointerCaptureOut(PointerCaptureOutEvent evt)
            {
                if (evt.pointerId != _pointerId) return;
                UnbindTrackedTargets();
                _pointerDown = false;
                _dragging = false;
                _pointerId = -1;
            }

            private void OnClick(ClickEvent evt)
            {
                if (!_suppressClick) return;
                _suppressClick = false;
                evt.StopImmediatePropagation();
            }

            private void BindTrackedTargets(VisualElement pressed)
            {
                for (var cur = pressed; cur != null && cur != target; cur = cur.parent)
                {
                    cur.RegisterCallback<PointerMoveEvent>(OnPointerMove, TrickleDown.TrickleDown);
                    cur.RegisterCallback<PointerUpEvent>(OnPointerUp, TrickleDown.TrickleDown);
                    cur.RegisterCallback<PointerCancelEvent>(OnPointerCancel, TrickleDown.TrickleDown);
                    _trackedTargets.Add(cur);
                }
            }

            private void UnbindTrackedTargets()
            {
                for (int i = 0; i < _trackedTargets.Count; i++)
                {
                    var el = _trackedTargets[i];
                    if (el == null) continue;
                    el.UnregisterCallback<PointerMoveEvent>(OnPointerMove, TrickleDown.TrickleDown);
                    el.UnregisterCallback<PointerUpEvent>(OnPointerUp, TrickleDown.TrickleDown);
                    el.UnregisterCallback<PointerCancelEvent>(OnPointerCancel, TrickleDown.TrickleDown);
                }
                _trackedTargets.Clear();
            }

            private bool IsPointerStillHeld(PointerMoveEvent evt)
            {
                if (_isTouchPointer || evt.pointerType == UnityEngine.UIElements.PointerType.touch) return true;
                if ((evt.pressedButtons & 1) != 0) return true;
                if (MouseButtonZeroHeldOverride != null)
                {
                    return MouseButtonZeroHeldOverride();
                }
                if (Application.isPlaying)
                {
                    try { return Input.GetMouseButton(0); }
                    catch { return false; }
                }
                return false;
            }

            private static float ComputeMaxOffset(float scrollerHighValue, float contentSize, float viewportSize, float childExtent)
            {
                float safeHigh = float.IsNaN(scrollerHighValue) || float.IsInfinity(scrollerHighValue)
                    ? 0f
                    : Mathf.Max(0f, scrollerHighValue);
                float safeViewport = float.IsNaN(viewportSize) || float.IsInfinity(viewportSize) ? 0f : Mathf.Max(0f, viewportSize);
                float safeContent = float.IsNaN(contentSize) || float.IsInfinity(contentSize) ? 0f : Mathf.Max(0f, contentSize);
                float effectiveContent = Mathf.Max(safeContent, childExtent);
                float layoutMax = safeViewport > 0f ? Mathf.Max(0f, effectiveContent - safeViewport) : 0f;
                return Mathf.Max(safeHigh, layoutMax);
            }

            private static float ComputeChildExtent(VisualElement contentContainer, bool horizontal)
            {
                if (contentContainer == null) return 0f;
                float maxEdge = 0f;
                int count = contentContainer.childCount;
                for (int i = 0; i < count; i++)
                {
                    var child = contentContainer[i];
                    if (child == null || child.resolvedStyle.display == DisplayStyle.None) continue;
                    var rect = child.layout;
                    float edge = horizontal ? rect.xMax : rect.yMax;
                    if (!float.IsNaN(edge) && !float.IsInfinity(edge) && edge > maxEdge)
                    {
                        maxEdge = edge;
                    }
                }
                return maxEdge;
            }

            private void ReleaseAndReset()
            {
                UnbindTrackedTargets();
                if (_pointerId >= 0 && target.HasPointerCapture(_pointerId))
                {
                    target.ReleasePointer(_pointerId);
                }
                ResetState();
            }

            private void ResetState()
            {
                UnbindTrackedTargets();
                _pointerDown = false;
                _dragging = false;
                _suppressClick = false;
                _pointerId = -1;
            }

            private static bool IsInteractiveControl(VisualElement element)
            {
                for (var cur = element; cur != null; cur = cur.parent)
                {
                    if (cur is TextField or Slider or Scroller) return true;
                    if (cur is ScrollView) return false;
                }
                return false;
            }
        }
    }
}
