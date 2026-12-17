# CLI contract

Binary `etoro-cli`. Global flags (all commands): `--real`, `--profile NAME`, `--json`, `--raw`, `--yes`, `--fields a,b`, `--limit N`.

## Environment and credentials
- Active environment: `--real` or `ETORO_ENVIRONMENT=real` selects real; otherwise **demo**.
- Credentials: `ETORO_API_KEY` + `ETORO_USER_KEY` (labelled by `ETORO_ENVIRONMENT`, default: the active environment) override the stored pair; otherwise the stored pair for the active environment. None: exit 3.
- Environment guard: a path with a `demo` segment under a real environment, or a `/trading/` path without one under demo, is refused before sending (exit 2). The POST routes that move real money outside `/trading/` (`/money/transfers`, `/sub-accounts/etoro-trading/money-transfers`, `/agent-portfolios` v1 and v2) count as real: under demo they are refused with "needs --real" (exit 2), whether called with `api` or `subportfolios create`. GET on the same resources works in either environment.

## Account profiles
A profile is one eToro account; each holds its own demo and real key pairs. Names match `^[a-z0-9][a-z0-9_-]{0,31}$`; `default` is the pre-profile setup and keeps its storage (see `auth.md`).
- Selection: `--profile` > `ETORO_PROFILE`. There is no stored "active profile". `--real` / `ETORO_ENVIRONMENT` still pick the environment inside the profile.
- Rule: when more than one profile exists (registry plus the default profile if it holds keys) and none is selected, every command that uses credentials fails with exit 2 listing the profiles, before any API call. Exempt: `version`, `help`, `completion`, `profiles`, `routes`, and runs with `ETORO_API_KEY` + `ETORO_USER_KEY` set (explicit credentials). With zero or one profile no selection is needed.
- `profiles` lists each profile with the environments it has keys for and the storage source (never the keys).
- `status` prints `profile:`; confirmations print `[<profile>/<env>]` for named profiles; not-connected hints become ``etoro-cli --profile <name> connect --env <env>``.

## Exit codes
| Code | Meaning |
|---|---|
| 0 | ok |
| 1 | provider or runtime error (incl. 403 permission/KYC, trade confirmed not landed) |
| 2 | usage error (bad flag, refused environment mismatch, `connect` without a TTY) |
| 3 | not connected, or 401 (keys wrong/expired): run `etoro-cli connect` |
| 4 | confirmation required (no `--yes`, or typed answer was not "yes") |
| 5 | ambiguous trade outcome, still unknown after reconciliation: never resend |

## State-changing commands
`trade open|close`, `order limit|cancel`, `watchlists create|rename|delete|items add|remove`, `subportfolios create|delete|token create|delete`, `alerts create|update|delete`, `notifications read`, `money transfer`, and `api` with any method other than GET (except read-only POST routes in the snapshot). Without `--yes`: nothing is sent, one line on stderr `error: confirmation required: [env] <summary>; re-run with --yes to execute`, exit 4. With `--yes` on real in an interactive terminal the summary is shown and the user must type `yes`.

## Commands
| Command | Behaviour |
|---|---|
| `connect [--env demo\|real]` | guided wizard (see `auth.md`); needs a TTY |
| `status [--check]` | per environment: connected/not, source (env, keyring, file), classification, permission; `--check` classifies live. Never prints keys |
| `logout [--env]` | delete stored keys (both without `--env`) |
| `env` | active environment and key state |
| `version [--check]` | version, commit, date, provider compatibility line; `--check` queries GitHub latest release |
| `api <METHOD> <path> [-q k=v]... [--body JSON\|@file\|-]` | any route; path relative to `/api/v1` or a full `/api/vN/...`; commas literal; compact JSON out |
| `routes [--search q] [--mutating] [--from file\|url] [--deprecated file\|url] [--snapshot] [--diff --against file\|url]` | committed route snapshot, deprecated and unlisted routes flagged `[deprecated]`, `[unlisted]`; diff vs MCP/OpenAPI/snapshot JSON (see Route lists) |
| `search <text> [--exact]` | free text: `GET /api/v2/market-data/instruments/search` (`query`; `limit` = `--limit`, default 10, above 50 exit 2): id, symbol, name, type, exchangeId; results are never cached. `--exact`: that symbol only, through `GET /api/v1/market-data/search?internalSymbolFull=`: id, symbol, name. No paging |
| `quote <SYMBOL\|id>...` | bid/ask/last/time; symbols resolved and cached (see Symbol resolution) |
| `instrument <SYMBOL\|id>` | scalar display fields |
| `candles <SYMBOL\|id> [--interval 1m..1w\|API name] [--count N<=1000] [--dir asc\|desc]` | date open high low close volume, one row per candle of the nested response (`candles[].candles[]`) |
| `closing-prices <SYMBOL\|id>...` | last daily, weekly and monthly close and date. The route takes no parameters: one request, filtered locally to the requested instruments. Ids without data: warning on stderr; none with data: exit 1 |
| `portfolio` / `pnl` | credit, unrealized PnL, positions, pending orders (open/limit/close); `pnl` adds per-position PnL |
| `history --since YYYY-MM-DD [--page N --page-size N]` | trade history; the real endpoint needs a real key (clear message on `InsufficientPermissions`) |
| `trade open <SYM\|id> --buy\|--sell (--amount N\|--units N) [--leverage N] [--sl R] [--tp R] [--tsl]` | market order (v2 `orders`, see below); leverage default 1; SL/TP only if given; `--sell` (short), `--leverage` >1 and `--tsl` require `--sl` (exit 2 before any request) |
| `trade close <positionId> [--units N]` | close by position id; full unless `--units`; prints the close `orderId`; the body names the instrument `InstrumentID` on demo and `InstrumentId` on real, as the OpenAPI does |
| `order limit <SYM\|id> --buy\|--sell --rate R (--amount\|--units) ...` | market-if-touched order (v2 `orders`, `orderType: mit`, `triggerRate` = `--rate`); same stop-loss rules as `trade open` |
| `order cancel <orderId> --kind open\|close\|limit` | cancel pending order; `open` and `limit` both use the v2 order DELETE, `close` the v1 close-order DELETE |
| `watchlists`, `watchlists show <id>`, `create <name>`, `rename <id> <name>`, `delete <id>`, `items add\|remove <id> <SYM\|id>... [--type Instrument\|Person]` | watchlists |
| `people <username>...` | profiles/CIDs |
| `investors search [--period P --sort S --popular -q k=v]`, `investor <user> gain\|portfolio\|tradeinfo` | popular investors |
| `curated-lists`, `recommendations [n]` | lists; `n` is 1..100 (default 10), else exit 2 |
| `me`, `balances`, `notifications [read]`, `clubs`, `top-assets`, `alerts [create\|update\|delete]`, `aggregate-portfolio`, `costs`, `eligibility`, `rankings [presets\|tags\|summary]`, `portfolio-search`, `money balance\|eligibility\|limits\|fees\|show\|lookup\|transfer`, `sub-accounts [tokens\|token-scopes]`, `sso [scopes]` | routes per OpenAPI v1.471.0. `costs` and `eligibility` are read-only POSTs (never gated); `money transfer` is real-only and sent once (exit 5 on a lost answer) |
| `subportfolios [list]`, `create ...`, `delete <id>`, `token create\|delete ...` | agent portfolios (`/agent-portfolios`; v2 create). Token secret only via `--token-file` or `--show-token` (see below) |

## Route lists
- eToro's public OpenAPI files: `https://api-portal.etoro.com/api-reference/openapi.json` and `https://api-portal.etoro.com/api-reference/deprecated-openapi.json`. `--help` and the `--diff` without `--against` error (exit 2) name both.
- `--deprecated` merges the deprecated file into the OpenAPI document of `--against` (with `--diff`) or `--from`, flagging its routes. Without `--diff` or `--from`, or with an input that is not OpenAPI: exit 2.
- `--snapshot` from an OpenAPI `--from` requires `--deprecated` (else exit 2). It carries `readOnlyPost` over from the embedded snapshot for the same method and path only (never inferred; other non-GET routes are `mutating`) and keeps routes missing from both files as `unlisted` (not evidence of removal).

## Symbol resolution
Applies to every symbol argument, trades and orders included. A numeric id is used as given.
- Cache first, then the exact lookup (`/api/v1/market-data/search?internalSymbolFull=`).
- Otherwise the free-text search (`limit=50`): accepted only if exactly one distinct instrumentId has that exact symbol (case-insensitive), and only that instrument is cached from it. Several: exit 1 listing the candidate ids, no trade sent; pass the numeric id. None: exit 1 with suggestions.

## One-time user tokens
- `subportfolios create` moves real money from your balance: it needs the real environment (`--real`; demo exits 2) and is sent once like a trade. A lost response exits 5 saying the sub-portfolio MAY exist: check `etoro-cli subportfolios`, do not re-run. An unparseable 2xx answer is treated the same way.
`subportfolios create` reads the secret from `userTokens[0].userToken`, `token create` from the top-level `userToken`.
- One of `--token-file` or `--show-token` is required; `--token-file` wins when both are given and the write succeeds. The secret is never printed without `--show-token`.
- A `--token-file` that cannot be written is refused before anything is sent (exit 2). The file always ends up mode 0600, also when it already existed (Unix; Windows ignores file modes).
- Portfolio and token ids given to `subportfolios delete` and `token create|delete` must be one safe path segment: non-empty, no whitespace, `/ ? # % \` or `..` (the real id format is not assumed). Otherwise exit 2 before any request. Accepted ids are URL-escaped.
- Successful create without a token in the response: exit 1, stating that it WAS created (with the ids returned) and must not be re-run; `--show-token` prints the response.
- Token file write failing after the create: exit 1, stating that it WAS created. With `--show-token` the response is printed; otherwise the secret goes to a new 0600 `recovered-token-*` file in the config directory, whose path is shown. If that fails too, the message says the secret is lost and to delete the token and issue a new one.

## Trade handling (at-most-once)
- Trade POST/DELETE under `/trading/execution/`, copy-trading writes, `PATCH` of a position (`/trading/[demo/]positions/{id}`), the money-moving POSTs above and `subportfolios create` are sent once (via `api` the kind is chosen by method and path). Retried only on 429 (waits 15, 30, 60 s, max 3). Calls are spaced at least 3 s apart (persisted across processes).
- `order limit` is the same request with `orderType: mit` and `triggerRate` (`limitRate` is for limitIOC only), reconciled the same way.
- `trade open`: `POST /api/v2/trading/execution[/demo]/orders` with `action: open`, `transaction: buy|sellShort`, `instrumentId` (never `symbol`), `orderType: mkt`, `leverage`, `amount` + `orderCurrency: usd` or `units`, optional `stopLossRate`, `takeProfitRate`, `stopLossType: trailing`; `settlementType` omitted. A 200 means accepted, not executed: output says so with `orderId` and `referenceId` (the `x-request-id` sent; the same on 429 retries).
- Unclear answer to a v2 order (the cases below, or a 2xx without `orderId`): wait about 10 s, `GET /api/v2/trading/info/[demo/]orders:lookup?referenceId=`. `status.id` 3, 5: executed, exit 0. 1, 2, 11, 12: pending, exit 0. 4, 10: rejected, exit 1 with `errorCode`/`errorMessage`. 404 or empty (the order may not be indexed yet): the portfolio is checked; a match is exit 0, otherwise exit 5. Anything else: exit 5. Only if the lookup request itself fails is the portfolio matched as below.
- `order cancel --kind open|limit`: `DELETE /api/v2/trading/execution[/demo]/orders/{orderId}`, then `orders:lookup?orderId=`. A 200 only means the request was accepted: `status.id` 7, 9 cancelled, 6 in progress, 3 already executed (exit 1), anything else or a failed lookup "not yet confirmed" (exit 0). After an unclear answer: 7, 9, 6 exit 0; 1, 2, 3, 4, 5, 8, 10, 11, 12 exit 1 (not cancelled); 404, failed lookup or other: exit 5. The DELETE is never resent.
- `order cancel --kind close`: v1 DELETE; after an unclear answer `GET /trading/info/{real|demo}/close-orders/{orderId}`, judged by `statusID` with the same values; no portfolio guessing.
- `trade close` after an unclear answer: portfolio match; a close order for the position that was not pending before is read through `close-orders/{orderId}`: `statusID` 1, 2, 3, 5, 11 exit 0; 4, 6, 7, 8, 9, 10 exit 1.
- Other trades. Timeout, reset, 502/503/504, non-JSON 5xx or unparseable 2xx: wait about 10 s, read the PnL endpoint and look for the trade (new position/order for instrument+side; position gone or a new close order for close). Found: exit 0 and say so. Not found: exit 1 "did not land, not resent". Read failed: exit 5.
- 4xx (except 429) and 5xx with a JSON body: error shown, exit 1, never resent.

## Read handling
429 honours `Retry-After` (else exponential backoff with jitter), 5xx and network errors back off; max 3 retries. 413/414 on multi-id reads halve the batch.
