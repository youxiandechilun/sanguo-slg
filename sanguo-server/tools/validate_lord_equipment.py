"""主公十二槽、军旗与炼魂配表和边界样例的静态验收。"""

from __future__ import annotations

import argparse
import json
from collections import Counter
from pathlib import Path


DEFAULT_CONFIGS = Path(__file__).resolve().parents[1] / "configs"


def check(condition: bool, message: str) -> None:
    if not condition:
        raise ValueError(message)


def unique_keys(pairs: list) -> dict:
    parsed = {}
    for key, value in pairs:
        check(key not in parsed, f"JSON 字段重复 {key}")
        parsed[key] = value
    return parsed


def load(folder: Path, name: str):
    with (folder / name).open(encoding="utf-8") as stream:
        return json.load(stream, object_pairs_hook=unique_keys)


def verify_equipment(equipment: dict, items: dict, stages: set[int]) -> None:
    slots = equipment["slots"]
    check(equipment["slot_count"] == len(slots) == 12 and len({r["id"] for r in slots}) == 12,
          "主公部位必须为十二个独立槽")
    check(len({r["part"] for r in slots}) == 12 and len({r["name"] for r in slots}) == 12,
          "部位和装备应各自具名")
    check(all(r["stage_first_clear"] in stages and 1 <= r["account_level_min"] <= 200 for r in slots),
          "装备存在不可达条件")
    derived: Counter = Counter()
    stats = equipment["slot_stats"]
    for row in slots:
        derived[row["primary_stat"]] += stats["base_primary_bp"] + stats["enhance_cap"]*stats["primary_per_enhance_bp"]
    check(dict(derived) == equipment["max_examples"]["all_enhance_100_primary_bp"], "12槽满强化主属性合计有误")
    for name, cap in (("strengthening", 100), ("refinement", 20), ("gem", 10), ("inscription", 10)):
        tiers = equipment[name]["cost_by_target"]
        check([t["level"] for t in tiers] == list(range(1, cap+1)), f"{name}升级费用不连续")
        for tier in tiers:
            cost = {key: value for key, value in tier.items() if key != "level"}
            check(set(cost) <= items.keys() and all(isinstance(v, int) and v >= 0 for v in cost.values())
                  and any(cost.values()), f"{name}消耗项目不合法 {tier}")
    for slot_kind, options, example in (("gem", "choices", "all_gems_single_type"),
                                        ("inscription", "scripts", "all_inscriptions_single_type")):
        cap = stats[slot_kind+"_cap"]
        expected = {r["stat"]: r["bp_per_level"]*cap*len(slots) for r in equipment[slot_kind][options]}
        check(expected == equipment["max_examples"][example], f"{slot_kind}全槽同选项上限错误")
    check(equipment["gem"]["item_id"] == "lord_gem" and items["lord_gem"]["kind"] == "material",
          "主公宝石不可与武将宝石混用")


def verify_banner(banner: dict, items: dict) -> None:
    check(banner["material_id"] in items and banner["same_time_active"] == 1, "军旗来源或数量无效")
    ranks = banner["stages"]
    check([r["stars"] for r in ranks] == [1, 2, 3, 4, 5], "军旗缺星级")
    needed = [r["cost"][banner["material_id"]] for r in ranks]
    check(needed == [100, 40, 80, 120, 180] and sum(needed) == 520, "军旗没有按完整升星标准定价")
    for prev, cur in zip(ranks, ranks[1:]):
        check(all(cur["army_bonus_bp"][key] > value for key, value in prev["army_bonus_bp"].items()),
              "军旗当前星级属性不能倒退")


def soul_preview(soul: dict, xp: int, requested: list[tuple[int, int]], stock: dict,
                 qualities: dict, overrides: set[int]) -> tuple[dict[int, int], int, int]:
    """对已确认顺序的行做静态参考演算；返回实际扣片、新经验、末片余魂。"""
    cost: dict[int, int] = {}
    for hero, qty in requested:
        check(qty > 0 and hero in stock and hero in qualities, "数量或对应武将无效")
        cost[hero] = cost.get(hero, 0)+qty
    for hero, qty in cost.items():
        count, locked, pledged, star = stock[hero]
        free = count-locked-pledged
        reserve = soul["reserve"]["protected_shards_by_current_star"][star]
        permitted = free if hero in overrides else max(0, free-reserve)
        check(qty <= permitted, "指定数量动用保护线、锁定或在途资产")
    cap = soul["level_curve"]["levels"][-1]["total_xp"]
    used: dict[int, int] = {}
    carry = 0
    for hero, qty in cost.items():
        if xp == cap:
            break
        each = soul["xp_per_named_shard"][qualities[hero]]
        need = cap-xp
        take = min(qty, (need+each-1)//each)
        given = take*each
        xp += min(need, given)
        carry += max(0, given-need)
        used[hero] = take
    return used, xp, carry


def verify_soul(soul: dict, goods: dict, generals: list) -> None:
    items = {r["item_id"]: r for r in goods["items"]}
    qualities = {r["id"]: r["quality"] for r in generals}
    xp_by_grade = soul["xp_per_named_shard"]
    check(xp_by_grade == {"white":1, "green":2, "blue":4, "purple":8, "red":16, "gold":32},
          "六档碎片经验错误")
    shard_rows = {r["general_id"]: r["item_id"] for r in items.values() if r["kind"] == soul["accepted_item_kind"]}
    check(set(shard_rows) == set(qualities) and all(name == f"general_shard_{hero}" for hero, name in shard_rows.items()),
          "炼魂只接受对应名将的具名碎片")
    protected = soul["reserve"]["protected_shards_by_current_star"]
    check(protected == [520,420,380,300,180,0], "未招揽到五星的保护线有误")
    check(set(goods["general_shard_recipe_by_quality"].values()) == {soul["reserve"]["unlock_cost"]},
          "整将解锁与炼魂保留口径不一致")
    expected = dict(zip(["unowned","1","2","3","4","5"], protected))
    check(goods["soul_input_rules"]["default_reserved_by_star"] == expected, "物品与炼魂保留线不一致")
    check(soul["requires_manual_selection"] and not soul["allow_automatic_consume"]
          and not soul["reserve"]["override_policy"]["inventory_lock_overridable"], "保护策略错误")
    last = 0
    for i, row in enumerate(soul["level_curve"]["levels"], 1):
        check(row["level"] == i and row["required_xp"] == 20*i+2*i*i
              and row["total_xp"] == last+row["required_xp"]
              and row["army_bonus_bp"] == {"ATK":2*i,"HP":3*i,"DEF":2*i},
              f"炼魂第{i}级经验或属性错误")
        last = row["total_xp"]
    check(len(soul["level_curve"]["levels"]) == 100 and last == 777700, "炼魂封顶经验错误")
    white = next(k for k, v in qualities.items() if v == "white")
    gold = next(k for k, v in qualities.items() if v == "gold")
    stock = {white:(526, 2, 1, 0), gold:(200, 0, 4, 4)}
    check(soul_preview(soul, 0, [(white,3),(gold,16)], stock, qualities, set()) == ({white:3,gold:16},515,0),
          "保护520/180片及锁定的预览错误")
    for rows in ([(white,2),(white,2)],[(gold,17)]):
        try:
            soul_preview(soul, 0, rows, stock, qualities, set())
        except ValueError:
            continue
        raise ValueError("超出保护线的一组重复行被放行")
    check(soul_preview(soul, 0, [(gold,196)], stock, qualities, {gold}) == ({gold:196},6272,0),
          "逐将确认后未能使用未锁定的片")
    try:
        soul_preview(soul, 0, [(gold,197)], stock, qualities, {gold})
    except ValueError:
        pass
    else:
        raise ValueError("明确确认也不能花在途或锁定库存")
    check(soul_preview(soul, last-1, [(gold,16),(white,3)], stock, qualities, set()) == ({gold:1},last,31),
          "满级末片余魂或剩余未扣碎片处理错误")
    check(soul_preview(soul, last, [(white,3)], stock, qualities, set()) == ({},last,0),
          "已满级仍消耗碎片")


def validate(folder: Path) -> None:
    rules = load(folder, "lord_equipment.json")
    goods = load(folder, "items.json")
    items = {r["item_id"]: r for r in goods["items"]}
    stages = {r["id"] for r in load(folder, "campaign.json")["stages"]}
    check(rules["owner"] == "account" and rules["scope"] == "all_formations"
          and rules["snapshot"]["source_multiplicity"] == 1, "主公属性必须全军结算一次")
    verify_equipment(rules["equipment"], items, stages)
    verify_banner(rules["banner"], items)
    verify_soul(rules["soul"], goods, load(folder, "generals.json"))
    print("主公12部位、140档费用、5星军旗共520绣线、280将具名碎片、100级炼魂777700经验校验通过。")
    print("已演算默认保护、重复选择、确认动用、锁仓、满级末片与余魂。")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--configs", type=Path, default=DEFAULT_CONFIGS)
    validate(parser.parse_args().configs)

