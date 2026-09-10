# hearthkey/hearthkey-cli

Go CLI for Hearthkey, a self-hosted secrets manager. Binary `hearthkey`, alias `hk`. cobra + charmbracelet/fang + lipgloss. Sibling repos: hearthkey/hearthkey-backend (the API it talks to), hearthkey/hearthkey-frontend.

## Commands

- `make build`, `make test`, `make lint`, `make install`.

## Conventions

- One command per file in `internal/cmd`; every command supports `-o json` via `ui.JSON` and text output via `internal/ui` helpers.
- Server resolution order: `--server`, `HEARTHKEY_SERVER`, `.hearthkey.json` (found upwards from the working directory, committable, shareable settings only), user config file, `http://localhost:8080`.
- User config is `~/.config/hearthkey/config.json` (override with `HEARTHKEY_CONFIG`). Tokens are never in a config file: `internal/creds` keeps them per server in the system keyring, else `~/.hearthkey/credentials`; `HEARTHKEY_TOKEN` overrides. Tests call `isolate(t)`, which sets temp paths and mocks the keyring.
- `hk secrets` with no subcommand lists. Listing with values uses the export endpoint; with `--hide-values` (or `hideValues` in the user config) it uses the list endpoint so no value crosses the wire.
- Commands get a client with `g.client()` (may fail if the credential store is unreadable); unauthenticated calls use `api.New(g.serverURL(), "")`.
- API calls go through `internal/api`; response structs mirror the server's JSON exactly.
