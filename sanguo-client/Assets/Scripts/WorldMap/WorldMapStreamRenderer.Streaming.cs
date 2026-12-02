using System;
using System.Collections.Generic;
using UnityEngine;

namespace Sanguo.WorldMap
{
    public sealed partial class WorldMapStreamRenderer
    {
        private readonly Dictionary<int, ChunkRequest> _requests = new Dictionary<int, ChunkRequest>(4);
        private readonly HashSet<int> _reportedLoadFailures = new HashSet<int>();
        private float _retryFailedAfter;
        private int _lastLoadFrame = -1;
        private int _loadsStartedThisFrame;

        private sealed class ChunkRequest
        {
            public int Index;
            public string Path;
            public IWorldMapAssetProvider Provider;
        }

        private int GetLoadAllowance()
        {
            if (_planner.HasFailedLoads && Time.unscaledTime >= _retryFailedAfter)
            {
                _planner.RetryFailedLoads();
            }
            if (_lastLoadFrame != Time.frameCount)
            {
                _lastLoadFrame = Time.frameCount;
                _loadsStartedThisFrame = 0;
            }
            int concurrency = Math.Max(1, maxChunkLoadsPerFrame);
            return Math.Max(0, concurrency - Math.Max(_requests.Count, _loadsStartedThisFrame));
        }

        private void RequestChunk(int index)
        {
            // 相机移出后又返回时，继续使用之前已发出的读盘请求。
            if (_requests.ContainsKey(index)) return;
            if (_requests.Count + _activeChunks.Count >= _planner.MaxResidentChunks)
            {
                // 已移出屏幕的异步读盘仍占内存名额，等其完成再发起新请求。
                _planner.DeferChunk(index);
                return;
            }
            var request = new ChunkRequest
            {
                Index = index, Path = _config.Chunks[index].AssetPath, Provider = _provider
            };
            _requests.Add(index, request);
            _loadsStartedThisFrame++;
            if (_provider is IWorldMapAsyncAssetProvider asyncProvider)
            {
                asyncProvider.LoadTextureAsync(request.Path, texture => CompleteChunk(request, texture));
            }
            else
            {
                CompleteChunk(request, _provider.LoadTexture(request.Path));
            }
        }

        private void CompleteChunk(ChunkRequest request, Texture2D texture)
        {
            // 回调可能迟于缩放、退出地图、甚至同一组件的下一次 Initialize。
            // 从未运行过的组件可能先被 Unity 销毁且未收到 OnDestroy，托管回调仍然存在。
            if (this == null && _config != null) DisposeMap(reinitializing: false);
            if (!_requests.TryGetValue(request.Index, out var current) || current != request)
            {
                if (texture != null) request.Provider.ReleaseTexture(request.Path, texture);
                return;
            }
            _requests.Remove(request.Index);
            if (!_planner.IsResident(request.Index))
            {
                if (texture != null) request.Provider.ReleaseTexture(request.Path, texture);
                return;
            }
            if (texture == null)
            {
                if (!_planner.HasFailedLoads) _retryFailedAfter = Time.unscaledTime + 5f;
                _planner.MarkLoadFailed(request.Index);
                if (_reportedLoadFailures.Add(request.Index))
                    Debug.LogWarning($"[WorldMap] 地形分块加载失败，暂用概览图。资源路径 {request.Path}", this);
                return;
            }
            DisplayChunk(request.Index, texture);
        }

        private void OnDestroy()
        {
            DisposeMap(reinitializing: false);
        }

        /// <summary>显式关闭地图，释放图块和材质，可在同一组件上重新 Initialize。</summary>
        public void CloseMap()
        {
            if (_cameraController != null) _cameraController.enabled = false;
            DisposeMap(reinitializing: this != null);
        }

        private void DisposeMap(bool reinitializing)
        {
            if (_config == null) return;
            _requests.Clear();
            _reportedLoadFailures.Clear();
            foreach (var chunk in _activeChunks.Values)
            {
                if (chunk.Texture != null) _provider.ReleaseTexture(chunk.AssetPath, chunk.Texture);
                if (reinitializing) RemoveChild(chunk.Root);
            }
            if (reinitializing)
            {
                foreach (var chunk in _chunkPool) RemoveChild(chunk.Root);
                foreach (var stage in _activeStages.Values) RemoveChild(stage.Root);
                foreach (var stage in _stagePool) RemoveChild(stage.Root);
                if (_overviewRenderer != null) RemoveChild(_overviewRenderer.gameObject);
            }
            _chunkPool.Clear();
            _activeChunks.Clear();
            _activeStages.Clear();
            _stagePool.Clear();
            _castleSpriteCache.Clear();
            _burningVfxSprite = null;
            _cityLabels?.Dispose();
            _cityLabels = null;
            DisposeRouteLayer();
            // 即使原生组件已销毁，仍可通过托管所有者释放它创建的材质和遮罩。
            fogController?.DisposeRuntimeAssets();
            if (_overviewTexture != null) _provider.ReleaseTexture(_overviewPath, _overviewTexture);
            if (_wispyTexture != null) _provider.ReleaseTexture(_config.WispyFogAssetPath, _wispyTexture);
            _overviewTexture = null;
            _wispyTexture = null;
            DestroyRuntimeAsset(_sharedTerrainMaterial);
            DestroyRuntimeAsset(_sharedBurnMaterial);
            _sharedTerrainMaterial = null;
            _sharedBurnMaterial = null;
            _config = null;
            _planner = null;
        }

        private static void RemoveChild(GameObject child)
        {
            child.SetActive(false);
            DestroyRuntimeAsset(child);
        }

        internal static void DestroyRuntimeAsset(UnityEngine.Object asset)
        {
            if (asset == null) return;
            if (Application.isPlaying) Destroy(asset);
            else DestroyImmediate(asset);
        }
    }
}
