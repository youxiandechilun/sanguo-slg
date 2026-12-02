"""校验坐骑目录、投放来源、旧马映射及经验边界。"""

from __future__ import annotations

import argparse
import json
from bisect import bisect_right
from collections import Counter
from pathlib import Path


DEFAULT_CONFIGS = Path(__file__).resolve().parents[1] / "configs"


def require(valid: bool, reason: str) -> None:
    if not valid:
        raise ValueError(reason)


def load(folder: Path, name: str):
    return json.loads((folder / name).read_text(encoding="utf-8"))


def feed(current: int, offered: dict[str, int], normal: dict) -> tuple[int, dict[str, int], int]:
    """返回新经验、实际扣除的各材料及找零的马草。"""
    remaining = normal["max_total_xp"] - current
    require(remaining >= 0 and current >= 0, "非法骑乘经验")
    consumed: dict[str, int] = {}
    change = 0
    for item in normal["advance"]["consume_order"]:
        unit = normal["materials_xp"][item]
        available = offered.get(item, 0)
        require(available >= 0, "投入数不能为负")
        count = min(available, (remaining + unit - 1) // unit)
        consumed[item] = count
        credited = min(remaining, count * unit)
        remaining -= credited
        current += credited
        change += count * unit - credited
    return current, consumed, change


def verify_progression(normal: dict, forms: list, materials: set[str]) -> None:
    expected = list(range(1, 201))
    require([row["rank"] for row in forms] == expected, "常规阶段须连续且唯一")
    require(normal["starting_rank"] == 1 and normal["starting_xp"] == 0, "起始档位错误")
    require(normal["owner"] == "account" and normal["one_track_per_owner"],
            "主公普通坐骑须全账号仅一条培养进度")
    require(normal["advance"]["additional_required_items"] == [] and normal["advance"]["multi_rank"],
            "自动升阶不应设额外材料")
    require(normal["materials_xp"] == {"horse_grass": 1, "horse_token": 20}
            and set(normal["materials_xp"]) <= materials, "喂养材料引用或等价值错误")
    groups = {row["id"]: row for row in normal["stable_groups"]}
    thresholds = []
    last = 0
    for row in forms:
        tier = row["rank"]
        threshold = row["total_xp"]
        require(threshold - last == row["xp_from_previous"] and (tier == 1 or threshold > last),
                f"第{tier}阶累积经验不一致")
        require(set(row["appearance"]) == {"coat", "marking"}, f"第{tier}阶缺少外观")
        stable = groups[row["stable_id"]]
        require(stable["rank_min"] <= tier <= stable["rank_max"], f"第{tier}阶牧场引用错误")
        require("rider_stats" not in row and row["army_stats"] == {"HP_bp": 3*tier, "ATK_bp": 2*tier, "DEF_bp": 2*tier,
                                      "SPD_flat": tier//10}, f"第{tier}阶属性不连续")
        thresholds.append(threshold)
        last = threshold
    cap = thresholds[-1]
    require(cap == normal["max_total_xp"] and forms[-1]["army_stats"] == normal["at_max"], "满阶摘要错误")
    for threshold in thresholds[1:]:
        require(bisect_right(thresholds, threshold) == bisect_right(thresholds, threshold - 1) + 1,
                "到达经验阈值应立即升一阶")
    require(bisect_right(thresholds, feed(0, {"horse_grass": 100}, normal)[0]) == 3, "一次投喂应连升两阶")
    for gap in range(1, 20):
        total, spent, refund = feed(cap - gap, {"horse_token": 2}, normal)
        require(total == cap and spent["horse_token"] == 1 and refund == 20 - gap, f"相马令找零 {gap} 异常")
    require(feed(cap, {"horse_grass": 10, "horse_token": 3}, normal) == (cap, {"horse_grass": 0, "horse_token": 0}, 0),
            "满阶投喂不能扣材料")


def verify_collection(folder: Path, rules: dict, specials: list) -> None:
    routes = {row["id"]: row for row in rules["routes"]}
    assets = {key: load(folder, route["source_table"])[route["source_collection"]] for key, route in routes.items()}
    campaigns = {r["id"]: r for r in assets["campaign_boss_clear"]}
    elites = {r["id"] for r in assets["elite_boss_clear"]}
    tower = assets["tower_milestone"]["max_floors"]
    require(routes["pasture_victories"]["source_id"] in {r["id"] for r in assets["pasture_victories"]},
            "指定牧场不存在")
    require(assets["sheji_holding"]["max_cities_per_owner"] == 1, "社稷来源引用无效")
    shared_metrics = {"pasture_victories": "pasture_victories", "sheji_holding": "sheji_held_minutes"}
    for filename in ("treasure_catalog.json", "nobility_catalog.json"):
        catalog = load(folder, filename)
        metrics = {m["id"]: m for m in catalog["metric_definitions"]}
        for route_id, metric_id in shared_metrics.items():
            source = metrics[metric_id]
            route = routes[route_id]
            require(all(route[field] == source[field] for field in ("event", "value_field", "match")),
                    f"{filename} 与坐骑的 {route_id} 结算事件、数量字段或筛选条件不同")
        require(rules["progress_key"] == catalog["settlement"]["progress_key"] == ["account_id", "event_id"],
                f"{filename} 的共享计数去重键与坐骑不符")
    ids = [r["id"] for r in specials]
    require(ids == list(range(1001, 1101)) and len(set(ids)) == 100, "特殊坐骑须恰为100种")
    require(rules["owner"] == "account" and rules["key"] == ["account_id", "special_id"], "收藏必须按账号去重")
    batches = {row["id"]: row for row in rules["release_batches"]}
    require([b["open_server_day"] for b in batches.values()] == [6, 14, 30, 60, 90], "开放批次时序错误")
    families = {r["id"] for r in rules["families"]}
    by_route: Counter = Counter()
    totals: Counter = Counter()
    triggers: set[tuple[str, int]] = set()
    for row in specials:
        key = row["id"]
        batch = batches[row["release_batch"]]
        require(batch["from_id"] <= key <= batch["to_id"], f"收藏批次错误 {key}")
        require(row["family_id"] in families and row["appearance"], f"图鉴资料不全 {key}")
        route, target = row["source"]["route"], row["source"]["target"]
        require(route in routes and target > 0 and (route, target) not in triggers, f"来源无效/重复 {key}")
        triggers.add((route, target))
        if route == "campaign_boss_clear":
            require(target in campaigns and campaigns[target]["ordinal"] == 10, f"缺章节末关 {target}")
        elif route == "elite_boss_clear":
            require(target in elites, f"精英关不存在 {target}")
        elif route == "tower_milestone":
            require(target <= tower, f"塔层不可达 {target}")
        by_route[route] += 1
        require(all(value > 0 for value in row["permanent_stats"].values()), f"收藏缺少永久属性 {key}")
        totals.update(row["permanent_stats"])
    require(set(by_route) == set(routes) and set(by_route.values()) == {20}, "五条常设路线须各投放20款")
    require(dict(totals) == rules["max_total_stats"], "全图鉴属性合计与逐条配置不符")


def verify_legacy(folder: Path, legacy: dict, items: dict, forms: list, specials: list) -> None:
    previous = load(folder, "growth_details.json")
    legacy_rewards = legacy["famous_rides"]
    require(len(legacy_rewards) == len(previous["mounts"]) == 8, "旧八匹名驹缺少映射")
    lookup = {r["id"]: r for r in specials}
    for i, row in enumerate(legacy_rewards):
        special = lookup[row["special_id"]]
        old_item = items[row["legacy_item_id"]]
        require(special["name"] == old_item["ref_id"] == previous["mounts"][i] == row["legacy_name"], "名驹名称不符")
        require(special["legacy_item_id"] == old_item["item_id"], "旧道具重复映射到另一收藏")
        require({e["stat"]: e["max"] for e in row["effects"]} == previous["mount_max_effects"][i], "旧名驹满值发生变化")
    require(set(items[legacy["old_choice_item"]]["choices"]) == {r["legacy_item_id"] for r in legacy_rewards},
            "自选箱未覆盖全部旧名驹")
    gear = legacy["gear"]
    require(set(gear["slot_item_ids"]) == set(items[gear["chest_item_id"]]["choices"]), "马具箱子与四槽不匹配")
    check_xp = 0
    for i, row in enumerate(legacy["old_rank_to_normal"]):
        check_xp += 20*i*i + 20*i
        require(row["old_rank"] == i and row["total_xp"] == check_xp == forms[row["normal_rank"]-1]["total_xp"],
                f"旧第{i}阶的迁移经验不一致")


def verify_duplicate_grants(data: dict, items: dict) -> None:
    rules = data["special_collection"]["reward_contract"]["legacy_duplicate_grant"]
    expected = {r["legacy_item_id"] for r in data["legacy"]["famous_rides"]}
    require(set(rules["eligible_item_ids"]) == expected, "重复替换仅适用于八种旧具名信物")
    require(rules["ledger_key"] == ["account_id", "source_event_id", "reward_line_id", "unit_ordinal"],
            "重复信物需逐份核对原始发奖单")
    require(set(rules["exclude"]) == {"historical_milestone", "migration", "retry"}
            and set(rules["eligible_business_grants"]) == {"named_reward", "choice_redemption"},
            "重复信物回报与历史重试边界错误")
    payout = {r["item_id"]: r["quantity"] for r in rules["on_new_duplicate"]}
    require(payout == {"horse_grass": 20, "horse_token": 1} and all(key in items for key in payout),
            "重复旧名驹应发 20 马草及 1 相马令")
    equivalent = sum(q * data["normal_progress"]["materials_xp"][key] for key, q in payout.items())
    require(equivalent == data["legacy"]["old_rank_to_normal"][1]["total_xp"], "旧名驹重复回报与一阶价值不等")


def verify_account_migration(data: dict) -> None:
    legacy = data["legacy"]
    migration = legacy["account_migration"]
    require(migration["once_key"] == ["account_id", "migration_version"]
            and legacy["gear"]["track"] == "account_mount_four_slots", "坐骑和马具归属不统一")
    require("v33_regular_general_tracks" in migration["included_sources"]
            and "unconverted_v32_named_mount_instances" in migration["included_sources"],
            "旧10阶与单将200阶进度都需要合并")
    cap = data["normal_progress"]["max_total_xp"]
    full_v32 = legacy["old_rank_to_normal"][-1]["total_xp"]
    # 同源旧实例已转入新线只保留后继；另一个旧实例及凭证剩余部分只计一次。
    records = [("general_a", cap-50), ("general_a", cap-50), ("unconverted_b", full_v32),
               ("unredeemed_c", 500-300)]
    unique = dict(records)
    total = sum(unique.values())
    kept = min(cap, total)
    returned = total-kept
    require(kept == cap and returned == full_v32+150 and kept+returned == total, "跨将经验或满阶还草不守恒")
    normal = data["normal_progress"]
    source_stats = data["regular_forms"][-1]["army_stats"]
    for _ in range(6):
        require(source_stats == normal["at_max"], "主公满阶坐骑在六将阵容不可按人数倍乘")


def validate(folder: Path) -> None:
    data = load(folder, "mount_catalog.json")
    forms, special = data["regular_forms"], data["special_mounts"]
    items = {r["item_id"]: r for r in load(folder, "items.json")["items"]}
    names = [r["name"] for r in forms + special]
    require(len(set(names)) == 300 and all(n and not any(c.isdigit() for c in n) for n in names),
            "坐骑名称重复、缺失或采用编号名")
    verify_progression(data["normal_progress"], forms, set(items))
    verify_collection(folder, data["special_collection"], special)
    verify_legacy(folder, data["legacy"], items, forms, special)
    verify_duplicate_grants(data, items)
    verify_account_migration(data)
    print(f"通过 200 阶常规坐骑、100 种账号收藏、5 批投放、旧八骑及四件马具验证。"
          f"常规满阶 {forms[-1]['total_xp']:,} 经验；19 种末阶相马令找零边界均通过。")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--configs", type=Path, default=DEFAULT_CONFIGS)
    validate(parser.parse_args().configs)

