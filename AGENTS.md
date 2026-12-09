# AGENTS.md — start here

> Purpose: the first file every agent reads in this repository. It explains where documentation
> lives, how to read it, and how to update it.
> Scope: the public repository. The private preparation materials are outside the published tree.
> Status: CURRENT (2026-12-08)

PixelCloud is a self-hosted cloud gaming system. The game runs on a gaming PC (the station) and is
streamed to a browser over WebRTC; the control plane runs on a VPS or another always-on machine.

## Start here

1. Read this file.
2. Open [`.agents/README.md`](.agents/README.md) and find the row for your task.
3. Read only the 1–3 documents named there.
4. Read the code paths named in those documents, not the whole repository.
5. If this checkout contains a private `.internal/` directory, read `.internal/AGENTS.md` before
   changing code. It is the preparation protocol and is not part of the public repository.

Do not start by reading the whole documentation tree. Do not use old repository documentation as a
description of the current implementation.

## Documentation map

| Path | Audience | What belongs there |
|---|---|---|
| [`README.md`](README.md) | users, contributors | what the project is and where to start |
| [`docs/`](docs/README.md) | operators, contributors | deployment, operations, development guides |
| [`.agents/README.md`](.agents/README.md) | agents | task → documents → code paths |
| [`.agents/AGENTS.md`](.agents/AGENTS.md) | agents, contributors | full documentation policy |
| `.agents/architecture/` | agents, contributors | system overview, runtime topology, invariants |
| `.agents/services/` | agents, contributors | one document per service |
| `.agents/flows/` | agents, contributors | cross-service sequences and failure modes |
| `.agents/contracts/` | agents, contributors | gRPC, HTTP/WebSocket, persistence |
| `.agents/engineering/` | agents, contributors | latency, streaming, performance, measurements |
| `.agents/operations/` | agents, operators | install, update, configuration, debugging |
| `.agents/extending/` | contributors | new station driver, service feature, protocol change |
| `.agents/decisions/` | contributors | distilled public decision records (ADRs) |
| `.agents/templates/` | everyone | document templates |

## Core rules

- **One fact, one owner.** A fact lives in its canonical document; other documents link to it.
- **Code is the source of truth.** Code, tests and protobuf/HTTP contracts define current behavior.
  Documentation explains verified behavior at a commit. If they disagree, code wins.
- **Public only.** The public tree contains no private notes, ADRs from the private log, known-issue
  registers, plans, journals, internal hostnames, secrets or personal paths.
- **No free-floating notes.** A stable fact goes straight into its public document. A volatile or
  unverified fact goes into a private note with a target document, commit and date. A note without
  a destination is not documentation.
- **Use the template.** Every technical document starts with the metadata block and follows the
  matching template in [`.agents/templates/`](.agents/templates/README.md).
- **Language.** Public documentation (`.agents/`, `docs/`, `README.md`), code, and comments are written in **English**; internal documentation in `.internal/` is written in **Russian**.
- **No unprompted edits to `AGENTS.md`.** Never modify `AGENTS.md` or `.internal/AGENTS.md` automatically or as a side effect of another task — only on explicit request from the owner.
- **Record the impact.** Every code change ends with a `Documentation impact` block in the commit or
  pull request.

## Public and private knowledge

Public documents may contain current behavior, contracts, invariants, configuration keys,
deployment steps, validated measurements and user-facing limitations.

Public documents must not contain ADRs from the private decision log, known-issue registers, plans,
roadmaps, journals, internal hostnames, secrets, tokens, personal paths or customer data.

Public decision records in `.agents/decisions/` are distilled for contributors. They are not copies
of the private ADR log. Private decisions remain private.

## Source of truth

1. Code and tests — current behavior.
2. Protobuf, HTTP/WebSocket and configuration schemas — contracts.
3. Public documentation — verified explanation at a specific commit.
4. Private ADRs and notes — why a decision was made; not a description of current behavior.
5. Old repository documentation — historical input; verify every claim against the current code.

## How to update documentation

1. Find the canonical document in `.agents/README.md` or `docs/README.md`.
2. If the document exists, update it. Do not create a second document about the same fact.
3. If the document does not exist, create it from the matching template.
4. Verify the claims against the current code and record the commit in `Verified against`.
5. Update the map if a document was added, renamed or removed.
6. Add the `Documentation impact` block to the task:

```text
Documentation impact:
- Updated: <paths>
- Not needed: <reason>
- Follow-up: <issue or "none">
```

## Definition of done

- [ ] the metadata block is present and correct;
- [ ] links resolve;
- [ ] the named code paths exist;
- [ ] there are no private notes, secrets, internal addresses or personal paths;
- [ ] behavior is verified against a commit, or the document is marked `PARTIAL` / `DRAFT`;
- [ ] the documentation map is updated;
- [ ] the documentation impact block is recorded;
- [ ] Mermaid diagrams render.

## Templates and decision records

- Templates: [`.agents/templates/README.md`](.agents/templates/README.md)
- Public ADRs: [`.agents/decisions/README.md`](.agents/decisions/README.md)
- Full documentation policy: [`.agents/AGENTS.md`](.agents/AGENTS.md)
