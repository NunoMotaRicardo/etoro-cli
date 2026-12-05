# Provider sync plan

eToro ships routes often. Run this routine when the eToro changelog or portal shows changes, or at least every month.

1. **Check** the [Core changelog](https://api-portal.etoro.com/core/changelog.md) for new, changed, deprecated or withdrawn routes. It can lag behind the OpenAPI version.
2. **Refresh the snapshot** from eToro's public OpenAPI files (no key needed). Run from the repository root:
   ```bash
   main=https://api-portal.etoro.com/api-reference/openapi.json
   dep=https://api-portal.etoro.com/api-reference/deprecated-openapi.json
   go run ./cmd/etoro-cli routes --diff --against $main --deprecated $dep    # what changed
   go run ./cmd/etoro-cli routes --from $main --deprecated $dep --snapshot > routes.new.json \
     && mv routes.new.json specs/provider/routes-snapshot.json
   ```
   - Never redirect straight into `specs/provider/routes-snapshot.json`: `go run` embeds that file, and the shell empties it first.
   - Use `go run`, not an installed binary: the conversion carries flags over from the snapshot embedded in the binary that runs it.
   - `--from` and `--against` also take downloaded files. If a fetch is refused, stop; do not work around it.
   - The converter stamps `fetchedAt` with today. Routes in the deprecated file are flagged `deprecated`.
3. **Review** the result:
   - `readOnlyPost` (a POST that `etoro-cli api` sends without `--yes`) is only carried over for the same method and path, never inferred; every other non-GET route stays `mutating`. eToro's `x-read-only` marker is not read: it does not cover the same routes. To flag a new route, or if a flagged route changed meaning, check its spec, edit the snapshot by hand and update the list in `internal/routes/routes_test.go`. When unsure, leave it a write.
   - Routes in neither OpenAPI file are kept and marked `unlisted`. Delete one by hand only with evidence that it is gone, and record the reason in `compatibility.md`.
   - Check the specs of changed routes (field names, scopes, rate limits). The eToro MCP read-only tools (`get-all-routes`, `get-route-spec`) are a second source; never call execute-write, place-trade or place-close.
4. **Curate**: for routes agents use often, add a curated command (trimmed output) in `internal/cli`, with tests on an `httptest` fake; otherwise leave them to `etoro-cli api`.
5. **Update docs**: `specs/contracts/cli.md`, `wiki/Commands.md`, `skills/etoro-cli/references/commands.md` and `SKILL.md` (keep it under 100 lines).
6. **Record compatibility** in `specs/provider/compatibility.md` (date, catalog version, route count, hash from `go run ./cmd/etoro-cli version`).
7. **Version and release** per `docs/plans/release-process.md`: new route or curated command is a minor bump, a fix a patch; add the CHANGELOG entry first.

Known drift to watch: v2/v3 order routes, agent-portfolio routes, routes flagged `[deprecated]` or `[unlisted]` in `etoro-cli routes`.
