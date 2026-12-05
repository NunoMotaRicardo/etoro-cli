# Provider compatibility

The eToro Public API state this version of etoro-cli was last verified against. `etoro-cli version` prints the same facts.

| Item | Value |
|---|---|
| Provider | eToro Public API (base `https://public-api.etoro.com/api/v1`) |
| API version (catalog) | v1.441.0 |
| Verified on | 2026-12-05 (route list against the public OpenAPI; no live API calls) |
| Route snapshot | `specs/provider/routes-snapshot.json`, 159 routes (15 deprecated, 8 unlisted), hash `fa17f7559991` |
| Source of snapshot | public OpenAPI: [openapi.json](https://api-portal.etoro.com/api-reference/openapi.json) (136 routes) and [deprecated-openapi.json](https://api-portal.etoro.com/api-reference/deprecated-openapi.json) (15); 8 kept from the 2026-11-13 eToro MCP `get-all-routes` snapshot (v1.415.0) |
| etoro-cli version | 0.5.0 (released without the planned demo-account test) |

## Known differences from the older REST notes
- Agent portfolios live under `/agent-portfolios` (v2 create/token routes take `scopeNames`); the earlier `/sub-portfolios` notes are outdated. The CLI command is `subportfolios` (alias `agent-portfolios`).
- `trade open`, `order limit` and `order cancel --kind open|limit` use the v2 `orders` routes and `orders:lookup`; `trade close` and `order cancel --kind close` use the v1 close-order routes with `close-orders/{orderId}` for status. Shapes from the public OpenAPI v1.441.0, not verified live. The v1 open and limit order routes are deprecated and no longer used; `/api/v3/...` asynchronous order routes exist and are not used.
- A demo history route exists (`/trading/info/trade/demo/history`); `history` uses it under demo.
- Free-text instrument search uses `/api/v2/market-data/instruments/search` (`query`, `limit` max 50; `results[]` with `instrumentId`, `symbol`, `displayName`, `type`, `exchangeId`) per eToro's public OpenAPI v1.441.0; exact symbol lookup stays on `/api/v1/market-data/search?internalSymbolFull=`. Not verified live.
- Not verified live (no keys): response field names for the exact symbol lookup and people were taken from the REST notes and handled tolerantly (see `contracts/output.md`).
- Response shapes for candles (`candles[].candles[]`), closing prices (top-level array, no query parameters) and agent portfolio / user token creation (`userTokens[0].userToken` / `userToken`) follow eToro's public OpenAPI v1.441.0; not verified live.

## Deprecated routes
The 15 routes of the deprecated OpenAPI file are flagged: the v1 open-order and limit-order POSTs and DELETEs (real and demo, 10 routes), `GET /trading/info/{real|demo}/orders/{orderId}`, `POST /agent-portfolios`, `POST /agent-portfolios/{agentPortfolioId}/user-tokens` and `PATCH /agent-portfolios/{agentPortfolioId}/user-tokens/{userTokenId}`. No curated command calls any of them.

The [Core changelog](https://api-portal.etoro.com/core/changelog.md) (entry of August 18, 2026, v1.324.0 to v1.347.0) says the v1 order placing, cancelling, lookup and eligibility endpoints and the agent portfolio creation and token endpoints were withdrawn, while the v1.441.0 deprecated file still lists the 15 above. Which is true on the live API is not verified. The newest changelog entry read is v1.393.0.

## Unlisted routes
Eight routes of the previous snapshot are in neither public OpenAPI file (v1.441.0). They are **kept and marked `unlisted`**.

| Route | Core changelog |
|---|---|
| `GET /api/v1/data/instruments/{instrumentId}/candles` | announced in v1.381.0 |
| `GET /api/v1/data/instruments/{instrumentId}/candles/coverage` | announced in v1.381.0 |
| `GET /api/v1/data/positions/closed-events/history` | announced in v1.375.0 |
| `GET /api/v1/data/stockback/promo-status` | announced in v1.369.0 to v1.370.0 |
| `GET /api/v1/keydata/{application}` | announced in v1.324.0 to v1.347.0 |
| `GET /api/v1/data/stockback/payments` | not mentioned |
| `GET /api/v1/data/strategy-prompts` | not mentioned |
| `GET /api/v1/data/strategy-prompts/{id}` | not mentioned |

Reason: no evidence that eToro removed them (no withdrawal entry for them was found in the Core changelog), only that the public files do not list them; why is unknown. All are GETs, so keeping them cannot let a write through, and `etoro-cli routes` still finds them. No curated command uses them (`candles` uses `/market-data/instruments/{instrumentId}/history/candles/...`). Whether they answer on the live API is not verified.

## How to update
After a provider sync (see `docs/plans/provider-sync.md`) update the table above: date, catalog version, route count and hash (`etoro-cli version` prints them).
