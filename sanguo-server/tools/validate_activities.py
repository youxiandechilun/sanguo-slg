"""核验活动周期、可组合条件和内置模板的数据契约。"""

import re
import unicodedata
from collections.abc import Callable
from datetime import datetime

MAX_INT64 = (1 << 63) - 1
IDENTIFIER = re.compile(r"[A-Za-z0-9_.:-]{1,64}")
RFC3339 = re.compile(
    r"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.(\d{1,9}))?(?:Z|[+-]\d{2}:\d{2})", re.ASCII,
)
OPERATORS = {"sum", "count", "max", "distinct_days", "state"}


def require(ok: bool, location: str, message: str) -> None:
    if not ok:
        raise ValueError(f"{location} {message}")


def fields(value: object, location: str, required: tuple[str, ...], optional: tuple[str, ...] = ()) -> dict[str, object]:
    if not isinstance(value, dict):
        raise ValueError(f"{location} 须为对象")
    missing = set(required) - value.keys()
    extra = value.keys() - set(required + optional)
    require(not missing, location, f"缺少字段 {sorted(missing)}")
    require(not extra, location, f"含未知字段 {sorted(extra)}")
    return value


def rows(value: object, location: str, minimum: int = 1) -> list[object]:
    if not isinstance(value, list) or len(value) < minimum:
        raise ValueError(f"{location} 须为至少含 {minimum} 项的数组")
    return value


def number(value: object, location: str, minimum: int = 1, maximum: int = MAX_INT64) -> int:
    if type(value) is not int or not minimum <= value <= maximum:
        raise ValueError(f"{location} 须为 [{minimum}, {maximum}] 内的整数")
    return value


def text(value: object, location: str) -> str:
    if not isinstance(value, str) or not value or value != value.strip():
        raise ValueError(f"{location} 须为非空字符串")
    return value


def key(value: object, location: str) -> str:
    ident = text(value, location)
    require(IDENTIFIER.fullmatch(ident) is not None, location, "标识须为 1 至 64 个 ASCII 字符")
    return ident


def flag(value: object, location: str) -> None:
    require(type(value) is bool, location, "须为布尔值")


def subject_text(value: object, location: str) -> str:
    if not isinstance(value, str) or len(value.encode("utf-8")) > 128 or any(
        unicodedata.category(char) == "Cc" for char in value
    ):
        raise ValueError(f"{location} 须为至多 128 个 UTF-8 字节且不含控制字符的字符串")
    return value


def timestamp(value: object, location: str) -> tuple[datetime, str]:
    raw = text(value, location)
    match = RFC3339.fullmatch(raw)
    if match is None:
        raise ValueError(f"{location} 须提供带时区的 RFC3339 时间")
    try:
        parsed = datetime.fromisoformat(raw[:-1] + "+00:00" if raw.endswith("Z") else raw)
    except ValueError as exc:
        raise ValueError(f"{location} 时间无效 {raw}") from exc
    return parsed, (match[1] or "").ljust(9, "0")[6:]


def validate_cycle(value: object, location: str) -> None:
    cycle = fields(value, location, ("type",), ("start_day", "end_day", "start_at", "end_at"))
    mode = key(cycle["type"], f"{location}.type")
    if mode == "open_days":
        fields(cycle, location, ("type", "start_day", "end_day"))
        start = number(cycle["start_day"], f"{location}.start_day", maximum=36500)
        number(cycle["end_day"], f"{location}.end_day", start, 36500)
        return
    require(mode in {"daily", "weekly", "fixed"}, location, f"未知周期 {mode}")
    for key_name in ("start_day", "end_day"):
        number(cycle.get(key_name, 0), f"{location}.{key_name}", 0, 0)
    if mode == "fixed" or "start_at" in cycle or "end_at" in cycle:
        start_at = timestamp(cycle.get("start_at"), f"{location}.start_at")
        end_at = timestamp(cycle.get("end_at"), f"{location}.end_at")
        require(start_at < end_at, location, "结束时间须晚于开始时间")


def validate_condition(value: object, location: str, items: dict[str, str], depth: int = 1) -> int:
    require(depth <= 12, location, "条件树超过 12 层")
    node = fields(value, location, (), ("all", "any", "rule"))
    require(len(node) == 1, location, "须恰有一个 all、any 或 rule")
    branch, value = next(iter(node.items()))
    if branch != "rule":
        children = rows(value, f"{location}.{branch}")
        require(len(children) <= 32, location, "同一条件组最多 32 项")
        size = 1
        for index, child in enumerate(children):
            size += validate_condition(child, f"{location}.{branch}[{index}]", items, depth + 1)
            require(size <= 256, location, "条件树最多 256 个节点")
        return size
    location = f"{location}.rule"
    required = ("operator", "metric", "target")
    rule = fields(value, location, required, ("subject", "min_event_amount", "daily_min_amount", "consecutive"))
    operator = key(rule["operator"], f"{location}.operator")
    require(operator in OPERATORS, location, f"未知算子 {operator}")
    metric = key(rule["metric"], f"{location}.metric")
    number(rule["target"], f"{location}.target")
    subject = subject_text(rule.get("subject", ""), f"{location}.subject")
    if (operator == "state" and metric == "item_balance") or (metric in {"asset_gained", "asset_spent"} and subject):
        require(subject in items, f"{location}.subject", f"未登记物品 {subject}")
    for name, supported in (("min_event_amount", "count"), ("daily_min_amount", "distinct_days")):
        threshold = number(rule.get(name, 0), f"{location}.{name}", 0)
        require(threshold == 0 or operator == supported, location, f"{name} 应用于 {supported}")
    if "consecutive" in rule:
        flag(rule["consecutive"], f"{location}.consecutive")
        require(not rule["consecutive"] or operator == "distinct_days", location, "consecutive 应用于 distinct_days")
    return 1


def asset(value: object, location: str, items: dict[str, str]) -> None:
    delta = fields(value, location, ("item_id", "quantity"))
    item_id = text(delta["item_id"], f"{location}.item_id")
    require(item_id in items, location, f"未登记物品 {item_id}")
    require(items[item_id] != "general" and (items[item_id] != "progress" or item_id == "stamina"),
            location, f"资产 {item_id} 无法通过库存流水处理")
    number(delta["quantity"], f"{location}.quantity")


def assets(value: object, location: str, items: dict[str, str]) -> None:
    deltas = rows(value, location)
    require(len(deltas) <= 256, location, "库存流水最多支持 256 项")
    for index, delta in enumerate(deltas):
        asset(delta, f"{location}[{index}]", items)


def reward_rows(
    value: object,
    location: str,
    items: dict[str, str],
    requirement: str,
    *,
    minimum: int = 1,
    maximum_requirement: int = MAX_INT64,
    gated: bool = False,
) -> None:
    seen: set[str] = set()
    for index, entry in enumerate(rows(value, location, minimum)):
        at = f"{location}[{index}]"
        required = ("id", "rewards", requirement) + (("costs",) if gated else ())
        row = fields(entry, at, required, ("require",) if gated else ())
        row_id = key(row["id"], f"{at}.id")
        require(row_id not in seen, at, f"ID 重复 {row_id}")
        seen.add(row_id)
        assets(row["rewards"], f"{at}.rewards", items)
        if requirement == "condition":
            validate_condition(row[requirement], f"{at}.{requirement}", items)
        else:
            number(row[requirement], f"{at}.{requirement}", maximum=maximum_requirement)
        if gated:
            assets(row["costs"], f"{at}.costs", items)
            if "require" in row:
                validate_condition(row["require"], f"{at}.require", items)


def task_ladder(value: object, location: str, items: dict[str, str]) -> None:
    options = fields(value, location, (), ("tasks", "sign_in"))
    sign_in = options.get("sign_in", False)
    flag(sign_in, f"{location}.sign_in")
    reward_rows(options.get("tasks", []), f"{location}.tasks", items, "condition", minimum=0 if sign_in else 1)


def online_reward(value: object, location: str, items: dict[str, str]) -> None:
    options = fields(value, location, ("max_step_seconds", "tiers"))
    number(options["max_step_seconds"], f"{location}.max_step_seconds", maximum=86400)
    reward_rows(options["tiers"], f"{location}.tiers", items, "seconds", maximum_requirement=86400)


def validate_pool(value: object, location: str, items: dict[str, str]) -> None:
    total = 0
    for index, entry in enumerate(rows(value, location)):
        at = f"{location}[{index}]"
        row = fields(entry, at, ("weight", "rewards"))
        total += number(row["weight"], f"{at}.weight")
        require(total <= MAX_INT64, location, "权重和超出 int64")
        assets(row["rewards"], f"{at}.rewards", items)


def wheel(value: object, location: str, items: dict[str, str]) -> None:
    options = fields(value, location, ("cost", "pool"), ("daily_free", "pity_every", "pity_pool", "milestones", "unlock_gate"))
    number(options.get("daily_free", 0), f"{location}.daily_free", 0)
    asset(options["cost"], f"{location}.cost", items)
    validate_pool(options["pool"], f"{location}.pool", items)
    pity = number(options.get("pity_every", 0), f"{location}.pity_every", 0)
    pity_pool = rows(options.get("pity_pool", []), f"{location}.pity_pool", minimum=0)
    require((pity > 0) == bool(pity_pool), location, "启用硬保底必须同时设置保底间隔及奖池")
    if pity > 0:
        validate_pool(pity_pool, f"{location}.pity_pool", items)
    if "milestones" in options:
        reward_rows(options["milestones"], f"{location}.milestones", items, "draws", minimum=0)
    if "unlock_gate" in options:
        validate_condition(options["unlock_gate"], f"{location}.unlock_gate", items)


def exchange_shop(value: object, location: str, items: dict[str, str]) -> None:
    options = fields(value, location, ("offers",))
    reward_rows(options["offers"], f"{location}.offers", items, "limit", gated=True)


TEMPLATES: dict[str, Callable[[object, str, dict[str, str]], None]] = {
    "task_ladder": task_ladder,
    "online_reward": online_reward,
    "wheel": wheel,
    "exchange_shop": exchange_shop,
}


def validate_activities(tables: dict[str, object]) -> None:
    item_catalog = tables.get("items")
    if not isinstance(item_catalog, dict):
        raise ValueError("items 须为对象")
    items: dict[str, str] = {}
    for index, entry in enumerate(rows(item_catalog.get("items"), "items.items")):
        location = f"items.items[{index}]"
        if not isinstance(entry, dict):
            raise ValueError(f"{location} 须为对象")
        item_id = text(entry.get("item_id"), f"{location}.item_id")
        items[item_id] = text(entry.get("kind"), f"{location}.kind")
    catalog = fields(tables.get("activities"), "activities", ("activities",))
    activities = rows(catalog["activities"], "activities.activities", minimum=0)
    require(len(activities) <= 256, "activities.activities", "最多允许 256 个活动")
    seen: set[str] = set()
    for index, entry in enumerate(activities):
        location = f"activities.activities[{index}]"
        activity = fields(entry, location, ("id", "name", "template", "cycle", "options"), ("activity_gate",))
        activity_id = key(activity["id"], f"{location}.id")
        require(activity_id not in seen, location, f"活动 ID 重复 {activity_id}")
        seen.add(activity_id)
        name = subject_text(activity["name"], f"{location}.name")
        require(bool(name), f"{location}.name", "活动名称须非空")
        template = key(activity["template"], f"{location}.template")
        require(template in TEMPLATES, location, f"未知模板 {template}")
        validate_cycle(activity["cycle"], f"{location}.cycle")
        if "activity_gate" in activity:
            validate_condition(activity["activity_gate"], f"{location}.activity_gate", items)
        TEMPLATES[template](activity["options"], f"{location}.options", items)
