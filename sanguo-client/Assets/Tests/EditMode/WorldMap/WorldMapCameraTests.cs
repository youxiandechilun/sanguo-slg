using NUnit.Framework;
using Sanguo.WorldMap;
using UnityEngine;

namespace Sanguo.Tests.WorldMap
{
    public sealed class WorldMapCameraTests
    {
        private readonly WorldMapCoord _map = new WorldMapCoord(12288, 6656, 100f);
        private Camera _camera;
        private WorldMapCameraController _controls;
        private RenderTexture _screen;

        [SetUp]
        public void SetUp()
        {
            var root = new GameObject("Map Camera Test");
            _camera = root.AddComponent<Camera>();
            _camera.transform.position = new Vector3(_map.WorldWidth * 0.5f, _map.WorldHeight * 0.5f, -10f);
            _camera.orthographicSize = 12f;
            _controls = root.AddComponent<WorldMapCameraController>();
        }

        [TearDown]
        public void TearDown()
        {
            _camera.targetTexture = null;
            Object.DestroyImmediate(_screen);
            Object.DestroyImmediate(_camera.gameObject);
        }

        [TestCase(2400, 1080)]
        [TestCase(1080, 2400)]
        [TestCase(1920, 1440)]
        public void ZoomOutFromMapEdgeFitsEntireMap(int width, int height)
        {
            SetScreen(width, height);
            _controls.Initialize(_camera, _map);
            _camera.transform.position = _controls.ClampPosition(new Vector3(-500f, 500f, -10f));
            Vector2 pinchCenter = new Vector2(width * 0.2f, height * 0.8f);
            _controls.ApplyGesture(pinchCenter, pinchCenter, 1000f);

            AssertMapFits();
        }

        [Test]
        public void FullMapRemainsVisibleWhenViewportRotates()
        {
            SetScreen(2400, 1080);
            _controls.Initialize(_camera, _map);
            _controls.ShowFullMap();
            SetScreen(1080, 2400);
            _controls.ClampView();

            AssertMapFits();
        }

        [TestCase(2400, 1080)]
        [TestCase(1080, 2400)]
        [TestCase(3840, 2160)]
        public void ZoomInStopsAtSourcePixelDensity(int width, int height)
        {
            SetScreen(width, height);
            _controls.Initialize(_camera, _map);
            Vector2 center = new Vector2(width * 0.5f, height * 0.5f);
            _controls.ApplyGesture(center, center, 0.001f);

            float visibleMapPixels = 2f * _camera.orthographicSize * _map.PixelsPerUnit;
            Assert.AreEqual(height, visibleMapPixels, 0.01f);
            Assert.AreEqual(width, visibleMapPixels * _camera.aspect, 0.01f);
        }

        [TestCase(0.7f)]
        [TestCase(1f)]
        public void MovingGestureKeepsTerrainUnderFingers(float zoomRatio)
        {
            SetScreen(2400, 1080);
            _controls.Initialize(_camera, _map);
            Vector2 previous = new Vector2(1500, 390);
            Vector2 current = new Vector2(1630, 490);
            Vector3 landmark = _camera.ScreenToWorldPoint(new Vector3(previous.x, previous.y, 10f));
            _controls.ApplyGesture(previous, current, zoomRatio);
            Vector3 screenPos = _camera.WorldToScreenPoint(landmark);
            Assert.AreEqual(current.x, screenPos.x, 0.02f);
            Assert.AreEqual(current.y, screenPos.y, 0.02f);
            Assert.AreEqual(-10f, _camera.transform.position.z);
        }

        [Test]
        public void DetailPanStopsAtOuterMapEdges()
        {
            SetScreen(2400, 1080);
            _controls.Initialize(_camera, _map);
            var position = _controls.ClampPosition(new Vector3(-500f, 500f, -10f));
            Assert.AreEqual(_camera.orthographicSize * _camera.aspect, position.x, 0.001f);
            Assert.AreEqual(_map.WorldHeight - _camera.orthographicSize, position.y, 0.001f);
            Assert.AreEqual(-10f, position.z);
        }

        private void AssertMapFits()
        {
            float halfHeight = _camera.orthographicSize;
            Vector3 center = _camera.transform.position;
            var view = _map.WorldViewToPixelRect(center.x, center.y, halfHeight * _camera.aspect, halfHeight);
            const float tolerance = 0.01f;
            Assert.LessOrEqual(view.MinX, tolerance);
            Assert.LessOrEqual(view.MinY, tolerance);
            Assert.GreaterOrEqual(view.MaxX, _map.MapWidth - tolerance);
            Assert.GreaterOrEqual(view.MaxY, _map.MapHeight - tolerance);
            Assert.AreEqual(_map.WorldWidth * 0.5f, center.x, 0.001f);
            Assert.AreEqual(_map.WorldHeight * 0.5f, center.y, 0.001f);
        }

        private void SetScreen(int width, int height)
        {
            _camera.targetTexture = null;
            if (_screen != null) Object.DestroyImmediate(_screen);
            _screen = new RenderTexture(width, height, 0);
            _camera.targetTexture = _screen;
            _camera.aspect = (float)width / height;
        }
    }
}
