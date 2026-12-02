# `sanguo-server` Go 游戏服务端长期开发准则

> **适用范围**：仅限游戏主服 `cmd/gameserver` 与 `internal/` 下的游戏业务模块。  
> **明确冻结**：`cmd/adminserver`、`internal/admin`、`admin-web` 后台管理系统暂不开发、暂不改动；不需要把所有新增内容做成后台可配，允许直接通过“配置表 + 独立扩展代码”实现且零侵入其他模块。

---

## 1. 项目分层规范（先按业务域垂直拆包，包内按职责分文件）

Go **禁止** Java 式的顶层横切目录（禁止 `internal/controller/`、`internal/service/`、`internal/mapper/`），统一采用 **「顶层按业务垂直拆包 + 包内按四层角色分文件」**：

```text
sanguo-server/
├── cmd/gameserver/           # 仅做依赖组装、启动与优雅停机（严禁写业务逻辑）
├── configs/                  # 34 张只读权威共享 JSON（唯一数据源）
└── internal/
    ├── game/                 # 极薄的传输装配层：仅做路由注册、鉴权中间件、公共上下文，绝不写业务规则
    ├── account/              # 业务域：登录、建角、主公等级(Lv1~200)、体力、主城解锁
    ├── inventory/            # 业务域：背包、六大货币原子账本、道具发放与分解熔炼
    ├── recruit/              # 业务域：普通/高级双招募馆、保底计数、碎片合成
    ├── growth/               # 业务域：32条养成线升级与战前 StatBaker 拍平（已有）
    ├── formation/            # 业务域：5套独立镜像编队与防守镜像快照（已有）
    ├── battle/               # 业务域：10Hz 权威确定性战斗演算（已有）
    ├── pve/                  # 业务域：主线/挂机/精英/9日常本/500层爬塔/魔将讨伐/八卦奇门
    ├── sheji/                # 业务域：社稷百城（1人1城、30m罩、4h疲惫、周榜）
    ├── sandtable/            # 业务域：3天百人个人大逃杀、AI诸侯、BFS粮道、四绝计
    ├── imperial/             # 业务域：小精军团、皇城八强赛、攻城军械、军团拍卖分红
    ├── liveops/              # 业务域：VIP 0~18、充值风云榜、礼包商店、任务成就、防拉人聊天
    ├── cache/                # 基础设施：Redis Key 规范、分布式锁、Pub/Sub
    ├── model/                # 仅放跨多域共享的极简基础类型（禁止堆成上帝包）
    └── pkg/                  # 纯通用无业务工具：config / gamedata / response / snowflake / clock
```

### 单个业务包内部文件分层（Java → Go 标准映射）

每个 `internal/<biz>/` 内部不再套深层子目录，直接用**固定角色文件名**清晰分层，保持**单向依赖**（`handler -> service -> rules/repo`）：

| Java 分层 | Go 包内标准文件 | 严格职责边界 |
| :--- | :--- | :--- |
| `Controller` | `handler.go` | 解析 JSON、做基础参数校验、调用 `Service`、写统一 `response`；**禁止直接读写 DB/Redis 或写数值公式** |
| `Service` | `service.go`（大域可按子功能拆 `boss_service.go`） | 业务流程编排、幂等校验、分布式锁与事务边界、调用协作域接口（如 `inventory` / `battle`） |
| `Domain / Calc` | `model.go` + `rules.go` | 纯数据结构与**零 IO 纯函数**（公式、规则校验、状态流转）；不依赖 DB/Redis，单测毫秒级跑完 |
| `Mapper / DAO` | `repo.go`（消费侧接口）+ `mysql_repo.go` / `redis_repo.go` | 只做持久化与缓存读写；**只允许原生 `database/sql` 预编译 SQL，严禁引入 GORM 等反射 ORM** |

### 依赖防缠绕铁律
1. **禁止循环依赖**：同级业务域之间通过**消费方定义的最小 Go Interface** 协作（如 `pve` 只依赖 `type BattleRunner interface` / `type RewardGranter interface`），由 `cmd/gameserver/main.go` 统一注入。
2. **禁止跨表直查他人私有表**：`pve`、`sheji` 不得直接写 SQL 改 `players.gold` 或 `player_items`，必须统一调用 `inventory.Service` 记流水账本。

---

## 2. 高可扩展性与“养成计算极简”铁律（开闭原则 OCP）

目标是：**后期新增武将、副本、养成模块或改配表时，只做增量添加，不改核心骨架、不牵连其他模块。**

1. **常规新增 = 0 代码改动（纯配置驱动）**
   * 新增常规武将、日常副本难度、装备/宝石/坐骑/珍宝/古物/军师条目，只需更新 `configs/*.json` 并过 `validate_configs.py`，服务端无需改代码。
2. **新机制 / 新玩法 / 新养成 = 独立文件 + 注册表插槽（Registry Pattern）**
   * **新增特殊技能/锦囊**：在 `internal/battle/` 新建独立效果函数并注册到 `EffectCatalog`，不改主循环 `engine.go`。
   * **新增特色副本玩法**（如未来新周常本）：在 `internal/pve/` 实现统一 `DungeonMode` 接口（`Validate / BuildEncounter / SettleRewards`）并注册到模式映射表，不改公共入口。
   * **新增主公/武将养成模块（如第 33+ 条养成）**：只需新增 1 个独立贡献器文件，实现极简接口并注册进 `growth.Baker` 列表即可生效！
3. **养成计算必须保持极致简单（平行累加器模式）**
   * 所有养成模块统一采用 **「平行只写累加器 -> 统一一步拍平」** 模型：
     * 每个养成模块只负责把自己的数值通过 `AddFlat / AddLocalPct / AddGlobalPct / AddSpecial` 写入栈上结构体 `PanelAccumulator`；
     * **严禁**养成模块 A 依赖养成模块 B 的中间计算结果（彻底消除网状计算依赖）；
     * 所有 32+ 条养成线平铺累加完后，由 `Baker` 按 5 大乘区一步算出 `battle.StatBlock` (`[24]float64`) 并缓存快照，**仅在对应养成变更时按脏标记重算**。

---

## 3. 极致性能与低内存开销铁律

1. **热路径零堆分配（Zero-Alloc Hot Paths）**
   * 战斗 `10Hz` 循环、`ResolveDamage`、`StatBaker` 拍平、大逃杀 `180` 节点 BFS 粮道计算中：**严禁** `reflect`、每帧 `fmt.Sprintf`、循环内 `make(map)` 与临时 JSON 编解码；
   * 优先使用**值传递固定数组**（`[24]float64`、`[180]uint8`）、预分配容量切片（`make([]T, 0, cap)`）与 `sync.Pool` 复用临时缓冲。
2. **禁止重型反射 ORM，手写精简 SQL**
   * 只用标准 `database/sql` + `go-sql-driver/mysql` + 显式列扫描；禁止 `SELECT *`；批量读写走批量 SQL，杜绝循环 N+1 查询；明确设置 `SetMaxOpenConns / SetMaxIdleConns / SetConnMaxLifetime`。
3. **配置表不可变零拷贝共享**
   * `gamedata.Store` 启动加载进紧凑切片/只读索引，运行期只读共享、**无锁读快照**，严禁在单次请求中深拷贝配置结构；热重载通过原子替换整个不可变快照完成。
4. **并发模型克制、低内存驻留**
   * **严禁**按在线玩家一人起一堆常驻 Goroutine；HTTP/业务走无状态处理，周期任务（社稷结算/大逃杀天气/Boss 日结）走极简统一调度器；
   * 严禁无界增长的内存 `map`（所有内存缓存必须有硬容量上限或 Redis TTL）；
   * 并发写冲突（抢城/抽卡/领奖）统一使用细粒度键锁或 Redis `SET NX EX`，严禁全局大锁。
5. **大数值与财务绝对安全**
   * 战力、伤害、铜钱、经验、货币全部使用 **`int64`**（支撑万亿/京级大数值零溢出，禁止 `int32`）；
   * 所有资产扣加、抽卡、抢城写操作必须带 **`origin_server_id + role_id + request_id` 幂等去重**、数据库事务原子落盘、记录 `currency_ledger` 账本；
   * 所有表严格保留 `server_id` 与全局唯一主键，保证后期 2~4 服平滑合服零重构。

---

## 4. 代码质量与强制验收标准（每次提交前必做）

1. **小文件、小函数、零冗余抽象**：单文件控制在 200~450 行以内；不为了“像 Java”去写空壳一层套一层的无用包装类。
2. **错误显式处理与上下文传递**：所有 IO 与事务方法首参传 `ctx context.Context`，严禁吞错（`_ = err`），使用明确业务错误码。
3. **分批验收与测试节律铁律（严禁频繁碎测！）**
   * **禁止每改一个文件或函数就跑一次测试**；开发过程中保持连续编码，等**一整批大模块（参见 `SERVER_ROADMAP.md` 的单个 Batch）全部完成并完成包内接线**后，再统一执行一次编译与测试验证；
   * 每批必须补齐纯内存表驱动单元测试（覆盖边界、幂等重试、并发冲突、零氪/大 R 权限红线）；
   * 热路径模块（`battle` / `growth` / `sandtable` BFS）必须在对应批次保留 `Benchmark`；
   * **每个大模块批次完工时**统一运行一次：
     ```powershell
     go test -race ./...
     go test -bench=. -benchmem ./internal/battle ./internal/growth
     python .\tools\validate_configs.py   # 仅当改动了 configs/ 时必跑
     ```
4. **交付边界红线**：严禁随意修改未授权的策划数值（如彩金 `0%` 进招募馆、普通招募最高蓝品、单人限占 1 城、全 6 档统一 `Lv.200 / 15` 重天）；若发现配置歧义，优先以 `configs/*.json` 与 `docs/design/` 为准并在汇报中明确指出。
