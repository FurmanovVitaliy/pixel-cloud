# Documentation policy

> Purpose: define the detailed rules for public documentation: where knowledge lives, how to read
> it, how to write it, and how to keep it current.
> Scope: the public repository. Private preparation notes are outside this tree and are never
> published.
> Status: CURRENT (2026-12-08)
> Applies to: code changes, documentation changes, commits and pull requests made with an AI agent.

The short entry point is the root [`AGENTS.md`](../AGENTS.md). This file is the full policy.

## 1. Documentation map

| Path | Audience | What belongs there |
|---|---|---|
| `README.md` | users, contributors | what the project is, how it fits together, where to start |
| `docs/` | operators, contributors | deployment, operations, development guides |
| `.agents/README.md` | agents | task → 1–3 documents → code paths |
| `.agents/architecture/` | agents, contributors | system overview, runtime topology, invariants |
| `.agents/services/` | agents, contributors | one document per service |
| `.agents/flows/` | agents, contributors | cross-service sequences and failure modes |
| `.agents/contracts/` | agents, contributors | gRPC, HTTP/WebSocket, persistence |
| `.agents/engineering/` | agents, contributors | latency, streaming, performance, measurements |
| `.agents/operations/` | agents, operators | install, update, configuration, debugging |
| `.agents/extending/` | contributors | new station driver, service feature, protocol change |
| `.agents/decisions/` | contributors | distilled public decision records (ADRs) |
| `.agents/templates/` | everyone | document templates |
| `SECURITY.md`, `CONTRIBUTING.md` | contributors | security policy and contribution rules |

The live map with statuses is [`README.md`](README.md); the human entry point is
[`docs/README.md`](../docs/README.md).

## 2. Public and private knowledge

Public documentation may contain:

- current behavior, contracts, invariants and configuration keys;
- deployment and operating instructions;
- validated performance numbers with the conditions of the measurement;
- user-facing limitations and security warnings;
- distilled public decision records that explain why a choice was made.

Public documentation must not contain:

- private ADRs, decision logs, plans, roadmaps, journals or task lists;
- known-issue registers (only a short "Known limitations" section);
- internal hostnames, IP addresses, secrets, tokens, personal paths or customer data;
- benchmark journals and raw measurements without a reproducible setup;
- private preparation notes, or links to them;
- copies of old repository documents.

If a fact comes from a private note, rewrite it for the public document and verify it against the
current code. Never copy-paste private text into the public tree.

Public decision records in `.agents/decisions/` are distilled for contributors. They are not copies
of the private ADR log. Private decisions remain private.

## 3. Source of truth

1. Code and tests define current behavior.
2. Protobuf definitions, HTTP/WebSocket contracts and configuration schemas define contracts.
3. Public documentation explains verified behavior at a specific commit.
4. Private ADRs and notes explain why a decision was made; they do not describe current behavior.
5. Old repository documentation is historical input; verify every claim against the current code.
6. If documentation and code disagree, code wins. Mark the document `PARTIAL` or update it.

## 4. Reading protocol

Before changing code:

1. Read the root [`AGENTS.md`](../AGENTS.md).
2. Open [`.agents/README.md`](README.md) and find the row for the task.
3. Read only the 1–3 documents named there.
4. Read the code paths named in those documents.
5. If a document is missing or stale, do not guess: record the gap and update the document.

Do not read the whole documentation tree. Do not use old repository documentation as a description
of the current implementation.

## 5. Writing protocol: every note has a destination

Do not accumulate free-floating notes. Put each fact where it belongs:

| Fact | Destination |
|---|---|
| stable, verified current behavior | the canonical public document |
| volatile, unverified or refactor-specific fact | a private note with a target document, commit and date |
| defect | the private issue register; public only as a short "Known limitations" entry if it affects operators |
| architectural decision | a private ADR; a distilled public record in `.agents/decisions/` if contributors need the reasoning |
| deployment step | `docs/deploy/` or `.agents/operations/` |
| contract change | `.agents/contracts/` and the affected flow/service document |

Rules:

- If a canonical document exists, update it. Do not create a second note about the same fact.
- If the fact is not verified, write `UNKNOWN` and link to the private unknown register. Never invent
  behavior.
- If a note has no target document, it is not documentation yet. Give it a target or delete it.
- Keep volatile notes short: fact, code reference, commit, date, target document.

## 6. Required metadata

Every public technical document starts with the metadata block from the matching template in
[`templates/`](templates/README.md):

```markdown
> Purpose: one sentence — what question this document answers.
> Scope: what is inside and what is explicitly outside.
> Status: CURRENT | PARTIAL | DRAFT
> Verified against: <commit> (YYYY-MM-DD)
> Primary code paths:
>   - path/to/package/**
> Related docs:
>   - ../dir/file.md
> Update triggers:
>   - path/to/package/**
>   - semantic change that requires a review
```

Index files (`README.md`, `.agents/README.md`, `docs/README.md`) are exempt.

Status meanings:

- `CURRENT` — checked against the code at the stated commit; no known gaps.
- `PARTIAL` — correct but incomplete; missing areas are listed at the end.
- `DRAFT` — not yet verified; may contain TODOs. Drafts are not linked from the public index until
  reviewed.

## 7. Templates

Use the template that matches the document:

| Template | Use for |
|---|---|
| [`document.md`](templates/document.md) | general architecture or reference document |
| [`service.md`](templates/service.md) | one service: responsibilities, boundaries, config |
| [`flow.md`](templates/flow.md) | cross-service sequence and failure modes |
| [`contract.md`](templates/contract.md) | gRPC, HTTP/WebSocket, persistence |
| [`runbook.md`](templates/runbook.md) | operator procedure |
| [`guide.md`](templates/guide.md) | deployment or development guide |
| [`adr.md`](templates/adr.md) | distilled public decision record |

Copy the template; do not edit the template in place. Remove unused sections; keep the metadata
block.

## 8. When documentation must change

A code change is not finished until its documentation impact is handled. Add this block to the
commit or pull request description:

```text
Documentation impact:
- Updated: <paths>
- Not needed: <reason>
- Follow-up: <issue or "none">
```

Update the canonical document when:

- behavior, a contract, configuration, deployment or security changes;
- a code path named in `Primary code paths` moves or disappears;
- a known limitation is fixed or discovered;
- a public decision record becomes outdated.

Do not rewrite historical audit snapshots or old decisions.

## 9. Writing style

- English.
- Short sections, tables and Mermaid diagrams for flows.
- One fact, one owner. Link to the canonical document instead of repeating the fact.
- Code references use `path/to/package — file.go — Symbol`; never line numbers in living docs.
- No secrets, internal addresses, personal paths or screenshots with private data.
- Each document is 200–500 lines. Split by responsibility when it grows larger.
- Use relative links inside the repository.

## 10. Context budget

- Public root `AGENTS.md`: at most one page.
- `.agents/README.md`: at most two pages.
- One task should require 1–3 documents, not the whole tree.
- Target for the complete public documentation set: 30–50k tokens.
- If a document exceeds 500 lines, split it by responsibility. Do not add another summary layer.

## 11. Definition of done

A documentation change is done when:

- [ ] the metadata block is present and correct;
- [ ] links resolve;
- [ ] the named code paths exist;
- [ ] there are no private notes, secrets, internal addresses or personal paths;
- [ ] behavior is verified against a commit, or the document is marked `PARTIAL` / `DRAFT`;
- [ ] `.agents/README.md` is updated if a document was added or renamed;
- [ ] the documentation impact block is recorded;
- [ ] Mermaid diagrams render.

## 12. Public decision records

Public ADRs live in [`.agents/decisions/`](decisions/README.md). They are short, distilled records
for contributors and operators. They are not the private decision log.

Rules:

- One decision per file, named `ADR-0001-short-title.md`.
- Use the [ADR template](templates/adr.md).
- Keep it short: context, decision, consequences, alternatives.
- Do not include internal hostnames, customer data, private plans or references to private notes.
- Status is `proposed`, `accepted`, `rejected` or `superseded by ADR-XXXX`.
- A superseded ADR is not deleted; it points to its replacement.

## 13. Old documentation

The old repository documentation is a historical source, not a canonical corpus. It contains
valuable measurements, flows and explanations mixed with outdated implementation details.

Rules:

- Do not copy old documents into this repository.
- Use them as input; verify every claim against the current code.
- Keep private ADRs, known issues, plans, audits and benchmark journals in the private repository.
- Public documents are written anew, in English, for the public audience.
