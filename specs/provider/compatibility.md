# Provider compatibility

The eToro Public API state this version of etoro-cli was last verified against. `etoro-cli version` prints the same facts.

| Item | Value |
|---|---|
| Provider | eToro Public API (base `https://public-api.etoro.com/api/v1`) |
| API version (catalog) | v1.415.0 |
| Verified on | 2026-11-13 |
| Route snapshot | `specs/provider/routes-snapshot.json`, 159 routes, hash `fa17f7559991` |
| Source of snapshot | eToro MCP `get-all-routes` (read-only) |
| etoro-cli version | 0.1.0 |

## Known differences from the older REST notes
- Agent portfolios live under `/agent-portfolios` (v2 create/token routes take `scopeNames`); the earlier `/sub-portfolios` notes are outdated. The CLI command is `subportfolios` (alias `agent-portfolios`).
- `trade open`, `order limit` and `order cancel --kind open|limit` use the v2 `orders` routes and `orders:lookup`; `trade close` and `order cancel --kind close` use the v1 close-order routes with `close-orders/{orderId}` for status. Shapes from the public OpenAPI v1.441.0, not verified live. The v1 open and limit order routes are deprecated and no longer used (the route snapshot above still lists them until the next sync); `/api/v3/...` asynchronous order routes exist and are not used.
- A demo history route exists (`/trading/info/trade/demo/history`); `history` uses it under demo.
- Free-text instrument search uses `/api/v2/market-data/instruments/search` (`query`, `limit` max 50; `results[]` with `instrumentId`, `symbol`, `displayName`, `type`, `exchangeId`) per eToro's public OpenAPI v1.441.0; exact symbol lookup stays on `/api/v1/market-data/search?internalSymbolFull=`. Not verified live. The route snapshot above has not been re-synced.
- Not verified live (no keys): response field names for the exact symbol lookup and people were taken from the REST notes and handled tolerantly (see `contracts/output.md`).
- Response shapes for candles (`candles[].candles[]`), closing prices (top-level array, no query parameters) and agent portfolio / user token creation (`userTokens[0].userToken` / `userToken`) follow eToro's public OpenAPI v1.441.0; not verified live. The route snapshot above has not been re-synced.

## How to update
After a provider sync (see `docs/plans/provider-sync.md`) update the table above: date, catalog version, route count and hash (`etoro-cli version` prints them).
