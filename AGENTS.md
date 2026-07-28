# Working rules for snapi

## What snapi is

A consistent addressing scheme and operation model layered over existing
infrastructure and services. It does not replace native tools and must not grow
into a reimplementation of them — when a native tool already expresses an
operation, snapi's job is to address it uniformly, not to reproduce it.

Keep that boundary in mind when adding capability: the value is in the common
interface, and every feature that leaks platform-specific semantics into the
addressing model erodes it.

## Layout

- `cmd/` — entry points.
- `internal/` — implementation.
- `example/` — runnable examples; keep these working, they are the practical
  documentation.
- `bin/` — helper scripts.

## Verify before reporting complete

```sh
go build ./...
go test ./...
```

Package comments are the API reference — there is no separate prose reference,
so document exported symbols in godoc rather than in a parallel document that
will drift.
