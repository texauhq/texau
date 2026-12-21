# Security policy

## Reporting a vulnerability

Please do not open a public issue, discussion or pull request for a security problem.

Report it privately through GitHub: open the **Security** tab of this repository, then **Report a vulnerability**. Only the maintainers can read the report. Include what you found, how to reproduce it, and what an attacker could do with it.

We will acknowledge your report within 3 working days, keep you updated while we work on a fix, and credit you in the advisory unless you prefer otherwise. The advisory is published together with the release that fixes the problem, never before it.

## Supported versions

Only the latest minor release (for example every `0.3.x`) receives security fixes. Self-hosted installs should run a release tag, not `main`, and upgrade when a new one is published (`make upgrade`).

## How a fix is released

- The fix ships as a patch release of the latest minor release.
- The release's `CHANGELOG.md` section has a `### Security` heading with one list entry per fix. The GitHub Release title is then `vX.Y.Z [security]`. The marker is set only when that heading has at least one list entry: an empty heading, an HTML comment, or an entry that only says None, N/A or Nothing does not count (`scripts/changelog-has-security.sh`).
- A GitHub Security Advisory is published with the release. It lists the affected and the patched version ranges, and a CVE is requested through GitHub when the severity is high or critical.
- Watch this repository’s releases and security advisories. To see the security banner, [configure update checks](docs/public/telemetry.md#update-check) on a release build. Only platform admins see the banner. It can take up to a day to appear.

## Scope

In scope: the code in this repository (web app, backend, workflow service, the Docker Compose stack, and the Terraform under `infra/`).

Out of scope: problems in third-party services TexAu connects to (CRMs, AI providers, RichAPI), and denial of service against a self-hosted install from its own network.
