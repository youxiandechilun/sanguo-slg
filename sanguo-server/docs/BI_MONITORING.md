# 游戏主服 BI 与监控

游戏主服将日报、跨玩法事件和 Prometheus 文本指标挂在私有运营监听器。现有数据库依次应用 `0016_operation_batches.sql` 至 `0020_bi_world_events.sql`。部署时配置 `GAME_OPERATIONS_ADDR` 为显式环回地址和端口，例如 `127.0.0.1:28096`，并设置 `GAME_OPERATIONS_KEY`、`GAME_OPERATIONS_OPERATOR`。运营密钥至少 32 字节。各读入口都使用 `Authorization: Bearer <运营密钥>`，可由本机采集器访问。三项运营设置为空时，监听器、HTTP 观测及实时事件采集处于关闭状态。

## 日报

`POST /api/ops/v1/bi.summary` 接收 `{"origin_server_id":1001,"day":"2026-12-04"}`。每次读取一个原区、一个上海业务日。MySQL 在一个只读一致性快照中读取，BI 和积压查询共用独立的两连接连接池。不存在的原区返回 404，无效或未来日期返回 400，查询超时或数据库故障返回 503。`as_of_utc` 记录查询开始时刻，`day_complete` 表示查询时该业务日是否结束。

| 字段 | 定义 |
| --- | --- |
| `active_roles` | 当日正式选择角色成功的去重角色数。活动事实按 `(origin_server_id, role_id, day_key)` 去重，重登和切回同一个角色不会新增一条。 |
| `created_roles` | 当日创建角色数，包含已移入冷档的角色。不同原区的两个角色分别计数。 |
| `returned_day_1`、`returned_day_7` | 创角队列中，分别于上海业务日 D+1、D+7 成功选择原角色的角色数。观察日未结束时是 `null`。 |
| `paid_orders`、`paying_roles`、`gross_paid_fen` | 按渠道已确认付款发生日归集已在游戏入账的订单数、去重付费角色数和实付分。晚到通知可能回补过去业务日。 |
| `refunded_orders`、`refunded_fen`、`net_paid_fen` | 按渠道已确认全额退款发生日统计已提交退款，并用当日实付分减去当日退款分。跨日全额退款可能令当天净额为负。货币合计使用十进制字符串保留整数精度。 |
| `campaign_first_clears` | 按关卡及星级汇总主线首次通关回执，同时累加战报 tick 和攻击方阵亡单位。扫荡、重复通关和请求重放不会重复增加首次通关数。 |
| `growth_operations` | 养成模块的已提交回执数，包含升级以及其他提交操作。 |
| `growth_upgrades`、`growth_item_costs` | 对已提交的定阶提升按模块和实际目标阶统计操作数，以及各道具实扣总量。仅记录采集启用后的事实。分期投入与推进值按其原业务口径记录在资产流水中。 |
| `recruit_draws` | 正式招募回执中各招募厅、各品质的结果次数。十连展开十次结果，重放同一教程结果只计一次。`pity_tracked_count` 是记录了是否触发保底的次数，`pity_hit_count` 是保底实际提高品质的次数。旧回执保留抽卡数量，保底信息未知。 |
| `asset_flows` | 按资产和余额池汇总已提交流水明细，包括流入、流出、净量及流水行数。余额池能区分钱包、堆叠等账户范围。 |
| `chat_reviews` | 当日创建和处理的聊天审核案件总数。 |
| `ftue_steps` | 当日完成且记录到起点的引导阶段。返回每阶段完成数、累计用时与最短和最长用时，单位为秒。试玩阶段从创角提交开始，后续阶段从首次可执行的正式状态开始。重新登录沿用原时间，间隔包含离线时间。 |
| `account_level_ups` | 角色等级真实上升时按该次变更最终达到的等级统计。同一结算跨多级产生一条事实。 |
| `first_sheji_occupations` | 按城池统计角色首个正式占城胜利。已有胜利回执的角色沿用既有首占事实。历史回执不生成带推算日期的事件。 |
| `recharge_rank_changes` | 对仍在实时阶段的充值榜，统计前三各档换入角色的次数及换入时榜单龙璧积分合计。沿用支付或退款事务内用于正式公告的前后排行快照。同一角色名次未变时继续沿用当前席位。换空的席位没有换入角色。 |

合服后沿用原区，其 `origin_server_id` 在角色、订单、回执、流水和历史活动中保持稳定。日报只提供聚合值，未返回标识个体的角色 ID、订单号、审核案号、聊天正文、联系方式、凭据或支付回调内容。补采依据正式事务中的记录。历史新手阶段缺失起点时，完成动作只推进游戏状态，保留统计缺口。现有流水可用于对账，日报未开放单角色的余额变更历史。

## 监控

`GET /metrics` 使用同一私有监听及授权，采用 Prometheus 文本格式。应用的游戏监听器继续提供 `/healthz` 和 `/readyz`。

| 指标 | 定义 |
| --- | --- |
| `sanguo_game_http_duration_seconds` | HTTP 路由响应耗时及请求量。标签使用已登记路由与状态类别。WSS 的 `upgrade` 对应连接交接，耗时止于主服交接套接字。 |
| `sanguo_game_stream_connections` | 本进程游戏流处理器中已交接且仍未返回的连接数。 |
| `sanguo_game_schedule_duration_seconds` | 调度任务调用次数和耗时，按登记任务名与成功或失败区分。 |
| `sanguo_game_mysql_up`、`sanguo_game_redis_up` | 采样时依赖是否在探测中答复。 |
| `sanguo_game_chat_outbox_pending`、`sanguo_game_chat_outbox_available` | 未发布聊天及公告记录数，以及该查询是否成功。查询失败时缺省积压值，同时将可用性标为 0。 |
| `sanguo_game_mysql_*connections`、`sanguo_game_mysql_wait_*` | 游戏 MySQL 池的已打开连接、占用连接、等待次数与时长。 |
| `sanguo_game_go_*` | Go 堆对象占用字节数、累计分配字节及对象数，以及当前 goroutine 数。 |

指标仅包含服务端状态和有限维度。HTTP 延迟直方图的累积桶为 5、20、50、100、250 毫秒和 1、5、30 秒。进程重启后重新累计本进程的计数。部署环境中的 Prometheus 定时抓取、告警投递和保留时长需要由实际监控设施配置和验收。

## 跨玩法事件口径

`POST /api/ops/v1/bi.world` 按事件发生时的逻辑服和上海业务日读取，可传 `{"logical_server_id":1001,"day":"2026-12-08","event_kind":"sandtable_score","limit":100}`。默认每页 100 条，上限 200 条。需要下一页时，把响应中的 `next_before` 对象传给请求字段 `before`。事件按 UTC 时间及事件编号倒序。业务标识包括赛季、战区、军团、拍卖标的及合服批次。角色标识仅用于游戏数据库内去重和对账。新事件记录实际加载的静态玩法配置摘要，早于采集的旧合服回执保留原始证据范围，缺失版本时该字段省略。

| 事件 | 可复核的发生条件与字段 |
| --- | --- |
| `sandtable_register` | 正式报名第一次落库时确认原区角色和赛季。配房尚未完成时战区待定，正式配房后才能给报名关联战区。修改报名阵容和请求重放共用同一角色赛季事实。 |
| `sandtable_tactic` | 只有通过游戏校验并实际应用的主动释放才计入。火攻和水攻记录作用起点、施法位置与当时在受影响格内存活且处于驻留的单位。设伏当下未直接作用于敌军，数值为 0。断粮由实际供给线变化触发，并通过实际产生的协助积分体现。 |
| `sandtable_score` | 以游戏账本实际增加的分值为准。地图和结算序号确定 `source_event_id`，并记录首占、驻守、协助、击败流寇或击败其他席位等原因。自动推进和玩家请求内推进均在同一事务保存事实。 |
| `imperial_result` | 皇城榜单结算确认每个军团的战区、实际名次和达到发奖门槛的贡献合计。一支军团在每赛季各记录一次。战区 `top`、`secondary`、`tertiary` 分别对应甲、乙、丙，使用正式房间编号，尾房重分后的名次边界随赛事结算。 |
| `auction_settle` | 有买家的最终成交与购买邮件、分红在同一事务确认。记录赛季、拍卖场、标的编号、标的位、成交元宝、税额和实际分红，覆盖一口价和到时结算。 |
| `merge_commit` | 读取成功合服的正式提交回执，记录批次、所含源区、保留区以及前后流水净额的差值。预览、冻结和撤销状态没有提交事件。 |

本组通过等时分页验证皇城名次，并用正式购买邮件与分红对账拍卖元宝。一口价成交、税和分红分别为 1200、120、1080，到时结算分别为 600、60、540。九州在受控赛季时间领取 10 份正式报名，重复和换键报名仍保持 10 份事实，配房后从正式票券读取战区。正式火攻和水攻都已复验，拒绝与重放只留下两次成功释放，水攻命中 6 个存活单位。逐笔积分实测 21 个来源、3 类原因、合计 127 分，与游戏状态一致。隔离 MySQL 三服和四服演练核对正式合服提交、资产差额 0、配置摘要和重试唯一性。

## 隔离验收

主服对外端口为 `127.0.0.1:18097`，私有运营端口为 `127.0.0.1:28097`。隔离联调使用 `sanguo_delivery_bi_role_test` 和独立 Redis `127.0.0.1:16420`。另用空库 `sanguo_delivery_bi_rebuild_test` 验证依次部署 `0001` 至 `0020`。验收调用了正式创角、选角、WSS、关卡结算、养成升级、教程招募、签名支付与全额退款接口，复测了客户端换键重放和原区独立统计。真实 Redis 连接拒绝和关闭独立 SQL 读池用于验证依赖错误。历史留存使用明示的上海零点 MySQL 测试样本。充值榜测试在 904 原区通过实际支付和全额退款复现了榜首龙璧积分的 `60 → 300 → 60` 换位及第二名单次换入。

新手流程在 905 原区开服首日从创角自然推进至 1-8。重登保留试玩起点及 1-8 战斗快照。后段通过定向运营邮件获得测试材料，在正式养成及关卡入口通过 1-9 至 1-23，主公达到 25 级后正式首占普通城。日报记录七段引导完成与用时，独立的试玩中断和重试保留原起点及同一完成记录。首占去重另用主区高等级阵容夹具，通过正式战斗占领两城并分别重放，首占事实只记录第一次。

单线程 Go HTTP 中间件基准以同一 `ServeMux` 测量启用前后，五次中位数分别为 `177.3 ns/op` 和 `441.9 ns/op`。启用时请求新增 `80 B/op` 和 `1 alloc/op`。这组数据衡量中间件的单次调用开销，与客户端或线上往返延迟使用不同测量口径。

专项复测使用 `go test ./cmd/gameserver -run '^(TestRealPrivateBIAndMonitoring|TestRealBI.*)$' -count=1 -v`，读取 `SANGUO_TEST_BI_GAME_URL`、`SANGUO_TEST_BI_MYSQL_DSN`、`SANGUO_TEST_BI_KEY`、`SANGUO_TEST_BI_PAYMENT_KEY`。隔离合服事务使用 `SANGUO_TEST_BI_MERGE=1`、`SANGUO_MERGE_TEST_DSN`、`SANGUO_MERGE_TEST_DATADIR` 和 `go test ./internal/liveops -run '^TestMergeMySQL(ThreeRealmDelivery|FourRealmDelivery)$' -count=1 -v`。复测、脱敏样本与基准位于 `E:\cangku\games\sanguo-slg\sanguo-client\Logs\DevelopmentCompletion\2026-12-04\`。结果集中在 `bi-final-combined-real.log`、`bi-world-merge-real.log`、`bi-world-go-suite.log`、`bi-world-go-vet.log` 和 `bi-world-go-race.log`。脱敏样本使用 `bi-*-sample*.json`，指标样本为 `bi-prometheus-sample.prom`，基准为 `bi-monitoring-benchmark.log`。
