#!/usr/bin/env python3
"""Tells where each late frame of a session was late.

  python3 -I timeline.py --since HH:MM [--until HH:MM]   # the live station: its journal and the session's video.log
  python3 -I timeline.py <run dir>                       # a run of monitor.sh: station.log and video-*.log

Three sides write a frame that came later than 1.5 usual intervals after the last one, each with
the frame's RTP timestamp:
  the encoder ("frame late" in video.log): late out of capture, fps, the encoder or the payloader;
  the station ("the station's frame late"): its first packet left late;
  the browser ("the player's frame late"): it came (recv) or showed (show) late.
A frame is put where it was late first: a frame late out of capture is late everywhere after.
The browser sends its lines only while the overlay's stats are open.
"""
import glob
import json
import os
import subprocess
import sys
from collections import Counter, defaultdict

# Where a frame was late first, in the order of its way.
PLACES = [
    ("capture", "capture: the game or gamescope gave it late"),
    ("fps", "the frame rate filter"),
    ("encoded", "the encoder"),
    ("sent", "the payloader"),
    ("station", "between the payloader and the network: rtp-relay.py or the station"),
    ("recv", "the network: it left on time and came late"),
    ("show", "the browser: it came on time and showed late"),
]
# The RTP clock of video runs at 90 kHz: frames of one choke are within this of each other.
NEAR = 90 * 50


def journal_lines(since, until):
    cmd = ["journalctl", "-u", "pixel-cloud-station", "--since", since, "--no-pager", "-o", "cat"]
    if until:
        cmd += ["--until", until]
    return subprocess.run(cmd, capture_output=True, text=True, check=False).stdout.splitlines()


def live_video_logs():
    ids = subprocess.run(["docker", "ps", "-q", "--filter", "name=pixel-cloud-session"],
                         capture_output=True, text=True, check=False).stdout.split()
    out = []
    for c in ids:
        out += subprocess.run(["docker", "exec", c, "cat", "/home/player/logs/video.log"],
                              capture_output=True, text=True, check=False).stdout.splitlines()
    return out


def read(journal, video):
    frames = defaultdict(dict)  # rtp -> {side: line}
    seconds = []
    for line in journal:
        try:
            d = json.loads(line)
        except ValueError:
            continue
        msg = d.get("msg")
        if msg == "the station's frame late":
            frames[d["rtp"]]["station"] = d
        elif msg == "the player's frame late":
            frames[d["rtp"]]["player"] = d
        elif msg == "the station's frames":
            seconds.append(("station", d))
    for line in video:
        # "HH:MM:SS.mmm frame late {...}" (UTC)
        head, _, rest = line.partition(" ")
        if rest.startswith("frame late "):
            d = json.loads(rest[len("frame late "):])
            d["time"] = head
            if d.get("rtp") is not None:
                frames[d["rtp"]]["encoder"] = d
        elif rest.startswith("frames "):
            seconds.append(("encoder", json.loads(rest[len("frames "):])))
    return frames, seconds


def place(sides):
    enc = sides.get("encoder")
    if enc:
        late = [stage for stage, _ in enc["late"]]
        for stage, _ in PLACES[:4]:
            if stage in late:
                return stage
    if "station" in sides:
        return "station"
    player = sides.get("player")
    if player:
        # A frame that came late shows late too; one that came on time and showed late did so here.
        return "recv" if player.get("recv_gap_ms", -1) >= player.get("show_gap_ms", 0) * 0.8 else "show"
    return None


def main():
    args = sys.argv[1:]
    if args and args[0] == "--since":
        since = args[1]
        until = args[3] if len(args) > 3 and args[2] == "--until" else None
        journal, video = journal_lines(since, until), live_video_logs()
    elif args:
        run = args[0]
        journal = open(os.path.join(run, "station.log")).read().splitlines() if os.path.exists(os.path.join(run, "station.log")) else []
        video = []
        for path in sorted(glob.glob(os.path.join(run, "video-*.log"))):
            video += open(path).read().splitlines()
    else:
        print(__doc__)
        return 2

    frames, seconds = read(journal, video)
    # A browser line without an encoder's or station's line of the same timestamp may still be
    # theirs a few ms apart: the browser names the frame it showed, not always the first late.
    by_place = Counter()
    rows = []
    for rtp in sorted(frames):
        sides = frames[rtp]
        where = place(sides)
        by_place[where] += 1
        player = sides.get("player", {})
        station = sides.get("station", {})
        enc = sides.get("encoder", {})
        rows.append((player.get("time", station.get("time", enc.get("time", ""))), rtp, where, enc.get("late"), station.get("gap_ms"),
                     player.get("recv_gap_ms"), player.get("show_gap_ms"), player.get("skipped")))

    print(f"{'time':<12} {'rtp':>11}  {'late first at':<9} encoder | station gap | browser recv / show / skipped")
    for t, rtp, where, enc, st_gap, recv, show, skipped in sorted(rows, key=lambda r: str(r[0])):
        # The journal's time is the station's local time (ISO); the encoder's is UTC, HH:MM:SS.mmm.
        shown = str(t)[11:23] if "T" in str(t) else f"{t}Z"
        print(f"{shown:<12} {rtp:>11}  {str(where):<9} {enc or '-'} | {st_gap if st_gap is not None else '-'} | "
              f"{recv if recv is not None else '-'} / {show if show is not None else '-'} / {skipped if skipped is not None else '-'}")

    print("\nLate frames by where they were late first:")
    for key, text in PLACES:
        if by_place[key]:
            print(f"  {by_place[key]:>5}  {text}")
    if by_place[None]:
        print(f"  {by_place[None]:>5}  unknown")
    enc_seconds = [d for side, d in seconds if side == "encoder"]
    if enc_seconds:
        worst = max(enc_seconds, key=lambda d: (d["capture"]["gap"] or [0, 0, 0])[2])
        print(f"\nEncoder seconds: {len(enc_seconds)}; the most capture interval {worst['capture']['gap']}, encode {worst['encode_ms']}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
