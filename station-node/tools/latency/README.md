# Latency and Freeze Measurement

Run these scripts on the station PC from the repository root. Station journal timestamps use local time; encoder `video.log` timestamps use UTC.

| Script | Purpose |
|---|---|
| `monitor.sh <dir> <seconds> <player-ip>` | Captures ping to player and router, Wi-Fi/socket counters, link speed, `iw event`, and container logs; start before the game (`bash` required) |
| `netem.sh on <profile> <player-ip>` / `off` / `show` | Applies reproducible traffic shaping (`sudo`) toward one player without touching the VPS tunnel |
| `timeline.py --since HH:MM [--until HH:MM]` or `timeline.py <monitor-dir>` | Attributes each late frame to the first stage where it slipped (capture, filter, encoder, station, network, browser) |
| `steps.py --since HH:MM [--until HH:MM]` or `steps.py <monitor-dir>` | Summarizes received vs. target bitrate, loss, RTT, delay, freezes, retransmissions, and keyframe recovery per step |

## Step parameters

Query parameters in the play URL disable the adaptive bitrate regulator: `https://example.com/session/<game-id>?bitrate=8000&fps=60` (start the game normally, append the parameters, and reload). `bitrate` is in kbps (1000–25000); `fps` is `30` or `60`. URL `fps` overrides the UI button; the button switches the frame rate between `auto`, `30` and `60`. The jitter buffer is set by the page and has no switch (the earlier `Responsive`/`Quality` buffer modes are gone).

Run the full ladder with one URL: `?ladder=3000,5000,8000,12000&step=120&fps=60` — the page advances every `step` seconds and stays on the final step.

Reload before each step so it starts a fresh connection, and keep the stats overlay open so the client emits its log lines. Use 3 minutes per step with a consistent scene and camera motion.

## Test sequence

1. **Local baseline (no network)** — browser on the station PC, `netem` off: 60 fps at 5, 12, 20, and 25 Mbps. Any late frames here come from the station or game.
2. **Remote client over 5 GHz Wi-Fi**, `monitor.sh` running, `netem` off: full ladder.
3. **Remote client + `netem` profiles**: `mobile`, `mobile-bad`, `bursts` — full ladder on each.

Ladder (steps for stages 2 and 3):

| Step | Query |
|---|---|
| 1 | `?bitrate=3000&fps=30` |
| 2 | `?bitrate=3000&fps=60` |
| 3 | `?bitrate=5000&fps=30` |
| 4 | `?bitrate=5000&fps=60` |
| 5 | `?bitrate=8000&fps=30` |
| 6 | `?bitrate=8000&fps=60` |
| 7 | `?bitrate=12000&fps=60` |
| 8 | `?bitrate=16000&fps=60` (Wi-Fi without `netem` only) |
| 9 | `?bitrate=20000&fps=60` (Wi-Fi without `netem` only) |
| 10 | `?bitrate=25000&fps=60` (Wi-Fi without `netem` only) |

Record start and end timestamps for each step to pass to `timeline.py --since ... --until ...`.
