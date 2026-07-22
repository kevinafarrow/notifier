# notifier

Wrap a command, keep watching your terminal, and get a **push notification on your phone** when it finishes, fails, or prints something you care about — the instant it happens.

Built for long jobs and unattended runs: a backup that finishes overnight, a scan that might stall, a password spray that must stop the moment an account locks out.

```sh
# ping me when this rsync finishes — or if it stalls for 10 minutes
notifier --idle-timeout 10m -- rsync -av /src/ /backup/

# EMERGENCY alert (repeats until acknowledged) the instant an account locks
notifier --alert-critical '\[LOCKED\]' -- python3 o365spray.py --spray -d corp.com

# fire a notification from your own bash logic
grep -q 'done' out.txt && notifier send --priority high 'enumeration complete'
```

Notifications are delivered via [Pushover](https://pushover.net/) (reliable background push on iOS/Android, works the same from a laptop or a cloud box). notifier is a single static binary for **Linux, macOS, and Windows** (amd64 + arm64) with no runtime dependencies.

---

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/kevinafarrow/notifier/main/install.sh | sh
```

This installs `notifier` (and a short `noti` alias) to `/usr/local/bin` — or `~/.local/bin` if that isn't writable. On a fresh cloud box you can also grab a single binary directly from the [releases page](https://github.com/kevinafarrow/notifier/releases).

From source:

```sh
go install github.com/kevinafarrow/notifier@latest
```

## Setup

You need a free Pushover account, the Pushover app on your phone, and your own Pushover **application token** (register a one-off application in your Pushover dashboard) plus your **user key**.

```sh
notifier init      # prompts for token + user, writes ~/.config/notifier/config.toml (0600)
notifier test      # sends one notification to confirm it reaches your phone
```

On ephemeral cloud boxes, skip the config file and use environment variables instead:

```sh
export PUSHOVER_TOKEN=your_app_token
export PUSHOVER_USER=your_user_key
notifier -- ./long-job.sh
```

Precedence is **flags → environment → config file**.

---

## How it works

`notifier -- <command>` launches your command and passes its stdout/stderr straight through to your terminal, so you still see everything live. Meanwhile it:

- scans each output line against your `--alert` patterns and fires **immediately** on a match;
- captures a tail of the output for the completion notification;
- watches for stalls/overruns via optional watchdogs;
- reports the exit status when the command ends.

notifier is **transparent**: it exits with your command's exact exit code, forwards Ctrl-C/SIGTERM to the whole process tree, and a notification failure never disrupts the wrapped command. Safe to drop into scripts and pipelines.

Everything after `--` is your command, verbatim. Put notifier's own flags **before** the `--`.

### Completion notifications

By default you get a notification on **every** completion:

- **success** → a lean summary (command · exit 0 · duration · host)
- **failure** → the same, plus the last N lines of output (stderr-weighted) so you can see *why* it failed

```sh
notifier -- ./deploy.sh
notifier --tail 20 -- ./flaky-thing        # more output on failure
notifier --no-output -- ./sensitive-thing   # never include command output
```

### Real-time pattern alerts

Scan the live output stream and alert the moment a pattern matches — without waiting for the command to finish. Patterns are [RE2](https://github.com/google/re2/wiki/Syntax) regular expressions (use `(?i)` for case-insensitive).

| Flag | Priority | Behavior |
|------|----------|----------|
| `--alert 'regex'` | High | Bypasses your phone's quiet hours |
| `--alert-critical 'regex'` | Emergency | **Repeats until you acknowledge it** in the app |

Both flags are repeatable. Repeated matches of the same pattern are throttled: the first fires instantly, and further matches within the cooldown (`--cooldown`, default 60s, `0` disables) are folded into a single coalesced follow-up.

```sh
notifier --alert 'ERROR|WARN' --alert-critical '\[LOCKED\]' -- ./scan.sh
```

### Watchdogs (catch hangs)

A stalled command never exits, so a plain completion trigger would wait forever. Watchdogs catch that:

```sh
notifier --idle-timeout 10m -- rsync -av /src/ /dst/      # alert if no output for 10m
notifier --timeout 2h -- ./long-scan.sh                    # alert if it runs past 2h
notifier --idle-timeout 5m --kill-on-timeout -- ./job.sh   # ...and kill it when tripped
```

Both default to *notify-only* (the command keeps running); add `--kill-on-timeout` to also terminate it.

### Ad-hoc notifications

When you'd rather script the condition yourself:

```sh
notifier send "backup finished"
notifier send --priority critical "DATABASE DOWN"
./job; notifier send "job exited $?"
```

---

## Security notes

notifier is built for engagement work, where output can contain client data.

- **Redaction.** `--redact 'regex'` (repeatable, plus a `redact` list in the config file) masks matches with `▓▓▓` in *outgoing* notifications, before anything leaves the machine. Combine with `--no-output` for the strict case.
- **Least data by default.** Successful runs send no output body; only failures include a tail, capped to Pushover's ~1024-character limit.
- **Local event log.** A structured JSONL timeline of runs, alerts, and deliveries is kept at `~/.local/state/notifier/events.log` (mode 0600, unredacted, local-only) for engagement records and delivery debugging. Disable per-run with `--no-log`.
- **Undelivered alerts fail loud.** If a notification can't be delivered after retries, notifier prints a banner and appends the full intended notification to `~/.local/state/notifier/undelivered.log` — it never disappears silently.

---

## Appearance

Terminal output is colorized by default (help, status, banners), auto-disabled when piped, and controllable with `--color auto|always|never`, `NO_COLOR`, and `FORCE_COLOR`. Your wrapped command's own color passes through untouched; if a tool disables color because it's not attached to a terminal, add `--pty` (Unix) to give it one. Phone notifications use light HTML styling (a colored header on failures and alerts).

---

## Command reference

```
notifier [flags] -- <command>     wrap a command (default mode)
notifier send [flags] "message"   fire a one-off notification
notifier init                     write the config file
notifier test                     verify credentials + connectivity
notifier version                  print version
```

Run `notifier -h` or `notifier <subcommand> -h` for the full flag list.

### Config file (`~/.config/notifier/config.toml`)

```toml
[pushover]
token = "your_app_token"
user  = "your_user_key"
# device = "phone"                 # optional: target a specific device
# emergency_retry_seconds = 30     # Emergency repeat interval
# emergency_expire_seconds = 3600  # Emergency give-up time

[defaults]
tail = 10
cooldown_seconds = 60
color = "auto"
# show_hostname = true             # set false if the hostname is client-identifying
# html = true                      # Pushover HTML styling
# log = true                       # local event log
# redact = ['(?i)password=\S+']    # always-on redaction patterns
```

## Cutting a release

Releases are driven by version tags. Pushing a `v*` tag triggers `.github/workflows/release.yml`, which runs the tests, cross-compiles all six platform binaries, and attaches them (plus `SHA256SUMS`) to the GitHub Release. Once that's published, the `install.sh` one-liner above works.

```sh
git push origin main               # publish your commits first

git tag v0.1.0                     # create the version tag
git push origin v0.1.0             # push it → CI builds + publishes the release
```

Use [semver](https://semver.org/) tags (`v0.2.0`, `v1.0.0`, …). The tag name becomes the version reported by `notifier version` (stamped in via `-ldflags`).

To build the binaries locally without cutting a release:

```sh
scripts/build-release.sh v0.1.0    # cross-compiles all platforms into dist/
```

Before depending on a release, run `notifier init` then `notifier test` to confirm a notification reaches your phone.
