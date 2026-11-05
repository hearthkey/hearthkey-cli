# Contributing

Thank you for wanting to help. Issues and pull requests are welcome. For anything larger than a small fix, open an issue first so the approach can be agreed before you spend time on it. Report a security problem privately, as [SECURITY.md](SECURITY.md) describes, never in an issue or a pull request.

## Setting up

You need Go 1.26 and golangci-lint v2.13, which CI runs and `make lint` silently skips when it is not installed. To try a command against a real server, run one locally; the CLI defaults to `http://localhost:8080`.

```sh
make build    # bin/hearthkey and the bin/hk alias
make test
make lint     # go vet, plus golangci-lint if installed
```

`make help` lists the rest. [README.md](README.md) explains the commands, configuration and credential storage, and `CLAUDE.md` lists the rules the code follows.

## Checks

`make lint` and `make test` must pass. CI also builds a goreleaser snapshot (`make snapshot`) to catch a broken release configuration.

## Commits and pull requests

- History is linear: rebase onto `main`, and never merge `main` into your branch.
- Each commit builds and passes the tests on its own. Keep commits small, one change each.
- A commit subject is one short imperative line in sentence case with no full stop: "Add …", "Refuse …", "Keep …".

## How the code is laid out

- One command per file in `internal/cmd`. Every command prints text through the `internal/ui` helpers and supports `-o json`.
- API calls go through `internal/api`, with wire types in its `types_<area>.go` files mirroring the server's JSON field by field.
- Everything the server sends is untrusted on a terminal. Print it through `ui.Table`, `ui.KeyValues` or `ui.Successf`, or clean it with `ui.Clean` first.
- Tokens never go in a config file. Tests call `isolate(t)`, which gives them temporary paths and a mock keyring, so they never touch your real credentials.
- Anything that needs a real terminal or process is a package variable that tests swap. Tests never prompt.

## Dependencies

Explain why a new dependency is needed in the pull request. Dependencies must be pure Go: the CLI ships as a static binary with no cgo, and its image is that binary on `scratch`. Patched or vendored-and-modified dependencies are not accepted.

## Licence

The Hearthkey CLI is MIT-licensed (see [LICENSE](LICENSE)). By contributing, you agree that your contribution is licensed under the same terms.
