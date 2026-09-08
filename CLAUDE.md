# hearthkey/hearthkey-cli

Go CLI for Hearthkey, a self-hosted secrets manager. Binary `hearthkey`, alias `hk`. cobra + charmbracelet/fang + lipgloss. Sibling repos: hearthkey/hearthkey-backend (the API it talks to), hearthkey/hearthkey-frontend.

## Commands

- `make build`, `make test`, `make lint`, `make install`.

## Conventions

- One command per file in `internal/cmd`; every command supports `-o json` via `ui.JSON` and text output via `internal/ui` helpers.
- Server resolution order: `--server`, `HEARTHKEY_SERVER`, config file, `http://localhost:8080`.
- Config file is `~/.config/hearthkey/config.json` (override with `HEARTHKEY_CONFIG`); tests set `HEARTHKEY_CONFIG` to a temp path.
- API calls go through `internal/api`; response structs mirror the server's JSON exactly.
