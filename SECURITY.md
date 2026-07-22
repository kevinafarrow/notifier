# Security Policy

notifier is a personal tool published as-is, with no warranty and no guarantee
of support or fixes (see the disclaimer in the [README](README.md)). That said,
security reports are welcome and appreciated.

## Reporting a vulnerability

**Please do not open a public issue for security problems.**

Instead, report privately through GitHub's
[private vulnerability reporting](https://github.com/kevinafarrow/notifier/security/advisories/new)
("Report a vulnerability" under the repository's **Security** tab). This keeps
the details private until a fix is available.

Please include:

- a description of the issue and its impact,
- steps to reproduce (a minimal proof of concept if you have one),
- the affected version (`notifier version`) and platform.

## Expectations

This is maintained on a best-effort basis in spare time. There is no SLA. I'll
acknowledge reports when I can and address issues as time permits; low-severity
findings may be documented rather than fixed.

## Scope

Relevant areas include, but aren't limited to:

- handling of Pushover credentials (config file at mode 0600, `PUSHOVER_*`
  environment variables),
- what is transmitted to the Pushover API (titles and, on failures/alerts, an
  output tail) and the redaction (`--redact`) / `--no-output` controls,
- the local, unredacted event and undelivered logs under
  `~/.local/state/notifier/`,
- the API endpoint override, which is ignored unless `--debug-endpoint` is
  passed,
- the release pipeline and `install.sh`.

Out of scope: issues that require an already-compromised local account or a
malicious wrapped command (notifier runs whatever command you give it, with your
privileges, by design).
