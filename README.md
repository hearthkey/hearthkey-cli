# Hearthkey CLI

`hearthkey` (alias `hk`) is the command line client for a Hearthkey server. Built on [cobra](https://github.com/spf13/cobra) with [fang](https://github.com/charmbracelet/fang) for styled help, errors, completions and man pages, and [lipgloss](https://github.com/charmbracelet/lipgloss) for tables and colors.

## Layout

```
main.go                 fang.Execute(root)
internal/cmd/           cobra commands (setup, login, logout, whoami, secrets, status, config, version)
internal/api/           HTTP client for the server
internal/config/        ~/.config/hearthkey/config.json
internal/ui/            styles, tables, JSON output
internal/version/       build info set via -ldflags
```

## Use

```sh
hk setup --server https://hearthkey.example   # first run: create the admin user, prompts for the rest
hk login                        # prompts for email and password, stores the session token
hk whoami                       # who the stored token belongs to and when it expires
hk logout                       # revoke the token and forget it
hk secrets set jellyfin/DB_PASSWORD           # masked prompt; or pass VALUE, --from-file, or pipe stdin
hk secrets get jellyfin/DB_PASSWORD           # the value and nothing else, for $(...)
hk secrets get jellyfin/DB_PASSWORD --version 1
hk secrets list --prefix jellyfin/            # keys, versions and comments, never values
hk secrets history jellyfin/DB_PASSWORD       # who wrote each version and when
hk secrets rm jellyfin/DB_PASSWORD --yes
hk status                       # server version, health, whether setup is still needed
hk status -o json               # every command supports --output json
hk config set server https://hearthkey.example
hk config show
hk completion zsh               # shell completions (fang)
hk man                          # man page (fang)
```

`setup` and `login` prompt on a terminal. In scripts pass `--email` and pipe the password to `--password-stdin` (`--password` works too but shows in the process list). Login remembers the server it used, so `--server` is only needed once.

Server resolution order: `--server`, `HEARTHKEY_SERVER`, the config file, then `http://localhost:8080`. The config file is `~/.config/hearthkey/config.json`, written with mode 0600 because it holds the session token.

## Build

`make build` produces `bin/hearthkey` and an `hk` symlink. `make install` installs both into `$GOPATH/bin`. Releases use `.goreleaser.yaml` (`make snapshot` for a local dry run).

The server lives in [hearthkey/hearthkey-backend](https://src.rnda.dev/hearthkey/hearthkey-backend).
