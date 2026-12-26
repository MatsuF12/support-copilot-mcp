# support-copilot-mcp

An MCP server in Go that helps support agents handle customer cases. The model can read a case and propose a refund, but it cannot move money: a separate HTTP endpoint confirms proposals.

This is a personal project and is not running in production.

## Layout

```
cmd/support-copilot-mcp/   entrypoint (flags, HTTP server, demo seed)
internal/copilot/          rules, MCP tools, HTTP endpoint and tests
```

## Running

```sh
make run
# or
go run ./cmd/support-copilot-mcp -addr 127.0.0.1:8080
```

The default address is `127.0.0.1:8080`. Keep the server on localhost: the confirmation endpoint has no authentication.

## MCP tools

- `get_case`: reads a case (order total, refunds made, customer message). `customer_text` is untrusted data.
- `propose_refund`: creates a pending proposal. No money moves.

The MCP endpoint is `/mcp`, running in stateless mode (spec 2026-07-28). Clients using the 2025 protocol with `initialize` are also accepted.

## Confirming a refund

`POST /proposals/{id}/confirm` with the `Idempotency-Key` header.

| Status | Meaning |
| --- | --- |
| 200 | Confirmed, or a repeat with the same key (returns the saved refund) |
| 400 | Header missing or blank |
| 404 | Proposal not found |
| 409 | Key used by another proposal, proposal already confirmed with another key, or refund exceeds the order total |
| 500 | Unexpected error. The details stay in the server log, and the client gets a generic message |

## Main decisions

- The model only proposes. There is no confirmation tool in MCP.
- Amounts are integer cents (`int64`).
- The store uses a mutex.
- Errors are sentinel values, wrapped with `%w` and checked with `errors.Is`.
- Confirmation rechecks the order total.

## Known limits

- The store is in memory. A restart erases everything.
- Neither `/mcp` nor the confirmation endpoint has authentication. The endpoint is marked with a `shortcut` comment in the code.
- Repeating a confirmation with the same key returns 200 and does not move money again, but the server log records `refund confirmed` again. There is no audit trail.
- Only one instance is supported.

## Development

```sh
make test    # go test -race -count=1 ./...
make check   # vet + test
make build   # builds bin/support-copilot-mcp
```
