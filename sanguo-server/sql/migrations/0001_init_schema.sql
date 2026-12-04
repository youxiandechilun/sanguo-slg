-- 三国轻度融合型 SLG 手游 — 核心 MySQL 8.0 初始化建表脚本
-- 设计原则：
-- 1. 所有业务表统一携带 server_id + 全局唯一主键，确保后期滚服平滑合服零重构
-- 2. 24 条深度养成线使用 JSON 扩展字段承载，避免 50 张碎表联查
-- 3. 财务/货币/抽卡资产全部走事务落盘与独立流水账本

CREATE DATABASE IF NOT EXISTS sanguo_slg DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE sanguo_slg;

-- 1. 区服元信息表（支撑单服 30~80 人小生态滚服与后期合服路由）
CREATE TABLE IF NOT EXISTS game_servers (
    server_id            INT          NOT NULL PRIMARY KEY,
    server_name          VARCHAR(64)  NOT NULL,
    status               TINYINT      NOT NULL DEFAULT 1 COMMENT '1=正常 2=维护 3=已合服',
    merged_into_server_id INT         NULL COMMENT '合服后指向的目标区服 ID',
    opened_at            DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at           DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 2. 玩家主表（主公等级硬限制武将/装备/兵营等级上限；支持万亿级 BIGINT 战力）
CREATE TABLE IF NOT EXISTS players (
    player_id       BIGINT       NOT NULL PRIMARY KEY COMMENT '雪花全局唯一 ID',
    server_id       INT          NOT NULL,
    account_id      VARCHAR(128) NOT NULL,
    nickname        VARCHAR(64)  NOT NULL,
    level           INT          NOT NULL DEFAULT 1 COMMENT '主公账号等级(Lv.1~200)，硬限制武将等级上限',
    account_exp     BIGINT       NOT NULL DEFAULT 0 COMMENT '主公账号经验',
    power           BIGINT       NOT NULL DEFAULT 0 COMMENT '全队综合战力（支持万亿/京级）',
    dragon_jade     BIGINT       NOT NULL DEFAULT 0 COMMENT '龙璧（直充硬币，计入充值榜）',
    gold            BIGINT       NOT NULL DEFAULT 0 COMMENT '元宝',
    copper          BIGINT       NOT NULL DEFAULT 0 COMMENT '铜钱',
    sheji_coins     BIGINT       NOT NULL DEFAULT 0 COMMENT '社稷币',
    legion_id       BIGINT       NOT NULL DEFAULT 0,
    main_stage_id   INT          NOT NULL DEFAULT 1,
    adv_pity_cnt    INT          NOT NULL DEFAULT 0 COMMENT '高级招募馆 200 抽保底计数（仅常规弱红）',
    global_growth   JSON         NULL COMMENT '全局外围养成线（图鉴/列传共鸣/官职/太学院/红颜/军师）',
    created_at      DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_server_account (server_id, account_id),
    INDEX idx_server_power (server_id, power DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 3. 玩家独立武将实例表（品阶永久固定不可升品；不同品阶同源名将可自由同队上阵）
CREATE TABLE IF NOT EXISTS player_generals (
    id              BIGINT       NOT NULL PRIMARY KEY,
    server_id       INT          NOT NULL,
    player_id       BIGINT       NOT NULL,
    general_cfg_id  INT          NOT NULL,
    level           INT          NOT NULL DEFAULT 1 COMMENT '全6档统一封顶Lv.200，硬受主公等级限制',
    break_tier      INT          NOT NULL DEFAULT 0 COMMENT '突破品阶（统一封顶18阶）',
    cultivation     INT          NOT NULL DEFAULT 0 COMMENT '同品冲天重数（全6档统一封顶15重天，不跨品阶）',
    passive_lv      INT          NOT NULL DEFAULT 1 COMMENT '天赋被动等级',
    ult_lv          INT          NOT NULL DEFAULT 1 COMMENT '专属大招等级',
    stratagem_id    INT          NOT NULL DEFAULT 0 COMMENT '自由锦囊槽（1槽随时装卸）',
    growth_json     JSON         NULL COMMENT '单体养成模块（四件套/精炼/洗练/宝石/专武/将印/战马/宝物/天赋）',
    updated_at      DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_player_general (player_id, general_cfg_id),
    INDEX idx_server_player (server_id, player_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 4. 独立镜像编队表（主线 / 社稷 / 大逃杀 / 皇城战 互不锁将）
CREATE TABLE IF NOT EXISTS player_formations (
    id              BIGINT       NOT NULL PRIMARY KEY,
    server_id       INT          NOT NULL,
    player_id       BIGINT       NOT NULL,
    mode            VARCHAR(32)  NOT NULL COMMENT 'pve | arena | sheji | sandtable | imperial',
    slots_json      JSON         NOT NULL COMMENT '4x3 网格槽位数组 [{row,col,general_cfg_id}]',
    baked_power     BIGINT       NOT NULL DEFAULT 0,
    updated_at      DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_player_mode (player_id, mode),
    INDEX idx_server_mode (server_id, mode)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 5. 背包与道具/碎片/锦囊库存表
CREATE TABLE IF NOT EXISTS player_items (
    player_id       BIGINT       NOT NULL,
    server_id       INT          NOT NULL,
    item_cfg_id     INT          NOT NULL,
    amount          BIGINT       NOT NULL DEFAULT 0,
    updated_at      DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (player_id, item_cfg_id),
    INDEX idx_server_player (server_id, player_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 6. 社稷·百城争霸城池归属表（单服 100 城，严格限制单人最多占 1 城）
CREATE TABLE IF NOT EXISTS sheji_cities (
    server_id        INT          NOT NULL,
    city_id          INT          NOT NULL COMMENT '1..100',
    tier             VARCHAR(16)  NOT NULL COMMENT 'mythic | legend | epic | rare | normal',
    owner_player_id  BIGINT       NULL COMMENT 'NULL 表示中立无主城',
    occupied_at      DATETIME     NULL,
    shield_until     DATETIME     NULL COMMENT '30 分钟免战保护罩截止时间',
    fatigue_start_at DATETIME     NULL COMMENT '高阶城连续占满 4 小时开始叠加驻守疲惫',
    updated_at       DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (server_id, city_id),
    UNIQUE KEY uk_server_single_owner (server_id, owner_player_id) COMMENT '数据库层硬兜底：单人最多占 1 城'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 7. 小精军团表（5~8 人军团，参与每周皇城八强晋级赛）
CREATE TABLE IF NOT EXISTS legions (
    legion_id       BIGINT       NOT NULL PRIMARY KEY,
    server_id       INT          NOT NULL,
    legion_name     VARCHAR(64)  NOT NULL,
    leader_id       BIGINT       NOT NULL,
    max_members     TINYINT      NOT NULL DEFAULT 8,
    total_power     BIGINT       NOT NULL DEFAULT 0,
    created_at      DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_server_legion_name (server_id, legion_name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS legion_members (
    legion_id       BIGINT       NOT NULL,
    player_id       BIGINT       NOT NULL,
    server_id       INT          NOT NULL,
    role            TINYINT      NOT NULL DEFAULT 1 COMMENT '1=成员 2=副团长 3=团长',
    joined_at       DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (legion_id, player_id),
    UNIQUE KEY uk_player_unique (player_id),
    INDEX idx_server_legion (server_id, legion_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 8. 九州沙盘 3 天大逃杀赛季记录表（高频地图格放 Redis，此表落盘赛季与归档）
CREATE TABLE IF NOT EXISTS sandtable_seasons (
    season_id       BIGINT       NOT NULL PRIMARY KEY,
    server_id       INT          NOT NULL,
    status          TINYINT      NOT NULL DEFAULT 1 COMMENT '1=报名中 2=进行中 3=已结算',
    real_players    INT          NOT NULL DEFAULT 0,
    ai_bots         INT          NOT NULL DEFAULT 0,
    weather_queue   JSON         NULL COMMENT '观星台 24 小时天气预报队列',
    started_at      DATETIME     NULL,
    ended_at        DATETIME     NULL,
    INDEX idx_server_status (server_id, status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 9. 战报索引表（大体积回放 JSON 建议压缩后存 OSS/MinIO 或独立归档表）
CREATE TABLE IF NOT EXISTS battle_reports (
    report_id       BIGINT       NOT NULL PRIMARY KEY,
    server_id       INT          NOT NULL,
    scene_type      VARCHAR(32)  NOT NULL COMMENT 'pve | arena | sheji | sandtable | imperial',
    attacker_id     BIGINT       NOT NULL,
    defender_id     BIGINT       NOT NULL,
    winner_side     TINYINT      NOT NULL COMMENT '0=攻方胜 1=守方胜',
    replay_url      VARCHAR(255) NULL,
    summary_json    JSON         NULL,
    created_at      DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_attacker (server_id, attacker_id, created_at DESC),
    INDEX idx_defender (server_id, defender_id, created_at DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 10. 货币与充值流水账本（只增不改，用于财务对账与反作弊审计）
CREATE TABLE IF NOT EXISTS currency_ledger (
    id              BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    server_id       INT          NOT NULL,
    player_id       BIGINT       NOT NULL,
    currency_type   VARCHAR(32)  NOT NULL COMMENT 'gold | copper | sheji_coins',
    delta           BIGINT       NOT NULL,
    balance_after   BIGINT       NOT NULL,
    reason          VARCHAR(64)  NOT NULL COMMENT 'gacha | stage_sweep | sheji_reward | gm_grant | iap',
    ref_id          VARCHAR(64)  NULL,
    created_at      DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_player_time (server_id, player_id, created_at DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 默认初始化首个测试服
INSERT IGNORE INTO game_servers (server_id, server_name, status, opened_at, created_at)
VALUES (1001, '一区·群雄逐鹿', 1, UTC_TIMESTAMP(), UTC_TIMESTAMP());
