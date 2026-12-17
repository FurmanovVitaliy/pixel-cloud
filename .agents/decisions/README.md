# Public decision records

> Purpose: keep short, distilled ADRs that explain why PixelCloud is built the way it is.
> Scope: decisions that matter to contributors and operators. Private decisions stay private.
> Status: CURRENT (2026-12-08) — distilled public ADRs.

These are **public distilled records**, not the private ADR log. A public ADR explains the context,
the decision and its consequences without exposing internal plans, hostnames, customer data or
private notes.

## Rules

- One decision per file: `ADR-0001-short-title.md`.
- Copy [`../templates/adr.md`](../templates/adr.md); do not edit the template.
- Status: `proposed`, `accepted`, `rejected` or `superseded by ADR-XXXX`.
- A superseded ADR is not deleted; it points to its replacement.
- Public ADRs are written in English.
- Do not copy private ADRs. Rewrite the reasoning for the public audience and verify it against the
  current code.

## Index

| ADR | Title | Status |
|---|---|---|
| [`ADR-0001`](ADR-0001-untrusted-station-threat-model.md) | Untrusted station threat model and owner trust root | accepted |
| [`ADR-0002`](ADR-0002-station-initiates-webrtc.md) | Station initiates WebRTC with owner-signed DTLS fingerprint | accepted |
| [`ADR-0003`](ADR-0003-spiffe-mtls-caller-allowlists.md) | SPIFFE mTLS and per-method gRPC caller allowlists | accepted |
| [`ADR-0004`](ADR-0004-redis-backed-hub-coordination.md) | Redis-backed hub coordination for multi-instance support | accepted |
| [`ADR-0005`](ADR-0005-player-data-ephemeral-sealing.md) | Player save data lives on a station only while playing | accepted |
| [`ADR-0006`](ADR-0006-single-frame-delay-bitrate-controller.md) | Single frame-delay bitrate controller (latency > quality > fps) | accepted |
| [`ADR-0007`](ADR-0007-steam-mode-operator-responsibility.md) | Steam mode is the operator's responsibility | accepted |
| [`ADR-0008`](ADR-0008-station-wide-shader-cache.md) | The shader cache belongs to the station, not the player | accepted |
| [`ADR-0009`](ADR-0009-station-brake-two-loops.md) | Station brake: a second, emergency loop beside the page's controller | accepted |
