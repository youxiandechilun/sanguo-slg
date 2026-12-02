using Sanguo.Config;

namespace Sanguo.MainCity
{
    /// <summary>主城地图像素坐标（左上角原点）与 Unity 世界坐标（左下角原点）的零分配转换。</summary>
    public readonly struct MainCityCoord
    {
        public MainCityCoord(int mapWidth, int mapHeight, float pixelsPerUnit)
        {
            MapWidth = mapWidth;
            MapHeight = mapHeight;
            PixelsPerUnit = pixelsPerUnit > 0f ? pixelsPerUnit : 100f;
            WorldWidth = mapWidth / PixelsPerUnit;
            WorldHeight = mapHeight / PixelsPerUnit;
        }

        public int MapWidth { get; }
        public int MapHeight { get; }
        public float PixelsPerUnit { get; }
        public float WorldWidth { get; }
        public float WorldHeight { get; }

        public static MainCityCoord FromConfig(MainCityMapConfig config, float pixelsPerUnitOverride = 0f)
        {
            float ppu = pixelsPerUnitOverride > 0f ? pixelsPerUnitOverride : config.PixelsPerUnit;
            return new MainCityCoord(config.MapWidth, config.MapHeight, ppu);
        }

        public (float x, float y) PixelToWorld(float pixelX, float pixelY)
        {
            return (pixelX / PixelsPerUnit, (MapHeight - pixelY) / PixelsPerUnit);
        }

        public (float x, float y) WorldToPixel(float worldX, float worldY)
        {
            return (worldX * PixelsPerUnit, MapHeight - worldY * PixelsPerUnit);
        }
    }
}
