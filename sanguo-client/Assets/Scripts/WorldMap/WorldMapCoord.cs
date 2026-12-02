using System;
using Sanguo.Config;

namespace Sanguo.WorldMap
{
    /// <summary>
    /// Immutable axis-aligned rectangle in world map pixel coordinates (origin at top-left, +X right, +Y down).
    /// </summary>
    public readonly struct MapPixelRect
    {
        public MapPixelRect(float minX, float minY, float maxX, float maxY)
        {
            MinX = minX;
            MinY = minY;
            MaxX = maxX;
            MaxY = maxY;
        }

        public float MinX { get; }
        public float MinY { get; }
        public float MaxX { get; }
        public float MaxY { get; }
        public float Width => MaxX - MinX;
        public float Height => MaxY - MinY;
        public float CenterX => (MinX + MaxX) * 0.5f;
        public float CenterY => (MinY + MaxY) * 0.5f;

        public bool Intersects(float x, float y, float width, float height)
        {
            return x < MaxX && (x + width) > MinX && y < MaxY && (y + height) > MinY;
        }

        public bool Contains(float x, float y)
        {
            return x >= MinX && x <= MaxX && y >= MinY && y <= MaxY;
        }

        public MapPixelRect Expand(float padX, float padY)
        {
            return new MapPixelRect(MinX - padX, MinY - padY, MaxX + padX, MaxY + padY);
        }
    }

    /// <summary>
    /// Converts between top-left pixel coordinates in campaign_world_map.json
    /// and Unity world space (origin at map bottom-left, +X right, +Y up).
    /// </summary>
    public readonly struct WorldMapCoord
    {
        public WorldMapCoord(int mapWidth, int mapHeight, float pixelsPerUnit = 100f)
        {
            if (mapWidth <= 0) throw new ArgumentOutOfRangeException(nameof(mapWidth));
            if (mapHeight <= 0) throw new ArgumentOutOfRangeException(nameof(mapHeight));
            if (pixelsPerUnit <= 0f) throw new ArgumentOutOfRangeException(nameof(pixelsPerUnit));

            MapWidth = mapWidth;
            MapHeight = mapHeight;
            PixelsPerUnit = pixelsPerUnit;
            WorldWidth = mapWidth / pixelsPerUnit;
            WorldHeight = mapHeight / pixelsPerUnit;
        }

        public int MapWidth { get; }
        public int MapHeight { get; }
        public float PixelsPerUnit { get; }
        public float WorldWidth { get; }
        public float WorldHeight { get; }

        public static WorldMapCoord FromConfig(CampaignWorldMapConfig config, float pixelsPerUnit = 100f)
        {
            if (config == null) throw new ArgumentNullException(nameof(config));
            return new WorldMapCoord(config.MapWidth, config.MapHeight, pixelsPerUnit);
        }

        public (float worldX, float worldY) PixelToWorld(float pixelX, float pixelY)
        {
            return (pixelX / PixelsPerUnit, (MapHeight - pixelY) / PixelsPerUnit);
        }

        public (float pixelX, float pixelY) WorldToPixel(float worldX, float worldY)
        {
            return (worldX * PixelsPerUnit, MapHeight - worldY * PixelsPerUnit);
        }

        public (float centerX, float centerY, float sizeX, float sizeY) ChunkToWorldQuad(WorldMapChunkInfo chunk)
        {
            if (chunk == null) throw new ArgumentNullException(nameof(chunk));
            float sizeX = chunk.Width / PixelsPerUnit;
            float sizeY = chunk.Height / PixelsPerUnit;
            float centerPixelX = chunk.X + chunk.Width * 0.5f;
            float centerPixelY = chunk.Y + chunk.Height * 0.5f;
            var (wx, wy) = PixelToWorld(centerPixelX, centerPixelY);
            return (wx, wy, sizeX, sizeY);
        }

        public MapPixelRect WorldViewToPixelRect(float camWorldX, float camWorldY, float halfWorldWidth, float halfWorldHeight)
        {
            float leftPx = (camWorldX - halfWorldWidth) * PixelsPerUnit;
            float rightPx = (camWorldX + halfWorldWidth) * PixelsPerUnit;
            float topPx = MapHeight - (camWorldY + halfWorldHeight) * PixelsPerUnit;
            float bottomPx = MapHeight - (camWorldY - halfWorldHeight) * PixelsPerUnit;
            return new MapPixelRect(leftPx, topPx, rightPx, bottomPx);
        }
    }
}
