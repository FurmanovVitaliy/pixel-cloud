# Upgrade and publish

> Purpose: safely build, sign, and roll out updates to VPS services, the session image, `station-node`, and `tv-native`.
> Scope: `deploy/vps/owner/publish.sh` and `station-node` self-update (`station-node/internal/install/update.go`).
> Status: CURRENT
> Verified against: `d394cdd` (2026-12-10)
> Applies to: VPS + station
> Related docs:
>   - `install.md`
>   - `configuration.md`
> Update triggers:
>   - `deploy/vps/owner/publish.sh`
>   - `station-node/internal/install/update.go`

## When to use

Deploying a new commit of control-plane services, frontend, session container image, station binary, or Android TV APK. `publish.sh` builds those on the operator's machine. A GitHub Release does not supply them: the station binary and the TV APK contain the site and the owner key from that build.

## Preconditions

- Clean or intentional working tree on the operator's PC (`publish.sh` tags images with `git rev-parse --short=12 HEAD`).
- Active WireGuard tunnel (`wg0`) and SSH access to `root@<VPS_TUNNEL_ADDR>`.
- Recent `restic` backup (`pixel-cloud-owner backup`).

## Steps

1. **Update control-plane services and frontend:**
   ```bash
   deploy/vps/owner/publish.sh services root@<VPS_TUNNEL_ADDR>
   ```
   Builds `auth`, `hub`, `gateway` images and `frontend`, pushes images through an SSH tunnel to `127.0.0.1:${REGISTRY_PORT}`, and restarts Compose on the new `IMAGE_TAG`.
2. **Update the session container image** (required if `hub.yaml` `mode` changed between `circle` and `steam`, or if `station-node/docker/session/` changed):
   ```bash
   deploy/vps/owner/publish.sh session root@<VPS_TUNNEL_ADDR>
   ```
   Pushes the mode-specific session image pinned by digest so stations pick it up on self-update.
3. **Publish a new `station-node` binary:**
   ```bash
   PIXEL_CLOUD_SITE=https://<DOMAIN> deploy/vps/owner/publish.sh station root@<VPS_TUNNEL_ADDR>
   ```
   Builds and signs the binary with `owner.key` and atomically replaces `.sig` + binary in `/srv/pixel-cloud/station/`. Stations verify the owner signature before applying self-updates (`station-node/internal/install/update.go`).
4. **Publish a new Android TV APK (optional):**
   ```bash
   PIXEL_CLOUD_SITE=https://<DOMAIN> ANDROID_SIGNING_PROPERTIES=<file> \
     deploy/vps/owner/publish.sh tv root@<VPS_TUNNEL_ADDR>
   ```
   When `ANDROID_SIGNING_PROPERTIES` is unset, the script uses `tv-signing.properties` in the owner directory (`make-signing-key.sh` writes it there). The owner panel's Publish button relies on that file.

## Verification

- `docker compose ps` on the VPS shows `auth`, `hub`, `gateway`, `caddy`, `coturn`, `postgres`, `redis-auth`, `redis-hub`, `registry` healthy.
- `auth-migrate` exits `0` before `auth` starts.
- Stations reconnect to `hub` and report the updated version/session image.

## Rollback

- Restore the previous `IMAGE_TAG` in `/opt/pixel-cloud/.env` and run `docker compose up -d` on the VPS.
- Re-publish the previous commit's station binary/APK if a client/station regression occurs.

## Troubleshooting

| Symptom | Cause | Action |
|---|---|---|
| Station rejects binary update | Signature mismatch or stale `.sig` | Re-run `publish.sh station` so `.sig` matches the binary |
| `auth` fails after upgrade | Migration failed or new strict config key missing | Check `docker compose logs auth-migrate auth` and `auth.yaml` |
