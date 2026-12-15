#!/usr/bin/env python3
# Signs the player's Steam out of their account, on a station the owner does not trust,
# at the end of the session: Steam revokes the sign-in, so a copy of it taken on this station opens
# nothing. Steam runs with its CEF remote debugging on (steam-launch.sh); this calls
# SteamClient.User.SignOutAndRestart() in its SharedJSContext, as a Steam Deck's plugins do, and
# waits for Steam's log to tell the logoff: a line in the state "Logged Off" (Steam words the line
# itself differently from one client to the next: "LogOff()", "Log session ended").
#
# Usage: steam-signout.py <steam dir> <seconds>. Exit 0: signed out, or Steam was not signed in.
import json
import os
import re
import socket
import struct
import sys
import time
import urllib.request

PORT = 8080
steam_dir, seconds = sys.argv[1], float(sys.argv[2])
deadline = time.monotonic() + seconds
log_path = os.path.join(steam_dir, "logs", "connection_log.txt")


def log(text):
    print(f"[steam-signout] {text}", file=sys.stderr, flush=True)


def connection_log():
    try:
        with open(log_path, encoding="utf-8", errors="replace") as f:
            return f.read()
    except OSError:
        return ""


# A line of the log names the state the client was in: "[Logged On, ...]".
states = re.findall(r"^\[[^\]]*\] \[(Logged On|Logged Off|Logging On|Logging Off|Connecting)", connection_log(), re.M)
if not states or states[-1] != "Logged On":
    log("Steam is not signed in: nothing to sign out")
    sys.exit(0)

target = None
while time.monotonic() < deadline and target is None:
    try:
        with urllib.request.urlopen(f"http://127.0.0.1:{PORT}/json", timeout=1) as answer:
            target = next((t for t in json.load(answer) if t.get("title") == "SharedJSContext"), None)
    except (OSError, ValueError):
        pass
    if target is None:
        time.sleep(0.2)
if target is None:
    log("no SharedJSContext on Steam's debugging port")
    sys.exit(1)

sock = socket.create_connection(("127.0.0.1", PORT), timeout=max(deadline - time.monotonic(), 0.5))
path = target["webSocketDebuggerUrl"].split(f":{PORT}", 1)[1]
sock.sendall(
    f"GET {path} HTTP/1.1\r\nHost: 127.0.0.1:{PORT}\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"
    f"Sec-WebSocket-Key: MDAwMDAwMDAwMDAwMDAwMA==\r\nSec-WebSocket-Version: 13\r\n\r\n".encode()
)
head = b""
while b"\r\n\r\n" not in head:
    chunk = sock.recv(1)
    if not chunk:
        break
    head += chunk
if b" 101 " not in head.split(b"\r\n", 1)[0]:
    log("Steam's debugging port refused the connection")
    sys.exit(1)

expression = "SteamClient.User.SignOutAndRestart()"
data = json.dumps({"id": 1, "method": "Runtime.evaluate", "params": {"expression": expression}}).encode()
mask = os.urandom(4)
header = struct.pack("!BB", 0x81, 0x80 | 126) + struct.pack("!H", len(data)) if len(data) >= 126 else struct.pack("!BB", 0x81, 0x80 | len(data))
sock.sendall(header + mask + bytes(b ^ mask[i % 4] for i, b in enumerate(data)))
log("asked Steam to sign out")

seen = len(connection_log())
while time.monotonic() < deadline:
    if re.search(r"^\[[^\]]*\] \[Logged Off,", connection_log()[seen:], re.M):
        log("Steam signed out")
        sys.exit(0)
    time.sleep(0.2)
log("Steam did not tell a logoff in time")
sys.exit(1)
