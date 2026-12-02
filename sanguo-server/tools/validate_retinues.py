"""核验军师与府邸目录、旧角色兼容、稳定获取和满收集预算。"""

import argparse
import json
from collections import Counter, defaultdict
from decimal import Decimal
from pathlib import Path


CONFIG_DIR = Path(__file__).resolve().parents[1] / "configs"
ORIGINS = {"史载人物", "演义人物", "后世文艺", "原创人物"}


def read(directory: Path, name: str):
    return json.loads((directory / f"{name}.json").read_text(encoding="utf-8-sig"), parse_float=Decimal)


def check(condition: bool, message: str) -> None:
    if not condition:
        raise ValueError(message)


def roster(rows: list, count: int) -> dict:
    by_id = {r["id"]: r for r in rows}
    check(len(rows) == count and set(by_id) == set(range(1, count + 1)), "目录数量、ID或重复行错误")
    check(len({r["name"].strip() for r in rows if r["name"].strip()}) == count, "角色重名或空名")
    return by_id


def check_old(indexed: dict, catalog: dict, previous: list, module: dict, rank_key: str) -> None:
    rule = catalog["ownership"]["legacy"]
    prior = {p["id"]: p for p in previous if p["id"] <= 8}
    check(set(rule["ids"]) == set(prior) == set(range(1, 9)), "旧ID映射错误")
    old_item = module["costs"][0]
    expected = {"item_id": old_item["item_id"], "quantity": old_item["quantities"][0]}
    if rank_key == "rank":
        check(rule["unlock_cost"] == expected == rule["new_distinct_duplicate_grant"], "旧军师首次/重复材料错误")
        check(rule["legacy_unlock_rank"] == rule["on_received_named_new_rank"] == 1 and
              rule["on_same_source_retry"] == "reuse_receipt" and rule["migration"], "旧军师发放/迁移规则缺失")
    else:
        check(rule["early_silk_unlock_enabled"] is False and "unlock_cost" not in rule and
              catalog["migration"]["promised_duplicate_reward"] == expected, "旧绸缎解锁或具名补偿错误")
    for i, old in prior.items():
        check(old["name"] == indexed[i]["name"] and old["max_effect_values"] == indexed[i]["max_effect_values"],
              f"初版 {i} 名称或满级数值变动")


def check_sources(rows: dict, batches: list, acquisition: dict, stages: set, module_day: int) -> None:
    groups = {b["id"]: b for b in batches}
    check(len(groups) == len(batches), "重复批次")
    populations = Counter()
    for group in batches:
        check(group["server_day"] >= module_day and group["clear_stage_id"] in stages, "批次日期或主线ID错误")
    for rid, row in rows.items():
        src = row["source"]
        check(src["batch"] in groups and src["route"] == acquisition["route"], f"{rid} 无永久入口")
        if acquisition["route"] == "consult":
            goal = src["required_visits"]
            check(type(goal) is int and goal > 0, f"军师 {rid} 拜访门槛无效")
        group = groups[src["batch"]]
        if "first_id" in group:
            check(group["first_id"] <= rid <= group["last_id"], f"{rid} 批次号段错误")
        populations[src["batch"]] += 1
    for bid, group in groups.items():
        expected = group.get("member_count") or group["last_id"] - group["first_id"] + 1
        check(populations[bid] == expected, f"批次 {bid} 人数不符")


def check_advisors(catalog: dict, old: list, module: dict, stages: set, items: dict) -> None:
    advisors = roster(catalog["advisors"], 60)
    check_old(advisors, catalog, old, module, "rank")
    owner, acq, effects = catalog["ownership"], catalog["acquisition"], catalog["effects"]
    check(owner["max_equipped"] == 1 and owner["rank_range"] == [0, module["max_rank"]], "军师任职/成长范围错误")
    check(acq["free_visits_per_day"] > 0 and owner["material_item_id"] in items, "缺少常驻拜访或培养材料")
    check_sources(advisors, acq["batches"], acq, stages, owner["unlock_server_day"])
    loadouts = set()
    for rid, row in advisors.items():
        check(row["quality"] in {"rare", "epic", "legend", "mythic"} and row["office"] in acq["office_bonus"],
              f"军师 {rid} 品质或席位错误")
        traits = row["max_effect_values"]
        check(traits and set(traits) <= effects.keys(), f"军师 {rid} 缺效果或引用错误")
        loadouts.add(tuple(sorted(traits.items())))
        for key, value in traits.items():
            effect = effects[key]
            check(value != 0 and all(effect[k] for k in ("unit", "event", "target", "operation", "description")),
                  f"军师 {rid}.{key} 无法结算")
            check(1 <= effect["rank_start"] <= module["max_rank"], f"{key} 触发不可达")
            if effect["unit"] != "ratio":
                check(Decimal(value) == Decimal(value).to_integral_value(), f"{key} 离散单位须整数")
            if effect["operation"] == "probability_points":
                check(0 < value <= 1, f"{key} 概率加成超界")
        if rid <= 8:
            item = items[row["source"]["item_id"]]
            check(item["kind"] == "advisor" and item["ref_id"] == rid, "军师旧物品引用错误")
    check(len(loadouts) == 60 and advisors[4]["name"] == "鲁肃", "军师组合重复或旧鲁肃映射错误")


def check_residence_shards(catalog: dict, characters: dict, items: dict) -> None:
    owner, acq, migration = catalog["ownership"], catalog["acquisition"], catalog["migration"]
    recipe, tokens = acq["synthesis"], acq["named_tokens"]
    check(owner["owner"] == "lord_account" and owner["ownership_key"] == ["original_account_id","residence_id"],
          "府邸角色必须归原主公账号")
    check(acq["route"] == "targeted_visit_shards" and (acq["shards_per_visit"], acq["daily_free_visits"],
          acq["bonus_visits_per_day"]) == (25, 3, 1), "拜访发片/日限错误")
    check(recipe["required_shards"] == 100 and recipe["initial_affinity"] == 0 and
          recipe["automatic_unlock"] is False and recipe["action"] == "confirm_synthesis" and
          recipe["matching"] == "exact_residence_id", "合成数量、来源或确认方式错误")
    expected_ids = set()
    for rid, row in characters.items():
        sid = row["shard_item_id"]
        check(sid == f"residence_shard_{rid:03d}" and sid in items and
              items[sid]["kind"] == "residence_shard" and items[sid]["ref_id"] == rid,
              f"{rid} 碎片串号或缺物品")
        expected_ids.add(sid)
        source = row["source"]
        old_goal = source["legacy_visits_required"]
        check(old_goal in {2,3,4} and (rid > 8 or old_goal == 2) and "visits_required" not in source,
              f"{rid} 新拜访仍有旧直接解锁门槛")
    check(expected_ids == {k for k,v in items.items() if v["kind"] == "residence_shard"},
          "红颜碎片目录数量与角色不符")
    q = acq["shards_per_visit"]
    need_shards = recipe["required_shards"]
    check(q * acq["daily_free_visits"] < need_shards and
          q * (acq["daily_free_visits"] + acq["bonus_visits_per_day"]) == need_shards,
          "三次与第四次拜访的碎片余额错误")
    expected_tokens = {f"companion_{i}" for i in range(1,9)}
    check(set(tokens["token_ids"]) == expected_tokens == set(items[tokens["selector"]]["choices"]),
          "旧自选信物的八位目标不匹配")
    for item_id in expected_tokens:
        check(items[item_id]["kind"] == "companion" and item_id == f"companion_{items[item_id]['ref_id']}",
              f"旧信物映射错误 {item_id}")
    check(tokens["unowned_grant_shards"] == need_shards and tokens["unowned_bonus_affinity"] == 0 and
          tokens["owned_duplicate_reward"] == migration["promised_duplicate_reward"] == {"item_id":"silk","quantity":3},
          "新版具名信物越过合成或重复奖励错配")
    progress = migration["progress"]
    check(progress["precision"] == "floor" and progress["grant_numerator"] == need_shards and
          progress["denominator_field"] == "legacy_visits_required" and progress["incomplete_only"] and
          progress["unused_partial_only"], "旧拜访补片口径错误")
    for ex in progress["examples"]:
        check(0 <= ex["done"] < ex["required"] and ex["shards"] == ex["done"]*need_shards//ex["required"],
              "旧拜访进度未按单角色向下折算")
    states = {s["state"]:s for s in migration["cases"]}
    check(states["already_owned_or_delivered"]["issue_unlock_shards"] == 0 and
          states["already_owned_or_delivered"]["issue_affinity"] == 0 and
          states["old_completed_visit_pending"]["affinity_floor"] == 0 and
          states["old_named_first_pending"]["affinity_floor"] == 1 and
          all(states[k]["grant_shards"] == need_shards and not states[k]["automatic_unlock"]
              for k in ("old_completed_visit_pending","old_named_first_pending")), "旧权益首次与重复路径相交")
    promised = migration["promised_first"]
    check(promised["grant_shards"] == need_shards and promised["on_confirm_affinity_floor"] == 1 and
          promised["one_pending_per_residence"] and promised["no_new_shards_if_already_synthesized"] and
          promised["late_makeup_duplicate_silk"] == 0,
          "旧一级包补差规则错误")
    receipt = acq["receipt"]
    check(receipt["same_action"] == "reuse_receipt" and receipt["payload_mismatch"] == "reject_without_mutation"
          and states["same_source_retry"]["additional_quantity"] == 0 and
          receipt["key"] == ["original_account_id","original_source_type","source_business_id","reward_line_index"],
          "旧/新重复发奖缺少共同原始来源回执")
    check({"owned_residence_ids","affinity_by_id","commission_instances","commission_claim_receipts",
           "commission_reward_remainders","daily_visits_used","daily_bonus_claim"} <= set(owner["legacy"]["preserved"]),
          "旧持有、亲密、委派或当日次数记录缺失")


def check_residence(catalog: dict, old: list, module: dict, stages: set, items: dict) -> dict:
    characters = roster(catalog["characters"], 200)
    check_old(characters, catalog, old, module, "affinity")
    quality = catalog["quality_policy"]
    counts = Counter(r["quality"] for r in characters.values())
    check(quality["fixed_by"] == "id" and counts == quality["counts"] == {"rare":110,"epic":70,"legend":20}
          and quality["effect_multiplier"] is False, "红颜固定品质分布或作用异常")
    grades = {"legacy_dual":"legend", "legacy_signature":"epic", "office_exemplar":"legend",
              "senior_commission":"epic", "cross_office":"epic", "office_regular":"rare"}
    check(set(quality["basis"]) == set(grades), "红颜品质依据缺失")
    owner, acq = catalog["ownership"], catalog["acquisition"]
    check(owner["affinity_range"] == [0, module["max_rank"]] and owner["material_item_id"] in items,
          "亲密范围或材料错误")
    check(acq["daily_free_visits"] > 0 and set(owner["origin_labels"]) == ORIGINS, "人物分类或常驻拜访缺失")
    check_sources(characters, acq["release_batches"], acq, stages, owner["unlock_server_day"])
    check_residence_shards(catalog, characters, items)
    commissions = catalog["commissions"]
    check(0 < commissions["slots"] <= commissions["account_daily_starts"], "府邸委派次数无界")
    offices, projects = commissions["offices"], commissions["projects"]
    listed = [pid for office in offices.values() for pid in office["projects"]]
    check(len(listed) == len(set(listed)) and set(listed) == set(projects), "府邸委派索引错误")
    for pid, job in projects.items():
        check(job["reward"]["item_id"] in items and job["duration_minutes"] > 0 and job["reward"]["quantity"] > 0
              and pid in offices[job["office"]]["projects"], f"委派 {pid} 配置错误")
    legacy, expansion = defaultdict(Decimal), defaultdict(Decimal)
    budgets = catalog["passive"]["bounds"]
    check(set(budgets) == set(catalog["passive"]["definitions"]), "属性预算缺作用定义")
    for rid, row in characters.items():
        origin = row["provenance_type"]
        basis = row["quality_basis"]
        grade = row["quality"]
        check(grades.get(basis) == grade and items[row["shard_item_id"]]["quality"] == grade and
              items[row["shard_item_id"]]["quality_domain"] == "collection", f"{rid} 角色/碎片品质或依据不符")
        if rid <= 8:
            choice = "legacy_dual" if len(row["max_effect_values"]) == 2 else "legacy_signature"
            check(basis == choice and items[f"companion_{rid}"]["quality"] == grade,
                  f"旧角色 {rid} 的具名信物未继承原角色品质")
        else:
            check(basis not in {"legacy_dual","legacy_signature"}, f"{rid} 不属于初版角色")
        if basis in {"office_exemplar","cross_office"}:
            check(row.get("quality_note","").strip(), f"{rid} 缺少代表事务的逐人依据")
        check(origin in ORIGINS and row["identity_basis"] and row["deed"], f"人物 {rid} 缺原型或事务")
        if origin == "史载人物":
            check("《" in row["identity_basis"] and "》" in row["identity_basis"], f"史载原型 {rid} 缺出处")
        if origin == "原创人物":
            check("本作" in row["identity_basis"], f"原创 {rid} 未标识")
        check(row["specialty_project"] in offices[row["office"]]["projects"], f"{rid} 专长不可派遣")
        trait = row["dispatch_trait"]
        check(0 < trait["unlock_affinity"] < trait["extra_reward_unlock_affinity"] <= module["max_rank"] and
              0 < trait["time_reduction_bp"] < 10000 and 0 < trait["specialty_quantity_bonus_bp"] <= 10000,
              f"{rid} 专长不存在有效培养区间")
        effects = row["max_effect_values"]
        check(effects and set(effects) <= budgets.keys(), f"{rid} 被动属性未定义")
        subtotal = legacy if rid <= 8 else expansion
        for stat, val in effects.items():
            bp = val * 10000
            check(bp > 0 and int(bp) == bp, f"{rid}.{stat} 强度小于万分之一或未按预算精度分配")
            subtotal[stat] += bp
    for stat, budget in budgets.items():
        check(legacy[stat] == budget["legacy_max_bp"] and expansion[stat] == budget["expansion_max_bp"]
              and legacy[stat] + expansion[stat] == budget["combined_cap_bp"], f"{stat} 满收集累计值超过/不符预算")
    return dict(Counter(row["provenance_type"] for row in characters.values()))


def validate(directory: Path) -> dict:
    campaign = read(directory, "campaign")
    stages = {s["id"] for s in campaign["stages"]}
    items = {i["item_id"]: i for i in read(directory, "items")["items"]}
    old = read(directory, "growth_details")
    growth = {m["module_id"]: m for m in read(directory, "growth_upgrades")["modules"]}
    module_days = {m["id"]: m["unlock_day"] for m in read(directory, "growth_system")["modules"]}
    clock = read(directory, "account_home")["clock"]
    advisors = read(directory, "advisors_catalog")
    residence = read(directory, "residence_catalog")
    for index, data in ((19, advisors), (20, residence)):
        check(data["ownership"]["unlock_server_day"] == module_days[index] and
              data["acquisition"]["reset_local_time"] == clock["day_start"], "与开服日或全服刷新时间冲突")
    check_advisors(advisors, old["advisors"], growth[19], stages, items)
    return check_residence(residence, old["beauties"], growth[20], stages, items)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--config-dir", type=Path, default=CONFIG_DIR)
    try:
        origins = validate(parser.parse_args().config_dir)
        print("[OK] 60 advisors / 200 fixed-quality residents (110/70/20), unique 100-shard recipes / 30 commission types / 20 capped attributes", origins)
    except (KeyError, OSError, TypeError, ValueError) as error:
        parser.exit(1, f"[ERROR] {error}\n")
