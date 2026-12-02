using System.Collections.Generic;
using System.IO;
using Sanguo.MainCity;
using UnityEditor;
using UnityEditor.SceneManagement;
using UnityEngine;
using UnityEngine.SceneManagement;

namespace Sanguo.Editor.MainCity
{
    /// <summary>一键构建并保存主城场景 Assets/Scenes/MainCity.unity，同时执行贴图压缩、图集合批与 BuildSettings 注册。</summary>
    public static class MainCitySceneBuilder
    {
        public const string ScenePath = "Assets/Scenes/MainCity.unity";
        public const string MapConfigPath = "Assets/GameRes/MainCity/main_city_map.json";

        [MenuItem("Sanguo/主城优化/2. 一键重建主城场景 (MainCity.unity)")]
        public static void BuildMainCitySceneAndOptimize()
        {
            MainCityAssetImportOptimizer.OptimizeAllMainCityTexturesAndAtlas();

            string scenesDir = Path.GetDirectoryName(ScenePath);
            if (!string.IsNullOrEmpty(scenesDir) && !Directory.Exists(scenesDir))
            {
                Directory.CreateDirectory(scenesDir);
            }

            Scene scene = EditorSceneManager.NewScene(NewSceneSetup.EmptyScene, NewSceneMode.Single);

            // 1. 正交主城摄像机（纯 2.5D 俯视渲染，关闭多余 3D 后效与光照开销）
            var camGo = new GameObject("Main Camera");
            camGo.tag = "MainCamera";
            camGo.transform.position = new Vector3(10.24f, 5.76f, -10f);
            var cam = camGo.AddComponent<Camera>();
            cam.orthographic = true;
            cam.orthographicSize = 4.7f;
            cam.clearFlags = CameraClearFlags.SolidColor;
            cam.backgroundColor = new Color(0.08f, 0.09f, 0.08f, 1f);
            cam.nearClipPlane = 0.1f;
            cam.farClipPlane = 50f;
            cam.useOcclusionCulling = false;
            cam.allowHDR = false;
            cam.allowMSAA = false;
            camGo.AddComponent<AudioListener>();

            // 2. 主城场景根节点与渲染组件
            var rootGo = new GameObject("MainCityRoot");
            var renderer = rootGo.AddComponent<MainCitySceneRenderer>();
            var sceneEntry = rootGo.AddComponent<MainCityScene>();

            var mapConfigAsset = AssetDatabase.LoadAssetAtPath<TextAsset>(MapConfigPath);
            var serialized = new SerializedObject(sceneEntry);
            serialized.FindProperty("mapDefinition").objectReferenceValue = mapConfigAsset;
            serialized.FindProperty("mapCamera").objectReferenceValue = cam;
            serialized.ApplyModifiedPropertiesWithoutUndo();

            var rendererSerialized = new SerializedObject(renderer);
            rendererSerialized.FindProperty("mapCamera").objectReferenceValue = cam;
            rendererSerialized.ApplyModifiedPropertiesWithoutUndo();

            EditorSceneManager.SaveScene(scene, ScenePath);
            EnsureSceneInBuildSettings(ScenePath);
            AssetDatabase.SaveAssets();
            AssetDatabase.Refresh();
            Debug.Log($"[MainCitySceneBuilder] 主城场景已生成并优化完成：{ScenePath}");
        }

        private static void EnsureSceneInBuildSettings(string scenePath)
        {
            var scenes = new List<EditorBuildSettingsScene>(EditorBuildSettings.scenes);
            bool found = false;
            for (int i = 0; i < scenes.Count; i++)
            {
                if (scenes[i].path == scenePath)
                {
                    scenes[i].enabled = true;
                    found = true;
                    break;
                }
            }
            if (!found)
            {
                scenes.Add(new EditorBuildSettingsScene(scenePath, true));
            }
            EditorBuildSettings.scenes = scenes.ToArray();
        }
    }
}
