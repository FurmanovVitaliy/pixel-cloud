# Add a station driver

> Purpose: show contributors how to implement and register a new sandbox, media, or input driver in `station-node`.
> Scope: `station-node/internal/drivers/` and `station-node/internal/app/drivers.go`.
> Status: CURRENT
> Verified against: `d394cdd` (2026-12-10)
> Applies to: development
> Related docs:
>   - `../services/station-node.md`
>   - `../operations/configuration.md`

## What you need

- Go `1.27.5` and Docker (for running `scripts/test-go.sh station-node`).
- Familiarity with `station-node/internal/app/drivers.go` and `station-node/internal/domain/sessions/`.

## Driver axes

`station-node` separates platform dependencies into three axes in `station-node/internal/app/drivers.go`:

1. **Sandbox (`sandboxDriver`):** implements `sessions.ContainerRunner` and `Probe(ctx context.Context) error` (currently `docker`).
2. **Media (`mediaDriver`):** provides `cardNode(renderNode string) (string, error)` and `probe(renderNode string) error` (currently `vaapi` and `software`).
3. **Input (`inputDriver`):** provides `probe() error` and `steam() sessions.SteamInput` (currently `uinput`).

## Steps

1. **Create the driver package** under `station-node/internal/drivers/<axis>/<name>/` (e.g. `media/nvenc/` or `sandbox/<name>/`) implementing the axis interface and a fast `Probe` check (bounded by `probeTimeout`, `5s`).
2. **Register the driver** in the corresponding map in `station-node/internal/app/drivers.go`:
   - `sandboxDrivers()`
   - `mediaDrivers()`
   - `inputDrivers()`
3. **Update configuration** (`station-node/internal/config/` and `station-node/config/local.example.yaml`) if the new driver requires additional settings under `session.drivers`.
4. **Add unit tests** covering both the driver package and `station-node/internal/app/drivers_test.go`.

## Verification

```bash
scripts/test-go.sh station-node
scripts/ci.sh go-lint go-dead
```

Ensure `deadcode` reports zero unreachable code and `scripts/coverage.txt` floors pass.

## Next steps

- Document any new hardware/platform support or limitations in [`../../docs/known-limitations.md`](../../docs/known-limitations.md) and [`../services/station-node.md`](../services/station-node.md).
