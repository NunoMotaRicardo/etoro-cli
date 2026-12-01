# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/). While the version is 0.x, a breaking
change to a flag or exit code bumps the minor version and is marked **BREAKING**.

## [Unreleased]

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

[Unreleased]: https://github.com/NunoMotaRicardo/etoro-cli/compare/v0.3.0...HEAD
[0.1.0]: https://github.com/NunoMotaRicardo/etoro-cli/releases/tag/v0.1.0
[0.2.0]: https://github.com/NunoMotaRicardo/etoro-cli/compare/v0.1.0...v0.2.0
[0.2.1]: https://github.com/NunoMotaRicardo/etoro-cli/compare/v0.2.0...v0.2.1
[0.3.0]: https://github.com/NunoMotaRicardo/etoro-cli/compare/v0.2.1...v0.3.0
