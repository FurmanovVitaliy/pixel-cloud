# <Document title>

> Purpose: one sentence — what question this document answers.
> Scope: what is inside and what is explicitly outside.
> Status: DRAFT
> Verified against: <commit> (YYYY-MM-DD)
> Primary code paths:
>   - path/to/package/**
> Related docs:
>   - ../dir/file.md
> Update triggers:
>   - path/to/package/**
>   - semantic change that requires a review

## Overview

What this subsystem is and why it exists.

## Responsibilities and boundaries

What it owns, what it does not own, and who calls it.

## How it works

The current behavior. Use a Mermaid diagram when the order or topology matters.

```mermaid
flowchart LR
  a[component] --> b[component]
```

## Invariants

What is always true and what other components may rely on.

## Failure modes and limits

What can fail, what the caller sees, and what is deliberately unsupported.

## Code map

- `path/to/package` — `file.go` — `Symbol` — what it does.
- `path/to/package` — `file.go` — `Symbol` — what it does.

## Open questions and gaps

Only for `PARTIAL` or `DRAFT`: list what is not covered and where it is tracked.
