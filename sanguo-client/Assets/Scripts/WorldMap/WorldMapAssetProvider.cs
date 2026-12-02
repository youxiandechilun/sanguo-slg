using System;
using UnityEngine;

namespace Sanguo.WorldMap
{
    public interface IWorldMapAssetProvider
    {
        Texture2D LoadTexture(string assetPath);
        void ReleaseTexture(string assetPath, Texture2D texture);
        Sprite LoadSprite(string assetPath);
    }

    /// <summary>每个请求在主线程回调一次。资源不存在时返回 null。</summary>
    public interface IWorldMapAsyncAssetProvider
    {
        void LoadTextureAsync(string assetPath, Action<Texture2D> completed);
    }
}
