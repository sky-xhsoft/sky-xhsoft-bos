#!/usr/bin/env python3
"""Keep Go statements, SQL and literals reviewable alongside gofmt."""
from pathlib import Path
import sys

root = Path(__file__).resolve().parents[1] / "server"
errors = []
for directory in (root / "cmd", root / "internal"):
    for path in sorted(directory.rglob("*.go")):
        for number, line in enumerate(path.read_text().splitlines(), 1):
            if len(line) > 160:
                errors.append(f"{path.relative_to(root)}:{number}: {len(line)} chars (max 160)")
if errors:
    print("\n".join(errors), file=sys.stderr)
    sys.exit(1)
