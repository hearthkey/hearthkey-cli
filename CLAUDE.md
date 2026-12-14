# hearthkey/hearthkey-cli

Go CLI for Hearthkey, a self-hosted secrets manager. Binary `hearthkey`, alias `hk`. cobra + charmbracelet/fang + lipgloss. Go 1.26.

## Commands

- `make build`, `make test`, `make lint`, `make fmt`, `make install`.
- CI runs `go vet`, `go test`, golangci-lint v2.13 (which `make lint` silently skips when it is not installed) and a goreleaser snapshot (`goreleaser release --snapshot --clean --skip=publish`).

## Before a pull request

- History is linear: rebase onto `main`, no merge commits. A commit subject is one short imperative line in sentence case with no full stop ("Add …", "Refuse …"), and every commit builds and passes the tests on its own.
- Contributor-facing docs are `CONTRIBUTING.md`, `SECURITY.md` and the templates in `.github/` (`ISSUE_TEMPLATE/`, `pull_request_template.md`); when a check, prerequisite or rule they repeat changes, update them with it.

## Rules

- One command per file in `internal/cmd`. Every command supports `-o json` through `ui.JSON` and text through the `internal/ui` helpers.
- Server strings are untrusted on a terminal: `ui.Table`, `ui.KeyValues`, `ui.Successf` and `api.Error` strip control characters, and anything printed another way goes through `ui.Clean` first, with styling applied after cleaning, never before. `hk secrets get` prints a value byte-exact when piped and through `ui.Escape` on a terminal.
- API calls go through `internal/api`, one file per area holding only the `Client` methods, the error codes they name and their plumbing. Wire types live in `types_<area>.go` and mirror the server's JSON field by field, a field the server sends as null being a pointer; shared shapes are in `types_refs.go` and enum strings in `types_enums.go`. A response is a bare noun, a body sent is an `XRequest` struct with json tags (never a hand-built map, `omitempty` wherever the server reads absence differently from a zero value), and a set of query parameters is an `XFilter`; initialisms are Go's. The `-o json` shapes a command builds for itself stay in `internal/cmd`. A permissions document travels as `json.RawMessage`, so a rule the CLI does not understand round-trips unchanged.
- The server is `--server`, `HEARTHKEY_SERVER`, `.hearthkey.json` (every one from the working directory up, merged by `config.FindLocal` with the nearer file winning each setting and a project's slug and id taken together; shareable settings only; one owned by another uid ends the walk and is not read), the user config (`~/.config/hearthkey/config.json`, or `HEARTHKEY_CONFIG`), then `http://localhost:8080`.
- The project and environment are resolved in `internal/cmd/context.go` (`contextFlags`, `g.resolveContext`, `g.projectFor`): flag, `HEARTHKEY_PROJECT` and `HEARTHKEY_ENVIRONMENT`, `.hearthkey.json`, the user config, then the caller's only project for the project alone. Nothing guesses an environment. `-p` and `-e` are bound on the command groups that need them, never on the root. A saved project keeps `projectId` beside its slug, so a rename still resolves.
- Credentials are never in a config file: `internal/creds` keeps one per server in the system keyring, else `~/.hearthkey/credentials`: a session token, or a machine identity's client ID and secret from `hk login --client-id`, filed under `identity:<server>` so an older release never sends it as a token. `HEARTHKEY_TOKEN` overrides, and `HEARTHKEY_CLIENT_ID` and `HEARTHKEY_CLIENT_SECRET` log a machine identity in from the environment; `g.token` tries those, the stored session, then the stored identity. Commands get a client from `g.client(ctx)`. A credential that did not come from the store goes through `g.allowCredential`, which refuses a server chosen by `.hearthkey.json` and warns about plain HTTP or refuses it under `--require-tls`. Tests call `isolate(t)` for temporary paths and a mock keyring.
- Addresses: `parseAddress` and `cleanFolderPath` refuse an empty, `.` or `..` segment, and `api.Address.urlPath` escapes each segment on its own, so nothing in a key or folder can address another resource. The folder tree is the project's and every environment shares it.
- Paging is one mechanism: an `api.Page` in, an `api.List` out, through `api.pages`. Every list command binds `pageFlags` (or `searchPageFlags`) and ends with `endOf(...)`, whose `-o json` is always the envelope and whose range hint goes to standard error only.
- `hk run` and `hk export` share `g.fetchVars` and `internal/export` and produce identical names. Without `--path` they read `paths` from `.hearthkey.json` (`g.localPaths`, `{host}` being the short hostname), else the root folder; `hk secrets list` ignores `paths`. `export.Map` refuses a name that is not a valid identifier or that a loader reads (`PATH`, `LD_*`, `DYLD_*`, interpreter options) and drops session variables with a warning; the server's key policy is not trusted for this, since the server may be hostile.
- A value crosses the wire only when it is needed: `--hide-values` means no export call, and `hk secrets diff` compares values locally and never prints them.
- A one-time value (an invitation or reset link, recovery codes, a client secret) goes to standard output once with the "not shown again" reminder on standard error. A recovery code is never a flag, and the recovery-code file is written mode 0600 through `internal/atomicfile`.
- A route that can answer `step_up_required` is called through `withStepUp` (`internal/cmd/stepup.go`).
- What needs a real terminal or process (`stepUpPrompt`, `interactive`, `askForCode`, `askYesNo`, `runEditor`, `execve`, `isLoopback`) is a package variable that tests swap.
- `projects rm`, `projects purge` and `envs rm` take `--confirm SLUG`, not `-y`.
- `hk access check` answers with its exit status: 0 allowed, 1 denied, 2 could not ask (`internal/cmd/exit.go`). Every other command exits 1 on failure.
- The built-in project role `member` is shown and accepted as `developer`; an organization's roles (`admin`, `member`, `no-access`) are never aliased.
- Organizations: memberships, roles and access checks take an `api.Container` (`api.InProject`, `api.InOrganization`; `--org` through `contextFlags.bindOrg`), while users, identities and groups use `g.principalClient(cmd)`, scoped to `--org` or else the caller's owning organization. No organization is saved. `root.go`'s `explain` gives the next step for `organizations_disabled` and the organization door's refusals; `api.Status.Features` says whether organizations are on.
- The Dockerfile builds the CLI image: a static `/hk` on `scratch` with CA certificates and `/LICENSE`, entrypoint `/hk`.
- Licensing: MIT (`LICENSE`). The MIT notice must travel with every copy, so the goreleaser archives and the image both include `LICENSE`. No CLA: MIT already lets the maintainer ship contributions under any terms, as long as their notice is kept.
