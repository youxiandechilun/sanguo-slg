"""验算武将永久身份、定向碎片、旧权益与主公收藏的经济口径。"""

from collections import Counter
from dataclasses import dataclass, field
from math import ceil


def require(ok: bool, message: str) -> None:
    if not ok:
        raise ValueError(message)


@dataclass
class GrantSample:
    """离线逐份发奖样例，用于验证同包重复、不同ID与业务去重。"""

    duplicate_quantity: int
    roster: dict[int, int] = field(default_factory=dict)
    fragments: Counter = field(default_factory=Counter)
    batches: dict[str, tuple] = field(default_factory=dict)

    def give(self, grant_id: str, rows: list[tuple[int, int]]) -> None:
        if grant_id in self.batches:
            require(tuple(rows) == self.batches[grant_id], "相同流水载荷不一致")
            return
        require(all(type(n) is int and n > 0 for _, n in rows), "武将奖励数量错误")
        for gid, count in rows:
            if gid not in self.roster:
                self.roster[gid] = 1
                count -= 1
            self.fragments[gid] += count * self.duplicate_quantity
        self.batches[grant_id] = tuple(rows)


def check_general_economy(tables: dict, generals: dict, collections: dict, soul: dict) -> None:
    inventory = tables["items"]
    items = {i["item_id"]: i for i in inventory["items"]}
    rules = inventory["general_reward_rules"]
    qualities = {"white", "green", "blue", "purple", "red", "gold"}
    require(inventory["general_shard_recipe_by_quality"] == dict.fromkeys(qualities, 100), "各品质都须100片解锁")
    require((rules["initial_star"], rules["max_star"], rules["unlock_shards"], rules["duplicate_shards"])
            == (1, 5, 100, 100), "整将及碎片身份结算错误")
    costs = rules["star_costs"]
    require(costs == [40, 80, 120, 180] and sum(costs) == 420 and "star" in rules["permanent_on_rebirth"],
            "星级成本或重生保留错误")
    require("cultivation_costs_unified_cap" not in tables["gacha_pools"], "仍有旧同名卡吞噬经济")
    require(tables["gacha_pools"]["reward_settlement_ref"] == "items.json.general_reward_rules",
            "招募与礼包未共享武将发放口径")
    require({3401, 4402, 6401} <= generals.keys(), "缺少吕布不同身份的测试样本")
    sample = GrantSample(rules["duplicate_shards"])
    batch = [(3401, 1), (3401, 2), (4402, 1), (6401, 3)]
    sample.give("rank", batch)
    sample.give("rank", batch)
    require(sample.roster == {3401: 1, 4402: 1, 6401: 1} and sample.fragments[3401] == 200
            and sample.fragments[6401] == 200 and not sample.fragments[4402], "首次、重复或同源不同ID不符")
    sample.give("extra", [(6401, 3)])
    require(sample.fragments[6401] == 500, "已拥有时再领3份应给300片")
    for gid in generals:
        require(items[f"general_{gid}"]["general_id"] == items[f"general_shard_{gid}"]["general_id"] == gid,
                f"武将{gid}与其定向碎片错配")
    # 旧散片聚合后向上取整。同组分包单独舍入会多发，验证反例。
    legacy = inventory["general_asset_migration"]["old_pieces_per_copy"]
    require(legacy == {"white": 5, "green": 10, "blue": 20, "purple": 30, "red": 50, "gold": 80},
            "旧配方面额变更")
    require((30 * 100 + legacy["purple"] - 1) // legacy["purple"] == 100 and
            (2 * 100 + legacy["purple"] - 1) // legacy["purple"] == 7, "旧片聚合换算错误")
    reserved = inventory["soul_input_rules"]["default_reserved_by_star"]
    require(reserved == {"unowned": 520, **{str(i + 1): sum(costs[i:]) for i in range(5)}},
            "炼魂默认片数保护不能覆盖全部剩余升星")
    require(inventory["soul_input_rules"]["input_kind"] == "general_shard"
            and inventory["soul_input_rules"]["ref"] == "lord_equipment.json.soul", "炼魂输入或主公引用错误")
    require(soul["accepted_item_kind"] == "general_shard" and not soul["allow_automatic_consume"]
            and soul["xp_per_named_shard"] == {"white": 1, "green": 2, "blue": 4, "purple": 8, "red": 16, "gold": 32}
            and soul["reserve"]["protected_shards_by_current_star"] ==
            [reserved["unowned"], *(reserved[str(i)] for i in range(1, 6))], "主公炼魂与经济保留口径不符")
    pack = items["purple_full_cultivation_choice"]
    require(pack["kind"] == "general_star_select" and pack["eligible_quality"] == "purple"
            and pack["target_star"] == 5 and "legacy_paid_rule" in pack, "旧紫将满重礼包未衔接")
    tasks = tables["tasks_rewards"]
    last = tasks["opening_milestones"][-1]["grants"]
    require({"item_id": "general_shard_3401", "quantity": 420} in last, "百项终奖蓝将碎片不足")
    require(tasks["opening_legacy_entitlements"]["mutually_exclusive"] and
            {"item_id": "general_3401", "quantity": 8} in tasks["opening_legacy_entitlements"]["legacy_100_grants"],
            "未保留旧期八份本将权益")
    offers = {o["offer_id"]: o for s in tables["shops"]["shops"] for o in s["offers"]}
    budget = tables["economy"]["shard_targets"]
    blue = offers["sheji_blue_shard_choice"]
    qty = blue["grants"][0]["quantity"]
    for label, shards in [("known", 420), ("zero", 520)]:
        packs = ceil(shards / qty)
        require(budget[f"blue_{label}_to_max_shop_coins"] == packs * blue["price"][0]["quantity"]
                and budget[f"blue_{label}_to_max_shop_allowances"] == ceil(packs / blue["limit"]),
                f"{label}蓝将定向升满预算不符")
    for family, name in [("lord_artifact", "神器"), ("antique", "古物")]:
        selector = items[family + "_shard_choice"]
        actual = {i["item_id"] for i in items.values() if i.get("family") == family and i["kind"] == "collection_shard"}
        expected = {f"{family}_shard_{i:03d}" for i in range(1, 81)}
        require(set(selector["choices"]) == actual == expected and len(selector["choices"]) == 80,
                f"{name}定向碎片未完整覆盖80项")
        group = collections["collections"][family]
        require({entry["unlock_item_id"] for entry in group["entries"]} == actual
                and group["shard_choice_item_id"] == selector["item_id"], f"{name}图鉴与碎片来源不匹配")
        for entry in group["entries"]:
            shard = items[entry["unlock_item_id"]]
            prefix = "lord_antique" if family == "antique" else "lord_artifact"
            expected_entity_id = f"{prefix}_{shard['ordinal']:03d}"
            require(shard["collection_id"] == entry["id"] == expected_entity_id
                    and shard["name"] == entry["name"] + "碎片",
                    f"{name}与专属碎片显示错配：{entry['id']}")
        terms = tables["economy"]["independent_collections"][family]
        offer = offers[terms["shop_offer"]]
        require(terms["shards_per_unlock"] == inventory["collection_shard_rules"][family]["unlock_same_entry_shards"]
                == collections["rules"]["unlock_shards"] == 40,
                f"{name}同编号40片解锁错误")
        require(offer["grants"][0]["item_id"] == selector["item_id"] and
                offer["grants"][0]["quantity"] * offer["limit"] >= 40 and
                offer["price"][0]["quantity"] * offer["limit"] == terms["full_shop_week_coin_cost"],
                f"{name}常驻自选来源错误")
    guaranteed = {"flag_thread", "inscription_ink", "lord_gem", "lord_artifact_essence",
                  "antique_polish", "break_pill", "wushuang_stone"}
    outputs = {g["item_id"] for o in offers.values() if o["price"][0]["item_id"] in
               {"copper", "sheji_coins", "imperial_seal", "sandtable_merit"} for g in o["grants"]}
    require(guaranteed <= outputs and items["lord_gem"]["kind"] == "material", "新材料缺常驻免费供给")
