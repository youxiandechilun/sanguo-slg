using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Globalization;
using System.IO;
using System.Linq;
using Unity.Profiling;
using Unity.Profiling.LowLevel.Unsafe;
using UnityEngine;
using UnityEngine.Profiling;

namespace Sanguo.Tests.Performance
{
    internal sealed class FrameSampleReport : IDisposable
    {
        private const string MainThreadMarker = "Main Thread";
        private const string GcAllocationCounter = "GC Allocated In Frame";
        private readonly ProfilerRecorder _mainThread;
        private readonly ProfilerRecorder _gcAllocation;

        public string DirectoryPath { get; }

        public FrameSampleReport(string path, int width, int height, int warmupFrames, int sampleFrames)
        {
            DirectoryPath = path;
            Directory.CreateDirectory(path);
            var available = new List<ProfilerRecorderHandle>();
            ProfilerRecorderHandle.GetAvailable(available);
            _mainThread = OpenRecorder(available, MainThreadMarker, ProfilerMarkerDataUnit.TimeNanoseconds);
            _gcAllocation = OpenRecorder(available, GcAllocationCounter, ProfilerMarkerDataUnit.Bytes);

            File.WriteAllLines(Path.Combine(path, "environment.txt"), new[]
            {
                $"utc_start={DateTime.UtcNow:O}",
                $"unity={Application.unityVersion}",
                $"platform={Application.platform}; editor={Application.isEditor}; batchmode={Application.isBatchMode}",
                $"os={SystemInfo.operatingSystem}",
                $"cpu={SystemInfo.processorType}; logical_processors={SystemInfo.processorCount}; system_memory_mib={SystemInfo.systemMemorySize}",
                $"gpu={SystemInfo.graphicsDeviceName}; graphics_api={SystemInfo.graphicsDeviceType}; device_version={SystemInfo.graphicsDeviceVersion}; graphics_memory_mib={SystemInfo.graphicsMemorySize}",
                $"quality={QualitySettings.names[QualitySettings.GetQualityLevel()]}; vsync={QualitySettings.vSyncCount}; anti_aliasing={QualitySettings.antiAliasing}; target_frame_rate={Application.targetFrameRate}",
                $"camera_and_ui_targets={width}x{height}; game_view={Screen.width}x{Screen.height}",
                $"warmup_frames={warmupFrames}; sample_frames_per_phase={sampleFrames}",
                $"main_thread_marker={MainThreadMarker}; available={_mainThread.Valid}",
                $"gc_allocation_counter={GcAllocationCounter}; available={_gcAllocation.Valid}",
                "场景与 UI 分别渲染到固定尺寸纹理；不含真机输入采样、画面合成呈现或网络等待。",
                "wall_frame_ms 取测试协程相邻帧恢复点间的真实时间，包含 Editor 与采样开销。Unity Recorder 为最近一个完成帧的值。",
                "主线程与 GC Recorder 的空白表示未取到有效样本；内存为 Editor 进程中的 Unity 分配、托管堆和纹理指标。",
                "P95/P99 使用最近秩法；分位数仅写入实际收集的有效样本。"
            });
            File.WriteAllText(Path.Combine(path, "summary.csv"),
                "phase,frames,nonconsecutive_frame_count,wall_p50_ms,wall_p95_ms,wall_p99_ms,wall_max_ms," +
                "main_thread_sample_count,main_thread_p50_ms,main_thread_p95_ms,main_thread_p99_ms,main_thread_max_ms," +
                "gc_sample_count,gc_total_bytes,gc_p95_bytes,gc_p99_bytes,gc_max_bytes,gc_gen0_collections," +
                "unity_allocated_first_bytes,unity_allocated_last_bytes,unity_allocated_peak_bytes," +
                "unity_reserved_first_bytes,unity_reserved_last_bytes,unity_reserved_peak_bytes," +
                "mono_used_first_bytes,mono_used_last_bytes,mono_used_peak_bytes," +
                "texture_cpu_gpu_first_bytes,texture_cpu_gpu_last_bytes,texture_cpu_gpu_peak_bytes\n");
            File.WriteAllText(Path.Combine(path, "checkpoints.csv"),
                "name,unity_frame,unity_allocated_bytes,unity_reserved_bytes,mono_used_bytes,texture_cpu_gpu_bytes\n");
        }

        private static ProfilerRecorder OpenRecorder(
            List<ProfilerRecorderHandle> available, string name, ProfilerMarkerDataUnit unit)
        {
            foreach (var handle in available)
            {
                var metric = ProfilerRecorderHandle.GetDescription(handle);
                if (metric.Name == name && metric.UnitType == unit)
                    return new ProfilerRecorder(handle, 1,
                        ProfilerRecorderOptions.Default | ProfilerRecorderOptions.StartImmediately);
            }
            return default;
        }

        public FrameSample Capture(int priorFrame, long elapsedTicks)
        {
            double wall = elapsedTicks * (1000d / Stopwatch.Frequency);
            long? mainThread = LastSample(_mainThread);
            return new FrameSample(Time.frameCount, Time.frameCount - priorFrame, wall,
                mainThread > 0 ? mainThread / 1_000_000d : null, LastSample(_gcAllocation),
                Profiler.GetTotalAllocatedMemoryLong(), Profiler.GetTotalReservedMemoryLong(),
                Profiler.GetMonoUsedSizeLong(), (long)Texture.currentTextureMemory);
        }

        private static long? LastSample(ProfilerRecorder recorder) =>
            recorder.Valid && recorder.Count > 0 ? recorder.LastValue : null;

        public void Note(string key, object value) =>
            File.AppendAllText(Path.Combine(DirectoryPath, "environment.txt"),
                FormattableString.Invariant($"{key}={value}\n"));

        public void Checkpoint(string name)
        {
            string row = string.Join(",", name, Time.frameCount, Profiler.GetTotalAllocatedMemoryLong(),
                Profiler.GetTotalReservedMemoryLong(), Profiler.GetMonoUsedSizeLong(), Texture.currentTextureMemory);
            File.AppendAllText(Path.Combine(DirectoryPath, "checkpoints.csv"), row + "\n");
        }

        public void WritePhase(string name, FrameSample[] samples, int gcCollections)
        {
            using (var csv = new StreamWriter(Path.Combine(DirectoryPath, $"{name}.csv")))
            {
                csv.WriteLine("unity_frame,frame_advance,wall_frame_ms,main_thread_ms,gc_allocated_bytes," +
                    "unity_allocated_bytes,unity_reserved_bytes,mono_used_bytes,texture_cpu_gpu_bytes");
                foreach (var sample in samples)
                {
                    csv.WriteLine(string.Join(",", sample.UnityFrame, sample.FrameAdvance, Ms(sample.WallMilliseconds),
                        Ms(sample.MainThreadMilliseconds), Number(sample.GcAllocatedBytes), sample.UnityAllocated,
                        sample.UnityReserved, sample.MonoUsed, sample.TextureUsed));
                }
            }

            double[] wall = samples.Select(sample => sample.WallMilliseconds).OrderBy(value => value).ToArray();
            double[] main = samples.Where(sample => sample.MainThreadMilliseconds.HasValue)
                .Select(sample => sample.MainThreadMilliseconds.Value).OrderBy(value => value).ToArray();
            long[] gc = samples.Where(sample => sample.GcAllocatedBytes.HasValue)
                .Select(sample => sample.GcAllocatedBytes.Value).OrderBy(value => value).ToArray();
            var summary = string.Join(",", name, samples.Length, samples.Count(sample => sample.FrameAdvance != 1),
                Ms(Percentile(wall, 0.50)), Ms(Percentile(wall, 0.95)), Ms(Percentile(wall, 0.99)), Ms(wall.Last()),
                main.Length, Ms(Percentile(main, 0.50)), Ms(Percentile(main, 0.95)), Ms(Percentile(main, 0.99)),
                Ms(Percentile(main, 1.0)), gc.Length, gc.Length > 0 ? Number(gc.Sum()) : "",
                Number(Percentile(gc, 0.95)), Number(Percentile(gc, 0.99)), Number(Percentile(gc, 1.0)), gcCollections,
                MemoryColumns(samples, sample => sample.UnityAllocated), MemoryColumns(samples, sample => sample.UnityReserved),
                MemoryColumns(samples, sample => sample.MonoUsed), MemoryColumns(samples, sample => sample.TextureUsed));
            File.AppendAllText(Path.Combine(DirectoryPath, "summary.csv"), summary + "\n");
        }

        private static string MemoryColumns(FrameSample[] samples, Func<FrameSample, long> metric) =>
            FormattableString.Invariant($"{metric(samples[0])},{metric(samples[^1])},{samples.Max(metric)}");

        private static T? Percentile<T>(T[] sorted, double p) where T : struct =>
            sorted.Length == 0 ? null : sorted[(int)Math.Ceiling(p * sorted.Length) - 1];

        private static string Ms(double? value) => value?.ToString("F4", CultureInfo.InvariantCulture) ?? "";
        private static string Number(long? value) => value?.ToString(CultureInfo.InvariantCulture) ?? "";

        public void Dispose()
        {
            _mainThread.Dispose();
            _gcAllocation.Dispose();
        }

        internal readonly struct FrameSample
        {
            public readonly int UnityFrame;
            public readonly int FrameAdvance;
            public readonly double WallMilliseconds;
            public readonly double? MainThreadMilliseconds;
            public readonly long? GcAllocatedBytes;
            public readonly long UnityAllocated;
            public readonly long UnityReserved;
            public readonly long MonoUsed;
            public readonly long TextureUsed;

            public FrameSample(int unityFrame, int frameAdvance, double wallMilliseconds, double? mainThreadMilliseconds,
                long? gcAllocatedBytes, long unityAllocated, long unityReserved, long monoUsed, long textureUsed)
            {
                UnityFrame = unityFrame;
                FrameAdvance = frameAdvance;
                WallMilliseconds = wallMilliseconds;
                MainThreadMilliseconds = mainThreadMilliseconds;
                GcAllocatedBytes = gcAllocatedBytes;
                UnityAllocated = unityAllocated;
                UnityReserved = unityReserved;
                MonoUsed = monoUsed;
                TextureUsed = textureUsed;
            }
        }
    }
}
