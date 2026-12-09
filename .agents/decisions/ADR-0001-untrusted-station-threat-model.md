# ADR-0001: Untrusted station threat model and owner trust root

- Status: accepted
- Date: 2026-12-08
- Related: [`../../SECURITY.md`](../../SECURITY.md), [`../architecture/security.md`](../architecture/security.md)
- Supersedes: none

## Context

A PixelCloud station runs the game binary, captures video/audio, handles player input, and temporarily holds player save files (and in Steam mode, a Steam session) during gameplay. At the same time, the control-plane VPS is internet-facing and may be compromised, while stations are gaming PCs outside the VPS.

## Decision

Treat the **owner's PC** as the only trusted root (`owner.key`, `ca.key`), and treat **both the VPS and stations as untrusted**:

- Stations are never trusted to protect a player from the station's own operator; running a station on rented or third-party hardware is explicitly unsupported.
- Player save archives are sealed (`PCA1`) with device-wrapped keys so the VPS cannot read save contents at rest.
- Each station's identity (`StationCert`) and update binaries are signed by `owner.key` so a compromised VPS cannot substitute a rogue station or malicious binary.

## Consequences

- Contributors and operators have clear, explicit boundaries: `owner.key` and `ca.key` never leave the owner's PC, and warnings against untrusted/rented stations are surfaced in the README, security policy, and installer.
- Compromising the VPS does not expose `owner.key`, `ca.key`, or sealed player saves.

## Alternatives considered

- **Storing signing keys or unsealed saves on the VPS:** rejected because root access on a public VPS would compromise all stations and player data.
- **Attempting DRM-style isolation against the station host:** rejected as impossible on a general-purpose Linux PC where the host controls the kernel and GPU.

## Public/private note

This is a distilled public record for contributors. It is not a copy of the private ADR log.
Do not include internal hostnames, customer data, private plans or links to private notes.
