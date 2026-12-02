# 三国 SLG Unity 6 客户端

本目录是 Unity 6000.3.29f1 手机版横屏客户端核心工程。服务端协议、状态缓存、战报播放和生命周期由独立 C# 程序集提供。接入入口、目录和验证方法见 [CLIENT_ARCHITECTURE.md](CLIENT_ARCHITECTURE.md)。

在 Unity Hub 中打开本目录。Windows 上可通过 `python scripts/test_editmode.py batch4` 运行当前完整的 EditMode 测试套件。脚本使用已安装的 Unity 编辑器执行编译和测试，并把 NUnit XML 与编辑器日志写入 `Logs/EditMode/`。可用 `--editor` 指定编辑器路径。

`Assets/Configs/` 中的 35 张表通过服务端工具同步。客户端在编辑器中读取原文件，构建时将原文件打入 StreamingAssets。
