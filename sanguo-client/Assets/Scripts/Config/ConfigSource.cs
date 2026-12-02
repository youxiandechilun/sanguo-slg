using System;
using System.IO;
using System.Threading;
using System.Threading.Tasks;
using UnityEngine;
using UnityEngine.Networking;

namespace Sanguo.Config
{
    public interface IConfigSource
    {
        Task<byte[]> ReadAsync(string fileName, CancellationToken cancellationToken);
    }

    public sealed class DirectoryConfigSource : IConfigSource
    {
        private readonly string _directory;

        public DirectoryConfigSource(string directory)
        {
            _directory = Path.GetFullPath(directory);
        }

        public Task<byte[]> ReadAsync(string fileName, CancellationToken cancellationToken) =>
            File.ReadAllBytesAsync(Path.Combine(_directory, fileName), cancellationToken);
    }

    public sealed class StreamingConfigSource : IConfigSource
    {
        public const string BundleDirectory = "SanguoConfigs";
        private readonly string _directory;

        public StreamingConfigSource(string streamingAssetsPath)
        {
            _directory = streamingAssetsPath.TrimEnd('/', '\\') + "/" + BundleDirectory;
        }

        public async Task<byte[]> ReadAsync(string fileName, CancellationToken cancellationToken)
        {
            cancellationToken.ThrowIfCancellationRequested();
            string path = _directory + "/" + fileName;
            if (!path.Contains("://"))
                return await File.ReadAllBytesAsync(path, cancellationToken);

            using var request = UnityWebRequest.Get(path);
            using var registration = cancellationToken.Register(request.Abort);
            var completion = new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
            var operation = request.SendWebRequest();
            operation.completed += _ => completion.TrySetResult(true);
            if (operation.isDone) completion.TrySetResult(true);
            await completion.Task;
            cancellationToken.ThrowIfCancellationRequested();
            if (request.result != UnityWebRequest.Result.Success)
                throw new IOException("无法读取包内配置 " + fileName + "。");
            return request.downloadHandler.data;
        }

        public static IConfigSource CreateForCurrentPlayer() => Application.isEditor
            ? (IConfigSource)new DirectoryConfigSource(Path.Combine(Application.dataPath, "Configs"))
            : new StreamingConfigSource(Application.streamingAssetsPath);
    }
}
