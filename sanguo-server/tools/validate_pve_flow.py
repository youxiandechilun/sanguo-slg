"""校验一名新主公从试玩、首抽到占城的配表，以及关卡奖品和资格。"""

from __future__ import annotations

import argparse
import json
from bisect import bisect_right
from itertools import accumulate
from pathlib import Path


def require(ok: bool, message: str) -> None:
    if not ok:
        raise ValueError(message)


def read(directory: Path, name: str):
    return json.loads((directory / (name + ".json")).read_text(encoding="utf-8"))


def validate(directory: Path) -> None:
    home = read(directory, "account_home")
    pve = read(directory, "pve_dungeons")
    campaign = read(directory, "campaign")
    pvp = read(directory, "pvp_seasons")
    forms = read(directory, "formation_rules")
    boxes = {row["item_id"]: row for row in read(directory, "items")["items"]}
    heroes = {row["id"]: row for row in read(directory, "generals")}
    stratagems = {row["id"]: row for row in read(directory, "stratagems")}
    stages = {row["id"]: row for row in campaign["stages"]}
    ftue = {r["id"]: r for r in home["ftue"]}
    require(set(ftue) >= {"trial","first_draw","deploy","ten_draw","terrain","home","city"}, "新手节点不全")
    require(ftue["trial"]["grants"] == [] and ftue["terrain"]["grants"] == []
            and ftue["first_draw"]["trigger"] == "trial_finished_or_skipped",
            "试玩跳过须可继续，试玩及借用锦囊不能给予永久资产")
    require(heroes[3401]["quality"] == heroes[3201]["quality"] == "blue" and
            {r["item_id"]: r["quantity"] for r in stages[3]["first_clear"]}["normal_recruit_token"] == 10
            and ftue["ten_draw"]["grants"] == [], "1-3首通十连令重复或缺失")
    thresholds = list(accumulate(pve["account_exp_to_next"]))
    xp = 0
    reached = {}
    for row in campaign["stages"]:
        xp += sum(r["quantity"] for r in row["first_clear"] if r["item_id"] == "account_exp")
        reached[row["id"]] = (1+bisect_right(thresholds, xp), xp)
        require(not any(r["item_id"] == "account_exp" for r in row["repeat"]),
                f"第{row['id']}关扫荡经验重复配置，已按实际体力另计经验")
    expected = {8:(12,13779),11:(15,25641),15:(18,41458),23:(25,108686),30:(30,167511)}
    require(all(reached[k] == pair for k, pair in expected.items()), "主线首通与新手等级门槛发生变化")
    gates = home["feature_gates"]
    require(gates["afk"]["clear_stage"] == 8 and stages[8]["mechanic_id"] == "fire" and
            pve["daily_dungeon_tiers"][0]["unlock_acc_lv"] == gates["daily_dungeons"]["level"] == 15,
            "借用火攻、挂机和日常本开放时点错位")
    require(pvp["arena"]["unlock_level"] == reached[15][0] and pvp["sheji"]["unlock_level"] == reached[23][0]
            and pvp["sheji"]["first_neutral_normal_order_cost"] == 0, "演武、首次普通城或军令口径错位")
    require(forms["validation"]["arena_defense_min_squads"] == 6
            and pvp["arena"]["ranked_defense_min_ref"] == "formation_rules.validation.arena_defense_min_squads"
            and pvp["arena"]["unranked_practice"] == {"min_owned_deployed_squads":1,"spend_attempts":False,
                                                       "update_rank":False,"rank_rewards":False},
            "18级已进校场但未取得六人正式阵容时，应允许练习而不触发日奖")
    main = pve["main_campaign"]
    loan = main["tutorial_loan"]
    sid = loan["stratagem_id"]
    require(loan["stage_id"] == 8 and sid in stratagems and sid == 101 and loan["level"] == 1
            and stages[loan["stage_id"]]["mechanic_id"] == loan["mechanic_id"] == "fire",
            "教学锦囊需要绑定已存在的火攻关卡和锦囊")
    require(loan["storage"] == "encounter_snapshot_only" and not loan["inventory_writes"]
            and set(loan["terminal_results"]) == {"win","loss","timeout","abandon"}
            and loan["on_terminal"] == "discard_tutorial_overlay_once",
            "胜、负、超时和主动退出均应清理临借，不能改写背包")
    require(loan["key"] == ["origin_role_id","stage_id","encounter_id"]
            and loan["on_disconnect"] == "resume_same_unsettled_encounter_and_cast_state"
            and loan["on_retry_before_first_clear"] == "start_new_encounter_snapshot"
            and loan["eligible"] == "stage_not_yet_cleared" and loan["after_first_clear"] == "no_tutorial_loan",
            "教学重连重复点火或首通后重打重复出借")
    require(main["first_clear_stamina"] == 0 and main["stamina_per_stage"] * main["repeat_exp_per_stamina"] == 60
            and main["sweep_stars"] == 3, "首通与主线扫荡边界错误")
    first_mechanics = {}
    for row in campaign["stages"]:
        first_mechanics.setdefault(row["mechanic_id"], row["id"])
    require(first_mechanics == {"none":1,"fire":8,"flank":20,"supply":30,"flood":40,"siege":70,"ambush":140},
            "主线各机制首现关号与教学规则不一致")
    elite = pve["elite_campaign"]
    require(elite["attempt_consumed"] == "victory" and elite["stamina_per_challenge"] * elite["exp_per_stamina"] == 120
            and elite["shard_chances"] == [0.5,0.5] and elite["blue_shard_drop_range"] == [1,2],
            "精英指定蓝将碎片产量或成功次数不符")
    blue_ids = {i for i, r in heroes.items() if r["quality"] == "blue"}
    elite_targets = {b["target_general_id"] for b in campaign["elite"]}
    require(elite_targets <= blue_ids and len(elite_targets) == min(len(blue_ids), len(campaign["elite"])),
            "精英定向掉落蓝将覆盖异常")
    actual = {r["item_id"]:(r["chance"],r["quantity"]) for r in elite["extra_independent_drops"]}
    require(actual == {"forge_stone":(.16,1),"break_pill":(.30,4),"stratagem_shard_201":(.10,1),
                       "stratagem_shard_105":(.05,1)} and actual.keys() <= boxes.keys(),
            "精英概率奖励与正式投放表不一致")
    require(stratagems[boxes["stratagem_shard_201"]["stratagem_id"]]["quality"] == "legend"
            and stratagems[boxes["stratagem_shard_105"]["stratagem_id"]]["quality"] == "epic", "精英锦囊品质错误")
    daily_ids = {r["id"] for r in pve["daily_dungeons"]}
    for tier in pve["daily_dungeon_tiers"]:
        require(set(tier["drops_by_dungeon"]) == daily_ids, "日常档位遗漏副本")
        for rewards in tier["drops_by_dungeon"].values():
            require(all(r["item_id"] in boxes and r["quantity"] > 0 for r in rewards), "日常固定掉落无法发放")
    for add in pve["daily_rules"]["bonus_schedule"]:
        require(add["dungeon_id"] in daily_ids and add["item_id"] in boxes and
                1 <= add["from_tier"] <= 12 and add["base_quantity"] > 0 and add["per_tier_above_min"] >= 0,
                "日常附加投放档位或物品引用错误")
        require(add["item_id"] != "weapon_soul", "专武兵魂不可通过免费日常扫荡直掉，须收归魔将排行与付费渠道")
    boss = pve["demon_boss"]
    require(boss["unlock_acc_lv"] == 30 and boss["daily_free_attempts"] == 3 and len(boss["damage_milestones"]) == 12,
            "魔将讨伐门槛或里程碑档位错误")
    for row in [*boss["damage_milestones"], *boss["daily_rank_rewards"]]:
        require(all(g["item_id"] in boxes and g["quantity"] > 0 for g in row["grants"]), "魔将讨伐奖品无法发放")
    maze = pve["bagua_maze"]
    require(maze["unlock_acc_lv"] == 40 and maze["total_floors"] == 15 and maze["hp_persist_across_floors"]
            and maze["full_roster_substitution"] and len(maze["boss_floors"]) == 3,
            "八卦奇门层数、继承或Boss配置错误")
    for grants in [*maze["normal_floor_rewards"].values(), *(bf["grants"] for bf in maze["boss_floors"])]:
        require(all(g["item_id"] in boxes and g["quantity"] > 0 for g in grants), "八卦奇门奖品无法发放")
    tower = pve["tower"]
    require(tower["boss_interval"] == 10 and tower["sweep_floor_offset"] == 5
            and any(r["item_id"] == "gold" and r["quantity"] == 100 for r in tower["boss_extra"]),
            "爬塔首通奖励与次日扫荡边界错误")
    print("通过试玩与教学借用、前三章经验、首城/演武门槛、六类地形首现、精英/9日常本/塔层/魔将讨伐/八卦奇门奖品的静态校验。")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--configs", type=Path, default=Path(__file__).resolve().parents[1] / "configs")
    validate(parser.parse_args().configs)

