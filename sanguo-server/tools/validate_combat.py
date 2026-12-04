"""验证策划源表的武将、技能、锦囊、状态与编队引用。"""

import argparse
import json
import math
import re
from collections import Counter
from pathlib import Path


CONFIGS = Path(__file__).resolve().parents[1] / "configs"
QUALITY_SIZES = {"white": 9, "green": 11, "blue": 15, "purple": 17, "red": 12, "gold": 6}
FACTIONS = ("wei", "shu", "wu", "qun")
TROOPS = {"spear", "cav", "archer", "shield"}
MODES = {"pve", "arena", "sheji", "sandtable", "imperial"}
UNITS = {"ratio", "ticks", "count", "rage", "distance", "hp", "hours"}
STRATAGEM_IDS = set(range(101, 109)) | set(range(201, 209)) | set(range(301, 305))


def require(ok: bool, message: str) -> None:
    if not ok:
        raise ValueError(message)


def read_json(directory: Path, name: str):
    return json.loads((directory / (name + ".json")).read_text(encoding="utf-8-sig"))


def index(rows: list, field: str, label: str) -> dict:
    keyed = {row[field]: row for row in rows}
    require(len(keyed) == len(rows), f"{label} 存在重复 {field}")
    return keyed


def check_rules(label: str, rules: list, targets: set, statuses: set, events: set) -> None:
    require(isinstance(rules, list) and bool(rules), f"{label} 无效果")
    for rule in rules:
        context = f"{label}/{rule['effect']}"
        for field in ("event", "target", "effect", "description"):
            require(isinstance(rule[field], str) and bool(rule[field].strip()), f"{context} 缺 {field}")
        require(rule["target"] in targets, f"{context} 无法选择 {rule['target']}")
        require(rule["event"] in events, f"{context} 引用未知事件 {rule['event']}")
        status_refs = set(re.findall(r"\bS\d{2}\b", rule["description"]))
        require(status_refs <= statuses, f"{context} 引用未知状态 {status_refs - statuses}")
        for key, val in rule["parameters"].items():
            require(val["unit"] in UNITS, f"{context}.{key} 单位错误")
            endpoints = [val["lv1"], val["max"]]
            require(all(type(v) in (int, float) and math.isfinite(v) and v >= 0 for v in endpoints),
                    f"{context}.{key} 端点错误")
            if val["unit"] != "ratio":
                require(all(int(v) == v for v in endpoints), f"{context}.{key} 需要整数端点")


def check_roster(heroes: dict, skills: dict, targets: set, statuses: set, events: set, quality_caps: dict) -> int:
    bindings = index(skills["bindings"], "general_id", "技能归属")
    require(set(heroes) == set(bindings), "武将与技能归属 ID 不一致")
    require(len({hero["name"] for hero in heroes.values()}) == len(heroes), "武将重名")
    require(skills["levels"] == {"passive": 15, "ultimate": 15, "weapon": 1}, "技能等级范围错误")
    weapon_caps = {q: row["weapon_cap"] for q, row in quality_caps.items() if row["unlock_weapon"]}
    trait_ranks = skills["weapon_trait_rank"]
    require(trait_ranks.keys() == weapon_caps.keys() and
            all(type(rank) is int and 0 < rank <= weapon_caps[q] for q, rank in trait_ranks.items()),
            "专武被动缺少适用品阶或解锁等级高于成长上限")
    expected = Counter({(q, f): count for q, count in QUALITY_SIZES.items() for f in FACTIONS})
    observed = Counter((hero["quality"], hero["faction"]) for hero in heroes.values())
    require(expected == observed, "六品四阵营数量不符")
    referenced = set()
    slots = 0
    for gid, hero in heroes.items():
        group = list(QUALITY_SIZES).index(hero["quality"]) + 1
        faction = FACTIONS.index(hero["faction"]) + 1
        require(gid // 100 == group * 10 + faction and 1 <= gid % 100 <= QUALITY_SIZES[hero["quality"]],
                f"{gid} 编码与阵营或品阶不符")
        require(hero["troop"] in TROOPS and 0 < hero["ult_ratio_lv1"] <= hero["ult_ratio_max"],
                f"{gid} 兵种或大招倍率错误")
        row = bindings[gid]
        require(bool(hero["weapon_name"]) == ("weapon" in row) == (hero["quality"] in weapon_caps),
                f"{gid} 专武不匹配")
        for role, prefix in (("passive", "p"), ("ultimate", "u"), ("weapon", "w")):
            if role == "weapon" and group < 5:
                continue
            key = row[role]
            require(key.startswith(prefix + ".") and key in skills["profiles"], f"{gid}.{role} 引用错误")
            if group == 6:
                require(key == f"{prefix}.{gid}", f"{gid} 未保留独立的彩金机制")
            referenced.add(key)
            slots += 1
    for key, rules in skills["profiles"].items():
        require(key in referenced, f"未使用技能组 {key}")
        check_rules(key, rules, targets, statuses, events)
    return slots


def check_formations(formation: dict, heroes: dict, combat: dict, study: list) -> None:
    require(set(formation["presets"]) == set(formation["snapshot"]) == set(combat["timeout_winner"]) == MODES,
            "玩法快照或超时规则不完整")
    grid = formation["grid"]
    require((grid["lanes"], grid["cols"], grid["capacity"]) == (3, 4, 6), "编队尺寸错误")
    require(all(x + y == combat["field"]["width"] for x, y in
                zip(grid["attacker_x"], grid["defender_x"], strict=True)), "双方布阵坐标不对称")
    fids = index(formation["formations"], "id", "阵法")
    require({k: v["name"] for k, v in fids.items()} == {v["id"]: v["name"] for v in study},
            "阵法与研习配置不匹配")
    for entry in fids.values():
        require(set(entry["lanes"]) <= set(range(grid["lanes"])) and
                set(entry["cols"]) <= set(range(grid["cols"])) and entry["cap"], f"{entry['name']} 阵法越界")
    for team in formation["sample_presets"]:
        slots = team["slots"]
        positions = {s for s, _ in slots}
        members = {g for _, g in slots}
        require(1 <= len(slots) <= grid["capacity"] and len(positions) == len(members) == len(slots) and
                positions <= set(range(12)) and members <= heroes.keys() and
                team["commander_general_id"] in members and team["formation_id"] in fids,
                f"{team['name']} 编队不可用")


def check_stratagem_tiers(strata: dict, inventory: dict, formation: dict) -> None:
    tiers = {"rare": ("精良", 4, 10), "epic": ("史诗", 7, 20), "legend": ("传说", 9, 40)}
    actual_sizes = Counter(row["quality"] for row in strata.values())
    require(actual_sizes == {tier: size for tier, (_, size, _) in tiers.items()}, "锦囊三档数量须为4/7/9")
    costs = {tier: cost for tier, (_, _, cost) in tiers.items()}
    require(inventory["stratagem_shard_recipe_by_quality"] == costs, "锦囊同名碎片配方须为10/20/40")
    items = index(inventory["items"], "item_id", "物品")
    for tier, (label, _, _) in tiers.items():
        members = {sid for sid, card in strata.items() if card["quality"] == tier}
        for suffix, kind, part in (("choice", "stratagem", "自选箱"),
                                   ("shard_choice", "stratagem_shard", "自选碎片")):
            box = items[f"{tier}_stratagem_{suffix}"]
            expected = {f"{kind}_{sid}" for sid in members}
            require(box["name"] == f"{label}锦囊{part}" and box["kind"] == "select_one"
                    and len(box["choices"]) == len(expected) and set(box["choices"]) == expected,
                    f"{label}锦囊{part}的显示名或同品质可选项错误")
            for item_id in expected:
                entry = items[item_id]
                require(entry["kind"] == kind and entry["stratagem_id"] in members
                        and item_id == f"{kind}_{entry['stratagem_id']}", f"{item_id} 锦囊实物引用错误")
    require(formation["validation"]["stratagem_slots_per_general"] == 1
            and formation["validation"]["sandtable_subteams"]["unique_stratagem_instance_across_subteams"],
            "每将一槽，沙盘三支并行队伍不能共用同一实物")

    # 参数、事件及目标来自同一规则行，避免把单方阵免伤用于整队或重复计算驻营次数。
    examples = (
        (303, "rare", "map_march_begin", "march_mod", "own_army",
         {"speed": (0.25, 0.60), "cost_reduction": (0.20, 0.20)}),
        (104, "epic", "camp_flooded", "camp_flood_guard", "own_camp", {"uses_per_camp": (1, 1)}),
        (104, "epic", "water_battle_start", "water_shield", "self",
         {"block": (0.15, 0.30), "final_res": (0.10, 0.22)}),
        (102, "legend", "fire_spread_tick", "spread_immunity", "self", {"reduction": (1, 1)}),
        (102, "legend", "fire_penalty_or_burn", "fire_resist", "self", {"reduction": (0.30, 0.60)}),
    )
    for sid, tier, event, effect, target, limits in examples:
        rules = [r for r in strata[sid]["rules"] if r["event"] == event and r["effect"] == effect]
        require(strata[sid]["quality"] == tier and len(rules) == 1 and rules[0]["target"] == target,
                f"锦囊 {sid} 的品质、触发时点或作用对象错误")
        params = rules[0]["parameters"]
        require(all((params[key]["lv1"], params[key]["max"]) == endpoints for key, endpoints in limits.items()),
                f"锦囊 {sid}/{effect} 的等级端点错误")


def validate(directory: Path) -> str:
    heroes = index(read_json(directory, "generals"), "id", "武将")
    skills = read_json(directory, "general_skills")
    combat = read_json(directory, "combat_rules")
    targets = set(combat["target_selectors"])
    events = set(combat["trigger_events"])
    statuses = set(index(combat["statuses"], "id", "状态"))
    require(statuses == {f"S{i:02}" for i in range(1, 15)}, "核心状态清单错误")
    status_rows = {r["id"]: r for r in combat["statuses"]}
    require(status_rows["S08"]["dispellable"] and not status_rows["S09"]["dispellable"]
            and combat["resolve"]["friendly_cleanse_filter"] == "dispellable_negative_status",
            "华佗群体净化应可除普通灼烧，保留不可驱散的业火")
    huatuo = next(r for r in skills["bindings"] if r["general_id"] == 6405)
    require(any(r["effect"] == "purify_regen" and r["target"] == "all_allies"
                for r in skills["profiles"][huatuo["ultimate"]]), "华佗大招的群体净化归属错误")
    require(status_rows["S13"]["refresh"] == "once_per_source"
            and status_rows["S13"]["expiration_hp_policy"] == "retain_current_hp", "锁血到期必须保留实际剩余兵力")
    wheel = combat["battle_runtime"]["wheel_draw"]
    require(combat["timeout_winner"][wheel["mode"]] == "draw_keep_hp"
            and set(wheel["preserve"]) == {"remaining_hp","rage"} and not wheel["change_owner"]
            and wheel["attacker_position"] == "previous_standable_node" and wheel["defender_position"] == "current_node"
            and not wheel["reapply_initial_rage_on_next_encounter"], "九州平局站位、兵力或怒气继承错误")
    growth = read_json(directory, "growth_system")
    slots = check_roster(heroes, skills, targets, statuses, events, growth["permanent_quality_caps"])
    strata = index(read_json(directory, "stratagems"), "id", "锦囊")
    require(set(strata) == STRATAGEM_IDS, "锦囊 ID 列表不完整")
    for sid, item in strata.items():
        require(item["max_level"] == 10 and item["quality"] in {"rare", "epic", "legend"},
                f"锦囊 {sid} 等级或品质错误")
        check_rules(f"锦囊 {sid}", item["rules"], targets, statuses, events)
        endpoints = {(p["lv1"], p["max"]) for rule in item["rules"] for p in rule["parameters"].values()}
        require((item["lv1_val"], item["lv10_val"]) in endpoints, f"锦囊 {sid} 的主效果与旧字段不一致")
    formation = read_json(directory, "formation_rules")
    check_formations(formation, heroes, combat, read_json(directory, "growth_details")["formations"])
    check_stratagem_tiers(strata, read_json(directory, "items"), formation)
    return (f"{len(heroes)} generals, {slots - 72} hero skills, 72 weapon traits, "
            f"{len(strata)} stratagems, {len(statuses)} statuses, {len(MODES)} formation modes")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--config-dir", type=Path, default=CONFIGS)
    args = parser.parse_args()
    try:
        print("[OK]", validate(args.config_dir))
    except (ValueError, KeyError, TypeError, OSError) as error:
        parser.exit(1, f"[ERROR] {error}\n")
