#!/usr/bin/env python3
"""Verify public documentation links, metadata blocks, and referenced code paths."""

from __future__ import annotations

import pathlib
import re
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent

LINK_RE = re.compile(r"!?\[[^\]]*\]\(([^)]+)\)")
CODE_FENCE_RE = re.compile(r"^\s*```")

AGENT_DOC_SECTIONS = {
    "architecture",
    "services",
    "flows",
    "contracts",
    "engineering",
    "operations",
    "extending",
}

CORE_METADATA = (
    "> Purpose:",
    "> Scope:",
    "> Status:",
    "> Verified against:",
)

CODE_BOUND_SECTIONS = {
    "architecture",
    "services",
    "flows",
    "contracts",
    "engineering",
}

VALID_STATUSES = ("CURRENT", "PARTIAL", "DRAFT")


def tracked_markdown_files() -> list[pathlib.Path]:
    """Return tracked Markdown files plus any untracked public docs."""
    out = subprocess.check_output(
        ["git", "ls-files", "-co", "--exclude-standard", "*.md"], cwd=ROOT, text=True
    ).splitlines()
    files = sorted(ROOT / line for line in out if line and not line.startswith(".internal/"))
    return [p for p in files if p.is_file()]


def check_links(path: pathlib.Path, lines: list[str]) -> list[str]:
    errors: list[str] = []
    in_fence = False
    for lineno, line in enumerate(lines, 1):
        if CODE_FENCE_RE.match(line):
            in_fence = not in_fence
            continue
        if in_fence:
            continue
        # Strip inline code spans before scanning for markdown links.
        cleaned = re.sub(r"`[^`]*`", "", line)
        for match in LINK_RE.finditer(cleaned):
            raw_target = match.group(1).strip()
            if not raw_target or raw_target.startswith("#"):
                continue
            if raw_target.startswith(("http://", "https://", "mailto:", "file://")):
                continue
            target_part = raw_target.split("#", 1)[0].split("?", 1)[0]
            if not target_part:
                continue
            resolved = (path.parent / target_part).resolve()
            if not resolved.exists():
                rel = path.relative_to(ROOT)
                errors.append(f"{rel}:{lineno}: broken link -> {raw_target}")
    return errors


def check_agent_metadata(path: pathlib.Path, lines: list[str]) -> list[str]:
    rel = path.relative_to(ROOT)
    parts = rel.parts
    if len(parts) < 3 or parts[0] != ".agents":
        return []
    section, name = parts[1], parts[2]
    if section == "decisions" and name.startswith("ADR-"):
        text = "\n".join(lines[:15])
        errs = []
        if "- Status:" not in text:
            errs.append(f"{rel}: missing '- Status:' in ADR header")
        if "- Date:" not in text:
            errs.append(f"{rel}: missing '- Date:' in ADR header")
        return errs
    if section not in AGENT_DOC_SECTIONS or name == "README.md":
        return []

    header = "\n".join(lines[:40])
    errs: list[str] = []
    required = list(CORE_METADATA)
    if section in CODE_BOUND_SECTIONS:
        required.extend(("> Primary code paths:", "> Update triggers:"))
    for key in required:
        if key not in header:
            errs.append(f"{rel}: missing metadata field {key!r}")

    status_match = re.search(r"^> Status:\s*(.+)$", header, re.MULTILINE)
    if status_match:
        status_val = status_match.group(1).strip()
        if not any(status_val.startswith(s) for s in VALID_STATUSES):
            errs.append(f"{rel}: invalid Status {status_val!r}")

    # Verify paths listed under Primary code paths exist.
    in_paths = False
    for line in lines[:40]:
        if line.startswith("> Primary code paths:"):
            in_paths = True
            continue
        if in_paths:
            if not line.startswith(">   - "):
                if line.startswith("> "):
                    in_paths = False
                continue
            entry = line[len(">   - "):].strip()
            # Drop optional symbol suffix (" — Symbol") and glob tail ("/**").
            entry = entry.split(" — ", 1)[0].strip().strip("`")
            base = entry.rstrip("*").rstrip("/")
            if base and not (ROOT / base).exists():
                errs.append(f"{rel}: primary code path does not exist -> {entry}")
    return errs


def main() -> int:
    errors: list[str] = []
    files = tracked_markdown_files()
    for path in files:
        lines = path.read_text(encoding="utf-8").splitlines()
        errors.extend(check_links(path, lines))
        errors.extend(check_agent_metadata(path, lines))

    if errors:
        for err in errors:
            print(err, file=sys.stderr)
        print(f"\ncheck-docs: {len(errors)} error(s) found", file=sys.stderr)
        return 1

    print(f"check-docs: {len(files)} markdown files checked, 0 errors")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
