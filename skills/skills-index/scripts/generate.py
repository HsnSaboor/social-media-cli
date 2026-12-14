#!/usr/bin/env python3
"""Regenerate the skills-index SKILL.md from the installed skills hub.

Usage: generate.py [hub] > SKILL.md

Reads every <hub>/<name>/SKILL.md frontmatter and emits one routing table. The
index is generated, never hand-edited, so it cannot drift from what is installed.
"""
import os
import pathlib
import re
import sys

HUB = pathlib.Path(sys.argv[1] if len(sys.argv) > 1 else pathlib.Path.home() / ".agents/skills")
MAX_DESC = 120


def frontmatter(text: str) -> dict[str, str]:
    if not text.startswith("---"):
        return {}
    end = text.find("\n---", 3)
    if end == -1:
        return {}
    fields: dict[str, str] = {}
    current = ""
    for line in text[3:end].splitlines():
        key, sep, value = line.partition(":")
        if sep and not line[:1].isspace():
            current = key.strip()
            value = value.strip()
            if value in (">", "|", ">-", "|-", ">+", "|+"):
                value = ""
            fields[current] = value
        elif current and line[:1].isspace():
            fields[current] = (fields[current] + " " + line.strip()).strip()
    for key, value in fields.items():
        fields[key] = value.strip().strip('"').strip("'")
    return fields


def short(desc: str) -> str:
    desc = re.sub(r"\s+", " ", desc).strip()
    if len(desc) <= MAX_DESC:
        return desc
    cut = desc[:MAX_DESC].rsplit(" ", 1)[0]
    return cut + "…"


rows = []
for skill in sorted(HUB.iterdir()):
    md = skill / "SKILL.md"
    if not skill.is_dir() or not md.is_file():
        continue
    meta = frontmatter(md.read_text(errors="replace"))
    name = meta.get("name") or skill.name
    rows.append((name, short(meta.get("description", ""))))

print("---")
print("name: skills-index")
print('description: "Index of every agent skill installed on this machine, one row each. Use when you do not know which skill applies, or to discover what is available."')
print("---")
print()
print("# Skills index")
print()
print(f"Generated from `{HUB}`: {len(rows)} skills. Regenerate with")
print("`python3 scripts/generate.py > SKILL.md`; never edit it by hand.")
print()
print("| Skill | Use it for |")
print("| --- | --- |")
for name, desc in rows:
    print(f"| `{name}` | {desc.replace('|', '/')} |")
