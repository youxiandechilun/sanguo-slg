Shader "Sanguo/WorldMap/Route"
{
    SubShader
    {
        Tags { "Queue" = "Transparent+10" "RenderType" = "Transparent" }
        Cull Off
        ZWrite Off
        Blend SrcAlpha OneMinusSrcAlpha

        Pass
        {
            CGPROGRAM
            #pragma vertex vert
            #pragma fragment frag
            #pragma target 2.0
            #include "UnityCG.cginc"

            struct appdata
            {
                float4 position : POSITION;
                float3 route : TEXCOORD0;
                fixed4 color : COLOR;
            };

            struct v2f
            {
                float4 position : SV_POSITION;
                float3 route : TEXCOORD0;
                fixed4 color : COLOR;
            };

            v2f vert(appdata input)
            {
                v2f output;
                output.position = UnityObjectToClipPos(input.position);
                output.route = input.route;
                output.color = input.color;
                return output;
            }

            fixed4 frag(v2f input) : SV_Target
            {
                float side = abs(input.route.y);
                float edge = 1.0 - smoothstep(0.79, 1.0, side);
                float stroke = 1.0 - smoothstep(0.45, 0.62, side);
                float phase = abs(frac(input.route.x + 0.5) - 0.5);
                float dash = 1.0 - smoothstep(0.27, 0.34, phase);
                fixed3 outline = fixed3(0.14, 0.095, 0.06);
                fixed3 rgb = lerp(outline, input.color.rgb, stroke);
                return fixed4(rgb, input.color.a * edge * lerp(1.0, dash, input.route.z));
            }
            ENDCG
        }
    }
}
