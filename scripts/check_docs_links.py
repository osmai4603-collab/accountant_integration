#!/usr/bin/env python3
"""Validate markdown relative links and portability rules for docs surfaces."""
from __future__ import annotations
import re, sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SCAN = [ROOT / "README.md", ROOT / "CURRENT_PROJECT_STATUS.md"] + sorted((ROOT / "docs").rglob("*.md"))
LINK_RE = re.compile(r'!?\[[^\]]*\]\(([^)]+)\)')
SCHEME_RE = re.compile(r'^[a-zA-Z][a-zA-Z0-9+.-]*:')

errors: list[str] = []
for md in SCAN:
    text = md.read_text(encoding="utf-8")
    in_fence = False
    for i, line in enumerate(text.splitlines(), 1):
        if line.strip().startswith("```"):
            in_fence = not in_fence
            continue
        if in_fence:
            continue
        for raw in LINK_RE.findall(line):
            target = raw.strip()
            if not target or target.startswith('#'):
                continue
            if target.startswith('<') and target.endswith('>'):
                target = target[1:-1].strip()
            if ' "' in target:
                target = target.split(' "', 1)[0].strip()
            if " '" in target:
                target = target.split(" '", 1)[0].strip()
            if target.startswith('file://') or target.startswith('/') or (len(target) > 1 and target[1] == ':'):
                errors.append(f"{md.relative_to(ROOT)}:{i}: non-portable link: {raw}")
                continue
            if SCHEME_RE.match(target):
                continue
            path_part = target.split('#', 1)[0].split('?', 1)[0]
            if not path_part:
                continue
            resolved = (md.parent / path_part).resolve()
            if not resolved.exists():
                errors.append(f"{md.relative_to(ROOT)}:{i}: broken link: {raw} -> {path_part}")

if errors:
    print(f"Found {len(errors)} doc link issue(s):")
    for e in errors:
        print(f"- {e}")
    sys.exit(1)
print(f"OK: scanned {len(SCAN)} markdown files, no broken/non-portable relative links found.")
