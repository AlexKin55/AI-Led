#!/usr/bin/env python3
"""Build the led_gen binary.

Usage:
    python3 scripts/build.py
    python3 scripts/build.py --output build/led_gen --verbose
"""

from __future__ import annotations

import argparse
import os
import shutil
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
DEFAULT_OUTPUT = ROOT / "build" / "led_gen"
DEFAULT_PACKAGE = "./cmd/led_gen"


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


def main() -> int:
    parser = argparse.ArgumentParser(description="Build led_gen with the Go toolchain.")
    parser.add_argument(
        "--output",
        "-o",
        default=str(DEFAULT_OUTPUT),
        help=f"output binary path (default: {DEFAULT_OUTPUT})",
    )
    parser.add_argument(
        "--package",
        default=DEFAULT_PACKAGE,
        help=f"Go package to build (default: {DEFAULT_PACKAGE})",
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
    output = Path(args.output)
    if not output.is_absolute():
        output = (Path.cwd() / output).resolve()
    output.parent.mkdir(parents=True, exist_ok=True)

    command = [go, "build", "-o", str(output), args.package]
    if args.verbose:
        print("+ " + " ".join(command), flush=True)

    try:
        completed = subprocess.run(command, cwd=ROOT)
    except OSError as exc:
        print(f"error: failed to start Go compiler: {exc}", file=sys.stderr)
        return 2

    if completed.returncode != 0:
        print("error: build failed", file=sys.stderr)
        return completed.returncode

    print(f"Built: {output}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
