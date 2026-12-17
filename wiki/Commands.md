# Commands

Every command accepts `--json` (compact JSON), `--raw` (provider response), `--fields a,b`, `--limit N`, `--real`, `--yes`. Run `etoro-cli <command> --help` for flags. Default environment is demo.

## Market data
`search <text> [--exact]` · `quote AAPL BTC ...` · `instrument AAPL` · `candles AAPL --interval 1d --count 30 --dir desc` · `closing-prices AAPL`

`search` is a free-text instrument search showing `id symbol name type exchangeId`; `--limit N` sets the number of results (default 10, at most 50) and there is no paging. `search AAPL --exact` looks up that symbol only and shows `id symbol name`.

Where a command takes a symbol, the exact lookup is tried first, then the free-text search. If the latter finds several instruments with that symbol, the command stops (exit 1) and lists their ids: pass the numeric id you mean.

`closing-prices` shows the last daily, weekly and monthly close with its date. eToro returns every instrument and the CLI keeps the ones you asked for (`--raw` shows everything). An id with no data is reported on stderr.

## Account
`portfolio` · `pnl` · `history --since 2026-01-01` (real key) · `env` · `status`

## Trading (needs `--yes`)
```bash
etoro-cli trade open AAPL --buy --amount 100            # demo, leverage 1
etoro-cli trade open AAPL --sell --units 2 --leverage 2 --sl 150 --tp 120   # short: --sl required
etoro-cli trade close 123456789 [--units 1]
etoro-cli order limit AAPL --buy --rate 150 --amount 100
etoro-cli order cancel 987 --kind limit
```
Without `--yes` nothing is sent (exit 4). Stop-loss, take-profit and leverage above 1 are only sent when you give them. For `trade open` and `order limit`, `--sell` (short), `--leverage` above 1 and `--tsl` need `--sl` (exit 2 otherwise). `order cancel` accepted is not the same as cancelled: the output says whether eToro confirms it. "accepted" means eToro took the order, not that it executed: check `etoro-cli portfolio`.

## Social and lists
`watchlists` (`show`, `create`, `rename`, `delete`, `items add|remove`) · `people name...` · `investors search --period LastYear` · `investor name gain|portfolio|tradeinfo` · `curated-lists` · `recommendations 10` (at most 100) · `subportfolios` (`create` needs `--real`; `delete`, `token create|delete`)

`me` · `balances [--type --currency --zero --sub-accounts]` · `alerts [--symbol --id --instrument]` with `create <SYM> <price>`, `update <id> <price>`, `delete <id>` (need `--yes`) · `notifications [read]` · `aggregate-portfolio` · `costs <SYM> [--action --transaction --amount --units --leverage]` and `eligibility <SYM>...` (read-only, nothing is traded) · `rankings --period P` with `presets|tags|summary` · `portfolio-search <text> --type trader|smart-portfolio` · `clubs` · `top-assets <gcid>` · `money balance|eligibility|limits|fees|show|lookup` and `money transfer` (REAL money: needs `--real` and `--yes`, sent once, exit 5 means run `money lookup <reference>`) · `sub-accounts [tokens|token-scopes]` · `sso [scopes]`

`subportfolios create` and `token create` return a user token only once: pass `--token-file <path>` (recommended) or `--show-token`. An unwritable path is refused before anything is sent, and the file is always left mode 0600. Ids that are empty or contain whitespace, `/ ? # % \` or `..` are refused (exit 2) before any request. If one of these commands exits 1 saying something WAS created, do not re-run it; follow the message (see [Troubleshooting](Troubleshooting.md)).

## Any route
```bash
etoro-cli routes --search watchlist          # find a route
etoro-cli api GET /market-data/instruments/rates -q instrumentIds=1001,1002
etoro-cli api POST /watchlists -q name=Ideas --yes
```
`routes` marks `[deprecated]` routes and `[unlisted]` ones (kept from an earlier list, not in eToro's public OpenAPI; not necessarily removed). To compare with eToro's current public files (no key needed):
```bash
etoro-cli routes --diff \
  --against https://api-portal.etoro.com/api-reference/openapi.json \
  --deprecated https://api-portal.etoro.com/api-reference/deprecated-openapi.json
```

## Exit codes
0 ok, 1 error, 2 usage, 3 not connected, 4 confirmation required, 5 ambiguous trade outcome.
