"""核验珍宝与爵位的阶序、永久收藏及旧档映射。"""
import json
from bisect import bisect_right
from collections import Counter
from pathlib import Path

CONFIGS = Path(__file__).resolve().parents[1] / "configs"


def require(value, message):
    if not value:
        raise ValueError(message)


def read(name):
    return json.loads((CONFIGS / f"{name}.json").read_text(encoding="utf-8"))


def check_catalog(name, catalog, open_day, growth_id, stat_key, tables):
    ranks = catalog["regular"]
    special = catalog["special"]
    require(len(ranks) == 200 and len(special) == 100, f"{name} 普通及特殊数量")
    rows = ranks + special
    for field in ("id", "name"):
        require(len({r[field] for r in rows}) == len(rows), f"{name} {field}重复")
    progression = catalog["progression"]
    meta = next(r for r in tables["growth_system"]["modules"] if r["id"] == growth_id)
    require(progression["first_unlock_day"] == open_day == meta["unlock_day"], f"{name} 开放日")
    initial_rank = progression["initial_rank"]
    total = 0
    costs = [r["total_exp"] for r in ranks]
    previous = {}
    for i, row in enumerate(ranks, 1):
        step = row["exp_from_previous"]
        require(row["rank"] == i and type(step) is int and (step > 0 or i == initial_rank == 1), f"{name} 阶序 {i}")
        total += step
        require(row["total_exp"] == total and bisect_right(costs, total) == i, f"{name} 自动进阶 {i}")
        require(bisect_right(costs, total-1) == i-1, f"{name} 阈值前一经验 {i}")
        values = row[stat_key]
        require(all(type(value) is int and value > previous.get(key, 0) for key,value in values.items()), f"{name} 当前阶属性 {i}")
        previous = values
    require(bisect_right(costs, 0) == initial_rank, f"{name} 初始阶")
    require(bisect_right(costs, sum(r["exp_from_previous"] for r in ranks[:3])) == 3, f"{name} 一次投入跨阶")
    metrics = {m["id"]: m for m in catalog["metric_definitions"]}
    known_dungeons = {d["id"] for d in tables["pve_dungeons"]["daily_dungeons"]}
    max_counts = {"main_stage_highest":len(tables["campaign"]["stages"]),
                  "elite_distinct_first_wins":len(tables["campaign"]["elite"]),
                  "tower_highest":tables["pve_dungeons"]["tower"]["max_floors"]}
    bonus = Counter()
    thresholds = set()
    for r in special:
        metric, amount = r["unlock"]["metric"], r["unlock"]["at_least"]
        require(metric in metrics and type(amount) is int and amount > 0, f"{r['id']} 无效门槛")
        if metric in max_counts:
            require(amount <= max_counts[metric], f"{r['id']} 永远不可达")
        require((metric, amount) not in thresholds, f"{r['id']} 同类阶梯重复")
        thresholds.add((metric, amount))
        match = metrics[metric]["match"]
        require("dungeon_id" not in match or match["dungeon_id"] in known_dungeons, f"{r['id']} 副本来源")
        attrs = r["permanent_bonus_bp"]
        require(attrs and all(type(v) is int and v > 0 for v in attrs.values()), f"{r['id']} 常驻属性")
        bonus.update(attrs)
    require(dict(bonus) == catalog["full_special_collection_bonus_bp"], f"{name} 特殊属性总量")
    require(catalog["settlement"]["unlock_key"] == ["account_id","special_id"], f"{name} 收藏去重键")


def validate():
    keys = ("growth_system","growth_details","growth_upgrades","pve_dungeons","campaign","items")
    tables = {key:read(key) for key in keys}
    treasury = read("treasure_catalog")
    nobility = read("nobility_catalog")
    check_catalog("珍宝", treasury, 18, 18, "team_effect_bp", tables)
    check_catalog("官爵", nobility, 5, 23, "army_bonus_bp", tables)
    old = tables["growth_details"]
    by_id = {r["id"]:r for r in treasury["special"]}
    old_to_new = treasury["legacy"]["map_by_name"]
    for name, old_effect in zip(old["treasures"],old["treasure_max_effects"],strict=True):
        target = by_id[old_to_new[name]]
        require(target["name"] == name and target["legacy_equipped_effect_at_full"] == old_effect, f"丢失旧珍宝 {name}")
    item_names = {r["item_id"]:r for r in tables["items"]["items"]}
    require(set(treasury["legacy"]["item_alias"]) == set(item_names["treasure_choice"]["choices"]), "旧八件珍宝自选项须全部可发放")
    require(treasury["legacy"]["duplicate_named_item"]["grant"] == {"item_id":"treasure_jade","quantity":15}, "已收藏具名珍宝重复结算")
    for grant, sid in treasury["legacy"]["item_alias"].items():
        require(item_names[grant]["ref_id"] == by_id[sid]["name"], f"旧珍宝奖励 {grant}")
    old_ranks = old["official_ranks"]
    migration = nobility["legacy"]["rank_by_old_rank"]
    require(len(migration) == old_ranks["total_tiers"]+1 and migration[0] == 0 and migration[-1] == 200, "旧官爵映射边界")
    for band, rank in enumerate(migration[1:], 1):
        row = nobility["regular"][rank-1]
        require(row["pvp_band"] == band and row["office"] == old_ranks["names"][band-1], f"迁移官爵段 {band}")
    require(nobility["progression"]["unranked"]["pvp_band"] == 0, "未授官压制段")
    require(nobility["pvp"]["maximum_bonus_bp"] == round(old_ranks["suppress_cap"]*10000), "官爵压制上限")
    require(len(old["elite_troops"]) == len({r["name"] for r in old["elite_troops"]}) == 16, "特种兵名册")
    require(Counter(r["base"] for r in old["elite_troops"]) == dict.fromkeys(("cav","shield","archer","spear"),4), "兵种四分支")
    print("珍宝与官爵各 200 常规阶、100 个独立特殊收藏，旧珍宝/官职迁移、16 特种兵与资源门槛核验通过。")


if __name__ == "__main__":
    validate()
