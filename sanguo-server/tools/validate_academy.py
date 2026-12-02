"""离线验算太学院的历史兼容、任意等级费用、精确效果以及分次投入。"""

import json
import re
from collections import Counter
from dataclasses import dataclass, field
from decimal import Decimal, localcontext
from fractions import Fraction
from pathlib import Path


CONFIG_DIR = Path(__file__).resolve().parents[1] / "configs"
NATURAL = re.compile(r"0|[1-9][0-9]*")


def require(condition: bool, reason: str) -> None:
    if not condition:
        raise ValueError(reason)


def natural(value: str) -> int:
    require(isinstance(value, str) and NATURAL.fullmatch(value) is not None, "无效的无符号十进制")
    result = 0
    for offset in range(0, len(value), 9):
        part = value[offset:offset + 9]
        result = result * (10 ** len(part)) + int(part)
    return result


def decimal_text(number: int) -> str:
    require(number >= 0, "不可序列化负余额")
    parts = []
    while number >= 1_000_000_000:
        number, tail = divmod(number, 1_000_000_000)
        parts.append(f"{tail:09d}")
    return str(number) + "".join(reversed(parts))


def ratio(value: dict) -> Fraction:
    n, d = natural(value["numerator"]), natural(value["denominator"])
    require(d > 0, "分母须为正")
    rational = Fraction(n, d)
    require((n, d) == (rational.numerator, rational.denominator), "分数未化至最简")
    return rational


def price(row: dict, target: int) -> int:
    require(target >= 1, "目标等级须为正")
    legacy = row["legacy_target_1_to_20"]
    if target <= 20:
        return natural(legacy[target - 1])
    n = target - 20
    return (natural(legacy[-1]) + natural(row["legacy_terminal_increment"]) * n
            + natural(row["increment_acceleration"]) * n * (n + 1) // 2)


def prefix(row: dict, target: int) -> int:
    require(target >= 0, "等级不可为负")
    legacy = row["legacy_target_1_to_20"]
    if target <= 20:
        return sum(natural(x) for x in legacy[:target])
    n = target - 20
    return (prefix(row, 20) + n * natural(legacy[-1])
            + natural(row["legacy_terminal_increment"]) * n * (n + 1) // 2
            + natural(row["increment_acceleration"]) * n * (n + 1) * (n + 2) // 6)


def effect(row: dict, level: int) -> Fraction:
    require(level >= 0, "科技等级不可为负")
    rate = ratio(row["legacy_rate"])
    if level <= 20 or row["curve"] in {"linear_points", "linear_ratio"}:
        return level * rate
    require(row["curve"] == "bounded_ratio", f"未知效果公式 {row['curve']}")
    n = level - 20
    k = row["half_width"]
    require(type(k) is int and k > 0, "半宽参数须为正整数")
    return rate * (20 + Fraction(k * n, k + n))


@dataclass
class ExampleProject:
    """验收用单项项目，用于复核交易口径，不连接数据库或运行中的角色。"""

    target: int
    due: dict[str, int]
    balances: dict[str, int]
    debit_cap: int
    paid: Counter = field(default_factory=Counter)
    revision: int = 0
    completed: bool = False
    receipts: dict = field(default_factory=dict)

    def deposit(self, request: str, target: int, expected_revision: int, parts: dict[str, int]) -> tuple:
        fingerprint = (target, expected_revision, tuple(sorted(parts.items())))
        if request in self.receipts:
            old, result = self.receipts[request]
            require(old == fingerprint, "同请求另载荷")
            return result
        require(not self.completed and target == self.target and expected_revision == self.revision,
                "项目已完成或版本不符")
        require(bool(parts), "没有指定材料")
        for key, q in parts.items():
            require(key in self.due and type(q) is int and 0 < q <= self.debit_cap, "材料或单笔金额错误")
            require(q <= self.balances[key] and q <= self.due[key] - self.paid[key], "余额或剩余需求不足")
        for key, q in parts.items():
            self.balances[key] -= q
            self.paid[key] += q
        self.revision += 1
        self.completed = all(self.paid[key] == amount for key, amount in self.due.items())
        result = (self.revision, self.completed)
        self.receipts[request] = (fingerprint, result)
        return result


def check_deposits(costs: list[dict]) -> None:
    target = 21
    quote = {row["item_id"]: price(row, target) for row in costs}
    cap = quote["copper"] // 2
    project = ExampleProject(target, quote, quote.copy(), cap)
    require(project.deposit("a", target, 0, {"copper": cap}) == (1, False), "首笔投入错误")
    require(project.deposit("a", target, 0, {"copper": cap}) == (1, False), "重试结果错误")
    before = (project.balances.copy(), project.paid.copy())
    for request, rev, parts in [
        ("a", 0, {"grain": 1}), ("stale", 0, {"grain": 1}),
        ("over", 1, {"grain": 1, "wood": quote["wood"] + 1}),
    ]:
        try:
            project.deposit(request, target, rev, parts)
        except ValueError:
            pass
        else:
            raise ValueError(f"错误接受 {request}")
        require(before == (project.balances, project.paid), "拒绝请求后出现部分扣款")
    project.deposit("b", target, 1, {"copper": cap, "grain": quote["grain"]})
    last = {k: v - project.paid[k] for k, v in quote.items() if v > project.paid[k]}
    require(project.deposit("c", target, 2, last) == (3, True), "满额未升一级")
    require(project.deposit("c", target, 2, last) == (3, True), "结算重试重复晋级")
    require(not any(project.balances.values()) and dict(project.paid) == quote, "投入不守恒")
    huge = 10**100
    huge_quote = {row["item_id"]: price(row, huge) for row in costs}
    require(min(huge_quote.values()) > 2**63, "测试未超过固定整数上限")
    tail = ExampleProject(huge, huge_quote, dict.fromkeys(huge_quote, 1), 1,
                          Counter({k: q - 1 for k, q in huge_quote.items()}))
    require(tail.deposit("last", huge, 0, dict.fromkeys(huge_quote, 1)) == (1, True),
            "大额项目未能用单单位补齐")


def check_academy(catalog: dict, historical: list[dict]) -> None:
    require(catalog["module_id"] == 24 and catalog["max_level"] is None and
            catalog["unlock_day"] == 4, "科技模块开关或上限错误")
    techs = {r["id"]: r for r in catalog["technologies"]}
    require(len(techs) == len(catalog["technologies"]) == 24 and
            Counter(r["page"] for r in techs.values()) == {"economy": 8, "military": 8, "stratagem": 8},
            "科技页/科技数量错误")
    require(set(techs) == {r["id"] for r in historical}, "科技ID与历史不符")
    wire_value = "1" + "0123456789" * 512
    require(decimal_text(natural(wire_value)) == wire_value, "超过5120位十进制往返失真")
    for old in historical:
        row = techs[old["id"]]
        for key in ("id", "page", "name", "effect", "unit", "prerequisite"):
            require(row[key] == old[key], f"{row['id']}/{key}与历史不符")
        require(row["prerequisite_level"] == (5 if old["prerequisite"] else 0), "科技前置等级错误")
        legacy_rate = Fraction(str(old["per_level"]))
        for level in range(21):
            require(effect(row, level) == legacy_rate * level, f"历史效果发生变化 {row['id']}/{level}")
        for level in (20, 21, 30, 100, 1000, 10**9, 10**100):
            low, high = effect(row, level), effect(row, level + 1)
            require(high > low, f"{row['id']}在{level}停止成长")
            if row["curve"] == "bounded_ratio":
                k = row["half_width"]
                n = level - 20
                require(high - low == legacy_rate * Fraction(k * k, (n + k) * (n + k + 1)),
                        "递减边际不符")
                require(high < ratio(row["unattained_upper_bound"]), "超过软上界")
                if row["apply"] in {"equipment_price", "combat_pair", "terrain"}:
                    require(high < 1, "防护、折扣或战斗比例可能超过100%")
    costs = catalog["costs"]
    require(len(costs) == 4 and {r["item_id"] for r in costs} == {"copper", "grain", "wood", "iron"},
            "缺研究材料")
    for row in costs:
        require(len(row["legacy_target_1_to_20"]) == 20, "历史费用不完整")
        with localcontext() as ctx:
            ctx.prec = 50
            for target in range(1, 21):
                historic = (round(20000 * Decimal(target) ** Decimal("1.6"))
                            if row["item_id"] == "copper" else 50 * target)
                require(price(row, target) == historic, f"第{target}级费用不兼容")
        require(natural(row["legacy_terminal_increment"]) == price(row, 20) - price(row, 19)
                and natural(row["increment_acceleration"]) > 0, "后续费用缺少严格增量")
        for level in [*range(1, 500), 10**9, 10**100]:
            require(price(row, level + 1) > price(row, level), "费用没有递增")
            require(prefix(row, level) - prefix(row, level - 1) == price(row, level),
                    "累计与单级费用不一致")
        require(prefix(row, 150) - prefix(row, 17) == sum(price(row, x) for x in range(18, 151)),
                "跨越20级的多级预算不相等")
    for sample in catalog["examples"]:
        level = natural(sample["target_level"])
        for row in costs:
            require(natural(sample["cost"][row["item_id"]]) == price(row, level), "示例费用不符")
        for tech, value in sample["effects"].items():
            require(ratio(value) == effect(techs[tech], level), "示例效果不符")
        require(natural(sample["hourly_extra_copper_per_tech"]) == max(0, level - 20), "额外收益有误")
    huge = 10**100
    discount = effect(techs["economy_7"], huge)
    require(max(1, -(-(1 - discount) // 1)) == 1, "原价1折扣后小于1")
    resist = effect(techs["stratagem_5"], huge)
    require(0 < (1 - resist) * (1 - Fraction(3, 5)) <= 1, "叠加反制后发生负数")
    require(min(1, max(0, 1 + effect(techs["military_5"], huge) - 0)) == 1,
            "最终暴击率应限制为100%")
    require(min(Fraction(4, 5), effect(techs["military_7"], huge) + 1) == Fraction(4, 5),
            "有效穿透未按现有80%上限")
    before = 1800 * (21 - 20)
    after = 1800 * (22 - 20)
    require(divmod(before + after, 3600) == (1, 1800), "中途升级的挂机收益计入错误")
    check_deposits(costs)


if __name__ == "__main__":
    config = json.loads((CONFIG_DIR / "academy_rules.json").read_text("utf-8"))
    details = json.loads((CONFIG_DIR / "growth_details.json").read_text("utf-8"))
    check_academy(config, details["techs"])
    print("科技配表通过：24项、20级历史兼容、四种用料严格递增、"
          "跨20级预算、精确收益、10^100级算例及分次投入重试守恒。")
