#!/usr/bin/env python3
"""Build all ledgen binaries (led_gen, led_bot, led_player).

By default every command found under cmd/ is built into build/. A single
package can still be built with --package/--output.

Usage:
    python3 scripts/build.py
    python3 scripts/build.py --verbose
    python3 scripts/build.py --package ./cmd/led_bot --output build/led_bot
"""

from __future__ import annotations

import argparse
import os
import shutil
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CMD_DIR = ROOT / "cmd"


def find_go(explicit: str) -> str:
    candidate = explicit or os.environ.get("GO", "go")
    found = shutil.which(candidate)
    if found:
        return found
    # Allow an explicit path such as --go /usr/local/go/bin/go.
    if Path(candidate).is_file():
        return candidate
    print(f"error: Go compiler not found: {candidate!r}", file=sys.stderr)
    print("Install Go 1.22+ or pass --go /path/to/go", file=sys.stderr)
    raise SystemExit(2)


def default_targets() -> list[tuple[str, str]]:
    """Every cmd/<name> directory becomes build/<name>."""
    targets: list[tuple[str, str]] = []
    for entry in sorted(CMD_DIR.iterdir()):
        if entry.is_dir():
            targets.append((f"build/{entry.name}", f"./cmd/{entry.name}"))
    return targets


def resolve_targets(package: str | None, output: str | None) -> list[tuple[str, str]]:
    """A single explicit target overrides the default multi-binary build."""
    if package or output:
        pkg = package or "./cmd/led_gen"
        out = output or f"build/{Path(pkg).name}"
        return [(out, pkg)]
    return default_targets()


def build_one(go: str, output: Path, package: str, verbose: bool) -> int:
    output.parent.mkdir(parents=True, exist_ok=True)
    command = [go, "build", "-o", str(output), package]
    if verbose:
        print("+ " + " ".join(command), flush=True)
    try:
        completed = subprocess.run(command, cwd=ROOT)
    except OSError as exc:
        print(f"error: failed to start Go compiler: {exc}", file=sys.stderr)
        return 2
    if completed.returncode != 0:
        print(f"error: build failed: {package}", file=sys.stderr)
        return completed.returncode
    print(f"Built: {output}")
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Build all ledgen binaries with the Go toolchain."
    )
    parser.add_argument(
        "--package",
        default=None,
        help="build a single Go package instead of every cmd/ command",
    )
    parser.add_argument(
        "--output",
        "-o",
        default=None,
        help="output path for a single --package build (default: build/<package>)",
    )
    parser.add_argument(
        "--go",
        default="",
        help="Go executable or path (default: $GO or 'go')",
    )
    parser.add_argument(
        "--verbose",
        "-v",
        action="store_true",
        help="print the exact go command",
    )
    args = parser.parse_args()

    go = find_go(args.go)

    targets = resolve_targets(args.package, args.output)
    if not targets:
        print(f"error: no build targets found in {CMD_DIR}", file=sys.stderr)
        return 2

    for output, package in targets:
        out = Path(output)
        if not out.is_absolute():
            out = (Path.cwd() / out).resolve()
        code = build_one(go, out, package, args.verbose)
        if code != 0:
            return code
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
