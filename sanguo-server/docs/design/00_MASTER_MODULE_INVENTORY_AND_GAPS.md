# 全游戏策划与配表总清单 v3.5

本清单沿用 9 个类别及原有 96 个编号，新增 8 个养成配置模块续编 97～104，新增 2 个特色 PVE 玩法本续编 105～106（共 106 个模块）。设计覆盖范围包括游戏玩法、内容投放、经济和运营。客户端画面、接口和活动执行逻辑的实现进度须从工程中单独确认。总策划入口为 [当前 GDD](../three_kingdoms_slg_gdd.md)。

## 一、各模块的维护位置

| 类别与模块 | 设计入口 | 配置文件与维护内容 |
| --- | --- | --- |
| 账号与主城 01～08 | [01 数值总纲](01_MODULE_ARCHITECTURE_AND_CORE_NUMERICS.md)、[06 首局与 PVE](06_PROGRESSION_PVE_AND_FTUE_SPEC.md) | [account_home.json](../../configs/account_home.json) 维护建角、引导、建筑、邮箱和设置。等级经验与体力在 [pve_dungeons.json](../../configs/pve_dungeons.json)。 |
| 武将与招募 09～17 | [02 经济](02_ECONOMY_AND_MONETIZATION_MODEL.md)、[03 武将技能](03_GENERALS_SKILLS_AND_STRATAGEMS.md) | [generals.json](../../configs/generals.json) 持有 280 名武将 ID，[general_skills.json](../../configs/general_skills.json) 绑定被动、大招和专武。[gacha_pools.json](../../configs/gacha_pools.json) 管招募与保底，[items.json](../../configs/items.json) 管碎片兑换。 |
| 武将与主公养成 18～41、97～104 | [07 养成](07_24_GROWTH_MODULES_DETAILED_SPEC.md) | [growth_system.json](../../configs/growth_system.json) 管开服解锁日、品阶、权重与标杆，[growth_upgrades.json](../../configs/growth_upgrades.json) 管逐级成本、重生，[growth_details.json](../../configs/growth_details.json) 管材料之外的选择、收益与前置。 |
| 战斗与经济数值 42～51 | 01、02、[05 战斗规则](05_COMBAT_ENGINE_AND_STATUS_SPEC.md) | [economy.json](../../configs/economy.json) 管账本和免费收益预算，[combat_rules.json](../../configs/combat_rules.json) 管战场与状态。阶段战力标杆与首通经验可分别复算。 |
| 五大战斗场景与战斗引擎 52～63 | 03、05 | [formation_rules.json](../../configs/formation_rules.json) 管五套独立阵容，[stratagems.json](../../configs/stratagems.json) 管锦囊数值和作用域。表现与回放传输见[战报协议](../BATTLE_REPLAY_PROTOCOL.md)。 |
| PVE 与演武 64～69、105～106 | 06、[10 副本扩编](10_DUNGEONS_EXPANSION_SPEC.md)、[04 对抗玩法](04_PVP_SLG_MODULES_SPEC.md) | [campaign.json](../../configs/campaign.json) 维护章节、关卡、守军模板、前置、掉落和精英碎片目标，[pve_dungeons.json](../../configs/pve_dungeons.json) 维护挂机、**九大日常本 12 档掉落**、爬塔、**魔将讨伐伤害榜**及**八卦奇门周常迷宫**。异步演武退场、排名见 [pvp_seasons.json](../../configs/pvp_seasons.json)。 |
| 沙盘与城战 70～79 | 04、[09 军团与合服](09_SANDTABLE_LEGION_MERGE_AND_RISK_SPEC.md) | [cities_sheji.json](../../configs/cities_sheji.json) 管百城，[pvp_seasons.json](../../configs/pvp_seasons.json) 管社稷、演武和周历，[sandtable_map.json](../../configs/sandtable_map.json) 管节点、官道和水路，[sandtable_rules.json](../../configs/sandtable_rules.json) 管行军、天气、计策与结算，[imperial_rules.json](../../configs/imperial_rules.json) 管皇城赛。 |
| 社交、商业化与运营 80～90 | 02、[08 商业化与活动](08_COMMERCIAL_VIP_AND_LIVEOPS_SPEC.md)、09 | [legion_operations.json](../../configs/legion_operations.json) 管军团与社交，[shops.json](../../configs/shops.json) 管商店货架，[vip_commercial.json](../../configs/vip_commercial.json) 管 VIP 与商品，[liveops_events.json](../../configs/liveops_events.json) 管榜单与投放，[tasks_rewards.json](../../configs/tasks_rewards.json) 管日常、开服目标与成就。[activities.json](../../configs/activities.json) 管条件任务、在线福利、转盘及兑换的周期与条目。 |
| 运营与合服 91～96 | 09、[工程架构](../ARCHITECTURE.md) | [legion_operations.json](../../configs/legion_operations.json) 管合服和赛季运营事件，[account_home.json](../../configs/account_home.json) 管管理角色、发奖、运营回退与埋点。 |

### 养成专表

| 系统 | 维护源 |
| --- | --- |
| 武将本体 | [资质、升星、双将羁绊、突破与重生](../../configs/hero_growth.json) |
| 主公专项 | [十二件装备、军旗与炼魂](../../configs/lord_equipment.json) · [80件神器与80件古物](../../configs/lord_collections.json) |
| 武将灵玉 | [12 种自带灵玉流派、36 阶 360 级属性和逐级消耗](../../configs/gem_catalog.json) |
| 坐骑、珍宝与爵位 | [坐骑名册](../../configs/mount_catalog.json) · [珍宝名册](../../configs/treasure_catalog.json) · [官爵名册](../../configs/nobility_catalog.json) |
| 军师与红颜 | [60 名军师](../../configs/advisors_catalog.json) · [200 人府邸](../../configs/residence_catalog.json) |
| 太学院 | [逐级费用和收益公式](../../configs/academy_rules.json) |

全套源表及其对应专项均可从上面两张表进入。修改数值应定位至对应条目 ID，改编队、日常、商店或养成入口时应同时核对它引用的领域表。

当前共 35 张共享 JSON。专题表通过模块 ID 与成长总表关联。旧名驹、旧珍宝和前 20 级科技的历史值保留作迁移对照。

### 玩家入口与策划口径

养成分为武将 12 项、主公 17 项。原 32 个配置模块各自沿用已有编号。武将六档品质，四种其他具名碎片收藏采用精良、史诗、传说三档。查看收藏时同时展示所需碎片数和当前数量。

### 改表与交付核验

从项目根目录执行。第一条检查域内规则和跨表引用。第二条把通过检查的源表同步到客户端。第三条只读比较两端文件清单及字节。第四条复核源表总索引和文档链接。第五条输出旧有的战力示例模型，参数与完整对战存在差异。

```powershell
python .\sanguo-server\tools\validate_configs.py
python .\sanguo-server\tools\sync_configs_to_unity.py
python .\sanguo-server\tools\sync_configs_to_unity.py --check
python .\sanguo-server\tools\validate_design_index.py
python .\sanguo-server\tools\sim_battle_balance.py
```

同一规则有多个视图时，以持有对应 ID 的配置为发布依据。结算时先确定赛季或关卡版本，奖品按道具 ID 发放，不能依据界面名称匹配。养成、开服活动按自然日推进，固定星期赛程独立计算。赛场资格、榜单末档、同分、重试及重复领奖使用对应玩法专项的口径。


## 二、 106 个模块交付索引（按 9 大类别分列）

### 类别 1：账号、主城与基础底座（8 个）
1. 登录鉴权与小生态滚服选区路由（`01` / `ARCHITECTURE.md`）
2. 创角、主公档案、头像框/称号与改名（`01` / `09`）
3. 主公账号等级与经验阀门（Lv.1~200 硬限武将/装备/兵营，`01` / `06`）
4. 主城 8 大可视化建筑入口导航（`06`）
5. 背包、道具堆叠合成与装备熔炼分解（`01` / `02`）
6. 六大货币（龙璧/元宝/铜钱/社稷币/军功/玉玺币）与体力/军令阀门（`02` / `06`）
7. 新手前 30 分钟强引导 FTUE 与开场彩金吕布试玩战（`06`）
8. 邮件、系统设置、客服与合规防沉迷（`01` / `09`）

### 类别 2：武将与招募专属模块（9 个）
9. **280 独立三国武将全量档案库**（6 档永久品阶、4 阵营各 70 名、43 名特殊尊号，`03` / `generals.json`）
10. 普通招募馆（白 50% / 绿 38% / 蓝 12%，10 抽保底蓝，紫红金 0%，`02` / `gacha_pools.json`）
11. 高级招募馆（绿 35% / 蓝 48.7% / 紫 16% / 垃圾红 0.30% 200 抽保底，彩金 0%，`02` / `gacha_pools.json`）
12. 武将碎片背包与整将合成转换（`02`）
13. 武将三槽技能结构（1 天赋被动 + 1 专属大招 + 1 自由锦囊槽，`03`）
14. 四大兵种循环克制体系（枪 > 骑 > 弓 > 盾 > 枪，`03` / `05`）
15. 武将免费重生、材料返还与自由锦囊卸回（`01` / `07`）
16. 同名武将重复转100片、投入升星及自选冗余碎片炼魂（`02`）
17. 同源独立武将自由同队上阵（如四吕布队）与流派推荐（`03`）

### 类别 3：武将与主公养成（32 个配置模块）

游戏界面归并为 12 项武将养成、17 项主公养成。武将四件套装备、灵玉、个人神器与将印兵符均改为**武将天生自带、消耗道具直接升级进阶、外观随阶演进**；全武将体系仅**自由锦囊（模块 6）**需收集碎片并由玩家自由给武将装卸。[07 养成归属与规则](07_24_GROWTH_MODULES_DETAILED_SPEC.md)

| 总清单编号 | 详细内容 |
| --- | --- |
| 18～23 | 武将等级、神将突破、觉醒、技能升级、天赋、自由锦囊（唯一收集穿戴位） |
| 24～29 | 武将自带四件套强化、精炼升品、洗练、自带灵玉、自带本命神器、自带将印兵符（外观均随阶演进） |
| 30～33 | 主公兵营、特种兵、攻城军械、军阵 |
| 34～37 | 主公坐骑、珍宝、军师与红颜府邸 |
| 38～41 | 主公点将录、全局列传共鸣、官爵、太学院 |
| 97～99 | 武将资质潜力、升星、双将星级羁绊 |
| 100～104 | 主公十二件装备、军旗、炼魂、神器收藏、古物收藏 |

### 类别 4：数值与经济计算中枢模块（10 个，详见 `01` / `02`）
42. 24 项标准战斗属性 `float[24]` / 43. 战前 5 大乘区拍平器 `StatBaker` / 44. 万亿级成长函数与 6 档永久资质引擎 / 45. 万亿级尺度不变伤害与对偶抵消公式 / 46. 战力评估 `CalcUnitPower` / 47. 养成权重与材料消耗公式 / 48. 双招募馆保底防白嫖模型 / 49. 六大货币与每日活跃控产对账 / 50. 动态 NPC 与 4 档 AI 诸侯战力定标 / 51. 自动化数值平衡仿真与 Unity 导表校验链

### 类别 5：战斗系统模块（12 个 = 5 场景 + 7 底层引擎，详见 `05` / `combat_rules.json`）
* **5 大战斗场景**：52.PVE 推图精英日常爬塔 / 53.校场演武 / 54.社稷百城攻防 / 55.九州大逃杀车轮血量继承战 / 56.洛阳皇城破门与守殿战
* **7 大底层引擎**：57.4×3 布阵与 5 套独立镜像编队 / 58.10Hz 权威逻辑与 4 兵种射程移速索敌（枪拦骑/骑切弓） / 59.精确怒气循环与三槽技能调度器 / 60.14 种 Buff/Debuff 状态机互斥与驱散表 / 61.60FPS 插值、千兵视觉死亡映射、GPU 合批与飘字特效限流 / 62.后台静默秒算与战报回放中心 / 63.1x/2x/3x 倍速、跳过解锁与伤害统计面板

### 类别 6：PVE 副本与日常玩法模块（8 个，详见 `06` / `10` / `pve_dungeons.json`）
64. 主线征战（40 章 400 关 + 地形教学） / 65. 主线离线挂机（24h 上限）与快速挂机 / 66. 精英挑战（每章压轴大城 1 个，共 40 个，产指定蓝将碎片，另按概率掉落锻造石、突破丹和锦囊碎片） / 67. **九大日常资源副本 × 12 档难度精确掉落**（原 6 本 + 新增铸魂军营/九鼎古窟/神兵古冢） / 68. 过关斩将 500 层无尽爬塔 / 69. 校场演武异步竞技场 / **105. 魔将讨伐（每日全服伤害榜 Boss，产红颜锦缎/军师兵书与前排专武兵魂）** / **106. 八卦奇门（周常 15 层肉鸽迷宫，280 将车轮验证，产将印/虎符/传说锦囊碎片/研磨砂）**

### 类别 7：核心 PVP / SLG 沙盘争霸模块（10 个，详见 `04` / `09`）
70. 社稷·百城争霸（100 城五档、1 人 1 城、30m 罩、4h 疲惫） / 71. 社稷周榜与防白嫖商店 / 72. 九州大逃杀报名与 4 档 AI 诸侯动态补位 / 73. 180 节点四圈层拓扑、3 队行军耗时粮草与前 48h 流亡重来机制 / 74. 地图 60 队匪贼刷新与每日 20 次计策令上限 / 75. 天时地利四绝计与观星台 24h 预告 + BFS 粮道锚点 / 76. 军团皇城赛排位/淘汰自适应匹配 / 77. 洛阳八强决战双层攻城、45s 复活 CD 与军械修理 / 78. 乙丙级郡王城分级赛场 / 79. 全服皇城冠军竞猜与玉玺商店

### 类别 8：社交、军团与商业化运营模块（11 个，详见 `08` / `09` / `vip_commercial.json`）
80. 小精军团（5~8 人、4h 退团 CD、72h 团长自动弹劾） / 81. 军团签到、科技、Boss 与 **皇城战后 30m 军团拍卖行（90% 元宝全团分红）** / 82. 多频道聊天与 5 类全服跑马灯播报 / 83. 四大实时排行榜 / 84. 充值风云榜（独占 24 彩金、同分先达优先、开服 7 日冲榜） / 85. VIP 1~18 贵族特权完整体系 / 86. 首充三档、双月卡、战令、基金与单连充礼包矩阵 / 87. 开服 7 日狂欢与合服限时活动 / 88. 日常任务、成就与每日活跃 100 分（严控 500 元宝/日） / 89. 客户端事件驱动红点聚合树 / 90. 好友、黑名单与切磋

### 类别 9：服务端运维、合服与 GM 管理后台模块（6 个，详见 `09` / `ARCHITECTURE.md`）
91. Vue3 GM 管理后台 / 92. 配置表热重载与导表流水线 / 93. 运营发奖与 Redis Pub/Sub 公告推送 / 94. 2~4 服平滑合服 SOP（重名后缀改名卡、社稷清城补偿、僵尸死号归档） / 95. 反作弊风控与 SLG 聊天防竞品拉人阴影静默禁言盾 / 96. 核心 BI 商业化埋点与异常监控
