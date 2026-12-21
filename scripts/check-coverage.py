#!/usr/bin/env python3
"""Per-package coverage gate for Jotty.

Reads the output of `go test ./... -count=1 -cover` (from a file argument or
stdin), compares each gated package against its minimum statement coverage and
exits non-zero if any package is missing or below its threshold.
"""

import re
import sys

# Floors sit below the current baseline with a small safety margin so ordinary
# refactors do not trip the gate, while real regressions are caught. Raise a
# floor when a package's coverage improves sustainably.
THRESHOLDS = {
    "cmd/jotty": 70.0,
    "internal/ai": 75.0,
    "internal/auth": 65.0,
    "internal/config": 70.0,
    "internal/db": 68.0,
    "internal/markdown": 85.0,
    "internal/media": 70.0,
    "internal/ops": 68.0,
    "internal/server": 70.0,
    "internal/store": 75.0,
    "internal/updater": 65.0,
}

LINE_RE = re.compile(r"^\s*(?:ok|\?)?\s*(\S+)\s+.*coverage:\s+([0-9.]+)% of statements")


def main():
    if len(sys.argv) > 1:
        with open(sys.argv[1], "r", encoding="utf-8", errors="replace") as fh:
            text = fh.read()
    else:
        text = sys.stdin.read()

    actual = {}
    for line in text.splitlines():
        m = LINE_RE.match(line)
        if not m:
            continue
        pkg = m.group(1)
        if "/jotty/" in pkg:
            pkg = pkg.split("/jotty/", 1)[1]
        actual[pkg] = float(m.group(2))

    failed = False
    print(f"{'package':<24} {'actual':>8} {'minimum':>8} {'margin':>8}  status")
    for pkg, minimum in THRESHOLDS.items():
        if pkg not in actual:
            print(f"{pkg:<24} {'missing':>8} {minimum:>7.1f}% {'':>8}  FAIL")
            failed = True
            continue
        got = actual[pkg]
        margin = got - minimum
        status = "ok" if got >= minimum else "FAIL"
        if got < minimum:
            failed = True
        print(f"{pkg:<24} {got:>7.1f}% {minimum:>7.1f}% {margin:>+7.1f}%  {status}")

    if failed:
        print("\ncoverage gate failed: a gated package is missing or below its minimum", file=sys.stderr)
        return 1
    print("\ncoverage gate passed")
    return 0


if __name__ == "__main__":
    sys.exit(main())
