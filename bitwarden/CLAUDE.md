# bitwarden provider

The provider talks to the REST API of `bw serve`. The unlock key lives only in the memory of that
process, so the vault stays unlocked exactly as long as the process lives.

## How the server is started

`apiServer.ensureRunning` reuses whatever already answers HTTP on port 8087. If nothing
answers, it tries the launchers in order:

1. `systemdLauncher` starts the transient user service `sb-bitwarden-serve` via `systemd-run --user`.
   The server then has its own cgroup and no controlling terminal, so it does not depend on the
   shell, tmux pane or agent that happened to call first. Its output and exit status land in the
   journal: `journalctl --user -u sb-bitwarden-serve`.
2. `detachedLauncher` is the fallback without systemd (macOS, containers). It starts `bw serve` in
   its own session and writes its output to `~/.config/sb.bitwarden/bw-serve.log`.

`Restart=on-failure` brings a crashed server back, but locked: the key cannot be restored without
the master password. Stop the service with `systemctl --user stop sb-bitwarden-serve`.

## Unlocking

The lock check uses `/object/fingerprint/me` (about 3 ms) and asks `/status` (about 70 ms) only when
that fails, to tell locked from logged out.

`Client.init` prompts for the master password only when stdin is a terminal, with three attempts.
Without a terminal it returns `ErrLocked` at once, so scripts and agents fail fast. Prompt and
warnings go to stderr, so stdout stays clean for `$(...)` captures.

The prompt puts the terminal in raw mode and reads keys itself (`prompt.go`). Ctrl-C therefore
arrives as a byte and returns `ErrPromptAborted` through the normal path, which restores the
terminal. Reading with echo off but signals on would let SIGINT kill the process with echo still
off.

## Tests

Everything runs against `fakeAPI` (an `httptest` stand-in for `bw serve`) and fake launchers. No
test needs a real Bitwarden account.
