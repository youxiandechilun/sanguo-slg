Shader "Sanguo/MainCity/BuildingHighlight"
{
    Properties
    {
        [PerRendererData] _MainTex ("Sprite Texture", 2D) = "white" {}
        _Color ("Tint", Color) = (1,1,1,1)
        _RimColor ("Inner Golden Rim", Color) = (1.0, 0.96, 0.72, 1.0)
        _BodyLiftColor ("Warm Sunlight Lift", Color) = (1.0, 0.94, 0.74, 1.0)
        _RimWidthPx ("Inner Rim Width (Texels)", Range(1.0, 5.0)) = 2.6
        _SpotlightStrength ("Spotlight Lift Strength", Range(0.0, 0.6)) = 0.25
        _FloatShadowOffset ("Float Shadow Offset (Texels)", Range(2.0, 18.0)) = 10.5
    }

    SubShader
    {
        Tags
        {
            "Queue"="Transparent"
            "IgnoreProjector"="True"
            "RenderType"="Transparent"
            "PreviewType"="Plane"
            "CanUseSpriteAtlas"="True"
        }

        Cull Off
        Lighting Off
        ZWrite Off
        Blend SrcAlpha OneMinusSrcAlpha

        Pass
        {
            CGPROGRAM
            #pragma vertex vert
            #pragma fragment frag
            #include "UnityCG.cginc"

            sampler2D _MainTex;
            float4 _MainTex_TexelSize;
            fixed4 _Color;
            fixed4 _RimColor;
            fixed4 _BodyLiftColor;
            float _RimWidthPx;
            float _SpotlightStrength;
            float _FloatShadowOffset;

            // 通过 MaterialPropertyBlock 按单栋建筑写入（共享材质，零实例化，零 GC）
            float _Highlight;
            float4 _SpriteUvRect; // (minU, minV, maxU, maxV) 防图集相邻精灵串边

            struct appdata
            {
                float4 vertex : POSITION;
                float4 color : COLOR;
                float2 texcoord : TEXCOORD0;
            };

            struct v2f
            {
                float4 vertex : SV_POSITION;
                fixed4 color : COLOR;
                float2 uv : TEXCOORD0;
            };

            v2f vert(appdata IN)
            {
                v2f OUT;
                OUT.vertex = UnityObjectToClipPos(IN.vertex);
                OUT.uv = IN.texcoord;
                OUT.color = IN.color * _Color;
                return OUT;
            }

            fixed SampleSafeAlpha(float2 uv)
            {
                fixed inside = step(_SpriteUvRect.x, uv.x) * step(uv.x, _SpriteUvRect.z)
                             * step(_SpriteUvRect.y, uv.y) * step(uv.y, _SpriteUvRect.w);
                return tex2D(_MainTex, uv).a * inside;
            }

            fixed4 frag(v2f IN) : SV_Target
            {
                fixed4 baseCol = tex2D(_MainTex, IN.uv) * IN.color;

                // 未高亮的建筑直接走单次采样快速路径，零额外 GPU 开销
                if (_Highlight <= 0.001)
                {
                    return baseCol;
                }

                float h = saturate(_Highlight);
                float2 texel = _MainTex_TexelSize.xy;
                float2 span = max(_SpriteUvRect.zw - _SpriteUvRect.xy, float2(0.0001, 0.0001));
                float localY = saturate((IN.uv.y - _SpriteUvRect.y) / span.y);

                // 1. 精致 2.6px 亮金内轮廓高光（无外圈，贴合屋檐与院墙内沿）
                float rw = _RimWidthPx;
                fixed nMin = min(
                    min(SampleSafeAlpha(IN.uv + float2( rw,  0.0) * texel), SampleSafeAlpha(IN.uv + float2(-rw,  0.0) * texel)),
                    min(SampleSafeAlpha(IN.uv + float2( 0.0,  rw) * texel), SampleSafeAlpha(IN.uv + float2( 0.0, -rw) * texel)));
                fixed innerRim = saturate((baseCol.a - nMin) * 1.45) * baseCol.a;

                // 2. 写实暖阳聚光提亮（屋顶偏暖亮，底部沉稳接地）
                fixed topGrad = lerp(0.68, 1.22, localY);
                fixed3 litBodyRgb = baseCol.rgb * (1.0 + _SpotlightStrength * h * topGrad)
                                  + _BodyLiftColor.rgb * (0.14 * h * topGrad)
                                  + _RimColor.rgb * (innerRim * 0.68 * h);

                // 3. 随弹出上浮高度联动的底部悬空软阴影，强化立体弹起感
                float2 shUv = IN.uv + float2(-2.0, _FloatShadowOffset) * texel * h;
                fixed s0 = SampleSafeAlpha(shUv);
                fixed s1 = SampleSafeAlpha(shUv + float2( 3.0,  0.0) * texel);
                fixed s2 = SampleSafeAlpha(shUv + float2(-3.0,  0.0) * texel);
                fixed s3 = SampleSafeAlpha(shUv + float2( 0.0,  3.0) * texel);
                fixed s4 = SampleSafeAlpha(shUv + float2( 0.0, -3.0) * texel);
                fixed shAlpha = saturate((s0 * 0.4 + (s1 + s2 + s3 + s4) * 0.15) * (1.0 - baseCol.a)) * 0.50 * h;
                fixed3 shRgb = fixed3(0.05, 0.03, 0.01);

                fixed outAlpha = saturate(baseCol.a + shAlpha * (1.0 - baseCol.a));
                fixed3 outRgb = outAlpha > 0.0001
                    ? (litBodyRgb * baseCol.a + shRgb * shAlpha * (1.0 - baseCol.a)) / outAlpha
                    : fixed3(0, 0, 0);

                return fixed4(outRgb, outAlpha);
            }
            ENDCG
        }
    }
}
