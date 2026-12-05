# Output contract

- **Default**: compact plain text, no colors, no decoration. `key: value` lines for scalars and aligned columns (two-space separated, header row) for tables, titled `name (n)`. Cells are truncated to 60 characters, text lines to 200. Null/empty values print `-`.
- **`--json`**: one line of compact JSON holding the same trimmed data: an array of row objects for a single table, otherwise an object with the scalar keys plus one array per table. Numbers keep their exact text.
- **`--raw`**: the provider's response body as received (one per request for batched reads).
- **`--fields a,b,c`**: keep only those columns/keys (case-insensitive). **`--limit N`**: at most N rows per table (search also sends it to the provider, default 10; free-text search refuses more than 50).
- Errors: stderr `error: <message>`, exit code per `cli.md`. Stdout stays clean for data.
- Response casing is tolerated: `instrumentId`/`instrumentID`, `positionId`/`positionID`, `orderId`/`orderID`, `CID`/`cid` are all read.
- Tables for curated commands:
  - `portfolio`: `environment`, `credit`, `unrealizedPnL`, `mirrors`; `positions` (positionId symbol side units amount leverage openRate stopLoss takeProfit [pnl]); `orders` (orderId kind symbol side amount units rate leverage positionId).
  - `quote`: id symbol bid ask last time. `search`: id symbol name type exchangeId (`--exact`: id symbol name). `candles`: date open high low close volume. `closing-prices`: id symbol daily dailyDate weekly weeklyDate monthly monthlyDate, only the requested instruments in the order given (`--json` likewise; `--raw` is the provider body with every instrument). The missing-data warning goes to stderr in every mode.
  - Generic views (`people`, `investors`, `watchlists`, `curated-lists`, ...): scalar fields as lines, arrays of objects as tables of at most 8 scalar columns, ids and names first; image/avatar/url fields dropped.
