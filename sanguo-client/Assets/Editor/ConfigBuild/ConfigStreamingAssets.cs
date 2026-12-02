using System.IO;
using Sanguo.Config;
using UnityEditor.Build;
using UnityEngine;

namespace Sanguo.Editor
{
    internal sealed class ConfigStreamingAssets : BuildPlayerProcessor
    {
        public override int callbackOrder => 0;

        public override void PrepareForBuild(BuildPlayerContext context)
        {
            foreach (string file in ConfigRepository.FileNames)
                context.AddAdditionalPathToStreamingAssets(
                    Path.Combine(Application.dataPath, "Configs", file),
                    StreamingConfigSource.BundleDirectory + "/" + file);
        }
    }
}
