"""检查策划总索引与源表目录，以及现行策划文档的本地链接。"""
import re
from pathlib import Path

SERVER = Path(__file__).resolve().parents[1]
CONFIGS = SERVER / "configs"
DOCS = SERVER / "docs"


def require(ok, message):
    if not ok:
        raise ValueError(message)


def check_catalog():
    index = DOCS / "design" / "00_MASTER_MODULE_INVENTORY_AND_GAPS.md"
    registered = set(re.findall(r"\]\(\.\./\.\./configs/([a-z_0-9]+\.json)\)",index.read_text(encoding="utf-8")))
    live = {p.name for p in CONFIGS.glob("*.json")}
    require(registered == live, f"配表总索引与源目录不符 {sorted(registered ^ live)}")
    docs = sorted((DOCS / "design").glob("*.md")) + [DOCS / "three_kingdoms_slg_gdd.md"]
    for path in docs:
        for href in re.findall(r"\]\(([^)]+)\)",path.read_text(encoding="utf-8")):
            if href.startswith(("#","https://","http://")):
                continue
            require((path.parent / href.split("#")[0]).exists(), f"{path.name} 链接不存在 {href}")
    print(f"{len(registered)} 张源表均可从总索引定位，{len(docs)} 份现行策划文档的本地链接可用。")


if __name__ == "__main__":
    check_catalog()
