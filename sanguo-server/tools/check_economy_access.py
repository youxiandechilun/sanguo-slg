"""用首周免费玩法、七种开服星期及嵌套物品发放路径检查策划可达性。"""

from functools import cache


def require(ok: bool, message: str) -> None:
    if not ok:
        raise ValueError(message)


def item_references(node: object):
    if isinstance(node, list):
        for child in node:
            yield from item_references(child)
    if isinstance(node, dict):
        if "item_id" in node:
            yield node["item_id"]
        for value in node.values():
            yield from item_references(value)


def check_free_rewards(tables: dict, generals: dict, other_sources: list) -> None:
    items = {i["item_id"]: i for i in tables["items"]["items"]}
    paid_only = {gid for gid, g in generals.items() if g["quality"] == "gold"}

    @cache
    def terminal_items(item_id: str, ancestors: tuple[str, ...] = ()) -> frozenset:
        require(item_id in items, f"奖励引用未知物品 {item_id}")
        require(item_id not in ancestors, f"箱子循环引用 {'→'.join((*ancestors, item_id))}")
        item = items[item_id]
        members = [*item.get("choices", []), *item_references(item.get("grants", []))]
        if item["kind"] == "general_star_select":
            members.extend(f"general_{gid}" for gid, g in generals.items() if g["quality"] == item["eligible_quality"])
            require(bool(members), f"武将自选条件无匹配：{item_id}")
        if not members:
            return frozenset([item_id])
        leaves = set()
        for member in members:
            leaves.update(terminal_items(member, (*ancestors, item_id)))
        return frozenset(leaves)

    for item_id in items:
        terminal_items(item_id)
    events = tables["liveops_events"]
    vip = tables["vip_commercial"]
    sources = [
        tables["tasks_rewards"], events["opening_daily_contests"], events["merge_participation"],
        [shop["offers"] for shop in tables["shops"]["shops"]],
        [row["free"] for row in vip["pass_rules"]["levels"]],
        vip["first_recharge_tiers"], vip["products"], vip["vip_levels"], vip["vip_special_offers"],
        vip["pass_rules"]["levels"], events["single_order_bonus"],
        *other_sources,
    ]
    for node in sources:
        for item_id in set(item_references(node)):
            for leaf_id in terminal_items(item_id):
                leaf = items[leaf_id]
                if leaf["kind"] in {"general", "general_shard", "exclusive_weapon"}:
                    require(leaf["general_id"] not in paid_only,
                            f"非彩金榜奖励路径 {item_id} → {leaf_id} 可得彩金")
    launch_box = terminal_items("launch_gold_choice")
    require(launch_box == {"general_6401", "general_6101", "general_6202"},
            "开服充值自选箱越出当期范围")


def check_onboarding(tasks: dict, growth: dict, home: dict, pvp: dict) -> None:
    # 可复核的前七日常驻玩法样例：不依赖皇城、沙盘、军团、付费和概率掉落。
    # 七个累计总值只在当日有相关常驻玩法开放时计入；它们是测试输入而非玩家留存预测。
    counters = {
        "main_stages": [20, 24, 28, 32, 36, 40, 45],
        "general_level_ups": [16, 24, 30, 40, 48, 55, 62],
        "normal_draws": [11, 15, 20, 25, 30, 35, 40],
        "formation_battles": [20, 28, 35, 45, 54, 63, 72],
        "afk_claims": [2, 4, 6, 8, 10, 12, 14],
        "equipment_upgrades": [8, 16, 20, 24, 28, 32, 36],
        "barrack_upgrades": [3, 6, 7, 8, 9, 10, 11],
        "equipped_slots": [4, 6, 7, 8, 8, 10, 12],
        "dungeon_clears": [2, 6, 9, 12, 15, 18, 21],
        "collect_or_elite": [2, 5, 9, 12, 15, 18, 21],
        "city_or_afk": [2, 4, 6, 8, 10, 12, 14],
        "equip_or_library": [1, 2, 3, 4, 5, 6, 7],
        "elite_clears": [0, 3, 6, 10, 14, 17, 20],
        "arena_challenges": [1, 3, 5, 6, 7, 8, 9],
        "highest_skill_level": [1, 2, 4, 4, 5, 5, 6],
        "tower_highest_floor": [1, 5, 10, 20, 21, 22, 23],
        "gem_actions_or_campaign_sweeps": [1, 3, 5, 6, 7, 8, 9],
        "chapters_cleared": [2, 2, 2, 3, 3, 4, 4],
        "meal_claims": [2, 4, 6, 8, 10, 12, 14],
        "highest_general_level": [12, 15, 18, 20, 21, 22, 23],
        "bandit_or_elite_clears": [0, 3, 6, 10, 14, 17, 20],
        "account_level": [25, 26, 27, 28, 30, 32, 34],
        "sheji_or_campaign_credit": [20, 60, 120, 220, 360, 400, 440],
        "lifetime_activity_points": [60, 140, 220, 300, 400, 480, 580],
        "rank_or_barrack_advances": [3, 6, 7, 8, 9, 10, 11],
        "mount_actions_or_general_levels": [16, 24, 30, 40, 48, 55, 62],
        "earned_general_shards": [0, 3, 6, 30, 34, 40, 44],
        "distinct_generals_leveled": [2, 2, 3, 3, 3, 4, 4],
        "imperial_or_arena_actions": [1, 3, 5, 6, 7, 8, 9],
        "guild_or_dungeon_actions": [2, 6, 9, 12, 15, 18, 21],
        "claimed_activity_chests": [3, 7, 11, 15, 20, 24, 29],
        "login_days": [1, 2, 3, 4, 5, 6, 7],
    }
    unlock_days = {m["id"]: m["unlock_day"] for m in growth["modules"]}
    levels = counters["account_level"]
    feature_gates = home["feature_gates"]
    def level_day(level: int) -> int:
        return next((day for day, reached in enumerate(levels, 1) if reached >= level), 99)
    earliest = dict(
        campaign=1, recruit=1, meals=1, login=1, activity=1,
        hero_level=unlock_days[1], skill=unlock_days[4], equip=unlock_days[7], barracks=unlock_days[13],
        afk=next(d for d, n in enumerate(counters["main_stages"], 1) if n >= feature_gates["afk"]["clear_stage"]),
        elite=next(d for d, n in enumerate(counters["chapters_cleared"], 1) if n >= feature_gates["elite"]["complete_chapter"]),
        arena=level_day(pvp["arena"]["unlock_level"]), tower=level_day(feature_gates["tower"]["level"]),
        dungeons=level_day(feature_gates["daily_dungeons"]["level"]),
    )
    routes = tasks["opening_metric_permanent_route"]
    require(set(counters) == set(routes), "新人常驻路线与验收场景指标不齐")
    for row in tasks["opening_tasks"]:
        metric = row["metric"]
        day = row["opens_day"]
        require(routes[metric] in earliest, f"{row['id']} 缺少常驻完成条件")
        require(earliest[routes[metric]] <= day, f"{row['id']} 所需功能尚未开放")
        require(counters[metric][day - 1] >= row["target"], f"{row['id']} 免费样例达不到开启日阈值")


def check_opening_contests(events: dict, growth: dict, sandtable: dict) -> None:
    contests = {row["day"]: row for row in events["opening_daily_contests"]}
    selector = contests[5]["score_selector"]
    require(selector["scope"] == "server" and selector["requires_active_instance"],
            "同服第5天须使用统一赛历，且需实际存在赛季")
    require(selector["on_weekday_ref"] == "sandtable_rules.window.end", "第5日比赛日期无运营表依据")
    days = ["MON", "TUE", "WED", "THU", "FRI", "SAT", "SUN"]
    final_day = days.index(sandtable["window"]["end"].split()[0])
    register_day = days.index(sandtable["window"]["registration"][0].split()[0])
    modes = set()
    for opening_day in range(7):
        contest_day = (opening_day + 4) % 7
        # 新服只参与开服后的报名。开服日午夜错过本次报名也可走后备榜。
        registration_in_time = (register_day - opening_day) % 7 <= 4
        for instance_open in (False, registration_in_time):
            is_final = instance_open and contest_day == final_day
            metric = selector["when_active"] if is_final else selector["fallback"]
            expected = "sandtable_score" if is_final else "tower_highest_floor"
            require(metric == expected, f"星期{opening_day + 1}开服的D5无法结算")
            modes.add(metric)
    require(modes == {"sandtable_score", "tower_highest_floor"}, "第5日缺条件分支")
    unlocks = {row["id"]: row["unlock_day"] for row in growth["modules"]}
    require(all(unlocks[module] <= 6 for module in contests[6]["score_modules"]),
            "第6日主题榜使用未开放的养成项目")
    day4 = contests[4]["score_spec"]
    require(day4["team"] == "main_campaign" and day4["hero_unique_key"] == "hero_instance_id"
            and day4["positive_terms"] == ["worn_hero_gem_levels", "worn_hero_equipment_refine_levels"]
            and not day4["include_lord_gems"] and not day4["include_reserve_heroes"],
            "开服第4日统计了主公宝石、候补或重复武将")
    day6 = contests[6]["score_spec"]
    require(day6["mount_scope"] == "lord_regular_mount" and day6["mount_instances"] == 1 and
            day6["rounding"] == "floor" and not day6["include_special_mount_collection"] and
            day6["barrack_ids"] == ["spear", "cav", "archer", "shield"] and day6["barrack_weight"] == 1,
            "第6日常规坐骑或四兵营统计口径错误")
    barracks = {"spear": 2, "cav": 3, "archer": 4, "shield": 5}
    barrack_sum = sum(barracks[key] for key in day6["barrack_ids"]) * day6["barrack_weight"]
    for tier, expected in [(0, 14), (1, 14), (2, 15), (19, 23), (20, 24), (99, 24)]:
        mount_score = min(day6["mount_points_max"], tier // day6["mount_tier_divisor"])
        require(mount_score + barrack_sum == expected, "第6日坐骑折分或封顶值错误")


def check_paid_rights(vip: dict) -> None:
    required_keys = {"first_recharge", "first_recharge_day", "vip_box", "vip_offer",
                     "card_daily", "pass_level", "fund", "rank"}
    require(required_keys <= vip["entitlements"].keys(), "付费权益缺少去重粒度")
    products = {p["sku_id"]: p for p in vip["products"]}
    require(products["season_pass_upgrade"]["price_fen"] + products["season_pass_base"]["price_fen"]
            == products["season_pass_plus"]["price_fen"], "战令补差不守恒")
    require(set(products["daily_all"]["excludes_same_day_skus"]) == {"daily_6", "daily_18", "daily_30"},
            "日礼包单买与合购互斥范围错误")
    tiers = vip["first_recharge_tiers"]
    require([(r["rmb"], r["reward_general_id"]) for r in tiers] == [(6, 4201), (30, 4301), (98, 5204)],
            "首充累计档位或武将错误")
    require([r["day"] for r in tiers[0]["followup_days"]] == [1, 2, 3], "首充续领日重复")
    unlock_levels = [r["account_level"] for r in products["growth_fund"]["milestones"]]
    require(unlock_levels == sorted(set(unlock_levels)) and min(unlock_levels) == 20
            and max(unlock_levels) == 150, "基金主公等级门槛错误")
    policy = vip["claim_policy"]
    require(policy["first_recharge"]["min_account_level"] == 1 and
            policy["first_recharge"]["single_role_lifetime"] and
            not policy["first_recharge"]["wallet_payment_counts"], "首充等级或累计范围不符")
    require(policy["pass"]["upgrade_grants_only_missing"] and policy["pass"]["award_free_once"] and
            not policy["cards"]["same_day_renewal_grants_extra_daily"], "续费或升档会重领共用奖励")
