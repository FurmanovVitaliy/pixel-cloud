# Deploy PixelCloud on a VPS

> Purpose: take a fresh Debian VPS and a home gaming PC to a working PixelCloud in circle mode.
> Scope: the control plane on a VPS (WireGuard, LUKS, Caddy, gateway, auth, hub, TURN, registry)
> and the owner's PC that publishes it; the first account and the first station; the optional
> guest showcase. Not covered:
> all-in-one deployments, a detailed Steam-mode setup, upgrades and backups in depth.
> Status: CURRENT
> Verified against: `d394cdd` (2026-12-10)
> Applies to: a Debian 13 VPS with a public IPv4 address, and a Linux station.
> Primary code paths:
>   - `deploy/vps/**`
>   - `owner/**`
>   - `station-node/internal/install/**`
> Related docs:
>   - [`../../README.md`](../../README.md) — the security notice
>   - [`../../SECURITY.md`](../../SECURITY.md) — the security policy
>   - [`../../deploy/vps/README.md`](../../deploy/vps/README.md) — the short deployment notes
>   - [`../../station-node/README.md`](../../station-node/README.md) — the station
> Update triggers:
>   - `deploy/vps/**`
>   - `owner/**`
>   - `station-node/internal/install/**`

> [!CAUTION]
> The station is not a trusted environment. Run it only on hardware you control. During a session
> it handles the player's data and, in Steam mode, the player's Steam session. Read the
> [security notice](../../README.md#security-notice) before you invite anyone.

## What you get

- The site and the HTTP/WebSocket API behind Caddy on `443/tcp`, the only public HTTP entry point.
- Home stations over a WireGuard tunnel. The tunnel uses `10.0.0.0/24`: the VPS is `10.0.0.1`, the
  owner's PC is `10.0.0.254`, and stations get the addresses between.
- A TURN relay for players who find no direct path to a station.
- Application state, service configuration, player data and Docker's own data on a LUKS volume.
  After every boot the services do not start until the owner unlocks the volume.
- A backup the owner's PC pulls over SSH and encrypts locally with restic. The service keys in
  `config/` are not in that backup.

The firewall opens only these ports:

| Port | Protocol | From | Purpose |
|---|---|---|---|
| `443` | TCP | internet | Caddy: the site and the API |
| `51820` | UDP | internet | WireGuard |
| `3478` | TCP and UDP | internet | TURN |
| `49160–49259` | UDP | internet | TURN relay |
| `44046` | TCP | tunnel | hub for stations |
| `5000` | TCP | tunnel | registry, read-only through Caddy |
| `22` | TCP | tunnel, owner's address only | SSH |
| `DEMO_ICE_MIN_PORT`–`DEMO_ICE_MAX_PORT` | UDP | internet | only with the [guest showcase](#10-optional-the-guest-showcase): its station's WebRTC |

Everything else is closed, including SSH from the public address.

## Before you start

**VPS**

- Debian 13, at least 2 GB of memory and 60 GB of disk. The encrypted volume takes 40 GB by
  default; the database, player data and the session image live in it.
- A public IPv4 address and a provider console. If the tunnel breaks, the console is the way back
  in.
- Root SSH access by key. Passwords stop working during `setup-host.sh`.
- Traffic matters: every station downloads the session image.

**Domain**

- An `A` record for the site's domain pointing at the VPS. Add an `AAAA` record only if IPv6
  really works on the VPS; a broken `AAAA` breaks certificate issuance.
- Port `443` reachable from the internet. Caddy obtains the certificate with TLS-ALPN; port `80`
  is not used.

**Owner's PC**

- Linux, `git`, Go (the version in `go.work`), `make`, Docker usable without `sudo`, Node.js LTS
  with `npm`, `rsync`, `wireguard-tools`, `restic` 0.17 or newer, and an SSH agent.
- A place to keep the owner's directory and the service configs. Losing them loses control of the
  installation.

**Email**

- A [Resend](https://resend.com) account, an API key and a verified sending domain. In
  `environment: prod` auth refuses to start without `mail.resend_api_key`, and `mail.from` must be
  an address at the verified domain.

**Decide**

- The tunnel subnet. The examples use `10.0.0.0/24`; it must not overlap the VPS's network or the
  stations' home networks.
- The site's domain. It is baked into the station binary and the TURN URLs.

## 1. Make the owner's WireGuard key

On the owner's PC:

```sh
umask 077
wg genkey > ~/.config/pixel-cloud-owner-wg.key
wg pubkey < ~/.config/pixel-cloud-owner-wg.key
```

The second command prints the public key. Keep it for step 2; the private key stays on the owner's
PC.

## 2. Prepare the VPS

Put your SSH public key in `/root/.ssh/authorized_keys` first. `setup-host.sh` refuses to run
without it, because it turns password logins off.

Copy the deployment kit from the repository to the VPS:

```sh
scp -r deploy/vps root@<VPS_PUBLIC_IP>:/root/pixel-cloud-kit
ssh root@<VPS_PUBLIC_IP>
```

On the VPS, fill in the settings and run the script:

```sh
cd /root/pixel-cloud-kit
cp pixel-cloud.env.example pixel-cloud.env
nano pixel-cloud.env
./setup-host.sh <OWNER_WG_PUBLIC_KEY>
```

At minimum set `DOMAIN`. Keep `TUNNEL_NET`, `VPS_TUNNEL_ADDR` and `OWNER_TUNNEL_ADDR` at their
defaults unless they clash with an existing network. `VPS_PUBLIC_ADDR` may stay empty: the script
finds the address the VPS reaches the internet from.

The script:

- installs the packages, Docker, `wireguard-tools`, `cryptsetup`, `nftables` and `rsync`;
- writes Docker's data directory to the encrypted volume and stops Docker from starting on the
  plain disk;
- turns off swap and core dumps and keeps the journal in memory;
- generates the VPS's WireGuard key and enables `wg-quick@wg0` with the owner's public key as the
  first peer;
- installs the kit in `/opt/pixel-cloud`, the helper commands in `/usr/local/sbin`, and the config
  templates;
- creates the LUKS volume and formats it. **Choose a passphrase and keep it only with the owner.**
  Without it the data cannot be read by anyone, including you;
- renders `turnserver.conf` and replaces its `CHANGE_ME` with a random secret;
- prepares the firewall but does not enable it yet.

The last line prints the VPS's WireGuard public key. Save it for step 4.

`setup-host.sh` is safe to run again. It rewrites its own files, keeps the published image tag,
and does not recreate an existing LUKS volume.

## 3. Bring up the tunnel and close the VPS

On the owner's PC, create `/etc/wireguard/pc-owner.conf` (keep the interface name at 15 characters or fewer — Linux rejects longer names):

```ini
[Interface]
Address = 10.0.0.254/24
PrivateKey = <contents of ~/.config/pixel-cloud-owner-wg.key>

[Peer]
PublicKey = <VPS_WG_PUBLIC_KEY from step 2>
Endpoint = <VPS_PUBLIC_IP>:51820
AllowedIPs = 10.0.0.1/32
PersistentKeepalive = 25
```

```sh
sudo wg-quick up pc-owner
sudo systemctl enable wg-quick@pc-owner
ssh root@10.0.0.1
```

Run the firewall command **from that SSH session**, which came through the tunnel:

```sh
pixel-cloud-close
```

It refuses to run if the session did not come from `10.0.0.254`, so it cannot lock you out by
mistake. After it succeeds, SSH to the public address is closed; keep the provider console
available.

## 4. Create the owner's directory and publish the first session image

On the VPS, open the encrypted volume and start the registry:

```sh
pixel-cloud-unlock
```

Enter the LUKS passphrase. Before the first publish only the registry starts (`IMAGE_TAG` is `unset`).

On the owner's PC, generate the protobuf code (a fresh clone does not carry it) and build the
owner binary:

```sh
make install-deps generate-proto
go build -o ~/.config/pixel-cloud-owner/pixel-cloud-owner ./owner/cmd/pixel-cloud-owner
```

Create the owner's directory. The first image is not published yet, so pass a placeholder digest;
the panel replaces it with the real image in this step, before any station is accepted:

```sh
~/.config/pixel-cloud-owner/pixel-cloud-owner owner-init \
  -endpoint <VPS_PUBLIC_IP>:51820 \
  -server-key <VPS_WG_PUBLIC_KEY> \
  -network 10.0.0.1/24 \
  -image 10.0.0.1:5000/pixel-cloud/session@sha256:0000000000000000000000000000000000000000000000000000000000000000
```

`owner-init` prints the owner's address in the tunnel; it must be `10.0.0.254`. It creates, under
`~/.config/pixel-cloud-owner`:

| File | What it is |
|---|---|
| `owner.key`, `owner.pub` | the owner's Ed25519 signing key |
| `ca.pem`, `ca.key` | the owner's CA; `ca.key` stays on this PC |
| `auth.*`, `hub.*`, `gateway.*` | the services' certificates; Caddy uses the hub's for the registry |
| `registry.json` | the tunnel, the hub's port and the pinned image |
| `panel.pem`, `panel.key` | the owner panel's client certificate, made on first use |

Back up this directory offline, separately from the VPS. Without `owner.key` no station can be
issued; without `ca.key` the service certificates cannot be reissued.

Start the panel (or install it as a persistent user service with `install-service`, then open it via `pixel-cloud-owner open`):

```sh
~/.config/pixel-cloud-owner/pixel-cloud-owner
```

It prints a one-time link for `127.0.0.1`; open it. On Settings set:

- **VPS**: `root@10.0.0.1`
- **Repository**: the absolute path of this checkout
- **Site**: `https://<DOMAIN>`

The SSH key must be in the agent the panel uses. Then open Publish and choose **Publish the session
image**. The panel runs `publish.sh session`, which builds the image for the hub's `mode:`, pushes
it through the SSH tunnel, signs its digest and records the image in the owner's register. Wait for
the job to finish, then check:

```sh
grep '"image"' ~/.config/pixel-cloud-owner/registry.json
```

The value must be the real `…@sha256:…`, not the placeholder: a station accepted before this check
would receive the placeholder image. `publish.sh session` alone puts the image and its signature on
the VPS but does not update `registry.json`; the panel records it for the account page, so publish
session images from the panel.

Build the signed station binary with the site's address:

```sh
PIXEL_CLOUD_SITE=https://<DOMAIN> deploy/vps/owner/build.sh
```

The station lands in `~/.config/pixel-cloud-owner/out/pixel-cloud-station-<tag>` with a `.sig`
next to it. The binary embeds the owner's public key and the site URL; the station verifies the
signature on update.

## 5. Copy the certificates and fill the configuration

Copy only the service certificates to the VPS. Never copy `ca.key`, `owner.key` or `panel.key`.

```sh
cd ~/.config/pixel-cloud-owner
scp ca.pem auth.pem auth.key hub.pem hub.key gateway.pem gateway.key \
  root@10.0.0.1:/srv/pixel-cloud/tls/
ssh root@10.0.0.1 'chown 10001:10001 /srv/pixel-cloud/tls/* && chmod 600 /srv/pixel-cloud/tls/*'
```

The services run as uid `10001` and read the directory mounted read-only. Caddy runs as root and
uses `hub.pem`/`hub.key` for the registry. If an older owner's directory lacks `auth.*` or
`gateway.*`, reissue them with `pixel-cloud-owner service-certs`.

Now fill every value in `/srv/pixel-cloud/config/`. The files are on the encrypted volume.

| File | What to set |
|---|---|
| `auth.yaml` | `app.secret`; `postgres.password` (auth's own role); `redis.password`; `email.hmac_key`; `email.enc_key`; `mail.resend_api_key`; `mail.from` |
| `hub.yaml` | `redis.password`; `ice.turn_secret`; optionally `igdb.id` and `igdb.token` |
| `redis-auth.conf` | the password in `user auth on >…` — the same as `auth.yaml` `redis.password` |
| `redis-hub.conf` | the password in `user hub on >…` — the same as `hub.yaml` `redis.password` |
| `postgres-password` | a new file with the PostgreSQL administrator's password |
| `turnserver.conf` | already filled by `setup-host.sh`; read `static-auth-secret` from it |

Generate the secrets on the VPS:

```sh
openssl rand -base64 48   # auth.yaml app.secret
openssl rand -base64 32   # each of the others
openssl rand -base64 32 > /srv/pixel-cloud/config/postgres-password
chmod 600 /srv/pixel-cloud/config/postgres-password
```

Rules that are easy to get wrong:

- `postgres-password` is the administrator's password. `auth.yaml` `postgres.password` is auth's
  own role, a different value. `auth-migrate` creates or updates that role on every start.
- Each Redis password appears twice: in the service's YAML and in its Redis ACL file. The pair
  must match.
- `email.hmac_key` and `email.enc_key`: 32 bytes each; losing `hmac_key` locks every login.
- `ice.turn_secret` in `hub.yaml` must equal `static-auth-secret` in `turnserver.conf`.
- `mail.resend_api_key` is required in production; `mail.from` must be at its verified domain.
- `hub.yaml` ships `mode: circle`. For Steam mode, change it to `steam`, set
  `steam.web_api_key` in `hub.yaml`, enable `providers.steam` (`return_to`, `realm`, `web_api_key`)
  in `auth.yaml`, and publish the session image again from the panel (step 4). Do not mix modes.

Check that no value is left unfilled:

```sh
grep -RIn "CHANGE_ME" /srv/pixel-cloud/config | grep -vE ':[0-9]+:[[:space:]]*#'
```

The command prints nothing when every value is set.

Keep a copy of the whole config directory on the owner's PC, apart from the VPS backups. It
contains the email keys and the TURN secret; protect it like the owner's directory.

## 6. Publish the services

DNS must already point at the VPS. On the owner's PC:

```sh
deploy/vps/owner/publish.sh services root@10.0.0.1
```

The script builds and pushes the auth, hub, gateway and demo images (compose runs demo only
with the guest showcase on, step 10), builds the frontend with the
owner's public key into `/srv/pixel-cloud/frontend`, writes the new `IMAGE_TAG` and runs
`pixel-cloud-unlock`.

Verify:

```sh
ssh root@10.0.0.1 'docker compose --project-directory /opt/pixel-cloud ps -a'
```

`postgres`, `redis-auth`, `redis-hub`, `auth`, `hub`, `gateway`, `registry`, `coturn` and `caddy`
must be `running`; `auth-migrate` must have exited with status 0. Open `https://<DOMAIN>`: the
login page must appear over a valid certificate.

If Caddy cannot get a certificate, it logs the ACME error:

```sh
ssh root@10.0.0.1 'docker compose --project-directory /opt/pixel-cloud logs caddy'
```

## 7. Create the first account

The first account is an administrator. On the VPS:

```sh
ssh root@10.0.0.1
cd /opt/pixel-cloud
docker compose exec auth /app/invite -admin
```

The command prints a one-time code and its expiry. Open the site, register with that code, and
confirm the email. If the email does not arrive, check the auth log:

```sh
docker compose logs auth
```

In production the email is sent through Resend; the code is not written to the log. Fix
`mail.resend_api_key` and `mail.from` before trying again.

After the first account exists, create further invites from the account page, and manage roles and
deletions in the owner panel's Users page.

## 8. Add a station

Publish the station binary (it is also built in step 4, but this puts it on the site):

```sh
PIXEL_CLOUD_SITE=https://<DOMAIN> deploy/vps/owner/publish.sh station root@10.0.0.1
```

On the gaming PC:

1. Sign in to the site and open the account page.
2. Choose **Get the station** and copy the install code.
3. Download the binary, then run:

   ```sh
   chmod +x pixel-cloud-station
   sudo ./pixel-cloud-station install -code <INSTALL_CODE>
   ```

The installer asks for the game folders, the maximum sessions and the players' data directory,
then enrolls the station over HTTPS and waits.

In the owner panel, open the stations page and accept the station. The panel adds its WireGuard
peer on the VPS and certifies its identity key; it must already be configured (step 4).

Verify on the VPS:

```sh
wg show wg0
```

The owner's peer and the station's peer must show a recent handshake. In the panel the station
must come online and report its game library.

The station's tunnel routes only `10.0.0.1/32`; it does not send the station's other traffic
through the VPS. A station behind NAT or CGNAT still connects outbound on `51820/udp`.

## 9. Backups and routine operation

**After every VPS reboot** the services stay down until the encrypted volume is open. Use the
owner panel's VPS page or, from the owner's PC:

```sh
~/.config/pixel-cloud-owner/pixel-cloud-owner unlock
```

The command asks for the LUKS passphrase over the tunnel and never stores it.

**Backups.** In the owner panel:

1. Set the restic repository and a restic password on Settings.
2. On Backup, choose **Make the restic repository**.
3. Choose **Put the backup key on the VPS**. The key is restricted to `pixel-cloud-backup`.
4. Choose **Run the backup daily** to install the user timer, then **Back up now**.

The VPS sends a tar of the auth database, the players' saves and the hub's Redis; the owner's PC
pulls it over SSH and restic encrypts it locally. The service configuration and its keys are not
in the backup, so keep the separate config copy from step 5.

`pixel-cloud-prune.timer` runs weekly on the VPS and removes old image tags. Do not run
`registry garbage-collect --delete-untagged`: the registry version used here deletes the nested
manifests of an image index and the image stops pulling.

**Configuration changes.** Edit the files on the VPS, then restart the affected service:

```sh
ssh root@10.0.0.1 'docker compose --project-directory /opt/pixel-cloud restart auth'
```

A change to `mode:` in `hub.yaml` also needs a new session image (step 4) and a restart of `hub`.

## 10. Optional: the guest showcase

The guest showcase lets a visitor without an account play one game (Freedoom with Chocolate Doom)
for a few minutes. It is a service of its own, `demo`, with a station of its own on the VPS that
encodes on its CPU. The showcase's station connects to the `demo` service on loopback, never to
the hub: the players' system (auth, the hub, the home stations, the players' data) knows nothing
of it. It is off unless you turn it on.

What a visitor gets and does not get:

- One game on one station, one visitor at a time; nothing of the players' library.
- No account, no saves, no Steam, no relay: the page gets public STUN servers only, so the
  station's WebRTC ports must be open from the internet.
- Limits from `/srv/pixel-cloud/config/demo.yaml`: a session lasts at most
  `limits.session_duration` (5 minutes), ends `limits.disconnect_timeout` (15 s) after the visitor
  leaves, and one address starts at most `limits.plays_per_minute` (5) sessions a minute.
- The page does not check a `StationCert`: the showcase's station has none, and it runs on the VPS,
  which a visitor already trusts with the page itself. See
  [the security model](../../.agents/architecture/security.md#guest-showcase).

1. Turn the showcase on in `deploy/vps/pixel-cloud.env` on the VPS: the compose profile and 20 UDP
   ports for the station's WebRTC. Run `setup-host.sh` again: it opens the ports in nftables,
   outside the tunnel only, and puts the showcase's templates in `/opt/pixel-cloud/templates`.

   ```sh
   COMPOSE_PROFILES=demo
   DEMO_ICE_MIN_PORT=47000
   DEMO_ICE_MAX_PORT=47019
   ```

   Open the same range at the provider's firewall.

2. Publish the services (step 6) if the VPS runs images from before the showcase: the `demo`
   image comes with them.

3. Publish the showcase's station from the owner's PC:

   ```sh
   PIXEL_CLOUD_SITE=https://<DOMAIN> deploy/vps/owner/publish.sh demo root@10.0.0.1
   ```

   It builds the station and the `session-demo` image, pushes the image to the VPS's registry and
   runs `pixel-cloud-demo-station` there. That makes the showcase's own TLS certificate
   (`/srv/pixel-cloud/demo/station.pem`, trusted by its station alone), installs
   `/srv/pixel-cloud/config/demo.yaml` once, starts the `demo` service, installs the station under
   `/srv/pixel-cloud/demo-station` and starts `pixel-cloud-station-demo.service`. Both configs are
   written once and keep your edits; each publish changes only the station's `image:` line.

4. Open `https://<DOMAIN>/demo` in a private window: the `Demo` tab shows the one game. The tab
   shows only while the `demo` service answers with a game.

`pixel-cloud-unlock` starts the `demo` service (with the profile) and the showcase's station after
a reboot. To turn the showcase off, run `pixel-cloud-demo-station --remove` on the VPS, then take
`demo` out of `COMPOSE_PROFILES` and run `setup-host.sh` again.

## Verification

- `https://<DOMAIN>` opens the login page with a valid certificate.
- `docker compose ps -a` shows every long-running service `running` and `auth-migrate` exited 0.
- `grep -RIn "CHANGE_ME" /srv/pixel-cloud/config` finds no values.
- `nft list ruleset` on the VPS shows only the ports in [What you get](#what-you-get).
- The owner panel accepts a station; `wg show wg0` shows its handshake and its library appears.
- A browser starts a game and receives video; input reaches the game.
- The panel's Backup page shows a snapshot newer than a day.

## Troubleshooting

| Symptom | Cause | Action |
|---|---|---|
| `setup-host.sh` stops asking for the owner's SSH key | `/root/.ssh/authorized_keys` is empty | Add your public key and run it again. |
| `setup-host.sh` cannot find the public address | The VPS has no default route the script can read | Set `VPS_PUBLIC_ADDR` in `pixel-cloud.env`. |
| `publish.sh session` says `the VPS named a bad mode` | `hub.yaml` has no `mode:` line | Add `mode: circle` (or `steam`), then retry. |
| Caddy cannot issue a certificate | DNS does not point at the VPS, `443` is blocked, or a broken `AAAA` record exists | Fix DNS and the provider firewall; read the Caddy log. |
| auth restarts with `CHANGE_ME` or `mail.resend_api_key is empty` | A template value or the mail key is missing | Fill step 5, including `mail.from`, and restart auth. |
| auth cannot connect to PostgreSQL | `postgres-password` and `auth.yaml` `postgres.password` are confused or the role was not created | Check `auth-migrate` logs; the administrator's password is the file, auth's own is in `auth.yaml`. |
| hub restarts with a Redis authentication error | The password in `hub.yaml` and `redis-hub.conf` differs | Make the pair match and restart `redis-hub` and `hub`. |
| The panel's Publish session job fails at `ssh` | The SSH key is not in the agent, or the host key is unknown | Run `ssh root@10.0.0.1` once and load the key into the agent. |
| A station waits forever after `install` | The owner has not accepted it, or the panel cannot reach the VPS | Accept it in the panel; check the panel's VPS setting and `ssh root@10.0.0.1`. |
| An accepted station stays offline | WireGuard does not handshake | Check `wg show` on the VPS, UDP `51820` at the provider, and the endpoint the station received. |
| Players cannot connect, but the site works | TURN ports are closed | Open `3478/tcp`, `3478/udp` and `49160–49259/udp`; check `nft list ruleset`. |
| The site is down after a reboot | The LUKS volume is locked | Run `pixel-cloud-unlock` or use the panel's VPS page. |
| SSH to `10.0.0.1` stops working after installing a station on the owner's PC | The station's tunnel and the owner's tunnel both claim `10.0.0.1/32`; the firewall accepts SSH only from `10.0.0.254` | Use a different PC for the station, or put `Table = 100` with `PostUp = ip rule add uidrange <OWNER_UID>-<OWNER_UID> lookup 100 priority 1000` (and matching `PostDown`) in `pc-owner.conf` so owner/SSH traffic routes through `10.0.0.254` while `pixel-cloud-station` and `dockerd` use the station tunnel. |
| Browser warns `The keys of your account changed in a way this browser cannot check` | The browser still has pinned keys from an earlier installation on the same domain | Clear site data (`localStorage` and `IndexedDB`) for the site and reload. |
| After a Redis restart, players who set up their keys earlier get that warning in every browser; the Redis log shows `CRITICAL ... ACLs rules changed between the moment the transaction was accumulated and the EXEC call` | A `redis-auth.conf` or `redis-hub.conf` from an older kit has a bare `user default off`. Redis replays the append-only file as the default user, and drops every transaction that user may not run. `setup-host.sh` never overwrites a config that already exists | In both files, change the line to `user default off ~* &* +@all -@dangerous`, then restart `redis-auth`, `redis-hub`, `auth` and `hub`. The dropped writes are still in the append-only file and come back on that restart, unless Redis has rewritten the file since. |
| `pixel-cloud-demo-station` says `set COMPOSE_PROFILES=demo` | The showcase is not turned on in `pixel-cloud.env` | Do step 10.1, then publish the station again. |
| `docker compose up -d demo` fails with `manifest unknown` | The VPS runs images from before the showcase | Publish the services (step 6), then the station again. |
| A visitor gets `Someone is playing the demo right now` | One visitor holds the only slot | It frees within `limits.disconnect_timeout` of the visitor leaving, or at `limits.session_duration`. |
| The `Demo` tab does not show | The `demo` service is down, or its station has not reported its game | `docker compose --project-directory /opt/pixel-cloud logs demo`; `systemctl status pixel-cloud-station-demo`. |
| A visitor's page connects but shows no picture | The station's WebRTC ports are closed | Open `DEMO_ICE_MIN_PORT`–`DEMO_ICE_MAX_PORT` UDP at the provider; check `nft list ruleset`. |
| Owner panel shows `blob unknown` / `manifest unknown` errors on `registry` | `docker push` checks whether layers and manifests exist before uploading to a fresh registry (`404` logged as `level=error`) | Ignore: normal behavior on the first push. |

## Rollback

Images are tagged with the commit's short hash. `pixel-cloud-prune` keeps the two newest tags plus
the tag the services run. To return to the previous services, set `IMAGE_TAG` in
`/opt/pixel-cloud/.env` to the earlier tag and run `pixel-cloud-unlock`. The frontend is replaced
in place and has no previous copy on the VPS; rebuild it from the earlier commit.

A rollback across a database migration is not safe: the old binary may not understand the newer
schema. Take a backup before an upgrade and treat schema changes as one-way. The LUKS volume, the
registry and the players' data are not rolled back by an image tag change.

## Known limitations

Verified end to end on Debian 13 VPS + Linux station in Steam mode (TLS issuance, Resend email, owner panel, restic backup, station enrollment, and 1440p WebRTC gameplay). Not yet tested in isolation or outside scope:

- the TURN relay from a restrictive NAT network and an explicit VPS reboot + unlock cycle;
- all-in-one deployment (see [self-hosted.md](self-hosted.md)), upgrades, and TV release signing.

## Next steps

- Read [`../../SECURITY.md`](../../SECURITY.md) and the
  [security notice](../../README.md#security-notice).
- Station details: [`../../station-node/README.md`](../../station-node/README.md).
- Short deployment notes: [`../../deploy/vps/README.md`](../../deploy/vps/README.md).
- The documentation map: [`../README.md`](../README.md).
