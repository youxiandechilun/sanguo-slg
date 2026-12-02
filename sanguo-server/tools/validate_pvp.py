"""验证社稷、沙盘、皇城、军团源配表及关键结算边界。"""

from __future__ import annotations

import argparse
import json
from collections import Counter, deque
from collections.abc import Hashable, Sequence
from pathlib import Path
from typing import TypeVar


DEFAULT_CONFIG_DIR = Path(__file__).resolve().parents[1] / "configs"
DAYS = ("MON", "TUE", "WED", "THU", "FRI", "SAT", "SUN")
NodeId = TypeVar("NodeId", bound=Hashable)


def require(condition: bool, issue: str) -> None:
    if not condition:
        raise ValueError(issue)


def load(folder: Path, name: str):
    with (folder / (name + ".json")).open(encoding="utf-8") as stream:
        return json.load(stream)


def visit(graph: dict[NodeId, set[NodeId]], start: NodeId,
          allowed: set[NodeId]) -> set[NodeId]:
    reached = {start}
    queue = deque([start])
    while queue:
        source = queue.popleft()
        for target in graph[source] & allowed - reached:
            reached.add(target)
            queue.append(target)
    return reached


def graph_for(nodes: Sequence[NodeId], edges: list[list[NodeId]]) -> dict[NodeId, set[NodeId]]:
    graph = {node: set() for node in nodes}
    require(len(graph) == len(nodes), "节点 ID 重复")
    for start, end in edges:
        require(start in graph and end in graph and start != end, f"无效边 {start}–{end}")
        require(end not in graph[start], f"重复无向边 {start}–{end}")
        graph[start].add(end)
        graph[end].add(start)
    require(visit(graph, nodes[0], set(nodes)) == set(nodes), "地图存在孤立区域")
    return graph


def verify_map(board: dict) -> None:
    nodes = board["nodes"]
    kinds = {node["id"]: node["kind"] for node in nodes}
    edges = board.get("undirected_edges", board.get("edges"))
    graph = graph_for([node["id"] for node in nodes], edges)
    is_sandtable = board["map_id"] == "jiuzhou_180"
    if is_sandtable:
        require(set(graph) == set(range(1, 181)), "九州节点编号须为 1 至 180")
        expected = dict(spawn=100, supply=16, forest=16, dam=12, town=8, capital=4,
                        pass_=20, fort=3, throne=1)
        expected["pass"] = expected.pop("pass_")
        require(kinds[180] == "throne", "霸主城须在 180")
        require(all(3 <= len(graph[i]) <= 5 for i in range(101, 153)), "中圈邻接数异常")
        inner = set(range(101, 181))
        require(visit(graph, 180, inner) == inner, "外圈荒废后内区仍须连通")
    else:
        expected = dict(camp=8, supply=8, forest=8, dam=8, gate=4, hall=1)
        require(all(kinds[i] == "gate" for i in graph["hall"]), "必须经城门入殿")
        require({kinds[i] for i in graph["camp1"]} == {"supply", "forest"}, "出生营需支持两条路线")
    require(Counter(kinds.values()) == expected, "各类地形数量与设计不符")
    drains = board["flood_routes"]
    dams = {key for key, kind in kinds.items() if kind == "dam"}
    require({row["dam"] for row in drains} == dams and len(drains) == len(dams), "水路需覆盖所有堤坝")
    for row in drains:
        route = [row["dam"], *row["downstream"]]
        require(4 <= len(route) <= 6 and len(set(route)) == len(route), f"水路长度或重复异常 {route}")
        require(all(b in graph[a] for a, b in zip(route, route[1:])), f"水路跨越不存在的官道 {route}")
    if is_sandtable:
        # 由实际地图选取一条经仓渡的三点补给线，校验切断、重占与旁路。
        supply = next(key for key, kind in kinds.items() if kind == "supply")
        start, end = next((a, b) for a in graph[supply] for b in graph[supply]
                          if a != b and b not in graph[a])
        require(end in visit(graph, start, {start, supply, end}), "应连通的仓渡线路失败")
        require(end not in visit(graph, start, {start, end}), "失去唯一仓渡后应断粮")
        require(end in visit(graph, start, set(graph) - {supply}), "拥有替代线路应可补给")


def minutes(weekly: str) -> int:
    day, clock = weekly.split()
    hour, minute = (int(part) for part in clock.split(":"))
    require(0 <= hour < 24 and 0 <= minute < 60, f"无效时间 {weekly}")
    return DAYS.index(day) * 1440 + hour * 60 + minute


def check_ranks(rows: list, final_rank: int | None) -> None:
    start = 1
    for index, row in enumerate(rows):
        require(row["min"] == start, f"奖档重叠或缺少第 {start} 名")
        end = row["max"]
        if end is None:
            require(index == len(rows) - 1, "无限名次档须位于末尾")
        else:
            require(end >= start, "名次区间无效")
            start = end + 1
    require(rows[-1]["max"] == final_rank, f"排名覆盖范围应至 {final_rank}")


def final_group_sizes(total: int, width: int) -> list[int]:
    groups = [min(width, total - i) for i in range(0, total, width)]
    if len(groups) > 2 and groups[-1] == 1:
        groups[-2:] = [(width + 2) // 2, (width + 1) // 2]
    return groups


def verify_bracket(imperial: dict) -> None:
    width = imperial["bracket"]["final_size"]
    cut = imperial["bracket"]["semifinal_size"]
    require(cut == 2 * width and width == 8, "八强对阵与十六签不一致")
    for total in range(2, 129):
        groups = final_group_sizes(total, width)
        require(sum(groups) == total and all(1 <= g <= width for g in groups), f"军团入区异常 {total}")
        require(min(groups) > 1 or total == 9, f"仅九团可有乙组单团练习 {total}")
        if total > width:
            slots = list(range(1, min(cut, total) + 1))
            pairs = [[rank for rank in (seed, cut + 1 - seed) if rank in slots]
                     for seed in range(1, width + 1)]
            require(all(pairs) and sorted(sum(pairs, [])) == slots, f"周六种子签位错误 {total}")
    require(final_group_sizes(17, width) == [8, 5, 4], "17 团乙丙分区错误")


def verify_reward_catalog(folder: Path, cities: list, rules: dict, zones: dict,
                          imperial: dict, operations: dict) -> None:
    items = {row["item_id"] for row in load(folder, "items")["items"]}
    shops = {row["shop_id"] for row in load(folder, "shops")["shops"]}
    require({rules["sheji"]["shop_id"], zones["shop_id"], imperial["shop_id"]} <= shops,
            "玩法引用不存在的商店")
    referenced = {"copper", "gold", "grain", "wood", "iron", "merit_badge"}
    for row in cities:
        referenced.update(row["rare_items_per_cycle"])
    for rows in (rules["arena"]["rank_rewards"], rules["sheji"]["weekly_rank_rewards"],
                 zones["score"]["rank_rewards"], imperial["settlement"]["rank_rewards"]):
        for row in rows:
            referenced.update(set(row) - {"min", "max", "id"})
    for row in imperial["auction"]["lot_profiles"]:
        referenced.add(row["item_id"])
        require(0 < row["start_gold"] <= row["buyout_gold"] and row["qty"] > 0, "拍卖底价或数量无效")
    legion = operations["legion"]
    for row in legion["checkin"]["daily_chests"]:
        referenced.update(row["items"])
    for row in legion["checkin"]["tiers"]:
        referenced.add(row["currency"])
    for key in ("participation_items", "clear_items"):
        referenced.update(legion["boss"][key])
    referenced.update(operations["merge"]["rename_items"])
    require(not (referenced - items), f"未登记的 PVP 产物 {sorted(referenced - items)}")
    economy = load(folder, "economy")
    require(economy["budget"]["arena_gold_by_rank"] == rules["arena"]["rank_rewards"],
            "演武奖励与元宝预算不一致")


def verify_seasons(folder: Path) -> None:
    rules = load(folder, "pvp_seasons")
    zones = load(folder, "sandtable_rules")
    board = load(folder, "sandtable_map")
    imperial = load(folder, "imperial_rules")
    legions = load(folder, "legion_operations")
    cities = load(folder, "cities_sheji")
    tactics = {row["id"]: row for row in load(folder, "stratagems")}
    require(zones["map_id"] == board["map_id"], "沙盘地图引用错误")
    verify_map(board)
    verify_map(imperial["final"]["map"])
    verify_bracket(imperial)
    verify_reward_catalog(folder, cities, rules, zones, imperial, legions)
    verify_shared_calendar(rules, zones, imperial, legions)

    ids = [n for row in cities for n in range(row["id_start"], row["id_end"] + 1)]
    names = [name for row in cities for name in row["names_by_id"]]
    require(ids == list(range(1, 101)) and len(set(names)) == 100, "百城 ID 或名称不全")
    for row in cities:
        require(row["count"] == row["id_end"] - row["id_start"] + 1 == len(row["names_by_id"]), "城档数量不符")
        require(row["shield_minutes"] == 30 and row["rare_items_per_cycle"], "占领保护或产出遗漏")
    require(cities[-1]["score_per_hour"] * 24 == 240, "普通城每日得分基准错误")
    require(rules["sheji"]["fatigue_delay_stratagem_id"] in tactics, "驻守锦囊缺失")
    for tactic in zones["tactics"]:
        require(set(tactic["counters"] + tactic.get("synergy", [])) <= tactics.keys(), "计策引用未知锦囊")
    flood = next(row for row in zones["tactics"] if row["id"] == "flood")
    guard = flood["camp_impact"]
    source = next(rule for rule in tactics[guard["stratagem_id"]]["rules"]
                  if rule["event"] == guard["event"] and rule["effect"] == guard["effect"])
    limit = source["parameters"][guard["uses_parameter"]]
    require(source["target"] == "own_camp" and guard["stratagem_id"] in flood["counters"]
            and guard["guard_uses_per_camp"] == limit["lv1"] == limit["max"] == 1,
            "水淹保营次数与驻营锦囊不一致")
    require(guard["charge_scope"] == "camp_instance" and guard["terrain_result"] == "flood_even_when_guarded"
            and guard["after_charge_spent"] == guard["unguarded"],
            "驻营抵挡须按营地共享一次、保留水域，耗尽后按常规拆营")

    window = zones["window"]
    hours = (minutes(window["end"]) - minutes(window["start"])) // 60
    require(hours == window["duration_hours"] == 60, "九州赛期时长与自然日不符")
    require([r["hour"] for r in zones["stages"]] == [0, 24, 34, 48, 58, hours], "缩圈与决战窗口不符")
    require(minutes(window["registration"][1]) <= minutes(window["start"]), "报名晚于开赛")
    times = imperial["schedule"]
    require(minutes(window["end"]) <= minutes(times["registration"][0]), "皇城报名抢占沙盘结算")
    require(minutes(times["gate_start"]) < minutes(times["hall_start"]) < minutes(times["end"]), "攻城阶段顺序错误")
    hall_seconds = (minutes(times["end"]) - minutes(times["hall_start"])) * 60
    final = imperial["final"]
    require(final["early_win_points"] <= hall_seconds * final["hall_points_per_second"], "皇城提前胜利不可达")
    require(minutes(times["auction"][1]) - minutes(times["auction"][0]) == 30, "拍卖时长须为 30 分钟")
    require(sum(row["max"] for row in zones["bandits"]["profiles"]) == zones["bandits"]["max_total"], "匪贼总数错误")

    profiles = zones["ai"]["profiles"]
    require(sum(row["weight"] for row in profiles) == 100, "AI 名额权重之和错误")
    for players in range(10, 81):
        missing = zones["registration"]["total_seats"] - players
        quotas = [missing * row["weight"] // 100 for row in profiles]
        by_remainder = sorted(range(len(quotas)), key=lambda i: -(missing * profiles[i]["weight"] % 100))
        for i in by_remainder[:missing - sum(quotas)]:
            quotas[i] += 1
        overflow = max(0, quotas[3] - profiles[3]["cap"])
        quotas[3] -= overflow
        quotas[2] += overflow
        require(sum(quotas) + players == 100 and quotas[3] <= 3, "AI 补席异常")

    check_ranks(rules["arena"]["rank_rewards"], 50)
    for rows, limit in ((rules["sheji"]["weekly_rank_rewards"], None), (zones["score"]["rank_rewards"], 80),
                        (imperial["settlement"]["rank_rewards"], None)):
        check_ranks(rows, limit)
        require(all(row["merit_badge"] > 0 for row in rows), "PVP 奖档缺少官职功勋")
    auction = imperial["auction"]
    lots = {row["id"] for row in auction["lot_profiles"]}
    tiers = {row["id"] for row in imperial["settlement"]["rank_rewards"]}
    require(set(auction["lots_by_group"]) == tiers, "拍卖档与战区排名不符")
    require(all(set(row) <= lots for row in auction["lots_by_group"].values()), "拍品引用错误")
    require(auction["tax_bp"] == 1000 and auction["top_weight"] == 115, "拍卖税或额外权重异常")
    require(legions["legion"]["pre_merge_capacity"] >= imperial["bracket"]["min_registered_members"], "首服军团无法报名")
    print(f"社稷 {len(ids)} 城；九州 {len(board['nodes'])} 节点/{len(board['undirected_edges'])} 条官道；"
          f"皇城 {len(final['map']['nodes'])} 节点；赛期 {hours} 小时。")
    print("通过地图连通与断粮、洪水路径、三排位表、71 种 AI 席位、2～128 军团赛制与结算静态规则检查。")


def verify_shared_calendar(pvp: dict, sand: dict, imperial: dict, operations: dict) -> None:
    periods = pvp["season"]["award_periods"]
    require(pvp["season"]["payout_key_fields"] == ["origin_server_id","award_period_id","mode","recipient_id","award_slot"],
            "不能用同一个周标识覆盖演武日奖或终身奖")
    expected = {"arena_daily":"settlement_local_date","arena_history":"lifetime",
                "sheji_weekly":"source_iso_week","sandtable_weekly":"source_match_instance",
                "imperial_weekly":"source_final_instance"}
    require({key: row["period"] for key, row in periods.items()} == expected, "玩法发奖周期不符合赛历")
    def key_for(mode: str, day: str, week: str, slot: str) -> tuple:
        period = {"settlement_local_date":day,"source_iso_week":week,"lifetime":"all"}[periods[mode]["period"]]
        return (12, period, mode, 71, slot)
    # 同周一、二日奖分开，次周再次触及同一历史门槛仍是同一奖。
    first = key_for("arena_daily", "2026-12-07", "2026-W50", "daily_rank")
    require(first != key_for("arena_daily", "2026-12-08", "2026-W50", "daily_rank"), "两天日奖冲突")
    require(key_for("arena_history", "2026-12-07", "2026-W50", "top10") ==
            key_for("arena_history", "2026-12-14", "2026-W51", "top10"), "合服后重复领历史突破奖")
    merge = operations["merge"]
    require(merge["weekday"] == 1 and merge["weekday_standard"] == "ISO_8601", "合服维护应为本地周一")
    start, deadline = map(minutes, sand["window"]["registration"])
    require(start <= minutes("MON " + merge["start"]) < minutes("MON " + merge["deadline"]) < deadline
            and pvp["season"]["after_merge_reopen"] == "resume_current_open_registration_until_its_original_deadline"
            and merge["registration_on_reopen"] == "resume_open_windows_using_source_week_and_deadline",
            "周一合服后必须仍可报名本周九州")
    roles = imperial["qualification"]["qualifier_node_roles"]
    kinds = Counter(row["kind"] for row in imperial["final"]["map"]["nodes"])
    require(set(roles) == set(kinds) and roles["camp"] == "protected_spawn" and roles["hall"] == "closed",
            "资格赛节点缺少阶段角色或允许争夺出生营/正殿")
    scores = imperial["bracket"]["qualifier_score"]
    objectives = Counter()
    for kind, count in kinds.items():
        if roles[kind] in scores:
            objectives[roles[kind]] += count
    require(objectives == {"outpost":8, "supply":8, "gate":4}
            and [scores[k] for k in ("outpost","supply","gate")] == [2,4,8],
            "资格赛地图需实际存在前哨、仓渡和关卡计分目标")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--configs", type=Path, default=DEFAULT_CONFIG_DIR, help="服务端配置目录")
    verify_seasons(parser.parse_args().configs)

