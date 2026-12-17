# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/). While the version is 0.x, a breaking
change to a flag or exit code bumps the minor version and is marked **BREAKING**.

## [Unreleased]

## [0.6.1] - 2026-12-17

### Fixed
- The Agent Skill now lists the new commands in its trigger description and top commands, and has a rule for `money transfer` (real money, `--real`, exit 5 handling).

## [0.6.0] - 2026-12-17

Not verified against the live eToro API: the new commands follow the public OpenAPI v1.471.0 and are tested against fakes only.

### Added
- Read commands: `me`, `balances`, `notifications`, `clubs`, `top-assets`, `alerts`, `aggregate-portfolio`, `costs` (what-if, sends nothing to trade), `eligibility`, `rankings` (`presets`, `tags`, `summary`), `portfolio-search`, `money` (`balance`, `eligibility`, `limits`, `fees`, `show`, `lookup`), `sub-accounts` (`tokens`, `token-scopes`) and `sso` (`scopes`).
- Write commands, all behind `--yes`: `alerts create|update|delete`, `notifications read`, and `money transfer`, which moves real money, needs `--real`, is sent once with a request reference id, and exits 5 pointing at `money lookup <ref>` if the answer is lost.
- Not curated yet (use `etoro-cli api`): copy trading, sub-account and OAuth-app writes, `instrument-breakdown`.

## [0.5.0] - 2026-12-05

Not verified against the live eToro API: the new order, cancel and search calls follow the public OpenAPI v1.441.0 and are tested against fakes only. The planned demo-account test was skipped for this release.

### Added
- `routes --deprecated <file|url>` merges eToro's deprecated OpenAPI file into `--diff --against` or `--from`; `routes --from` also takes a URL. `routes --help` and the `--diff` error name eToro's public OpenAPI URLs.

### Changed
- Route snapshot refreshed from eToro's public OpenAPI v1.441.0 (was v1.415.0 from the eToro MCP): the same 159 routes; the 15 in the deprecated file are now flagged `[deprecated]` (3 before), and 8 that neither public file lists are kept and flagged `[unlisted]`. Converting an OpenAPI file with `--snapshot` now needs `--deprecated` and keeps the read-only POST flags of the current snapshot.
- **BREAKING:** `order limit` uses `POST /api/v2/trading/execution[/demo]/orders` (`orderType: mit`, `--rate` as `triggerRate`), with the same stop-loss rules and "accepted" reporting as `trade open`.
- **BREAKING:** `order cancel --kind open|limit` uses `DELETE /api/v2/trading/execution[/demo]/orders/{orderId}` and then checks `orders:lookup`: it reports cancelled, in progress or not yet confirmed, and exits 1 if the order had already executed. `--kind close` stays on v1; after an unclear answer it reads `close-orders/{orderId}` instead of the portfolio and exits 5 if that cannot settle it.
- `trade close` shows the close `orderId`; after an unclear answer, a new close order seen in the portfolio is checked through `close-orders/{orderId}` (a rejected or cancelled one exits 1), and close orders that were already pending no longer count as this request landing.
- **BREAKING:** `trade open` uses `POST /api/v2/trading/execution[/demo]/orders` (the v1 open routes are deprecated). `--sell` (a short), `--leverage` above 1 and `--tsl` now require `--sl` and exit 2 before any request otherwise; `--sl`/`--tp` must be positive. Success means the order was **accepted**, not executed, and prints `orderId` and `referenceId`. After an unclear answer the CLI looks the order up (`orders:lookup` by `referenceId`) and reads the portfolio if the lookup fails or does not know the order yet (no portfolio match then means exit 5, not "did not land"); a rejected order exits 1 with eToro's error. Nothing is resent.
- **BREAKING:** calls that move real money outside `/trading/` are real-only and handled like trades. `subportfolios create` and `etoro-cli api POST` on `/money/transfers`, `/sub-accounts/etoro-trading/money-transfers` and `/agent-portfolios` (v1, v2) now need `--real`: under the default demo environment they are refused with exit 2 ("needs --real: this call moves real money") before anything is sent. Reads of the same resources still work under demo.
- **BREAKING:** these calls and `api PATCH` of a position (`/trading/positions/{id}`, `/trading/demo/positions/{id}`) are sent once (retried only on 429); a lost or unparseable response now exits 5 ("do not resend") instead of 1. For `subportfolios create` the message says the sub-portfolio MAY exist: check `etoro-cli subportfolios`, do not re-run.

### Removed
- **BREAKING:** `search --page`. The free-text search now used takes only `query` and `limit`, so there are no pages; refine the text or raise `--limit` (at most 50).
- **BREAKING:** the `feed instrument`, `feed user` and `feed post` commands. eToro removed the social feed endpoints (no `/feeds` route exists in the current public API specification), so the commands could no longer work. The skill, specs, wiki, README and plugin description no longer mention feeds.

### Fixed
- `recommendations` rejects a count above 100 (exit 2) before any request.
- The demo close-position request sends `InstrumentID`, as the demo route spells it (the real route keeps `InstrumentId`).
- The `connect` wizard follows eToro's authentication guide: keys are created in eToro (Settings > Trading > API Key Management > Create New Key; one environment per key; Read or Write; optional IP whitelist and expiry; SMS verification), the Public API Key is described as the application key, and the browser opens https://www.etoro.com.
- Free-text `search` and the symbol-resolution fallback use `GET /api/v2/market-data/instruments/search`; the `searchText` parameter sent before is not a documented filter, so results were probably unfiltered. **Output columns changed:** the `market` column (its field is not in the response) is gone; free-text search shows `id symbol name type exchangeId`, `search --exact` shows `id symbol name`. Free-text search now refuses `--limit` above 50 (exit 2).
- When the exact lookup finds nothing, symbol resolution (used by `quote`, `trade open`, `order limit` and others) accepts a free-text result only if exactly one instrument id has that symbol; otherwise it exits 1 listing the candidate ids, so you can pass a numeric id. Free-text `search` results are no longer written to the symbol cache (`search --exact` results still are).
- `subportfolios create` no longer loses the one-time user token: it is read from `userTokens[0].userToken`, and `--token-file` previously reported `ok: created` while writing nothing. A successful create whose response has no token now exits 1 and says what was created; an unwritable `--token-file` is refused before anything is sent (exit 2); if writing fails after the create, the token is saved to a new 0600 `recovered-token-*` file in the config directory (or printed only with `--show-token`). The same applies to `subportfolios token create`.
- `--token-file` is forced to 0600 even when the file already existed with wider permissions (on Windows file modes are not enforced by the OS, so this applies to Unix systems).
- `subportfolios delete`, `token create` and `token delete` reject an empty id, or one containing whitespace, `/ ? # % \` or `..`, with exit 2 before any request; ids are also URL-escaped.
- `candles` no longer prints one empty row: the candles nested in the response are listed, and `--json`, `--fields` and `--limit` apply to them.
- `closing-prices` no longer lists every instrument: it makes one request without parameters (the endpoint accepts none), keeps the requested ids and shows `id symbol daily dailyDate weekly weeklyDate monthly monthlyDate`. **Output columns changed** (previously a generic table of the raw response), which counts as a minor bump under the release rules. Ids with no data are reported on stderr (exit 1 if none has data).

## [0.3.0] - 2026-12-01

### Added
- Dedicated Core agent plugin manifests: `.antigravity-plugin/plugin.json` (with `displayName`, `logo`, and `suggestedPrompts`) and `.codex-plugin/plugin.json` (with Codex `interface`, `composerIcon`, and `logo`).
- Enriched `.cursor-plugin/plugin.json` with `displayName`, `category`, and `logo`.
- NMR family logo assets (`assets/icon.svg` and `assets/logo.png`).
- JSON, manifest-name, and logo asset validation in `scripts/check-versions.sh`.

### Removed
- Root `plugin.json` (replaced by `.antigravity-plugin/plugin.json` so Antigravity loads the dedicated manifest natively; Copilot CLI uses `.claude-plugin/plugin.json`).

## [0.2.1] - 2026-11-21

### Fixed
- `version` now reports the real version, and `version --check` works, for binaries installed with `go install ...@latest`: the version, commit and date fall back to the build info embedded by the Go toolchain when the release ldflags are absent. Previously such installs reported `dev`.

## [0.2.0] - 2026-11-21

### Added
- Account profiles for several eToro accounts: `etoro-cli --profile <name> connect`, `--profile` / `ETORO_PROFILE` on every command, and `etoro-cli profiles`. Each profile has its own demo and real key pairs, so `--profile work --real` uses the real keys of `work`. The `status`, `connect`, trade confirmations and not-connected hints name the profile.
- Once more than one profile exists, every command that uses credentials needs `--profile` or `ETORO_PROFILE` (exit 2), so a trade can never silently go to the wrong account. Existing setups are unchanged: stored keys are the `default` profile. `ETORO_API_KEY`/`ETORO_USER_KEY` runs need no profile.

## [0.1.0] - 2026-11-13

### Added
- `etoro-cli` Go CLI for the eToro Public REST API with compact, token-lean output (`--json`, `--raw`, `--fields`, `--limit`).
- Guided `connect` wizard (demo and real key pairs, hidden input, live verification and demo/real classification), `status`, `logout`, `env`.
- Curated commands: `search`, `quote`, `instrument`, `candles`, `closing-prices`, `portfolio`, `pnl`, `history`, `trade open|close`, `order limit|cancel`, `watchlists`, `feed`, `people`, `investors`, `investor`, `curated-lists`, `recommendations`, `subportfolios`.
- Generic `api <METHOD> <path>` for any route and `routes` (committed snapshot, `--diff --against`).
- Safety: demo by default, `--real` plus stored real keys for real, `--yes` on every state change (exit 4), at-most-once trade handling with portfolio reconciliation (exit 5), client-side trade spacing and 429 handling.
- Secrets in the OS keyring with a 0600 file fallback; `ETORO_API_KEY`, `ETORO_USER_KEY`, `ETORO_ENVIRONMENT` overrides.
- Agent Skill `skills/etoro-cli`, plugin manifests, `version --check`, release tooling.

[Unreleased]: https://github.com/NunoMotaRicardo/etoro-cli/compare/v0.6.1...HEAD
[0.1.0]: https://github.com/NunoMotaRicardo/etoro-cli/releases/tag/v0.1.0
[0.2.0]: https://github.com/NunoMotaRicardo/etoro-cli/compare/v0.1.0...v0.2.0
[0.2.1]: https://github.com/NunoMotaRicardo/etoro-cli/compare/v0.2.0...v0.2.1
[0.3.0]: https://github.com/NunoMotaRicardo/etoro-cli/compare/v0.2.1...v0.3.0
[0.5.0]: https://github.com/NunoMotaRicardo/etoro-cli/compare/v0.3.0...v0.5.0
[0.6.0]: https://github.com/NunoMotaRicardo/etoro-cli/compare/v0.5.0...v0.6.0
[0.6.1]: https://github.com/NunoMotaRicardo/etoro-cli/compare/v0.6.0...v0.6.1
