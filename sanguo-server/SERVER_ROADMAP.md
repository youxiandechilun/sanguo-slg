# `sanguo-server` 全游戏服务端 5 批长期开发任务单

> **总目标**：严格遵循 [SERVER_GUIDELINES.md](./SERVER_GUIDELINES.md) 与 `configs/*.json` / `docs/design/*.md`，按以下 **5 大批次** 顺序完成 `cmd/gameserver` 全部游戏后端开发。  
> **执行铁律**：
> 1. **严禁改动** `cmd/adminserver`、`internal/admin`、`admin-web`。
> 2. **分批测试（绝不碎测）**：单个批次内连续完成全部代码与单测编写，**不要每改一个文件就跑测试**；等**整批大模块全部编码接线完毕**后，再统一跑一次本批测试与 `go test -race ./...`。
> 3. **连续推进与断点续跑**：每完成 1 个批次并验收通过，将对应 `[ ]` 改为 `[x]`，简短汇报该批交付物与测试/内存结果，然后**自动继续推进下一批次**，直至 5 批全部完成。

---

## Batch 1 · 底座、资产账本与双招募馆（`account` + `inventory` + `recruit`）
- [x] `internal/pkg/clock` & `internal/pkg/snowflake`：统一 `Asia/Shanghai` 业务时钟与全局雪花 ID
- [x] `internal/account/`（`model.go / rules.go / repo.go / mysql_repo.go / service.go / handler.go`）：
  * 登录鉴权、选区/合服路由、创角初始发放、主公账号等级（Lv.1~200 经验升级）、体力自然恢复/三餐/VIP 阶梯购次、主城 8 建筑功能解锁、FTUE 节点推进（对接 `account_home.json`、`pve_dungeons.json`）
- [x] `internal/inventory/`：
  * 背包堆叠/自选箱/礼盒展开、六大货币原子扣加（`int64`）、`origin_server_id + role_id + request_id` 幂等去重、MySQL 事务与 `currency_ledger` 审计账本（对接 `items.json`、`economy.json`）
- [x] `internal/recruit/`：
  * 普通招募馆（白/绿/蓝，10 抽保底蓝，紫红金 `0%`）与高级招募馆（绿/蓝/紫/垃圾红 `0.30%` 200 抽硬保底，彩金 `0%`）、原区角色永久保底计数、教学首抽/十连覆盖、重复转 100 碎片与碎片合成（对接 `gacha_pools.json`、`generals.json`）
- [x] 补齐相关 SQL 迁移脚本 `sql/migrations/0002_gameplay_core.sql`
- **本批完成后统一执行一次验收**：`go test -race ./internal/account/... ./internal/inventory/... ./internal/recruit/...`

---

## Batch 2 · 32 条养成升级操作与 5 套镜像编队闭环（`growth` 操作层 + `formation` 写路径）
- [x] 在现有 `internal/growth/`（已有拍平与快照）基础上按 `handler.go / service.go / repo.go / mysql_repo.go` 补齐：
  * 武将 12 项与主公 17 项（共 32 个配置模块）的统一升级、突破、觉醒、升星、洗练、自带灵玉升级与流派切换、主公装备/军旗/炼魂、神器/古物/坐骑/珍宝/军师/红颜/官爵/太学院操作接口；
  * 强制执行主公等级硬阀门（`MaxHeroLv = min(account_level, 200)`）、永久不可跨品阶升品、免费无损重生与一键继承；
  * 严格遵守**平行累加器（`PanelAccumulator`）→ 一步拍平 + 脏标记刷新快照**，新增第 33+ 条养成只需新文件注册贡献器（对接 `growth_*.json`、`hero_growth.json`、`lord_*.json`、`*_catalog.json`、`academy_rules.json`）
- [x] 完善 `internal/formation/`：5 套独立镜像编队（PVE / 演武 / 社稷 / 大逃杀 / 皇城）写入、4×3 合法性校验、与防守拍平镜像缓存刷新（对接 `formation_rules.json`）
- **本批完成后统一执行一次验收**：`go test -race ./internal/growth/... ./internal/formation/...` + `go test -bench=. -benchmem ./internal/growth`

---

## Batch 3 · 全 PVE 玩法与校场演武大闭环（`pve` + `arena`）
- [x] `internal/pve/`（按统一可扩展 `DungeonMode` 注册表组织，新增玩法本不改核心骨架）：
  * 主线 400 关（首通 0 体力、1-8 火攻教学临借锦囊与断线续战、3 星扫荡）与 24h 离线挂机/快速挂机；
  * 精英挑战 40 个 Boss（每章压轴大城 1 个，覆盖 40 名蓝将定向碎片，独立概率掉落，VIP 免费重置）；
  * **9 大日常资源副本 × 12 档**（原 6 本 + 铸魂军营/九鼎古窟/神兵古冢、VIP 购次与一键全扫）；
  * 过关斩将 500 层无尽爬塔（首通与次日减 5 层扫荡）；
  * **魔将讨伐**（3 大轮换无限血 Boss、60s 拼总伤、12 档个人里程碑 + 22:00 单服伤害日榜发专武兵魂/无双石）；
  * **八卦奇门**（周一重置、15 层 3 选 1 节点、跨层血量继承与全仓 280 将补位、12 遗物 Buff、免费回春泉与 3 大八阵 Boss 宝箱）；
  * 全部对接现有权威 `internal/battle` 演算（对接 `campaign.json`、`pve_dungeons.json`）
- [x] 校场演武（可放 `internal/pve/arena_*` 或独立 `internal/arena/`）：异步防守镜像挑战、无排位练习场、胜则互换排名、21:00 日榜结算与历史最高首达元宝（对接 `pvp_seasons.json`）
- **本批完成后统一执行一次验收**：`go test -race ./internal/pve/... ./internal/battle/...`

---

## Batch 4 · 三大核心 PVP / SLG 沙盘争霸（`sheji` + `sandtable` + `imperial`）
- [x] `internal/sheji/`（社稷·百城争霸）：
  * 100 城五档初始化、Redis `SET NX EX` 分布式锁 + MySQL `UNIQUE` 事务原子换城（**单人限占 1 城**）、30 分钟免战罩、神话/传说城 4 小时驻守疲惫（含 304 锦囊延迟 2h）、每 4 小时稀有产出、周一 00:00 周榜结算重置与 `merit_badge` 发放（对接 `cities_sheji.json`、`pvp_seasons.json`）
- [x] `internal/sandtable/`（九州沙盘·3 天百人个人大逃杀）：
  * 周一报名 + 4 档 AI 诸侯动态补足 100 席、180 节点官道行军/粮草/撤回、前 48h 流亡重来 1 次与决胜日淘汰、60 队匪贼刷新与计策令；
  * 观星台 24h 天气预报队列、**零堆分配固定数组 BFS 粮道断粮检测**、火攻顺风蔓延/水淹蓄水决堤/夜袭密林伏击/断粮 15m 破防窗口、血量继承车轮战、周四 22:00 总积分结算（对接 `sandtable_map.json`、`sandtable_rules.json`）
- [x] `internal/imperial/`（小精军团与洛阳皇城八强赛）：
  * 5~8 人小精军团（合服扩 10 人）、退团 CD、72h 团长自动弹劾、军团签到/科技/每晚 Boss；
  * 周四报名、$\le 8$ 团排位 / $>8$ 团海选 16 进 8 自适应匹配、周日 20:00~21:00 洛阳 4 外城门 + 紫微大殿天子积分 + 4 攻城军械（冲车/投石/井阑/连弩）+ 45s 复活 CD、乙丙郡王城、全服竞猜动态赔率、**周日 21:05 30 分钟军团拍卖行（90% 元宝全团分红）**（对接 `imperial_rules.json`、`legion_operations.json`）
- **本批完成后统一执行一次验收**：`go test -race ./internal/sheji/... ./internal/sandtable/... ./internal/imperial/...` + `go test -bench=. -benchmem ./internal/sandtable`

---

## Batch 5 · 商业化运营、社交防拉人风控、合服工具与全服总装配（`liveops` + `game` + `cmd`）
- [x] `internal/liveops/`：
  * VIP 0~18 特权与累充、首充三档/双月卡/赛季战令/成长基金/礼包订单核销（幂等账本）；
  * **充值风云榜**（开服/周轮换/合服独占全部 24 彩金、同分先达优先、累充保底）与开服 7 天每日主题冲榜；
  * 全常设商店货架限购（社稷/军功/玉玺/黑市）、每日活跃 100 分（严控 500 元宝/日）、100 项开服狂欢与成就、全局事件驱动红点聚合；
  * 多频道聊天、WSS 5 类全服跑马灯推送、**SLG 聊天防竞品拉人阴影静默禁言盾（Shadow Mute）**（对接 `vip_commercial.json`、`liveops_events.json`、`shops.json`、`tasks_rewards.json`、`legion_operations.json`）
- [x] `cmd/mergetool/`（或 `internal/liveops/merge.go`）：2~4 服平滑合服执行器（逻辑主服路由、重名后缀+改名卡、社稷清城补偿邮件、原区角色保底账本不串账、僵尸死号冷归档）
- [x] `internal/game/router.go` + `cmd/gameserver/main.go`：
  * 极薄路由汇总装配全部 11 个游戏业务域、配置 MySQL 连接池与 Redis 客户端、轻量统一定时调度器（整点/日结/周结/沙盘天气）、优雅停机与端到端冒烟集成测试
- **终极全量验收（全部完成后执行一次）**：
  ```powershell
  go test -race ./...
  go test -bench=. -benchmem ./internal/battle ./internal/growth ./internal/sandtable
  ```
