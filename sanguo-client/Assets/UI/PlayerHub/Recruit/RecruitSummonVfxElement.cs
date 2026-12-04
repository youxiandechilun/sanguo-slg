using System;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Recruit
{
    public enum RecruitVfxQuality
    {
        White = 1,
        Green = 2,
        Blue = 3,
        Purple = 4,
        Red = 5
    }

    /// <summary>
    /// 全局全屏 · 三国水墨鎏金点将召唤演出（Unity UI Toolkit 原生 Painter2D + 行楷书法横幅）。
    /// 阶段：墨云聚势（对数螺线星火漩涡 + 双层古铜八卦星阵）
    /// → 天命跃迁（蓝→紫/赤金冲击波 + 震屏 + 干笔流光弧线 + 行楷大字与朱红印章）
    /// → 破阵爆发（旋转帝王圣光束 + 双层全屏冲击波 + 扇形十连流星 + 菱形金箔粒子爆射）。
    /// </summary>
    public sealed class RecruitSummonVfxOverlay : VisualElement, IDisposable
    {
        private const float DurationSeconds = 2.65f;

        private readonly struct QualityPalette
        {
            public readonly Color Primary;
            public readonly Color Secondary;
            public readonly Color InkTint;
            public readonly string Calligraphy;
            public readonly string Seal;
            public readonly float Shake;
            public readonly bool HasUpgradeFlash;

            public QualityPalette(Color primary, Color secondary, Color inkTint, string calligraphy, string seal, float shake, bool hasUpgradeFlash)
            {
                Primary = primary;
                Secondary = secondary;
                InkTint = inkTint;
                Calligraphy = calligraphy;
                Seal = seal;
                Shake = shake;
                HasUpgradeFlash = hasUpgradeFlash;
            }
        }

        private struct InkBlob
        {
            public float Angle;
            public float DistRatio;
            public float BaseRadius;
            public float Speed;
            public float Alpha;
        }

        private struct VortexParticle
        {
            public float Angle;
            public float RadiusRatio;
            public float AngularSpeed;
            public float Size;
            public bool IsGold;
            public float Delay;
        }

        private struct BurstParticle
        {
            public float Angle;
            public float Speed;
            public float Size;
            public float Gravity;
            public float Spin;
            public bool IsDiamond;
            public bool IsGold;
        }

        private struct Meteor
        {
            public float Angle;
            public float Speed;
            public float Delay;
            public float Width;
        }

        private sealed class SummonCanvas : VisualElement
        {
            private readonly InkBlob[] _inkBlobs = new InkBlob[14];
            private readonly VortexParticle[] _vortex = new VortexParticle[150];
            private readonly BurstParticle[] _burst = new BurstParticle[200];
            private Meteor[] _meteors = Array.Empty<Meteor>();

            private QualityPalette _palette;
            private RecruitVfxQuality _quality = RecruitVfxQuality.Blue;
            private float _progress;
            private System.Random _rng;

            public SummonCanvas()
            {
                pickingMode = PickingMode.Ignore;
                AddToClassList("recruit-vfx-canvas");
                generateVisualContent += OnGenerateVisualContent;
            }

            public void Prepare(RecruitVfxQuality quality, QualityPalette palette, int drawCount, int seed)
            {
                _quality = quality;
                _palette = palette;
                _progress = 0f;
                _rng = new System.Random(seed);

                for (int i = 0; i < _inkBlobs.Length; i++)
                {
                    _inkBlobs[i] = new InkBlob
                    {
                        Angle = (i / (float)_inkBlobs.Length) * Mathf.PI * 2f + NextRange(-0.22f, 0.22f),
                        DistRatio = NextRange(0.14f, 0.46f),
                        BaseRadius = NextRange(0.11f, 0.25f),
                        Speed = NextRange(0.55f, 1.25f),
                        Alpha = NextRange(0.24f, 0.48f)
                    };
                }

                for (int i = 0; i < _vortex.Length; i++)
                {
                    _vortex[i] = new VortexParticle
                    {
                        Angle = NextRange(0f, Mathf.PI * 2f),
                        RadiusRatio = NextRange(0.26f, 0.82f),
                        AngularSpeed = NextRange(1.8f, 4.2f) * (Next01() > 0.15f ? 1f : -1f),
                        Size = NextRange(1.6f, 4.0f),
                        IsGold = Next01() < 0.45f,
                        Delay = NextRange(0f, 0.14f)
                    };
                }

                for (int i = 0; i < _burst.Length; i++)
                {
                    _burst[i] = new BurstParticle
                    {
                        Angle = NextRange(0f, Mathf.PI * 2f),
                        Speed = 0.28f + Mathf.Pow(Next01(), 0.75f) * 0.9f,
                        Size = NextRange(2.2f, 5.8f),
                        Gravity = NextRange(0.08f, 0.22f),
                        Spin = NextRange(-6f, 6f),
                        IsDiamond = Next01() < 0.42f,
                        IsGold = Next01() < 0.52f
                    };
                }

                int meteorCount = drawCount >= 10 ? 10 : 3;
                _meteors = new Meteor[meteorCount];
                for (int i = 0; i < meteorCount; i++)
                {
                    float spread = meteorCount >= 10
                        ? -0.82f + (i / 9f) * 1.64f
                        : -0.35f + i * 0.35f;
                    _meteors[i] = new Meteor
                    {
                        Angle = -Mathf.PI * 0.5f + spread + NextRange(-0.04f, 0.04f),
                        Speed = NextRange(0.74f, 1.16f),
                        Delay = i * 0.022f,
                        Width = NextRange(2.8f, 5.2f)
                    };
                }

                MarkDirtyRepaint();
            }

            public void SetProgress(float progress)
            {
                _progress = Mathf.Clamp01(progress);
                MarkDirtyRepaint();
            }

            private float Next01() => (float)_rng.NextDouble();
            private float NextRange(float min, float max) => min + (max - min) * Next01();

            private void OnGenerateVisualContent(MeshGenerationContext ctx)
            {
                float w = contentRect.width;
                float h = contentRect.height;
                if (w < 1f || h < 1f) return;

                var p2d = ctx.painter2D;
                float p = _progress;
                float cx = w * 0.5f;
                float cy = h * 0.5f;
                float minDim = Mathf.Min(w, h);
                float maxDim = Mathf.Max(w, h);

                // 震屏偏移（跃迁变色与爆发瞬间）
                float shakeMag = 0f;
                if (_palette.HasUpgradeFlash && p > 0.42f && p < 0.54f)
                    shakeMag = _palette.Shake * 0.55f * (1f - Clamp01(p, 0.42f, 0.54f));
                if (p > 0.57f && p < 0.78f)
                    shakeMag = Mathf.Max(shakeMag, _palette.Shake * (1f - Clamp01(p, 0.57f, 0.78f)));
                if (shakeMag > 0.1f)
                {
                    cx += Mathf.Sin(p * 370f) * shakeMag;
                    cy += Mathf.Cos(p * 430f) * shakeMag;
                }

                bool upgraded = !_palette.HasUpgradeFlash || p >= 0.42f;
                Color curPrimary = upgraded ? _palette.Primary : new Color(0.48f, 0.82f, 1f, 1f);
                Color curSecondary = upgraded ? _palette.Secondary : new Color(0.18f, 0.58f, 0.94f, 1f);
                Color goldCol = new Color(1f, 0.9f, 0.62f, 1f);

                float fadeIn = EaseOutCubic(Clamp01(p, 0f, 0.12f));
                float fadeOut = 1f - EaseInCubic(Clamp01(p, 0.88f, 1f));
                float masterAlpha = fadeIn * fadeOut;

                // 1. 全屏墨幕压暗
                FillRect(p2d, 0f, 0f, w, h, new Color(0.043f, 0.027f, 0.02f, 0.88f * masterAlpha));

                // 中心品质氛围光晕（多层同心柔光）
                Color auraCol = upgraded ? _palette.InkTint : new Color(0.07f, 0.14f, 0.22f, 0.5f);
                for (int layer = 3; layer >= 1; layer--)
                {
                    float r = maxDim * (0.18f * layer);
                    Color c = auraCol;
                    c.a = auraCol.a * (0.36f / layer) * masterAlpha;
                    FillCircle(p2d, cx, cy, r, c);
                }

                // 2. 水墨烟云扩散
                float inkSpread = EaseOutCubic(Clamp01(p, 0f, 0.65f));
                for (int i = 0; i < _inkBlobs.Length; i++)
                {
                    var blob = _inkBlobs[i];
                    float bx = cx + Mathf.Cos(blob.Angle + p * 0.35f) * maxDim * blob.DistRatio * (0.6f + inkSpread * 0.55f);
                    float by = cy + Mathf.Sin(blob.Angle + p * 0.35f) * minDim * blob.DistRatio * (0.6f + inkSpread * 0.55f);
                    float br = minDim * blob.BaseRadius * (0.7f + inkSpread * blob.Speed);
                    FillCircle(p2d, bx, by, br, new Color(0.03f, 0.02f, 0.015f, blob.Alpha * 0.55f * masterAlpha));
                }

                // 3. 阶段一（0 ~ 0.64）：古铜八卦双环星阵 + 向心漩涡星火
                if (p < 0.64f)
                {
                    float chargeT = Clamp01(p, 0f, 0.58f);
                    float chargeAlpha = Clamp01(p, 0f, 0.1f) * (1f - Clamp01(p, 0.56f, 0.64f));
                    float ringScale = 1.18f - EaseInCubic(chargeT) * 0.68f;
                    float outerR = minDim * 0.34f * ringScale;
                    float innerR = minDim * 0.24f * ringScale;

                    // 外环及 24 道八卦方位刻度
                    Color outerCol = curPrimary;
                    outerCol.a = 0.62f * chargeAlpha;
                    StrokeCircle(p2d, cx, cy, outerR, 2.2f, outerCol);

                    float rotOuter = p * 2.4f;
                    p2d.strokeColor = outerCol;
                    for (int i = 0; i < 24; i++)
                    {
                        float a = rotOuter + (i / 24f) * Mathf.PI * 2f;
                        bool major = (i % 3) == 0;
                        float r1 = outerR - (major ? 16f : 8f);
                        float r2 = outerR + (major ? 9f : 4f);
                        p2d.lineWidth = major ? 2.6f : 1.2f;
                        p2d.BeginPath();
                        p2d.MoveTo(new Vector2(cx + Mathf.Cos(a) * r1, cy + Mathf.Sin(a) * r1));
                        p2d.LineTo(new Vector2(cx + Mathf.Cos(a) * r2, cy + Mathf.Sin(a) * r2));
                        p2d.Stroke();
                    }

                    // 内环及反向双菱形古铜法阵
                    Color innerCol = goldCol;
                    innerCol.a = 0.66f * chargeAlpha;
                    StrokeCircle(p2d, cx, cy, innerR, 2.0f, innerCol);

                    float rotInner = -p * 3.6f;
                    p2d.strokeColor = innerCol;
                    p2d.lineWidth = 1.8f;
                    for (int k = 0; k < 2; k++)
                    {
                        float baseA = rotInner + k * (Mathf.PI * 0.25f);
                        float s = innerR * 0.96f;
                        p2d.BeginPath();
                        for (int v = 0; v < 4; v++)
                        {
                            float va = baseA + v * (Mathf.PI * 0.5f);
                            var pt = new Vector2(cx + Mathf.Cos(va) * s, cy + Mathf.Sin(va) * s);
                            if (v == 0) p2d.MoveTo(pt);
                            else p2d.LineTo(pt);
                        }
                        p2d.ClosePath();
                        p2d.Stroke();
                    }

                    // 对数螺线向心漩涡粒子拖尾
                    p2d.lineCap = LineCap.Round;
                    for (int i = 0; i < _vortex.Length; i++)
                    {
                        var pt = _vortex[i];
                        float lt = Clamp01(p, pt.Delay, 0.58f);
                        if (lt <= 0f) continue;

                        float ease = EaseInCubic(lt);
                        float prevEase = EaseInCubic(Mathf.Max(0f, lt - 0.06f));
                        float dist = maxDim * 0.54f * pt.RadiusRatio * (1f - ease * 0.95f);
                        float prevDist = maxDim * 0.54f * pt.RadiusRatio * (1f - prevEase * 0.95f);
                        float ang = pt.Angle + pt.AngularSpeed * lt * 1.45f;
                        float prevAng = pt.Angle + pt.AngularSpeed * Mathf.Max(0f, lt - 0.05f) * 1.45f;

                        Color sc = pt.IsGold ? goldCol : curPrimary;
                        sc.a = Mathf.Min(1f, lt * 3f) * (1f - lt * 0.2f) * chargeAlpha * 0.85f;
                        p2d.strokeColor = sc;
                        p2d.lineWidth = pt.Size * (0.55f + lt * 0.6f);
                        p2d.BeginPath();
                        p2d.MoveTo(new Vector2(cx + Mathf.Cos(prevAng) * prevDist, cy + Mathf.Sin(prevAng) * prevDist));
                        p2d.LineTo(new Vector2(cx + Mathf.Cos(ang) * dist, cy + Mathf.Sin(ang) * dist));
                        p2d.Stroke();
                    }

                    // 中心聚能光核
                    float coreR = minDim * (0.045f + Mathf.Sin(p * 32f) * 0.008f + EaseInCubic(chargeT) * 0.14f);
                    Color coreOuter = curSecondary; coreOuter.a = 0.26f * chargeAlpha;
                    Color coreMid = curPrimary; coreMid.a = 0.55f * chargeAlpha;
                    Color coreHot = new Color(1f, 0.99f, 0.94f, 0.92f * chargeAlpha);
                    FillCircle(p2d, cx, cy, coreR * 2.2f, coreOuter);
                    FillCircle(p2d, cx, cy, coreR * 1.3f, coreMid);
                    FillCircle(p2d, cx, cy, coreR * 0.65f, coreHot);
                }

                // 4. 干笔金弧刀光（0.34 ~ 0.68）
                DrawBrushArc(p2d, cx, cy, minDim * 0.23f, -2.4f, -0.3f, 12f, p, 0.34f, 0.22f, curPrimary);
                DrawBrushArc(p2d, cx, cy, minDim * 0.28f, 0.55f, 2.65f, 9f, p, 0.41f, 0.22f, curPrimary);
                DrawBrushArc(p2d, cx, cy, minDim * 0.34f, -0.9f, 1.2f, 6f, p, 0.46f, 0.20f, curPrimary);

                // 5. 紫/红将品阶跃迁冲击环（0.42 ~ 0.60）
                if (_palette.HasUpgradeFlash && p >= 0.42f && p <= 0.6f)
                {
                    float ut = Clamp01(p, 0.42f, 0.6f);
                    float ur = minDim * (0.08f + EaseOutCubic(ut) * 0.72f);
                    Color uc = _palette.Primary;
                    uc.a = (1f - ut) * 0.9f;
                    StrokeCircle(p2d, cx, cy, ur, 9f * (1f - ut) + 1.5f, uc);
                }

                // 6. 阶段三（0.56 ~ 1.0）：破阵全屏爆发
                if (p >= 0.56f)
                {
                    float bt = Clamp01(p, 0.56f, 1f);
                    float burstFade = 1f - EaseInCubic(Clamp01(p, 0.78f, 1f));

                    // 6.1 12~16 道旋转帝王圣光束
                    int rayCount = _quality == RecruitVfxQuality.Red ? 16 : 12;
                    float rayRot = bt * 0.55f;
                    for (int i = 0; i < rayCount; i++)
                    {
                        float a = rayRot + (i / (float)rayCount) * Mathf.PI * 2f;
                        float spread = ((i % 2) == 0 ? 0.082f : 0.042f) * (1f - bt * 0.25f);
                        float rayLen = maxDim * (0.55f + EaseOutCubic(bt) * 0.55f);
                        Color rc = (i % 2) == 0 ? _palette.Primary : _palette.Secondary;
                        rc.a = ((i % 2) == 0 ? 0.24f : 0.15f) * burstFade;
                        p2d.fillColor = rc;
                        p2d.BeginPath();
                        p2d.MoveTo(new Vector2(cx, cy));
                        p2d.LineTo(new Vector2(cx + Mathf.Cos(a - spread) * rayLen, cy + Mathf.Sin(a - spread) * rayLen));
                        p2d.LineTo(new Vector2(cx + Mathf.Cos(a + spread) * rayLen, cy + Mathf.Sin(a + spread) * rayLen));
                        p2d.ClosePath();
                        p2d.Fill();
                    }

                    // 6.2 双层全屏冲击波
                    for (int k = 0; k < 2; k++)
                    {
                        float wt = Clamp01(p, 0.56f + k * 0.045f, 0.85f + k * 0.05f);
                        if (wt <= 0f || wt >= 1f) continue;
                        float wr = maxDim * (0.06f + EaseOutCubic(wt) * 0.75f);
                        Color wc = k == 0 ? new Color(1f, 0.96f, 0.81f, (1f - wt) * 0.92f) : new Color(_palette.Primary.r, _palette.Primary.g, _palette.Primary.b, (1f - wt) * 0.72f);
                        StrokeCircle(p2d, cx, cy, wr, (1f - wt) * (k == 0 ? 12f : 6f) + 1.2f, wc);
                    }

                    // 6.3 扇形十连/单抽流星光柱
                    p2d.lineCap = LineCap.Round;
                    for (int i = 0; i < _meteors.Length; i++)
                    {
                        var m = _meteors[i];
                        float mt = Clamp01(p, 0.57f + m.Delay, 0.92f + m.Delay);
                        if (mt <= 0f || mt >= 1f) continue;

                        float headDist = maxDim * 0.86f * EaseOutCubic(mt) * m.Speed;
                        float tailDist = Mathf.Max(0f, headDist - maxDim * 0.22f * (1f - mt * 0.4f));
                        float hx = cx + Mathf.Cos(m.Angle) * headDist;
                        float hy = cy + Mathf.Sin(m.Angle) * headDist;
                        float tx = cx + Mathf.Cos(m.Angle) * tailDist;
                        float ty = cy + Mathf.Sin(m.Angle) * tailDist;

                        Color mc = _palette.Primary;
                        mc.a = (1f - mt) * 0.92f;
                        p2d.strokeColor = mc;
                        p2d.lineWidth = m.Width * (1f - mt * 0.4f);
                        p2d.BeginPath();
                        p2d.MoveTo(new Vector2(tx, ty));
                        p2d.LineTo(new Vector2(hx, hy));
                        p2d.Stroke();

                        Color tip = new Color(1f, 1f, 1f, (1f - mt) * 0.95f);
                        FillCircle(p2d, hx, hy, m.Width * 0.8f, tip);
                    }

                    // 6.4 200 颗鎏金火星与菱形金箔四散爆发
                    for (int i = 0; i < _burst.Length; i++)
                    {
                        var bp = _burst[i];
                        float dist = maxDim * 0.65f * bp.Speed * EaseOutCubic(bt);
                        float x = cx + Mathf.Cos(bp.Angle) * dist;
                        float y = cy + Mathf.Sin(bp.Angle) * dist + bt * bt * minDim * bp.Gravity;
                        float alpha = (1f - EaseInCubic(bt)) * 0.94f;
                        float size = bp.Size * (1f - bt * 0.45f);
                        Color bc = bp.IsGold ? goldCol : _palette.Primary;
                        bc.a = alpha;
                        p2d.fillColor = bc;

                        float rot = bp.Angle + bt * bp.Spin;
                        float cos = Mathf.Cos(rot);
                        float sin = Mathf.Sin(rot);
                        float rx = bp.IsDiamond ? size * 0.85f : size * 1.55f;
                        float ry = bp.IsDiamond ? size * 1.45f : size * 0.52f;

                        p2d.BeginPath();
                        p2d.MoveTo(new Vector2(x + cos * rx, y + sin * rx));
                        p2d.LineTo(new Vector2(x - sin * ry, y + cos * ry));
                        p2d.LineTo(new Vector2(x - cos * rx, y - sin * rx));
                        p2d.LineTo(new Vector2(x + sin * ry, y - cos * ry));
                        p2d.ClosePath();
                        p2d.Fill();
                    }

                    // 6.5 爆发暖金白光闪屏
                    float flashIn = Clamp01(p, 0.56f, 0.61f);
                    float flashOut = 1f - EaseOutCubic(Clamp01(p, 0.61f, 0.78f));
                    float flashAlpha = Mathf.Min(flashIn, flashOut) * (_quality == RecruitVfxQuality.Red ? 0.68f : 0.46f);
                    if (flashAlpha > 0.01f)
                    {
                        FillRect(p2d, 0f, 0f, w, h, new Color(1f, 0.94f, 0.78f, flashAlpha));
                    }
                }
            }

            private static void DrawBrushArc(Painter2D p2d, float cx, float cy, float r, float startRad, float endRad, float width, float p, float delay, float dur, Color color)
            {
                float st = Clamp01(p, delay, delay + dur);
                float fade = 1f - Clamp01(p, delay + dur * 0.6f, delay + dur + 0.14f);
                if (st <= 0f || fade <= 0f) return;

                float curEnd = startRad + (endRad - startRad) * EaseOutCubic(st);
                float curStart = startRad + (endRad - startRad) * Mathf.Max(0f, EaseOutCubic(st) - 0.55f);

                Color outer = color;
                outer.a = 0.85f * fade;
                p2d.strokeColor = outer;
                p2d.lineWidth = width * (0.6f + 0.4f * fade);
                p2d.lineCap = LineCap.Round;
                p2d.BeginPath();
                p2d.Arc(new Vector2(cx, cy), r, Angle.Radians(curStart), Angle.Radians(curEnd), ArcDirection.Clockwise);
                p2d.Stroke();

                Color inner = new Color(1f, 0.97f, 0.86f, 0.92f * fade);
                p2d.strokeColor = inner;
                p2d.lineWidth = Mathf.Max(1.6f, width * 0.28f);
                p2d.BeginPath();
                p2d.Arc(new Vector2(cx, cy), r, Angle.Radians(curStart), Angle.Radians(curEnd), ArcDirection.Clockwise);
                p2d.Stroke();
            }

            private static void FillRect(Painter2D p2d, float x, float y, float w, float h, Color c)
            {
                p2d.fillColor = c;
                p2d.BeginPath();
                p2d.MoveTo(new Vector2(x, y));
                p2d.LineTo(new Vector2(x + w, y));
                p2d.LineTo(new Vector2(x + w, y + h));
                p2d.LineTo(new Vector2(x, y + h));
                p2d.ClosePath();
                p2d.Fill();
            }

            private static void FillCircle(Painter2D p2d, float cx, float cy, float r, Color c)
            {
                p2d.fillColor = c;
                p2d.BeginPath();
                p2d.Arc(new Vector2(cx, cy), r, Angle.Degrees(0f), Angle.Degrees(360f), ArcDirection.Clockwise);
                p2d.ClosePath();
                p2d.Fill();
            }

            private static void StrokeCircle(Painter2D p2d, float cx, float cy, float r, float lineWidth, Color c)
            {
                p2d.strokeColor = c;
                p2d.lineWidth = lineWidth;
                p2d.BeginPath();
                p2d.Arc(new Vector2(cx, cy), r, Angle.Degrees(0f), Angle.Degrees(360f), ArcDirection.Clockwise);
                p2d.ClosePath();
                p2d.Stroke();
            }
        }

        private readonly SummonCanvas _canvas;
        private readonly VisualElement _banner;
        private readonly Label _calligraphyLabel;
        private readonly VisualElement _sealBox;
        private readonly Label _sealTopLabel;
        private readonly Label _sealBottomLabel;
        private readonly Label _tipLabel;
        private readonly Button _skipButton;

        private IVisualElementScheduledItem _tickItem;
        private double _startTime;
        private bool _playing;
        private bool _disposed;
        private int _seed = 20261204;

        public bool IsPlaying => _playing;
        public event Action Completed;

        public RecruitSummonVfxOverlay()
        {
            name = "recruitSummonVfxOverlay";
            pickingMode = PickingMode.Position;
            AddToClassList("recruit-vfx-overlay");
            AddToClassList("player-hub-hidden");

            _canvas = new SummonCanvas();
            Add(_canvas);

            // 居中行楷墨韵横幅与朱红印章
            _banner = new VisualElement { name = "recruitVfxBanner", pickingMode = PickingMode.Ignore };
            _banner.AddToClassList("recruit-vfx-banner");
            _banner.AddToClassList("player-hub-hidden");

            _calligraphyLabel = new Label("紫气东来") { pickingMode = PickingMode.Ignore };
            _calligraphyLabel.AddToClassList("recruit-vfx-calligraphy");
            _banner.Add(_calligraphyLabel);

            _sealBox = new VisualElement { pickingMode = PickingMode.Ignore };
            _sealBox.AddToClassList("recruit-vfx-seal");
            _sealTopLabel = new Label("名") { pickingMode = PickingMode.Ignore };
            _sealTopLabel.AddToClassList("recruit-vfx-seal-char");
            _sealBottomLabel = new Label("将") { pickingMode = PickingMode.Ignore };
            _sealBottomLabel.AddToClassList("recruit-vfx-seal-char");
            _sealBox.Add(_sealTopLabel);
            _sealBox.Add(_sealBottomLabel);
            _banner.Add(_sealBox);
            Add(_banner);

            // 右下角跳过控制条
            var hud = new VisualElement { pickingMode = PickingMode.Ignore };
            hud.AddToClassList("recruit-vfx-hud");
            _tipLabel = new Label("点将启卷（点击画面跳过）") { pickingMode = PickingMode.Ignore };
            _tipLabel.AddToClassList("recruit-vfx-tip");
            _skipButton = new Button(Skip) { name = "btnSkipSummonVfx", text = "跳过动效" };
            _skipButton.AddToClassList("recruit-vfx-skip-btn");
            hud.Add(_tipLabel);
            hud.Add(_skipButton);
            Add(hud);

            RegisterCallback<ClickEvent>(OnOverlayClicked);
        }

        public void Play(RecruitVfxQuality quality, int drawCount, string poolTitle)
        {
            if (_disposed) return;

            StopInternal(invokeCompleted: false);

            var palette = ResolvePalette(quality);
            _seed = unchecked(_seed * 1664525 + 1013904223);
            _canvas.Prepare(quality, palette, drawCount, _seed);

            _calligraphyLabel.text = palette.Calligraphy;
            _calligraphyLabel.style.color = palette.Primary;
            _sealTopLabel.text = palette.Seal.Length > 0 ? palette.Seal.Substring(0, 1) : string.Empty;
            _sealBottomLabel.text = palette.Seal.Length > 1 ? palette.Seal.Substring(1, 1) : string.Empty;
            _tipLabel.text = (string.IsNullOrEmpty(poolTitle) ? "邀贤点将" : poolTitle)
                + " · " + (drawCount >= 10 ? "十连点将" : "单抽点将") + "（点击画面跳过）";

            _banner.AddToClassList("player-hub-hidden");
            _sealBox.AddToClassList("player-hub-hidden");

            RemoveFromClassList("player-hub-hidden");
            _playing = true;
            _startTime = Time.realtimeSinceStartupAsDouble;

            _tickItem = schedule.Execute(OnTick).Every(16);
        }

        public void Skip()
        {
            if (_disposed || !_playing) return;
            StopInternal(invokeCompleted: true);
        }

        public void Cancel()
        {
            if (_disposed) return;
            StopInternal(invokeCompleted: false);
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;
            StopInternal(invokeCompleted: false);
            UnregisterCallback<ClickEvent>(OnOverlayClicked);
            _skipButton.clicked -= Skip;
            Completed = null;
        }

        private void OnOverlayClicked(ClickEvent evt)
        {
            if (evt.target == _skipButton) return;
            Skip();
        }

        private void OnTick()
        {
            if (_disposed || !_playing) return;

            float elapsed = (float)(Time.realtimeSinceStartupAsDouble - _startTime);
            float p = Mathf.Clamp01(elapsed / DurationSeconds);
            _canvas.SetProgress(p);

            // 居中行楷横幅与朱红印章时间轴
            bool showBanner = p >= 0.42f && p <= 0.92f;
            if (showBanner)
            {
                _banner.RemoveFromClassList("player-hub-hidden");
                float textIn = EaseOutCubic(Clamp01(p, 0.42f, 0.54f));
                float textOut = 1f - EaseInCubic(Clamp01(p, 0.80f, 0.92f));
                float scale = 1.32f - textIn * 0.32f;
                _banner.style.opacity = textIn * textOut;
                _banner.style.scale = new Scale(new Vector3(scale, scale, 1f));

                if (p >= 0.52f)
                {
                    _sealBox.RemoveFromClassList("player-hub-hidden");
                    float sealIn = EaseOutCubic(Clamp01(p, 0.52f, 0.60f));
                    float sealScale = 1.65f - sealIn * 0.65f;
                    _sealBox.style.scale = new Scale(new Vector3(sealScale, sealScale, 1f));
                }
            }
            else
            {
                _banner.AddToClassList("player-hub-hidden");
            }

            if (p >= 1f)
            {
                StopInternal(invokeCompleted: true);
            }
        }

        private void StopInternal(bool invokeCompleted)
        {
            _playing = false;
            _tickItem?.Pause();
            _tickItem = null;
            _banner.AddToClassList("player-hub-hidden");
            AddToClassList("player-hub-hidden");

            if (invokeCompleted)
            {
                Completed?.Invoke();
            }
        }

        private static QualityPalette ResolvePalette(RecruitVfxQuality quality)
        {
            switch (quality)
            {
                case RecruitVfxQuality.Red:
                    return new QualityPalette(
                        new Color(1f, 0.85f, 0.42f, 1f),
                        new Color(1f, 0.33f, 0.17f, 1f),
                        new Color(0.27f, 0.06f, 0.04f, 0.66f),
                        "无双降临", "神将", 16f, true);
                case RecruitVfxQuality.Purple:
                    return new QualityPalette(
                        new Color(0.87f, 0.61f, 1f, 1f),
                        new Color(0.61f, 0.30f, 1f, 1f),
                        new Color(0.17f, 0.06f, 0.26f, 0.62f),
                        "紫气东来", "名将", 11f, true);
                case RecruitVfxQuality.Blue:
                    return new QualityPalette(
                        new Color(0.47f, 0.82f, 1f, 1f),
                        new Color(0.18f, 0.58f, 0.94f, 1f),
                        new Color(0.05f, 0.13f, 0.23f, 0.58f),
                        "三星名将", "点将", 7f, false);
                case RecruitVfxQuality.Green:
                    return new QualityPalette(
                        new Color(0.54f, 0.94f, 0.56f, 1f),
                        new Color(0.24f, 0.79f, 0.42f, 1f),
                        new Color(0.07f, 0.19f, 0.11f, 0.55f),
                        "良才应召", "招贤", 5f, false);
                default:
                    return new QualityPalette(
                        new Color(0.90f, 0.93f, 0.95f, 1f),
                        new Color(0.72f, 0.78f, 0.83f, 1f),
                        new Color(0.16f, 0.18f, 0.20f, 0.55f),
                        "点将启卷", "招贤", 3f, false);
            }
        }

        private static float Clamp01(float x, float a, float b) => Mathf.Clamp01((x - a) / (b - a));
        private static float EaseOutCubic(float t) { float u = 1f - t; return 1f - u * u * u; }
        private static float EaseInCubic(float t) => t * t * t;
    }
}
