"""核对策划源表中的经济物品、收益预算、保底和活动引用。"""

import json
from collections import Counter
from decimal import Decimal
from pathlib import Path

from check_economy_access import (
    check_free_rewards, check_onboarding, check_opening_contests, check_paid_rights,
)
from validate_gems import check_gems
from check_general_economy import check_general_economy
from check_fragment_quality import check_fragments


CONFIG_DIR = Path(__file__).resolve().parents[1] / "configs"
ECONOMY_FILES = (
    "items", "shops", "economy", "gacha_pools",
    "vip_commercial", "liveops_events", "tasks_rewards",
)


def read_table(name: str):
    return json.loads((CONFIG_DIR / f"{name}.json").read_text("utf-8"))


def require(condition: bool, message: str) -> None:
    if not condition:
        raise ValueError(message)


def unique_keys(rows: list, key: str, label: str) -> set:
    counts = Counter(row[key] for row in rows)
    duplicates = [value for value, n in counts.items() if n > 1]
    require(not duplicates, f"{label} 重复主键 {duplicates}")
    return set(counts)


def check_references(node: object, item_ids: set[str], label: str) -> None:
    if isinstance(node, list):
        for index, row in enumerate(node):
            check_references(row, item_ids, f"{label}[{index}]")
    elif isinstance(node, dict):
        if "item_id" in node:
            require(node["item_id"] in item_ids, f"{label} 未登记 {node['item_id']}")
        if "quantity" in node:
            require(type(node["quantity"]) is int and node["quantity"] > 0,
                    f"{label} 发放数量应为正整数")
        for key, value in node.items():
            check_references(value, item_ids, f"{label}.{key}")


def check_catalog(catalog, generals: dict, stratagems: dict) -> set[str]:
    item_ids = unique_keys(catalog["items"], "item_id", "items")
    required = {"general_" + str(i) for i in generals}
    required.update("general_shard_" + str(i) for i in generals)
    for sid in stratagems:
        required.update({f"stratagem_{sid}", f"stratagem_shard_{sid}"})
    require(required <= item_ids, f"缺武将或锦囊物品 {required - item_ids}")
    currency = {r["item_id"] for r in catalog["items"] if r["kind"] == "currency"}
    require(currency == {"gold", "dragon_jade", "copper", "sheji_coins",
                         "sandtable_merit", "imperial_seal"}, "六种货币登记错误")
    for row in catalog["items"]:
        item_id = row["item_id"]
        if row["kind"] == "select_one":
            require(bool(row["choices"]) and set(row["choices"]) <= item_ids, f"{item_id} 自选范围无效")
            require(item_id not in row["choices"], f"{item_id} 自指")
        if "general_id" in row:
            require(row["general_id"] in generals, f"{item_id} 指向未知武将")
        for sid in row.get("stratagem_ids", []):
            require(sid in stratagems, f"{item_id} 指向未知锦囊")
        if "stratagem_id" in row:
            require(row["stratagem_id"] in stratagems, f"{item_id} 指向未知锦囊")
    return item_ids


def check_gacha(table: dict, generals: dict, item_ids: set[str]) -> None:
    halls = {r["hall_id"]: r for r in table["halls"]}
    require(set(halls) == {"normal_recruit", "advanced_recruit"}, "招募馆数量错误")
    counts = Counter(g["quality"] for g in generals.values())
    for hid, row in halls.items():
        weights = row["weights_bps"]
        require(sum(weights.values()) == 10000 and weights["gold"] == 0, f"{hid} 权重错误")
        for quality, weight in weights.items():
            require(Decimal(str(row["rates"][quality])) * 10000 == weight, f"{hid} 展示概率不符")
            require((weight > 0) == (quality in row["allowed_qualities"]), f"{hid} 品阶不符")
            require(not weight or counts[quality] > 0, f"{hid} 无可抽对象")
        require(row["cost_item"] in item_ids, f"{hid} 招募令不存在")
    normal = halls["normal_recruit"]
    advanced = halls["advanced_recruit"]
    require(normal["pity_blue"] == advanced["pity_purple"] == 10, "十抽保底错误")
    require(advanced["pity_red_hard"] == 200 and advanced["weights_bps"]["red"] == 30,
            "红将硬保底或基础率错误")
    tutorial = table["sampling"]["tutorial_overrides"]
    require([(row["general_id"], row["slot"], row["charged"]) for row in tutorial]
            == [(3401, 1, False), (3201, 10, True)], "教学抽的付费或武将不符")
    require(tutorial[1]["cost_quantity"] == 10 and tutorial[1]["cost_item"] == normal["cost_item"],
            "教学十连须消耗十枚普通令")
    sampling = table["sampling"]
    require(sampling["origin_role_key"] == ["origin_server_id", "role_id"] and
            sampling["counter_scope"] == "origin_role_per_hall_lifetime" and
            sampling["merge_policy"] == "preserve_origin_role_keys_and_receipts", "保底必须归原区角色")
    require(sampling["counter_fields_by_hall"] == {"normal_recruit": ["blue"], "advanced_recruit": ["purple", "red"]},
            "不同保底档归属不符")
    require(sampling["retry_payload_fields"] == ["hall_id", "draw_count", "payment_method", "tutorial_trigger"],
            "旧请求号复用时未检查原抽取载荷")
    key_specs = {
        "counter_key": ["origin_server_id", "role_id", "hall_id"],
        "tutorial_once_key": ["origin_server_id", "role_id", "hall_id", "trigger"],
        "retry_key": ["origin_server_id", "role_id", "draw_request_id"],
    }
    original = dict(account_id="shared", origin_server_id="A", role_id="7", hall_id="normal_recruit",
                    trigger="free_first_single", draw_request_id="same", logical_server_id="before")
    other_origin = dict(original, origin_server_id="B")
    merged_a = dict(original, logical_server_id="merged")
    merged_b = dict(other_origin, logical_server_id="merged")
    for name, expected in key_specs.items():
        fields = sampling[name].split("+")
        require(fields == expected, f"{name}缺原区角色或业务段")
        def key(record: dict) -> tuple:
            return tuple(record[field] for field in fields)

        ledger = {key(original): "A的旧记录", key(other_origin): "B的旧记录"}
        require(len(ledger) == 2 and ledger[key(merged_a)] == "A的旧记录" and ledger[key(merged_b)] == "B的旧记录",
                f"{name}在同账号两个同号角色合服后串账")
        if name == "counter_key":
            require(key(original) != key(dict(original, hall_id="advanced_recruit")), "普、高招串计数")
        if name == "tutorial_once_key":
            require(key(original) != key(dict(original, trigger="first_guided_ten")) and
                    key(original) == key(dict(original, draw_request_id="fresh")), "教学项串领或换请求可重领")
        if name == "retry_key":
            require(key(original) == key(dict(original, hall_id="advanced_recruit")) and
                    key(original) != key(dict(original, draw_request_id="fresh")), "同角色请求号去重边界有误")


def quantities(rows: list, item_id: str) -> int:
    return sum(reward["quantity"] for row in rows for reward in row["grants"]
               if reward["item_id"] == item_id)


def check_shop_and_tasks(shops: dict, tasks: dict, catalog: dict, budget: dict) -> None:
    shop_ids = unique_keys(shops["shops"], "shop_id", "shops")
    require({"sheji", "sandtable", "imperial"} <= shop_ids, "缺少赛事商店")
    offers = [offer for shop in shops["shops"] for offer in shop["offers"]]
    unique_keys(offers, "offer_id", "offers")
    for offer in offers:
        require(offer["limit"] > 0 and offer["price"] and offer["grants"], f"{offer['offer_id']} 缺交易信息")
    city = {r["offer_id"]: r for r in offers if r["offer_id"].startswith("sheji_")}
    for color, cost, limit in [("blue", 240, 8), ("purple", 500, 2)]:
        offer = city[f"sheji_{color}_shard_choice"]
        require(offer["price"][0]["quantity"] == cost and offer["limit"] == limit, f"{color} 社稷价格/限额错误")
        shards = offer["grants"][0]["quantity"]
        fusion = catalog["general_shard_recipe_by_quality"][color]
        require(fusion * cost // shards == budget["shard_targets"][f"{color}_shop_currency_per_copy"],
                f"{color} 兑换预算不符")
    require(sum(row["points"] for row in tasks["daily_tasks"]) == 100, "日活未合计100")
    require([row["points"] for row in tasks["daily_chests"]] == [20, 40, 60, 80, 100], "日活档位错误")
    require(quantities(tasks["daily_chests"], "gold") == budget["budget"]["activity_daily_gold"] == 500,
            "日活预算不符")
    require(quantities(tasks["daily_chests"], "normal_recruit_token") == 7, "日活招募令数错误")
    require(len(unique_keys(tasks["opening_tasks"], "id", "opening")) == 100, "开服目标数量错误")
    require({r["opens_day"] for r in tasks["opening_tasks"]} == set(range(1, 8)), "缺开服日")
    unique_keys(tasks["achievements"], "id", "achievements")
    require(tasks["opening_milestones"][-1]["completed"] == len(tasks["opening_tasks"]),
            "百项终奖条件不可达")


def check_commercial(vip: dict, events: dict, gacha: dict, generals: dict) -> None:
    require([r["vip"] for r in vip["vip_levels"]] == list(range(19)), "VIP档位缺失")
    skus = {r["sku_id"]: r for r in vip["products"]}
    require(len(skus) == len(vip["products"]), "商品重复")
    require(quantities(skus["growth_fund"]["milestones"], "gold") == 28800, "基金返利错误")
    for row, quality in zip(vip["first_recharge_tiers"], ["purple", "purple", "red"], strict=True):
        gid = row["reward_general_id"]
        require(generals[gid]["quality"] == quality and generals[gid]["name"] in row["reward_name"],
                f"首充武将 {gid} 名称或品阶不符")
        require(quantities([row], f"general_{gid}") == 1, f"首充武将 {gid} 发放量错误")
    boards = {r["event_id"]: r for r in events["boards"]}
    target_gold = {gid for gid, g in generals.items() if g["quality"] == "gold"}
    open_board = boards["open_server_recharge_rank"]["rewards"]
    opening_ids = set()
    for prize in gacha["recharge_rank_exclusives"]["open_server_top3"]:
        gid = prize["general_id"]
        opening_ids.add(gid)
        row = open_board[prize["rank"] - 1]
        require(row["min_score"] == 10 * prize["min_rmb"], "充值榜门槛不一致")
        require(quantities([row], f"general_{gid}") == prize["copies"], "充值榜本体数不符")
    weekly = boards["weekly_recharge_rank"]["rotation"]
    featured = [i for week in weekly for i in week["featured"]]
    merge = boards["merge_server_emperor_rank"]["featured"]
    all_paid = list(opening_ids) + featured + merge
    require(len(all_paid) == len(set(all_paid)) == 24 and set(all_paid) == target_gold,
            "开服、周轮换、合服榜的24名彩金覆盖有误")
    require(len(vip["pass_rules"]["levels"]) == 14, "战令奖励档缺失")


def main() -> None:
    tables = {name: read_table(name) for name in ECONOMY_FILES}
    generals = {r["id"]: r for r in read_table("generals")}
    stratagems = {r["id"]: r for r in read_table("stratagems")}
    item_ids = check_catalog(tables["items"], generals, stratagems)
    for name, data in tables.items():
        check_references(data, item_ids, name)
    check_gacha(tables["gacha_pools"], generals, item_ids)
    check_shop_and_tasks(tables["shops"], tables["tasks_rewards"], tables["items"], tables["economy"])
    check_commercial(tables["vip_commercial"], tables["liveops_events"], tables["gacha_pools"], generals)
    lord_collections = read_table("lord_collections")
    check_general_economy(tables, generals, lord_collections, read_table("lord_equipment")["soul"])
    check_fragments(tables, generals, stratagems, read_table("residence_catalog"), lord_collections)
    home = read_table("account_home")
    pvp = read_table("pvp_seasons")
    growth = read_table("growth_system")
    check_onboarding(tables["tasks_rewards"], growth, home, pvp)
    check_paid_rights(tables["vip_commercial"])
    check_opening_contests(tables["liveops_events"], growth, read_table("sandtable_rules"))
    check_free_rewards(tables, generals, [read_table("campaign"), read_table("pve_dungeons"), home])
    equipment = read_table("growth_details")
    catalog_rows = tables["items"]["items"]
    check_gems(read_table("gem_catalog"), tables["items"], tables["shops"])
    require({(row["tier"], row["slot"]) for row in catalog_rows if row["kind"] == "equipment"}
            == {(q, s) for q in equipment["equipment"]["qualities"] for s in equipment["equipment"]["slots"]},
            "装备模板未覆盖养成表的品质与部位")
    print(f"经济策划校验通过：{len(item_ids)} 个物品，"
          f"{sum(len(r['offers']) for r in tables['shops']['shops'])} 个常设商品，"
          f"{len(tables['tasks_rewards']['opening_tasks'])} 个新人目标，"
          f"{len(tables['tasks_rewards']['achievements'])} 个成就档；"
          "日活500元宝、基金28800元宝、24名彩金活动覆盖核对一致。")


if __name__ == "__main__":
    main()
