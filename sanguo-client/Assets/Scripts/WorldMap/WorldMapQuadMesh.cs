using UnityEngine;

namespace Sanguo.WorldMap
{
    /// <summary>
    /// Shared lightweight unit quad mesh (4 verts, 2 tris, no Physics/Collider dependency).
    /// Reused across the overview LOD, all streamed terrain chunks, and the single-pass wispy fog layer.
    /// </summary>
    internal static class WorldMapQuadMesh
    {
        private static Mesh _sharedQuad;

        public static Mesh Shared
        {
            get
            {
                if (_sharedQuad == null)
                {
                    _sharedQuad = new Mesh
                    {
                        name = "WorldMap_SharedUnitQuad",
                        vertices = new[]
                        {
                            new Vector3(-0.5f, -0.5f, 0f),
                            new Vector3(0.5f, -0.5f, 0f),
                            new Vector3(-0.5f, 0.5f, 0f),
                            new Vector3(0.5f, 0.5f, 0f)
                        },
                        uv = new[]
                        {
                            new Vector2(0f, 0f),
                            new Vector2(1f, 0f),
                            new Vector2(0f, 1f),
                            new Vector2(1f, 1f)
                        },
                        triangles = new[] { 0, 2, 1, 2, 3, 1 }
                    };
                    _sharedQuad.RecalculateBounds();
                }

                return _sharedQuad;
            }
        }

        public static MeshRenderer CreateQuadObject(string name, Transform parent)
        {
            var go = new GameObject(name);
            go.transform.SetParent(parent, false);
            var mf = go.AddComponent<MeshFilter>();
            mf.sharedMesh = Shared;
            var mr = go.AddComponent<MeshRenderer>();
            mr.shadowCastingMode = UnityEngine.Rendering.ShadowCastingMode.Off;
            mr.receiveShadows = false;
            return mr;
        }
    }
}
