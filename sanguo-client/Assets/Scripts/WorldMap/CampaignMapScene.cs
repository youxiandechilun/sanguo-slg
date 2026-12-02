using Sanguo.Config;
using UnityEngine;

namespace Sanguo.WorldMap
{
    [RequireComponent(typeof(WorldMapStreamRenderer))]
    public sealed class CampaignMapScene : MonoBehaviour
    {
        [SerializeField] private TextAsset mapDefinition;
        [SerializeField] private Camera mapCamera;

        private void Start()
        {
            var config = CampaignWorldMapConfig.LoadFromJson(mapDefinition.text);
            var renderer = GetComponent<WorldMapStreamRenderer>();
            renderer.Initialize(config, targetCamera: mapCamera);
            renderer.FocusStage(1);
        }
    }
}
