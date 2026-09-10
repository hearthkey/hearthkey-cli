# Hearthkey CLI

`hearthkey` (alias `hk`) is the command line client for a Hearthkey server. Built on [cobra](https://github.com/spf13/cobra) with [fang](https://github.com/charmbracelet/fang) for styled help, errors, completions and man pages, and [lipgloss](https://github.com/charmbracelet/lipgloss) for tables and colors.

## Layout

```
main.go                 fang.Execute(root)
internal/cmd/           cobra commands (init, login, logout, whoami, secrets, identities, status, config, version)
internal/api/           HTTP client for the server
internal/config/        user config (~/.config/hearthkey/config.json) and project config (.hearthkey.json)
internal/creds/         session tokens: system keyring, else ~/.hearthkey/credentials
internal/ui/            styles, tables, JSON output
internal/version/       build info set via -ldflags
```

## Use

```sh
hk init --server https://hearthkey.example    # first run: opens the web UI to create the admin account, then logs in
hk login                        # opens the web UI to approve this terminal, stores the session token
hk login --no-browser           # print the link only (SSH sessions); paste the token if the browser can't reach you
hk whoami                       # who the stored token belongs to and when it expires
hk logout                       # revoke the token and forget it
hk secrets set jellyfin/DB_PASSWORD           # masked prompt; or pass VALUE, --from-file, or pipe stdin
hk secrets get jellyfin/DB_PASSWORD           # the value and nothing else, for $(...)
hk secrets get jellyfin/DB_PASSWORD --version 1
hk secrets                                    # table of keys, versions, comments and values
hk secrets list --prefix jellyfin/ --hide-values   # or: hk config set hide-values true
hk secrets history jellyfin/DB_PASSWORD       # who wrote each version and when
hk secrets rm jellyfin/DB_PASSWORD --yes

hk identities create jellyfin --allow 'jellyfin/*' --allow shared/TZ   # prints the client id and secret once
hk identities                                 # table of names, client ids, allow patterns and last logins
hk identities allow jellyfin 'jellyfin/*' 'shared/*'   # replaces the pattern list
hk identities rename jellyfin media
hk identities rotate media --yes              # new client secret; the old one stops working
hk identities rm media --yes                  # also revokes its tokens
hk status                       # server version, health, whether setup is still needed
hk status -o json               # every command supports --output json
hk config set server https://hearthkey.example            # your default server
hk config set server https://hearthkey.example --project  # this project's server, in .hearthkey.json
hk config show
hk completion zsh               # shell completions (fang)
hk man                          # man page (fang)
```

`login` goes through the browser: it prints a link to the web UI, where you log in and approve the terminal, and the CLI continues on its own. The browser hands the token to a local port the CLI opened; if that fails (the CLI is on another machine, say), the CLI picks it up by polling the server, and as a last resort the page shows a token you can paste into the terminal. Every token is checked against the server before it is stored. `init` uses the same flow on a server with no users yet; the web UI shows the account form first. `init --email` and `login --email`, with `--password-stdin` (or `--password`, which shows in the process list), take a password directly for headless installs. Login remembers the server it used, so `--server` is only needed once.

## Configuration

Settings resolve in this order: `--server`, `HEARTHKEY_SERVER`, a `.hearthkey.json` in the working directory or any parent, the user config file, then `http://localhost:8080`.

- `.hearthkey.json` belongs with a project and is safe to commit; it holds the server that project's secrets live on. Write it with `hk config set server URL --project`.
- The user config, `~/.config/hearthkey/config.json` (`HEARTHKEY_CONFIG` overrides), holds your default server and the `credentials` backend.
- Session tokens never go in either file. They are kept per server in the system keyring (Keychain, Credential Manager, or the Secret Service on Linux). Without a keyring, as on most headless machines, they go to `~/.hearthkey/credentials` (mode 0600) and `hk login` says so loudly until you run `hk config set credentials file` to accept it. `keyring` forces the keyring and fails without one. `HEARTHKEY_TOKEN` supplies a token for CI and scripts without storing it.
- `hk config show` prints the effective values and where each came from; `hk config path` prints the file locations.

## Build

`make build` produces `bin/hearthkey` and an `hk` symlink. `make install` installs both into `$GOPATH/bin`. Releases use `.goreleaser.yaml` (`make snapshot` for a local dry run).

The server lives in [hearthkey/hearthkey-backend](https://src.rnda.dev/hearthkey/hearthkey-backend).
