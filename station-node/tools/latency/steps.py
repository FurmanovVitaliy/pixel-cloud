#!/usr/bin/env python3
"""A ladder run step by step, and each freeze with what it came from.

  python3 -I steps.py --since HH:MM [--until HH:MM]   # the live station's journal
  python3 -I steps.py <run dir>                       # a run of monitor.sh: station.log

Steps: the seconds of one target bitrate in a row (the browser's "the player's stream", sent
while the overlay's stats are open). For each: what came against the target, losses, the round
trip, the delay, the bad seconds, the queue the frames showed and the regulator's estimate of the
path. With the regulator on, each of its steps is a step here.

A bad second: the frame rate under half of the one asked, a frame shown 200 ms or more after the
last, or a browser's freeze. Bad seconds a second or less apart are one freeze. For each freeze:
  source   the station sent no video while the path was clear: capture, the game or the encoder;
  network  packets were lost or the round trip went over three times its usual;
  and of the station's lines around it: the most it sent, the resends sent, held back
  and missed (gone from the NACK responder's buffer), the oldest packet asked, and how long after
  the first packet the station could not resend, and after the browser's ask, the key frame left.

Browser freezes (its freezeCount) are ours — loss, a queue, a source that stopped — or the
network's: frames sent evenly that came with a gap. Ours a minute is the number to bring down;
the network's is the path's, to compare runs by.
"""
import json
import os
import statistics
import subprocess
import sys
from datetime import datetime

SHOWN_LATE_MS = 200


def journal_lines(since, until):
    cmd = ["journalctl", "-u", "pixel-cloud-station", "--since", since, "--no-pager", "-o", "cat"]
    if until:
        cmd += ["--until", until]
    return subprocess.run(cmd, capture_output=True, text=True, check=False).stdout.splitlines()


FRAMES = "the station's frames"


def read(journal):
    player, station, keys, sent = [], [], [], []
    for line in journal:
        try:
            d = json.loads(line)
        except ValueError:
            continue
        msg = d.get("msg")
        if msg not in ("the player's stream", "the station's video second", "the station's key frame", FRAMES):
            continue
        d["at"] = datetime.fromisoformat(d["time"]).timestamp()
        {"the player's stream": player, "the station's video second": station, "the station's key frame": keys,
         FRAMES: sent}[msg].append(d)
    return player, station, keys, sent


# A browser freeze (freezeCount: a frame shown 150 ms or more late) and where it came from: ours —
# loss, a queue, a source that stopped sending; or the network's — frames sent evenly
# that came with a gap, no loss, no queue (4G delivery gaps).
OURS = ("loss", "queue", "source")


def freeze_kind(d, sent):
    if d["lost"] > 0:
        return "loss"
    if d.get("queue_ms", -1) >= 30:
        return "queue"
    # The station's own frames in this second or the one before: a gap of 200 ms or more is the
    # source's (a loading game, the capture).
    near = [f for f in sent if d["at"] - 2 <= f["at"] <= d["at"]]
    if any((f.get("gap_ms") or [0])[-1] >= 200 for f in near):
        return "source"
    return "network"


def print_browser_freezes(player, sent):
    frozen = [d for d in player if d.get("freezes", 0) > 0]
    if not frozen:
        print("\nbrowser freezes: none")
        return
    kinds = {}
    for d in frozen:
        kinds.setdefault(freeze_kind(d, sent), []).append(d.get("freeze_ms", -1))
    minutes = max(1e-9, (player[-1]["at"] - player[0]["at"]) / 60)
    ours = sum(len(kinds.get(k, [])) for k in OURS)
    print(f"\nbrowser freezes: {len(frozen)} in {minutes:.1f} min — ours {ours} ({ours / minutes:.1f}/min), "
          f"the network's {len(kinds.get('network', []))}")
    for kind in OURS + ("network",):
        ms = sorted(kinds.get(kind, []))
        if ms:
            print(f"  {kind:<8} {len(ms):3d}  median {ms[len(ms) // 2]} ms, most {ms[-1]} ms")


def pct(values, share):
    values = sorted(v for v in values if v is not None and v >= 0)
    if not values:
        return None
    return values[min(len(values) - 1, int(share * len(values)))]


def asked_fps(d):
    rate = str(d.get("frame_rate", ""))
    return int(rate) if rate.isdigit() else 60


def bad(d):
    gaps = d.get("show_gap_ms") or []
    return d["fps"] < asked_fps(d) / 2 or (gaps and gaps[-1] >= SHOWN_LATE_MS) or d.get("freezes", 0) > 0


def steps(player):
    out = []
    for d in player:
        if out and out[-1][0]["target_kbps"] == d["target_kbps"] and d["at"] - out[-1][-1]["at"] < 5:
            out[-1].append(d)
        else:
            out.append([d])
    return out


def freezes(player):
    out = []
    for d in player:
        if not bad(d):
            continue
        if out and d["at"] - out[-1][-1]["at"] <= 2:
            out[-1].append(d)
        else:
            out.append([d])
    return out


def hhmmss(at):
    return datetime.fromtimestamp(at).strftime("%H:%M:%S")


def fmt(v):
    return "-" if v is None else str(v)


def print_steps(player):
    usual_rtt = pct([d["rtt_ms"] for d in player], 0.1) or 0
    print(f"usual round trip (10th percentile): {usual_rtt} ms\n")
    print(f"{'from':<8} {'s':>4} {'target':>6} {'got p50/p95':>12} {'x':>5} {'lost':>5} {'loss%':>6} "
          f"{'rtt p50/p95':>11} {'delay p50/p95':>13} {'fps':>4} {'bad s':>5} {'queue p50/p95':>13} {'estimate':>8}")
    for run in steps(player):
        target = run[0]["target_kbps"]
        got = [d["kbps"] for d in run]
        lost = sum(max(0, d["lost"]) for d in run)
        received = sum(max(0, d.get("received", 0)) for d in run)
        p50 = pct(got, 0.5)
        print(f"{hhmmss(run[0]['at']):<8} {len(run):>4} {target:>6} {fmt(p50):>5}/{fmt(pct(got, 0.95)):<6} "
              f"{(p50 or 0) / target:>5.2f} {lost:>5} {100 * lost / max(1, lost + received):>6.2f} "
              f"{fmt(pct([d['rtt_ms'] for d in run], 0.5)):>5}/{fmt(pct([d['rtt_ms'] for d in run], 0.95)):<5} "
              f"{fmt(pct([d['delay_ms'] for d in run], 0.5)):>6}/{fmt(pct([d['delay_ms'] for d in run], 0.95)):<6} "
              f"{fmt(pct([d['fps'] for d in run], 0.5)):>4} {sum(1 for d in run if bad(d)):>5} "
              f"{fmt(pct([d.get('queue_ms', -1) for d in run], 0.5)):>6}/{fmt(pct([d.get('queue_ms', -1) for d in run], 0.95)):<6} "
              f"{fmt(next((d['estimate_kbps'] for d in reversed(run) if d.get('estimate_kbps', -1) >= 0), None)):>8}")
    return usual_rtt


def print_freezes(player, station, keys, usual_rtt):
    print(f"\n{'from':<8} {'s':>3} {'kind':<7} {'target':>6} {'got before':>10} {'lost':>5} {'rtt max':>7} | station: "
          f"{'most sent':>9} {'resent':>6} {'held':>5} {'missed':>6} {'oldest':>6} | key frame after unanswered / asked")
    kinds = []
    for run in freezes(player):
        start, end = run[0]["at"], run[-1]["at"]
        before = [d["kbps"] for d in player if start - 4 <= d["at"] < start - 1]
        lost = sum(max(0, d["lost"]) for d in run)
        rtt = max(d["rtt_ms"] for d in run)
        around = [s for s in station if start - 3 <= s["at"] <= end + 1]
        sent = [s["video_kbps"] for s in around]
        quiet = any(s["video_kbps"] == 0 for s in around) or any(d["kbps"] == 0 for d in run)
        network = lost > 0 or rtt > 3 * max(usual_rtt, 10)
        # A station that sent nothing on a clear path: what came after is its own burst.
        kind = "source" if quiet and lost == 0 else ("network" if network else "?")
        kinds.append(kind)
        waits = [k for k in keys if start - 3 <= k["at"] <= end + 3]
        wait = ", ".join(f"{k['since_unanswered_ms']}/{k['since_asked_ms']}" for k in waits) or "-"
        print(f"{hhmmss(start):<8} {len(run):>3} {kind:<7} {run[0]['target_kbps']:>6} "
              f"{fmt(round(statistics.median(before)) if before else None):>10} {lost:>5} {rtt:>7} | "
              f"{fmt(max(sent) if sent else None):>18} {sum(s['resent_packets'] for s in around):>6} "
              f"{sum(s['held_packets'] for s in around):>5} "
              f"{fmt(sum(s['nack_missed'] for s in around) if around and 'nack_missed' in around[0] else None):>6} "
              f"{fmt(max((s['nack_oldest_ms'] for s in around if 'nack_oldest_ms' in s), default=None)):>6} | {wait}")
    print(f"\nfreezes: {len(kinds)}; " + ", ".join(f"{k} {kinds.count(k)}" for k in ("network", "source", "?") if kinds.count(k)))


def main():
    args = sys.argv[1:]
    if args and args[0] == "--since":
        until = args[3] if len(args) > 3 and args[2] == "--until" else None
        journal = journal_lines(args[1], until)
    elif args:
        journal = open(os.path.join(args[0], "station.log")).read().splitlines()
    else:
        print(__doc__)
        return 2

    player, station, keys, sent = read(journal)
    if not player:
        print("no browser lines: were the overlay's stats open?")
        return 1
    usual_rtt = print_steps(player)
    print_freezes(player, station, keys, usual_rtt)
    print_browser_freezes(player, sent)
    return 0


if __name__ == "__main__":
    sys.exit(main())
