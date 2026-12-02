using System;
using System.Collections.Generic;
using System.Collections.ObjectModel;
using System.IO;
using Newtonsoft.Json.Linq;

namespace Sanguo.Config
{
    /// <summary>主城单个可独立替换建筑节点的布局与交互配置。</summary>
    public sealed class MainCityBuildingNode
    {
        internal MainCityBuildingNode(JToken row)
        {
            Id = (string)row["id"] ?? string.Empty;
            Name = (string)row["name"] ?? string.Empty;
            MinLevel = row["min_level"] != null ? (int)row["min_level"] : 1;
            Destinations = ReadStringList(row["destinations"]);
            SpritePath = (string)row["sprite_path"] ?? string.Empty;
            X = (float)row["x"];
            Y = (float)row["y"];
            Width = (float)row["width"];
            Height = (float)row["height"];
            Scale = row["scale"] != null ? (float)row["scale"] : 1f;
            SortingOrder = row["sorting_order"] != null ? (int)row["sorting_order"] : 10;
            HitHalfWidth = row["hit_half_width"] != null ? (float)row["hit_half_width"] : Width * 0.4f;
            HitHalfHeight = row["hit_half_height"] != null ? (float)row["hit_half_height"] : Height * 0.36f;
            PlaqueX = row["plaque_x"] != null ? (float)row["plaque_x"] : X;
            PlaqueY = row["plaque_y"] != null ? (float)row["plaque_y"] : Y + Height * 0.35f;
        }

        public string Id { get; }
        public string Name { get; }
        public int MinLevel { get; }
        public IReadOnlyList<string> Destinations { get; }
        public string SpritePath { get; }
        public float X { get; }
        public float Y { get; }
        public float Width { get; }
        public float Height { get; }
        public float Scale { get; }
        public int SortingOrder { get; }
        public float HitHalfWidth { get; }
        public float HitHalfHeight { get; }
        public float PlaqueX { get; }
        public float PlaqueY { get; }

        private static IReadOnlyList<string> ReadStringList(JToken token)
        {
            var list = new List<string>();
            if (token is JArray array)
            {
                foreach (var item in array)
                {
                    string value = (string)item;
                    if (!string.IsNullOrEmpty(value)) list.Add(value);
                }
            }
            return new ReadOnlyCollection<string>(list);
        }
    }

    /// <summary>单张主城底图与嵌入式可替换建筑配置表。</summary>
    public sealed class MainCityMapConfig
    {
        private readonly Dictionary<string, MainCityBuildingNode> _byId;

        private MainCityMapConfig(JObject root)
        {
            Version = (string)root["version"] ?? "1.0";
            MapWidth = (int)root["map_width"];
            MapHeight = (int)root["map_height"];
            PixelsPerUnit = root["pixels_per_unit"] != null ? (float)root["pixels_per_unit"] : 100f;
            DefaultFocusX = root["default_focus_x"] != null ? (float)root["default_focus_x"] : MapWidth * 0.5f;
            DefaultFocusY = root["default_focus_y"] != null ? (float)root["default_focus_y"] : MapHeight * 0.5f;
            CameraZoomRatio = root["camera_zoom_ratio"] != null ? (float)root["camera_zoom_ratio"] : 0.82f;
            MinZoomRatio = root["min_zoom_ratio"] != null ? (float)root["min_zoom_ratio"] : 0.72f;
            MaxZoomRatio = root["max_zoom_ratio"] != null ? (float)root["max_zoom_ratio"] : 0.92f;
            BaseMapAssetPath = (string)root["base_map_asset_path"] ?? string.Empty;
            PlaqueBgAssetPath = (string)root["plaque_bg_asset_path"] ?? string.Empty;
            RedDotAssetPath = (string)root["red_dot_asset_path"] ?? string.Empty;

            var list = new List<MainCityBuildingNode>();
            _byId = new Dictionary<string, MainCityBuildingNode>(StringComparer.OrdinalIgnoreCase);
            if (root["buildings"] is JArray buildings)
            {
                foreach (var item in buildings)
                {
                    var node = new MainCityBuildingNode(item);
                    if (string.IsNullOrEmpty(node.Id) || _byId.ContainsKey(node.Id)) continue;
                    list.Add(node);
                    _byId.Add(node.Id, node);
                }
            }
            Buildings = new ReadOnlyCollection<MainCityBuildingNode>(list);
        }

        public string Version { get; }
        public int MapWidth { get; }
        public int MapHeight { get; }
        public float PixelsPerUnit { get; }
        public float DefaultFocusX { get; }
        public float DefaultFocusY { get; }
        public float CameraZoomRatio { get; }
        public float MinZoomRatio { get; }
        public float MaxZoomRatio { get; }
        public string BaseMapAssetPath { get; }
        public string PlaqueBgAssetPath { get; }
        public string RedDotAssetPath { get; }
        public IReadOnlyList<MainCityBuildingNode> Buildings { get; }

        public bool TryGetBuilding(string id, out MainCityBuildingNode building)
        {
            if (string.IsNullOrEmpty(id))
            {
                building = null;
                return false;
            }
            return _byId.TryGetValue(id, out building);
        }

        public static MainCityMapConfig LoadFromJson(string json)
        {
            if (string.IsNullOrWhiteSpace(json)) throw new ArgumentException("主城地图配置 JSON 为空。", nameof(json));
            return new MainCityMapConfig(JObject.Parse(json));
        }

        public static MainCityMapConfig LoadFromFile(string path)
        {
            return LoadFromJson(File.ReadAllText(path));
        }
    }
}
