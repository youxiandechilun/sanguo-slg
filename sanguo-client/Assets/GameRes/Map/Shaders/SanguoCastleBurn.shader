Shader "Sanguo/WorldMap/CastleBurn"
{
    Properties
    {
        [PerRendererData] _MainTex ("Flame Sprite", 2D) = "white" {}
        _Color ("Tint", Color) = (1, 1, 1, 0.92)
        _SwaySpeed ("Flame Sway Speed", Range(0.5, 10.0)) = 4.2
        _SwayAmount ("Flame Sway Amplitude", Range(0.0, 0.08)) = 0.025
        _PulseSpeed ("Flicker Speed", Range(0.5, 12.0)) = 6.0
        _PulseDepth ("Flicker Depth", Range(0.0, 0.35)) = 0.14
    }

    SubShader
    {
        Tags
        {
            "Queue" = "Transparent+20"
            "RenderType" = "Transparent"
            "IgnoreProjector" = "True"
            "CanUseSpriteAtlas" = "True"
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
            #pragma multi_compile_instancing
            #pragma target 2.0
            #include "UnityCG.cginc"

            sampler2D _MainTex;
            fixed4 _Color;
            half _SwaySpeed;
            half _SwayAmount;
            half _PulseSpeed;
            half _PulseDepth;

            struct appdata
            {
                float4 vertex : POSITION;
                float2 uv : TEXCOORD0;
                fixed4 color : COLOR;
                UNITY_VERTEX_INPUT_INSTANCE_ID
            };

            struct v2f
            {
                float4 vertex : SV_POSITION;
                float2 uv : TEXCOORD0;
                fixed4 color : COLOR;
                half flicker : TEXCOORD1;
                UNITY_VERTEX_INPUT_INSTANCE_ID
            };

            v2f vert(appdata v)
            {
                v2f o;
                UNITY_SETUP_INSTANCE_ID(v);
                UNITY_TRANSFER_INSTANCE_ID(v, o);

                // Phase offset by world position so nearby burning castles don't flicker identically
                float3 worldPos = mul(unity_ObjectToWorld, float4(0, 0, 0, 1)).xyz;
                float phase = (worldPos.x + worldPos.y) * 0.37;
                float t = _Time.y;

                // Sway upper tip of flame while anchoring base
                float sway = sin(t * _SwaySpeed + phase + v.uv.y * 4.5) * _SwayAmount * v.uv.y;
                float4 pos = v.vertex;
                pos.x += sway;

                o.vertex = UnityObjectToClipPos(pos);
                o.uv = v.uv;
                o.color = v.color * _Color;
                o.flicker = (half)(1.0 - _PulseDepth * 0.5 + sin(t * _PulseSpeed + phase * 1.7) * (_PulseDepth * 0.5));
                return o;
            }

            fixed4 frag(v2f i) : SV_Target
            {
                UNITY_SETUP_INSTANCE_ID(i);
                fixed4 c = tex2D(_MainTex, i.uv) * i.color;
                c.rgb *= i.flicker;
                return c;
            }
            ENDCG
        }
    }
}
