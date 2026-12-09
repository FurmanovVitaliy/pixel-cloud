# Security policy

PixelCloud is pre-release software. This policy explains how to report a vulnerability, what the
project treats as in scope, and which parts of a deployment are the operator's responsibility.

> [!CAUTION]
> **The station is not a trusted environment. Run it only on hardware you control.**
>
> During a session the station handles the player's data and, in Steam mode, the player's Steam
> session. Renting a station or running it on someone else's PC is an unsupported configuration.
>
> **Steam mode** is optional and off by default. The operator is responsible for complying with the
> Steam Subscriber Agreement and the Steam Web API terms of use; every deployment needs its own
> Steam Web API key. Read the full [security notice](README.md#security-notice).

## Supported versions

There are no stable releases yet, and the project does not maintain long-term support branches.
Security fixes land on the default branch. Older commits, forks and modified deployments are not
supported.

The project has no bug bounty and no response-time SLA. Reports are handled on a best-effort basis.

## Reporting a vulnerability

**Do not open a public issue for a suspected vulnerability.**

Use GitHub's private vulnerability reporting: open the repository's **Security** tab and choose
**Report a vulnerability**. If the repository does not show that button, open a minimal issue that
asks the maintainers for a private channel; do not include exploit details, secrets or personal
data in it.

A useful report includes:

- the affected component and the commit or version;
- the deployment mode (`circle` or `steam`) and the relevant configuration, with secrets removed;
- steps to reproduce, or a proof of concept;
- the impact you believe it has;
- any suggested fix or mitigation.

Never include real player data, Steam credentials, LUKS passphrases, owner keys, service secrets or
backup passwords. Redact logs before sending them.

## Scope

### In scope

- The code in this repository: `services/auth`, `services/gateway`, `services/hub`,
  `station-node`, `owner`, `frontend`, `tv-native` and `common/trust`.
- The deployment assets in `deploy/vps`: the firewall, the LUKS setup, the service configuration,
  the Caddy configuration, the TURN configuration and the publish scripts.
- Authentication and authorization: accounts, invitations, sessions, tokens, email confirmation,
  password reset, TV sign-in, and the boundary between players, the owner and stations.
- Station trust: enrollment, owner approval, revocation, the station certificate, and the
  signatures of the station binary and the session image.
- Player data: the confidentiality and integrity of saves, the encryption boundary, and the
  isolation of one player's data from another.
- The game session sandbox: container escape, host device exposure, the virtual gamepad path, and
  the session network.
- The owner panel: local access, its SSH commands, peer management, configuration writes and
  backup path.
- The TURN relay: credential handling, relay to private networks, and quota bypass.
- The default deployment: exposed ports, file permissions, TLS verification, and the owner's key
  separation.
- The browser and TV clients: script injection, cross-site request forgery, token storage, and
  update signature verification.

### Out of scope

- Vulnerabilities in third-party software or services: Docker, Caddy, PostgreSQL, Redis, coturn,
  the host operating system, Steam, Resend, MaxMind, GOG, and the game itself. Report those
  upstream; tell us if our configuration makes them worse.
- Operator mistakes: a weak LUKS passphrase, an exposed SSH port, a missing firewall, an outdated
  host, a shared owner directory, a reused secret, or a station on untrusted hardware.
- Physical access to the VPS, the owner's PC or a station, and a compromised host operating system
  or root on the VPS. These are accepted risks; see the trust model below.
- Game compatibility, DRM, licensing, account sharing and legal issues.
- Volumetric denial of service and attacks on the hosting provider's network.
- Social engineering and spam.

## Trust model

The design assumes that the browser, the VPS, the station and the game do not trust each other. The
owner's PC is the only trusted machine.

| Component | Assumption | What follows |
|---|---|---|
| Player's browser or TV | untrusted input | The server validates requests; TLS; `HttpOnly` and `Secure` cookies; player keys stay in the browser or the Android Keystore. |
| VPS | may be compromised; root on it is an accepted risk | It never holds the owner's signing key or the CA key. Player saves are sealed under the player's device keys once they exist; a player without one uploads a plain copy. LUKS protects data at rest; services use mutual TLS; admin listeners are on loopback. |
| Station | not trusted | It sees the player's data and, in Steam mode, the player's Steam session while a session runs. Run it only on hardware you control. |
| Game session container | not trusted | No capabilities, `no-new-privileges`, its own uid, process and memory limits, and no network in circle mode. Steam mode needs a writable root, its own Docker network and a seccomp profile; AppArmor and system-path confinement are off for it. |
| Owner's PC | trusted | It holds the owner key, the CA key, the service configuration and the backups. Protect it and keep it offline when it is not publishing. |
| Steam, Resend, MaxMind | third parties | The operator holds the accounts and keys and is bound by their terms. |

The station is the endpoint that runs the game and encodes the stream. It necessarily sees the
player's input, the game's output and the player's data while the session runs. The system limits
what a station can do to the control plane and to other players, but it cannot protect a player
from the station's owner. That is why a rented station or someone else's PC is unsupported.

In Steam mode the station also handles the player's Steam session. Enable Steam mode only on a
station you control, use your own Steam Web API key, and do not ask players to sign in to Steam on
a machine you do not trust. Steam mode also relaxes the game sandbox: the game container keeps its
capabilities dropped but loses the read-only root, AppArmor and system-path confinement, because
Steam does not run without them.

## Operator responsibilities

- Protect the owner's directory, `owner.key`, `ca.key`, the service configuration and the restic
  password. Keep an offline copy; losing `email.hmac_key` locks every account out.
- Run stations only on hardware you control. Do not rent them out and do not enable Steam mode on
  a station you do not trust.
- Keep the VPS updated. Leave the firewall closed (`pixel-cloud-close`) and do not expose the
  service, database, Redis, registry or admin ports.
- Use the deployment's own secrets. Do not reuse the template values, and rotate a secret if it
  leaks.
- Keep DNS correct and the site's certificate valid. A stolen domain or a wrong `A` record breaks
  enrollment and can mislead players.
- Configure Resend and the email keys before inviting people. A missing mail key stops auth in
  production; a lost `hmac_key` stops every login.
- Use your own Steam Web API key and follow Valve's terms. Steam mode is off by default.
- Review accounts and invitations. Remove people who should lose access, and revoke or ban a
  station that is lost, sold or no longer trusted.
- Watch the panel's backup warnings. Test a restore before you need it.
- Remember that a compromised VPS can disrupt the service and see metadata. Do not store secrets
  there that the design does not require.

## Security-relevant defaults

- The public surface is `443/tcp`, `51820/udp`, `3478` TCP and UDP, and `49160–49259/udp`. SSH is
  accepted only from the owner's address in the tunnel.
- Application state, configuration, player data and Docker's data live on a LUKS volume. Swap and
  core dumps are off, and the journal is kept in memory.
- The gateway, auth and hub use mutual TLS with certificates from the owner's CA. The auth and hub
  admin listeners are on loopback and accept only the owner's CA.
- The owner panel listens on loopback, checks `Host` and `Origin`, and uses a one-time login link.
- Registration is invite-only by default. Passwords and email codes are stored as bcrypt hashes.
  The gateway limits guesses and writes per client address, and auth limits failed logins per
  email.
- Email confirmation and password reset use short-lived codes with attempt and resend limits. The
  TV sign-in code works for five minutes and only a signed-in account can claim it.
- The site sends HSTS and a restrictive content security policy. Authentication cookies are
  `HttpOnly` and `Secure`; state-changing requests are checked for a same-origin request.
- A station joins only after the owner approves it. Station binaries, session image digests and TV
  APKs are signed by the owner's key, and the station and the TV app verify the signature before
  an update.
- Game sessions run with all capabilities dropped, `no-new-privileges`, their own uid, process and
  memory limits, and no network in circle mode. Steam mode runs the game in its own Docker network
  with a seccomp profile, but with a writable root and without AppArmor or system-path confinement,
  because Steam needs them.
- TURN credentials are derived from a shared secret and last a day. The relay denies private,
  loopback, link-local and the VPS's own addresses, and caps each connection.
- Backups are pulled by the owner's PC and encrypted there with restic. The service configuration
  and its keys are not in the backup.

These defaults are only as good as the deployment. The [VPS deployment guide](docs/deploy/vps.md)
shows the supported configuration.

## Disclosure and credit

Please give the project time to fix a reported issue before publishing it. We will confirm the
report, ask for details when needed, and coordinate a disclosure date. We will credit you in the
advisory if you want credit. Good-faith research that avoids privacy violations, service
disruption and data destruction is welcome.

## Non-security issues

Use the repository's issue tracker for bugs, documentation problems and feature requests. Do not
use it for vulnerabilities.
