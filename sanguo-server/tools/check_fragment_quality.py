"""核对五类定向碎片、原有自选范围、获得成本及特殊合成材料。"""

from collections import Counter


def require(ok: bool, message: str) -> None:
    if not ok:
        raise ValueError(message)


def check_fragments(tables: dict, generals: dict, spells: dict, residence: dict, lord: dict) -> None:
    inventory = tables["items"]
    rows = {row["item_id"]: row for row in inventory["items"]}
    rule = inventory["named_fragment_rules"]
    families = rule["families"]
    entities = {
        "general": list(generals.values()), "stratagem": list(spells.values()),
        "residence": residence["characters"],
        **{key: value["entries"] for key, value in lord["collections"].items()},
    }
    require(set(families) == set(entities) == {"general", "stratagem", "residence", "lord_artifact", "antique"},
            "具名碎片族与实体源不符")
    require(set(rule["quality_domains"]["general"]) == {"white", "green", "blue", "purple", "red", "gold"} and
            set(rule["quality_domains"]["collection"]) == {"rare", "epic", "legend"}, "品质枚举不符")
    synth = rule["synthesis"]
    require(synth["match_fields"] == ["family", "target_id"] and synth["source_quality"] == "entity_catalog" and
            not any(synth[k] for k in ("permit_same_quality_substitution", "permit_other_family",
                                       "permit_unopened_boxes", "auto_unlock")) and
            synth["atomic_debit_and_award"] and synth["idempotent_replay"] and synth["source_pool_immutable"],
            "具名碎片允许替代、自动扣片或重发")
    expected_counts = {"general": 280, "stratagem": 20, "residence": 200, "lord_artifact": 80, "antique": 80}
    assigned = {}
    for family, source in entities.items():
        spec = families[family]
        valid = rule["quality_domains"][spec["quality_domain"]]
        same = [row for row in rows.values() if row["kind"] == spec["shard_kind"]
                and (not spec["item_family_filter"] or row.get("family") == family)]
        by_id = {row[spec["target_id_field"]]: row for row in same}
        require(len(by_id) == len(source) == len(same) == expected_counts[family], f"{family}目录未逐一覆盖")
        require(Counter(src["quality"] for src in source) == spec["quality_count"]
                and set(spec["quality_count"]) == set(valid), f"{family}分档数与实体不符")
        required = {"general": dict.fromkeys(valid, 100), "stratagem": {"rare": 10, "epic": 20, "legend": 40},
                    "residence": dict.fromkeys(valid, 100), "lord_artifact": dict.fromkeys(valid, 40),
                    "antique": dict.fromkeys(valid, 40)}[family]
        require(spec["shards_by_quality"] == required, f"{family}合成档位有误")
        for src in source:
            target = src["id"]
            shard = by_id[target]
            if family in {"general", "stratagem"}:
                expected_item_id = f"{family}_shard_{target}"
            elif family == "residence":
                expected_item_id = src["shard_item_id"]
            else:
                expected_item_id = src["unlock_item_id"]
            require(shard["item_id"] == expected_item_id, f"{family}/{target}的同品质碎片互指")
            require(shard["quality"] == src["quality"] and shard["quality"] in valid and
                    shard["quality_domain"] == spec["quality_domain"], f"{shard['item_id']}与实体品质不符")
            require(shard["item_id"] not in assigned, "不同族共用了同一个碎片ID")
            assigned[shard["item_id"]] = (family, target, src["quality"])
            for whole_id in ([f"{family}_{target}"] if family in {"general", "stratagem"} else
                             [f"companion_{target}"] if family == "residence" and target <= 8 else []):
                whole = rows[whole_id]
                require(whole["quality"] == src["quality"] and whole["quality_domain"] == spec["quality_domain"],
                        f"{whole_id}与其碎片品质不符")
                assigned[whole_id] = (family, target, src["quality"])
        require(len({(family, t) for t in by_id}) == len(source), f"{family}的碎片目标有重复")

    for box in rows.values():
        if box["kind"] != "select_one":
            continue
        options = box["choices"]
        targets = [assigned[k] for k in options if k in assigned]
        if not targets:
            continue
        filt = box["quality_filter"]
        require(len(options) == len(targets) == len(set(options)), f"{box['item_id']}含跨族或重复选项")
        require({f for f, _, _ in targets} == {filt["family"]} and
                {q for _, _, q in targets} == set(filt["allowed"]), f"{box['item_id']}品质筛选越权或漏选")
        require(filt["scope"] == "intersection_with_explicit_choices" and filt["output_quantity"] == 1,
                f"{box['item_id']}须保留显式白名单与一次一份的权利")
        if len(filt["allowed"]) == 1:
            require(box["quality"] == filt["allowed"][0], f"{box['item_id']}单档箱显示与实际不符")
        for quality in filt["allowed"]:
            display_ids = [opt for opt in options if assigned[opt][2] == quality]
            require(display_ids and all(i in options for i in display_ids), f"{box['item_id']}筛选后越过原权益")
    require(rows["companion_choice"]["choices"] == [f"companion_{i}" for i in range(1, 9)],
            "八人信物箱选项被扩大")
    for quality in ("rare", "epic", "legend"):
        spellset = {r["id"] for r in spells.values() if r["quality"] == quality}
        require(set(rows[f"{quality}_stratagem_shard_choice"]["choices"]) ==
                {f"stratagem_shard_{i}" for i in spellset}, f"{quality}锦囊碎片自选遗漏或串档")
    for quality in ("blue", "purple", "red"):
        pool = {f"general_shard_{gid}" for gid, value in generals.items() if value["quality"] == quality}
        require(set(rows[f"{quality}_shard_choice"]["choices"]) == pool, f"{quality}武将定向池异常")
    for item_id in ["seal_shard", "lord_gem", "flag_thread", "inscription_ink", "weapon_soul", "gem_ruby_1"]:
        require(item_id not in assigned, f"通用材料{item_id}被当作定向解锁碎片")
    require(rows["purple_full_cultivation_choice"]["quality_filter"]["allowed"] == ["purple"] and
            rows["counter_stratagem_max_choice"]["quality_filter"]["allowed"] == ["legend"], "限定型礼盒档位异常")

    offers = {o["offer_id"]: o for s in tables["shops"]["shops"] for o in s["offers"]}
    budgets = tables["economy"]["fragment_route_budgets"]
    for case in budgets["shop_cases"]:
        offer = offers[case["offer_id"]]
        box = rows[offer["grants"][0]["item_id"]]
        filt = box["quality_filter"]
        require(filt["family"] == case["family"] and
                (case["quality"] == "any" or case["quality"] in filt["allowed"]), "预算使用了别系或别档箱")
        required = {families[case["family"]]["shards_by_quality"][q] for q in filt["allowed"]}
        require(required == {case["named_shards_needed"]}, "预算门槛与同ID合成规则不符")
        per_purchase = offer["grants"][0]["quantity"]
        needed = (case["named_shards_needed"] + per_purchase - 1) // per_purchase
        cost = needed * offer["price"][0]["quantity"]
        windows = (needed + offer["limit"] - 1) // offer["limit"]
        require((needed, cost, windows) == (case["boxes_bought"], case["currency_cost"], case["weekly_windows"]),
                f"{case['offer_id']}预算不符")
    visit = residence["acquisition"]
    example = budgets["residence_case"]
    require(example["shards_needed"] == visit["synthesis"]["required_shards"] and
            example["shards_per_targeted_visit"] == visit["shards_per_visit"] and
            example["visits_needed"] * visit["shards_per_visit"] == example["shards_needed"] and
            example["free_visits_per_day"] == visit["daily_free_visits"] and
            visit["daily_free_visits"] < example["visits_needed"] <= visit["daily_free_visits"] +
            visit["bonus_visits_per_day"], "红颜定向合成的免费日程有误")
    alternatives = tables["tasks_rewards"]["metric_alternatives"]
    require("tower_sweep_claim" in alternatives["sandtable_imperial_or_tower"] and
            "arena_unranked_drill_completed" in alternatives["arena_challenges"],
            "满塔或无演武候选时，日活缺常驻完成入口")
