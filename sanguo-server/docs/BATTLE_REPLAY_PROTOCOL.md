# 战斗请求与战报协议

`POST /api/game/v1/battle.simulate` 返回战斗演算和可重放的事件。游戏服在每一场开战前取得一份完整配表快照，从同一版本读取武将、养成、技能、锦囊和场景规则。重载过程中已经开始的战斗继续使用开战版本。

## 名将试算

以下请求可直接用于验证锦囊。去掉攻方的 `stratagem_id` 和 `stratagem_level`，保留种子与双方阵容，即可对比同一赵云空槽和携带《先声夺人》的战报。

```json
{
  "source": "preview",
  "seed": 71,
  "scene_type": "pve_main",
  "attackers": [
    {"unit_id":"a","general_id":3201,"level":30,"row":0,"col":2,"stratagem_id":201,"stratagem_level":10}
  ],
  "defenders": [
    {"unit_id":"d","general_id":3101,"level":30,"row":0,"col":3}
  ]
}
```

试算允许设置武将 ID、等级、阵位、个人技能等级、命名专武等级和已知锦囊。双方各用一至六将，阵位行 0～2、列 0～3；同侧的武将 ID 与阵位分别唯一，整场的方阵实例 ID 也须唯一。试算可对一名将设置 is_commander，旧编队使用默认主将。每将以一星和指定等级起算，旧请求附带的姓名、兵种、兵数、最终属性及阵营伤害倍率均不覆盖服务端计算。缺省 source 仍走名将试算。试算不消耗体力或发放奖励。

## 存档编队

客户端提供游戏会话的 Bearer token 和对手角色 ID。服务端从 Redis 验证当前区服的会话，自行确定攻方角色。在同一 MySQL 只读一致性事务内加载双方当前场景的主公、编队、已拥有武将及个人养成。

```json
{"source":"saved","scene_type":"arena","defender_player_id":10002,"seed":71}
```

数据库连接沿用 MYSQL_DSN、REDIS_ADDR、REDIS_PASS、REDIS_DB 和 SERVER_ID。登录服务应将原区角色 ID 以十进制字符串保存到 `sg:<server_id>:session:<token 的 SHA-256 小写十六进制>` 并设置会话有效期。战斗接口只读取会话。未提供或已失效时返回 HTTP 401，缺少可用编队返回 404，存档服务暂不可用返回 503。可独立运行的名将试算无需启动这两个存档服务。

| 存档来源 | 读取内容 |
| --- | --- |
| players | level、main_stage_id、global_growth。主公 JSON 的字段按 growth.Account。 |
| player_generals | 人物 ID、等级、突破、觉醒、被动、大招、锦囊从既有列读取。星级、潜力、天赋、装备、灵玉、个人神器、将印和精锐等读取 growth_json。 |
| player_formations | 依玩家、区服及场景读取 slots_json。已有数组形态 `[{"row":0,"col":2,"general_cfg_id":3201}]` 可继续读取。 |
| game_servers | 依据区服开放时间和上海自然日得到当前开服日。 |

编队也可保存为对象。slots 数组之外可含 formation_id、treasure_id、treasure_legacy_stars、mount_trait、vanguard_general_id、commander_general_id 和 world。每个槽可含本场使用的 stratagem_id、stratagem_level，以及九州的 carry。存档模式从服务端记录读取地形、天气、伏击/断粮阵营和携带状态，客户端不提交双方养成或战术加成。数据库中保有旧整数组合的角色按现有等级列与默认一星识别。

## 战报与九州续战

响应沿用 `code / msg / server_time / data` 封装。data 包含 source、scene_type、config_version、result_reason 和 final_units。爬塔等子场景保留实际场景名，数据库按基础模式取编队。config_version 是整套源表内容摘要，供复现时匹配开战版本。事件包含 tick、type、actor_id、target_id、damage、heal、rage、remain_hp、skill_label 及需要时的坐标。字段的变化以事件语义读取，伤害记录实际兵损。相同配置、双方快照、环境和种子应产生逐事件相同的输出。

- `winner_side` 的 0 为攻方，1 为守方，−1 为平局。九州双方坚持到第 600 帧时返回 `result_reason: draw_keep_hp`。末帧已经击溃对手时，仍按实际歼灭结算。
- `final_units` 是真实参战方阵的最终状态，例如 `{"unit_id":"a","side":0,"hp":3200,"rage":510}`。分身不占名额。兵力为零同样保留记录，避免下一战误认成满员。
- 下一场九州遭遇沿用同一方阵的 hp 和 rage，作为该槽的 `carry`。提供 carry 时，即使数值为零，也不会重新发放本场的开场怒气。存档战报由沙盘玩法在确认地图行动时接收并保存；单纯重复播放或重复调用此试算接口不会扣减真实兵力。
- 战斗只处理进入交战的地形与武将规则。抢占粮仓、跨格行军扣粮、持城产出与赛季发奖由所属玩法结算。

## 本机验证

从服务端目录运行 `go test -mod=readonly -count=1 ./...`。存档集成用例另需 SANGUO_TEST_MYSQL_DSN 和 SANGUO_TEST_REDIS_ADDR，使用隔离数据库 sanguo_battle_integration_test，先按初始 SQL 建表与初始化测试区服；测试用例不会创建生产账号。该用例会验证会话鉴别、旧数组编队读取、存档养成改变战报，以及更换存档锦囊后的回放差异。
