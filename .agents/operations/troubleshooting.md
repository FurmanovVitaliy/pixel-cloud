# Troubleshooting

> Purpose: diagnose and resolve common runtime, networking, auth, station, and streaming issues.
> Scope: VPS control plane, WireGuard tunnel, `station-node`, and local development smoke tests.
> Status: CURRENT
> Verified against: `765ef27` (2026-12-08)
> Applies to: VPS + station, development
> Related docs:
>   - `../../scripts/smoke/README.md`
>   - `../../station-node/docs/DEBUG_API.md`
>   - `../architecture/runtime-topology.md`
> Update triggers:
>   - changes to health endpoints, debug API, or smoke scripts

## When to use

A service fails to start, a station cannot connect or launch a game, or WebRTC streaming fails.

## Diagnostic tools

- **Owner panel (`pixel-cloud-owner open`):** inspect station readiness, active sessions, VPS logs, and station failure reports (`ListSessionReports` / `GetSessionReport`).
- **VPS logs:** `docker compose logs <service>` (on the VPS) or `journalctl` for `systemd` units.
- **Station Debug API (`local`/`dev` only):** enable `debug_api.enabled: true` on `127.0.0.1:8080` and inspect `/debug/health`, `/debug/monitoring/current`, `/debug/scanner/games`, `/debug/session/list`, or test playback at `/debug/session/player`.
- **Smoke test:** run `SMOKE_STATION=0 scripts/smoke/smoke.sh all` (control plane) or `scripts/smoke/smoke.sh all` (full GPU play).

## Common symptoms

| Symptom | Cause | Action |
|---|---|---|
| Services down after VPS reboot | LUKS volume `/srv/pixel-cloud` not unlocked | Run `pixel-cloud-owner unlock` |
| `PermissionDenied` on internal gRPC call | Caller SPIFFE cert missing from `callers.go` / `access.go` or wrong cert | Verify `/tls/<service>.pem` URI SAN (`spiffe://pixelcloud/<service>`) and `ca.pem` |
| Station fails to register | WireGuard `wg0` down, firewall blocking `44046`, or station not accepted | Check `wg show`, `nft list ruleset`, and `ListEnrolled` in `pixel-cloud-owner` |
| WebSocket `/play` closes with `4404` | Play session unknown or expired before WS attached | Re-initiate `POST /play` |
| WebSocket `/play` closes with `4503` | Station failed to start container or stream | Check station failure reports in `pixel-cloud-owner` and `docker` / `vaapi` / `uinput` readiness |
| Black screen or no WebRTC connection | Symmetric NAT without TURN, or `turn_secret` mismatch | Verify `coturn` is running on `3478` + `49160–49259/udp` and `ice.turn_secret` matches `turnserver.conf` |
| Browser refuses station WebRTC offer | `StationCert` signature or DTLS fingerprint mismatch | Re-certify station (`CertifyStation`) in `pixel-cloud-owner` |
| `auth` rejects login for an email | `login_limit` triggered (`10` failures in `15m`) | Wait `15m` without failed attempts |
