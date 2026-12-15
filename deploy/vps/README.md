# VPS deployment template

This directory is a template: the configs, scripts and unit files that set up a VPS (the site,
the hub, the registry, the TURN relay) with home stations connected to it over WireGuard.
Every address, domain and key in it is a placeholder: `example.com`, the public address
`203.0.113.10`, the tunnel `10.0.0.0/24` (VPS `10.0.0.1`, stations `10.0.0.2` and up).
Copy `pixel-cloud.env.example` to `pixel-cloud.env` and fill it in before `setup-host.sh`.

Full instructions: [`docs/deploy/vps.md`](../../docs/deploy/vps.md).

`demo/` is the optional guest showcase: the config of its `demo` service (compose, profile
`demo`) and of its own station on the VPS, which `bin/pixel-cloud-demo-station` installs when
`owner/publish.sh demo` runs; it stays off until `pixel-cloud.env` has `COMPOSE_PROFILES=demo`.
