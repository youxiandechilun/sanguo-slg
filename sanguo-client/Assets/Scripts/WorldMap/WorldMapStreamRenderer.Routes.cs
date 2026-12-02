using UnityEngine;

namespace Sanguo.WorldMap
{
    public sealed partial class WorldMapStreamRenderer
    {
        private WorldMapRouteLayer _routeLayer;

        private void SetupRouteLayer()
        {
            var shader = Resources.Load<Shader>("CampaignMap/WorldMapRoute");
            if (shader == null)
            {
                Debug.LogWarning("[WorldMap] 无法加载主线路线着色器。", this);
                return;
            }
            _routeLayer = new WorldMapRouteLayer(transform, _config, _coord, shader);
        }

        private void UpdateRouteLayer(bool overview)
        {
            _routeLayer?.Update(_clearedMaxStage, overview);
        }

        private void DisposeRouteLayer()
        {
            _routeLayer?.Dispose();
            _routeLayer = null;
        }
    }
}
