#!/usr/bin/env python3
"""Insert/verify the GPL-3.0-or-later SPDX header on every Go file in this repo.

The header must be the first line of the file. A //go:build line stays valid
below it.

Usage: python3 scripts/add-spdx-headers.py [--check]
  --check exits non-zero if any file has no header, without writing.
"""
import os
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
HEADER = "// SPDX-License-Identifier: GPL-3.0-or-later\n"
SKIP_DIRS = {".git", "include", "build", "reference", ".worktrees", ".superpowers"}


def go_files() -> list[Path]:
    return [
        p
        for p in sorted(ROOT.rglob("*.go"))
        if p.relative_to(ROOT).parts[0] not in SKIP_DIRS
    ]


def inside_root(path: Path) -> Path:
    real = os.path.realpath(path)
    root = os.path.realpath(ROOT)
    if os.path.commonpath((real, root)) != root:
        raise ValueError(f"refusing to touch {real}: expected a file below {root}")
    return Path(real)


def add_header(path: Path, text: str) -> bool:
    """Write the header, unless the file names a different license."""
    if "SPDX-License-Identifier" in text:
        return False
    path.write_text(HEADER + "\n" + text, encoding="utf-8")
    return True


def main() -> int:
    check = "--check" in sys.argv[1:]
    wrong, added = [], 0
    for path in map(inside_root, go_files()):
        text = path.read_text(encoding="utf-8")
        if text.startswith(HEADER):
            continue
        if not check and add_header(path, text):
            added += 1
            continue
        wrong.append(path.relative_to(ROOT))
    for path in wrong:
        print(f"{path}: expected first line {HEADER.strip()!r}")
    if not check:
        print(f"added SPDX headers to {added} files")
    return 1 if wrong else 0


if __name__ == "__main__":
    raise SystemExit(main())
