# 游戏主服客户端 API 手册

版本 `/api/game/v1` · 依据当前游戏主服代码核对 · 2026-12-02

## 客户端接口索引

| # | HTTP / WebSocket | 路径 |
|---:|---|---|
| 1 | POST | [`/api/game/v1/config.generals`](#api-post-api-game-v1-config-generals) |
| 2 | POST | [`/api/game/v1/sheji.cities`](#api-post-api-game-v1-sheji-cities) |
| 3 | POST | [`/api/game/v1/battle.simulate`](#api-post-api-game-v1-battle-simulate) |
| 4 | POST | [`/api/game/v1/client.version`](#api-post-api-game-v1-client-version) |
| 5 | GET | [`/api/game/v1/client.patch/{file}`](#api-get-api-game-v1-client-patch) |
| 6 | POST | [`/api/game/v1/account.servers`](#api-post-api-game-v1-account-servers) |
| 5 | POST | [`/api/game/v1/account.register`](#api-post-api-game-v1-account-register) |
| 6 | POST | [`/api/game/v1/account.password_login`](#api-post-api-game-v1-account-password-login) |
| 7 | POST | [`/api/game/v1/account.login`](#api-post-api-game-v1-account-login) |
| 5 | POST | [`/api/game/v1/account.role.create`](#api-post-api-game-v1-account-role-create) |
| 6 | POST | [`/api/game/v1/account.role.select`](#api-post-api-game-v1-account-role-select) |
| 7 | POST | [`/api/game/v1/account.status`](#api-post-api-game-v1-account-status) |
| 8 | POST | [`/api/game/v1/account.stamina.meal`](#api-post-api-game-v1-account-stamina-meal) |
| 9 | POST | [`/api/game/v1/account.stamina.buy`](#api-post-api-game-v1-account-stamina-buy) |
| 10 | POST | [`/api/game/v1/account.tutorial.skip`](#api-post-api-game-v1-account-tutorial-skip) |
| 11 | POST | [`/api/game/v1/account.opening_offer.ack`](#api-post-api-game-v1-account-opening-offer-ack) |
| 12 | POST | [`/api/game/v1/inventory.list`](#api-post-api-game-v1-inventory-list) |
| 13 | POST | [`/api/game/v1/inventory.open`](#api-post-api-game-v1-inventory-open) |
| 14 | POST | [`/api/game/v1/inventory.exchange`](#api-post-api-game-v1-inventory-exchange) |
| 15 | POST | [`/api/game/v1/inventory.claim_overflow`](#api-post-api-game-v1-inventory-claim-overflow) |
| 15a | POST | [`/api/game/v1/inventory.salvage`](#api-post-api-game-v1-inventory-salvage) |
| 16 | POST | [`/api/game/v1/recruit.draw`](#api-post-api-game-v1-recruit-draw) |
| 17 | POST | [`/api/game/v1/recruit.synthesize`](#api-post-api-game-v1-recruit-synthesize) |
| 18 | POST | [`/api/game/v1/mail.list`](#api-post-api-game-v1-mail-list) |
| 19 | POST | [`/api/game/v1/mail.claim`](#api-post-api-game-v1-mail-claim) |
| 20 | POST | [`/api/game/v1/growth.status`](#api-post-api-game-v1-growth-status) |
| 21 | POST | [`/api/game/v1/growth.items`](#api-post-api-game-v1-growth-items) |
| 22 | POST | [`/api/game/v1/growth.apply`](#api-post-api-game-v1-growth-apply) |
| 23 | POST | [`/api/game/v1/growth.rebirthPreview`](#api-post-api-game-v1-growth-rebirthpreview) |
| 24 | POST | [`/api/game/v1/formation.list`](#api-post-api-game-v1-formation-list) |
| 25 | POST | [`/api/game/v1/formation.owned`](#api-post-api-game-v1-formation-owned) |
| 26 | POST | [`/api/game/v1/formation.save`](#api-post-api-game-v1-formation-save) |
| 27 | POST | [`/api/game/v1/formation.defense.publish`](#api-post-api-game-v1-formation-defense-publish) |
| 28 | POST | [`/api/game/v1/formation.defense.get`](#api-post-api-game-v1-formation-defense-get) |
| 29 | POST | [`/api/game/v1/pve.command`](#api-post-api-game-v1-pve-command) |
| 30 | POST | [`/api/game/v1/arena.status`](#api-post-api-game-v1-arena-status) |
| 31 | POST | [`/api/game/v1/arena.enter`](#api-post-api-game-v1-arena-enter) |
| 32 | POST | [`/api/game/v1/arena.refresh`](#api-post-api-game-v1-arena-refresh) |
| 33 | POST | [`/api/game/v1/arena.challenge`](#api-post-api-game-v1-arena-challenge) |
| 34 | POST | [`/api/game/v1/arena.practice`](#api-post-api-game-v1-arena-practice) |
| 34a | POST | [`/api/game/v1/arena.spar`](#api-post-api-game-v1-arena-spar) |
| 35 | POST | [`/api/game/v1/sheji.command`](#api-post-api-game-v1-sheji-command) |
| 36 | POST | [`/api/game/v1/sandtable.command`](#api-post-api-game-v1-sandtable-command) |
| 37 | POST | [`/api/game/v1/imperial.command`](#api-post-api-game-v1-imperial-command) |
| 38 | POST | [`/api/game/v1/liveops.commercial`](#api-post-api-game-v1-liveops-commercial) |
| 39 | POST | [`/api/game/v1/liveops.chat`](#api-post-api-game-v1-liveops-chat) |
| 40 | GET · WebSocket | [`/api/game/v1/liveops.stream`](#api-get-api-game-v1-liveops-stream) |
| 41 | POST | [`/api/game/v1/liveops.tasks.status`](#api-post-api-game-v1-liveops-tasks-status) |
| 42 | POST | [`/api/game/v1/liveops.tasks.claim`](#api-post-api-game-v1-liveops-tasks-claim) |
| 43 | POST | [`/api/game/v1/liveops.redpoints.status`](#api-post-api-game-v1-liveops-redpoints-status) |
| 44 | POST | [`/api/game/v1/activity.command`](#api-post-api-game-v1-activity-command) |

服务端签名和运维入口见 [签名入口](#server-signed-routes) 与 [运维探针](#api-get-healthz)。

## 通用协议

本手册以 `cmd/gameserver` 实际装配为准。客户端接入包括 HTTP JSON 和 WebSocket。支付通知、人工聊天审核使用服务端签名。健康与就绪探针供运维调用。

- 正式入口走 HTTPS 与 WSS，地址由部署环境提供。普通 POST 使用 `Content-Type: application/json`。接口章节的成功示例展示外层信封中的 `data`。
- 登录、创角、选角使用渠道凭证。选角返回的角色令牌通过 `Authorization: Bearer <token>` 发送，包括 WSS 握手。角色、区服和资产归属由服务端从令牌解析。带角色鉴权的请求不在请求体中额外附加角色 ID，除非条目列明该字段用于指定目标。
- 角色动作的幂等键由各接口的 `request_id` 承载。同一逻辑操作的超时重试使用原请求参数和原请求号。新操作创建新的请求号。接口支持 `version` 或 `expected_version` 时，使用此前读取的对应对象版本。
- `integer` 表示 JSON 数字。字段明确标为“整数字符串”时传十进制字符串。多个域存在不同编码，按各路由实际类型读写。C# 的雪花 ID、战力、货币、伤害及毫秒时间戳使用 `long` 或显式转换器。时间字符串按带时区 ISO 8601 解析，业务日切换按 `Asia/Shanghai`。
- 表中的可选响应字段可被省略。Go 底层部分列表在缺省时可能返回 `null`。客户端应兼容空列表与 `null`。各动作未列出的业务字段由服务端忽略或拒绝，调用端发送最小字段集合。

HTTP 成功信封示例

```json
{"code":0,"msg":"ok","server_time":1796180000000,"data":{"ready":true}}
```

HTTP 错误信封示例

```json
{"code":40101,"msg":"需要有效游戏会话","server_time":1796180000000}
```

| HTTP | 业务码 | 触发条件 |
|---|---:|---|
| 200 | 0 | 成功。响应包含 `data` 时用各条目的结构解析。 |
| 400 | 40001 | 普通 JSON 解码失败，常见包括非法 JSON、多段 JSON、未知字段、错误 JSON 类型或空请求。使用通用解码器的接口要求单个对象，并拒绝未知字段。 |
| 413 | 41301 | 使用通用解码器的请求超过 64 KiB 且触发读取上限。 |
| 401 | 40101 | 角色令牌缺失、无效或过期。以下各端点列出的鉴权业务码属于域内错误。 |
| 409 | 40902 | 合服窗口暂停该玩法。 |
| 503 | 50301 | 会话或区服状态服务临时不可用。 |
| 404 / 405 | 无信封 | 路径不匹配或请求方法不匹配时，由 HTTP 路由器直接处理。 |

## 静态配置与战斗预演

<a id="api-post-api-game-v1-config-generals"></a>

### POST /api/game/v1/config.generals

公开接口。直接返回武将基础配置映射，键为配置 ID 的十进制字符串。请求体可省略，也可发送空对象。

```json
{}
```

成功 `data` 示例节选。真实响应包含整份名册。

```json
{
  "1101": {
    "id": 1101, "name": "偏将·李典", "faction": "wei", "quality": "white",
    "quality_label": "偏将", "aptitude": 6, "prefix": "偏将·",
    "is_special_name": false, "can_upgrade_quality": false,
    "obtain_channel": "normal_recruit", "troop": "spear", "max_level": 200,
    "max_cultivation": 15, "base_quality_mul": 0.35, "max_cultivation_mul": 1.4,
    "base_hp": 735, "base_atk": 143, "base_def": 70, "base_spd": 110,
    "passive_name": "守土护军", "ult_name": "长枪直刺",
    "ult_ratio_lv1": 1.25, "ult_ratio_max": 1.55, "weapon_name": ""
  }
}
```

`id/aptitude/max_level/max_cultivation` 是整数，其他属性值和倍率是数字。`faction` 为 `wei|shu|wu|qun`，`quality` 为 `white|green|blue|purple|red|gold`，`troop` 为 `spear|cav|archer|shield`，`obtain_channel` 为 `normal_recruit|advanced_recruit|recharge_rank`。本路由无专属业务错误码。

<a id="api-post-api-game-v1-sheji-cities"></a>

### POST /api/game/v1/sheji.cities

公开接口。返回社稷按档位组织的静态配置。实际占领、护罩、挑战和回执由 `sheji.command` 提供。请求体可省略，也可发送空对象。

```json
{}
```

成功 `data` 示例节选

```json
{
  "server_id": 1001, "max_city_per_uid": 1, "shield_minutes": 30, "fatigue_hours": 4,
  "tiers": [
    {
      "tier": "mythic", "count": 3, "id_start": 1, "id_end": 3, "npc_power_ratio": 7.5,
      "resource_per_hour": 300000, "score_per_hour": 100, "shield_minutes": 30,
      "fatigue_enabled": true, "fatigue_start_hours": 4,
      "fatigue_def_drop_per_hour": 0.04, "fatigue_def_drop_cap": 0.48
    }
  ]
}
```

`tiers[].tier` 为 `mythic|legend|epic|rare|normal`。名额、编号段、每小时产量和时间阈值为整数，战力和疲惫比例为数字。此路由无专属业务错误码。

<a id="api-post-api-game-v1-battle-simulate"></a>

### POST /api/game/v1/battle.simulate

战斗预演。默认 `source:"preview"` 使用请求中的武将配置，无需登录。用 `source:"saved"` 读取角色已有编队时须使用角色令牌。成功只返回模拟战报，真实挑战、扣费与奖励通过玩法入口办理。

预演请求

```json
{
  "source": "preview", "seed": 42, "scene_type": "pve",
  "attackers": [{"unit_id":"a","general_id":1101,"row":1,"col":3,"level":1}],
  "defenders": [{"unit_id":"d","general_id":1201,"row":1,"col":3,"level":1}]
}
```

存档预演请求

```json
{"source":"saved","seed":42,"scene_type":"arena","defender_player_id":123456789}
```

| 字段 | 类型与约束 |
|---|---|
| `source` | 字符串，`preview` 或 `saved`。默认 `preview`。 |
| `seed` | int64 JSON 数字，回放种子。 |
| `scene_type` | 字符串，空值作为 `pve`。支持 `pve/pve_main/pve_elite/pve_daily/pve_tower/arena/sheji/sheji_city/sandtable/imperial`。 |
| `defender_player_id` | int64 JSON 数字。仅 `saved` 可填且须为正。 |
| `attackers/defenders` | 仅 `preview` 提供。每方 1～6 个输入单位，见表下方。 |
| `terrain` | 仅预演可指定。空值或 `plain/forest/pass/city/depot/river/night/fire/water/flood/bandit/supply_node/gate`。 |
| `weather` | 仅预演可指定。空值或 `clear/southeast_wind/wind/rain/fog/night`。 |
| `ambush_side/supply_cut_side` | 预演可选，阵营 0 或 1。 |
| `tactic_buff_side0/tactic_buff_side1` | 请求结构可识别的旧数字字段，预演演算以服务端和其他有效场景字段为准。存档请求要求为零或省略。 |

输入单位使用 `unit_id:string`、`general_id:integer`、`row:integer(0–2)`、`col:integer(0–3)`。可附 `level`、`stratagem_id`、`passive_level`、`ult_level`、`stratagem_level`、`weapon_rank` 和 `is_commander`。单位 ID 跨双方唯一，单侧最多一名主将。可选 `carry:{"hp":1000,"rage":30}` 仅限九州沙盘场景。兵力、属性、兵种和阵营由服务端根据武将配置与阵位计算。

成功 `data` 采用 [BattleReplay](#battle-replay) 根字段，加上 `scene_type/source/config_version` 三个字符串。

```json
{
  "seed":42,"tick_rate_hz":10,"winner_side":0,"total_ticks":100,"result_reason":"elimination",
  "events":[{"tick":100,"type":"hit","actor_id":"a","target_id":"d","damage":30,"remain_hp":0}],
  "final_units":[{"unit_id":"a","side":0,"hp":580,"rage":12},{"unit_id":"d","side":1,"hp":0,"rage":0}],
  "scene_type":"pve","source":"preview","config_version":"fixture-version"
}
```

| HTTP | 业务码 | 含义 |
|---|---:|---|
| 400 | 40001 | 请求格式无效、多段数据或超过此入口 128 KiB 读取上限。 |
| 400 | 40002 | 未知场景、来源，或预演单位、阵型参数无效。 |
| 400 | 40003 | 存档来源混用了预演参数，或缺少有效的对手角色 ID。 |
| 401 | 40101 | 存档会话缺失或失效。 |
| 404 | 40401 | 找不到可用的场景编队。 |
| 409 | 40901 | 编队配置版本已更新。 |
| 422 | 42201 | 烘焙、武将、锦囊、战场环境或继承兵力校验失败。 |
| 503 | 50301 | 角色存档依赖未就绪或读取失败。 |

<a id="battle-replay"></a>

## 战报共用类型

| BattleReplay 字段 | JSON 类型与说明 |
|---|---|
| `seed` | int64 数字。复现演算的种子。 |
| `tick_rate_hz` / `total_ticks` | 整数。帧率和总帧数。客户端以返回帧率将 tick 换算成时间。 |
| `winner_side` | 整数，0 为进攻方，1 为防守方。沙盘平局为 -1。伤害挑战以玩法结算数据为准。 |
| `result_reason` | 字符串，包括 `elimination`、`timeout_defender`、`draw_keep_hp`、`damage_trial_end`。 |
| `events` | `ReplayEvent[]`，以返回顺序回放同帧事件。 |
| `final_units` | `UnitResult[]`。每个对象有 `unit_id:string`、`side:integer`、`hp:int64`、`rage:number`。 |

`ReplayEvent` 必有 `tick:integer`、`type:string`、`actor_id:string`、`remain_hp:int64`。按事件可出现 `target_id:string`、`skill_label:string`、`damage/heal:int64`、`x/y/rage:number`、`crit/dodged/blocked:boolean`。客户端允许出现新的事件类型，未识别的事件可跳过其动画。伤害可能附在普攻、技能或持续状态事件上，按事件中的 `damage` 和 `remain_hp` 处理。

部分编队快照返回 `SquadUnit`。字段为 `unit_id/name/troop:string`、`general_id/side/row/col/level/soldier_count/stratagem_id:integer`、`stats:number[24]`，可选 `passive_level/ult_level/stratagem_level/weapon_rank:integer`、`is_commander:boolean` 和 `carry:{hp:int64,rage:number}`。固定数组下标从 0 开始。

| 下标 | 属性顺序 |
|---|---|
| 0–3 | HP、ATK、DEF、SPD |
| 4–9 | 暴击率、暴伤、破甲、命中、吸血、效果命中 |
| 10–15 | 抗暴、暴伤减免、破甲抵抗、闪避、格挡、控制抵抗 |
| 16–23 | 终伤加成、终伤减免、技伤加成、技伤减免、初始怒气、治疗加成、兵种统率、计策威力 |

## 账号与主城

区服入口属于公网游戏主服。前三个接口接受渠道票据 `credential`，玩家以角色 `token` 调用其余接口。区服与角色的标识在本组使用 JSON 整数。`origin_server_id` 是永久原区，`server_id` 是当前逻辑服，合服后可以不同。雪花整数须用能保留 `int64` 精度的 JSON 解析器。

| 类型 | 字段 |
| --- | --- |
| 区服 | `server_id` int64、`name` string、`status` int（1 开放、2 维护、3 已合服、4 推荐）、`opened_at` RFC 3339、`target_server_id` int64（有目标服时返回） |
| 角色卡 | `server_id`、`origin_server_id`、`role_id` int64，`nickname`、`avatar` string，`level` int，`archived` bool（仅冷档为真时返回） |
| 账号变更结果 | `level`、`main_clears`、`stamina_buys` int，`account_exp`、`stamina` int64 |
| 餐点 | `meal` int（1 午餐、2 晚餐、3 夜宵），`starts_at`、`ends_at` RFC 3339，`quantity` int64，`claimed`、`available` bool |
| 主城建筑 | `id`、`name` string，`unlocked` bool，`destinations` 数组；目的地含 `id` string、`unlocked` bool |

本组业务错误 `400/1101` 参数，`401/1102` 票据，`403/1103` 渠道资格，`404/1104` 区服或角色不存在，`503/1105` 维护，`409/1106` 区服已有角色或昵称占用，`409/1107` 请求冲突，`409/1108` 当前不可操作，`409/1109` 引导未满足，`409/1110` 余额不足，`409/1111` 资产上限，`500/1199` 服务异常。下文错误列出业务常见路径，统一协议错误和鉴权见文档开头。账号写操作 `request_id` 为 1–64 字节，仅接受英数与 `-_./:`。

<a id="api-post-api-game-v1-account-login"></a>

### POST /api/game/v1/account.login

公开入口。必填 `credential` string，来自渠道签发，实际格式 `ch1.<payload>.<signature>`。成功返回 `servers` 区服数组与 `roles` 角色卡数组。读取账号原区的角色列表，可包含冷档卡片。

```json
{"credential":"ch1.<payload>.<signature>"}
```

```json
{"servers":[{"server_id":1001,"name":"一区","status":1,"opened_at":"2026-12-02T00:00:00Z"}],"roles":[]}
```

错误 `401/1102`、`403/1103`、`500/1199`。

<a id="api-post-api-game-v1-account-role-create"></a>

### POST /api/game/v1/account.role.create

公开入口。必填 `credential`、`nickname`、`request_id` string 和 `origin_server_id` 正整数。昵称去首尾空白并做规范化比对，2–12 字符，同逻辑服唯一。每账号每原区一角，既有角色且规范化昵称相同会返回原卡，合服跳转的原区不能创建新角色。

```json
{"credential":"ch1.<payload>.<signature>","origin_server_id":1001,"nickname":"清风","request_id":"create-01"}
```

```json
{"server_id":1001,"origin_server_id":1001,"role_id":701234567890123456,"nickname":"清风","avatar":"officer","level":1}
```

错误 `400/1101`、`401/1102`、`403/1103`、`404/1104`、`503/1105`、`409/1106`、`409/1107`、`409/1108`、`409/1111`、`500/1199`。

<a id="api-post-api-game-v1-account-role-select"></a>

### POST /api/game/v1/account.role.select

公开入口。必填 `credential` string 和 `origin_server_id` 正整数。按原区选取账号角色，解析合服路由并在需要时恢复冷档。返回 `role` 角色卡、`token` 角色会话串、`expires_at` RFC 3339；后续把完整 `token` 放在 `Authorization: Bearer ...`。

```json
{"credential":"ch1.<payload>.<signature>","origin_server_id":1001}
```

```json
{"role":{"server_id":1001,"origin_server_id":1001,"role_id":701234567890123456,"nickname":"清风","avatar":"officer","level":1},"token":"gs1.<opaque-token>","expires_at":"2026-12-02T13:00:00Z"}
```

错误 `400/1101`、`401/1102`、`403/1103`、`404/1104`、`503/1105`、`409/1108`、`500/1199`。

<a id="api-post-api-game-v1-account-status"></a>

### POST /api/game/v1/account.status

已选角色。请求 `{}`，处理器不读取业务字段。返回平铺角色卡，另有 `account_exp`、`stamina`、`stamina_cap` int64，`main_clears`、`vip_level`、`stamina_buys`、`stamina_buy_limit` int，`opening_offer` bool，`meals` 餐点数组、`home` 主城建筑数组、`tutorial` 对象。`next_level_at` int64、`next_stamina_at` RFC 3339、`next_stamina_buy_gold` int64 在存在下一档或恢复计划时返回。`tutorial.available` bool，未完成时 `tutorial.step` 为 `trial`、`first_draw`、`deploy`、`ten_draw`、`terrain`、`home`、`city` 之一。主城数据由服务端配置与状态派生。读取会同步自然体力和业务日状态。

```json
{}
```

```json
{"server_id":1001,"origin_server_id":1001,"role_id":701234567890123456,"nickname":"清风","avatar":"officer","level":1,"account_exp":0,"next_level_at":145,"main_clears":0,"vip_level":0,"stamina":120,"stamina_cap":120,"stamina_buys":0,"stamina_buy_limit":2,"next_stamina_buy_gold":50,"meals":[{"meal":1,"starts_at":"2026-12-02T04:00:00Z","ends_at":"2026-12-02T06:00:00Z","quantity":60,"claimed":false,"available":true},{"meal":2,"starts_at":"2026-12-02T10:00:00Z","ends_at":"2026-12-02T12:00:00Z","quantity":60,"claimed":false,"available":false},{"meal":3,"starts_at":"2026-12-02T13:00:00Z","ends_at":"2026-12-02T15:00:00Z","quantity":60,"claimed":false,"available":false}],"tutorial":{"step":"trial","available":true},"home":[{"id":"recruit","name":"招贤馆","unlocked":true,"destinations":[{"id":"normal_recruit","unlocked":true},{"id":"advanced_recruit","unlocked":false}]}],"opening_offer":false}
```

上例 `home` 仅展示一个建筑条目。错误 `404/1104`、`409/1111`、`500/1199`。

<a id="api-post-api-game-v1-account-stamina-meal"></a>

### POST /api/game/v1/account.stamina.meal

必填 `request_id` string 和 `meal` 整数。可领窗口为上海时间 12:00–14:00、18:00–20:00、21:00–23:00，结束时刻不包含。每档每天一次，当前配置发放 60 体力，可超过自然恢复上限。相同请求重放原账号变更结果。

```json
{"request_id":"meal-01","meal":1}
```

```json
{"level":1,"account_exp":0,"main_clears":0,"stamina":180,"stamina_buys":0}
```

错误 `400/1101`、`404/1104`、`409/1107`、`409/1108`、`409/1111`、`500/1199`。

<a id="api-post-api-game-v1-account-stamina-buy"></a>

### POST /api/game/v1/account.stamina.buy

必填 `request_id` string。每次购买当前配置的 120 体力，元宝价格与每日购买上限由 `account.status` 给出。客户端确认后提交展示的 `expected_gold`。价格变化返回 `409/1114`，这次请求不扣元宝或购买次数。已有客户端省略 `expected_gold` 时按当前配置成交。成功返回账号变更结果，重放同一请求号须使用相同报价。

```json
{"request_id":"stamina-buy-01","expected_gold":50}
```

```json
{"level":1,"account_exp":0,"main_clears":0,"stamina":240,"stamina_buys":1}
```

错误 `400/1101`、`404/1104`、`409/1107`、`409/1108`、`409/1110`、`409/1111`、`500/1199`。

<a id="api-post-api-game-v1-account-tutorial-skip"></a>

### POST /api/game/v1/account.tutorial.skip

必填 `request_id` string。完成并持久化试演引导步骤。已经完成后使用新请求号会返回引导错误，原请求号可重放原账号变更结果。

```json
{"request_id":"tutorial-skip-01"}
```

```json
{"level":1,"account_exp":0,"main_clears":0,"stamina":120,"stamina_buys":0}
```

错误 `400/1101`、`404/1104`、`409/1107`、`409/1109`、`500/1199`。

<a id="api-post-api-game-v1-account-opening-offer-ack"></a>

### POST /api/game/v1/account.opening_offer.ack

必填 `request_id` string。展示开服推荐后回执，服务端重新校验开服日及展示门槛。成功返回账号变更结果。

```json
{"request_id":"offer-ack-01"}
```

```json
{"level":18,"account_exp":41458,"main_clears":15,"stamina":100,"stamina_buys":0}
```

错误 `400/1101`、`404/1104`、`409/1107`、`409/1108`、`500/1199`。

## 背包

背包处理器收到缺少角色上下文的请求时返回 HTTP 401、业务码 `40141`。常规主服调用先经过通用鉴权。

资产行 `Balance` / `Delta` 含 `item_id` string、`quantity` int64，变更语境下负值表示扣减。背包写请求号 1–64 字节，仅接受英数与 `-_:.`，同一角色同号同参重放。业务错误 `400/40041` 参数，`404/40441` 记录不存在或过期，`409/40941` 余额不足，`409/40942` 数量或堆叠上限，`409/40943` 请求或对象状态冲突，`503/50341` 功能不可用，`500/50041` 背包异常。

<a id="api-post-api-game-v1-inventory-list"></a>

### POST /api/game/v1/inventory.list

可选 `overflow_after_id` 十进制 int64 字符串，缺省 `"0"`。`balances` 每次返回钱包和堆叠资产数组；固定钱包包括 `dragon_jade`、`gold`、`copper`、`sheji_coins`、`sandtable_merit`、`imperial_seal`、`stamina`。仅对 `overflow_mail` 分页，按 `parcel_id` 正序每页 50 个有效包裹。包裹含余额字段及 `parcel_id` 十进制字符串、`expires_at` RFC 3339。还有下一页时返回 `next_overflow` 字符串。

```json
{}
```

```json
{"balances":[{"item_id":"dragon_jade","quantity":0},{"item_id":"gold","quantity":0},{"item_id":"copper","quantity":15000},{"item_id":"sheji_coins","quantity":0},{"item_id":"sandtable_merit","quantity":0},{"item_id":"imperial_seal","quantity":0},{"item_id":"stamina","quantity":120},{"item_id":"expbook","quantity":6000}],"overflow_mail":[]}
```

错误 `400/40041`、`404/40441`、`500/50041`。

<a id="api-post-api-game-v1-inventory-open"></a>

### POST /api/game/v1/inventory.open

必填 `request_id`、`item_id` string 和 `quantity` 正 int64。可选 `choice` string，普通 `bundle` 留空，`select_one` 选表内合法目标，`general_star_select` 须 `quantity:1` 并选符合品阶的 `general_<配置ID>`，`stratagem_select` 选池内 `stratagem_<配置ID>`。成功后刷新背包查数量。

```json
{"request_id":"open-01","item_id":"copper_chest","quantity":1}
```

```json
{"code":0,"msg":"ok","server_time":1796190000000}
```

成功信封省略 `data`。错误 `400/40041`、`404/40441`、`409/40941`、`409/40942`、`409/40943`、`503/50341`、`500/50041`。

<a id="api-post-api-game-v1-inventory-exchange"></a>

### POST /api/game/v1/inventory.exchange

必填 `request_id`、`from`、`to` string 和 `quantity` 正 int64。`quantity` 是兑换次数，乘以 `economy.json` 的每次费用和收益。当前货币通兑配置为 `dragon_jade` → `gold`，1:1。

```json
{"request_id":"exchange-01","from":"dragon_jade","to":"gold","quantity":1}
```

```json
{"code":0,"msg":"ok","server_time":1796190000000}
```

成功信封省略 `data`。错误 `400/40041`、`404/40441`、`409/40941`、`409/40942`、`409/40943`、`500/50041`。

<a id="api-post-api-game-v1-inventory-claim-overflow"></a>

### POST /api/game/v1/inventory.claim_overflow

必填 `request_id` string、`parcel_id` 正十进制 int64 字符串。将余额移入背包，容量只能接收部分时保留剩余包裹，容量无剩余时失败。处理成功后刷新 `inventory.list`。

```json
{"request_id":"overflow-01","parcel_id":"701234567890123458"}
```

```json
{"code":0,"msg":"ok","server_time":1796190000000}
```

成功信封省略 `data`。错误 `400/40041`、`404/40441`、`409/40942`、`409/40943`、`500/50041`。

<a id="api-post-api-game-v1-inventory-salvage"></a>

### POST /api/game/v1/inventory.salvage

使用角色 Bearer 会话。必填 `request_id`、`item_id` string 和 `quantity` 正 int64。由客户端展示材料预览和装备数量，玩家确认后提交。服务端读取 `items.json`，扣除背包内的装备模板并按 `equipment_salvage` 中该品质的配方增加材料。每件紫品装备产出 6 个 `refine_iron`，每件橙品装备产出 16 个。支持配置了配方的装备模板，武将自带装备走养成系统。

```json
{"request_id":"salvage-01","item_id":"purple_equip_weapon","quantity":1}
```

```json
{"code":0,"msg":"ok","server_time":1796190000000}
```

成功信封省略 `data`，客户端刷新 `inventory.list`。材料超过上限时整批回滚，保留装备和重试机会。同号同参重放结果，修改参数须使用新请求号。错误 `400/40041`、`404/40441`、`409/40941`、`409/40942`、`409/40943`、`500/50041`。

## 招募

招募写请求号 1–64 字节。同角色同号同参重放回执，抽卡与合成共用公共请求号空间。`general_id` 为武将配置整数，由 `formation.owned` 获取上阵实例 ID。

<a id="api-post-api-game-v1-recruit-status"></a>

### POST /api/game/v1/recruit.status

使用角色会话，请求 `{}`。`business_day` 是上海自然日整数 `YYYYMMDD`。`halls` 固定按普通、高级排列，每项含 `hall_id` 与整数保底计数 `pity.blue`、`pity.purple`、`pity.red`。保底按原区角色读取，高级馆首次抽卡尚未保存时会显示计入的合法旧硬保底。

`normal_copper` 返回配置的普通馆铜钱抽取日上限 `daily_limit` 和当天剩余次数 `remaining`。跨日显示新额度，读取时不写池状态。`tutorials.free_first_single` 和 `tutorials.first_guided_ten` 各自表示对应教学的服务端前置已满足、尚未领取且已有足够令牌。读取不扣资产，也不创建招募回执。

```json
{"business_day":20261204,"halls":[{"hall_id":"normal_recruit","pity":{"blue":0,"purple":0,"red":0}},{"hall_id":"advanced_recruit","pity":{"blue":0,"purple":0,"red":0}}],"normal_copper":{"daily_limit":10,"remaining":10},"tutorials":{"free_first_single":false,"first_guided_ten":false}}
```

公共鉴权与 JSON 错误见文档开头，招募状态异常返回 `500/50001`。

<a id="api-post-api-game-v1-recruit-draw"></a>

### POST /api/game/v1/recruit.draw

必填 `request_id` string，`hall_id` 为 `normal_recruit` 或 `advanced_recruit`，`draw_count` int 只能 `1` 或 `10`，`payment_method` 和可选 `tutorial_trigger` 见下表。`cost` 返回 `asset` string、`amount` int64，免费路径可返回空资产与 0。`pity` 为 `blue`、`purple`、`red` 整数计数，`results[]` 为 `general_id` int、`quality`（`white`、`green`、`blue`、`purple`、`red`、`gold` 编码，实际出品由馆配表限定）、`new` bool、可选 `star` int 和 `shards` int64。

| `hall_id` | `payment_method` | `draw_count` | `tutorial_trigger` |
| --- | --- | --- | --- |
| `normal_recruit` | `token`、`copper` | 1 或 10 | 省略 |
| `advanced_recruit` | `token`、`gold` | 1 或 10 | 省略 |
| `normal_recruit` | `free` | 1 | `free_first_single` |
| `normal_recruit` | `token` | 10 | `first_guided_ten` |

```json
{"request_id":"draw-first","hall_id":"normal_recruit","draw_count":1,"payment_method":"free","tutorial_trigger":"free_first_single"}
```

```json
{"request_id":"draw-first","hall_id":"normal_recruit","tutorial_trigger":"free_first_single","cost":{"asset":"","amount":0},"pity":{"blue":0,"purple":0,"red":0},"results":[{"general_id":3401,"quality":"blue","new":true,"star":1,"shards":0}]}
```

错误 `400/41001` 参数、`409/41002` 请求号冲突、`409/41003` 铜钱日限、`409/41004` 引导未满足、`409/41006` 余额不足、`500/50001` 服务异常。

<a id="api-post-api-game-v1-recruit-synthesize"></a>

### POST /api/game/v1/recruit.synthesize

必填 `request_id` string、`general_id` 正配置整数。扣除该将碎片并获得本体。返回 `request_id` string、`general_id`、`star` int、`shards` int64（本次碎片变动，合成为负数）。

```json
{"request_id":"synth-01","general_id":3401}
```

```json
{"request_id":"synth-01","general_id":3401,"star":1,"shards":-100}
```

错误 `400/41001` 参数、`409/41002` 请求号冲突、`409/41005` 已拥有、`409/41006` 碎片不足、`500/50001` 服务异常。

## 邮箱

邮件实体含 `mail_id` 十进制 int64 字符串、`subject` string、`grants` 资产行数组、`created_at` RFC 3339，可选 `claimed_at` 和 `expires_at`（均为 RFC 3339），以及可选 `ranked` bool 和 `category` string。`ranked` 为真表示排名邮件。`category` 为 `system`、`rank_reward`、`purchase`、`social` 或 `merge`。来源无法确认的历史邮件省略 `category`，未设置期限的历史邮件省略 `expires_at`。通知可以没有资产。普通邮箱和背包溢出包裹是独立入口。

新邮件按 `account_home.json` 从发件时起保留 30 天。支付与合服的待领取附件持续保留，待领期间省略 `expires_at`，成功领取后恢复原有期限。背包容量不足时，支付、合服和未设置期限的历史邮件的附件整批保留，清出空间后可再次领取。

<a id="api-post-api-game-v1-mail-list"></a>

### POST /api/game/v1/mail.list

可选 `before` 正十进制 int64 字符串，缺省或空字符串返回最新一页。`letters` 是可见邮件数组，包含仍在保留期内的已领奖邮件，按 ID 倒序，每页最多 40 封。还有下一页时返回 `next` string，原样传入下次 `before`。超过期限的邮件不进入列表和未读计数，待领取的支付与合服附件仍可访问。

```json
{}
```

```json
{"letters":[{"mail_id":"701234567890123459","subject":"每日排名奖励","grants":[{"item_id":"gold","quantity":50}],"created_at":"2026-12-02T10:00:00Z","expires_at":"2027-01-01T10:00:00Z","category":"rank_reward","ranked":true}]}
```

错误 `400/44001` 游标无效、`500/54999` 服务异常。

<a id="api-post-api-game-v1-mail-claim"></a>

### POST /api/game/v1/mail.claim

必填 `mail_id` 正十进制 int64 字符串。按角色与邮件 ID 幂等，可见期内重复请求返回原已确认邮件。过期后仍保留原领取记录。确认通知没有账本奖励。成功结果为单个邮件实体。

```json
{"mail_id":"701234567890123459"}
```

```json
{"mail_id":"701234567890123459","subject":"每日排名奖励","grants":[{"item_id":"gold","quantity":50}],"created_at":"2026-12-02T10:00:00Z","claimed_at":"2026-12-02T10:05:00Z","expires_at":"2027-01-01T10:00:00Z","category":"rank_reward","ranked":true}
```

错误 `400/44001` 参数，`404/44004` 邮件已过期或邮件、角色不可访问，`409/44009` 邮件状态冲突，`409/44010` 背包容量不足且邮件奖励仍保留，`500/54999` 服务或发奖错误。

## 养成

养成业务错误 `400/42001` 参数，`409/42002` 门槛未达，`409/40929` 历史养成投入待核验，`409/42003` 请求或目标状态冲突，`409/42004` 版本变化，`404/42005` 角色、武将或实体不存在，`409/42006` 货币或道具不足，`500/50001` 服务异常。`general_id` 为配置整数，`instance_id`、`unit_id`、`detached_instances[]` 和 `new_instances[]` 为字符串，养成版本 `version` 为 JSON int64。

以下类型中以 `?` 标记可省略字段，地图键在 JSON 中均为字符串，包括数值 ID 对应的键。

| 类型 | 字段 |
| --- | --- |
| `GrowthState` | `account` 账号养成，`hero?`、`target_hero?` 武将养成，`ranks` string→int，`numbers` string→int64，`pending_affixes` string→词条数组，`academy_projects` string→太学院项目，`items` string→养成实物，`residence?` 府邸进度 |
| 账号养成 | `level` int。可选整数 `vip`、`server_day`、`cleared_stage`、`mount_rank`、`treasure_rank`、`nobility_rank`、`advisor_id`、`advisor_rank`、`banner_stars`、`soul_level`。可选数组 `titles`/`treasures`/`honors` string[]、`mounts` int[]。可选地图 `barracks`、`elite_ranks`、`siege`、`formations`、`owned_stars`、`peak_awakening`、`residence`、`artifacts`、`antiques`、`mount_tack` 的值为 int，`technology` 的值为十进制字符串，`lord_equipment` 的值为主公装备 |
| 武将养成 | `unit_id` string，`general_id`、`level`、`stars`、`slot` int。可选整数 `potential`、`divine`、`awakening`、`passive_level`、`ultimate_level`、`stratagem_id`、`stratagem_level`、`weapon_rank`、`legacy_gem_floor`、`seal_rank`、`elite_rank`。可选字符串 `weapon_instance_id`、`seal_instance_id`、`stratagem_instance_id`、`weapon_form`、`seal_id`、`elite_troop`。`gems?` string[]，`gem_slots?` 宝石槽数组，`equipment?` string→装备，`talents?` string→int[] |
| 养成实物 | `id`、`kind`、`item_id` string，`slot?` string，`general_id?`、`bound_general_id?`、`level?`、`rank?` int，`piece?` 装备。当前实物类型按对应养成线解析，如 `equipment`、`gem`、`stratagem`、`hero_artifact`、`seal`。Go 实物的 `piece` 为值结构体，空件也可返回零值对象 |
| 装备、词条、宝石槽 | 装备 `instance_id?`、`quality` string，`enhance`、`refine` int，`affixes?` 数组。词条 `stat` string、`tier`、`roll` int，`roll` 为档内从 0 起算步数。宝石槽 `slot` int 从 1 起、`instance_id`、`item_id` string |
| 主公装备、太学院项目 | 主公装备 `enhance`、`refine` int，`gem_id?`、`inscription_id?` string，`gem_level?`、`inscription_level?` int。太学院项目 `target` string，`quoted`、`paid` 为物品到十进制数量字符串的映射 |
| 府邸进度 | `day` int64（上海日期 `YYYYMMDD`）、`visits_used`、`bonus_visits_claimed`、`commissions_started` int、`commission_completed_today` bool，`commissions?` 委派实例 ID→委派，`reward_remainders?` 角色 ID→int64。委派含 `character_id`、`affinity` int，`project_id`、`rules_version` string，`started_at`、`completes_at` Unix 秒整数、`reward` 资产行、`reward_remainder?` int64、`specialty_reward?` bool |

<a id="api-post-api-game-v1-growth-status"></a>

### POST /api/game/v1/growth.status

可选 `general_id` 非负整数（0 表示不查询指定武将）与 `instance_id` string（最多 64 字节）。省略两者只读账号养成及已加载的基础状态。结果 `version` int64、`growth` 为上表的 `GrowthState`；需要遍历全部未装备实物时走 `growth.items`。

```json
{}
```

```json
{"version":0,"growth":{"account":{"level":1,"server_day":1},"ranks":{},"numbers":{},"pending_affixes":{},"academy_projects":{},"items":{}}}
```

错误 `400/42001`、`404/42005`、`500/50001`。

<a id="api-post-api-game-v1-growth-items"></a>

### POST /api/game/v1/growth.items

可选 `after_id` 十进制 int64 字符串，缺省 `"0"`。按实物数据库 ID 正序查询未装备实物，每页 30 项。`items` 为养成实物数组，存在下一页时返回 `next_after_id` 十进制字符串。

```json
{}
```

```json
{"items":[]}
```

错误 `400/42001`、`404/42005`、`500/50001`。

<a id="api-post-api-game-v1-growth-apply"></a>

### POST /api/game/v1/growth.apply

`request_id` 为 1–64 字节可打印 ASCII 串（空格除外），`action` 为不超过 32 字节的小写英文字母和下划线，二者必填。传入 `expected_version` int64（省略会解成 0，仅匹配未建立元数据的初始状态）。版本陈旧时重新读 `growth.status`。同请求号同参数重放，不应用变更第二次。

| 其他请求字段 | 类型及约束 |
| --- | --- |
| `module_id`、`general_id`、`target_general_id` | int。模块操作须 `module_id>0`，英雄操作按矩阵填写所属 `general_id`。继承填写不同的正 `target_general_id`。`inherit`、`rebirth` 的 `module_id` 必须为 0 或省略，其余动作不得设置 `target_general_id` |
| `key`、`slot`、`item_id`、`instance_id` | 选填 string，最大字节数分别为 80、32、80、64。值依赖模块配置。`item_id` 指配置模板或模块明确要求的材料，`instance_id` 为已拥有的实物字符串 ID |
| `target_rank`、`count`、`choice` | 选填 int。通常 `target_rank` 为 0 表示下一档。非零 `count`、`choice` 仅供模块 9 洗练或选结果 |
| `ingredients`、`keep_slots` | 可选数组。`ingredients[]` 最多 32 项，每项 `asset` string、`quantity` int64、`use_reserved?` bool，白名单按模块。`keep_slots` int[] 最大 16，供洗练保留词条 |
| `quote`、`project_id` | 可选 string。`quote` 最大 128 字节，魂炼提交用其预览值。`project_id` 最大 80 字节，仅 `module_id:20` / `commission_start` 接收，`commission_claim` 用 `key` 发送委派实例 ID |

模块动作来自服务端注册表。各项受开服日、账号等级、实例归属或配置门槛约束。

| 模块 ID | 动作与主要选择字段 |
| --- | --- |
| 0 角色养成整备 | `rebirth`（`general_id`）、`inherit`（`general_id` 与 `target_general_id`） |
| 1 等级、2 神性、25 资质、26 星级 | `upgrade`，指定武将与可选目标档。模块名称以 `growth_system.json` 模块配置为准 |
| 3 觉醒 | `upgrade`；`exchange` 用配置允许的单条 `ingredients`，仍走模块武将校验 |
| 4 技能、5 天赋 | `upgrade`。4 用 `key=passive/ultimate`；5 用 `key` 选天赋支系、`slot` 选节点字符串 |
| 6 锦囊 | **唯一收集穿戴位**：`synthesize`、`equip`、`materialize`、`unequip`、`upgrade`；材料、配置 ID 和实例按动作填写。合成、物化、未装配升阶可走独立物品 |
| 7 武将自带装备、8 精炼升品 | 武将天生自带四件套，最高均达 **36 阶 × 10 级（360 级）**，每满 10 级演进一阶外观。7 `upgrade`（按 `slot` 强化）；8 `upgrade`（精炼）与 `promote`（升品） |
| 9 洗练 | `wash`、`accept`、`discard`；按 `general_id` + `slot` 对武将自带装备洗练，保留词条由 `keep_slots` 决定 |
| 10 自带灵玉、11 自带神兵、12 自带将印 | 均由武将天生自带，最高统一为 **36 阶 × 10 级（360 级）**，每满 10 级外观演进一阶：10 `upgrade`（直耗研磨砂）与 `switch`（免费切流派）；11 `upgrade`（直耗锻造石/兵魂）；12 `upgrade`（直耗将印碎片/铸魂粉）与 `switch`（免费切三印形态） |
| 13 兵营、14 特种兵、15 军械、16 阵法 | 13 `upgrade`，`key` 为 `spear/cav/archer/shield`；14 `upgrade`、`equip`、`unequip`，`key` 为兵种配置 ID；15、16 `upgrade`，`key` 为军械或阵法配置 ID |
| 17 战马、18 珍宝、23 爵位 | 17 `feed`、`acquire`、`tack`；18 `feed`、`acquire`；23 `feed`。`feed` 传配置允许的 `ingredients`，`acquire` 按配置选 `item_id`，`tack` 用 `key` 选马具 |
| 19 军师、20 府邸 | 19 `consult`、`unlock`、`acquire`、`appoint`、`upgrade`，`key` 是军师 ID 字符串。20 `visit`、`visit_bonus`、`unlock`、`synthesize`、`upgrade`、`commission_start`、`commission_claim`；`key` 多数是府邸角色 ID，领委派时为实例 ID |
| 21 图鉴、22 列传、27 羁绊 | `inspect`，仅读取派生状态 |
| 24 太学院 | `deposit`、`upgrade`，`key` 科技 ID，`ingredients` 材料 |
| 28 主公装备、29 战旗、30 魂炼 | 28 `upgrade`，`key=strengthen/refine/gem/inscription`，或 `switch` 切换宝石/铭纹配置；29 `upgrade`；30 `preview`、`refine`，传 `ingredients`，确认 `refine` 时传 `quote` |
| 31 主公神器、32 古董 | `unlock`、`synthesize`、`upgrade`；`key` 对应 `lord_collections.json` 收藏配置 |

结果 `request_id` string、`version` int64；存在时返回 `changes`（有符号资产行数组）、`detached_instances`、`new_instances`、`quote`、`hero`、`target_hero`、`account`、`residence`。下面是开放图鉴的只读动作示例。

```json
{"request_id":"growth-inspect-01","action":"inspect","module_id":21,"expected_version":0}
```

```json
{"request_id":"growth-inspect-01","version":0,"account":{"level":25,"server_day":4}}
```

错误 `400/42001`、`409/42002`、`409/40929`、`409/42003`、`409/42004`、`404/42005`、`409/42006`、`500/50001`。

<a id="api-post-api-game-v1-growth-rebirthpreview"></a>

### POST /api/game/v1/growth.rebirthPreview

必填 `general_id` 正配置整数。仅预览该武将重生，返回 `version` int64、`general_id` int、`refunds` 资产数组、`detached_instances` 实物 ID 字符串数组（无可卸下实体时可为 `null`）。实际重生调用 `growth.apply` 的 `rebirth`，传相同版本和独立请求号。

```json
{"general_id":3401}
```

```json
{"version":0,"general_id":3401,"refunds":[],"detached_instances":null}
```

错误 `400/42001`、`409/40929`、`404/42005`、`500/50001`。

## 编队

编队处理器收到缺少角色上下文的请求时返回 HTTP 401、业务码 `2101`。常规主服调用先经过通用鉴权。

模式枚举 `pve`、`arena`、`sheji`、`sandtable`、`imperial`。本组实例 ID、快照 ID 与版本使用 JSON int64，和 `growth.items.id` 的字符串表示有区别。写入请求号 1–128 字节，仅英数与 `:_-.`。业务错误 `400/2102` 参数，`403/2103` 未持有实例，`409/2104` 版本陈旧，`409/2105` 请求冲突，`409/2106` 出战或驻防条件不足，`404/2107` 未保存对应编队，`500/2199` 服务异常。

| 类型 | 字段 |
| --- | --- |
| 草稿 `Draft` | `squads` 子队数组。每项含 `slots` 格位数组，可选 `formation_id`、`mount_trait` 配置整数、`treasure_id` string，`commander_instance_id`、`vanguard_instance_id` int64 |
| 格位 | `row` int 0–2、`col` int 0–3（各自后排向前递增）、`general_instance_id` 正 int64、`stratagem_instance_id` int64（可选，0 表示未选） |
| 快照来源 | `growth_revision` int64、`catalog_version` string、`server_day`、`level`、`vip_level`、`main_clears` int |
| 快照子队 | `units` 战斗单位；可选 `conditional` 为单位 `unit_id`→条件名→float64 系数 |
| 战斗单位 | `unit_id`、`name` string，`general_id`、`side`（0/1）、`row`、`col`、`level`、`soldier_count`、`stratagem_id` int，`troop` 为 `spear/cav/archer/shield`，`stats` 24 个数。可选整数 `passive_level`、`ult_level`、`stratagem_level`、`weapon_rank`，`is_commander` bool，`carry` 含 `hp` int64、`rage` float64 |

`stats` 数组下标从 0 到 23，依次是生命、攻击、防御、攻速、暴击率、暴击伤害、破甲、命中、吸血、效果命中、抗暴、暴伤减免、破甲抵抗、闪避、格挡、控制抵抗、最终增伤、最终减伤、技能增伤、技能减伤、初始怒气、治疗增益、兵种统率、计策威力。

<a id="api-post-api-game-v1-formation-list"></a>

### POST /api/game/v1/formation.list

请求 `{}`，处理器不读取业务字段。成功 `data` 是五套预设的数组，每项 `mode` string、`version` int64、`draft` 草稿。未保存的预设版本 0，`squads` 空。

```json
{}
```

```json
[{"mode":"pve","version":0,"draft":{"squads":[]}},{"mode":"arena","version":0,"draft":{"squads":[]}},{"mode":"sheji","version":0,"draft":{"squads":[]}},{"mode":"sandtable","version":0,"draft":{"squads":[]}},{"mode":"imperial","version":0,"draft":{"squads":[]}}]
```

错误 `400/2102`、`403/2103`、`404/2107`、`500/2199`。

<a id="api-post-api-game-v1-formation-owned"></a>

### POST /api/game/v1/formation.owned

请求 `{}`，处理器不读取业务字段。`data` 是该角色已持有武将的数组，每项 `general_instance_id` int64、`general_id`、`stars` int。保存编队时使用实例 ID。

```json
{}
```

```json
[{"general_instance_id":701234567890123461,"general_id":3401,"stars":1}]
```

错误 `400/2102`、`404/2107`、`500/2199`。

<a id="api-post-api-game-v1-formation-save"></a>

### POST /api/game/v1/formation.save

必填 `request_id`、`mode`、`version`（非负）和 `draft`。首次保存用 `version:0`，后续传 `formation.list` 读取的对应版本。草稿允许为空，每队最多 6 个格位，沙盘最多三支并行队，其他模式至多一队。格位、武将和锦囊实例按规则去重，沙盘子队间也校验重复。主将与先锋必须在本队，阵法和特性按配置及归属校验。返回新的草稿 `version` int64。

```json
{"request_id":"formation-save-01","mode":"pve","version":0,"draft":{"squads":[{"slots":[{"row":1,"col":3,"general_instance_id":701234567890123461}],"commander_instance_id":701234567890123461}]}}
```

```json
{"version":701234567890123462}
```

错误 `400/2102`、`403/2103`、`409/2104`、`409/2105`、`409/2106`、`404/2107`、`500/2199`。

<a id="api-post-api-game-v1-formation-defense-publish"></a>

### POST /api/game/v1/formation.defense.publish

必填 `request_id` string 与 `version` 正 int64，这里必须传 `arena` 草稿版本。驻防提交需保存六名武将并符合驻防条件。返回 `version` int64，是发布后的快照 ID，下一次编辑草稿仍使用草稿版本。

```json
{"request_id":"defense-publish-01","version":701234567890123462}
```

```json
{"version":701234567890123463}
```

错误 `400/2102`、`403/2103`、`409/2104`、`409/2105`、`409/2106`、`404/2107`、`500/2199`。

<a id="api-post-api-game-v1-formation-defense-get"></a>

### POST /api/game/v1/formation.defense.get

请求 `{}`，处理器不读取业务字段。固定返回当前角色已发布的 `arena` 驻防。结果 `snapshot_id`、`preset_version` int64、`role`（`server_id`、`origin_server_id`、`role_id` int64）、`mode` string、`source` 快照来源、`squads` 快照子队数组、`squad_power` int64[]。角色养成或配置版本变化时会按原已发布草稿刷新该快照。

```json
{}
```

```json
{"snapshot_id":701234567890123463,"role":{"server_id":1001,"origin_server_id":1001,"role_id":701234567890123456},"mode":"arena","preset_version":701234567890123462,"source":{"growth_revision":0,"catalog_version":"example","server_day":1,"level":20,"vip_level":0,"main_clears":10},"squads":[{"units":[{"unit_id":"701234567890123461","general_id":3401,"name":"武将","side":0,"row":1,"col":3,"level":10,"troop":"spear","soldier_count":100,"stratagem_id":0,"is_commander":true,"stats":[100,50,10,100,0,1.5,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0]}]}],"squad_power":[12345]}
```

上例 `units` 展示单个单位结构，实际已发布驻防含六名武将。错误 `400/2102`、`403/2103`、`409/2106`、`404/2107`、`500/2199`。

## 副本与校场演武

<a id="api-post-api-game-v1-pve-command"></a>

### POST /api/game/v1/pve.command

按 `mode` 和 `action` 分派副本操作。请求属性为 `mode`、`action`（必填），`request_id`、`key`、`reference`（字符串），`stage`、`difficulty`、`count`、`choice`、`general_id`、`target`（整数），`general_ids`（最多 6 个整数）。`key` 和 `reference` 最多 80 字节。`target` 是预留字段，当前分支可省略。表内未使用的字段请省略。写操作必须带 `request_id`，允许 `[A-Za-z0-9:_.-]`，长度 1–64。具体影响见动作表。

最小请求示例

```json
{"mode":"campaign","action":"list","stage":1}
```

成功响应的 `data` 示例。此路由响应内再嵌套一层玩法 `data`。

```json
{"data":[{"id":1,"chapter_id":1,"name":"涿郡前哨","terrain":"forest","mechanic":"none","recommended_power":30000,"stars":0,"can_enter":true}]}
```

`data` 的形状取决于动作。`rewards?` 是已发放的 `Delta[]`（`item_id: string`、`quantity: int64`）。有战斗时返回 `replay?: BattleReplay`，按公共战报结构解析。实际战斗还会返回同级字段 `presentation`，提供回放开始时的双方站位。战败可作为成功结算返回。下表的 `*` 表示该动作需要 `request_id`。

`presentation` 包含字符串 `scene_type`、可选字符串 `terrain`、配置摘要字符串 `config_version` 及数组 `initial_units`。每个单位含 `unit_id`、`name`、`troop` 字符串和 `general_id`、`side`、`row`、`col` 整数。`unit_id` 与战报事件和最终状态中的 ID 对应。`side` 取 0 或 1，`row` 取 0–2，`col` 取 0–3。服务端随回执保存 `presentation`，历史战报回执可能缺省该字段。

| `mode` | `action` | 动作字段及约束 | 内层 `data` |
|---|---|---|---|
| 所有已注册模式 | `receipt` | `reference` 传原写操作的 `request_id` | 同模式保存的原操作结果，包括外层 `rewards`、`replay` 和 `presentation` |
| `campaign` | `list`、`status` | 可选 `stage`，省略或 `0` 列全部，指定单关也返回数组 | `CampaignStage[]` |
| `campaign` | `start`* | `stage` 为配置借用锦囊关且等于下一关 | `CampaignAttempt`，保留 `reference` 供后续使用 |
| `campaign` | `resume` | 可选 `reference`，指定时须与现有尝试匹配 | `CampaignAttempt`，无现有尝试返回未找到 |
| `campaign` | `ignite`*、`abandon`* | `stage` 为当前借用锦囊关，`reference` 为现有尝试号。点燃每次尝试仅一次 | `CampaignAttempt`。放弃后 `active=false` |
| `campaign` | `trial`*、`trial_skip`* | 新手试炼待完成时可用 | `CampaignBattle`，`trial=true`，跳过时 `outcome=skipped` |
| `campaign` | `fight`* | `stage` 为可挑战关。`count` 省略或 `1`。`choice` 可用 `0/1`，教程尝试可带 `reference` | `CampaignBattle`，返回战报，首次通关和重复挑战分别结算 |
| `campaign` | `sweep`* | `stage` 为已达扫荡星级的已通关关卡，`count` 省略默认 `1`，其余为正整数 | `CampaignBattle`，`outcome=sweep` |
| `afk` | `status` | 开放挂机后可用，`count` 可省略或为 `1` | `AfkStatus` |
| `afk` | `claim`*、`quick`* | `count` 可省略或为 `1`。`quick` 按 VIP 次数与元宝价结算 | `AfkClaim` |
| `elite` | `list` | `general_id` 可选，正整数按目标武将过滤 | `EliteBoss[]` |
| `elite` | `challenge`*、`sweep`*、`reset`* | `stage` 为精英首领编号，`count` 省略默认 `1`。挑战和重置为单次。扫荡需三星，批量扫荡另需 VIP 权限 | `EliteBoss` |
| `daily` | `list` | `key` 可选，用副本 ID 筛选，仍返回数组 | `DailyDungeon[]`，含 `tiers` |
| `daily` | `challenge`* | `key`、`difficulty`（1–12），`count` 省略或为 `1` | 胜利返回 `DailyDungeon[]`，战败返回一个 `DailyDungeon` |
| `daily` | `sweep`* | `key`、`difficulty`（已通关档），`count` 默认 `1` 或正整数 | `DailyDungeon[]` |
| `daily` | `buy`* | `key`、`count`（默认 `1`），按 VIP 购买上限与价格结算 | 一个 `DailyDungeon` |
| `daily` | `sweep_all`* | 省略 `key`、`difficulty`、`count`。需 VIP 一键扫荡权限 | `DailyDungeon[]`，只含完成扫荡的副本 |
| `tower` | `status` | 可用 `stage` 预览指定层，`0` 或省略显示当前进度 | `Tower` |
| `tower` | `challenge`* | `stage` 必须等于当前最高层 + 1，`count` 省略或为 `1` | `Tower`，含战斗结果与战报 |
| `tower` | `sweep`* | 省略 `stage`，`count` 省略或为 `1`。扫荡目标由前一日最高层与配置偏移决定 | `Tower` |
| `demon_boss` | `status` | 无额外字段 | `DemonStatus` |
| `demon_boss` | `rank` | `count` 省略默认 30，可指定 1–100 | `DemonRank[]` |
| `demon_boss` | `buy`*、`challenge`* | `count` 省略或为 `1`，分别买一次或挑战一次 | `DemonStatus`，挑战含战报 |
| `demon_boss` | `claim`* | `stage` 为达标伤害里程碑的 1 起索引，`count` 省略或为 `1` | `DemonStatus` 与 `rewards` |
| `bagua_maze` | `status` | 无额外字段 | `Maze` |
| `bagua_maze` | `choose`*、`challenge`* | `choice` 取 `choices[].index`，已选节点或首领节点可省略。`stage` 可传当前层校验。战斗可选 `general_ids` 指定替补编队。`choose` 可进入战斗、泉水或商人，`challenge` 仅战斗节点。泉水可选 `general_id` 指定恢复目标 | `Maze`，实际开战时含战报 |
| `bagua_maze` | `relic`* | `choice` 为待选遗物的 1 起索引，可带 `stage` 校验当前层 | `Maze` |
| `bagua_maze` | `revive`* | `key` 省略或 `free` 使用周免费复活。免费用尽后可用 `paid`，按次数限制和元宝价结算 | `Maze` |
| `bagua_maze` | `buy`*、`skip`* | 须在商人节点。`buy` 用 `key` 传 `offer.offer_id`，`skip` 直接离开 | `Maze` |

**副本 `data` 字段**

| 类型 | 字段与序列化 |
|---|---|
| `CampaignStage` | `id`、`chapter_id`、`stars` 为整数。`name`、`terrain`、`mechanic` 为字符串。`recommended_power` 为 `int64`。`can_enter` 为布尔值 |
| `CampaignAttempt` | `reference` 字符串、`stage` 整数、`loan`、`ignited`、`active` 布尔值 |
| `CampaignBattle` | `outcome` 为 `win`/`loss`/`timeout`/`sweep`/`skipped`。`stage?`、`stars?`、`best_stars?` 为整数。`stamina?`、`account_exp?` 为 `int64`。`first_clear?`、`trial?` 为布尔值 |
| `AfkStatus` | `stage`、`quick_used`、`quick_limit` 整数。`seconds`、`seconds_limit`、`account_exp`、`next_gold`、`quick_seconds` 为 `int64`。`available` 为 `Delta[]`，空时可能为 `null` |
| `AfkClaim` | `account_exp`、`seconds`、`gold_spent` 为 `int64`。`quick` 布尔值 |
| `EliteBoss` | `boss`、`chapter`、`unlock_stage`、`target_general_id`、`stars`、`remaining_attempts`、`paid_resets`、`vip_free_resets_remaining`、`challenge_count?` 整数。`name` 字符串。`unlocked`、`won?` 布尔值。`recommended_power`、`account_exp_granted?` 为 `int64` |
| `DailyDungeon` | `dungeon`、`name` 字符串。`unlock_level`、`unlock_day`、`remaining_attempts`、`bought_attempts`、`purchases_remaining`、`highest_cleared_tier?`、`completed?`、`completed_tier?` 整数。`unlocked` 布尔值。`next_price?` 为 `int64`。`tiers?` 为 `DailyTier[]` |
| `DailyTier` | `tier`、`unlock_level` 整数。`recommended_power` 为 `int64`。`unlocked`、`cleared` 布尔值。`drops` 为 `Delta[]` |
| `Tower` | `highest_floor`、`sweep_target`、`sweep_remaining`、`next_floor?`、`preview_floor?` 整数。`next_recommended_power?`、`preview_power?` 为 `int64`。`unlocked`、`preview_boss?`、`won?` 布尔值 |
| `DemonStatus` | `date` 为上海自然日 `YYYYMMDD`。`attempts_used`、`attempts_bought`、`attempts_remaining`、`claimed_mask` 为整数。`total_damage`、`best_damage`、`next_buy_gold?` 为 `int64`。`settles_at` 为时间字符串。`boss` 为 `DemonBoss`。`milestones` 为 `{tier, min_damage, grants: Delta[]}[]`，`claimed_mask` 第 `tier-1` 位表示领取 |
| `DemonBoss` | `boss_id`、`name`、`troop`、`encounter_id`、`trait` 字符串。`weekdays` 为整数数组 |
| `DemonRank` | `role_id` 字符串。`position` 整数。`damage` 为 `int64`。`first_reached_at` 为时间字符串 |
| `Maze` | `week` 为上海周一 `YYYYMMDD`。`floor`、`selected_node?`、`weekly_free_revive_used`、`weekly_paid_revive_used`、`free_revive_limit`、`paid_revive_limit` 整数。`power_snapshot`、`paid_revive_gold` 为 `int64`。`snapshot_version?`、`merchant_offer?` 字符串。`relics`、`pending_relics?` 字符串数组。`health?` 为按武将 ID 索引的 `{hp, max_hp}` 对象。`choices` 为 `{index, id, name, power?}[]`。`offer?` 为 `{offer_id, price: Delta[], grants: Delta[], min_server_day?}`。`relic_choices?` 为 `{id, name, quality, effect}[]`。`resets_at` 为时间字符串 |

日常副本 ID 为 `treasury`、`training`、`forge`、`library`、`pasture`、`excavation`、`soul_foundry`、`relic_vault`、`weapon_tomb`。同一副本全部难度共享次数。塔层总数为 500。买次数或扣体力的动作以服务端最新次数、余额和开放条件结算。同一个写请求重试请保持该玩法请求的原始参数。

| HTTP | 业务码 | 含义 |
|---|---|---|
| 401 | `40101` | 未选择已登录角色 |
| 400 | `43001` | 模式、动作或动作参数无效 |
| 409 | `43002` | 玩法未开放、门槛未达、体力/余额不足或次数不足 |
| 409 | `43003` | 请求号、记录状态或结算冲突 |
| 404 | `43004` | 指定的副本、尝试或回执记录不存在 |
| 500 | `53999` | 副本暂不可用 |

<a id="api-post-api-game-v1-pve-reports"></a>

### POST /api/game/v1/pve.reports

使用角色会话，请求 `{}`。按原区角色读取最近 7×24 小时内最新 50 条有回放的副本战报。按 `played_at` 倒序，同一时间按 `report_id` 倒序。成功 `data.reports` 为摘要数组，空结果为 `[]`。

```json
{"reports":[{"report_id":"701234567890123456","mode":"campaign","played_at":"2026-12-02T08:00:00Z","winner_side":0}]}
```

`report_id` 是十进制字符串，`played_at` 为 UTC RFC 3339。 `winner_side` 中 0 表示攻方胜，1 表示守方胜，-1 表示平局。

<a id="api-post-api-game-v1-pve-report"></a>

### POST /api/game/v1/pve.report

使用角色会话，必填 `report_id`，传 `pve.reports` 返回的十进制字符串。成功 `data` 沿用单场副本结果结构，包括 `replay`、结算数据、可选 `rewards` 及 `presentation`。旧战报可能省略 `presentation`。当前角色以外或超过最近列表窗口的记录返回 `404/43004`，已落盘写操作仍可从原 `pve.command receipt` 恢复。

```json
{"report_id":"701234567890123456"}
```

<a id="api-post-api-game-v1-arena-status"></a>

### POST /api/game/v1/arena.status

查询校场席位。已参赛时返回 `seat`、`remaining_attempts` 和可能的 `next_refresh_at`。

最小请求示例

```json
{}
```

未获席位时成功响应 `data` 如下。

```json
{"remaining_attempts":0}
```

<a id="api-post-api-game-v1-arena-enter"></a>

### POST /api/game/v1/arena.enter

登记排位席位。角色需完成校场解锁并已保存包含至少 6 个方阵的校场防守编队。首次入场从本服末位起排，满足历史排名记录时返回 `history_gold`。

```json
{"request_id":"arena-enter-1"}
```

成功 `data` 示例

```json
{"seat":{"server_id":1001,"origin_server_id":1001,"role_id":10001,"rank":51,"best_rank":51,"revision":"1"},"remaining_attempts":5}
```

<a id="api-post-api-game-v1-arena-refresh"></a>

### POST /api/game/v1/arena.refresh

刷新排位候选。需已登记席位，按服务端冷却判定。成功时可能同时返回 `seat`、`candidates`、`remaining_attempts`、`next_refresh_at`。候选为空时可能省略 `candidates`。

```json
{"request_id":"arena-refresh-1"}
```

成功 `data` 示例

```json
{"seat":{"server_id":1001,"origin_server_id":1001,"role_id":10001,"rank":51,"best_rank":51,"revision":"1"},"candidates":[{"server_id":1001,"origin_server_id":1001,"role_id":10002,"rank":48,"best_rank":48,"revision":"3"}],"remaining_attempts":5,"next_refresh_at":"2026-12-01T02:00:10Z"}
```

<a id="api-post-api-game-v1-arena-challenge"></a>

### POST /api/game/v1/arena.challenge

发起排位挑战。必填 `target_role_id` 为正的十进制字符串、不得是自身、须在当前候选集合内。结算后返回本方席位与战报。若开战后席位版本或结算周期发生变化，仍可成功返回 `stale=true` 与本场战报，此时当前剩余次数保持未扣减状态。正常结算扣 1 次，符合条件的胜利交换名次并刷新历史最高名次。

```json
{"request_id":"arena-challenge-1","target_role_id":"10002"}
```

成功 `data` 示例

```json
{"seat":{"server_id":1001,"origin_server_id":1001,"role_id":10001,"rank":48,"best_rank":48,"revision":"2"},"remaining_attempts":4,"history_gold":20,"replay":{"seed":123,"tick_rate_hz":10,"winner_side":0,"total_ticks":187,"result_reason":"elimination","events":[],"final_units":[]}}
```

<a id="api-post-api-game-v1-arena-practice"></a>

### POST /api/game/v1/arena.practice

进行练习赛。可省略 `target_role_id` 以自身镜像作为对手，也可传同服已有校场席位的其他角色 ID 字符串。练习至少要有一个上阵方阵。校场进攻编队未就绪时会尝试主线编队。该动作保留排位次数和名次，`remaining_attempts: 0` 是这类响应的固定零值。

```json
{"request_id":"arena-practice-1"}
```

成功 `data` 示例

```json
{"remaining_attempts":0,"practice":true,"replay":{"seed":123,"tick_rate_hz":10,"winner_side":0,"total_ticks":187,"result_reason":"elimination","events":[],"final_units":[]}}
```

**校场公共字段与错误**

上述五条校场路由的请求只接受 `request_id?`、`target_role_id?`。`enter`、`refresh`、`challenge`、`practice` 须带长度 1–64 的 `request_id`（`[A-Za-z0-9:_.-]`），用相同参数重试返回已保存的结果。`status`、`enter`、`refresh` 应省略 `target_role_id`。校场等级门槛当前为 18。

`ArenaResult` 字段为 `remaining_attempts`（整数）、`seat?: ArenaSeat`、`candidates?: ArenaSeat[]`、`next_refresh_at?`（UTC 时间字符串）、`history_gold?`（`int64`）、`practice?`/`stale?`（布尔值）、`replay?: BattleReplay`。`ArenaSeat` 中 `server_id`、`origin_server_id`、`role_id` 为 JSON 整数，`rank`、`best_rank` 为整数，`revision` 为十进制字符串。示例战报仅展示字段形状，实际 `events` 和 `final_units` 由战斗填充。

| HTTP | 业务码 | 含义 |
|---|---|---|
| 401 | `40161` | 未登录角色 |
| 400 | `40061` | 参数或编队参数无效 |
| 409 | `40961` | 玩法、挑战目标或防守编队条件未达 |
| 409 | `40962` | 请求编号或席位版本冲突 |
| 409 | `40963` | 当日排位次数用尽 |
| 429 | `42961` | 候选尚在刷新冷却 |
| 404 | `40461` | 席位不存在 |
| 500 | `50061` | 校场请求暂不可用 |

<a id="api-post-api-game-v1-arena-spar"></a>

### POST /api/game/v1/arena.spar

从好友列表对同服、已互为好友且双方均未屏蔽的角色发起切磋。进攻使用自己的校场编队，未保存校场编队时沿用主线编队。防守使用好友已发布的校场防守镜像。切磋不要求排位席位，双方资产、任务和校场名次保持原值。

```json
{"request_id":"friend-spar-1","target_role_id":"10002"}
```

成功返回 `practice: true`、`spar_request_id`、权威 `replay` 与 `presentation`。重试传原请求号与目标，成功回执在屏蔽或重登后仍可读回。已完成战报也可从 `arena.reports` 列表进入并由 `arena.report` 按战报 ID 打开。新请求在非同服好友时返回 `403/40361`，编队或镜像未就绪返回 `409/40961`，原请求号改参返回 `409/40962`。

## 社稷与九州沙盘

<a id="api-post-api-game-v1-sheji-command"></a>

### POST /api/game/v1/sheji.command

执行社稷城池查询、攻占与收益操作。当前角色等级达到 25 后开放。请求接受必填 `action`，以及 `request_id?`（1–64 字符 `[A-Za-z0-9:_.-]`）、`city_id?`（整数，1–100）、`version?`（非负的十进制字符串）、`week?`（上海周一 `YYYYMMDD` 整数）。

最小请求示例

```json
{"action":"status"}
```

成功 `data` 示例

```json
{"week":20261130,"orders":{"quantity":6,"resume_at_seconds":0,"free_normal_used":false,"tutorial_finished":false},"order_cap":6}
```

| `action` | 动作字段及约束 | 成功 `data` 变化 |
|---|---|---|
| `list` | 无额外参数 | `cities` 城池数组 |
| `city` | 必填 `city_id` | `city`。查看自己城池时也可返回军令与待领收益 |
| `status` | 无额外参数 | `orders`、`order_cap`，有城时可返回 `city` 与收益预览 `rewards` |
| `rank` | `week` 省略或 `0` 查询当前周，历史周须传有效周一日期 | `week` 为请求周，`rankings` 最多前 100，`mine` 在可得时返回本人名次 |
| `challenge` | `request_id`、`city_id`、`version` 必填。使用城池视图的版本。目标须过免战期并有足够军令 | `outcome` 为 `win`、`loss`、`timeout` 或 `stale`，实际开战返回 `replay`。视结算返回 `city`、`orders`、`order_cap`、`orders_spent` 与 `rewards` |
| `claim`、`leave` | 必填 `request_id`，可用 `city_id`、`version` 验证己方城池 | `outcome` 分别为 `claim`、`leave`，并返回结算 `city` 与可能的 `rewards` |
| `defend` | 必填 `request_id`，可用 `city_id`、`version`。仅己方城仍在免战期时可更换防守快照 | `outcome=defend`、`city`（刷新版本） |
| `receipt` | `request_id` 传原写操作编号 | 原操作已保存的全部结果 |

写操作须省略 `week`。挑战遇到开战以后状态变化可能以成功状态返回 `outcome=stale`，可用 `list` 或 `city` 刷新城池后用新请求号发起新操作。

`data` 固定含 `week`。可选字段为 `cities: City[]`、`rankings: Standing[]`、`mine: Standing`、`city: City`、`orders: Orders`、`order_cap: int64`、`orders_spent: int64`、`outcome: string`、`rewards: Delta[]` 及 `replay: BattleReplay`。查询返回的 `rewards` 是结算预览。

| 类型 | 字段与序列化 |
|---|---|
| `City` | `city_id` 整数。`name`、`tier` 字符串。`owner?` 为公共角色标识。`version` 为十进制字符串。`shield_until?`、`fatigue_at?` 为时间字符串。`defense_power`、`fatigue_stacks`、`copper_per_hour`、`material_each_per_hour`、`score_per_hour` 为 `int64`。`rare_per_cycle` 为 `Delta[]`，空时可为 `null` |
| `Orders` | `quantity`、`resume_at_seconds` 为 `int64`。`free_normal_used`、`tutorial_finished` 为布尔值。`resume_at_seconds` 是当前军令恢复计算的起点（Unix 秒），满额为 `0`。下一次恢复在该时间加配置的恢复间隔 |
| `Standing` | `role` 为公共角色标识。`rank` 整数。`score` 为 `int64`。`reached_seconds` 为 Unix 秒 |

| HTTP | 业务码 | 含义 |
|---|---|---|
| 401 | `47001` | 未登录并选择角色 |
| 400 | `47002` | 参数无效 |
| 409 | `47003` | 社稷未开放或编队未就绪 |
| 409 | `47004` | 请求号、城池版本或当前状态冲突 |
| 409 | `47005` | 城池处于免战保护期 |
| 409 | `47006` | 军令不足 |
| 404 | `47007` | 城池、记录或编队不存在 |
| 500 | `47999` | 社稷服务暂不可用 |

<a id="api-post-api-game-v1-sandtable-command"></a>

### POST /api/game/v1/sandtable.command

查询或操作九州沙盘。请求接受必填 `action`，可选 `request_id`（1–64 字符 `[A-Za-z0-9:_.-]`）、`team`（队伍编号 1–3）、`node`（节点编号 1–180）、`target_seat`（席位编号 1–100）、`tactic`（计策 ID 字符串）、`report_id`（十进制 ID 字符串）。可选编号省略时按 `0` 处理。写操作必须带 `request_id`。

最小请求示例

```json
{"action":"status"}
```

成功 `data` 示例

```json
{"phase":"registration","window":{"registration_opens_at":"2026-11-30T00:00:00+08:00","registration_closes_at":"2026-12-01T09:55:00+08:00","starts_at":"2026-12-01T10:00:00+08:00","ends_at":"2026-12-03T22:00:00+08:00","week":20261130},"map_id":"jiuzhou_180","registered":false}
```

| `action` | 动作字段及约束 | 成功 `data` 变化 |
|---|---|---|
| `status` | 无额外参数 | 报名情况。进入分区后可显示 `shard`、`seat`、`revision`、`player`、`nodes`、`forecast`、`standings`。分区取消时 `cancelled=true` |
| `forecast` | 无额外参数 | `forecast` 天气窗口 |
| `rank` | 无额外参数 | 有分区时返回 `standings` 与 `player` |
| `route` | `team`、`node`，可选 `target_seat` | 预估 `route`、`travel_seconds`、`grain_cost`，返回本人队伍状态 |
| `report` | `report_id` 为正的战报 ID 字符串 | `report` 含战报 `replay: BattleReplay` |
| `reports` | `report_id` 可省略作为首屏，后续传上一页的 `reports.next_before` | 当前周的 `reports`，每页最多 20 条 |
| `register` | 写操作。报名窗口内，角色等级达到 25、原开服时间满足赛期要求、九州编队就绪 | `registered=true`，分区分配后通过 `status` 查看 |
| `march` | 写操作。`team`、`node` 及可选 `target_seat` | `route`、`travel_seconds`、`grain_cost` 和新的 `player` |
| `recall` | 写操作。`team` | 撤回行军或取消正在建营，返回 `player` |
| `scout` | 写操作。`team`、`node`。需可用粮草、在侦查范围内且未处冷却 | `player` 中的侦查状态。下次 `status` 返回已侦查的兵种 |
| `build_camp` | 写操作。`team`、`node`。需已到达自有节点、粮道连通且节点可建营 | `player` 中队伍进入建营状态 |
| `abandon_camp` | 写操作。`team`、`node`。需为己方营地或己方队伍的建营点 | `player` |
| `resupply` | 写操作。`team`，在当前有效补给点结算 | `player` |
| `tactic` | 写操作。`team`、`node`、`tactic`。可主动下达 `fire`、`flood`、`ambush` 并满足各自地形、天气及令牌规则。`cut_supply` 通过占点切断粮道产生 | `player` |

`target_seat` 用于 `route`、`march` 指定目标流亡营地。填入时目标席位须对应目标节点中其他玩家尚存的流亡营地。`phase` 可取 `registration`、`preparing`、`frontier`、`frontier_odd_abandoned`、`frontier_all_abandoned`、`throne_open_last_life`、`final_rush`、`settled`。报名开关以 `window` 的时间为准。

`data` 固定含 `phase`、`window`、`map_id`、`registered`。可选 `shard`、`seat`、`revision` 为整数，`cancelled` 为布尔值，`player` 为 `SandPlayer`，`nodes` 为 `SandNode[]`，`forecast` 为 `WeatherWindow[]`，`evacuation_at` 为时间字符串，`standings` 为 `SandStanding[]`，`route` 为节点字节序列的 Base64 字符串，`travel_seconds`、`grain_cost` 为整数，`report` 为 `SandReport`，`reports` 为 `SandReportPage`。

| 类型 | 字段与序列化 |
|---|---|
| `window` | `registration_opens_at`、`registration_closes_at`、`starts_at`、`ends_at` 为时间字符串。`week` 为上海周一 `YYYYMMDD` |
| `SandNode` | `id`、`kind`、`x`、`y` 整数，`ring`、`name` 字符串。`owner?` 席位号，`bandit?` 强度档，`abandoned?`、`camp?` 布尔值，`fire_until?`、`flood_until?` 为 Unix 秒，`scouted_troops?` 为兵种 ID 数组，`exile_camps?` 为席位字节序列的 Base64 字符串 |
| `SandPlayer` | `role` 为公共角色标识。`name` 字符串。`power`、`grain`、`tactic_tokens`、`score`、`throne_seconds?` 为 `int64`。`base`、`ai_tier?`、`exiles_used?`、`bandit_day?`、`rewarded_bandits?`、`defeat_day?`、`scouted_node?` 为整数。`virtual_base?`、`eliminated?` 为布尔值。`shield_until?`、`last_grain_at?`、`reached_at?`、`scouted_until?`、`scout_after?` 为 Unix 秒。`teams` 是长度为 3 的 `SandArmy` 数组。`first_captures` 为 3 个无符号整数（公开视图置零） |
| `SandArmy` | `units?: SandFighter[]`。`position`、`last_safe`、`path_index?`、`sequence?`、`edge_grain?`、`target_seat?` 为整数。`entered_at`、`arrival_at?`、`cut_until?`、`restore_after?` 为 Unix 秒。`connected`、`occupying?`、`building_camp?` 为布尔值。`path?` 为节点字节序列的 Base64 字符串 |
| `SandFighter` | `unit: SquadUnit`、`modifiers?: { [key: string]: number }`、`hp: int64`、`rage: number` |
| `WeatherWindow` | `from`、`until` 为时间字符串，`weather` 为 `clear`、`southeast_wind`、`rain`、`fog` 之一 |
| `SandStanding` | `role_id` 为十进制字符串。`rank` 整数。`name` 字符串。`score`、`throne_seconds` 为 `int64`。`first_reached_at` 为 Unix 秒 |
| `SandReport` | `id` 为十进制字符串。`resolved_at` 为 Unix 秒。`node`、`attacker`、`defender`、`bandit` 为整数。`score`、`sandtable_merit?`、`grain_reward?`、`tactic_tokens?` 为 `int64`。`replay: BattleReplay` |
| `SandReportPage` | `entries` 数组（空页可为 `null`），每条为 `id`（十进制字符串）、`resolved_at`（Unix 秒）、`node`、`attacker`、`defender`、`bandit`、`score`、`winner_side`（整数）。`next_before?` 为十进制字符串，可用作下一页游标 |

`kind` 数值 1–9 依次表示 `spawn`、`supply`、`forest`、`dam`、`town`、`pass`、`capital`、`fort`、`throne`。`route`、`path` 或 `exile_camps` 可用 Base64 解码得到原始 `uint8` 值。例如节点 1、2、3 的序列表示为 `"AQID"`。

`SquadUnit` 用于九州 `unit` 及皇城 `Units[]`。包含 `unit_id`、`name` 字符串，`general_id`、`side`、`row`、`col`、`level`、`soldier_count`、`stratagem_id`、`passive_level?`、`ult_level?`、`stratagem_level?`、`weapon_rank?` 整数，`troop` 为 `spear`、`cav`、`archer` 或 `shield`，`is_commander?` 布尔值，`stats` 为固定长度 24 的浮点数组，`carry?` 为 `{hp: int64, rage: number}`。

| HTTP | 业务码 | 含义 |
|---|---|---|
| 401 | `40101` | 未选择已登录角色 |
| 400 | `47001` | 参数无效 |
| 404 | `47004` | 赛区、记录或战报不存在 |
| 409 | `47009` | 当前赛期或部队不满足操作条件，或请求号/目标状态冲突 |
| 503 | `47012` | 赛区尚在处理到点事件，可用原请求参数稍后重试 |
| 500 | `50001` | 九州沙盘暂不可用 |

## 军团与洛阳皇城

<a id="api-post-api-game-v1-imperial-command"></a>

### POST /api/game/v1/imperial.command

查询军团、军团日常与皇城赛程，执行相应动作。`action` 必填，`list`、`status`、`event` 三项可省略 `request_id`，其余动作必须带 1–64 字符的 `[A-Za-z0-9:_.-]` 请求号。写操作使用相同参数重试可返回已保存的结果。

| 请求字段 | 类型与使用 |
|---|---|
| `action`、`request_id?` | 字符串 |
| `legion_id?`、`target_role_id?` | 十进制整数字符串。部分响应也用这个格式，详见下表 |
| `amount?`、`index?` | 非负整数。`amount` 采用 `int64`，`index` 在列表型动作中从 1 起 |
| `key?`、`name?`、`text?` | 字符串，分别最多 64、256、640 字节。军团名会去除首尾空白，随后须有 1–64 字符且无控制字符 |
| `open?`、`buyout?` | 布尔值，省略为 `false` |
| `members?` | `int64[]`，JSON 数字数组，元素为参赛成员角色 ID |

最小请求示例

```json
{"action":"status"}
```

没有加入军团时的成功 `data` 示例。该接口也使用内外两层 `data`。此分支 `legion_id` 为数字 `0`，军团对象中的 `legion_id` 为字符串。

```json
{"data":{"legion_id":0}}
```

| `action` | 动作字段及约束 | 内层 `data` |
|---|---|---|
| `list` | 可选 `target_role_id`，该动作把它作为军团 ID 的分页游标，省略从头查询。最多 100 条 | `Legion[]` |
| `status` | 无额外参数 | 未加入时 `{legion_id: 0}`。已加入时 `{legion: Legion, members: Member[], info: LegionInfo}` |
| `event` | 无额外参数 | `ImperialEvent` |
| `create` | `name`，可选 `open` 控制自由加入。需等级、无现有军团、冷却结束和创建费用 | `Legion` |
| `apply` | `legion_id` | 自由加入时返回 `Legion`。需要审批时返回 `JoinApplication` |
| `approve` | `target_role_id` 为申请者，需军团长或副团长权限及可用名额 | `Legion` |
| `leave` | 无额外参数。普通成员或副团长可退出，受赛事冻结窗口限制 | 退出者的公共角色标识 |
| `remove` | `target_role_id`。操作者须有权限，且职位高于目标成员 | 被移除者的公共角色标识 |
| `disband` | 无额外参数。仅剩军团长本人时可申请，已参赛军团受本周赛事窗口限制 | 退出者的公共角色标识 |
| `promote` | `target_role_id`、`open`（`true` 任副团长，`false` 解除副团长）。限军团长 | `Legion` |
| `transfer` | `target_role_id`。限军团长转让给其他成员 | `Legion` |
| `announce` | `text`。军团长或副团长可更新，空串清除公告 | `LegionInfo` |
| `admission` | `open`。军团长设置是否自由加入 | `LegionInfo` |
| `checkin` | `index` 是签到档位，当前 1 铜钱、2 元宝。每天一次 | 当日军团累计签到进度（`int64`） |
| `claim_checkin` | `index` 是已达标且未领取的当日宝箱，当前 1–3。须当天签到 | `Delta[]` |
| `research` | `key` 为科技分支 `attack`、`defense` 或 `siege`，`amount` 为捐献点数。受分支等级和当日个人额度约束 | `{Level: int, Extra: int64}`，字段原样大写 |
| `boss` | 无额外参数。在军团首领开放时间消耗挑战次数，使用六方阵皇城编队 | `{remaining_hp: int64, damage: int64, remaining_attempts: int}`，外层含 `replay: BattleReplay` |
| `boss_claim` | `key` 为 `participation` 或 `clear`。须贡献有效伤害，`clear` 还须击败首领 | `Delta[]` |
| `register` | `members` 提交不重复的本军团成员角色 ID。当前最低 5 人、上限为军团现有成员数。军团长或副团长在报名窗口内操作 | `Registration` |
| `camp` | `index` 选 `camp1`–`camp8`。需处于比赛房间、已报名、轮到本军团且营地未占用。限军团长或副团长 | `{ [legionId: string]: campId }` |
| `deploy` | 无额外参数。比赛房间已有本军团营地，角色在名单内且尚未部署 | `WarTeam` |
| `march`、`place` | `key` 为相邻目标节点 ID。`place` 执行与 `march` 相同的逻辑 | `WarTeam` |
| `hit_gate` | `key` 为 `gate1`–`gate4`。决赛阶段须相邻、粮道连通，且城门尚存 | `WarTeam` |
| `repair` | 无额外参数。携带损坏器械并在己方营地时扣木材进行维修 | `WarTeam` |
| `accelerate` | 无额外参数。处于复活倒计时且有加速次数时扣铜钱 | `WarTeam` |
| `equip` | `key` 为 `ram` 或 `catapult`。决赛己方营地内消耗器械令牌 | `WarTeam` |
| `prediction` | `legion_id` 为参与预测的决赛军团。`amount` 为投入预测券数量 | `{remaining_tickets: int64, odds_bp: { [legionId: string]: int64 }}` |
| `bid` | `index` 为拍品的 1 起索引，`legion_id` 可省略使用当前军团。常规出价传 `amount`，一口价传 `buyout:true`。仅符合分红资格且拍品仍开放时可用 | `AuctionLot` |

皇城地图节点包括 `camp1`–`camp8`、`supply1`–`supply8`、`forest1`–`forest8`、`dam1`–`dam8`、`gate1`–`gate4` 和 `hall`。返回结构按下表的精确大小写解析。除 `Signed` 和标注为时间字符串的字段外，下表的时间点整数以 Unix 秒表示。 [皇城规则配置](../configs/imperial_rules.json)

| 类型 | 字段与序列化 |
|---|---|
| `Legion` | `legion_id`、`leader_id` 为十进制字符串。`server_id`、`capacity` 整数。`power` 为 `int64`。`name` 字符串 |
| `Member` | 展开公共角色标识 `server_id`、`origin_server_id`、`role_id`。`office`（`1` 成员、`2` 副团长、`3` 军团长）、`level` 整数。`power` 为 `int64`。`joined`、`last_login_at` 为时间字符串 |
| `LegionInfo` | `free_join` 布尔值、`announcement?` 字符串 |
| `JoinApplication` | `application?`、`check_legion?` 军团 ID 数字，`join_after?` 为 Unix 秒，`check_day?`、`donation_day?` 为上海自然日 `YYYYMMDD`，`donated?` 为 `int64` |
| `ImperialEvent` | `week` 为上海周一 `YYYYMMDD`。`registration?`、`room?`、`auction?` 分别为 `Registration`、`WarRoom`、`AuctionHouse`。`ranking?` 为军团 ID 数字数组。`regent?` 为十进制字符串。`odds_bp?` 按军团 ID 十进制字符串索引为整数。`remaining_prediction_tickets` 为 `int64` |
| `Registration` | `Legion` 为军团 ID 数字。`Signed` 为 Unix 微秒。`Seed` 为整数。`Roster` 为公共角色标识数组。`Excluded?` 以角色 ID 十进制字符串索引布尔值 |
| `WarRoom` | `Index`、`StartRank` 整数，`Members` 为军团 ID 数组，`Phase` 为 `friday`、`saturday` 或 `final`，`Start`、`End`、`PickedAt` 为 Unix 秒，`Camp` 为军团 ID 到营地 ID 映射，`Teams` 为角色 ID 到 `WarTeam` 映射，`Nodes` 为节点 ID 到 `Holding` 映射，`Scores` 为军团 ID 到 `WarScore` 映射，`Gates` 为城门 ID 到剩余耐久数值映射，`Tokens` 为军团 ID 到令牌数映射，`Contributions` 为角色 ID 到 `Contribution` 映射，`First` 为字符串到布尔值映射，`Cooldowns` 为字符串到 Unix 秒映射，`Winner` 为胜者军团 ID 数字，`Frozen` 为布尔值 |
| `WarTeam` | `Role` 公共角色标识，`Legion` 为军团 ID 数字，`Units` 为 `SquadUnit[]`，`Conditions` 为字符串到浮点数的映射数组，`Version`、`At`、`Moving`、`Equipment`、`GateTarget` 为字符串，`Arrival`、`RespawnAt`、`Died`、`RepairAt`、`NextHit`、`GateAt` 为 Unix 秒，`Accelerated`、`EquipRank`、`Durability`、`Uses`、`GateBonus` 为整数 |
| `Holding` | `Legion` 为军团 ID 数字。`Since`、`Counted` 为 Unix 秒 |
| `WarScore` | `Points`、`GateDamage`、`Different`、`HallSeconds` 为整数 |
| `Contribution` | `Role` 为公共角色标识。`Points`、`Hall`、`GateDamage` 为整数。`Reached` 为 Unix 秒 |
| `AuctionHouse` | `Legion` 为军团 ID 数字。`Eligible` 为 `Contribution[]`。`Lots` 为 `AuctionLot[]` |
| `AuctionLot` | `ID` 字符串，`Buyer` 公共角色标识（无人出价时为零值），`Price` 为 `int64`，`Done` 布尔值 |

上述按整数 ID 索引的映射在 JSON 中使用十进制字符串键。`WarRoom`、`WarTeam` 等直接序列化的对象可能包含零值或 `null`。当前响应的 `replay` 出现在军团首领挑战。主动皇城命令返回状态对象。

| HTTP | 业务码 | 含义 |
|---|---|---|
| 401 | `40185` | 未登录游戏 |
| 400 | `40085` | 军团或皇城参数无效 |
| 403 | `40385` | 缺少军团操作或参赛资格 |
| 404 | `40485` | 找不到军团或赛事记录 |
| 409 | `40985` | 军团、编队或赛事条件未达 |
| 409 | `40986` | 请求号或赛事状态冲突 |
| 409 | `40987` | 资产余额不足 |
| 500 | `50085` | 军团服务暂不可用 |

## 商业化与支付

<a id="api-post-api-game-v1-liveops-commercial"></a>

### POST /api/game/v1/liveops.commercial

获取商品、VIP、战令、月卡、店铺和榜单，或执行领奖与虚拟资产购买。需要角色会话。`request_id` 在写操作中必填，为 1 至 64 字节的 ASCII 标识，只允许字母、数字、`_`、`-`、`:`、`.`。相同编号与相同参数返回原回执。`key`、`kind` 为字符串，分别最多 128、64 字节。`tier`、`day` 为非负整数，`count` 为非负 int64，按动作使用下表字段。

| `action` | 请求字段 | 成功 `data` |
| --- | --- | --- |
| `products` | 无 | 商品数组，每项为下方的商品对象。 |
| `status` | 无 | `net_paid_fen` 为实付净额（分），`vip` 为 VIP 对象，`pass` 为本期战令的字符串键至 int64 值映射，`Silver`、`Supreme` 为两类月卡窗口数组或 `null`。 |
| `shop` | `key` 可填 `shop_id`，省略时查询全部 | 店铺对象数组。每项含 `shop_id`、`name`、`min_vip`、`offers`。货架项含 `offer_id`、`price`、`grants`、`period`、`limit`、`min_server_day`、`min_vip`、`remaining`、`available`。`available` 反映解锁和限购，余额在购买时校验。 |
| `ranking` | `key` 可填榜单 ID 或返回的 `period`，省略时返回最近可见榜单 | 榜单数组或 `null`。每榜含 `board`、`period`、`starts_at`、`ends_at`、`settles_after`、`metric`、可选 `featured` 武将配置 ID 数组、`leaders` 榜单条目数组或 `null`。每条目含 `role`（整数 `server_id`、`origin_server_id`、`role_id`）、整数 `score`、`reached_micros`（Unix 微秒）及可选 `rank`。每榜最多 80 条。 |
| `claim` | `request_id`、`kind`，另见领奖分支 | 实际到账的资产数组，可为空。 |
| `shop_buy` | `request_id`、`key` 为 `offer_id`、`count` 为正整数 | `{"remaining":9,"grants":[{"item_id":"normal_recruit_token","quantity":1}]}`。库存扣款与购得奖励按整单结算。 |

领奖按配置提供的档位与 ID 传参。`kind=vip` 用 `tier` 指定 VIP 等级。`first` 用 `tier` 指定首充档。`first_day` 在首充档之外传 `day` 指定后续奖励日。`card` 用 `key` 指定 `silver_card` 或 `supreme_card`。`fund` 用 `tier` 指定成长基金配置中的主公等级。`pass` 用 `tier` 指定战令等级，`key` 为 `free`、`premium` 或 `plus`。`consecutive` 用 `key` 选择 `treasure_yuxi` 或 `mount_chitu`。已领取的奖励换新编号再次申请会返回 `40992`。

商品对象的 `sku_id`、`name`、`purchase_period`、`track`、`prerequisite_sku` 为字符串。`price_fen`、`purchase_limit`、`server_day`、`days` 为整数。`excludes_same_day_skus` 为字符串数组或 `null`。`grants`、`on_purchase`、`daily` 为可选资产数组。`active_effect.city_resources_bp` 为整数基点。`milestones` 为数组或 `null`，元素是 `{"account_level":30,"Grants":[...]}`，保留 `Grants` 的大小写。VIP 对象含整数 `vip`、`rmb`、`stamina_buys`、`quick_afk`、`dungeon_buys`，数值 `afk_bonus`，可选 `unlocks` 对象和 `free_once` 资产数组，以及 `vip_offer`，其字段为 `Currency`、`Price`、`Limit`、`Period`、`Grants`。战令 `pass` 常用键为 `experience`、`sku:season_pass_base`、`sku:season_pass_plus`、`sku:season_pass_upgrade` 和 `pass:<track>:<tier>`。月卡窗口字段为 `Start`、`End`（RFC 3339）及 `BonusBP`（整数基点）。

榜单 ID 为 `open_server_recharge_rank`、`weekly_recharge_rank`、`weekly_consumption_rank`、`merge_server_emperor_rank` 和 `opening_day_1` 至 `opening_day_7`。资产数组条目均为 `{"item_id":"物品配置ID","quantity":整数}`。数值和分档对应 [商品与 VIP](../configs/vip_commercial.json)、[货架](../configs/shops.json)、[运营榜单](../configs/liveops_events.json)。

最小请求。

```json
{"action":"status"}
```

成功 `data`。无月卡、无战令记录时的示例。

```json
{"net_paid_fen":0,"vip":{"vip":0,"rmb":0,"stamina_buys":2,"quick_afk":1,"dungeon_buys":0,"afk_bonus":0,"vip_offer":{"Currency":"","Price":0,"Limit":0,"Period":"","Grants":null}},"pass":{},"Silver":null,"Supreme":null}
```

业务错误（HTTP/业务码）。`401/40191` 请求上下文缺少角色，`400/40091` 请求参数无效，`409/40991` 领取、购买或活动条件未达成，`409/40992` 订单、请求或领取键冲突，`404/40491` 商业化记录不存在，`409/40993` 资产不足，`503/50391` 商业化暂不可用，`500/50091` 服务异常。公共鉴权与 JSON 错误见前文。

## 聊天、好友与跑马灯

<a id="api-post-api-game-v1-liveops-chat"></a>

### POST /api/game/v1/liveops.chat

需要角色会话。`action` 必填。写操作的 `request_id` 为 1 至 64 字节的 ASCII 标识，字符集为字母、数字、`_`、`-`、`:`、`.`。同编号同参数返回已有结果。`peer_role_id`、`message_id`、`before` 是十进制字符串，底层为正 int64。`channel`、`text` 为字符串。`text` 去除两端空白后按字符计数，当前上限 160。

| `action` | 请求字段 | 成功 `data` |
| --- | --- | --- |
| `send` | `request_id`、`channel`、`text`。`whisper` 必填 `peer_role_id`，`world`、`legion` 省略该字段 | `message` 对象。服务端受理与对其他玩家送达是两个状态，发送响应仅确认受理。 |
| `history` | `channel`，私聊必填 `peer_role_id`。`before` 可填上页 `next` | `messages` 按消息 ID 降序，每页最多 40 条。可选 `next` 是用于查询更早消息的游标。频道包括 `world`、`legion`、`whisper`、`system`。 |
| `contacts` | 无 | `contacts` 联系关系数组。 |
| `invite`、`accept`、`block`、`unblock`、`remove` | `request_id`、`peer_role_id` | `contacts` 包含本次变更后的一个联系关系对象。 |
| `appeal` | `request_id`、本角色有审核记录的 `message_id` | `{"status":"appealed"}`。 |

联系关系对象含字符串 `peer_role_id` 和布尔 `friend`、`incoming`、`outgoing`、`blocked`。空的 `contacts` 或 `messages` 省略，数据可为 `{}`。消息对象含字符串 `message_id`、`channel`、`text` 和 RFC 3339 `sent_at`，可选字符串 `sender_role_id`、`peer_role_id`、`nickname`，以及 `system` 频道的 `notice`（结构见流接口）。目前世界发言和陌生人私聊要求主公等级至少 20，世界发言间隔为 3 秒，私聊间隔为 1 秒。军团频道要求成员身份。私聊和联系操作受双方拉黑、限额和频率约束。

最小请求。

```json
{"action":"send","request_id":"chat-001","channel":"world","text":"大家好"}
```

成功 `data`。

```json
{"message":{"message_id":"400000000100","channel":"world","sender_role_id":"400000000000","nickname":"主公甲","text":"大家好","sent_at":"2026-12-02T08:00:00Z"}}
```

业务错误（HTTP/业务码）。`401/40101` 角色未登录，`400/46001` 聊天参数无效，`403/46003` 频道或联系权限不足，`429/46009` 频率、好友或黑名单限额，`404/46004` 消息或联系人不存在，`409/46005` 请求号已对应其他内容，`500/56999` 聊天服务异常。公共鉴权与 JSON 错误见前文。

<a id="api-get-api-game-v1-liveops-stream"></a>

### GET /api/game/v1/liveops.stream

使用同一角色会话发起 WebSocket 升级。生产环境使用 `wss://`。可选查询参数 `notices=0` 关闭此次连接的跑马灯，普通聊天仍可接收。服务器使用默认同源检查，请求若提供 `Origin`，其主机须与请求 `Host` 一致。客户端使用 WebSocket 库生成 `Sec-WebSocket-Key`，版本为 `13`。接口无 JSON 请求体，无必选子协议。

```http
GET /api/game/v1/liveops.stream HTTP/1.1
Host: game.example.com
Authorization: Bearer <role_session_token>
Connection: Upgrade
Upgrade: websocket
Sec-WebSocket-Version: 13
Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==
```

升级成功返回 HTTP `101 Switching Protocols`。随后服务端以文本帧发送单个消息 JSON，不使用 HTTP 的响应信封。普通聊天与历史接口的 `message` 使用同一结构，通知由 `channel:"system"` 与 `notice` 标识。以下是一帧公告。

```json
{"message_id":"400000000101","channel":"system","sender_role_id":"400000000000","nickname":"主公甲","text":"充值风云榜前三名次发生变化","sent_at":"2026-12-02T08:00:00Z","notice":{"kind":"recharge_rank_changed","subject":"weekly_recharge_rank:20261202","entry":"recharge","display_seconds":5}}
```

`notice` 含字符串 `kind`（类型）、`subject`（公告主题标识）、`entry`（跳转入口），以及整数 `display_seconds`。当前类型为 `recharge_rank_changed`、`recruit_red`、`city_mythic_taken`、`terrain_highlight`、`gear_highlight`。服务端按配置间隔派送同一连接的跑马灯，队列拥塞可跳过旧消息。客户端可按 `message_id` 去重，断线后可调用 `history` 补读。普通文本、二进制数据帧不会触发聊天命令，发言走 `liveops.chat`。

服务端每 25 秒验证会话并发送 Ping 控制帧。客户端须回 Pong，Pong 将读取截止延后 60 秒。本接口限制入站消息为 256 字节，超限时协议库发 Close `1009`。非法协议帧可发 Close `1002`。同一角色的新连接可替换旧连接。会话不再有效、连接读写失败、读取超时、服务停止或被替换时连接会关闭。连接满时升级后发 Close `1013`，原因 `chat is full`。其他关闭路径可能直接断开 TCP，客户端应处理无状态码的断线。升级前可收到公共鉴权与合服错误（`401/40101`、`409/40902`、`503/50301`）。WebSocket 握手失败由协议库返回普通 HTTP 错误（如头错误 `400`、Origin 不允许 `403`、升级底层异常 `500`），无业务码。升级后无 JSON 错误信封。

## 任务与红点

<a id="api-post-api-game-v1-liveops-tasks-status"></a>

### POST /api/game/v1/liveops.tasks.status

需要角色会话。读取当天活跃、角色开服任务、开服里程碑、成就与红点。请求无业务字段，可使用 `{}`。`business_day` 为上海日期整数 `YYYYMMDD`，`daily_points` 为当日活跃整数。`opening_day` 从角色创建日按业务日计为第 1 天，`opening_end` 为 RFC 3339 时间，`opening_completed` 为已领取开服任务数。

五个列表字段均为数组。列表项含字符串 `id`，可选字符串 `name`、`metric`，int64 `progress`、`target`，可选整数 `points`、`opens_day`，布尔 `complete`、`open`、`claimed`，以及可选资产数组 `grants`。日常任务以事件完成后自动累计活跃。领取日常宝箱使用 `daily_chests` 中的 `id`。`red_points` 结构与专用红点端点一致。以下响应仅列出部分数组条目，服务端返回完整配置列表。

最小请求。

```json
{}
```

成功 `data`。

```json
{
  "business_day":20261202,
  "daily_points":20,
  "daily_tasks":[{"id":"daily_login","name":"登录","metric":"login","progress":1,"target":1,"points":5,"complete":true,"open":true,"claimed":false}],
  "daily_chests":[{"id":"20","progress":20,"target":20,"complete":true,"open":true,"claimed":false,"grants":[{"item_id":"copper_chest","quantity":2},{"item_id":"normal_recruit_token","quantity":2},{"item_id":"gold","quantity":50}]}],
  "opening_day":1,
  "opening_end":"2026-12-08T16:00:00Z",
  "opening_completed":0,
  "opening_tasks":[],
  "opening_milestones":[],
  "achievements":[],
  "red_points":{"version":1,"groups":[{"id":"daily","count":1,"children":[{"key":"dungeon_attempts","count":0},{"key":"daily_chests","count":1},{"key":"meal","count":0}]}]}
}
```

业务错误（HTTP/业务码）。`401/48001` 请求上下文缺少角色，`400/48002` 任务请求无效，`404/48005` 角色不存在，`500/48999` 任务服务异常。公共鉴权错误见前文。

<a id="api-post-api-game-v1-liveops-tasks-claim"></a>

### POST /api/game/v1/liveops.tasks.claim

需要角色会话。`request_id` 为必填字符串（1 至 64 个可打印 ASCII 字符且无空格），`key` 为必填字符串（1 至 80 个同类字符），`scope` 为下表枚举。可选整数 `day` 仅用于日常宝箱，省略或为 0 时使用当日。显式指定时须等于当前上海业务日。相同请求号和参数重放原回执。奖励已领取时使用新的编号仍可成功，`already_claimed` 为 `true` 且不重复发奖。

| `scope` | `key` |
| --- | --- |
| `daily_chest` | 对应宝箱的活跃积分十进制字符串，如 `"20"`。 |
| `opening_task` | 对应开服任务的 `id`。 |
| `opening_milestone` | 所需已领取开服任务数的十进制字符串。 |
| `achievement` | 对应成就 `id`。领取指定档位时补领同指标不高于该档位的未领成就。 |

`data` 含字符串 `scope`、`key`，日常宝箱返回整数 `day`。`already_claimed`、`grants`、`claims` 为可选字段，履约时用 `grants` 表示合并奖励，`claims` 列出此次结算的奖励键。

最小请求。

```json
{"scope":"daily_chest","key":"20","request_id":"tasks-chest-001"}
```

成功 `data`。

```json
{"scope":"daily_chest","key":"20","day":20261202,"grants":[{"item_id":"copper_chest","quantity":2},{"item_id":"normal_recruit_token","quantity":2},{"item_id":"gold","quantity":50}],"claims":["20"]}
```

业务错误（HTTP/业务码）。`401/48001` 请求上下文缺少角色，`400/48002` 参数或作用域无效，`409/48003` 当前未开放、未完成或日常日期已变更，`409/48004` 相同请求编号对应其他请求参数，`404/48005` 角色或奖励不存在，`500/48999` 任务服务异常。公共鉴权与 JSON 错误见前文。

<a id="api-post-api-game-v1-liveops-redpoints-status"></a>

### POST /api/game/v1/liveops.redpoints.status

需要角色会话。请求无业务字段，可使用 `{}`。`version` 为红点版本 int64，`groups` 为分组数组。每组的 `id` 是字符串分组标识，`count` 为子项计数之和，`children` 包含字符串 `key` 和整数 `count`，零计数的配置子项也返回。活动通用引擎可领取数从 `activity.command` 的 `list` 单独读取。

`social.legion_invite` 为军团审批入口的兼容键。团长和副团长看到本团待审批的申请数，其余角色返回 0。`growth.codex_reward` 当前为 0，点将录提供收录与属性预览。

最小请求。

```json
{}
```

成功 `data`。

```json
{
  "version":1,
  "groups":[
    {"id":"daily","count":1,"children":[{"key":"dungeon_attempts","count":0},{"key":"daily_chests","count":1},{"key":"meal","count":0}]},
    {"id":"events","count":0,"children":[{"key":"liveops_claim","count":0},{"key":"rank_mail","count":0},{"key":"pass_reward","count":0}]},
    {"id":"growth","count":0,"children":[{"key":"hero_upgrade","count":0},{"key":"codex_reward","count":0}]},
    {"id":"social","count":0,"children":[{"key":"friend_request","count":0},{"key":"legion_invite","count":0},{"key":"mail_unread","count":0}]}
  ]
}
```

业务错误（HTTP/业务码）。`401/48001` 请求上下文缺少角色，`400/48002` 任务请求无效，`404/48005` 角色不存在，`500/48999` 任务服务异常。公共鉴权错误见前文。

## 通用活动

<a id="api-post-api-game-v1-activity-command"></a>

### POST /api/game/v1/activity.command

需要角色会话。`action` 为必填字符串。`activity_id`、`request_id`、`key` 使用 1 至 64 字节的 ASCII 标识，字符集为字母、数字、`_`、`-`、`:`、`.`。`quantity` 为非负 int64，省略等于 0。写动作必须携带 `activity_id` 和 `request_id`，并按下表选择 `key` 或 `quantity`。同角色同编号同参数返回原回执。回执查询可在活动窗口关闭后读取已提交的结果。

| `action` | 请求字段与适用模板 | 成功 `data` |
| --- | --- | --- |
| `list` | 只传 `action` | `activities` 数组和总 `claimable_count`。 |
| `claim` | `key` 为 `task_ladder` 的任务、`online_reward` 的在线档或 `wheel` 的抽数里程碑 ID。省略 `quantity`。 | 写操作回执，内层 `data` 为 `{"id":"online_5m","rewards":[{"item_id":"copper","quantity":1000}]}` 一类对象。 |
| `check_in` | `task_ladder` 且启用签到。省略 `key`、`quantity`。 | 写操作回执，内层 `data` 为 `{"signed_today":true}`。每天一次。 |
| `heartbeat` | `online_reward`。省略 `key`、`quantity`。 | 写操作回执，内层 `data` 为整数 `seconds`（当日累计）和 `credited_seconds`（本次入账）。首次只设置时间锚点，随后按服务端心跳间隔和配置的单次时长上限入账。 |
| `draw` | `wheel`。省略 `key`。`quantity` 为 1 或 10，省略时为 1。 | 写操作回执，内层 `data` 含整数 `draws`、`free_remaining`，以及 `outcomes`。每次抽奖结果含整数累计序号 `draw`、布尔 `pity` 和资产数组 `rewards`。先消耗当天免费次数，其余按单抽成本结算。 |
| `exchange` | `exchange_shop`。`key` 为商品 ID。`quantity` 为正整数，省略时为 1。 | 写操作回执，内层 `data` 含 `id`、`quantity`、`remaining`、合计 `costs`、合计 `rewards`。 |
| `receipt` | 只传 `action`、`request_id` | 返回该写操作保存的原回执，`action` 为原动作。 |

写操作回执含字符串 `request_id`、`activity_id`、`action`、`cycle_key` 和上述内层 `data` 对象。列表只包含当前窗口内的活动。每项含 `id`、`name`、`template`、`window`、可选 `activity_gate`、`claimable_count` 和 `data`。`window` 含字符串 `key` 和 RFC 3339 `start_at`、`end_at`，窗口包括起点且不包括终点。`claimable_count` 统计满足门槛、尚未领取的奖励项，活动级门槛未满足时该活动计数为 0。兑换商品用各自的 `available` 展示，计数不含可兑换商品、可抽奖或签到次数。

| 列表项 `template` | 列表项 `data` 字段 |
| --- | --- |
| `task_ladder` | `sign_in`、`signed_today` 为布尔值。`tasks` 每项含 `id`、`condition`、`rewards` 和布尔 `claimed`。 |
| `online_reward` | `seconds` 为当前业务日累计在线秒数。`tiers` 每项含 `id`、门槛 `seconds`、`rewards`、布尔 `claimed`、`claimable`。 |
| `wheel` | `draws`、`free_remaining`、可选 `pity_in` 是整数，`cost` 为单抽资产条目。`pool`、可选 `pity_pool` 的每项含整数 `weight` 和 `rewards`。可选 `unlock_gate` 为条件结果。`milestones` 每项含 `id`、门槛 `draws`、`rewards`、布尔 `claimed`、`claimable`。 |
| `exchange_shop` | `offers` 每项含 `id`、`costs`、`rewards`、整数 `limit`、`remaining`、可选 `require` 条件结果和布尔 `available`。`available` 反映门槛和剩余额度，实际库存余额在提交时校验。 |

条件结果是递归对象。原子项含字符串 `operator`、`metric`、可选 `subject`，int64 `value`、`target`，以及布尔 `met`。`operator` 为 `sum`、`count`、`max`、`distinct_days` 或 `state`。组合项含 `value`（为 0）、汇总布尔 `met`，以及 `all` 或 `any` 子条件数组。列表判断使用存量状态与已结算的业务事件，客户端可直接用 `met` 展示门槛。配置入口见 [活动配表](../configs/activities.json)。

最小成功请求。

```json
{"action":"heartbeat","activity_id":"daily_online_welfare","request_id":"online-001"}
```

首次心跳的成功 `data`。

```json
{"request_id":"online-001","activity_id":"daily_online_welfare","action":"heartbeat","cycle_key":"daily:20261202","data":{"seconds":0,"credited_seconds":0}}
```

业务错误（HTTP/业务码）。`401/49401` 请求上下文缺少角色，`400/49402` 参数、动作或流水无效，`409/49403` 活动未开放、门槛未达成或奖项未解锁，`404/49404` 活动、条目或回执不存在，`409/49405` 请求编号冲突、已领取、已签到或超限购，`409/49406` 所需资产不足，`500/49499` 活动服务异常。公共鉴权与 JSON 错误见前文。

<a id="server-signed-routes"></a>

## 服务端签名入口

<a id="api-post-api-game-v1-liveops-payment"></a>

### POST /api/game/v1/liveops.payment

支付服务内部签名回调。由已配置支付侧调用。只接收单个 JSON 对象，最大 32 KiB。`X-Game-Payment-Signature` 为 `v1=<64位十六进制>`，签名为以 `GAME_PAYMENT_SIGNING_KEY` 计算的 HMAC-SHA256，签名输入为 UTF-8 字节前缀 `sanguo-payment-v1\n` 紧接请求原始正文。这里的 `\n` 表示一个换行字节。

`event` 为 `paid` 或 `refunded`。`channel`、`order_id`、`sku_id` 为 ASCII 标识，长度上限依次为 32、128、64。角色字段内三个 ID 均为正 int64 JSON 数字。`paid_fen` 是原订单实付分且必须匹配商品价。时间均为 RFC 3339，`issued_at` 须在服务器时间前后五分钟内，`paid_at≤issued_at`。付款省略 `refund_at`。全额退款提供与原订单一致的金额、商品、角色和付款时间，并满足 `paid_at≤refund_at≤issued_at`。渠道与订单号共同去重，重复合法通知可返回订单当前状态。

最小请求（`issued_at` 应替换成实际回调签发时间并据此签名）。

```json
{"event":"paid","channel":"gateway","order_id":"p-001","sku_id":"jade_6","role":{"server_id":1001,"origin_server_id":1001,"role_id":400000000000},"paid_fen":600,"paid_at":"2026-12-02T08:00:00Z","issued_at":"2026-12-02T08:00:00Z"}
```

成功 `data`。

```json
{"channel":"gateway","order_id":"p-001","state":"paid"}
```

`state` 为 `paid` 或 `refunded`。业务错误（HTTP/业务码）为 `400/40091` 正文无法读取、参数、时间或商品校验失败，`413/41391` 正文超限，`401/40192` 通知签名不合法，`503/50391` 签名密钥未配置或区服切换，`409/40991` 支付条件或商品限购不满足，`409/40992` 原订单信息冲突，`404/40491` 角色或原订单记录不存在，`409/40993` 资产不足，`500/50091` 商业化服务异常。

<a id="api-post-api-game-v1-liveops-chat-review"></a>

### POST /api/game/v1/liveops.chat.review

审核服务内部签名接口。`message_id` 为 int64 十进制字符串，`reviewer` 为 ASCII 审核员标识（1 至 64 字节），`role` 为 `moderator` 或 `review_supervisor`，`decision` 为 `allow` 或 `remove`，`expires_at` 为 Unix 秒，须介于当前秒和当前秒加 300 之间。

`X-Review-Signature` 为 HMAC-SHA256 的 URL-safe Base64 无填充编码。以 `GAME_CHAT_REVIEW_KEY` 为密钥，签名消息为 UTF-8 前缀 `sanguo:chat-review\n` 紧接服务端按结构重编码的紧凑 JSON，字段顺序为 `message_id`、`reviewer`、`role`、`decision`、`expires_at`。`\n` 表示一个换行字节。相同审核员重复提交同一决定可以成功，改变决定或审核员冲突。放行时仍校验当下的频道权限。

最小请求（替换有效的 `expires_at` 后据此签名）。

```json
{"message_id":"400000000100","reviewer":"moderator-01","role":"moderator","decision":"allow","expires_at":1796198640}
```

成功 `data`。

```json
{"status":"reviewed"}
```

业务错误（HTTP/业务码）。`503/56000` 审核签名密钥未配置，`401/40101` 签名错误或已过期，`400/46001` 审核参数无效，`403/46003` 审核或送达权限不足，`429/46009` 操作受限，`404/46004` 未找到审核记录或联系人，`409/46005` 已作出其他审核决定，`500/56999` 服务异常。公共 JSON 错误见前文。

## 运维探针

<a id="api-get-healthz"></a>

### GET /healthz

公开存活探针，无查询参数或请求体。成功 `data` 含 `service:string`、`server_id:integer` 和 `configs`，后者记录常驻配表仓的名册、锦囊和社稷档位数量。

```json
{"service":"gameserver","server_id":1001,"configs":{"generals":280,"stratagems":20,"city_tiers":5}}
```

<a id="api-get-readyz"></a>

### GET /readyz

主服启动器注册的公开就绪探针，无查询参数或请求体。检查 MySQL 和 Redis。依赖未就绪返回 HTTP 503、业务码 `50301`。

```json
{"ready":true}
```
