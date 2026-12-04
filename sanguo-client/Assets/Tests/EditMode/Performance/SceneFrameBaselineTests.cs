using System;
using System.Collections;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Linq;
using NUnit.Framework;
using Newtonsoft.Json;
using Sanguo.BattlePlayer;
using Sanguo.MainCity;
using Sanguo.Pve;
using Sanguo.UI;
using Sanguo.UI.Campaign;
using Sanguo.WorldMap;
using UnityEngine;
using UnityEngine.Rendering;
using UnityEngine.SceneManagement;
using UnityEngine.TestTools;
using UnityEngine.UIElements;
using Object = UnityEngine.Object;

namespace Sanguo.Tests.Performance
{
    public sealed partial class SceneFrameBaselineTests
    {
        private const int Width = 1920;
        private const int Height = 1080;
        private const int WarmupFrames = 60;
        private const int SampleFrames = 360;
        private const int CycleFrames = 120;
        private static readonly Vector2 TargetCenter = new Vector2(Width * 0.5f, Height * 0.5f);

        private FrameSampleReport _report;
        private Scene _testScene;
        private Camera _camera;
        private MainCityHudController _hud;
        private UIDocument _document;
        private PanelSettings _panel;
        private RenderTexture _cameraTarget;
        private RenderTexture _panelTarget;

        [UnityTest, Explicit("复演正式战报并采集图形基线。")]
        public IEnumerator RecordAuthoritativeBattleReplay()
        {
            string fixture = Environment.GetEnvironmentVariable("SANGUO_BATTLE_REPLAY_FIXTURE");
            bool trial = string.IsNullOrWhiteSpace(fixture);
            if (trial) fixture = Environment.GetEnvironmentVariable("SANGUO_TRIAL_REPLAY_FIXTURE");
            string output = Environment.GetEnvironmentVariable("SANGUO_FRAME_BASELINE_DIR");
            if (string.IsNullOrWhiteSpace(fixture) || string.IsNullOrWhiteSpace(output))
                Assert.Ignore("需要指定真实战报文件与基线输出目录。");
            if (SystemInfo.graphicsDeviceType == GraphicsDeviceType.Null)
                Assert.Inconclusive("战报渲染采样需要实际图形设备。");

            var receipt = JsonConvert.DeserializeObject<PveReportPlayback>(File.ReadAllText(fixture));
            Assert.That(receipt?.Replay?.Events.Count, Is.GreaterThan(200));
            var battle = receipt.Replay;
            string sceneType = receipt.Presentation?.SceneType ?? battle.SceneType;
            string title = trial ? "新手试玩" : sceneType == "demon_boss" ? "魔将讨伐" : "正式校场";
            int expectedUnits = trial ? 8 : sceneType == "demon_boss" ? 7 : 12;
            Assert.That(battle.FinalUnits.Count, Is.GreaterThanOrEqualTo(expectedUnits));
            _report = new FrameSampleReport(Path.GetFullPath(output), Width, Height, WarmupFrames, SampleFrames);
            _report.Note("scenario", $"隔离正式服的{title}战报，以固定 1/60 秒推进每帧客户端播放。");
            _report.Note("fixture", Path.GetFullPath(fixture));
            _report.Note("tick_rate_hz", battle.TickRateHz);
            _report.Note("total_ticks", battle.TotalTicks);
            _report.Note("event_count", battle.Events.Count);
            _report.Note("initial_units", receipt.Presentation?.InitialUnits.Count ?? 0);

            _cameraTarget = CreateTarget("Performance battle camera", Math.Max(1, QualitySettings.antiAliasing));
            _panelTarget = CreateTarget("Performance battle HUD", 1);
            yield return LoadMeasuredScene("CampaignMap");

            using var view = CampaignPanel.TryMount(_document.rootVisualElement);
            Assert.That(view, Is.Not.Null);
            var replay = new BattleReplayController();
            long begin = Stopwatch.GetTimestamp();
            replay.Load(battle, receipt.Presentation?.CreateInitialUnits(battle));
            _report.Note("timeline_initialize_ms", (Stopwatch.GetTimestamp() - begin) * (1000d / Stopwatch.Frequency));
            var names = new Dictionary<string, string>(StringComparer.Ordinal);
            if (receipt.Presentation != null)
                foreach (var unit in receipt.Presentation.InitialUnits) names.Add(unit.UnitId, unit.Name);
            int eventCount = 0;
            int maximumVisible = 0;
            int shownSeconds = -1;
            replay.EventPlayed += _ => eventCount++;
            replay.Play();

            void RenderFrame()
            {
                int elapsed = (int)replay.ElapsedSeconds;
                if (elapsed != shownSeconds)
                {
                    shownSeconds = elapsed;
                    view.ShowPlayback(new CampaignPlaybackViewState(title, elapsed,
                        (int)Math.Ceiling(replay.DurationSeconds), false, "1×", false));
                }
                int visible = 0;
                for (int i = 0; i < replay.UnitCount; i++)
                {
                    var frame = replay.GetUnitFrame(i);
                    bool show = frame.HasPosition && frame.Visible;
                    if (show) visible++;
                    if (!names.TryGetValue(frame.UnitId, out var name)) name = frame.Side == 0 ? "己方" : "敌方";
                    view.ShowUnitFrame(i, name, frame.Side, show, (float)frame.Position.X, (float)frame.Position.Y,
                        frame.HasHp ? frame.Hp : 0);
                }
                maximumVisible = Math.Max(maximumVisible, visible);
            }

            string stage = trial ? "authoritative_trial_playback" : $"authoritative_{sceneType}_playback";
            yield return Measure(stage, _ =>
            {
                replay.Tick(1d / 60d);
                RenderFrame();
            });
            while (replay.State == BattlePlaybackState.Playing)
            {
                replay.Tick(1d / 60d);
                RenderFrame();
                yield return null;
            }
            Assert.That(replay.State, Is.EqualTo(BattlePlaybackState.Finished));
            Assert.That(maximumVisible, Is.GreaterThanOrEqualTo(expectedUnits));
            Assert.That(eventCount, Is.EqualTo(battle.Events.Count));
            _report.Note("maximum_visible_units", maximumVisible);
            _report.Note("result", "真实战报渲染和回放结束；此用例测量离屏渲染，不覆盖真机呈现。");
            view.ClearUnits();
            view.Hide();
            yield return UnloadMeasuredScene();
        }

        [UnityTest, Explicit("手动运行的 Unity 图形性能基线。")]
        public IEnumerator RecordMainCityRosterAndMap()
        {
            Assert.That(Application.isPlaying && Application.isEditor, Is.True, "请在 Unity Editor PlayMode 中运行");
            string path = Environment.GetEnvironmentVariable("SANGUO_FRAME_BASELINE_DIR");
            if (string.IsNullOrWhiteSpace(path))
                path = Path.Combine(Application.dataPath, "..", "Logs", "Performance", DateTime.UtcNow.ToString("yyyyMMdd-HHmmss-fff"));
            _report = new FrameSampleReport(Path.GetFullPath(path), Width, Height, WarmupFrames, SampleFrames);
            TestContext.Progress.WriteLine($"帧采样输出 {_report.DirectoryPath}");
            if (SystemInfo.graphicsDeviceType == GraphicsDeviceType.Null)
            {
                _report.Note("result", "当前 Editor 使用 Null 图形设备，无法执行渲染基线。");
                Assert.Inconclusive("性能采样需要图形设备。启动 Unity 时省略 -nographics。");
            }
            Assert.That(LoginSessionState.IsOnlineSession, Is.False, "性能测试使用离线场景。");

            _cameraTarget = CreateTarget("Performance camera",
                Math.Max(1, QualitySettings.antiAliasing));
            _panelTarget = CreateTarget("Performance HUD", 1);
            yield return LoadMeasuredScene("MainCity");
            var cityCamera = FindInScene<MainCityCameraController>(_testScene);
            Assert.That(cityCamera, Is.Not.Null, "主城缺少镜头控制器");
            cityCamera.FocusWorldPoint((cityCamera.MinX + cityCamera.MaxX) * 0.5f,
                (cityCamera.MinY + cityCamera.MaxY) * 0.5f);
            var initialCityPosition = _camera.transform.position;
            var previousCursor = TargetCenter;
            float cityTravel = 0f;
            yield return Measure("city_pan", frame =>
            {
                float travel = Mathf.PingPong(frame / 30f, 1f) * 2f - 1f;
                var cursor = TargetCenter + new Vector2(280f, 120f) * travel;
                cityCamera.ApplyPanDelta(previousCursor, cursor);
                previousCursor = cursor;
                cityTravel = Mathf.Max(cityTravel, (_camera.transform.position - initialCityPosition).sqrMagnitude);
            });
            Assert.That(cityTravel, Is.GreaterThan(0.001f), "主城镜头未发生实际平移");

            _hud.OpenGeneralsRoster();
            Assert.That(_hud.Generals, Is.Not.Null, "主城缺少武将控制器");
            Assert.That(_hud.Generals.Repository.Count, Is.EqualTo(280), "武将目录配置应完整加载");
            var roster = _document.rootVisualElement.Q<ScrollView>("generalsRosterScroll");
            var rosterGrid = _document.rootVisualElement.Q("generalsRosterGrid");
            Assert.That(rosterGrid, Is.Not.Null, "缺少武将列表节点");
            _report.Note("roster_catalog_count", _hud.Generals.Repository.Count);
            _report.Note("roster_rendered_cards", rosterGrid.childCount);
            yield return MeasureScroll("roster_scroll", roster);
            _hud.Generals.OpenHeroDetail(_hud.Generals.Repository.All[0]);
            _hud.Generals.OpenHeroInfoModal();
            yield return Frames(WarmupFrames);
            var heroInfo = _document.rootVisualElement.Q<ScrollView>("heroInfoRightScroll");
            Assert.That(heroInfo, Is.Not.Null, "缺少武将档案视口");
            _report.Note("hero_info_scrollable_ui_units", heroInfo.verticalScroller.highValue);
            _hud.Generals.CloseHeroInfoModal();
            yield return Measure("hero_detail_browse", frame =>
            {
                switch (frame % CycleFrames)
                {
                    case 0:
                        _hud.Generals.SelectDetailTab(GeneralDetailTab.Gear);
                        break;
                    case 30:
                        _hud.Generals.SelectDetailTab(GeneralDetailTab.Stats);
                        break;
                    case 60:
                        _hud.Generals.OpenHeroInfoModal();
                        break;
                    case 90:
                        _hud.Generals.CloseHeroInfoModal();
                        break;
                }
            });
            _hud.Generals.CloseAll();
            yield return Frames(WarmupFrames);
            _report.Checkpoint("after_roster_close");

            yield return UnloadMeasuredScene();
            yield return LoadMeasuredScene("CampaignMap");
            var map = FindInScene<WorldMapStreamRenderer>(_testScene);
            var mapCamera = FindInScene<WorldMapCameraController>(_testScene);
            Assert.That(map, Is.Not.Null, "主线地图缺少分块加载器");
            Assert.That(mapCamera, Is.Not.Null, "主线地图缺少镜头控制器");
            mapCamera.ApplyGesture(TargetCenter, TargetCenter, 0.01f);
            map.FocusStage(1);
            float nearSize = _camera.orthographicSize;
            mapCamera.ShowFullMap();
            float fullSize = _camera.orthographicSize;
            mapCamera.ApplyGesture(TargetCenter, TargetCenter, 0.01f);
            map.FocusStage(1);
            Assert.That(fullSize, Is.GreaterThan(nearSize * 1.5f), "主线地图的近景与全图缺少预期倍率差");

            float reachedFar = nearSize;
            float reachedNearAfterFar = fullSize;
            float zoomStep = Mathf.Pow(fullSize / nearSize, 1f / 24f);
            yield return Measure("map_near_full_near", frame =>
            {
                int step = frame % CycleFrames;
                if (step == 0)
                {
                    mapCamera.ApplyGesture(TargetCenter, TargetCenter, 0.01f);
                    map.FocusStage(1);
                }
                if (step >= 24 && step < 48) mapCamera.ApplyGesture(TargetCenter, TargetCenter, zoomStep);
                if (step >= 72 && step < 96) mapCamera.ApplyGesture(TargetCenter, TargetCenter, 1f / zoomStep);
                float size = _camera.orthographicSize;
                reachedFar = Mathf.Max(reachedFar, size);
                if (step >= 96) reachedNearAfterFar = Mathf.Min(reachedNearAfterFar, size);
            });
            Assert.That(reachedFar, Is.EqualTo(fullSize).Within(0.01f), "采样期间未缩放到全图");
            Assert.That(reachedNearAfterFar, Is.EqualTo(nearSize).Within(0.01f), "采样期间未回到近景");
            _report.Note("map_near_orthographic_size", nearSize);
            _report.Note("map_full_orthographic_size", fullSize);

            yield return UnloadMeasuredScene();
            yield return Resources.UnloadUnusedAssets();
            yield return Frames(WarmupFrames);
            _report.Checkpoint("after_scene_unload_and_unused_assets");
            _report.Note("result", "完成渲染活动与采样。结果无发布性能阈值判定。");
        }

        private IEnumerator LoadMeasuredScene(string name)
        {
            _testScene = default;
            bool configureTargets = false;
            void OnSceneLoaded(Scene scene, LoadSceneMode mode)
            {
                if (scene.name != name) return;
                _testScene = scene;
                _camera = FindInScene<Camera>(scene);
                _hud = FindInScene<MainCityHudController>(scene);
                _document = _hud == null ? null : _hud.GetComponent<UIDocument>();
                if (_camera == null || _document == null || _document.panelSettings == null) return;

                _camera.targetTexture = _cameraTarget;
                _camera.aspect = (float)Width / Height;
                _panel = Object.Instantiate(_document.panelSettings);
                _panel.targetTexture = _panelTarget;
                _hud.enabled = false;
                _document.panelSettings = _panel;
                _hud.enabled = true;
                configureTargets = true;
            }

            long started = Stopwatch.GetTimestamp();
            SceneManager.sceneLoaded += OnSceneLoaded;
            try
            {
                var loading = SceneManager.LoadSceneAsync(name, LoadSceneMode.Additive);
                Assert.That(loading, Is.Not.Null, $"场景 {name} 未加入构建");
                yield return loading;
            }
            finally
            {
                SceneManager.sceneLoaded -= OnSceneLoaded;
            }
            _report.Note($"load_{name}_wall_ms", (Stopwatch.GetTimestamp() - started) * (1000d / Stopwatch.Frequency));
            Assert.That(configureTargets, Is.True, $"{name} 的实际渲染镜头或 UI Document 无法设置");
            Assert.That(_camera.pixelWidth, Is.EqualTo(Width));
            Assert.That(_camera.pixelHeight, Is.EqualTo(Height));
            Assert.That(_document.panelSettings.targetTexture, Is.SameAs(_panelTarget));
            yield return Frames(WarmupFrames);
            _report.Checkpoint($"{name}_loaded_and_warmed");
        }

        private static T FindInScene<T>(Scene scene) where T : Component =>
            scene.GetRootGameObjects().SelectMany(root => root.GetComponentsInChildren<T>()).FirstOrDefault();

        private static RenderTexture CreateTarget(string name, int msaa)
        {
            var target = new RenderTexture(Width, Height, 24, RenderTextureFormat.ARGB32)
                { name = name, antiAliasing = msaa };
            Assert.That(target.Create(), Is.True, $"无法创建测量目标 {name}");
            return target;
        }

        private IEnumerator MeasureScroll(string phase, ScrollView view)
        {
            Assert.That(view, Is.Not.Null, $"{phase} 缺少 ScrollView");
            yield return Frames(WarmupFrames);
            float range = view.verticalScroller.highValue;
            Assert.That(range, Is.GreaterThan(0f), $"{phase} 的布局不可滚动");
            _report.Note($"{phase}_scrollable_ui_units", range);
            float moved = 0f;
            yield return Measure(phase, frame =>
            {
                float fraction = Mathf.PingPong(frame / 60f, 1f);
                view.scrollOffset = new Vector2(0f, fraction * range);
                moved = Mathf.Max(moved, view.scrollOffset.y);
            });
            Assert.That(moved, Is.GreaterThan(range * 0.5f), $"{phase} 未达到有效滚动范围");
        }

        private IEnumerator Measure(string name, Action<int> drive)
        {
            var samples = new FrameSampleReport.FrameSample[SampleFrames];
            int gcBefore = GC.CollectionCount(0);
            int priorFrame = Time.frameCount;
            long boundary = Stopwatch.GetTimestamp();
            for (int frame = 0; frame < samples.Length; frame++)
            {
                drive(frame);
                yield return null;
                long resumed = Stopwatch.GetTimestamp();
                samples[frame] = _report.Capture(priorFrame, resumed - boundary);
                priorFrame = Time.frameCount;
                boundary = resumed;
            }
            _report.WritePhase(name, samples, GC.CollectionCount(0) - gcBefore);
            Assert.That(samples.All(sample => sample.FrameAdvance == 1 && sample.WallMilliseconds > 0d), Is.True,
                $"{name} 没有采到连续的实际播放器帧");
        }

        private static IEnumerator Frames(int count)
        {
            for (int frame = 0; frame < count; frame++) yield return null;
        }

        private IEnumerator UnloadMeasuredScene()
        {
            if (_testScene.IsValid() && _testScene.isLoaded)
                yield return SceneManager.UnloadSceneAsync(_testScene);
            _testScene = default;
            if (_panel != null) Object.Destroy(_panel);
            _panel = null;
        }

        [UnityTearDown]
        public IEnumerator Cleanup()
        {
            yield return UnloadMeasuredScene();
            if (_cameraTarget != null)
            {
                _cameraTarget.Release();
                Object.Destroy(_cameraTarget);
            }
            if (_panelTarget != null)
            {
                _panelTarget.Release();
                Object.Destroy(_panelTarget);
            }
            _report?.Dispose();
        }
    }
}
