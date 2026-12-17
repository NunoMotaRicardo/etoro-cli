# etoro-cli command catalog

Global flags: `--real` `--profile <name>` (or `ETORO_PROFILE`; required once more than one account profile exists, see `profiles`) `--json` `--raw` `--yes` `--fields a,b` `--limit N`. Default environment demo. Symbols (`AAPL`) or numeric instrument ids are accepted wherever `<SYM|id>` appears; symbols resolve through search and are cached. If a symbol is reported ambiguous, show the user the candidate ids, let them choose, then pass that numeric id.

## Session
- `connect [--env demo|real]` interactive wizard (user runs it). `status [--check]`, `logout [--env]`, `env`, `version [--check]`.

## Market data
- `search <text> [--exact]` id, symbol, name, type, exchangeId; `--limit N` sets the result count (default 10, max 50; no paging). `--exact` looks up that symbol only: id, symbol, name
- `quote <SYM|id>...` bid, ask, last, time
- `instrument <SYM|id>`
- `candles <SYM|id> [--interval 1m|5m|10m|15m|30m|1h|4h|1d|1w] [--count N<=1000] [--dir asc|desc]`
- `closing-prices <SYM|id>...` last daily, weekly, monthly close and date for the given instruments; missing ones are reported on stderr

## Account
- `portfolio`: credit, positions (positionId, symbol, side, units, amount, leverage, openRate, SL, TP), orders (open/limit/close)
- `pnl`: same plus per-position PnL and total unrealized PnL
- `history --since YYYY-MM-DD [--page N --page-size N]`: real key needed for the real endpoint

## Trading (all need `--yes`; real also `--real`)
- `trade open <SYM|id> --buy|--sell (--amount USD | --units N) [--leverage N] [--sl R] [--tp R] [--tsl]` (`--sell` = short; it, leverage >1 and `--tsl` need `--sl`). "accepted" is not "executed": verify with `portfolio`
- `trade close <positionId> [--units N]`
- `order limit <SYM|id> --buy|--sell --rate R (--amount|--units) [--leverage N --sl R --tp R --tsl]` (same `--sl` rules as `trade open`)
- `order cancel <orderId> --kind open|close|limit` "accepted ... not yet confirmed" means check again before telling the user it is cancelled
- Outcomes: `ok: ... id N` (exit 0); landed after unclear answer (exit 0); did not land (exit 1); unknown (exit 5, never resend).

## Social and lists
- `watchlists`, `watchlists show <id>`, `create <name>`, `rename <id> <name>`, `delete <id>`, `items add|remove <id> <SYM|id>... [--type Instrument|Person]`
- `people <username>...`, `investors search [--period P --sort S --popular -q key=value]`, `investor <username> gain|portfolio|tradeinfo`
- `curated-lists`, `recommendations [n]` (n up to 100)
- `me`, `balances [--type --currency --zero --sub-accounts]`, `notifications` (`read` needs `--yes`), `clubs`, `top-assets <gcid>`, `aggregate-portfolio`, `rankings --period P [presets|tags|summary]`, `portfolio-search <text> --type trader|smart-portfolio`, `sub-accounts [tokens|token-scopes]`, `sso [scopes]`: reads
- `alerts [--symbol S]` list; `alerts create <SYM> <price>`, `alerts update <id> <price>`, `alerts delete <id>` need `--yes`
- `costs <SYM|id> [--action open|close --transaction buy|sell|sellShort|buyToCover --amount N --units N --leverage N]`, `eligibility <SYM|id>...`: read-only what-ifs, nothing is traded
- `money balance|eligibility|limits|fees|show <id>|lookup <ref>` reads; `money transfer --from-type T --from-id I --to-type T --to-id I --amount N --currency C` moves REAL money: needs `--real` and `--yes`, sent once, exit 5 means never re-run, check `money lookup <reference>`
- `subportfolios [list]`, `create --name N --amount USD --token-name T --scope demo:read|... (--token-file F|--show-token)` (real only: moves money, sent once, exit 5 if unclear, never re-run), `delete <id>`, `token create|delete`
  - The user token is returned once; prefer `--token-file` (`--show-token` would put the secret in the chat). If create exits 1 saying something WAS created, never re-run it: relay the message to the user (do not read a `recovered-token-*` file).

## Any route
- `routes [--search q] [--mutating]` list the snapshot (`[deprecated]`: avoid; `[unlisted]`: not in eToro's public OpenAPI, may not work); `routes --diff --against https://api-portal.etoro.com/api-reference/openapi.json --deprecated https://api-portal.etoro.com/api-reference/deprecated-openapi.json` compare with eToro's current public files.
- `api <GET|POST|PUT|PATCH|DELETE> <path> [-q k=v]... [--body JSON|@file]` with auth, request id, literal commas, environment guard; non-GET needs `--yes`. Paths are relative to `/api/v1` (give `/api/v2/...` in full).

## Exit codes
0 ok, 1 error (incl. 403 permission/KYC), 2 usage (incl. environment mismatch), 3 not connected or 401, 4 confirmation required, 5 ambiguous trade outcome.
