#!/usr/bin/env python3
"""核验策划源表，同步或只读比较 Unity 的共享配置。"""

import argparse
import os
import subprocess
import sys
import tempfile
from pathlib import Path

TOOLS = Path(__file__).resolve().parent
ROOT = TOOLS.parents[1]
SOURCE = ROOT / "sanguo-server" / "configs"
DESTINATION = ROOT / "sanguo-client" / "Assets" / "Configs"


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="只读比较两端的 JSON 文件名和字节")
    args = parser.parse_args()
    files = {p.name: p for p in SOURCE.glob("*.json")}
    if not files:
        raise SystemExit(f"源目录没有配置 {SOURCE}")
    extra = sorted({p.name for p in DESTINATION.glob("*.json")} - files.keys())
    if extra:
        raise SystemExit(f"客户端包含未登记的 JSON，请核对其来源 {extra}")
    if not args.check:
        subprocess.run([sys.executable, str(TOOLS / "validate_configs.py")], check=True)
        DESTINATION.mkdir(parents=True, exist_ok=True)
    different = []
    for name, source in sorted(files.items()):
        destination = DESTINATION / name
        content = source.read_bytes()
        if destination.is_file() and destination.read_bytes() == content:
            continue
        different.append(name)
        if not args.check:
            # 逐文件原子替换。中断后可重跑，已有相同副本会跳过。
            with tempfile.NamedTemporaryFile(dir=DESTINATION, delete=False) as f:
                temporary = Path(f.name)
            try:
                temporary.write_bytes(content)
                os.replace(temporary, destination)
            finally:
                temporary.unlink(missing_ok=True)
    if args.check and different:
        raise SystemExit(f"配置副本不一致 {different}")
    print(f"两端 {len(files)} 张配置逐字节一致。" if args.check else
          f"已同步 {len(different)} 张变更表，共 {len(files)} 张。")


if __name__ == "__main__":
    main()
