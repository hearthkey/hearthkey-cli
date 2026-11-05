# Security policy

The Hearthkey CLI handles session tokens, machine identity credentials and secret values, so a security report comes before any other work.

## Reporting a vulnerability

Do not open a public issue, discussion or pull request for a vulnerability. Report it privately through GitHub instead: on this repository's **Security** tab, choose **Report a vulnerability** ([direct link](https://github.com/hearthkey/hearthkey-cli/security/advisories/new)). Only the maintainers can see the report, and the fix is worked out in the same private advisory.

A useful report says:

- the version (`hk version`), or the commit if you built from source, and the operating system;
- how the CLI was installed: a release binary, the container image or a source build;
- where credentials were kept (the system keyring, `~/.hearthkey/credentials`, or `HEARTHKEY_TOKEN` and `HEARTHKEY_CLIENT_ID` in the environment);
- what an attacker needs beforehand (control of a server, a planted `.hearthkey.json`, another account on the machine, a position on the network) and what they gain;
- the steps or a proof of concept that reproduces it.

Never include real secrets, tokens or client secrets in a report. Use a throwaway server.

## What happens next

You get a reply in the advisory. Once the problem is confirmed, the fix is developed there, released, and the advisory published with a CVE where one applies. You are credited unless you ask not to be.

## Supported versions

Security fixes go into the latest release only. Before the first release, that means `main`.

## Scope

The CLI treats the server it talks to as untrusted, so in scope are: a credential leaking to a server, a file or a process it was not meant for; a server, a `.hearthkey.json` or a secret's key or value making the CLI write outside where it should, run something, set a variable a loader reads, or rewrite the terminal; and a one-time value (a recovery code, a client secret, a single-use link) being stored or printed where it should not be. A vulnerability in the server or the web UI belongs to the server repository's own policy.
