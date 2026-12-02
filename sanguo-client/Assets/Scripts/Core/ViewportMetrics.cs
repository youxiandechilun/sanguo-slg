using System;

namespace Sanguo.Core
{
    public readonly struct ViewportRect : IEquatable<ViewportRect>
    {
        public ViewportRect(float x, float y, float width, float height)
        {
            X = x;
            Y = y;
            Width = width;
            Height = height;
        }

        public float X { get; }
        public float Y { get; }
        public float Width { get; }
        public float Height { get; }
        public float Right => X + Width;
        public float Top => Y + Height;

        public bool Equals(ViewportRect other) =>
            X == other.X && Y == other.Y && Width == other.Width && Height == other.Height;

        public override bool Equals(object obj) => obj is ViewportRect rect && Equals(rect);
        public override int GetHashCode() => HashCode.Combine(X, Y, Width, Height);
    }

    public readonly struct ViewportMetrics
    {
        public const int ReferenceWidth = 1920;
        public const int ReferenceHeight = 1080;
        public const float MinLandscapeAspect = 16f / 9;
        public const float MaxLandscapeAspect = 21f / 9;

        internal ViewportMetrics(ViewportRect screen, ViewportRect safeArea, ViewportRect viewport, float scale)
        {
            Screen = screen;
            SafeArea = safeArea;
            Viewport = viewport;
            ReferenceScale = scale;
        }

        public ViewportRect Screen { get; }
        public ViewportRect SafeArea { get; }
        public ViewportRect Viewport { get; }
        public float ReferenceScale { get; }
        public float Aspect => Viewport.Height > 0 ? Viewport.Width / Viewport.Height : 0;
        public bool IsLandscape => Screen.Width >= Screen.Height && Screen.Height > 0;
    }

    public static class SafeAreaViewport
    {
        public static ViewportMetrics Calculate(int width, int height, ViewportRect safeArea)
        {
            if (width <= 0 || height <= 0)
                return default;

            var screen = new ViewportRect(0, 0, width, height);
            float left = Math.Clamp(safeArea.X, 0, width);
            float bottom = Math.Clamp(safeArea.Y, 0, height);
            float safeWidth = Math.Clamp(safeArea.Right, left, width) - left;
            float safeHeight = Math.Clamp(safeArea.Top, bottom, height) - bottom;
            if (!(safeWidth > 0 && safeHeight > 0))
                return new ViewportMetrics(screen, default, default, 0);

            var safe = new ViewportRect(left, bottom, safeWidth, safeHeight);
            float viewWidth = Math.Min(safeWidth, safeHeight * ViewportMetrics.MaxLandscapeAspect);
            float viewHeight = Math.Min(safeHeight, safeWidth / ViewportMetrics.MinLandscapeAspect);
            var viewport = new ViewportRect(left + (safeWidth - viewWidth) / 2,
                bottom + (safeHeight - viewHeight) / 2, viewWidth, viewHeight);
            float scale = Math.Min(viewWidth / ViewportMetrics.ReferenceWidth, viewHeight / ViewportMetrics.ReferenceHeight);
            return new ViewportMetrics(screen, safe, viewport, scale);
        }
    }
}
