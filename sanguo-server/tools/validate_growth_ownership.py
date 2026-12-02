"""验证两个养成入口、原模块归属及主公两套八十件藏品的投入和属性。"""
import json
from collections import Counter
from pathlib import Path

FOLDER = Path(__file__).resolve().parents[1] / "configs"


def read(name):
    return json.loads((FOLDER / f"{name}.json").read_text(encoding="utf-8"))


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def check_ownership(system, upgrades):
    classes = system["growth_classes"]
    require([c["id"] for c in classes] == ["hero", "lord"], "养成顶级入口")
    groups = {}
    for category in classes:
        for feature in category["features"]:
            require(feature["id"] not in groups, "重复的一级功能")
            groups[feature["id"]] = (category["id"], feature["modules"])
    require([len(c["features"]) for c in classes] == [12,17], "用户功能的分类覆盖")
    modules = {m["id"]: m for m in system["modules"]}
    use_counts = Counter()
    for feature, (owner, ids) in groups.items():
        for module_id in ids:
            m = modules[module_id]
            require((m["dim"], m["feature"]) == (owner,feature), f"模块归属 {module_id}")
            use_counts[module_id] += 1
    require(use_counts == dict.fromkeys(range(1,33),1), "旧与新模块须各归类一次")
    for r in upgrades["modules"]:
        require(r["spend_owner"] == modules[r["module_id"]]["dim"], f"费用归属 {r['module_id']}")
    require(groups["hero_artifact"] == ("hero",[7,8,9,11]), "旧武将个人装备和专武承接")
    require(groups["lord_equipment"] == ("lord",[28]) and groups["lord_artifacts"] == ("lord",[31]), "主公装备与神器区分")
    require(groups["hero_bonds"] == ("hero",[27]) and groups["chronicles"] == ("lord",[22]), "两种羁绊范围")
    require(groups["mount"] == ("lord",[17]), "坐骑全局归属")


def check_lord_collections(config, items, pve, shops, campaign, system):
    require(config["owner"] == "lord" and config["rules"]["unlock_shards"] == 40, "主公藏品所有权和解锁")
    require((config["rules"]["unlock_level"],config["rules"]["max_level"]) == (1,60), "主公藏品上限")
    policy = config["rules"]["quality_policy"]
    require(policy["fixed_by"] == "id" and policy["effect_multiplier"] is False and
            policy["family_quota"] == {"rare":5, "epic":4, "legend":1} and
            policy["budget_reference_level"] == 60, "主公藏品品质用途或器族配比错误")
    ids = set()
    names = set()
    material_ids = set()
    item_index = {r["item_id"]:r for r in items["items"]}
    drops = {
        r["item_id"]
        for t in pve["daily_dungeon_tiers"]
        for rows in t["drops_by_dungeon"].values()
        for r in rows
    } | {r["item_id"] for r in pve["daily_rules"]["bonus_schedule"]}
    offers = {g["item_id"] for shop in shops["shops"] for offer in shop["offers"] for g in offer.get("grants", [])}
    first_clear = {g["item_id"] for s in campaign["stages"] for g in s["first_clear"]}
    for key, book in config["collections"].items():
        rows = book["entries"]
        require(len(rows) == 80, f"{key} 数量")
        counts = Counter(row["quality"] for row in rows)
        require(counts == book["fixed_quality_counts"] == {"rare":40,"epic":32,"legend":8}, f"{key} 品质数量")
        require(set(book["quality_families"]) == {row["family"] for row in rows}, f"{key} 品质器族不匹配")
        for family, definition in book["quality_families"].items():
            members = [row for row in rows if row["family"] == family]
            available = {row["id"] for row in members if row["quality"] != "rare"}
            signature = {row["id"] for row in members if row["quality"] == "legend"}
            require(Counter(row["quality"] for row in members) == policy["family_quota"] and
                    available == set(definition["shortlist_ids"]) and signature == {definition["representative_id"]},
                    f"{key}/{family} 固定候选与代表器物不符")
            weights = definition["weights"]
            require(definition["basis"].strip() and definition["representative_reason"].strip() and
                    all(set(weights) == set(row["effects"]) for row in members) and
                    all(type(w) is int and w > 0 for w in weights.values()), f"{key}/{family} 缺少定档依据")
        require(system["modules"][book["module_id"]-1]["unlock_day"] == book["unlock_server_day"], f"{key} 开放日")
        ladder = book["level_costs"]
        require(len(ladder) == 59 and all(0 < a <= b for a,b in zip(ladder,ladder[1:])), f"{key} 通用材料消耗")
        material = book["item_id"]
        require(material in drops and material in item_index and material not in material_ids, f"{key} 升级材料")
        material_ids.add(material)
        box = book["shard_choice_item_id"]
        require(box in first_clear and box in offers, f"{key} 首通与常驻渠道")
        selected = set(item_index[box]["choices"])
        need = {r["unlock_item_id"] for r in rows}
        require(len(need) == 80 and selected == need, f"{key} 自选碎片未覆盖")
        total = Counter()
        for i,row in enumerate(rows,1):
            prefix = "lord_antique" if key == "antique" else key
            expected = f"{prefix}_{i:03}"
            require(row["id"] == expected and expected not in ids and row["name"] not in names, f"{key} 重名或重ID {i}")
            ids.add(expected)
            names.add(row["name"])
            shard = row["unlock_item_id"]
            require(shard == f"{key}_shard_{i:03}" and shard in item_index, f"{key} 错配碎片 {i}")
            require(item_index[shard]["quality"] == row["quality"] and
                    item_index[shard]["quality_domain"] == "collection", f"{key} {i} 碎片品质未继承")
            for stat, curve in row["effects"].items():
                a, b = curve["base_ppm"],curve["per_level_ppm"]
                require(type(a) is int and type(b) is int and min(a,b)>0, f"{key} 等级收益 {i}")
                total[stat] += a + 59*b
        require(dict(total) == book["full_collection_at_level_60_ppm"], f"{key} 满集增益")
    require(len(ids) == 160, "神器与古物目录交叉")
    old = read("treasure_catalog")
    require(not ids.intersection(r["id"] for r in old["regular"] + old["special"]), "与原200+100珍宝同ID")
    require(not names.intersection(r["name"] for r in old["regular"] + old["special"]), "与原200+100珍宝同名")


def main():
    system = read("growth_system")
    check_ownership(system, read("growth_upgrades"))
    check_lord_collections(read("lord_collections"),read("items"),read("pve_dungeons"),read("shops"),read("campaign"),system)
    print("两类养成、12个武将入口与17个主公入口、80件主公神器和80件古物均通过归属、固定品质、解锁与永久属性核验。")


if __name__ == "__main__":
    main()
