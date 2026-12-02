using Sanguo.Config;
using UnityEngine;

namespace Sanguo.MainCity
{
    /// <summary>主城场景入口组件：加载单张主城底图与 8 栋独立可替换建筑并订阅建筑点击事件。</summary>
    [RequireComponent(typeof(MainCitySceneRenderer))]
    public sealed class MainCityScene : MonoBehaviour
    {
        [SerializeField] private TextAsset mapDefinition;
        [SerializeField] private Camera mapCamera;

        private MainCitySceneRenderer _renderer;

        public MainCitySceneRenderer Renderer => _renderer;

        private void Start()
        {
            if (mapDefinition == null)
            {
                Debug.LogError("[MainCity] 缺少主城地图配置 main_city_map.json。");
                return;
            }

            var config = MainCityMapConfig.LoadFromJson(mapDefinition.text);
            _renderer = GetComponent<MainCitySceneRenderer>();
            _renderer.Initialize(config, targetCamera: mapCamera);
            _renderer.BuildingClicked += OnBuildingClicked;
        }

        private void OnDestroy()
        {
            if (_renderer != null)
            {
                _renderer.BuildingClicked -= OnBuildingClicked;
            }
        }

        private static void OnBuildingClicked(MainCityBuildingNode building)
        {
            Debug.Log($"[MainCity] 点击建筑：{building.Name} ({building.Id}) -> 入口: {string.Join(", ", building.Destinations)}");
        }
    }
}
