# hearthkey/hearthkey-cli

Go CLI for Hearthkey, a self-hosted secrets manager. Binary `hearthkey`, alias `hk`. cobra + charmbracelet/fang + lipgloss.

## Commands

- `make build`, `make test`, `make lint`, `make install`.

## Conventions

- One command per file in `internal/cmd`; every command supports `-o json` via `ui.JSON` and text output via `internal/ui` helpers.
- Server strings are untrusted on the terminal: `ui.Table`, `ui.KeyValues` and `ui.Successf` strip control characters (C0 except tab and newline, DEL, C1) from every cell, and `api.Error` cleans the server's code and message. Anything printed another way goes through `ui.Clean` first, and styling is applied after cleaning, never before; a placeholder cell is `ui.Dim("never")`, a health word `ui.Status(s)`, and the helpers style those themselves. `hk secrets get` prints the value byte-exact when piped and through `ui.Escape` (`\x1b`) on a terminal.
- Server resolution order: `--server`, `HEARTHKEY_SERVER`, `.hearthkey.json` (found upwards from the working directory, committable, shareable settings only), user config file, `http://localhost:8080`.
- User config is `~/.config/hearthkey/config.json` (override with `HEARTHKEY_CONFIG`). Tokens are never in a config file: `internal/creds` keeps them per server in the system keyring, else `~/.hearthkey/credentials`; `HEARTHKEY_TOKEN` overrides. Tests call `isolate(t)`, which sets temp paths and mocks the keyring.
- `hk secrets` with no subcommand lists. Listing with values uses the export endpoint; with `--hide-values` (or `hideValues` in the user config) it uses the list endpoint so no value crosses the wire.
- Commands get a client with `g.client(ctx)`, whose token comes from `HEARTHKEY_TOKEN`, else a machine-identity login from `HEARTHKEY_CLIENT_ID` and `HEARTHKEY_CLIENT_SECRET` (once per invocation), else the credential store; unauthenticated calls use `api.New(g.serverURL(), "")`.
- Any path that sends a credential that did not come from the store (env token, identity, password) goes through `g.allowCredential`, which refuses a server chosen by `.hearthkey.json` (`g.serverOrigin`) and applies the plain-HTTP rule (`g.checkTransport`: warn once, or refuse under `--require-tls` / `HEARTHKEY_REQUIRE_TLS` / `requireTls`). Stored sessions and the browser login go through `checkTransport` alone. `config.FindProject` ignores a project file owned by another uid (`config.CallerUID` is swappable in tests).
- `hk run` and `hk export` share `g.fetchVars` (one export call, `export.Map` for names) and `internal/export` owns the key-to-variable mapping and the file formats; keep both commands producing identical names. `Map` refuses a name that is not `[A-Za-z_][A-Za-z0-9_]*` or that is in its loader list (`PATH`, `LD_*`, `DYLD_*`, interpreter option variables) and returns session names (`HOME`, `TERM`, `XDG_*`, `LC_*`) as dropped for `fetchVars` to warn about; the server's key policy is not trusted for this, since the server may be hostile. `hk secrets set` prints the findings of a `key_acknowledgement_required` answer (`api.Error.Warnings`) and fails; `--acknowledge-warnings` sends `acknowledgeWarnings: true` and prints the `warnings` the successful PUT returns. `run` execs on unix (`execve` is a variable so tests can capture it) and spawns elsewhere. `export`'s `--output`/`-o` deliberately shadows the global output-format flag.
- The Dockerfile builds the CLI image: static `/hk` on `scratch` plus CA certificates, entrypoint `/hk`.
- API calls go through `internal/api`; response structs mirror the server's JSON exactly.
