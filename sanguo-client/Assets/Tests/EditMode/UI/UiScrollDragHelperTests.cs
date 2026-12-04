using System;
using System.Reflection;
using NUnit.Framework;
using Sanguo.UI;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.Tests.UI
{
    public sealed class UiScrollDragHelperTests
    {
        private ScriptableObject _panelOwner;
        private object _panel;
        private VisualElement _root;

        [SetUp]
        public void SetUp()
        {
            _panelOwner = ScriptableObject.CreateInstance<ScriptableObject>();
            var panelType = typeof(VisualElement).Assembly.GetType("UnityEngine.UIElements.Panel");
            var createMethod = panelType?.GetMethod(
                "CreateEditorPanel",
                BindingFlags.Static | BindingFlags.Public | BindingFlags.NonPublic,
                null,
                new[] { typeof(ScriptableObject) },
                null);
            Assert.That(createMethod, Is.Not.Null, "无法找到 Panel.CreateEditorPanel");

            _panel = createMethod.Invoke(null, new object[] { _panelOwner });
            Assert.That(_panel, Is.Not.Null, "未能创建无头测试 Panel");

            var visualTreeProp = panelType.GetProperty("visualTree", BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic);
            _root = visualTreeProp?.GetValue(_panel) as VisualElement;
            Assert.That(_root, Is.Not.Null);
            _root.style.width = 800f;
            _root.style.height = 600f;
        }

        [TearDown]
        public void TearDown()
        {
            UiScrollDragHelper.MouseButtonZeroHeldOverride = null;
            if (_panel is IDisposable disposable)
            {
                disposable.Dispose();
            }
            _panel = null;
            _root = null;
            if (_panelOwner != null)
            {
                UnityEngine.Object.DestroyImmediate(_panelOwner);
                _panelOwner = null;
            }
        }

        [Test]
        public void DraggingHiddenScrollerScrollViewOverButtonUpdatesOffsetEvenWhenPressedButtonsIsZeroAndStopsOnRelease()
        {
            var scroll = new ScrollView(ScrollViewMode.Vertical)
            {
                verticalScrollerVisibility = ScrollerVisibility.Hidden,
                horizontalScrollerVisibility = ScrollerVisibility.Hidden
            };
            scroll.style.width = 400f;
            scroll.style.height = 300f;
            scroll.contentViewport.style.flexGrow = 1f;
            scroll.contentViewport.style.flexShrink = 1f;
            scroll.contentViewport.style.overflow = Overflow.Hidden;
            scroll.contentContainer.style.flexGrow = 0f;
            scroll.contentContainer.style.flexShrink = 0f;
            scroll.verticalScroller.style.display = DisplayStyle.None;
            scroll.horizontalScroller.style.display = DisplayStyle.None;

            int buttonClicks = 0;
            var tallButton = new Button(() => buttonClicks++) { text = "武将卡片" };
            tallButton.style.width = 360f;
            tallButton.style.height = 1000f;
            tallButton.style.flexShrink = 0f;
            scroll.Add(tallButton);
            _root.Add(scroll);
            UiScrollDragHelper.Attach(scroll);

            ForceLayout();

            int downHits = 0, moveHits = 0;
            scroll.RegisterCallback<PointerDownEvent>(e => downHits++, TrickleDown.TrickleDown);
            scroll.RegisterCallback<PointerMoveEvent>(e => moveHits++, TrickleDown.TrickleDown);

            bool leftMouseHeld = true;
            UiScrollDragHelper.MouseButtonZeroHeldOverride = () => leftMouseHeld;

            // 从子 Button 上按下并向上拖动 120px（模拟 Unity 6 Windows Standalone 下 pressedButtons == 0）
            SendPointerDown(tallButton, new Vector2(150f, 220f), pointerId: 1);
            SendPointerMove(tallButton, new Vector2(150f, 100f), pointerId: 1, pressedButtons: 0);

            var afterDragOff = scroll.scrollOffset;
            scroll.scrollOffset = new Vector2(0f, 55f);
            var afterDirectOff = scroll.scrollOffset;

            Assert.That(
                afterDragOff.y,
                Is.EqualTo(120f).Within(2f),
                $"downHits={downHits}, moveHits={moveHits}, afterDrag={afterDragOff}, afterDirect={afterDirectOff}, high={scroll.verticalScroller.highValue}, enabled={scroll.verticalScroller.enabledSelf}, pos={scroll.contentContainer.transform.position}");
            scroll.scrollOffset = afterDragOff;
            Assert.That(scroll.contentContainer.transform.position.y, Is.EqualTo(-120f).Within(2f));

            // 松开左键后，继续移动鼠标绝不能再改变 scrollOffset（杜绝悬停自动滑动）
            leftMouseHeld = false;
            SendPointerUp(scroll, new Vector2(150f, 100f), pointerId: 1);
            SendPointerMove(scroll, new Vector2(150f, 20f), pointerId: 1, pressedButtons: 0);

            Assert.That(scroll.scrollOffset.y, Is.EqualTo(120f).Within(2f));
            Assert.That(buttonClicks, Is.EqualTo(0));
        }

        [Test]
        public void HoveringWithoutPointerDownNeverScrolls()
        {
            var scroll = new ScrollView(ScrollViewMode.Vertical);
            scroll.style.width = 400f;
            scroll.style.height = 300f;
            var content = new VisualElement();
            content.style.height = 900f;
            scroll.Add(content);
            _root.Add(scroll);
            UiScrollDragHelper.Attach(scroll);
            ForceLayout();

            UiScrollDragHelper.MouseButtonZeroHeldOverride = () => false;
            SendPointerMove(content, new Vector2(50f, 200f), pointerId: 1, pressedButtons: 0);
            SendPointerMove(content, new Vector2(50f, 50f), pointerId: 1, pressedButtons: 0);

            Assert.That(scroll.scrollOffset.y, Is.EqualTo(0f).Within(0.01f));
        }

        [Test]
        public void InstallGlobalLazilyAttachesDynamicScrollViewOnFirstPress()
        {
            UiScrollDragHelper.InstallGlobal(_root);

            var dynamicScroll = new ScrollView(ScrollViewMode.Horizontal)
            {
                horizontalScrollerVisibility = ScrollerVisibility.Hidden
            };
            dynamicScroll.style.width = 400f;
            dynamicScroll.style.height = 200f;
            dynamicScroll.contentViewport.style.flexGrow = 1f;
            dynamicScroll.contentViewport.style.flexShrink = 1f;
            dynamicScroll.contentViewport.style.overflow = Overflow.Hidden;
            dynamicScroll.contentContainer.style.flexGrow = 0f;
            dynamicScroll.contentContainer.style.flexShrink = 0f;
            dynamicScroll.contentContainer.style.flexDirection = FlexDirection.Row;
            dynamicScroll.horizontalScroller.style.display = DisplayStyle.None;
            var childCard = new VisualElement();
            childCard.style.width = 1100f;
            childCard.style.height = 180f;
            childCard.style.flexShrink = 0f;
            dynamicScroll.Add(childCard);
            _root.Add(dynamicScroll);
            ForceLayout();

            bool leftMouseHeld = true;
            UiScrollDragHelper.MouseButtonZeroHeldOverride = () => leftMouseHeld;

            // 直接在动态子元素上首次按下并向左拖动 160px，应立刻生效
            SendPointerDown(childCard, new Vector2(300f, 60f), pointerId: 2);
            SendPointerMove(childCard, new Vector2(140f, 60f), pointerId: 2, pressedButtons: 1);

            Assert.That(
                dynamicScroll.scrollOffset.x,
                Is.EqualTo(160f).Within(2f),
                $"viewport={dynamicScroll.contentViewport.layout}, content={dynamicScroll.contentContainer.layout}, high={dynamicScroll.horizontalScroller.highValue}, off={dynamicScroll.scrollOffset}");

            leftMouseHeld = false;
            SendPointerUp(dynamicScroll, new Vector2(140f, 60f), pointerId: 2);
            SendPointerMove(dynamicScroll, new Vector2(20f, 60f), pointerId: 2, pressedButtons: 0);

            Assert.That(dynamicScroll.scrollOffset.x, Is.EqualTo(160f).Within(2f));
        }

        private void ForceLayout()
        {
            var validateLayout = _panel.GetType().GetMethod("ValidateLayout", BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic);
            validateLayout?.Invoke(_panel, null);
        }

        private static void SetPointerField<T>(PointerEventBase<T> evt, string propName, object value) where T : PointerEventBase<T>, new()
        {
            var prop = typeof(PointerEventBase<T>).GetProperty(propName, BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic);
            prop?.SetValue(evt, value);
        }

        private static void SendPointerDown(VisualElement target, Vector2 pos, int pointerId)
        {
            using var evt = PointerDownEvent.GetPooled(new Event
            {
                type = EventType.MouseDown,
                button = 0,
                mousePosition = pos
            });
            evt.target = target;
            SetPointerField(evt, "pointerId", pointerId);
            SetPointerField(evt, "position", (Vector3)pos);
            SetPointerField(evt, "button", 0);
            SetPointerField(evt, "pressedButtons", 1);
            target.SendEvent(evt);
        }

        private static void SendPointerMove(VisualElement target, Vector2 pos, int pointerId, int pressedButtons)
        {
            using var evt = PointerMoveEvent.GetPooled(new Event
            {
                type = EventType.MouseMove,
                mousePosition = pos
            });
            evt.target = target;
            SetPointerField(evt, "pointerId", pointerId);
            SetPointerField(evt, "position", (Vector3)pos);
            SetPointerField(evt, "pressedButtons", pressedButtons);
            target.SendEvent(evt);
        }

        private static void SendPointerUp(VisualElement target, Vector2 pos, int pointerId)
        {
            using var evt = PointerUpEvent.GetPooled(new Event
            {
                type = EventType.MouseUp,
                button = 0,
                mousePosition = pos
            });
            evt.target = target;
            SetPointerField(evt, "pointerId", pointerId);
            SetPointerField(evt, "position", (Vector3)pos);
            SetPointerField(evt, "button", 0);
            SetPointerField(evt, "pressedButtons", 0);
            target.SendEvent(evt);
        }
    }
}
