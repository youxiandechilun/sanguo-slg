Shader "Sanguo/MainCity/PlaqueText"
{
    Properties
    {
        _MainTex ("Font Atlas", 2D) = "white" {}
        _OutlineColor ("Outline Color", Color) = (0.09, 0.045, 0.015, 0.98)
        _ShadowColor ("Shadow Color", Color) = (0.03, 0.015, 0.005, 0.88)
        _OutlineSpread ("Outline Spread (UV)", Range(0.0, 0.006)) = 0.0018
        _ShadowOffset ("Shadow Offset (UV)", Vector) = (0.0012, -0.0018, 0, 0)
    }

    SubShader
    {
        Tags { "Queue"="Transparent+60" "RenderType"="Transparent" }
        Cull Off
        ZWrite Off
        ZTest LEqual
        Blend SrcAlpha OneMinusSrcAlpha

        Pass
        {
            CGPROGRAM
            #pragma vertex vert
            #pragma fragment frag
            #include "UnityCG.cginc"

            sampler2D _MainTex;
            fixed4 _OutlineColor;
            fixed4 _ShadowColor;
            float _OutlineSpread;
            float4 _ShadowOffset;

            struct Vertex
            {
                float4 position : POSITION;
                float2 uv : TEXCOORD0;
                fixed4 color : COLOR;
            };

            struct Fragment
            {
                float4 position : SV_POSITION;
                float2 uv : TEXCOORD0;
                fixed4 color : COLOR;
            };

            Fragment vert(Vertex input)
            {
                Fragment output;
                output.position = UnityObjectToClipPos(input.position);
                output.uv = input.uv;
                output.color = input.color;
                return output;
            }

            fixed4 frag(Fragment input) : SV_Target
            {
                float2 uv = input.uv;
                fixed core = tex2D(_MainTex, uv).a;

                // 轻度内加粗使笔画更厚重扎实，同时 8 方向采样生成深棕立体外描边
                float d = _OutlineSpread;
                float dDiag = d * 0.7071;
                fixed n1 = tex2D(_MainTex, uv + float2( d,  0)).a;
                fixed n2 = tex2D(_MainTex, uv + float2(-d,  0)).a;
                fixed n3 = tex2D(_MainTex, uv + float2( 0,  d)).a;
                fixed n4 = tex2D(_MainTex, uv + float2( 0, -d)).a;
                fixed n5 = tex2D(_MainTex, uv + float2( dDiag,  dDiag)).a;
                fixed n6 = tex2D(_MainTex, uv + float2(-dDiag,  dDiag)).a;
                fixed n7 = tex2D(_MainTex, uv + float2( dDiag, -dDiag)).a;
                fixed n8 = tex2D(_MainTex, uv + float2(-dDiag, -dDiag)).a;

                fixed outline = max(max(max(n1, n2), max(n3, n4)), max(max(n5, n6), max(n7, n8)));
                fixed shadow = tex2D(_MainTex, uv - _ShadowOffset.xy).a;

                // 自底向上合成：阴影 -> 厚重深棕描边 -> 鎏金渐变主体（主体微增强饱和度与实体感）
                fixed heavyCore = saturate(core * 1.18);
                fixed4 col = fixed4(_ShadowColor.rgb, _ShadowColor.a * shadow);

                fixed outA = _OutlineColor.a * outline;
                col.rgb = lerp(col.rgb, _OutlineColor.rgb, outA);
                col.a = max(col.a, outA);

                fixed coreA = input.color.a * heavyCore;
                col.rgb = lerp(col.rgb, input.color.rgb, coreA);
                col.a = max(col.a, coreA);
                return col;
            }
            ENDCG
        }
    }
}
