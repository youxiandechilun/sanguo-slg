"""核验源表语义、配置之间的引用及可复算的玩家进度。"""
import json
import math
import subprocess
import sys
from collections import Counter
from pathlib import Path

from validate_activities import validate_activities

TOOLS = Path(__file__).resolve().parent
CONFIGS = TOOLS.parent / "configs"


def check(condition, message):
    if not condition:
        raise ValueError(message)


def unique_object(pairs):
    result = {}
    for key, value in pairs:
        check(key not in result, f"JSON 键重复 {key}")
        result[key] = value
    return result


def reject_constant(value):
    raise ValueError(f"JSON 非有限数 {value}")


def read_tables():
    result = {}
    for path in sorted(CONFIGS.glob("*.json")):
        try:
            result[path.stem] = json.loads(
                path.read_text(encoding="utf-8"),
                object_pairs_hook=unique_object,
                parse_constant=reject_constant,
            )
        except ValueError as exc:
            raise ValueError(f"{path.name} ⋅ {exc}") from exc
    return result


def validate_item_keys(data, catalog, location):
    if isinstance(data, list):
        for index, value in enumerate(data):
            validate_item_keys(value, catalog, f"{location}[{index}]")
    elif isinstance(data, dict):
        for key, value in data.items():
            if key in ("item_id", "cost_item", "cost_item_id"):
                check(value in catalog, f"{location}.{key} 未登记物品 {value}")
            if key == "quantity" and "item_id" in data:
                check(type(value) is int and value > 0, f"{location} 物品数量须为正整数")
            validate_item_keys(value, catalog, f"{location}.{key}")


def validate_campaign(tables):
    campaign = tables["campaign"]
    rules = tables["pve_dungeons"]
    heroes = {g["id"]: g for g in tables["generals"]}
    encounters = {e["id"] for e in campaign["encounters"]}
    mechanics = {m["id"] for m in campaign["mechanics"]}
    main = rules["main_campaign"]
    elite = rules["elite_campaign"]
    chapters = campaign["chapters"]
    stages = campaign["stages"]
    bosses = campaign["elite"]
    check([c["id"] for c in chapters] == list(range(1, main["chapters"] + 1)), "主线章回")
    check(len(stages) == main["total_stages"] == len(chapters) * main["stages_per_chapter"], "主线总关数")
    check(len(bosses) == elite["chapters"] * elite["bosses_per_chapter"], "精英总数")
    check(len(encounters) == len(campaign["encounters"]), "遇敌编队ID重复")
    for team in campaign["encounters"]:
        ids, slots, troops = team["general_ids"], team["grid_slots"], team["troops"]
        check(0 < len(ids) == len(troops) == len(slots) == len(set(slots)) <= 6, f"配置阵容 {team['id']}")
        check(all(0 <= pos < 12 for pos in slots), f"阵位 {team['id']}")
        check(all(heroes[hid]["troop"] == troop for hid, troop in zip(ids, troops)), f"守军兵种 {team['id']}")
    first_exp = 0
    xp = rules["account_exp_to_next"]
    check(len(xp) == 199 and all(0 < x < y for x, y in zip(xp, xp[1:])), "主公逐级经验")
    for number, s in enumerate(stages, 1):
        check(s["id"] == number and s["previous_id"] == (number - 1 or None), f"主线前置 {number}")
        check((s["chapter_id"], s["ordinal"]) == ((number-1)//10+1, (number-1)%10+1), f"主线序号 {number}")
        check(s["encounter_id"] in encounters and s["mechanic_id"] in mechanics, f"关卡模板 {number}")
        check(s.get("commander_general_id") is None or s["commander_general_id"] in heroes, f"守将 {number}")
        check(s["rec_power"] > 0 and (number == 1 or s["rec_power"] >= stages[number-2]["rec_power"]), f"主线推荐战力 {number}")
        check(0 < s["budget_multiplier"] <= 1, f"守军预算 {number}")
        for group in ("first_clear", "repeat"):
            ids = [i["item_id"] for i in s[group]]
            check(len(ids) == len(set(ids)), f"关卡重复发奖 ID {number} {group}")
        first_exp += sum(i["quantity"] for i in s["first_clear"] if i["item_id"] == "account_exp")
        if number in (15, 30):
            level = {15: 18, 30: 30}[number]
            check(sum(xp[:level-1]) <= first_exp < sum(xp[:level]), f"主线首通至 {number} 的主公等级")
    per_ch = elite["bosses_per_chapter"]
    for number, b in enumerate(bosses, 1):
        hero = heroes[b["target_general_id"]]
        check(b["id"] == number and b["slot"] == (number-1)%per_ch+1, f"精英 ID {number}")
        check(b["chapter_id"] == (number-1)//per_ch+1 and b["unlock_stage"] == b["chapter_id"]*10, f"精英解锁 {number}")
        check(hero["quality"] == "blue" and b["encounter_id"] in encounters, f"精英掉落/模板 {number}")
    # 核对开局敌军预算，第一战用一级吕布的面板计算；胜负与战斗集成分开验证。
    first = stages[0]
    budget = first["rec_power"] * first["budget_multiplier"]
    scale = campaign["power_scaling"]
    troop = next(e["troops"][0] for e in campaign["encounters"] if e["id"] == first["encounter_id"])
    enemy_hp = round(budget * scale["budget_by_stat"]["hp_per_power"] * scale["scale_by_troop"][troop][0])
    enemy_atk = round(budget * scale["budget_by_stat"]["atk_per_power"] * scale["scale_by_troop"][troop][1])
    starter = heroes[3401]
    check(0 < enemy_hp <= starter["base_hp"] and 0 < enemy_atk <= starter["base_atk"], "首关守军预算超过开局面板")
    blue = {h for h in heroes if heroes[h]["quality"] == "blue"}
    covered_blue = {b["target_general_id"] for b in bosses}
    check(covered_blue <= blue and len(covered_blue) == min(len(blue), len(bosses)), "蓝将精英碎片渠道覆盖不完整")
    dungeons = {d["id"] for d in rules["daily_dungeons"]}
    tiers = rules["daily_dungeon_tiers"]
    check(len(dungeons) == 9 and [r["tier"] for r in tiers] == list(range(1, 13)), "日常档位(需9大日常本x12档)")
    for d in rules["daily_dungeons"]:
        check(d["encounter_id"] in encounters, f"日常副本未知编队 {d['id']}")
    for t in tiers:
        check(set(t["drops_by_dungeon"]) == dungeons, f"日常缺掉落 档{t['tier']}")
    check(all(r["dungeon_id"] in dungeons and 1 <= r["from_tier"] <= 12 for r in rules["daily_rules"]["bonus_schedule"]), "日常附加材料")
    boss = rules["demon_boss"]
    check(len(boss["weekly_rotation"]) == 3 and len(boss["damage_milestones"]) == 12 and len(boss["daily_rank_rewards"]) == 5, "魔将讨伐配置不完整")
    check(all(b["encounter_id"] in encounters for b in boss["weekly_rotation"]), "魔将讨伐未知编队")
    maze = rules["bagua_maze"]
    check(maze["total_floors"] == 15 and len(maze["relic_buffs"]) == 12 and len(maze["boss_floors"]) == 3, "八卦奇门配置不完整")
    check(all(bf["encounter_id"] in encounters for bf in maze["boss_floors"]), "八卦奇门Boss未知编队")
    tower = rules["tower"]
    check(tower["max_floors"] == 500 and tower["boss_encounter_id"] in encounters and set(tower["formation_cycle"]) <= encounters, "塔层和模板")
    check(sum(x["quantity"] for x in stages[2]["first_clear"] if x["item_id"] == "normal_recruit_token") == 10, "教学十连令")


def validate_growth(tables):
    metadata = tables["growth_system"]
    options = tables["growth_details"]
    rows = tables["growth_upgrades"]["modules"]
    check([r["module_id"] for r in rows] == [r["id"] for r in metadata["modules"]] == list(range(1, 33)), "养成模块对照")
    check(math.isclose(sum(r["weight_pct"] for r in metadata["modules"]),100), "养成权重")
    for r in rows:
        if r.get("catalog_ref"):
            check(Path(r["catalog_ref"]).stem in tables, f"未知养成专题 {r['catalog_ref']}")
        if r["max_rank"] is None:
            check(r["module_id"] == 24 and r["catalog_ref"] == "academy_rules.json" and not r["costs"], "无限科技按目标等级取成本")
            continue
        steps = r["max_rank"] - r["start_rank"]
        for cost in r["costs"]:
            check(len(cost["quantities"]) == steps and all(type(n) is int and n >= 0 for n in cost["quantities"]), f"模块 {r['module_id']} 升级消耗")
    delivery = tables["items"]["general_reward_rules"]
    check(delivery["unlock_shards"] == delivery["duplicate_shards"] == 100
          and delivery["star_costs"] == [40, 80, 120, 180] and rows[25]["max_rank"] == 5, "武将解锁与升星")
    check(rows[2]["max_rank"] == 15 and "tiers" not in rows[2], "觉醒读取通用材料规则")
    heroes = {h["id"] for h in tables["generals"]}
    check(all(group and set(group) <= heroes for b in options["bonds"] for group in b["one_from_each"]), "羁绊不可达")
    check(len(options["techs"]) == 24 and Counter(t["page"] for t in options["techs"]) == options["academy_tech_count"], "太学院科技数量")
    seen = set()
    for t in options["techs"]:
        check(t["id"] not in seen and (not t["prerequisite"] or t["prerequisite"] in seen), f"科技前置 {t['id']}")
        seen.add(t["id"])
    check(sum(options["affix_roll"]["rarity_weights"]) == 10000, "洗练概率")
    sources = options["active_catalogs"]
    for entry in rows:
        key = str(entry["module_id"])
        meta = metadata["modules"][entry["module_id"] - 1]
        check(entry.get("catalog_ref") == sources.get(key) == meta.get("catalog_ref"), f"专题入口不一致 {key}")
    check(rows[9]["max_rank"] == 30 and all(rows[i-1]["max_rank"] == 200 for i in (17,18,23)), "宝石与进阶上限")
    home = tables["account_home"]
    ftue = home["ftue"]
    for i, step in enumerate(ftue):
        check(step["after"] == (ftue[i-1]["id"] if i else None), "引导节点前置")
    check(len(set(b["id"] for b in home["home"])) == 8, "八座建筑入口")
    levels = {b["id"]: b["min_level"] for b in home["home"]}
    check(levels["sheji"] == tables["pvp_seasons"]["sheji"]["unlock_level"] and levels["observation"] == tables["sandtable_rules"]["unlock_level"], "主城与PVP解锁门槛")


def main():
    tables = read_tables()
    validate_activities(tables)
    catalog = {r["item_id"] for r in tables["items"]["items"]}
    for name, data in tables.items():
        validate_item_keys(data, catalog, name)
    validate_campaign(tables)
    validate_growth(tables)
    for domain in ("combat", "economy", "pvp", "collections", "mounts", "retinues", "academy", "lord_equipment", "hero_growth", "growth_ownership", "pve_flow"):
        subprocess.run([sys.executable, "-B", str(TOOLS / f"validate_{domain}.py")], check=True)
    elite_count = len(tables["campaign"]["elite"])
    print(f"配置核验通过：{len(tables)} 张源表，400 主线、{elite_count} 精英、108 份日常掉落(9本x12档)、500 层爬塔、魔将讨伐与八卦奇门、两类养成的32个配置模块及通用活动。")


if __name__ == "__main__":
    main()
