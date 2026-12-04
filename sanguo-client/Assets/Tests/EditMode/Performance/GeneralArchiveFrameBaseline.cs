using System;
using System.Collections;
using System.Diagnostics;
using System.IO;
using System.Linq;
using NUnit.Framework;
using Sanguo.UI;
using Sanguo.UI.Generals.Archive;
using UnityEngine;
using UnityEngine.Rendering;
using UnityEngine.TestTools;
using UnityEngine.UIElements;

namespace Sanguo.Tests.Performance
{
    public sealed partial class SceneFrameBaselineTests
    {
        [UnityTest, Explicit("采集 280 将图鉴的滚动与筛选帧。")]
        public IEnumerator RecordGeneralArchiveFrames()
        {
            string output = Environment.GetEnvironmentVariable("SANGUO_FRAME_BASELINE_DIR");
            if (string.IsNullOrWhiteSpace(output))
                Assert.Ignore("需要指定图鉴帧采样输出目录。");
            if (SystemInfo.graphicsDeviceType == GraphicsDeviceType.Null)
                Assert.Inconclusive("图鉴帧采样需要实际图形设备。");

            _report = new FrameSampleReport(Path.GetFullPath(output), Width, Height, WarmupFrames, SampleFrames);
            _report.Note("scenario", "主城场景叠加真实武将配表生成的 280 行只读图鉴，夹具标记 160 将已拥有。");
            _cameraTarget = CreateTarget("Archive camera", Math.Max(1, QualitySettings.antiAliasing));
            _panelTarget = CreateTarget("Archive HUD", 1);
            yield return LoadMeasuredScene("MainCity");
            _hud.OpenGeneralsRoster();
            var rows = _hud.Generals.Repository.All.Select((general, index) => new GeneralArchiveRow
            {
                Id = general.Id,
                Name = general.DisplayName,
                Faction = general.Faction,
                Troop = general.Troop,
                QualityLabel = general.QualityLabel,
                Aptitude = general.Aptitude,
                MaxLevel = general.MaxLevel,
                IsOwned = index < 160
            }).ToArray();
            Assert.That(rows.Length, Is.EqualTo(280));

            long start = Stopwatch.GetTimestamp();
            using var archive = GeneralArchivePanel.TryMount(_document.rootVisualElement);
            Assert.That(archive, Is.Not.Null);
            archive.Show(rows);
            _report.Note("mount_and_show_ms", (Stopwatch.GetTimestamp() - start) * 1000d / Stopwatch.Frequency);
            yield return Frames(WarmupFrames);
            var root = _document.rootVisualElement.Q<VisualElement>("generalArchiveRoot");
            var list = root.Q<ListView>("generalArchiveRows");
            int realized = list.Query<VisualElement>(className: "archive-row").ToList().Count;
            _report.Note("catalog_rows", list.itemsSource.Count);
            _report.Note("realized_rows_at_start", realized);
            Assert.That(realized, Is.InRange(1, 40));
            yield return MeasureScroll("general_archive_scroll", list.Q<ScrollView>());

            var search = root.Q<TextField>("generalArchiveSearch");
            var queries = new[] { "3201", "6406", "赵", "未命中的测试名称", string.Empty };
            yield return Measure("general_archive_search", frame =>
            {
                if (frame % 12 == 0)
                    search.value = queries[(frame / 12) % queries.Length];
            });
            Assert.That(list.itemsSource.Count, Is.EqualTo(280));
            archive.Hide();
            yield return Frames(WarmupFrames);
            _report.Checkpoint("after_archive_close");
            _report.Note("result", "连续 360 帧滚动与 360 帧搜索通过，Editor 离屏采样。");
        }
    }
}
