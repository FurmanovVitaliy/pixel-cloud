"""Checks a Go cover profile against the floors of scripts/coverage.txt.

Usage: coverage.py <floors> <module dir> <module path> <cover profile>

A block no test ran counts unless the line it starts on, the line before it, or the line of the
statement whose body it is (an if's condition, a case) carries //coverage:ignore. Exits 1 when a
package or the module is under its floor.
"""

import fnmatch
import os
import sys

floors_file, module_dir, module_path, profile = sys.argv[1:5]

floors = []
for line in open(floors_file, encoding="utf-8"):
    line = line.split("#", 1)[0].strip()
    if line:
        pattern, floor = line.split()
        floors.append((pattern, float(floor)))

mine = [(p, f) for p, f in floors if p == module_dir or p.startswith(module_dir + "/")]
if not mine:
    sys.exit(0)

sources = {}


def indent(line):
    return len(line) - len(line.lstrip("\t "))


def ignored(path, start):
    if path not in sources:
        sources[path] = open(path, encoding="utf-8").read().splitlines()
    lines = sources[path]
    if any("//coverage:ignore" in lines[n - 1] for n in (start - 1, start) if 0 < n <= len(lines)):
        return True
    # The whole body of a statement whose line is marked: the nearest line above that is less
    # indented than the block opens it (Go's cover splits a body into blocks at blank lines).
    if not 0 < start <= len(lines):
        return False
    depth = indent(lines[start - 1])
    for n in range(start - 1, 0, -1):
        line = lines[n - 1]
        if line.strip() and indent(line) < depth:
            return "//coverage:ignore" in line
    return False


# package dir (relative to the repository) -> [run, total]
counts = {}
# package dir -> the blocks no test ran, as path:span, for a package under its floor to name
missed = {}
blocks = {}
for line in open(profile, encoding="utf-8").read().splitlines()[1:]:
    where, statements, count = line.rsplit(" ", 2)
    # Packages run in parallel report a shared file's blocks once per run: keep the most runs.
    blocks[where] = max(blocks.get(where, 0), int(count)), int(statements)

for where, (count, statements) in blocks.items():
    file, span = where.rsplit(":", 1)
    rel = os.path.relpath(file, module_path) if file.startswith(module_path + "/") else None
    if rel is None:
        continue
    path = os.path.join(module_dir, rel)
    start = int(span.split(".", 1)[0])
    if count == 0 and ignored(path, start):
        continue
    c = counts.setdefault(os.path.dirname(path), [0, 0])
    if not count:
        missed.setdefault(os.path.dirname(path), []).append(f"{path}:{span}")
    c[0] += statements if count else 0
    c[1] += statements

bad = False
for pattern, floor in mine:
    if pattern == module_dir:
        groups = {pattern: [sum(c[0] for c in counts.values()), sum(c[1] for c in counts.values())]}
    elif pattern.endswith("/..."):
        base = pattern[:-4]
        groups = {d: c for d, c in counts.items() if d == base or d.startswith(base + "/")}
    else:
        groups = {d: c for d, c in counts.items() if fnmatch.fnmatch(d, pattern)}
    for name, (run, total) in sorted(groups.items()):
        share = 100.0 * run / total if total else 100.0
        if share + 1e-9 < floor:
            print(f"   coverage: {name} {share:.1f}% < {floor:g}%")
            # A floor that fails only now and then is a test that misses a branch on a slow run:
            # naming the blocks shows which.
            for block in sorted(b for d, bs in missed.items() if d == name or d.startswith(name + "/") for b in bs)[:20]:
                print(f"     not run: {block}")
            bad = True

print(f"   coverage: {module_dir} {'under its floors' if bad else 'meets its floors'}")
sys.exit(1 if bad else 0)
