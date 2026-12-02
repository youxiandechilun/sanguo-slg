Shader "Sanguo/WorldMap/WispyFog"
{
    Properties
    {
        _NoiseTex ("Wispy Fog Noise (R:Main G:Wisp B:Veil)", 2D) = "white" {}
        _FogMaskTex ("Chapter Unlock Mask (R:1=Fog 0=Clear)", 2D) = "white" {}
        _ShadowColor ("Mist Base Color", Color) = (0.74, 0.79, 0.81, 1.0)
        _CrestColor ("Cloud Crest Color", Color) = (0.95, 0.96, 0.97, 1.0)
        _MainTiling ("Cloud Bank Tiling (X,Y) & Drift (Z,W)", Vector) = (4.6, 2.3, 0.009, 0.003)
        _WispTiling ("Wisp Tiling (X,Y) & Drift (Z,W)", Vector) = (7.1, 3.8, 0.014, -0.004)
        _VeilTiling ("Regional Coverage Scale (X,Y) & Drift (Z,W)", Vector) = (1.42, 1.08, 0.0006, 0.0003)
        _BaseVeilAlpha ("Translucent Base Veil Alpha", Range(0.0, 0.6)) = 0.22
        _CloudOpacity ("Cloud Ribbon Opacity", Range(0.0, 1.0)) = 0.62
        _MaxOpacity ("Max Fog Opacity (Keep Terrain Faintly Visible)", Range(0.2, 0.98)) = 0.84
        _EdgeErosion ("Unlock Border Cloud Erosion", Range(0.0, 0.7)) = 0.38
    }

    SubShader
    {
        Tags
        {
            "Queue" = "Transparent+50"
            "RenderType" = "Transparent"
            "IgnoreProjector" = "True"
            "PreviewType" = "Plane"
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
            #pragma target 2.0
            #include "UnityCG.cginc"

            sampler2D _NoiseTex;
            sampler2D _FogMaskTex;

            fixed4 _ShadowColor;
            fixed4 _CrestColor;
            float4 _MainTiling;
            float4 _WispTiling;
            float4 _VeilTiling;
            half _BaseVeilAlpha;
            half _CloudOpacity;
            half _MaxOpacity;
            half _EdgeErosion;

            struct appdata
            {
                float4 vertex : POSITION;
                float2 uv : TEXCOORD0;
            };

            struct v2f
            {
                float4 vertex : SV_POSITION;
                float2 maskUv : TEXCOORD0;
                float2 mainUv : TEXCOORD1;
                float2 wispUv : TEXCOORD2;
                float2 veilUv : TEXCOORD3;
            };

            v2f vert(appdata v)
            {
                v2f o;
                o.vertex = UnityObjectToClipPos(v.vertex);
                o.maskUv = v.uv;

                float t = _Time.y;
                // 三层以地图坐标为基准，拖动与缩放镜头时雾团仍留在原来的山河上。
                o.mainUv = mul(float2x2(0.94, 0.34, -0.34, 0.94), v.uv * _MainTiling.xy) + _MainTiling.zw * t;
                o.wispUv = mul(float2x2(0.78, -0.63, 0.63, 0.78), v.uv * _WispTiling.xy) + _WispTiling.zw * t + float2(0.31, 0.72);
                o.veilUv = mul(float2x2(0.86, 0.51, -0.51, 0.86), v.uv * _VeilTiling.xy) + _VeilTiling.zw * t + float2(0.19, 0.47);
                return o;
            }

            fixed4 frag(v2f i) : SV_Target
            {
                // Single-channel chapter mask (1 = shrouded, 0 = cleared)
                half mask = tex2D(_FogMaskTex, i.maskUv).r;
                if (mask <= 0.004h)
                {
                    discard;
                }

                // 风向跨越整片地形平滑转弯。将坐标偏移与压缩纹理解耦，近看不会放大压缩块的棱角。
                float2 wind = float2(dot(i.maskUv, float2(1.37, -0.76)), dot(i.maskUv, float2(0.84, 1.62)));
                half2 arc = abs(frac(wind + float2(0.19, 0.43)) * 2.0 - 1.0);
                arc = arc * arc * (3.0h - 2.0h * arc) - 0.5h;
                half2 bend = half2(dot(arc, half2(0.30h, 0.12h)), dot(arc, half2(-0.11h, 0.23h)));
                half4 region = tex2Dbias(_NoiseTex, float4(i.veilUv, 0.0, 1.5));
                half coverage = smoothstep(0.18h, 0.64h, region.b * 0.32h + region.a * 0.68h);
                half mainBand = tex2D(_NoiseTex, i.mainUv + bend).r;
                half fineWisp = tex2D(_NoiseTex, i.wispUv + half2(-bend.y, bend.x) * 0.75h).g;
                half body = smoothstep(0.12h, 0.77h, mainBand * 0.73h + fineWisp * 0.36h + region.a * 0.11h);
                half cloudDensity = body * lerp(0.30h, 1.22h, coverage);

                // Organic wispy dissolution along chapter unlock boundary
                half erodedMask = smoothstep(0.08h, 0.92h, mask + (cloudDensity - 0.45h) * _EdgeErosion);

                // Keep fog translucent enough to faintly reveal mountains, roads, and castles underneath
                half baseVeil = _BaseVeilAlpha * lerp(0.29h, 1.24h, coverage);
                half alpha = min(_MaxOpacity, baseVeil + cloudDensity * _CloudOpacity) * erodedMask;

                half crestFactor = smoothstep(0.28h, 0.82h, mainBand * 0.75h + fineWisp * 0.25h);
                fixed3 rgb = lerp(_ShadowColor.rgb, _CrestColor.rgb, crestFactor);
                return fixed4(rgb, alpha);
            }
            ENDCG
        }
    }
}
