# ADR-0008: The shader cache belongs to the station, not the player

- Status: accepted
- Date: 2026-12-11
- Related: [`../services/station-node.md`](../services/station-node.md), [`../architecture/security.md`](../architecture/security.md), [`ADR-0005-player-data-ephemeral-sealing.md`](ADR-0005-player-data-ephemeral-sealing.md)
- Supersedes: none

## Context

A large game compiles thousands of shaders before it plays; on a Direct3D 12 title this took about
20 minutes of every CPU core. Each compiled shader is cached, but every cache was lost with the
session:

- Mesa's cache lives in the player's `~/.cache`, which player data leaves out.
- vkd3d-proton, which translates Direct3D 12 to Vulkan, caches next to the game's executable, in
  the game's folder; in a session that folder is an overlay whose writable layer is discarded.

What is compiled depends on the station's GPU and on the Mesa of the session image, not on the
player, so a per-player cache would compile the same code once per player.

## Decision

Keep one shader cache per station, shared by all its sessions:

- `station-node` mounts its `shader-cache/` directory (next to `users_dir`) read-write in every
  session at `~/.cache/pixel-cloud-shaders`, inside the home the Steam Linux Runtime shares with
  the game and outside player data.
- Mesa is pointed at it with `MESA_SHADER_CACHE_DIR`, capped at 10 GB with
  `MESA_SHADER_CACHE_MAX_SIZE`.
- In `steam` mode vkd3d-proton is pointed at `vkd3d/<steam app id>` in it with
  `VKD3D_SHADER_CACHE_PATH`: vkd3d-proton keeps one file in the folder it is given, so each game
  gets its own folder.
- Mesa and vkd3d-proton handle concurrent writers themselves; a cache made by another driver or
  vkd3d-proton build is rejected and rebuilt.

## Consequences

- A game compiles its shaders on its first run on a station; later runs of any player reuse
  them. With the Mesa cache alone the Direct3D 12 title above went from about 20 minutes to about
  3.5 minutes, and with vkd3d-proton's cache as well to about 45 seconds.
- The cache is the one directory sessions of different players write in common. Code that runs
  in one session can leave compiled shader code that a later session's game loads; see
  [`../architecture/security.md`](../architecture/security.md).
- The cache never leaves the station and is not part of player data or backups.
- Updating Mesa in the session image, or vkd3d-proton in Proton, invalidates it once.

## Alternatives considered

- **A cache per player, archived with their data:** hundreds of megabytes per archive, and every
  player compiles every game again. It remains the fallback if the shared cache's risk has to be
  closed.
- **Keeping the overlay layer of the game's folder:** Steam and the game write many other files
  there, which would then outlive the session.

## Public/private note

This is a distilled public record for contributors. It is not a copy of the private ADR log.
Do not include internal hostnames, customer data, private plans or links to private notes.
