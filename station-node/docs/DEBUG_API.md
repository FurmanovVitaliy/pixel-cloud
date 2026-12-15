# Debug API

A small HTTP API for working on a station without the hub: it lists the library, measures the load,
and creates, streams and stops a play session by hand. The code is `internal/transport/debug`.

## When it runs

- Only with `debug_api.enabled: true` and `environment: local` or `dev`. A station in production
  refuses a config that enables it.
- Only on `127.0.0.1:<debug_api.port>`: it runs sessions without the hub's checks, so no other
  machine reaches it. `debug_api.allowed_ips` narrows the local callers further; empty lets any.

```yaml
debug_api:
  enabled: true
  port: '8080'
  allowed_ips: ['127.0.0.1']
  timeout: 30s
```

`scripts/smoke` uses it to read the station's sessions (`/debug/session/list`).

## Routes

Errors are `{"error": "..."}` with a 4xx or 5xx status; a route answers 405 to another method.
Successes that carry no data of their own are `{"success": true, "message": "...", "data": ...}`.

| Method | Path | What it does |
|---|---|---|
| GET | `/debug/health` | `{"status", "timestamp", "uptime"}` |
| GET | `/debug/monitoring/current` | the current load: `cpu`, `ram`, `gpu`, `network` |
| GET | `/debug/scanner/games` | the library: `{"games": [...], "hash", "count"}` |
| GET | `/debug/scanner/hash` | the library's hash, in `data.hash` |
| POST | `/debug/scanner/trigger` | scans the library again; body `{"force": true}` (any body scans) |
| POST | `/debug/session/create` | creates and starts a session with a clean profile (no player's data, no keys); body `{"session_id", "username", "game_id", "input_vendor"?, "input_product"?}`; answers the session in `data` |
| POST | `/debug/session/stop` | stops a session; body `{"session_id"}` |
| GET | `/debug/session/list` | `{"sessions": [...], "available_slots"}`; a session is `session_id`, `username`, `game_id`, `game_name`, `status`, `container_id`, `video_port`, `audio_port`, `input_device`, `created_at` |
| POST | `/debug/session/stream` | opens the session's WebRTC connection; body `{"session_id"}`; answers `{"offer": {"type", "sdp"}, "candidates": [...]}` once the station has gathered its candidates (at most 6 s) |
| POST | `/debug/session/answer` | gives the station the player's answer; body `{"session_id", "sdp"}` |
| GET | `/debug/session/player` | a page that plays a game in the browser: it picks a game, creates the session, streams it and stops it through the routes above |

`session_id` and `username` follow the hub's rules: `[a-zA-Z0-9_-]{1,64}` and `[a-zA-Z0-9_]{3,50}`.
`game_id` is a game of `/debug/scanner/games`.

## Play a session by hand

Open `http://127.0.0.1:8080/debug/session/player` in a browser on the station, pick a game and
start. The same with curl, up to the WebRTC part:

```bash
api=http://127.0.0.1:8080
game=$(curl -s $api/debug/scanner/games | jq -r '.games[0].id')
curl -s -X POST $api/debug/session/create -d "{\"session_id\":\"s1\",\"username\":\"dev_player\",\"game_id\":\"$game\"}"
curl -s $api/debug/session/list
curl -s -X POST $api/debug/session/stop -d '{"session_id":"s1"}'
```

`station-node/scripts/test_debug_api.sh [url]` calls the read-only routes and the scan.
