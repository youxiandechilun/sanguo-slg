"""核对自带灵玉的属性与直升消耗，以及历史物品和迁移守恒。"""

import json
from collections import Counter
from pathlib import Path


CONFIG_DIR = Path(__file__).resolve().parents[1] / "configs"
LEGACY_TYPES = {"ruby", "emerald", "sapphire", "sun", "iron", "violet"}
LEGACY_ITEM_LEVELS = 30
ALLOWED_STATS = {
    "HP", "ATK", "DEF", "SPD", "CritRate", "CritDmg", "ArmorPen", "HitRate",
    "LifeSteal", "EffectHit", "CritRes", "CritDmgRes", "ArmorPenRes", "DodgeRate",
    "BlockRate", "EffectRes", "FinalDmgUp", "FinalDmgDown", "SkillDmgUp",
    "SkillDmgDown", "RageInit", "HealBonus", "TroopBonus", "TacticPower",
}


def require(condition: bool, message: str) -> None:
    if not condition:
        raise ValueError(message)


def check_levels(catalog: dict, max_level: int) -> None:
    for gem in catalog["types"]:
        color = gem["type_id"]
        columns = [(c["stat"], c["unit"]) for c in gem["effect_columns"]]
        require(gem["item_template"] == f"gem_{color}_{{level}}", f"{color} 等级标识错误")
        require(bool(columns) and len(columns) == len(set(columns)) and
                all(s in ALLOWED_STATS and u in {"flat", "bp", "base_bp"} for s, u in columns),
                f"{color} 的属性或单位错误")
        levels = gem["levels"]
        require([r["level"] for r in levels] == list(range(1, max_level + 1)), f"{color} 等级不齐")
        before = [0] * len(columns)
        for row in levels:
            level, values = row["level"], row["values"]
            require(len(values) == len(columns) and all(type(v) is int and v >= old for v, old in
                    zip(values, before)), f"{color}/{level} 属性增长错误")
            before = values
        require(levels[-1]["values"] != levels[0]["values"], f"{color} 的满级属性未增长")


def check_legacy_items(inventory: dict, colors: set[str]) -> None:
    rows = {row["item_id"]: row for row in inventory["items"]}
    actual = {k: (row["color"], row["level"]) for k, row in rows.items() if row["kind"] == "gem"}
    expected = {f"gem_{color}_{level}": (color, level)
                for color in colors for level in range(1, LEGACY_ITEM_LEVELS + 1)}
    require(actual == expected, "旧版实体宝石物品标识、类型或等级变更")
    for level in range(1, LEGACY_ITEM_LEVELS + 1):
        pool = rows[f"gem_choice_all_{level}"]["choices"]
        require(len(pool) == len(colors) and set(pool) == {f"gem_{c}_{level}" for c in colors},
                f"十二种自选箱{level}选项错误")
        if level <= 12:
            legacy = rows[f"gem_choice_{level}"]["choices"]
            require(len(legacy) == 6 and set(legacy) == {f"gem_{c}_{level}" for c in LEGACY_TYPES},
                    f"历史自选箱{level}选项变更")
    require(rows["high_gem_chest"]["grants"] == [{"item_id": "gem_choice_5", "quantity": 1}],
            "历史高阶宝石箱产出变更")


def check_costs(catalog: dict, max_level: int) -> None:
    rules = catalog["upgrades"]
    require([r["source_level"] for r in rules] == list(range(1, max_level)), "灵玉逐级消耗范围缺失")
    for r in rules:
        source = r["source_level"]
        require(r["target_level"] == source + 1, f"{source}级升级跨档")
        require(r["same_type_input_count"] == r["output_same_type_count"] == 0,
                f"{source}级直升包含实体宝石收支")
        require(all(type(r[k]) is int and r[k] > 0 for k in ("dust", "copper")),
                f"{source}级研磨砂或铜钱消耗错误")


def check_sources(catalog: dict, shops: dict) -> None:
    source_rows = catalog["sources"]
    offers = {o["offer_id"]: o for shop in shops["shops"] for o in shop["offers"]}
    for offer_id in [*source_rows["weekly_shop_offer_ids"], source_rows["free_intro"]["offer_id"]]:
        require(offer_id in offers, f"来源缺少商品{offer_id}")
        src = offers[offer_id]
        require(src["price"][0]["item_id"] in {"copper", "sheji_coins", "sandtable_merit", "imperial_seal"},
                f"免费来源{offer_id}引用了付费货币")
    dust = offers["sheji_gem_polish_dust"]
    weekly_sand = dust["grants"][0]["quantity"] * dust["limit"]
    cost_week = dust["price"][0]["quantity"] * dust["limit"]
    stone = offers["sheji_gem_choice_all_12"]
    sample = source_rows["sample"]
    # 历史实体宝石的母石与研磨样例保留供对账，现行槽位升级读取 upgrades。
    start, target, total_sand = sample["start_type_level"], sample["target_level"], sample["one_gem_dust"]
    require(0 < start < target == LEGACY_ITEM_LEVELS and total_sand > 0
            and sample["eight_gems_dust"] == 8 * total_sand, "历史样例的档位或研磨砂预算不符")
    require(stone["grants"] == [{"item_id": "gem_choice_all_12", "quantity": 1}] and
            dust["grants"][0]["item_id"] == catalog["upgrade_rules"]["dust_item_id"],
            "升满样例中的母石/研磨砂与商品发放不符")
    require(stone["price"][0]["quantity"] + cost_week <= (10 * 24 + 200) * 7,
            "普通城一周收入无法购买样例母石及研磨砂")
    weeks = (total_sand + weekly_sand - 1) // weekly_sand
    require(sample["weekly_dust_from_sheji"] == weekly_sand and
            sample["first_stone_weeks_if_all_dust_spent_on_it"] == weeks, "周兑换进度计算错误")
    require([r["slots"] for r in sample["loadout_budgets"]] == [1, 8, 18], "缺少8/18槽预算")
    for row in sample["loadout_budgets"]:
        count = row["slots"]
        require((row["starting_level"], row["target_level"], row["source_stones"]) == (start, target, count),
                f"历史样例的{count}槽母石或档位错误")
        needed = count * total_sand
        packs = (needed + dust["grants"][0]["quantity"] - 1) // dust["grants"][0]["quantity"]
        needed_weeks = (packs + dust["limit"] - 1) // dust["limit"]
        cost = stone["price"][0]["quantity"] * count + packs * dust["price"][0]["quantity"]
        require((row["required_dust"], row["dust_packs"], row["dust_weeks"], row["total_sheji_coins"])
                == (needed, packs, needed_weeks, cost), f"{count}槽经济预算错误")
        require(row["base_stone_weeks"] == count <= needed_weeks, "母石限购周期不符")
    require(weeks == 4 and sample["eight_slot_weeks_for_dust_only"] == 25
            and sample["eighteen_slot_weeks_for_dust_only"] == 57
            and sample["eighteen_gems_dust"] == total_sand * 18, "免费养成样例不符")


def capacity(catalog: dict, level: int, saved_floor: int = 0) -> int:
    """读取迁移时固化的原槽权益；之后不从装备或已填槽数量反推。"""
    rules = catalog["socket_rules"]
    require(level >= 1 and 0 <= saved_floor <= catalog["migration"]["legacy_floor"]["max_legacy_capacity"],
            "主公等级或旧槽位凭据有误")
    level_slots = max(r["slots"] for r in rules["free_capacity_by_account_level"] if r["min_account_level"] <= level)
    return min(rules["slots"], max(level_slots, saved_floor))


def migrate_slots(catalog: dict, old_slots: dict[str, list[str | None]], unlocked: int) -> tuple[list[str], list[str]]:
    """参照迁移顺序演算旧将身四件装具，不写运行时数据。"""
    active, returned = [], []
    counts = Counter()
    rules = catalog["socket_rules"]
    for slot in catalog["migration"]["equipment_order"]:
        for item_id in old_slots[slot]:
            if item_id is None:
                continue
            color = item_id.rsplit("_", 1)[0]
            if len(active) < unlocked and counts[color] < rules["max_per_type"]:
                active.append(item_id)
                counts[color] += 1
            else:
                returned.append(item_id)
    return active, returned


def check_gems(catalog: dict, inventory: dict, shops: dict) -> None:
    rules = catalog["socket_rules"]
    colors = {t["type_id"] for t in catalog["types"]}
    require(len(catalog["types"]) == len(colors) == 12 and LEGACY_TYPES <= colors, "灵玉流派有误")
    require(rules["owner"] == "hero_instance" and rules["slots"] == 18 and rules["unlocked_slots_at_launch"] == 8
            and rules["max_per_type"] == 2 and rules["slot_unlock_cost"] == [], "将身独立槽位规则错误")
    require(rules["innate"] and not rules["collectible_instances"] and rules["free_switch_type"],
            "自带灵玉应可免费切换且无需实体")
    max_level = rules["max_level"]
    require((rules["max_stage"], rules["levels_per_stage"], max_level) == (36, 10, 360),
            "灵玉需覆盖36阶×10级")
    defaults = Counter(rules["default_slot_types"])
    require(sum(defaults.values()) == rules["slots"] and defaults.keys() <= colors
            and max(defaults.values()) <= rules["max_per_type"], "灵玉默认槽位或同类数量错误")
    for level, expected in [(1, 8), (19, 8), (20, 10), (39, 10), (40, 12), (59, 12),
                            (60, 14), (79, 14), (80, 16), (99, 16), (100, 18), (200, 18)]:
        require(capacity(catalog, level) == expected, f"主公{level}级免费孔位错误")
        require(capacity(catalog, level, 16) == max(16, expected), "旧将16孔未随等级正确保留")
    legacy_right = catalog["migration"]["legacy_floor"]
    require(legacy_right["snapshot_once"] and legacy_right["counts_empty_unlocked_positions"]
            and legacy_right["new_heroes_floor"] == 0
            and legacy_right["default_for_old_fixed_four_by_four_layout"] == 16,
            "旧将容量权益可重复获得或未计空孔")
    check_levels(catalog, max_level)
    check_legacy_items(inventory, colors)
    check_costs(catalog, max_level)
    check_sources(catalog, shops)
    legacy = {
        "weapon": ["gem_ruby_12"] * 4,
        "helm": ["gem_emerald_9", "gem_sapphire_7", "gem_ruby_2", "gem_sun_1"],
        "armor": ["gem_iron_6", None, "gem_violet_10", "gem_emerald_12"],
        "boots": ["gem_sun_12", None, "gem_iron_5", "gem_sapphire_1"],
    }
    active, returned = migrate_slots(catalog, legacy, capacity(catalog, 1, 16))
    require(active == ["gem_ruby_12", "gem_ruby_12", "gem_emerald_9", "gem_sapphire_7",
                       "gem_sun_1", "gem_iron_6", "gem_violet_10", "gem_emerald_12",
                       "gem_sun_12", "gem_iron_5", "gem_sapphire_1"],
            "旧装备中的合法宝石迁移顺序有误")
    original = Counter(i for slots in legacy.values() for i in slots if i is not None)
    require(Counter(active) + Counter(returned) == original, "迁移没有保留原等级或数量")
    old_eight, overflow = migrate_slots(catalog, legacy, capacity(catalog, 1, 8))
    require(len(old_eight) == 8 and Counter(old_eight) + Counter(overflow) == original,
            "旧小容量角色的溢出宝石未完整退还")
    caps = catalog["caps"]
    require(rules["slot_numbers"] == list(range(1, rules["slots"] + 1)) and
            caps["max_contributing_slots"] == rules["slots"] and caps["max_same_type"] == rules["max_per_type"] and
            caps["required_distinct_types_at_full"] == 9 and not rules["team_aura"],
            "满配将身孔位、组合或团队范围错误")
    require([c["slots"] for c in caps["per_capacity"]]
            == [r["slots"] for r in rules["free_capacity_by_account_level"]], "孔位预算与可用槽位不符")
    for cap in caps["per_capacity"]:
        count = cap["slots"]
        require(cap["max_type_copies"] == rules["max_per_type"] and
                cap["minimum_distinct_types"] * cap["max_type_copies"] == count and
                cap["team_six_hero_slots"] == 6 * count, "单将最低种类或六将预算不符")


if __name__ == "__main__":
    def read(name: str) -> dict:
        return json.loads((CONFIG_DIR / f"{name}.json").read_text("utf-8"))

    check_gems(read("gem_catalog"), read("items"), read("shops"))
    print("灵玉配表通过：8→18个免费槽、12种×360级、逐级直升、历史物品与槽位返还守恒。")
