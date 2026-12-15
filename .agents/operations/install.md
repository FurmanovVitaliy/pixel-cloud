# Install and initial setup

> Purpose: provide the operator runbook for initializing the owner root, provisioning the VPS control plane, and installing a station.
> Scope: VPS + home station installation using `deploy/vps/` and `station-node/internal/install/`; detailed step-by-step VPS walkthroughs live in `../../docs/deploy/vps.md`.
> Status: CURRENT
> Verified against: `d394cdd` (2026-12-10)
> Applies to: VPS + station
> Related docs:
>   - `../../docs/deploy/vps.md`
>   - `configuration.md`
>   - `../flows/station-lifecycle.md`
> Update triggers:
>   - `deploy/vps/setup-host.sh`
>   - `deploy/vps/owner/publish.sh`
>   - `station-node/internal/install/**`

## When to use

Setting up a new PixelCloud control plane on a Debian VPS and enrolling a Linux gaming PC as a station.

## Preconditions

- Operator's PC with Go (`1.27.5`), Docker, and `pixel-cloud-owner` built (`deploy/vps/owner/build.sh`).
- Fresh Debian 13 VPS with public IPv4, domain `A`/`AAAA` record pointing to the VPS, and SSH access for initial setup.
- Linux gaming PC with Docker, VA-API GPU (`amd` or `intel`), and `/dev/uinput`.

## Steps

1. **Prepare VPS host:** copy `deploy/vps/pixel-cloud.env.example` to `pixel-cloud.env`, fill in `DOMAIN`, `VPS_PUBLIC_ADDR`, and tunnel settings, and run `deploy/vps/setup-host.sh <OWNER_WG_PUBLIC_KEY>` on the VPS (sets up LUKS `/srv/pixel-cloud`, WireGuard `wg0`, `nftables`, and Docker). The argument is required.
2. **Initialize owner root on the operator's PC** (`-endpoint`, `-server-key` and `-image` are required; see `../../docs/deploy/vps.md` for the placeholder image digest):
   ```bash
   pixel-cloud-owner owner-init \
     -endpoint <VPS_PUBLIC_IP>:51820 \
     -server-key <VPS_WG_PUBLIC_KEY> \
     -image <registry>/pixel-cloud/session@sha256:<digest>
   pixel-cloud-owner service-certs
   ```
   Generates `ca.key`/`ca.pem`, `owner.key`/`owner.pub`, and service mTLS certificates (`gateway`, `auth`, `hub`).
3. **Publish services and session image from the operator's PC:**
   ```bash
   deploy/vps/owner/publish.sh services root@<VPS_TUNNEL_ADDR>
   deploy/vps/owner/publish.sh session  root@<VPS_TUNNEL_ADDR>
   PIXEL_CLOUD_SITE=https://<DOMAIN> deploy/vps/owner/publish.sh station root@<VPS_TUNNEL_ADDR>
   ```
4. **Install `station-node` on the gaming PC:** create an install code from the player's account page, download `pixel-cloud-station` from `/download/`, and run:
   ```bash
   sudo ./pixel-cloud-station install -code <install-code>
   ```
   Approve the pending station in the owner panel (`pixel-cloud-owner open`; the panel calls `AcceptStation`).

## Verification

- `pixel-cloud-owner open` shows services healthy and the new station online.
- A signed-in player sees games from the station in `/library`.

## Rollback

- On a failed station install, ban and then forget the station in the owner panel (the panel calls `BanStation` and `ForgetStation`), or revoke it with the CLI (`pixel-cloud-owner revoke`), and remove its WireGuard/systemd units. CLI subcommands: `owner-init`, `revoke`, `sign`, `service-certs`, `peer-add`, `peer-remove`, `unlock`, `backup`, `backup-timer`, `install-service`, `open`; station approval, ban and forget are panel actions only.
- On the VPS, `deploy/vps/bin/pixel-cloud-close` locks down the firewall.

## Troubleshooting

| Symptom | Cause | Action |
|---|---|---|
| Station stuck waiting for approval | Owner has not accepted the enrollment | Open `pixel-cloud-owner` and approve the pending station |
| Services do not start after VPS reboot | LUKS volume `/srv/pixel-cloud` is locked | Run `pixel-cloud-owner unlock` |
| `auth` refuses to start | `CHANGE_ME` placeholder or missing secret in `auth.yaml` | Replace all `CHANGE_ME` values and re-push config |
