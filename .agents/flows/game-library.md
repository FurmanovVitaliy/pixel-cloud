# Game library flow

> Purpose: explain how stations scan games (circle and Steam modes), report catalogs to `hub`, and how `hub` enriches and serves the aggregated library.
> Scope: station scanning, library reporting, IGDB/Steam enrichment, and client queries; play session launch belongs in `play-session.md`.
> Status: CURRENT
> Verified against: `d394cdd` (2026-12-10)
> Primary code paths:
>   - `station-node/internal/domain/library/**`
>   - `services/hub/internal/domain/library/**`
>   - `services/hub/internal/adapters/redis/library.go`
>   - `services/hub/internal/adapters/igdb/**`
>   - `services/hub/internal/adapters/steamstore/**`
> Related docs:
>   - `../services/hub.md`
>   - `../services/station-node.md`
>   - `../services/frontend.md`
> Update triggers:
>   - `services/hub/internal/domain/library/**`
>   - `station-node/internal/domain/library/**`

## Trigger

A station registers with `hub`, runs its periodic rescan (`scanner.rescan_interval`, default `30m`, reported hourly to `hub`), or a Steam-mode player triggers `RefreshSteamLibrary`.

## Participants

| Participant | Role in the flow |
|---|---|
| `station-node` | Scans local catalogs (circle mode) or Steam libraries (steam mode) and reports installed games to `hub` |
| `hub` | Aggregates per-station games in `redis-hub`, enriches cards with IGDB/Steam metadata, and serves `GameLibrary` RPCs |
| `gateway` | Proxies `GameLibrary` HTTP routes (`/games`, `/games/{id}`, Steam refresh) to `hub` |
| `frontend` / `tv-native` | Displays the aggregated game catalog and game detail pages |

## Sequence

```mermaid
sequenceDiagram
  participant S as station-node
  participant H as hub
  participant E as IGDB / Steam Store
  participant R as redis-hub
  participant C as Client (via gateway)
  S->>S: scan catalogs (circle) or steamapps (steam)
  S->>H: gRPC StreamData: library report
  H->>E: fetch metadata, screenshots, artworks, videos (if configured)
  H->>R: store games:<id>:details, genres, trailers, screenshots; library:game:<id>:stations
  C->>H: GamesLibrary / Game (via gateway)
  H->>R: read aggregated game cards
  H-->>C: game list / game details
```

## Success path

1. `station-node` learns the deployment mode (`circle` or `steam`) when it registers with `hub`.
2. In **circle mode**, `station-node` scans `scanner_search.catalogs` for executables/images matching `target_extensions` and `target_names`. In **steam mode**, it scans `scanner_search.steam_libraries`.
3. `station-node` sends the discovered game list to `hub` over `StreamData`.
4. `hub` (`domain/library`) updates the game-to-station mapping in `redis-hub` (`library:game:<id>:stations`, `library:station:<id>:games`) and enriches missing metadata from IGDB (`igdb.id`/`token`) or Steam Store when configured. Artworks that IGDB types as having a logo or other words are left out, and the ones without a type come last ([artworks.go](../../common/utils/clients/igdb/artworks.go)). A game IGDB has no score for takes the critics' score of the store, then the share of positive Steam reviews; one without a PEGI age takes the store's ([fallbacks.go](../../services/hub/internal/adapters/steamstore/fallbacks.go)).
5. Signed-in players query `GamesLibrary` and `Game` via `gateway` (`/games`). In Steam mode, players can also trigger `RefreshSteamLibrary` to sync their owned Steam games.

## Failures and recovery

| Failure | What happens | What the caller sees |
|---|---|---|
| IGDB credentials not configured | `hub` skips IGDB lookup | Games still appear with station-reported names |
| Station goes offline | Station is removed from active availability | Games only on that station are no longer playable until it reconnects |
| Steam Web API / Store error | `RefreshSteamLibrary` or enrichment logs error | Existing cached catalog remains; retry on next refresh |

## Invariants

- `hub`'s game catalog in `redis-hub` is derived from connected stations' reports and enriched metadata; stations remain the source of truth for which games are installed.
- `games:<id>:details` and related keys (`genres`, `trailers`, `screenshots`) and the `library:*` game–station index are indexed cleanly without keyspace scans.

## Code map

- `station-node/internal/domain/library/` — local catalog and Steam library scanner
- `services/hub/internal/domain/library/` — `service.go`, `report.go`, `links.go`, `model.go`
- `services/hub/internal/adapters/redis/library.go` — Redis storage for game details and station links
- `services/hub/internal/adapters/igdb/` and `steamstore/` — metadata enrichment adapters
