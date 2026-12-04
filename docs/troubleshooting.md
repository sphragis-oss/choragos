# Troubleshooting

Run `choragos doctor` first: it checks the config (including unknown-key
typos), role binaries on PATH, the control socket, `TERM`, and the sphragis
gateway, and prints one OK/WARN/FAIL line per check.

## Reporting a bug: `choragos doctor --bundle`

`choragos doctor --bundle` writes a timestamped `choragos-debug-*.tar.gz`
next to you (or at the path you pass) with everything a maintainer needs:
the doctor output, build metadata (`version`, os, go), the config,
`.choragos/session.json`, and the event, server, and crash logs. Role
transcripts are excluded by default because agents can echo secrets into
them; add `--transcripts` after reviewing them if the problem needs the
pane history. Attach the bundle to the issue.

Every run's `events.log` starts with a `deck starting` line carrying the
build version, `mode=tui|server`, os, and pid, and logs `app=cli|desktop`
when a client attaches, so a bundle also answers "which build and which
frontend was this?". The desktop app writes its own log to
`~/Library/Logs/Choragos/desktop.log`.

## The deck starts but a role shows "exited" immediately

The role's command failed to start or crashed. Check
`.choragos/logs/<role>.log`: the transcript of what the pane showed is
written there when it closes. Shell aliases do not resolve; set `command`
to the real binary. Restart the role in place with `prefix+R`.

## A role sits at "waiting for input" and its task never starts

The agent is showing a prompt, and the deck will not type over it: a
task line waits in the pane's queue (`injection held` in
`.choragos/logs/events.log`, then `blocked input reported` once the
orchestrator has been told). Focus the pane and answer the prompt; the
queued line follows.

Two prompts account for most cases with claude roles:

- **The trust dialog**, in a folder claude has not run in before. It
  shows right after `serve`, before the role is briefed, and its default
  answer is "No, exit". Choose "Yes, I trust this folder" in each pane
  that shows it; later sessions in that folder skip it.
- **A permission prompt** for a Bash command outside the role's
  `--allowedTools`. Answer it, and add the command to the role's `args`
  so the next session does not stop there.
  Rules match the command text as written, up to the first `*`, so
  `Bash(git status *)` does not cover `git -C /repo status`, and every
  part of a piped or chained command needs its own rule. Read-only
  commands such as `ls`, `cat` and read-only forms of `git` need no rule.
  The matching rules are in the
  [Claude Code permissions reference](https://code.claude.com/docs/en/permissions).

With codex roles the usual two are:

- **The folder trust dialog** ("Trust and continue"), once per folder,
  and the update dialog when a newer codex exists. Answer each in its
  pane; the boot line waits behind them.
- **An approval prompt on every `choragos work-done` or `delegate`.**
  The control commands reach the deck over a unix socket, and codex's
  `workspace-write` sandbox denies that connection
  (`connect: operation not permitted`), so codex asks to run the command
  outside the sandbox. A codex permission profile that allows only the
  deck's socket directory removes the prompt and keeps the network
  closed:

  ```toml
  [[roles]]
  name = "coder"
  command = "codex"
  args = [
    "--enable", "network_proxy",
    "-c", 'default_permissions="choragos"',
    "-c", 'permissions.choragos.extends=":workspace"',
    "-c", "permissions.choragos.network.enabled=true",
    "-c", 'permissions.choragos.network.unix_sockets={"/path/to/choragos-501"="allow"}',
  ]
  ```

  The directory is `$TMPDIR/choragos-<uid>` (print it with
  `echo "${TMPDIR%/}/choragos-$(id -u)"`). All three parts are needed on
  macOS: the socket rule alone never reaches the sandbox
  ([openai/codex#25416](https://github.com/openai/codex/issues/25416)).
  Permission profiles are beta in codex and are ignored when
  `sandbox_mode` is set in `~/.codex/config.toml`; checked on codex
  0.172.0, macOS.

  The simpler alternative opens outbound network to every command the
  role runs, not only to the deck's socket:

  ```toml
  args = ["-c", "sandbox_workspace_write.network_access=true"]
  ```

  Adding the socket directory as a writable root does not help.

A detached session has no pane to look at: `choragos attach` first.

## A claude role's transcript is tiny after a long session

Expected. Transcripts record PTY-visible output, and full-screen agent
TUIs like claude-code repaint in place without ever writing their
history to the terminal, so `.choragos/logs/<role>.log` holds roughly
the last screen no matter how long the role ran. Roles whose output
scrolls (shells, plain CLIs) get complete streamed transcripts. For
agent-TUI roles, audit from `.choragos/logs/events.log`,
`choragos report`, and the delegation `--brief`/`--report` files, or
have workers write their summaries into the report file.

## `delegate failed (is the deck running?)`

The CLI resolves the socket via `$CHORAGOS_SOCK`, then `$XDG_RUNTIME_DIR`,
then the temp dir. It must resolve to the same path the deck bound. Inside
role panes choragos exports `CHORAGOS_SOCK` automatically; from another
shell, export it yourself.

## `bind: invalid argument` on startup

Unix socket paths cap at ~104 characters. Set `CHORAGOS_SOCK` to a short
path such as `/tmp/choragos.sock`.

## Delegation is refused / "dispatch refused: gateway down"

Sphragis is enabled and fail-closed (the default) but the gateway is not
healthy. `ctrl+g` toggles enforcement live, `--sphragis=false` disables it
for a run, `[sphragis] fail_closed = false` keeps routing best-effort.

## ctrl+b does nothing / goes to the wrong program

Inside tmux the default prefixes collide: press `ctrl+b ctrl+b`, or change
one side. See [long-running-sessions.md](long-running-sessions.md).

## I cannot select text with the mouse

The deck captures the mouse for click-to-focus and wheel scrollback. Use
your terminal's override, usually Shift+drag (Alt+drag in some terminals),
to select text.

## A role's status is wrong (stuck on "working" or missing "waiting")

Status is heuristic, based on the agent TUI's visible screen. Extend the
markers per role with `input_prompts` (blocking prompts) and
`chrome_markers` (statusline noise); see
[configuration.md](configuration.md).

## The terminal is garbled after a crash

The deck restores the terminal and SIGTERMs agents even on panic, and
writes the stack to `.choragos/logs/crash.log`; please attach that file to
a bug report. If a hard kill (SIGKILL) left the terminal raw, run `reset`.
