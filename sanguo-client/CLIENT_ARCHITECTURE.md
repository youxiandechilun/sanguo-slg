# 三国 SLG 客户端核心接入

## 工程入口

以 Unity 6000.3.29f1 打开 `E:\cangku\games\sanguo-slg\sanguo-client`。PlayerSettings 使用 1920×1080 基准尺寸，允许左右横屏，禁用两种竖屏方向。Android 使用 ARM64 和 IL2CPP，iOS 使用 IL2CPP。

默认构建场景是 `E:\cangku\games\sanguo-slg\sanguo-client\Assets\Scenes\CampaignMap.unity`。在编辑器打开后点击 Play，会从第一关附近进入主线地图。手机单指拖动、双指捏合或张开。编辑器使用鼠标左键拖动、滚轮缩放。最远距离按地图宽高和当前画幅计算，最近距离以原图像素对齐屏幕像素。

主线地图使用 12,288 × 6,656 像素地形、40 章和 400 个关卡坐标。近景显示屏内已解锁关卡的编号、每章末关的主城名，以及配置了自定义名称的普通关卡名。金色实线串起章内关卡，虚线连起上一章末关和下一章首关。远景显示已解锁的章节主城及下一待通关关卡，并用虚线标示已解锁主城的顺序。场景首次进入使用初始进度，业务层可调用 `WorldMapStreamRenderer.SetClearedMaxStage` 更新迷雾和关卡。原始配置位于 `E:\cangku\games\sanguo-slg\sanguo-client\Assets\GameRes\Map\campaign_world_map.json`。

随包地形位于 `E:\cangku\games\sanguo-slg\sanguo-client\Assets\GameRes\Map\Resources\CampaignMap`。手机按屏幕尺寸、纹理尺寸支持和内存选用一张 2048 × 1024 或 4096 × 2048 概览，读取高清块时继续显示底图。Android 不透明地形使用 ETC2 RGB，iOS 使用 ASTC 6×6。近景优先异步加载屏内分块，最多同时读 2 块，当前地图的高清块预算为 20 块。缩到全图时释放高清块，未解锁区域仍按章节显示迷雾。

将 `UnityGameAppHost` 添加到应用入口的 GameObject，从 Unity 主线程调用 `InitializeAsync`。宿主读取 `Screen.safeArea`，驱动前后台切换与逐帧更新。若宿主需要跨场景保留，由入口把该 GameObject 标记为 `DontDestroyOnLoad`。可在纯 C# 测试中直接创建 `GameApp`，注入 `ConfigRepository`、HTTP 和 WebSocket transport、时钟及请求号生成器。

```csharp
GameApp app = await host.InitializeAsync(GameEnvironment.Dev);
var entry = await app.Account.LoginAsync(channelCredential);
await app.Account.SelectRoleAsync(channelCredential, originServerId);
var status = app.Account.Store.Snapshot.Status;
```

开发默认入口为 `http://127.0.0.1:8080`。设备联调可传入 `GameEnvironment.Development` 和设备可达的地址。部署时通过 `GameEnvironment.Production` 提供 HTTPS 入口，WebSocket 地址自动使用同源 WSS。账号协议的 `credential` 来自渠道签发。选角后角色令牌由网络层持有。

## 读取状态和执行命令

Presenter 从 Store 读取当前 `Snapshot`，在启用时订阅 `Changed`，在销毁时解除订阅。命令由 Service 提供。状态和事件按应用主线程消费。以一次抽卡、领取或进攻为单位创建并保存 `request_id`。同一操作超时后，用原号和原参数调用同一方法。网络自动重试复用已序列化的请求体，收到业务拒绝时保留 HTTP 状态、业务码、路由和请求号。

| 模块 | 入口与状态 |
| --- | --- |
| Account | `Account.Store`、`RoleChanged`、`ReadStamina()`。主公数据、餐点和建筑以服务端快照为准。体力读数按服务器时钟及配表恢复。 |
| Inventory、Mail、Recruit | 背包和邮件支持增量快照，招募状态按招募馆独立保存。收取写入结果后按服务端余额、邮件或抽取回执更新。 |
| Growth、Formation | `Growth.Store` 提供养成模块及道具状态，`Formation.Store` 提供各玩法编队和防守快照。提交前可调用本地校验，扣费、解锁、品阶与版本由服务端最终判定。 |
| Pve、Arena | `PveCommands` 构造动作，`Pve.ExecuteAsync` 返回类型化结果。`ReadReceiptAsync` 读取已保存回执。校场候选刷新倒计时使用 `ServerClock`。两域的 `ReplayReady` 将战报装载到播放器。 |
| Sheji、Sandtable、Imperial | 提供城池产出、免战、疲惫、天气、行军、断粮、军团和皇城快照。九州用调用方传入的 `Span<byte>` 预览路线。到达倒计时对应下一段；全程时间用路径预览。皇城外部竞价通过 `PollEventAsync` 查询刷新，分红以服务端结算和邮件为准。 |
| Commercial | 商品、VIP、月卡、战令、榜单和店铺状态。领奖和虚拟资产购买有独立回执；写入后按 Store 刷新标记读取最新目录和状态。支付回调由服务端处理。 |
| Tasks、RedPoints | `Tasks.Store` 保存日常活跃、开服任务和成就。`RedPoints.CountChanged` 推送模块键和计数，键形如 `daily.daily_chests`，活动通用计数使用 `activity.claimable`。其他域的本地操作完成后，可调用 `Tasks.RefreshRedPointsAsync()` 拉取服务端红点。 |
| Chat | `Chat.Store.GetThread(thread)` 提供有界最近消息与最近一次请求的 `HistoryPage`。用 `HistoryAsync` 的 `Next` 请求更早页。发送回执只表示受理，推送和发送结果按消息号去重。`Marquee.Changed` 通知当前播放公告的变化。 |
| Activity | `Activity.Store` 提供活动窗口、条件树、领取计数与回执。前台自动上报在线心跳，后台暂停。总在线时长由服务端按配表结算。 |
| Preview | `GetGeneralsAsync`、`GetShejiCitiesAsync`、`SimulateAsync` 与 `SimulateSavedAsync` 提供公开配置与试算。存档试算使用当前角色令牌。 |

领取或其他写入的回执与查询快照拥有不同生命周期。包含待刷新标记的模块应保留最近确认的回执，再按需拉取查询快照。角色变化、退出或 `40101` 会清空跨角色缓存和战报。回前台时自动恢复推送，并刷新主公、任务和活动。

## 回放和视口

`BattleReplayController` 暴露状态、当前帧、时间与结算。订阅 `IBattleStageListener` 接收出场、移动、命中、施法、状态、治疗、地形、死亡和结束事件。调用 `Play`、`Pause`、`SetSpeed`、`Skip` 和 `Restart` 控制播放。`LandscapeGridMapper` 使用共享阵位配置，将左右阵营的 4×3 坐标映射为归一化横屏坐标。使用 `GameApp.Viewport` 对齐安全区内的最终像素位置，并订阅 `ViewportChanged` 处理方向、尺寸或安全区变化。

直接试算或已知编队可把初始阵位传给 `Load`。战报省略某方阵的开场位置时，等待该方阵的首个坐标事件。血量和怒气插值服务于展示，最终数值读取 `final_units`。秒表和地图路径可在 Tick 中读取数值结构，中文大数持续更新可通过 `BigNumberFormatter.TryFormat` 写入调用方缓冲区。

## 配置与程序集

`ConfigRepository` 一次加载全部 35 张表，构建武将、物品、锦囊、养成、关卡、城池与地图的只读索引。各表的 SHA-256 和包摘要可用于核对部署版本。任意表读取返回独立副本。编辑器使用磁盘源，移动构建使用打包的 StreamingAssets，可以通过 `IConfigSource` 注入其他来源。配置源仍使用 `Assets/Configs` 的同步文件。

依赖从 `Sanguo.Core`、`Sanguo.Config`、`Sanguo.Network` 向业务域及 `Sanguo.App` 单向流动。`Sanguo.App.Unity` 负责 Unity 生命周期和屏幕采样。客户端核心保留内置渲染设置。Unity 6000.3.29f1 配套的 URP 17.3.0 会传递引入 uGUI，当前包清单遵守禁止引入 uGUI 的约束，UI 框架已启用 Unity 6 原生 UI Toolkit (`com.unity.modules.uielements`)。

协议依据为 `E:\cangku\games\sanguo-slg\sanguo-server\docs\CLIENT_API_SPEC.md` 和 `E:\cangku\games\sanguo-slg\sanguo-server\docs\BATTLE_REPLAY_PROTOCOL.md`。养成动作以文档动作矩阵为准，通用活动包含 `check_in`。

## 本地验证

在工程目录运行 `python scripts/test_editmode.py batch4`。该命令用指定版本的 Unity 启动 Batchmode，编译项目并执行所有 EditMode 用例。原始 NUnit XML 和 Unity 日志位于 `E:\cangku\games\sanguo-slg\sanguo-client\Logs\EditMode`。编译器响应文件仅过滤 Unity 官方 Newtonsoft 包由 netstandard 2.0 引用统一到 2.1 时产生的 CS1701。

EditMode 使用 Mock HTTP 和 WebSocket 完成会话、协议及状态流转测试。真实后端角色凭证、Android/iOS IL2CPP 出包、真机安全区与 WSS 连接需在部署和设备环境中验收。活动服务端协议没有暂停计时锚点的端点，恢复后的首个心跳可能由服务端按配置上限计入切后台期间的一段时间。
