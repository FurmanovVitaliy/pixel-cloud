#!/usr/bin/env python3
"""Writes steam.json, the seccomp profile of a steam mode session, from Docker's
default profile (docker-default.json, github.com/moby/profiles, seccomp/default.json).

The Steam client needs user namespaces: it starts its runtime and its web helper's sandbox in
them, and refuses to start without them. Docker's default profile allows the namespace calls
only to a container with CAP_SYS_ADMIN, which a session never has. This profile allows them
without the capability; everything else is the default profile's. A process in its own user
namespace gets capabilities there only, not on the station.

Usage: python3 -I make_steam.py   (in station-node/config/seccomp; then commit steam.json)
"""
import json

# The calls bubblewrap makes to set up a sandbox in a new user namespace.
NAMESPACE_CALLS = [
    "unshare", "setns", "clone", "mount", "umount2", "pivot_root",
    # The new mount API, which bubblewrap uses where the kernel has it.
    "mount_setattr", "open_tree", "move_mount", "fsopen", "fsmount", "fsconfig", "fspick",
]

with open("docker-default.json", encoding="utf-8") as f:
    profile = json.load(f)

profile["syscalls"].append({
    "names": NAMESPACE_CALLS,
    "action": "SCMP_ACT_ALLOW",
    "comment": "steam mode: user namespaces for the Steam client's sandboxes",
})

with open("steam.json", "w", encoding="utf-8") as f:
    json.dump(profile, f, indent=1)
    f.write("\n")
