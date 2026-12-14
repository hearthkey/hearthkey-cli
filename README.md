# Hearthkey CLI

<p>
  <img alt="Hearthkey" src="assets/brand/hearthkey-banner.svg" height="112">
</p>

`hearthkey` (alias `hk`) is the command line client for a Hearthkey server. Built on [cobra](https://github.com/spf13/cobra) with [fang](https://github.com/charmbracelet/fang) for styled help, errors, completions and man pages, and [lipgloss](https://github.com/charmbracelet/lipgloss) for tables and colors.

## Layout

```
main.go                 fang.Execute(root)
internal/cmd/           cobra commands (init, login, logout, whoami, account, projects, envs, folders, secrets, identities, users, groups, orgs, instance, roles, members, access, run, export, status, config, version)
internal/cmd/context.go which project and environment a command acts in, and how an address is read
internal/atomicfile/    replace a file's contents with a temp file and rename, at the mode asked for
internal/export/        secret key → environment variable mapping and the dotenv/json/yaml/ini/shell writers
internal/api/           HTTP client for the server
internal/config/        user config (~/.config/hearthkey/config.json) and local config (.hearthkey.json)
internal/creds/         session tokens: system keyring, else ~/.hearthkey/credentials
internal/ui/            styles, tables, JSON output
internal/ui/qr/         QR encoder and half-block drawing, for "account mfa totp enable"
internal/version/       build info set via -ldflags
```

## Use

```sh
hk init --server https://hearthkey.example    # first run: prints a link to the web UI to create the admin account, then logs in
hk init --server https://hearthkey.example --email erik@example.com --password-stdin --setup-token hks_…   # headless; the token only where the server asks for one
hk login                        # prints a link and a code; approve this terminal in the web UI, the token is stored
hk login --email erik@example.com --password-stdin --totp 492031   # scripted, with a second step
hk login --server https://hearthkey.example --client-id 6f1c… --client-secret-stdin   # on a host: store a machine identity instead
hk whoami                       # who the stored token belongs to and when it expires
hk logout                       # revoke the stored session and forget it

hk account show                           # profile, 2-step status, groups and project access
hk account update --display-name "E. K."  # empty string clears it
hk account password                       # masked prompts; --stdin reads two lines instead
hk account email erik@newdomain.example   # the confirmation link goes to the new address, not this one
hk account email --cancel                 # withdraw a pending change
hk account photo set avatar.jpg           # JPEG, PNG or WebP up to 5 MiB; "-" reads standard input
hk account photo rm
hk account sessions                       # marks the session this command is using
hk account sessions revoke a41c9e2f       # any unambiguous prefix of the id
hk account sessions revoke --others -y
hk account mfa                            # the second steps on the account, and how many recovery codes are left
hk account mfa totp enable                # draws the QR code to scan; --no-qr prints the key and the otpauth:// URI
hk account mfa totp disable -y
hk account mfa recovery-codes regenerate -y   # ten new codes, printed once; offers to save them mode 0600
hk account passkeys                       # name, id, synced or device-bound, when added and last used
hk account passkeys add                   # prints the link to the web UI: only a browser can register one
hk account passkeys rename ThinkPad "Work laptop"
hk account passkeys rm c2a9f01b -y

hk projects create "Billing service" --env dev --env prod=Production --use   # dev, staging, prod by default
hk projects                                   # table of your projects, roles, environments (--all: every project; --search, --limit, --cursor)
hk projects use homelab --env prod            # the default project (and environment), by slug or id
hk projects update homelab --name "Home lab"  # rename, re-slug or describe
hk projects update billing-service --org acme # move it into an organization; --no-org moves it out
hk projects update homelab --color teal --secret-overwrite error --default-envs dev,staging   # colour and the two secret settings
hk projects rm homelab --confirm homelab      # soft delete; --confirm must repeat the slug, -y alone is not enough
hk envs create qa --name QA --position 2      # a project's environments, in position order
hk envs move qa --before prod                 # or --after ENV, or --position N
hk folders create /jellyfin/db                # the project's one tree, shared by every environment; makes missing parents
hk folders list --tree                        # the whole hierarchy from one recursive call; counts span every environment
hk folders --search db --limit 20             # folders under PATH (the root by default) whose name contains "db"
hk folders mv /jellyfin/db /media/jellyfin/db # renames or moves; every environment's secrets go with it
hk folders rm /jellyfin -r                    # refuses a folder with anything in it, in any environment, unless -r

hk secrets set jellyfin/DB_PASSWORD           # masked prompt; or pass VALUE, --from-file, or pipe stdin
hk secrets set jellyfin/db/PASSWORD --create-folders   # makes the folders in the address on the way
hk secrets set jellyfin/API_KEY --add         # an add, not an upsert: a key already there gets the project's --secret-overwrite answer
hk secrets get jellyfin/DB_PASSWORD           # the value and nothing else, for $(...)
hk secrets get jellyfin/DB_PASSWORD --version 1
hk secrets                                    # table of the root folder: paths, keys, versions, comments, values
hk secrets list --path /jellyfin -r           # one folder and everything beneath it
hk secrets list --path /jellyfin --hide-values     # or: hk config set hide-values true
hk secrets list --path /jellyfin --search API --limit 50   # keys containing "API"; --limit and --cursor take one --path
hk secrets history jellyfin/DB_PASSWORD       # who wrote each version and when
hk secrets mv jellyfin/DB_PASSWORD shared/DB_PASSWORD  # a different folder, same key; mv never creates folders
hk secrets diff staging prod --path /api      # which keys exist and whether their values differ; never prints one
hk secrets rm jellyfin/DB_PASSWORD --yes

hk identities create jellyfin                 # prints the client id and secret once; starts with no access
hk identities                                 # table of names, client ids and last logins (--search, --limit, --cursor)
hk members add --identity jellyfin --role no-access -p homelab  # then grant a project role or a narrower rule
hk identities rename jellyfin media
hk identities rotate media --yes              # new client secret; the old one stops working
hk identities rm media --yes                  # also revokes its tokens

hk users invite dana@example.com --group platform --grant billing-service=developer   # prints the invite link once
hk users                                      # table of names, emails, roles, status, second factor, last login
hk users list --status invited --search example.com --limit 20   # also --role admin|member, --cursor
hk users show dana@example.com
hk users update dana@example.com --role admin
hk users disable dana@example.com --yes       # can no longer sign in; access and history are kept
hk users reset-password dana@example.com --yes    # prints a new one-time link
hk users reset-mfa dana@example.com --yes     # clears their authenticator, passkeys and recovery codes
hk users rm dana@example.com --confirm dana@example.com   # anonymises permanently; disable is usually what you want

hk groups create ops --role member            # an instance role everyone in the group holds
hk groups                                     # table of names, slugs, instance roles and member counts (--search, --limit, --cursor)
hk groups show ops                            # members, and the projects the group reaches with its roles there
hk groups show ops --search dana --limit 20   # --search, --limit and --cursor page the members
hk groups add ops --user dana@example.com --identity jellyfin
hk groups remove ops --identity jellyfin --yes     # takes members out; the group itself stays
hk groups update ops --role none              # clears the instance role, keeping the group and its members
hk groups rm ops --yes                        # lists the projects that will lose it, then deletes it

hk instance show                              # instance id, mail, passkeys, require-mfa, hidden-roles, organizations on or off, who may create projects
hk instance set require-mfa everyone --yes
hk instance grant --user dana@example.com --permission project:create --for 7d   # also identity:create, organization:create
hk instance privileges                        # --limit, --cursor

hk orgs create Acme --admin ops@acme.example  # an organization, its first admin invited by email (needs organizations on)
hk orgs                                       # your organizations (--all: every one, for instance admins)
hk orgs show acme                             # your roles there, and what it owns
hk orgs policy set acme --require-mfa everyone --session-max 7d --external-members=false
hk orgs guardrails add acme prod-human-only --applies-to identities --rules guardrail.json
hk orgs guardrails update acme prod-human-only --applies-to all   # also --slug, --name, --description, --rules
hk users invite --org acme dana@acme.example --role member   # a user the organization owns
hk members add --org acme --group platform --role no-access --project-role viewer   # viewer in every Acme project
hk users transfer sam@example.com --org acme  # instance admins: move a user (or identity, group) in; --no-org moves it out

hk roles                                      # the project's roles, built-in ones marked, hidden ones flagged (--search, --limit, --cursor)
hk roles show jellyfin-operator               # its rules as a table; --json prints the document alone
hk roles create jellyfin-operator --edit      # write the rules in $EDITOR; --file and --from also start one
hk roles hide viewer                          # stop offering a built-in role in this project
hk members                                    # who is in the project, with roles, privileges and how they got them
hk members list --type user --role developer --search dana   # --role counts roles held through a group; --limit, --cursor
hk members add --user dana@example.com --role developer --for 4h
hk members grant --identity jellyfin shared-tz --read /shared/TZ --env prod   # one rule of their own
hk members privileges --identity jellyfin     # the rules granted to them alone (--limit, --cursor)
hk members revoke --identity jellyfin shared-tz -y
hk access check --user sam@example.com --action readValue prod:/jellyfin/DB_ROOT_PASSWORD  # exits 0, 1 or 2
hk access list --user sam@example.com         # every rule they have, and where each one comes from

hk run --path /jellyfin --path /shared -- /jellyfin/jellyfin    # exec with DB_PASSWORD, API_KEY, TZ in the environment
hk run --path /jellyfin -r -- docker compose up -d jellyfin     # or wrap whatever reads the environment
hk export --path /jellyfin -r --output /run/hearthkey/jellyfin.env  # dotenv file, mode 0600, replaced atomically
hk export --path /dev --format shell | source /dev/stdin        # also json, yaml, ini
hk status                       # server version, health, whether setup is still needed
hk status -o json               # every command supports --output json
hk config set server https://hearthkey.example          # your default server
hk config set server https://hearthkey.example --local  # this directory's server, in .hearthkey.json
hk config set project homelab                           # the project commands act in
hk config set environment prod --local                  # the environment, beside the code
hk config set paths /jellyfin '/jellyfin/{host}' --local   # the folders hk run and hk export read here
hk config show
hk completion zsh               # shell completions (fang)
hk man                          # man page (fang)
```

## Paging

Every list command prints the whole list by default, following the server's pages to the end. `--limit N` stops after N rows (however many server pages that takes) and `--cursor CURSOR` starts where an earlier run stopped. When there is a page before or after the rows shown, the table on standard output is followed, on standard error, by where those rows sit in the list and the commands that print the pages beside them, with every flag you gave and `--cursor`:

```
Showing 51–100 of 132 projects. Previous page:
  hk projects list --limit 50 --cursor eyJzIjoiYWxwaGEifQ
Next page:
  hk projects list --limit 50 --cursor eyJzIjoiYmlsbGluZyJ9
```

The range holds however the run started, `--cursor` included. The previous page is offered for a `--limit` of up to 1000, the most one server page holds; without `--limit`, or with a larger one, there is no single page before the rows, so only the next page is.

A cursor belongs to the filters it was issued under, so keep them the same; the printed commands do. With `-o json` every list command prints `{"<rows>": [...], "nextCursor": "…" | null, "totalCount": 132, "offset": 50, "prevCursor": "…" | null}`, whether or not it was limited, and nothing on standard error; `offset` is how many rows come before the first one and `prevCursor`, with the same `--limit`, starts the page before. `hk groups show` puts `members` and those four fields beside the group's own, and `hk access list`, which composes its rules from several listings, prints `{"rules": [...], "nextCursor": null, "totalCount": n, "offset": 0, "prevCursor": null}` and takes no paging flags. `--search TEXT` narrows a listing on the server, so it is honest about rows on pages not yet fetched. `hk envs`, `hk account sessions` and `hk account passkeys` are short and unpaged.

## Which project and environment

A project has one folder tree, shared by all of its environments, and each environment keeps its own secrets in those folders. So every `secrets`, `run` and `export` command acts in a project and an environment, while `folders` (like `envs`, `roles` and `members`) acts on the project alone and takes no `--env`: `folders rm -r` deletes the secrets of every environment under the folder, and `folders list` counts them across environments. Both are resolved the same way, first match winning:

1. `-p, --project` and `-e, --env`, registered on the commands that use them and not on the root.
2. `HEARTHKEY_PROJECT` and `HEARTHKEY_ENVIRONMENT`, the way a container is told.
3. `project` and `environment` in `.hearthkey.json`. Every one from the working directory up is read, and the nearest that names a setting gives it, so a file in a subdirectory holds only what differs there. The file keeps the project's id beside its slug, and the two always come from the same file, so a project someone renames still resolves.
4. The same keys in the user config, which also keeps the id beside the slug (`hk projects use homelab`, or `hk config set project homelab` for a plain slug with no id).
5. With nothing naming a project and exactly one membership, that project.

`hk projects use PROJECT [--env ENV] [--local]` is the everyday way to set layer 3 or 4: it looks the project up, so a slug or an id both work, and `--local` writes `.hearthkey.json` instead of the user config. `hk projects create --use` does the same right after creating one.

Nothing guesses an environment: a command that needs one and finds none fails with the project's environments listed. A caller who belongs to no project at all is told to create one. `hk whoami` prints the instance role, how the session signed in, and the project and environment that would be used.

An address is a folder path and a key joined by `/`, with or without the leading slash: `jellyfin/DB_PASSWORD`, `/jellyfin/db/PASSWORD`, or `TZ` for the root folder. `secrets set` writes into a folder that exists; a missing one fails with `folder_not_found` naming the first missing level, and `--create-folders` makes them on the way. `secrets mv` moves this environment's copy of a secret into a different folder, keeping its key; a `NEW_ADDRESS` that also renames the key is refused, since that is a delete and a set, and `mv` never creates the destination folder. `--path` selects one folder, `-r` adds everything beneath it; `secrets list`, `run` and `export` take `--path` repeatably, `secrets diff` takes one.

`login` goes through the browser like a device flow: it prints a link to the web UI and an eight-letter code, you open the link yourself (the CLI never launches a browser, so the code stays in front of you to copy), log in there, type the code to approve the terminal, and the CLI continues on its own. The code is never part of the link, so a link someone else sends you approves nothing; the page also shows where and when the request started. The CLI collects its session by polling the server; the browser never holds the token. `init` uses the same flow on a server with no users yet; the web UI shows the account form first. `init --email` and `login --email`, with `--password-stdin` (or `--password`, which shows in the process list), take a password directly for headless installs. The first login makes its server the default, so `--server` is only needed once; a login to another server leaves the default alone and says how to change it (`hk config set server URL`, or `--local` for one directory).

## The second step

An account can need a second step to sign in: an authenticator app, a passkey, or a recovery code when neither is to hand. The browser login needs nothing extra here, since the browser asks for whatever the account uses. A scripted `login --email` takes the code with `--totp CODE`, or asks for it on a terminal, where a recovery code is accepted as well — a recovery code is never a flag, so it stays out of shell history. Without a terminal and without `--totp`, the login fails with `mfa_required` and says to use the browser flow, or a machine identity for a service. An account that signs in with a passkey cannot use the scripted form at all: the ceremony needs a browser.

`hk account mfa` shows what the account has and how many recovery codes are left. `hk account mfa totp enable` sets an authenticator app up from the terminal: it asks the server for a secret, draws the QR code itself (a small encoder in `internal/ui/qr`, so the binary stays dependency-free), reads a code back from the app to prove it works, and prints the ten recovery codes once, offering to write them to `hearthkey-recovery-codes.txt` (mode 0600, replaced atomically). `--no-qr` prints the key and the `otpauth://` URI instead, for a terminal that cannot draw one. `hk account mfa recovery-codes regenerate` issues a fresh set, and the old ones stop working. Passkeys are registered by a browser and the device holding the key, so `hk account passkeys add` prints the link to the account page's Security section rather than pretending to register one; `list`, `rename` and `rm` work from here. Everything that changes a second step is a protected route: the server answers `step_up_required`, the CLI asks for the current password (and a code, when it says so) and retries once, which covers the following ten minutes.

## Who may do what

Access in a project is roles plus privileges. A role is a named list of rules — on a subject (`secrets`, `secret-folders`, `environments`, `member`, `identity`, `groups`, `role`, `project`) these actions are allowed, or forbidden, wherever the conditions hold (`environment`, `secretPath` and `secretName` on `secrets`; `secretPath` alone on `secret-folders`, since a folder is in no environment) — and forbid wins over allow whichever role a rule came from. Every project has the built-in `admin`, `member` (which the web UI calls developer, so `--role developer` is accepted for it), `viewer` and `no-access`. Built-in roles cannot be edited, only hidden: `hk roles hide viewer` stops offering it in this project, memberships that hold it keep it, and a role the instance hides shows as `hidden (instance)` and cannot be shown again from here. Custom roles are JSON documents: `hk roles create SLUG --file rules.json`, `--from` another role, or `--edit` to write them in `$EDITOR`, which reopens the document with the server's reason as a comment at the top when it refuses it. `hk roles show ROLE --json` prints the document alone, ready to pipe back into `--file -`.

`hk members` gives a user, an identity or a group roles in the project, each optionally temporary with `--for 4h`. Beside their roles, a member can hold additional privileges of their own: `hk members grant --identity jellyfin shared-tz --read /shared/TZ --env prod` builds one rule on `secrets`, splitting the glob at its last slash into a folder glob and a key glob, so `/shared/TZ` is that one key and `/shared/**` is everything under `/shared`. `--read` grants `describeSecret` and `readValue`, `--write` adds `create`, `edit` and `delete`, and anything richer goes in with `--file`. Here `--env` is the rule's own condition, not an environment to work in: `hk members` and `hk roles` take `--project` only.

`hk access check` answers one question about one member — may they do this, here — and prints the rules that decided it. It exits 0 when the action is allowed, 1 when it is denied and 2 when it could not ask at all, so a script can gate on it. `hk access list` prints every rule a member has, from their own roles, from the roles a group gives them and from the privileges of both, with where each one came from; a grant that has run out is left out, since it grants nothing, and `hk members privileges` still shows it.

## Organizations

An organization (optional: the server turns organizations on with `HEARTHKEY_ORGANIZATIONS=true`, and `hk instance show` says whether it has) owns projects, users, machine identities and groups, and its admins run them without being instance admins. `hk orgs` creates, shows, renames and deletes organizations, lists their projects, and sets their policy and guardrails; the rest of the CLI reaches into one with `--org ORG`:

- `hk users`, `hk identities` and `hk groups` act on its own people, identities and groups instead of the instance's. A user an organization owns acts on that organization without saying so; there is no saved organization otherwise. `hk users list --org acme` marks its external members, users from outside who hold a membership in it or one of its projects (`--external` lists only them, `--external=false` only its own); their accounts stay the instance's, so the organization removes their memberships rather than changing them. Its groups can seat instance-level people and identities too, named by email and name like its own. `hk groups show` lists each project a group reaches with `VIA` `direct` or `org acme`, the latter for the project roles its organization membership gives it in every project, so a project reached both ways is listed twice.
- `hk members`, `hk roles` and `hk access` act on the organization itself instead of a project (`--org` and `--project` exclude each other). An organization membership holds an organization role, `admin`, `member` or `no-access`, and with `--project-role` project roles that apply in every project it owns. `hk members grant --org acme … --permission project:create` (or `identity:create`) grants one of its own permissions; `--read`, `--write` and `--file` grant rules in all its projects. `hk members list --org acme --external` lists only the memberships of principals from outside it. Its custom roles are listed in each of its projects as `org acme` and are changed only with `--org`.
- In a project the organization owns, `hk members list` shows those as inherited rows (`INHERITED`, and `VIA` reading `org acme` or `org acme, group platform`), changed only through the organization, and `hk access check` and `hk access list` name what comes from it, its guardrails included.
- `hk projects create --org` and `hk projects update --org` / `--no-org` move a project in and out, and `hk projects list` names each one's organization; a project moves between two organizations in two steps, as `transfer` moves a principal. It moves out once no direct member is the organization's own or holds one of its custom roles.

The policy binds everyone acting in the organization or its projects: two-step verification (`off`, `admins` or `everyone`), how old a session or an identity token may be, whether outsiders may be added, and which built-in project roles its projects offer. Durations are written `30m`, `8h`, `7d` or `2w` and can only shorten the instance's own limits; `default` goes back to them. A session the policy refuses gets `mfa_required_by_organization`, `organization_session_expired` or `organization_token_expired` there and keeps working everywhere else, and the CLI says how to sign in again. Two-step verification is required by the instance or by an organization, never by a single project; `hk projects show` says which level requires it of you.

While organizations are off, those that exist keep working and can be dismantled, but writes that add to one answer `organizations_disabled`, and the CLI names the server setting. `hk orgs` notes the same under its listing.

## Getting secrets into a service

`hk run` and `hk export` fetch every readable secret in the `--path` folders of one environment and turn each key into an environment variable: the variable is named by the key alone, whichever folder it came from, with any `.` or `-` turned into `_`. So `/jellyfin/db/PASSWORD` is `PASSWORD` under `--path /jellyfin -r`, the same name it would have under `--path /jellyfin/db`. When two `--path` values supply the same name the later one wins and a warning on stderr names the key; two folders reached by one `-r` have no later path to decide between them, so that clash is an error rather than a coin toss. So is a name that is not a valid variable name (the server's default key policy never produces one, but a relaxed policy or a hostile server can), and a name that would change how the command loads code or runs: `PATH`, `LD_*`, `DYLD_*`, `BASH_ENV`, `ENV`, `IFS`, `PROMPT_COMMAND`, `PYTHONPATH`, `NODE_OPTIONS`, `PERL5OPT`, `JAVA_TOOL_OPTIONS` and their kin. A key the server's own policy flags rather than refuses (a check the operator set to warn) is not saved by `hk secrets set` until it is run again with `--acknowledge-warnings`; the first run prints the findings. A name that belongs to the session rather than the service (`HOME`, `USER`, `LOGNAME`, `SHELL`, `TERM`, `PWD`, `EDITOR`, `MAIL`, `DISPLAY`, `LANG`, `XDG_*`, `LC_*`) is left out with a warning on stderr and everything else is injected; use a different key if you really mean it. `run` then replaces itself with the command, so signals and the exit code pass straight through and the values never touch a disk; its own credentials (`HEARTHKEY_TOKEN`, `HEARTHKEY_CLIENT_ID`, `HEARTHKEY_CLIENT_SECRET`) are dropped from the command's environment unless `--pass-credentials` is given, for a command that runs `hk` itself. `export` writes the same variables as a file, to stdout or with `--output FILE` (created mode 0600 and swapped in atomically); `--format` picks dotenv, json, yaml, ini or shell.

In a container the CLI logs in as a machine identity: set `HEARTHKEY_SERVER`, `HEARTHKEY_PROJECT`, `HEARTHKEY_ENVIRONMENT`, `HEARTHKEY_CLIENT_ID` and `HEARTHKEY_CLIENT_SECRET` (the last two from `hk identities create`) and every command uses a one-hour token from them instead of a stored session, in the project and environment the first two name. `HEARTHKEY_TOKEN` still wins when set. Keep the two credentials in the compose project's `.env` (mode 0600) and reference them as `${JELLYFIN_CLIENT_ID}` and `${JELLYFIN_CLIENT_SECRET}` below. If the server's certificate comes from Caddy's internal CA, mount its root certificate into the container and point `SSL_CERT_FILE` at it; the CLI is a Go binary and honours that variable.

Three ways in, all supported. Pick per service; the derived image is the reference because it is the only one where the values never exist outside the process that uses them.

### 1. Derived image

Two lines on top of the upstream image, restating its entrypoint and command after `--`. Find them with `docker image inspect jellyfin/jellyfin --format '{{.Config.Entrypoint}} {{.Config.Cmd}}'`.

```dockerfile
# jellyfin/Dockerfile
FROM jellyfin/jellyfin
COPY --from=ghcr.io/hearthkey/hearthkey-cli:latest /hk /usr/local/bin/hk
ENTRYPOINT ["hk", "run", "--path", "/jellyfin", "--path", "/shared", "-r", "--", "/jellyfin/jellyfin"]
```

```yaml
services:
  jellyfin:
    build: ./jellyfin
    environment:
      HEARTHKEY_SERVER: https://hearthkey.lan
      HEARTHKEY_PROJECT: homelab
      HEARTHKEY_ENVIRONMENT: prod
      HEARTHKEY_CLIENT_ID: ${JELLYFIN_CLIENT_ID}
      HEARTHKEY_CLIENT_SECRET: ${JELLYFIN_CLIENT_SECRET}
```

The process starts with `PASSWORD`, `API_KEY` and `TZ` in its environment, and without `HEARTHKEY_CLIENT_ID` and `HEARTHKEY_CLIENT_SECRET`: `hk run` removes its own credentials before handing over. Images that boot through an init script (s6, linuxserver) put that script after `--` and work the same way. The cost is owning a tag: when upstream moves its binary, the Dockerfile breaks loudly at start. Rotation: restart the container.

### 2. Exported file

For images you will not rebuild, or tools that want a config file. In the stack, an init service runs the CLI image and writes the file into a directory under `/run` on the host, which is tmpfs on any systemd host; the service mounts the same directory read-only and starts only after the export succeeded.

```yaml
services:
  jellyfin-secrets:
    image: ghcr.io/hearthkey/hearthkey-cli:latest
    environment:
      HEARTHKEY_SERVER: https://hearthkey.lan
      HEARTHKEY_PROJECT: homelab
      HEARTHKEY_ENVIRONMENT: prod
      HEARTHKEY_CLIENT_ID: ${JELLYFIN_CLIENT_ID}
      HEARTHKEY_CLIENT_SECRET: ${JELLYFIN_CLIENT_SECRET}
    command: ["export", "--path", "/jellyfin", "--path", "/shared", "-r", "--output", "/run/hearthkey/secrets.env"]
    volumes: ["/run/hearthkey/jellyfin:/run/hearthkey"]
  jellyfin:
    image: jellyfin/jellyfin
    depends_on:
      jellyfin-secrets:
        condition: service_completed_successfully
    volumes: ["/run/hearthkey/jellyfin:/run/hearthkey:ro"]
```

Use a host directory, not a named volume with tmpfs options: Docker mounts such a volume when its first container attaches and unmounts it when the last one exits, so an init container that finishes takes the file with it. The file is created mode 0600 by the user the init service runs as (root in the CLI image); add the same `user:` to both services when the target runs unprivileged. `--format ini`, `yaml` or `json` suit tools that read a config file instead of a dotenv.

On the host, the same command in a systemd unit writes an env file before compose starts, for `env_file:` in the compose file. Remember that `env_file` contents show in `docker inspect`.

```ini
[Service]
EnvironmentFile=/etc/hearthkey/jellyfin.creds
ExecStartPre=/usr/local/bin/hk export --path /jellyfin --path /shared -r --output /run/hearthkey/jellyfin.env
ExecStart=/usr/bin/docker compose -f /opt/jellyfin/compose.yml up
ExecStop=/usr/bin/docker compose -f /opt/jellyfin/compose.yml down
```

`/etc/hearthkey/jellyfin.creds` holds the `HEARTHKEY_*` variables (server, project, environment and the two credentials), mode 0600. Rotation: re-export, then restart.

### 3. Wrapping on the host

`hk run` wraps the thing that starts the container instead of the container's own process. Compose reads the wrapper's environment, so the service lists the names it wants and nothing is written down. Right for unmodified images and for anything that is not a container at all.

```sh
hk run --path /jellyfin --path /shared -r -- docker compose up -d jellyfin
```

On a host that runs a few compose stacks, two things shorten that to `hk run -- docker compose up -d`. Log the host's machine identity in once, which stores its client ID and secret for the server the way `hk login` stores a session (the secret comes from standard input, never a flag):

```sh
hk login --server https://hearthkey.example --client-id 6f1c… --client-secret-stdin < secret
```

And put a `.hearthkey.json` beside each compose file naming the folders it reads; `{host}` is the machine's short hostname, so one file serves every host and a host's own values, read last, win:

```json
{"paths": ["/shared", "/jellyfin", "/jellyfin/{host}"]}
```

A `.hearthkey.json` at the top of the repository can name the server, project and environment once for every stack below it. A folder that does not exist yields nothing, so a host without values of its own needs no folder.

```yaml
services:
  jellyfin:
    image: jellyfin/jellyfin
    environment: [PASSWORD, API_KEY, TZ]      # bare names pass through from the host
```

In a systemd unit this is the `ExecStart` line, with the identity credentials in an `EnvironmentFile` of mode 0600:

```ini
[Service]
EnvironmentFile=/etc/hearthkey/jellyfin.creds
ExecStart=/usr/local/bin/hk run --path /jellyfin --path /shared -r -- /usr/bin/docker compose -f /opt/jellyfin/compose.yml up
```

The values are fixed into the container's configuration at creation, so they show in `docker inspect` and a plain restart keeps the old ones. Rotation: `up --force-recreate`.

| | Derived image | Exported file | Wrapping on the host |
| --- | --- | --- | --- |
| Changes to the image | Two lines | None | None |
| Where the values live | The process environment | A file on tmpfs, plus the container config with `env_file` | The container config |
| Shown by `docker inspect` | Only the identity credentials | With `env_file` yes; with a mounted file no | Yes |
| Picks up a rotated value on | Container restart | The next export | `up --force-recreate` |
| Needs on the host | Nothing | The CLI, or the CLI image | The CLI |

The CLI image is a static `/hk` on `scratch` with CA certificates and its licence at `/LICENSE`, nothing else (`make image`, or the Dockerfile). CI pushes it to `ghcr.io/hearthkey/hearthkey-cli` on every push to `main` as `dev` and `sha-<commit>`; release tags publish the version, `major.minor` and `latest`, and a prerelease tag such as `v0.2.0-rc.1` publishes its version only.

## Configuration

The server resolves in this order: `--server`, `HEARTHKEY_SERVER`, a `.hearthkey.json` in the working directory or any parent, the user config file, then `http://localhost:8080`. The project and environment follow the same layers, with the single-membership fallback at the end; see [Which project and environment](#which-project-and-environment).

- `.hearthkey.json` belongs with the code and is safe to commit; it holds the server, project and environment that directory works in, and the `paths` that `hk run` and `hk export` read when given no `--path` (`{host}` in one is the machine's short hostname). Every `.hearthkey.json` from the working directory up is read and the nearest that names a setting gives it, so a file in a subdirectory names only what differs there; `hk config path` lists the files found and `hk config show` says which one gave each setting. Write it with `hk config set server URL --local`, and the same for `project`, `environment` and `paths`; `--local` writes the nearest file, or a new one in the working directory. It can only choose among your stored credentials: a credential from outside the credential store (`HEARTHKEY_TOKEN`, `HEARTHKEY_CLIENT_ID` with `HEARTHKEY_CLIENT_SECRET`, or a password given to `login` or `init`) is sent only to a server named by `--server`, `HEARTHKEY_SERVER` or the user config, and the command stops with an error otherwise. A file that ships with the code could point anywhere, so in CI and containers set `HEARTHKEY_SERVER` beside the credential. A `.hearthkey.json` owned by another user is ignored with a warning, along with any above it, since anyone with an account on the machine could plant one in `/tmp` or a shared parent directory.
- The user config, `~/.config/hearthkey/config.json` (`HEARTHKEY_CONFIG` overrides), holds your default server, project and environment, and the `credentials` backend.
- Credentials never go in either file. A session token, or the machine identity `hk login --client-id` stores for a host, is kept per server in the system keyring (Keychain, Credential Manager, or the Secret Service on Linux); a server keeps one of the two, and `hk login --client-id` refuses while a session is stored, so that `hk logout` revokes it first. Without a keyring, as on most headless machines, they go to `~/.hearthkey/credentials` (mode 0600) and `hk login` says so loudly until you run `hk config set credentials file` to accept it. `keyring` forces the keyring and fails without one. A stored identity's secret goes only to the server it was stored for, and each command trades it for a one-hour token. `HEARTHKEY_TOKEN` supplies a token for CI and scripts without storing it; `HEARTHKEY_CLIENT_ID` with `HEARTHKEY_CLIENT_SECRET` logs in as a machine identity the same way, and both win over anything stored. `hk logout` acts on what is stored: it revokes and forgets a session, and forgets a stored identity, which has no session to revoke. With a machine identity in the environment there is nothing to revoke (and it does not log in just to log out), and a set `HEARTHKEY_TOKEN` is pointed out but left alone.
- A stored session the server no longer accepts is reported as "your session has expired or been revoked; run hk login", not as a bare 401; a rejected `HEARTHKEY_TOKEN` or identity token says which one it was.
- Credentials sent over plain HTTP to anything but loopback draw a warning on stderr, once per command. `--require-tls`, `HEARTHKEY_REQUIRE_TLS=true` or `hk config set require-tls true` turns that into a refusal, for setups where an unencrypted server must never be used by mistake; the browser login is refused the same way, since the session token comes back over that connection.
- `hk config show` prints the effective values and where each came from; `hk config path` prints the file locations.

## Contributing and security

See [CONTRIBUTING.md](CONTRIBUTING.md) for setting up, the checks and how commits are written. Report vulnerabilities privately, as [SECURITY.md](SECURITY.md) describes.

## Build

`make build` produces `bin/hearthkey` and an `hk` symlink. `make install` installs both into `$GOPATH/bin`. Releases use `.goreleaser.yaml` (`make snapshot` for a local dry run).

The server and web UI live in [hearthkey/hearthkey](https://github.com/hearthkey/hearthkey).

## Licence

MIT. See [LICENSE](LICENSE). The release archives and the image carry a copy of it.
