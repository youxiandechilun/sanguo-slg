using System;

namespace Sanguo.Core
{
    public sealed class GameEnvironment
    {
        public const string BuildEndpointResource = "SanguoBuildEndpoint";
        public static GameEnvironment Dev { get; } = Development("http://127.0.0.1:8080");

        public string Name { get; }
        public Uri HttpBase { get; }
        public Uri WebSocketBase { get; }

        private GameEnvironment(string name, string address, bool requireTls)
        {
            if (!Uri.TryCreate(address, UriKind.Absolute, out var uri) ||
                (uri.Scheme != "https" && (requireTls || uri.Scheme != "http")) ||
                uri.AbsolutePath != "/" || uri.Query.Length > 0 || uri.Fragment.Length > 0 ||
                uri.UserInfo.Length > 0)
            {
                throw new ArgumentException("游戏入口必须为绝对 HTTP(S) 地址，生产环境要求 HTTPS。", nameof(address));
            }

            Name = name;
            HttpBase = uri;
            WebSocketBase = new UriBuilder(uri)
            {
                Scheme = uri.Scheme == "https" ? "wss" : "ws",
                Port = uri.IsDefaultPort ? -1 : uri.Port
            }.Uri;
        }

        public static GameEnvironment Development(string address) => new GameEnvironment("dev", address, false);
        public static GameEnvironment Production(string address) => new GameEnvironment("prod", address, true);
    }
}
