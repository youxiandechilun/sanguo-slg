"""复算六档升级、五条个人养成、全名册双将羁绊、拆装与存量迁移样例。"""

import argparse
import json
from collections import Counter
from decimal import Decimal, ROUND_HALF_UP
from pathlib import Path


CONFIG_DIR = Path(__file__).resolve().parents[1] / "configs"
STATS = ("HP", "ATK", "DEF", "SPD")
QUALITY = ("white", "green", "blue", "purple", "red", "gold")
AWAKE_CAPS = ("1.4", "2.6", "4.5", "11", "24", "60")


def read(directory: Path, name: str):
    return json.loads((directory / f"{name}.json").read_text(encoding="utf-8-sig"), parse_float=Decimal)


def need(ok: bool, message: str) -> None:
    if not ok:
        raise ValueError(message)


def nearest(value: Decimal) -> int:
    return int(value.quantize(Decimal(1), rounding=ROUND_HALF_UP))


def panel(data: dict, hero: dict, level: int, potential: int) -> list[int]:
    grade = data["qualities"][hero["quality"]]
    base_q = Decimal(hero["aptitude"])
    potential_factor = (base_q + Decimal(potential) * data["potential"]["unit_tenths"] / 10) / base_q
    curve = Decimal(data["level"]["level_curve_millionths"][level - 1]) / data["level"]["curve_scale"]
    result = []
    for stat in STATS:
        growth = grade["first_level_step"][stat] * data["troop_level_factors"][hero["troop"]][stat]
        increment = growth * (level - 1 if stat == "SPD" else curve) * potential_factor
        current = nearest(hero[data["level"]["stat_keys"][stat]] + increment)
        result.append(min(2500, max(100, current)) if stat == "SPD" else current)
    return result


def check_costs(rows: list, ranks: int, allowed: set, items: dict) -> None:
    need([r["rank"] for r in rows] == list(range(1, ranks + 1)), "培养段数有缺阶")
    for row in rows:
        ids = [c["item_id"] for c in row["cost"]]
        need(ids and len(ids) == len(set(ids)) and set(ids) <= allowed <= items.keys(), "逐阶材料引用错误")
        need(all(type(c["quantity"]) is int and c["quantity"] > 0 for c in row["cost"]), "培养成本必须为正整数")


def check_growth(data: dict, heroes: dict, items: dict, skills: dict) -> None:
    curve = data["level"]["level_curve_millionths"]
    need(len(curve) == 200 and curve[:2] == [0, 1_000_000] and all(a < b for a, b in zip(curve, curve[1:])),
         "等级曲线错位")
    need(sorted(data["troop_level_factors"]) == ["archer", "cav", "shield", "spear"], "兵种缺失")
    for stat in STATS:
        steps = [data["qualities"][q]["first_level_step"][stat] for q in QUALITY]
        need(all(x < y for x, y in zip(steps, steps[1:])), f"{stat} 未体现资质档差")
    for q, cap in zip(QUALITY, AWAKE_CAPS, strict=True):
        a = data["qualities"][q]["awakening_multipliers"]
        need(len(a) == 16 and a[0] == 1 and a[-1] == Decimal(cap) and all(x < y for x, y in zip(a, a[1:])),
             f"{q} 觉醒倍率或旧十五段封顶错误")
    need(data["qualities"]["gold"]["awakening_multipliers"][10] == Decimal("35.12941"),
         "旧金将十重觉醒倍率漂移")
    for hero in heroes.values():
        q = data["qualities"][hero["quality"]]
        need(q["native_aptitude"] == hero["aptitude"] and q["awakening_multipliers"][-1] == hero["max_cultivation_mul"],
             f"{hero['id']} 旧资质/觉醒不兼容")
        initial = [hero[data["level"]["stat_keys"][s]] for s in STATS]
        # 只有实战速度夹限；个别基础表的一级速度可能低于100，预览保持原值。
        actual = panel(data, hero, 1, 0)
        need(actual[:3] == initial[:3] and actual[3] == max(100, initial[3]), f"{hero['id']} 一级面板重复放大")
        need(panel(data, hero, 1, 20) == actual and panel(data, hero, 2, 20)[0] > panel(data, hero, 2, 0)[0],
             f"{hero['id']} 潜力未单独作用于等级增量")
    examples = data["level"]["examples"]
    need(len({heroes[e["general_id"]]["troop"] for e in examples}) == 1 and
         len({heroes[e["general_id"]]["quality"] for e in examples}) >= 2, "缺同兵种跨资质对照")
    for example in examples:
        hero = heroes[example["general_id"]]
        for ix, key in (("level_from", "before"), ("level_to", "after")):
            need(panel(data, hero, example[ix], example["potential_rank"]) == example[key], f"{hero['id']} 升级样例错误")
    stars = data["stars"]
    costs = [row["cost"] for row in stars["rank_rows"]]
    need(costs == [100, 40, 80, 120, 180] and stars["duplicate_full_card_shards"] == 100 and
         [r["cumulative"] for r in stars["rank_rows"]] == [sum(costs[:i]) for i in range(1, 6)], "升星碎片账错误")
    need(all(f"general_shard_{gid}" in items for gid in heroes), "缺少同名武将碎片")
    check_costs(data["potential"]["rank_rows"], 20, {"training_order", "copper"}, items)
    check_costs(data["awakening"]["rows"], 15, {"wushuang_stone", "break_pill"}, items)
    check_costs(data["divine"]["rows"], 18, {"break_pill"}, items)
    need(sum(r["added_stat_bp"] for r in data["divine"]["rows"]) == 17400 and
         all(r["hero_level_min"] == r["rank"] * 10 for r in data["divine"]["rows"]), "旧突破累计收益错误")
    exchange = data["awakening"]["free_exchange"]
    need(exchange["input"] == {"item_id":"break_pill","quantity":10} and
         exchange["output"] == {"item_id":"wushuang_stone","quantity":1} and exchange["daily_limit"] is None,
         "无双石常驻通用来源缺失")
    artifacts = data["artifacts"]
    artifact_cap = artifacts["max_level"]
    check_costs(artifacts["rank_costs"], artifact_cap, {"forge_stone", "weapon_soul"}, items)
    trait_thresholds = skills["weapon_trait_rank"]
    need(set(artifacts["allowed_quality"]) == set(QUALITY) and artifacts["slot_per_hero"] == 1 and
         artifacts["innate"] and not artifacts["collectible_instances"] and
         (artifacts["max_stage"], artifacts["levels_per_stage"], artifact_cap) == (36, 10, 360) and
         artifacts["generic_cap"] == artifact_cap and
         artifacts["exclusive_caps"] == dict.fromkeys(trait_thresholds, artifact_cap) and
         all(0 < n <= artifact_cap for n in trait_thresholds.values()),
         "本命神器成长上限或专武被动解锁不可达")
    shape_ids = {s["id"] for s in artifacts["generic_shapes"]}
    defaults = artifacts["default_shape_by_troop"]
    need(len(shape_ids) == 4 and defaults.keys() == data["troop_level_factors"].keys()
         and set(defaults.values()) == shape_ids and
         all(s["max_unique"] for s in artifacts["generic_shapes"]), "通用器形缺失")


def evaluate_bonds(bonds: dict, heroes: dict, stars: dict, formation: set) -> tuple[dict, dict]:
    picked = {}
    for name, group in bonds["subject_variants"].items():
        owned = [gid for gid in group if gid in stars]
        if owned:
            picked[name] = min(owned, key=lambda g: (g not in formation, -stars[g], -heroes[g]["aptitude"], g))
    values = {g: Counter() for g in formation}
    active = {g: [] for g in formation}
    for relation in bonds["relations"]:
        left, right = relation["subjects"]
        if left not in picked or right not in picked:
            continue
        a, b = picked[left], picked[right]
        rank = min(stars[a], stars[b])
        stats = bonds["profiles_bp"][relation["profile"]]
        for gid in {a, b} & formation:
            active[gid].append(relation["id"])
            values[gid].update({s: series[rank - 1] for s, series in stats.items()})
    for bonuses in values.values():
        for stat in bonuses:
            bonuses[stat] = min(bonuses[stat], bonds["personal_cap_bp"][stat])
    return values, active


def check_bonds(data: dict, heroes: dict) -> None:
    b = data["bonds"]
    groups = b["subject_variants"]
    cards = [g for group in groups.values() for g in group]
    need(len(cards) == len(set(cards)) == len(heroes) and set(cards) == heroes.keys(), "羁绊原型和卡表不一一归属")
    relations = b["relations"]
    pairs = {frozenset(r["subjects"]) for r in relations}
    need(len(pairs) == len({r["id"] for r in relations}) == len(relations), "重复关系ID或人物对")
    for r in relations:
        need(len(set(r["subjects"])) == 2 and set(r["subjects"]) <= groups.keys() and r["basis"] and
             r["kind"] in {"史实","演义","架空"} and r["profile"] in b["profiles_bp"], "羁绊端点或依据错误")
    counts = Counter(subject for r in relations for subject in r["subjects"])
    need(all(counts[k] >= 2 for k in groups) and b["active_relation_limit"] is None, "有武将缺多种可生效羁绊")
    chosen = next(r for r in relations if set(r["subjects"]) == {"赵云","貂蝉"})
    need(chosen["kind"] == "架空", "赵云貂蝉标记为史实")
    for stats in b["profiles_bp"].values():
        for key, values in stats.items():
            need(len(values) == 5 and all(x < y for x, y in zip(values, values[1:])) and
                 0 < values[-1] <= b["personal_cap_bp"][key], "羁绊增益或累计预算错误")
    ex = b["example"]
    stars = {int(g): n for g,n in ex["owned_stars"].items()}
    # 其他同原型高品高星未上阵时，不应抢走低品质出阵卡的关系。
    stars.update({6202:5, 1103:1})
    values, active = evaluate_bonds(b, heroes, stars, set(ex["formation"]) | {1103})
    actor = ex["actor"]
    need(values[actor] == ex["expected_bp"] and len(active[actor]) == 3 and not values[1103],
         "赵云三关系样例、同原型优先级或两位受益边界错误")
    all_five = {g:5 for g in heroes}
    all_values, _ = evaluate_bonds(b, heroes, all_five, set(heroes))
    need(all(v <= b["personal_cap_bp"][s] for stats in all_values.values() for s,v in stats.items()), "满册羁绊超预算")


def check_transition(data: dict, items_cfg: dict) -> None:
    m = data["migration"]
    need(m["legacy_rank_map"] == {"old_cultivation_to":"awakening_rank","old_break_to":"divine_rank","same_numeric_rank":True},
         "旧觉醒/神将阶段编码变化")
    need(m["whole_card_receipt_ref"] == "items.json.general_asset_migration.old_whole_cards"
         and items_cfg["general_asset_migration"]["old_whole_cards"], "旧整卡有两个结算来源")
    for x in m["idle_copy_examples"]:
        first = int(not x["owned"] and x["copies"] > 0)
        need(x["new_star"] == first and x["issued_shards"] == (x["copies"] - first) * 100, "闲置整卡重复发片")
    rb = data["rebirth"]
    # v3.4 旧背包实例的兼容样例，与 v3.7 运行时自带进度复位分开。
    ledger = rb["ledger"]
    need(set(ledger["retained_tracks"]).isdisjoint(ledger["refundable_tracks"]) and rb["price"] == 0 and
         ledger["consume_each_spend_once"] and ledger["retain_account_mount_and_tack"] and
         "account_mounts_and_four_tack_slots" in rb["retain"] and not any("mount" in x for x in rb["remove_to_bag"]),
         "重生退账与保留状态冲突")
    need("hero_jade_instance_ids" in rb["remove_to_bag"] and "four_equipment_instance_ids" in rb["remove_to_bag"]
         and rb["reset_to"]["artifact_rank"] == 0 and "stars" not in rb["reset_to"],
         "旧版重生样例的灵玉、装备、星级或神器处理错误")
    sample = rb["example"]
    processed = set()
    for expected in [sample["refund"], sample["second_fresh_refund"]]:
        refund = Counter()
        for debit in sample["debits"]:
            if debit["id"] not in processed and debit["track"] in ledger["refundable_tracks"]:
                refund[debit["asset"]] += debit["quantity"]
                processed.add(debit["id"])
        need(dict(refund) == expected, "实际投入或二次重生算例错误")
    need(sample["before_star"] == sample["after_star"] and sample["unspent_shards"] == sample["after_shards"]
         and sample["after_artifact_rank"] == 0, "样例重生前后状态不符")


def validate(directory: Path) -> str:
    data = read(directory,"hero_growth")
    heroes = {h["id"]:h for h in read(directory,"generals")}
    items_cfg = read(directory,"items")
    items = {i["item_id"]:i for i in items_cfg["items"]}
    check_growth(data, heroes, items, read(directory,"general_skills"))
    check_bonds(data, heroes)
    check_transition(data, items_cfg)
    return f"{len(heroes)} generals, six level curves, five stars, 20 potential / 15 awakening / 18 divine, {len(data['bonds']['relations'])} pair bonds, 4 common artifacts"


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--config-dir", type=Path, default=CONFIG_DIR)
    try:
        print("[OK]", validate(parser.parse_args().config_dir))
    except (KeyError, OSError, TypeError, ValueError) as err:
        parser.exit(1, f"[ERROR] {err}\n")
