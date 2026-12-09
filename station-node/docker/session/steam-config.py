#!/usr/bin/env python3
"""Prepares the player's Steam for the steam mode: the station's library is known to
Steam, and the game runs with the given Proton only when it has no Linux version.

Usage: steam-config.py <Steam's directory> <library> <compatibility tool> <app id>
Steam rewrites both files; what this sets survives, and nothing else of config.vdf is changed.
"""
import glob
import json
import os
import sys
import urllib.request


def tokens(text):
    i, n = 0, len(text)
    while i < n:
        c = text[i]
        if c.isspace():
            i += 1
        elif text.startswith("//", i):
            j = text.find("\n", i)
            i = n if j < 0 else j + 1
        elif c in "{}":
            yield c, False
            i += 1
        elif c == '"':
            j, out = i + 1, []
            while j < n and text[j] != '"':
                if text[j] == "\\" and j + 1 < n:
                    out.append(text[j + 1])
                    j += 2
                    continue
                out.append(text[j])
                j += 1
            yield "".join(out), True
            i = j + 1
        else:
            j = i
            while j < n and not text[j].isspace() and text[j] not in '{}"':
                j += 1
            yield text[i:j], True
            i = j


def parse(text):
    """KeyValues text into nested dicts; the order of keys is kept."""
    stack, key = [{}], None
    for tok, is_str in tokens(text):
        if tok == "{" and not is_str:
            child = {}
            stack[-1][key] = child
            stack.append(child)
            key = None
        elif tok == "}" and not is_str:
            stack.pop()
        elif key is None:
            key = tok
        else:
            stack[-1][key] = tok
            key = None
    return stack[0]


def quote(text):
    """A string as Steam writes it: backslashes and quotes escaped, as tokens() reads them."""
    return '"' + text.replace("\\", "\\\\").replace('"', '\\"') + '"'


def dump(node, depth=0):
    pad, out = "\t" * depth, []
    for k, v in node.items():
        if isinstance(v, dict):
            out += [f"{pad}{quote(k)}", f"{pad}{{", dump(v, depth + 1), f"{pad}}}"]
        else:
            out.append(f"{pad}{quote(k)}\t\t{quote(v)}")
    return "\n".join(x for x in out if x)


def child(node, *keys):
    for k in keys:
        found = next((key for key in node if key.lower() == k.lower()), None)
        if found is None or not isinstance(node[found], dict):
            node[k] = {}
            found = k
        node = node[found]
    return node


def load(path):
    try:
        with open(path, encoding="utf-8") as f:
            return parse(f.read())
    except FileNotFoundError:
        return {}


def save(path, tree):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    tmp = path + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        f.write(dump(tree) + "\n")
    os.replace(tmp, path)


def library_entry(library):
    """The library as Steam lists it: its content id (Steam matches libraries by it) and its
    installed apps with their sizes."""
    entry = {"path": library, "label": "", "contentid": "0"}
    marker = load(os.path.join(library, "libraryfolder.vdf")).get("libraryfolder", {})
    if isinstance(marker, dict) and marker.get("contentid"):
        entry["contentid"] = marker["contentid"]
    apps = {}
    apps_dir = os.path.join(library, "steamapps")
    for name in sorted(os.listdir(apps_dir)) if os.path.isdir(apps_dir) else []:
        if name.startswith("appmanifest_") and name.endswith(".acf"):
            state = load(os.path.join(apps_dir, name)).get("AppState", {})
            if isinstance(state, dict) and state.get("appid"):
                apps[state["appid"]] = state.get("SizeOnDisk", "0")
    entry["apps"] = apps
    return entry


def has_linux_version(app_id):
    """Whether the Steam Store lists a Linux version of the app; None when it cannot tell."""
    url = f"https://store.steampowered.com/api/appdetails?appids={app_id}&filters=platforms"
    try:
        with urllib.request.urlopen(url, timeout=10) as answer:
            details = json.load(answer).get(app_id, {})
        return bool(details["data"]["platforms"]["linux"]) if details.get("success") else None
    except (OSError, ValueError, KeyError, TypeError):
        return None


def marker_path(app_id):
    """Per game, in the player's steam directory, which travels with their data."""
    home = os.environ.get("HOME") or "/home/player"
    return os.path.join(home, "steam", ".pixelcloud-steam-input", app_id)


def read_marker(path):
    try:
        fd = os.open(path, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0))
    except OSError:
        return ""
    with os.fdopen(fd) as handle:
        return handle.read(16).strip()


def write_marker(path, text):
    directory = os.path.dirname(path)
    if os.path.islink(directory):
        return
    os.makedirs(directory, exist_ok=True)
    if os.path.islink(directory):
        return
    tmp = path + ".tmp"
    try:
        fd = os.open(tmp, os.O_CREAT | os.O_TRUNC | os.O_WRONLY | getattr(os, "O_NOFOLLOW", 0), 0o644)
    except OSError:
        return
    with os.fdopen(fd, "w") as handle:
        handle.write(text + "\n")
    os.replace(tmp, path)


def descend(node, *keys):
    """The nested dict at keys, or None. Missing keys are not created."""
    for k in keys:
        found = next((key for key in node if key.lower() == k.lower()), None)
        if found is None or not isinstance(node[found], dict):
            return None
        node = node[found]
    return node


def steam_input(steam_dir, app_id):
    """Leave the player's Steam Input choice when the session has its own uinput.

    Without PIXELCLOUD_STEAM_INPUT the game is forced off ("1"): Steam would hide the station's
    pad and fail to create its own. With it, a stored "1" is removed once per game —
    it was this script's force — and a later choice stays. "2" (on) is never removed. A session
    that had to force the game off marks it, so the next session with the device can tell that
    "1" from the player's own. The mark is ~/steam/.pixelcloud-steam-input/<appid>.
    """
    if not str(app_id).isdigit():
        return
    enabled = os.environ.get("PIXELCLOUD_STEAM_INPUT") == "1"
    marker = marker_path(app_id)
    drop_force = enabled and read_marker(marker) != "ready"
    for config in glob.glob(os.path.join(steam_dir, "userdata", "*", "config", "localconfig.vdf")):
        local = load(config)
        apps = child(local, "UserLocalConfigStore", "apps", app_id)
        if not enabled:
            apps["UseSteamControllerConfig"] = "1"
        elif drop_force and apps.get("UseSteamControllerConfig") == "1":
            del apps["UseSteamControllerConfig"]
        # Where an earlier version of this script put it, which Steam does not read.
        old = descend(local, "UserLocalConfigStore", "Software", "Valve", "Steam", "apps", app_id)
        if old is not None:
            old.pop("UseSteamControllerConfig", None)
        save(config, local)
    write_marker(marker, "ready" if enabled else "forced")


def main(steam_dir, library, tool, app_id):
    config = os.path.join(steam_dir, "config", "config.vdf")
    tree = load(config)
    mapping = child(tree, "InstallConfigStore", "Software", "Valve", "Steam", "CompatToolMapping")
    # The tool for all titles (key 0) makes Steam run even a game's Windows version, which it
    # then downloads over the Linux one: an earlier version of this script set it.
    if isinstance(mapping.get("0"), dict) and mapping["0"].get("name") == tool:
        del mapping["0"]
    # Only a game without a Linux version runs with the given Proton; one Steam cannot tell
    # about is left to Steam.
    if has_linux_version(app_id) is False:
        mapping[app_id] = {"name": tool, "config": "", "priority": "250"}
    elif isinstance(mapping.get(app_id), dict) and mapping[app_id].get("name") == tool:
        del mapping[app_id]
    # Shader cache off ("Enable shader cache" in Steam's settings, which writes DisableShaderCache)
    # and its background processing off: with them Steam downloads the game's pre-cache
    # (Valheim's transcoded_video.foz is 2.9 GB) over the station's link while the stream runs and
    # compiles it on the game's CPU, into the session's upper layer, which dies with the session. The library's cache is the owner's Steam's to keep fresh.
    shaders = child(tree, "InstallConfigStore", "Software", "Valve", "Steam", "ShaderCacheManager")
    shaders["DisableShaderCache"] = "1"
    shaders["EnableShaderBackgroundProcessing"] = "0"
    save(config, tree)

    steam_input(steam_dir, app_id)

    # Steam reads the list of libraries from steamapps/ (and an older copy in config/): its own
    # directory first, then the station's library.
    folders = {"libraryfolders": {
        "0": {"path": steam_dir, "label": "", "contentid": "0"},
        "1": library_entry(library),
    }}
    for where in ("steamapps", "config"):
        save(os.path.join(steam_dir, where, "libraryfolders.vdf"), folders)


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4])
