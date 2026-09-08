# Hearthkey CLI

`hearthkey` (alias `hk`) is the command line client for a Hearthkey server. Built on [cobra](https://github.com/spf13/cobra) with [fang](https://github.com/charmbracelet/fang) for styled help, errors, completions and man pages, and [lipgloss](https://github.com/charmbracelet/lipgloss) for tables and colors.

## Layout

```
main.go                 fang.Execute(root)
internal/cmd/           cobra commands (root, status, config, version)
internal/api/           HTTP client for the server
internal/config/        ~/.config/hearthkey/config.json
internal/ui/            styles, tables, JSON output
internal/version/       build info set via -ldflags
```

## Use

```sh
hk status                       # server version and health
hk status -o json               # every command supports --output json
hk config set server https://hearthkey.example
hk config show
hk completion zsh               # shell completions (fang)
hk man                          # man page (fang)
```

Server resolution order: `--server`, `HEARTHKEY_SERVER`, the config file, then `http://localhost:8080`.

## Build

`make build` produces `bin/hearthkey` and an `hk` symlink. `make install` installs both into `$GOPATH/bin`. Releases use `.goreleaser.yaml` (`make snapshot` for a local dry run).

The server lives in [hearthkey/hearthkey-backend](https://src.rnda.dev/hearthkey/hearthkey-backend).
