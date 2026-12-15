# ADR-0002: Station initiates WebRTC with owner-signed DTLS fingerprint

- Status: accepted
- Date: 2026-12-08
- Related: [`../flows/webrtc-signaling.md`](../flows/webrtc-signaling.md), [`../architecture/security.md`](../architecture/security.md)
- Supersedes: none

## Context

Players connect to stations from browsers and Android TVs behind varied NATs, and the signaling path passes through the VPS (`gateway` and `hub`). The client needs cryptographic assurance that the WebRTC peer it connects to is the exact station approved by the owner, not a peer substituted by a compromised VPS.

## Decision

`station-node` initiates the WebRTC peer connection (creates the SDP offer) using a persistent DTLS certificate whose fingerprint is bound into the owner-signed `StationCert` (`common/trust/trust.go`). The client verifies `StationCert` against the owner's public key and checks that the SDP offer's DTLS fingerprint matches before answering.

## Consequences

- A compromised VPS cannot MITM or redirect a WebRTC session to an unapproved peer without failing client verification.
- Station enrollment and re-certification must include the station's persistent DTLS fingerprint.

## Alternatives considered

- **Browser-initiated offers with ephemeral DTLS certificates:** rejected because the client cannot verify an ephemeral fingerprint against an offline owner signature.

## Public/private note

This is a distilled public record for contributors. It is not a copy of the private ADR log.
Do not include internal hostnames, customer data, private plans or links to private notes.
