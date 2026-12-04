"""Run the Unity EditMode suite and retain the native XML and Editor log."""
from argparse import ArgumentParser
from datetime import datetime
from os import environ, name as os_name
from pathlib import Path
from subprocess import run
from xml.etree import ElementTree


def main():
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("batch", choices=("batch1", "batch2", "batch3", "batch4"))
    parser.add_argument("--editor", type=Path, default=Path("G:/Unity/Editors/6000.3.29f1/Editor/Unity.exe"))
    parser.add_argument("--timeout", type=int, default=900)
    parser.add_argument("--filter", help="Unity Test Framework test filter")
    parser.add_argument("--with-graphics", action="store_true", help="Allow the editor to render during tests")
    args = parser.parse_args()

    if not args.editor.is_file():
        parser.error(f"Unity Editor executable was not found: {args.editor}")

    project = Path(__file__).resolve().parents[1]
    tag = datetime.now().strftime("%Y%m%d-%H%M%S")
    output = project / "Logs" / "EditMode" / f"{args.batch}-{tag}"
    output.mkdir(parents=True)
    results = output / "results.xml"
    log = output / "editor.log"
    print(output, flush=True)

    editor_environment = environ.copy()
    if os_name == "nt" and "ALLUSERSPROFILE" not in editor_environment and environ.get("ProgramData"):
        # UPM resolves its machine-wide settings relative to the standard Windows profile directory.
        editor_environment["ALLUSERSPROFILE"] = environ["ProgramData"]
    command = [str(args.editor.resolve()), "-batchmode", "-projectPath", str(project),
               "-runTests", "-testPlatform", "EditMode", "-testResults", str(results), "-logFile", str(log)]
    if not args.with_graphics:
        command.append("-nographics")
    if args.filter:
        command.extend(("-testFilter", args.filter))
    process = run(command, timeout=args.timeout, check=False, env=editor_environment)
    if not results.is_file():
        print(f"Unity exit {process.returncode}. No EditMode report at {results}")
        return process.returncode or 2

    report = ElementTree.parse(results).getroot()
    print(" ".join(f"{key}={report.get(key)}" for key in ("total", "passed", "failed", "skipped")))
    return process.returncode or (0 if report.get("result") == "Passed" and int(report.get("total", "0")) else 3)


if __name__ == "__main__":
    raise SystemExit(main())
