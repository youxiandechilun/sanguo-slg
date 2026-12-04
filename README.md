# 三国轻度融合型 SLG 手游（sanguo-slg）

一款采用 **Go 权威服务端 + Unity 6 横屏手游客户端 + Vue 3 GM 管理后台 + 35 张前后端共享配置表** 构建的三国题材轻度融合型 SLG 手游开源工程。

## 画面预览

### 原创写实 45° 斜轴三国主城（单图微移 + 8 栋独立可替换建筑）
![三国主城界面预览](docs/previews/main_city_preview.jpg)

### 12K 流式大世界地图（40 章 400 关 + 动态章节迷雾 + 城池合批）
![三国大世界地图预览](docs/previews/world_map_preview.jpg)

---

## 核心特性

- **高性能主城场景（`Assets/Scenes/MainCity.unity`）**
  - 单张 `2048×1152` 纯净空地基主城底图（Android `ETC2_RGB4` / iOS `ASTC_6x6`，无 Read/Write 与 Mipmap，显存约 1.1 MiB）。
  - 8 栋功能建筑（皇城军团殿、点将台、招贤馆、太学院、观星沙盘台、校场、社稷驿站、出征城门）均拆分为独立透明底 PNG，打包进单张 `MainCityAtlas.spriteatlas`，通过 `main_city_map.json` 坐标驱动，支持美术直接覆盖文件或运行时一键替换建筑外观。
  - 手机横屏支持单指平滑上下左右微移与惯性阻尼（自动限制边缘不露黑边），零 uGUI 依赖，自定义 Shader 单 DrawCall 合批渲染厚重铸金书法牌匾与事件驱动红点。
- **12K 400 关大世界推图地图（`Assets/Scenes/CampaignMap.unity`）**
  - `12,288 × 6,656` 分块异步流式加载（近景按视口 LRU 上限 20 块，远景切概览并释放高清块），动态 R8 章节迷雾与 16 类城池单图集合批。
- **权威战斗引擎与完整 SLG 服务端（`sanguo-server`）**
  - Go 1.22+ 双入口架构（`gameserver` HTTPS/WSS + 内网 `adminserver`），10Hz 权威战斗核心 `BattleCore` 输出确定性战报事件流供客户端 60FPS 插值回放。
  - 完整涵盖 280 名武将、武将/主公双养成线、40 章主线与精英/日常/爬塔、演武竞技、社稷百城、九州 60 小时沙盘、军团洛阳皇城赛、合服与商业化活动引擎。
- **策划与共享配表体系**
  - 从 [当前游戏策划](sanguo-server/docs/three_kingdoms_slg_gdd.md) 进入，按 [游戏模块清单](sanguo-server/docs/design/00_MASTER_MODULE_INVENTORY_AND_GAPS.md) 查阅规则与校验命令。
  - [服务端配置](sanguo-server/configs) 为唯一维护源，[Unity 配置](sanguo-client/Assets/Configs) 为同步副本，提供全套 Python 数值校验与导表脚本。

---

## 目录结构

```text
sanguo-slg/
├── sanguo-server/       # Go 双入口服务端 + Vue3 GM 前端 + MySQL SQL + 共享配表 + 策划文档
│   ├── cmd/gameserver/  # 游戏主服入口（默认 :8080）
│   ├── cmd/adminserver/ # GM 管理服入口（默认 127.0.0.1:8081）
│   ├── internal/battle/ # 唯一权威战斗引擎 BattleCore（10Hz 战报事件流）
│   ├── internal/game/   # 业务路由与玩法服务（推图/养成/社稷/九州沙盘/皇城赛/活动）
│   ├── configs/         # 35 张前后端共享 JSON 配置表源头
│   ├── sql/migrations/  # MySQL 8.0 初始化与迁移脚本
│   ├── admin-web/       # Vue3 + TypeScript + Vite GM 管理后台
│   ├── tools/           # Python 导表同步脚本与 24 项数值平衡校验脚本
│   ├── deploy/          # Docker Compose（MySQL 8.0 + Redis 7）
│   └── docs/            # GDD、策划模块清单、客户端协议与战报回放协议
├── sanguo-client/       # Unity 6000.3.29f1 横屏手游客户端（表现层、世界地图、主城与 60FPS 战报播放）
│   ├── Assets/Scenes/   # CampaignMap.unity（大世界主线）与 MainCity.unity（原创主城）
│   ├── Assets/GameRes/  # 优化后的游戏内成品图集、分块地图与主城可替换建筑资源
│   ├── Assets/Scripts/  # 分层 asmdef 客户端核心、WorldMap、MainCity 与战报播放器
│   └── Assets/Tests/    # EditMode / PlayMode 自动化测试套件
├── docs/previews/       # 项目界面预览图
└── sanguo-art-source/   # 独立原始美术源稿目录说明（巨型源稿默认不入 Git）
```

---

## 快速起步

### 1. 启动 MySQL 8.0 与 Redis 7
```bash
docker compose -f ./sanguo-server/deploy/docker-compose.yml up -d
```

首次初始化按顺序执行 `sanguo-server/sql/migrations/` 下的迁移。Compose 将 MySQL 的默认会话时区设为 UTC。本机直接使用已有 MySQL 实例时，每个执行迁移的连接应先运行 `SET time_zone = '+00:00';`。若使用隔离库，执行前将脚本内的 `CREATE DATABASE` 和 `USE` 指向该库，逐文件执行时也要通过客户端选定该库。使用已有数据库时，按已执行的迁移版本增量应用后续文件，包括账号密码表的 `0009_account_credentials.sql`。

### 2. 测试并启动 Go 服务端

启动游戏主服前，通过部署环境分别配置 `GAME_CHANNEL_SIGNING_KEY`、`GAME_PAYMENT_SIGNING_KEY` 和 `GAME_CHAT_REVIEW_KEY`，每项至少 32 字节。

```bash
cd ./sanguo-server
go test ./...
go run ./cmd/gameserver
# 另开终端启动内网 GM 后台服务端：
go run ./cmd/adminserver
```

### 3. 启动 Vue 3 GM 管理后台前端
```bash
cd ./sanguo-server/admin-web
pnpm install
pnpm dev
```

### 4. 打开 Unity 客户端与运行自动化测试
- 使用 **Unity 6000.3.29f1** 打开 `./sanguo-client`：
  - 主城场景：`Assets/Scenes/MainCity.unity`（支持手机单指/鼠标左键平滑上下左右微移与点击建筑交互）
  - 世界地图：`Assets/Scenes/CampaignMap.unity`
- 运行客户端 EditMode 自动化测试：
```bash
cd ./sanguo-client
python scripts/test_editmode.py batch4
```
- 同步配置表到客户端并执行数值校验：
```bash
python ./sanguo-server/tools/sync_configs_to_unity.py
python ./sanguo-server/tools/sim_battle_balance.py
```

---

## 开源协议

本项目基于 [MIT License](LICENSE) 开源。
