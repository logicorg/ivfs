# ADR 0025: The MCP server as a hosted, authenticated HTTP service

- Status: Proposed
- Date: 2026-12-29
- Depends on: [ADR 0007](0007-web-ui-and-http-gateway.md) (MCP/web split),
  [ADR 0013](0013-users-and-per-user-databases.md) (one database per user)
- Related: [ADR 0002](0002-ledger-domain-and-application-api.md)

## Context

The MCP server (`mcp/`) is a stdio process that dials Temporal directly. It is
stale and broken: it has not been touched since 2026-11-24, exposes 18
low-level tools while the HTTP gateway has grown to 73 operations including
the intent-level facades (ADR 0008, ADR 0009), and since ADR 0013 every one of
its tool calls fails, because `workflowrun.Start` requires a user in the
context and the server passes none. IVFS is self-hosted and used from
clients on other machines, so traffic crosses a network regardless; the open
question is which edge is exposed, not whether one is.

## Decision

### One binary, four endpoints, behind the OIDC edge

`mcp/` becomes an HTTP server (chi, like the gateway) serving the MCP
streamable-HTTP transport in stateless mode at four paths, each a separate
MCP server for the client:

```
/mcp/capture    record/update expense, income, transfer; post entry; tag; delete entry
/mcp/query      accounts, balances, journal entries, holdings, assets, currencies, categories, counterparties
/mcp/reports    net worth series, cashflow series/flows, category totals, trial balance
/mcp/portfolio  investment buys/sells/vests/transfers-in, FX conversions
```

One process holds one Temporal connection and one auth path; the path selects
the tool set, which keeps each client's tool list small (ADR 0007) and allows
per-group scoping later. The server is deployed next to the web gateway,
reachable only through the same OIDC-protected edge (Authelia in compose,
the cluster IdP in production). Temporal is never exposed: only the MCP server
dials it, over the internal network. The low-level `create_*` setup tools are
removed; setup stays in the web UI (ADR 0007).

### Authentication: required, fail closed

Every `/mcp/*` request carries a bearer access token (MCP OAuth 2.1, RFC 9728
protected-resource metadata served at `/.well-known/oauth-protected-resource`).
The token is validated locally against the IdP's JWKS with `aud` equal to the
MCP resource URL; the user is resolved from `(issuer, sub)` through the same
`EnsureUser` provisioning call the gateway uses, and enters the context via
`tenancy.WithUser` — the one place a user enters a context (ADR 0013). The
OIDC `Provider` (discovery, verifier, group check) moves from `web/auth` to
`internal/pkg/oidc`, shared by both binaries. Missing OIDC configuration is a
startup error; there is no unauthenticated mode.

### Deferred

- mTLS between the MCP server and Temporal, so only the MCP server can
  start workflows. Until then, network isolation is the control.
- A UTCP manual at the gateway, generated from the committed
  `web/api/openapi.json`, for UTCP-native clients. Complements, does not
  replace, MCP.

## Consequences

- The MCP stops drifting from the HTTP API's capabilities: both are thin
  surfaces over the same workflows, and tool schemas come from the same Go
  types, with the existing `register_test.go` guardrails (cyclic-schema
  panic, opaque-object detection) extended per group.
- Auth failures are 401 JSON, never redirects; MCP clients are not browsers.
