using System;
using System.Collections.Generic;
using System.Collections.ObjectModel;
using System.IO;
using Newtonsoft.Json.Linq;

namespace Sanguo.Config
{
    public sealed class WorldMapChunkInfo
    {
        internal WorldMapChunkInfo(JToken row)
        {
            Row = (int)row["row"];
            Col = (int)row["col"];
            X = (int)row["x"];
            Y = (int)row["y"];
            Width = (int)row["width"];
            Height = (int)row["height"];
            AssetPath = (string)row["asset_path"];
        }

        public int Row { get; }
        public int Col { get; }
        public int X { get; }
        public int Y { get; }
        public int Width { get; }
        public int Height { get; }
        public string AssetPath { get; }
    }

    public sealed class WorldMapFogZone
    {
        internal WorldMapFogZone(JToken row)
        {
            UnlockAfterStage = (int)row["unlock_after_stage"];
            CenterX = (float)row["center_x"];
            CenterY = (float)row["center_y"];
            RadiusX = (float)row["radius_x"];
            RadiusY = (float)row["radius_y"];
        }

        /// <summary>
        /// Stage ID that must be cleared to disperse this chapter's fog.
        /// Chapter 1 = 0 (unlocked by default), Chapter 2 = 10, Chapter 3 = 20, ...
        /// </summary>
        public int UnlockAfterStage { get; }
        public float CenterX { get; }
        public float CenterY { get; }
        public float RadiusX { get; }
        public float RadiusY { get; }

        public bool IsUnlocked(int clearedMaxStage) => clearedMaxStage >= UnlockAfterStage;
    }

    public sealed class WorldMapChapterNode
    {
        internal WorldMapChapterNode(JToken row)
        {
            ChapterId = (int)row["chapter_id"];
            Name = (string)row["name"];
            Location = (string)row["location"];
            Terrain = (string)row["terrain"];
            Region = (string)row["region"];
            X = (float)row["x"];
            Y = (float)row["y"];
            BossStageId = row["boss_stage_id"] != null ? (int)row["boss_stage_id"] : ChapterId * 10;
            EliteBossIds = ReadIntList(row["elite_boss_ids"]);
            FogZone = row["fog_zone"] != null ? new WorldMapFogZone(row["fog_zone"]) : null;
        }

        public int ChapterId { get; }
        public string Name { get; }
        public string Location { get; }
        public string Terrain { get; }
        public string Region { get; }
        public float X { get; }
        public float Y { get; }
        /// <summary>Every 10th stage is the chapter's grand castle and unified Elite Challenge hub.</summary>
        public int BossStageId { get; }
        public IReadOnlyList<int> EliteBossIds { get; }
        public WorldMapFogZone FogZone { get; }

        private static IReadOnlyList<int> ReadIntList(JToken token)
        {
            var list = new List<int>();
            if (token is JArray arr)
            {
                foreach (var item in arr) list.Add((int)item);
            }
            return list.AsReadOnly();
        }
    }

    public sealed class WorldMapStageNode
    {
        internal WorldMapStageNode(JToken row)
        {
            StageId = (int)row["stage_id"];
            ChapterId = (int)row["chapter_id"];
            Ordinal = (int)row["ordinal"];
            X = (float)row["x"];
            Y = (float)row["y"];
            SpriteKey = (string)row["sprite_key"];
            Scale = row["scale"] != null ? (float)row["scale"] : 1f;
            IsChapterBoss = row["is_chapter_boss"] != null && (bool)row["is_chapter_boss"];
            IsEliteHub = row["is_elite_hub"] != null ? (bool)row["is_elite_hub"] : IsChapterBoss;
            CustomDisplayNumber = (string)row["display_number"];
            CustomDisplayName = (string)row["display_name"];
            DefaultName = (string)row["default_name"];
            Terrain = (string)row["terrain"];
            ReuseForElite = row["reuse_for_elite"] == null || (bool)row["reuse_for_elite"];
            EliteBossId = row["elite_boss_id"] != null ? (int)row["elite_boss_id"] : 0;
        }

        public int StageId { get; }
        public int ChapterId { get; }
        public int Ordinal { get; }
        public float X { get; }
        public float Y { get; }
        public string SpriteKey { get; }
        public float Scale { get; }
        public bool IsChapterBoss { get; }
        public bool IsEliteHub { get; }
        public string CustomDisplayNumber { get; }
        public string CustomDisplayName { get; }
        public string DefaultName { get; }
        public string Terrain { get; }
        public bool ReuseForElite { get; }
        public int EliteBossId { get; }

        public string ResolveDisplayNumber(string runtimeOverride = null)
        {
            if (!string.IsNullOrWhiteSpace(runtimeOverride)) return runtimeOverride;
            if (!string.IsNullOrWhiteSpace(CustomDisplayNumber)) return CustomDisplayNumber;
            return StageId.ToString();
        }

        public string ResolveDisplayName(IReadOnlyDictionary<int, StageConfig> campaignStages = null, string runtimeOverride = null)
        {
            if (!string.IsNullOrWhiteSpace(runtimeOverride)) return runtimeOverride;
            if (!string.IsNullOrWhiteSpace(CustomDisplayName)) return CustomDisplayName;
            if (campaignStages != null && campaignStages.TryGetValue(StageId, out var stage) && !string.IsNullOrWhiteSpace(stage.Name))
                return stage.Name;
            return DefaultName ?? ("关卡 " + StageId);
        }
    }

    /// <summary>
    /// Extensible data-driven Three Kingdoms World Map layout configuration.
    /// Supports 400+ campaign stages, chunked streaming terrain tiles, 16+ transparent castle sprites,
    /// chapter-based Fog of War (default stages 1-10 clear; clearing stage 10 unlocks 11-20 fog, etc.),
    /// unified burning VFX on uncleared visible stages, and runtime-editable city numbers/names.
    /// </summary>
    public sealed class CampaignWorldMapConfig
    {
        private readonly Dictionary<int, string> _runtimeNameOverrides = new Dictionary<int, string>();
        private readonly Dictionary<int, string> _runtimeNumberOverrides = new Dictionary<int, string>();

        public CampaignWorldMapConfig(JObject root)
        {
            if (root == null) throw new ArgumentNullException(nameof(root));
            Version = (string)root["version"] ?? "3.2";
            var map = root["map"];
            MapWidth = (int)map["width"];
            MapHeight = (int)map["height"];
            ChunkSize = (int)map["chunk_size"];
            ChunkCols = (int)map["chunk_cols"];
            ChunkRows = (int)map["chunk_rows"];
            OverviewAssetPath = (string)map["overview_lod"] ?? "Assets/GameRes/Map/world_overview_lod.png";
            OverviewHighAssetPath = (string)map["overview_lod_high"];

            var vfx = root["vfx_assets"];
            if (vfx != null)
            {
                BurningVfxAssetPath = (string)vfx["castle_burning"];
                FogCloudAssetPath = (string)vfx["war_fog_cloud"];
                WispyFogAssetPath = (string)vfx["war_fog_wispy"] ?? "Assets/GameRes/Map/VFX/war_fog_wispy_seamless.png";
            }
            else
            {
                WispyFogAssetPath = "Assets/GameRes/Map/VFX/war_fog_wispy_seamless.png";
            }

            var chunks = new List<WorldMapChunkInfo>();
            foreach (var c in root["chunks"]) chunks.Add(new WorldMapChunkInfo(c));
            Chunks = chunks.AsReadOnly();

            var sprites = new Dictionary<string, string>(StringComparer.Ordinal);
            foreach (var prop in ((JObject)root["castle_sprites"]).Properties())
                sprites[prop.Name] = (string)prop.Value;
            CastleSpritePaths = new ReadOnlyDictionary<string, string>(sprites);

            var chapters = new Dictionary<int, WorldMapChapterNode>();
            foreach (var ch in root["chapters"])
            {
                var node = new WorldMapChapterNode(ch);
                chapters[node.ChapterId] = node;
            }
            Chapters = new ReadOnlyDictionary<int, WorldMapChapterNode>(chapters);

            var stageList = new List<WorldMapStageNode>();
            var stageMap = new Dictionary<int, WorldMapStageNode>();
            foreach (var st in root["stages"])
            {
                var node = new WorldMapStageNode(st);
                stageList.Add(node);
                stageMap[node.StageId] = node;
            }
            OrderedStages = stageList.AsReadOnly();
            StagesById = new ReadOnlyDictionary<int, WorldMapStageNode>(stageMap);
        }

        public string Version { get; }
        public int MapWidth { get; }
        public int MapHeight { get; }
        public int ChunkSize { get; }
        public int ChunkCols { get; }
        public int ChunkRows { get; }
        public string OverviewAssetPath { get; }
        public string OverviewHighAssetPath { get; }
        public string BurningVfxAssetPath { get; }
        public string FogCloudAssetPath { get; }
        public string WispyFogAssetPath { get; }
        public IReadOnlyList<WorldMapChunkInfo> Chunks { get; }
        public IReadOnlyDictionary<string, string> CastleSpritePaths { get; }
        public IReadOnlyDictionary<int, WorldMapChapterNode> Chapters { get; }
        public IReadOnlyList<WorldMapStageNode> OrderedStages { get; }
        public IReadOnlyDictionary<int, WorldMapStageNode> StagesById { get; }

        public static CampaignWorldMapConfig LoadFromJson(string jsonText) =>
            new CampaignWorldMapConfig(JObject.Parse(jsonText));

        public static CampaignWorldMapConfig LoadFromFile(string path) =>
            LoadFromJson(File.ReadAllText(path));

        public bool IsChapterFogUnlocked(int chapterId, int clearedMaxStage)
        {
            if (Chapters.TryGetValue(chapterId, out var ch) && ch.FogZone != null)
                return ch.FogZone.IsUnlocked(clearedMaxStage);
            return clearedMaxStage >= (chapterId - 1) * 10;
        }

        public bool IsStageVisible(int stageId, int clearedMaxStage)
        {
            if (!StagesById.TryGetValue(stageId, out var node)) return false;
            return IsChapterFogUnlocked(node.ChapterId, clearedMaxStage);
        }

        /// <summary>
        /// Every visible uncleared stage renders the unified burning-castle VFX until cleared.
        /// </summary>
        public bool IsStageBurning(int stageId, int clearedMaxStage) =>
            IsStageVisible(stageId, clearedMaxStage) && stageId > clearedMaxStage;

        /// <summary>
        /// Every 10th grand castle unlocks its Elite Challenge hub once that chapter's 10th stage is cleared.
        /// </summary>
        public bool IsEliteHubUnlocked(int chapterId, int clearedMaxStage) =>
            Chapters.TryGetValue(chapterId, out var ch) && clearedMaxStage >= ch.BossStageId;

        public int CityLabelRevision { get; private set; }

        public void SetRuntimeCityLabel(int stageId, string displayNumber = null, string displayName = null)
        {
            if (displayNumber != null) _runtimeNumberOverrides[stageId] = displayNumber;
            if (displayName != null) _runtimeNameOverrides[stageId] = displayName;
            if (displayNumber != null || displayName != null) CityLabelRevision++;
        }

        public bool HasCustomDisplayName(int stageId)
        {
            return (_runtimeNameOverrides.TryGetValue(stageId, out var value) && !string.IsNullOrWhiteSpace(value)) ||
                (StagesById.TryGetValue(stageId, out var stage) && !string.IsNullOrWhiteSpace(stage.CustomDisplayName));
        }

        public string GetDisplayNumber(int stageId)
        {
            _runtimeNumberOverrides.TryGetValue(stageId, out var ov);
            return StagesById.TryGetValue(stageId, out var node) ? node.ResolveDisplayNumber(ov) : stageId.ToString();
        }

        public string GetDisplayName(int stageId, IReadOnlyDictionary<int, StageConfig> campaignStages = null)
        {
            _runtimeNameOverrides.TryGetValue(stageId, out var ov);
            return StagesById.TryGetValue(stageId, out var node) ? node.ResolveDisplayName(campaignStages, ov) : string.Empty;
        }
    }
}
