#!/usr/bin/env python3
"""Build and run led_gen on the current PC with a config.json.

Before starting a new build, the script looks for already running instances of
build/led_gen, stops them, and only then launches the freshly built binary.

Usage:
    python3 scripts/test_on_pc.py
    python3 scripts/test_on_pc.py config
    python3 scripts/test_on_pc.py config/config.json
    python3 scripts/test_on_pc.py config/config.json --no-build
"""

from __future__ import annotations

import argparse
import os
import signal
import subprocess
import sys
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
BINARY = ROOT / "build" / "led_gen"
DEFAULT_CONFIG = ROOT / "config" / "config.json"
BUILD_SCRIPT = ROOT / "scripts" / "build.py"


def resolve_path(value: str) -> Path:
    path = Path(value).expanduser()
    if not path.is_absolute():
        path = (Path.cwd() / path).resolve()
    return path


def resolve_config(value: str) -> Path:
    """Accept either config.json or the directory that contains it."""
    path = resolve_path(value)
    if path.is_dir():
        path = path / "config.json"
    return path


def _clean_proc_path(value: str) -> str:
    # Linux appends " (deleted)" when the executable was replaced on disk.
    suffix = " (deleted)"
    if value.endswith(suffix):
        value = value[: -len(suffix)]
    return os.path.normpath(value)


def _cmdline(pid: int) -> list[str]:
    try:
        raw = Path(f"/proc/{pid}/cmdline").read_bytes()
    except OSError:
        return []
    return [part.decode(errors="replace") for part in raw.split(b"\0") if part]


def _exe(pid: int) -> str:
    try:
        return os.readlink(f"/proc/{pid}/exe")
    except OSError:
        return ""


def _process_state(pid: int) -> str:
    try:
        stat = Path(f"/proc/{pid}/stat").read_text()
    except OSError:
        return ""
    # Format: pid (comm) state ...; comm may contain spaces and parentheses.
    end = stat.rfind(")")
    if end < 0 or end + 2 >= len(stat):
        return ""
    return stat[end + 2]


def _alive(pid: int) -> bool:
    state = _process_state(pid)
    return bool(state) and state not in {"Z", "X", "x"}


def _same_binary(candidate: str, pid: int, target: str) -> bool:
    candidate = _clean_proc_path(candidate)
    if not os.path.isabs(candidate):
        try:
            cwd = os.readlink(f"/proc/{pid}/cwd")
        except OSError:
            return False
        candidate = os.path.normpath(os.path.join(cwd, candidate))
    return candidate == target


def find_running(target: Path) -> list[int]:
    target_path = str(target.resolve())
    pids: list[int] = []
    proc = Path("/proc")
    if not proc.is_dir():
        return pids

    for entry in proc.iterdir():
        if not entry.name.isdigit():
            continue
        pid = int(entry.name)
        if pid == os.getpid():
            continue

        argv = _cmdline(pid)
        if argv and _same_binary(argv[0], pid, target_path):
            pids.append(pid)
            continue

        exe = _exe(pid)
        if exe and _same_binary(exe, pid, target_path):
            pids.append(pid)
    return pids


def stop_processes(pids: list[int], timeout: float) -> None:
    if not pids:
        return

    print(f"Stopping running led_gen: {', '.join(map(str, pids))}", flush=True)
    for pid in pids:
        try:
            os.kill(pid, signal.SIGTERM)
        except ProcessLookupError:
            pass
        except PermissionError:
            print(f"warning: no permission to stop pid {pid}", file=sys.stderr)

    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        pids = [pid for pid in pids if _alive(pid)]
        if not pids:
            return
        time.sleep(0.1)

    for pid in pids:
        try:
            os.kill(pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        except PermissionError:
            print(f"warning: no permission to kill pid {pid}", file=sys.stderr)

    deadline = time.monotonic() + 1.0
    while time.monotonic() < deadline and any(_alive(pid) for pid in pids):
        time.sleep(0.05)


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Build led_gen, stop old instances and run it with config.json."
    )
    parser.add_argument(
        "config",
        nargs="?",
        default=str(DEFAULT_CONFIG),
        help=(
            "path to config.json or to the config/ directory "
            f"(default: {DEFAULT_CONFIG})"
        ),
    )
    parser.add_argument(
        "--no-build",
        action="store_true",
        help="run the existing build/led_gen without rebuilding",
    )
    parser.add_argument(
        "--build-only",
        action="store_true",
        help="build the binary but do not stop or run led_gen",
    )
    parser.add_argument(
        "--stop-timeout",
        type=float,
        default=5.0,
        help="how many seconds to wait for SIGTERM before SIGKILL (default: 5)",
    )
    parser.add_argument(
        "--timeout",
        type=float,
        default=None,
        help="stop the run after N seconds (default: no limit)",
    )
    args = parser.parse_args()

    config_path = resolve_config(args.config)
    if not config_path.is_file():
        print(f"error: config file not found: {config_path}", file=sys.stderr)
        return 2
    print(f"Config: {config_path}", flush=True)

    if not args.no_build:
        command = [sys.executable, str(BUILD_SCRIPT)]
        print(f"+ {' '.join(command)}", flush=True)
        completed = subprocess.run(command, cwd=ROOT)
        if completed.returncode != 0:
            return completed.returncode

    if args.build_only:
        return 0

    if not BINARY.is_file():
        print(
            f"error: binary not found: {BINARY}\n"
            "Run scripts/build.py first or drop --no-build.",
            file=sys.stderr,
        )
        return 2

    stop_processes(find_running(BINARY), args.stop_timeout)

    command = [str(BINARY), str(config_path)]
    print(f"+ {' '.join(command)}", flush=True)
    try:
        completed = subprocess.run(
            command,
            cwd=ROOT,
            timeout=args.timeout,
        )
    except subprocess.TimeoutExpired:
        print(
            f"error: led_gen did not finish within {args.timeout:g} seconds",
            file=sys.stderr,
        )
        return 124
    except KeyboardInterrupt:
        print("interrupted", file=sys.stderr)
        return 130

    return completed.returncode


if __name__ == "__main__":
    raise SystemExit(main())
