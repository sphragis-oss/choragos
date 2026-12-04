# Control protocol

The deck and the `delegate` / `work-done` / `reload` verbs talk JSON over a
unix socket. This page is the contract: everything a third-party tool needs
to drive a running deck without reading the Go source.

## Socket

Sessions are per working directory. Resolution order (both for the deck and
the CLI verbs):

1. `$CHORAGOS_SOCK`, if set. The deck injects this into every role's
   environment, so agents inside panes always find their own deck.
2. `<runtime dir>/choragos-<uid>/<dir-hash>.sock`, where the runtime dir is
   `$XDG_RUNTIME_DIR` (or the temp dir) and `<dir-hash>` is 8 hex chars of
   the working directory's SHA-256, so one deck per project and paths that
   fit macOS's ~104-byte `sun_path` cap.

Run the CLI verbs from the project directory (or set `$CHORAGOS_SOCK`) so
they resolve the same session. A `<dir-hash>.ui.sock` next to it carries the
`choragos attach` client protocol (internal, versioned separately), and a
`<dir-hash>.json` sidecar feeds `choragos ls`.

The deck listens with file mode `0600` and removes a stale socket from a
crashed run at startup. On macOS, keep overrides short: `sun_path` caps unix
socket paths at roughly 104 characters, and long paths fail with
`bind: invalid argument`.

## Exchange

One command per connection: connect, send one JSON object, read one ack,
close. Both sides put a deadline on the whole exchange (5 seconds), so a
silent peer cannot hang a goroutine or the CLI.

```json
{"cmd":"delegate","to":["coder"],"task":"short label","brief":"/abs/path/brief.md"}
```

The deck replies:

```json
{"status":"ok"}
```

or, when it declines the command:

```json
{"status":"refused","error":"no running role named ghost; nothing was delegated there"}
```

The ack carries the deck's routing verdict: `ok` means the command was
routed (or held at a gate), `refused` means nothing happened and `error`
says why. The CLI verbs exit non-zero on a refusal and print the reason,
so the sending agent sees it. Refusals: the gateway is enforced and down
(delegate and work-done alike; retry the same command later), a delegate
target that does not exist or has exited (the other targets of the same
command are still delivered), a work-done while the orchestrator is not
running, and the sender rules below. `ok` still does not mean "the agent
accepted it". A deck too busy to answer within 3 seconds acks `ok`.

## Sender tokens

The deck starts every role with `CHORAGOS_TOKEN`, a per-role value that
changes with every deck process. The CLI verbs send it as `token`, and
the deck uses it to tell who is talking:

- `delegate` and `roster-add` are accepted from the start role only.
- `work-done` with an `id` is accepted only from the role that task was
  delegated to (the judge, for a judge round).
- A token the deck does not know is refused.
- No token at all is the operator: a human or a script running the verbs
  outside any pane, allowed as before.

This stops an agent from closing another role's task or delegating on
its own by mistake. It is not a security boundary: agents run as your
user and can unset the variable (see the
[threat model](../SECURITY.md#threat-model)).

## Command schema

| Field | Type | Used by | Meaning |
|-------|------|---------|---------|
| `cmd` | string | all | `"delegate"`, `"work-done"`, `"roster-add"`, `"reload"`, or `"handoff"` |
| `to` | string array | delegate | Target role names; one injection per role |
| `task` | string | both | Task text (delegate) or one-line summary (work-done) |
| `brief` | string | delegate | Absolute path to a brief file holding the full task |
| `report` | string | work-done | Absolute path to a report file with the full outcome |
| `done` | bool | work-done | Marks the whole assignment complete |
| `id` | string | work-done | Task id echoed from the delegation, resolves the task-board entry |
| `token` | string | all | Sender token from `$CHORAGOS_TOKEN`; empty means the operator |
| `role_name` | string | roster-add | Proposed role name (letters, digits, `-`, `_`) |
| `role_command` | string | roster-add | Agent CLI the role runs; must resolve on PATH |
| `role_args` | string array | roster-add | Arguments for the command, in order |
| `role_model` | string | roster-add | Model for the role, optional |
| `role_prompt` | string | roster-add | `prompt_template` for the role, optional |
| `next_config` | string | handoff | Absolute config path for the next session; empty keeps the current one |

The CLI verbs validate `brief` / `report` (non-empty regular file) and
absolutize them before sending, so they resolve from any working directory.
Unknown fields are ignored; new fields are always additive.

`reload` carries no other fields: it asks the deck to re-read its config
file and converge the team on it (see
[configuration.md](configuration.md#reloading-the-config-at-runtime)).
It is accepted even while the gateway is down, because it changes the
team, not the work.

`roster-add` (sent by `choragos roster add`) proposes a new role. The
deck validates it (unique sanitized name, command on PATH, a config file
to extend, `[roster] propose` not disabled) and refuses invalid
proposals with an injected reason. Valid ones pause at a human gate
unless `[roster] approve = false`; on approval the deck appends the
`[[roles]]` block to the config file and runs the reload convergence,
so the file stays the single source of truth. The orchestrator hears
the outcome either way. Add-only by design for now: removals stay a
human edit plus `reload`.

Two more field-less verbs exist for session lifecycle: `ping` (liveness,
the ack is the answer; used by `choragos ls`) and `shutdown` (stop the
session and its agents; used by `choragos kill`).

`handoff` (sent by `choragos handoff`) asks the orchestrator to write
`.choragos/handoff-session.md`, then stops the session once the file is
written (or after 2 minutes), stamping the quit snapshot for
`choragos serve --resume` (see
[long-running-sessions.md](long-running-sessions.md#handoff-to-the-next-session)).

## What the deck does with a delegate

1. Refuses the command outright if the sphragis gateway is enforced and
   down (fail-closed): logged as `dispatch refused` in the event log and
   returned to the sender in the ack.
2. If the target role has `approve = true`, holds the delegation in the
   deck's approval overlay (logged as `delegate gated`) until the user
   presses `y` (proceed with the steps below) or `n` (inject a rejection
   notice into the orchestrator instead); `v` pages the attached brief
   in-app and `e` opens it in `$VISUAL`/`$EDITOR`, both leaving the
   gate pending.
3. Assigns a task id (`T1`, `T2`, ...) per target role.
4. Writes `.choragos/worker-task-<role>.md`: the role's `prompt_template`,
   the task id, the task text (pointing at `brief` when given), and the
   `work-done` instructions.
5. Types `Read .choragos/worker-task-<role>.md for your task.` into the
   role's PTY, then a separate Enter. Full prompts travel as files because
   multi-line pastes do not submit reliably in agent TUIs.

Every line the deck types into a running pane goes through a per-pane
queue. A line waits until the role has been sent its boot line and while
the pane shows a permission or input prompt (its Enter would answer the
prompt), and two lines for the same pane are sent at least 400ms apart
so they never merge. A held queue logs `injection held` once; a
restarted role drops its queue. If a typed line draws no output for 3s,
the deck sends Enter once more (`line not submitted` in the event log):
some TUIs read a fast line plus Enter as a paste and keep it unsent.

If the role's process exits or is restarted while the task is open, the
deck closes the task as lost (`task lost` in the event log, `lost` on the
task board) and tells the orchestrator to delegate again if needed. A
lost judge round gates a human instead, like every other judge failure.

For roles with `fresh = true` the deck respawns the role between steps 4
and 5 and holds the injection until the fresh pane finishes booting, so
every task starts with clean agent context; the task file carries
everything the new process needs, so the fresh pane boots straight into
it. Check and judge retry rounds keep the pane: the builder fixes its
own attempt in place. If the
orchestrator maintains `.choragos/handoff-<role>.md` (its boot context
asks it to, per fresh role), the task file also points the fresh worker
at that handoff, carrying decisions and gotchas across respawns.

## What the deck does with a work-done

Routes it to the `start` role: `A worker reports: <summary>` plus
`Full report: read <report>` when a report path was sent. The `id` marks the
matching delegation resolved on the task board (prefix key, then `t`).

## The judge loop (roles with `check` or `judge` set)

When the delegated role declares a `check` or a `judge`, the deck runs
the loop itself and the orchestrator hears only outcomes:

0. With `check` set, the builder's `work-done` first runs the command
   (`sh -c`, in the role's worktree, off the loop thread, bounded by
   `check_timeout`). Exit 0 continues below; non-zero exit re-delegates
   to the builder with the output tail in
   `.choragos/check-<task>-r<n>.log` and burns a round; a check that
   cannot run or times out gates a human. `check` lines in
   `events.log` carry loop id, round, exit and verdict. Without a
   `judge`, exit 0 accepts the work and the orchestrator is told.
1. The builder's `work-done` does not reach the orchestrator; the deck
   delegates a judge round instead (`delegate` logged with
   `from=choragos` and the loop id) whose task file carries the
   original task, the builder's report path, and the verdict contract.
2. The judge writes its critique to the named verdict file, whose
   FIRST non-empty line must be exactly `VERDICT: <n>/10` (integer
   0-10), and reports with `work-done --id <id> --report <file>`. The
   deck parses the file, never the judge's terminal.
3. Score at or above `judge_pass`: the orchestrator is told the task
   passed, with round, score, and verdict path.
   Below: the deck re-delegates to the builder with the critique
   (`judge retry` in the event log) until `judge_rounds` runs out.
4. Fail closed, always to a human gate: cap exhausted, unparseable or
   missing verdict, judge timeout (its role `timeout`, regardless of
   `timeout_action`), or judge exit. The gate shows the reason and the
   last report; approve hands the last result to the orchestrator,
   reject asks it to revise. Rounds and scores are stamped on the task
   board (`r2`, `6/10`), and `judge` lines in `events.log` carry
   loop id, round, score, and verdict.

## Observability

- `.choragos/logs/events.log`: every delegate, work-done, boot injection,
  gateway refusal, and pane exit, as structured slog lines. With the
  gateway on, cumulative per-role token counters are snapshotted into the
  log every 30s and on quit; with a `[pricing]` table the snapshots
  carry the priced `cost`, and a role crossing its `budget` logs one
  `budget exceeded` event with the cap and the action taken. The log
  persists across runs: each run begins at a `deck starting` marker
  carrying the build (`version`), how the session runs (`mode=tui|server`),
  `os`, `go`, and the pid; a later `client attached` line names which
  client took the session (`app=cli|desktop`). A file over 5 MB rotates
  to `events.log.1`, on start and while the deck runs; when the last
  run started before the rotation, `choragos report` reads
  `events.log.1` too, so the run is summarized whole.
- `choragos report`: aggregates that log (or a saved copy passed as an
  argument) into a per-role table of tasks, completions, busy and average
  task time, first and last activity, and token usage; the token column
  reads n/a for roles the gateway never reported. By default the summary
  covers the most recent run; `--all` covers every run in the file.
- `.choragos/session.json`: the deck-state snapshot (task board, task-id
  counter, pending gates, roster order with tombstones, tiling layout),
  written atomically on every board or gate change and on quit, restored
  by `choragos serve --resume` (see
  [long-running-sessions.md](long-running-sessions.md)).
- `choragos report --json`: the same data as one JSON document, for
  scripts and CI. Fields with no data are explicit nulls, never absent,
  and new fields are only ever added:

  ```json
  {
    "start": "2026-07-13T13:13:35.634+03:00",
    "end": "2026-07-13T13:16:05.634+03:00",
    "wall_seconds": 150,
    "dir": "/tmp/demo",
    "open_tasks": 1,
    "roles": [
      {
        "role": "coder",
        "tasks": 2,
        "done": 1,
        "retries": 0,
        "input_waits": 0,
        "input_waited_seconds": 0,
        "busy_seconds": 60,
        "avg_seconds": 60,
        "first": "2026-07-13T13:13:39.636+03:00",
        "last": "2026-07-13T13:14:40+03:00",
        "tokens": {"in": 2000, "out": 300, "cache_creation": 0, "cache_read": 900000},
        "cost_usd": 1.23,
        "budget_usd": null
      }
    ]
  }
  ```

  `retries` counts check and judge retry rounds delivered to the role,
  `input_waits` and `input_waited_seconds` the times and the time it sat
  on a permission or input prompt.
  `tokens` is null for roles the gateway never reported (or with the
  gateway off), `busy_seconds`/`avg_seconds` are null with no completed
  tasks, `first`/`last` are null for roles that never showed activity,
  `dir` is null when the log predates the deck-starting line,
  `cost_usd` is null unless a `[pricing]` table priced the snapshots,
  and `budget_usd` is null unless the run logged a budget-exceeded
  event for the role.
- `.choragos/logs/<role>.log`: each role's plain-text transcript, one
  session per header line with the working directory and start time.
  Over 20 MB it rotates to `<role>.log.1`.
  Lines are appended as they scroll off the live screen (every 15s), so
  long sessions survive in full; the live screen itself is flushed when
  the pane closes. A `--- transcript gap ---` marker means the screen
  was cleared or output outran the capture buffer between flushes.
  The contract is PTY-visible output: choragos records the bytes the
  agent writes to its terminal, nothing else. Full-screen agent TUIs
  (claude-code among them) repaint their viewport in place and never
  emit past content to the PTY, so their transcript is only what was
  last on screen, however long the session ran. That is not capture
  loss, the narrative never existed in the byte stream; for those
  roles the durable record is `events.log`, `choragos report`, and
  the per-task `--brief`/`--report` files.
- The task board overlay shows the live delegation history with brief and
  report filenames per entry.

## Environment contract

Every role's process is started with:

- `CHORAGOS_SOCK`: the deck's control socket (see above).
- `CHORAGOS_TOKEN`: the role's sender token (see Sender tokens).
- The role's agent URL, only when the gateway is enabled, in the env
  var(s) named by the role's `base_url_env` (default
  `ANTHROPIC_BASE_URL`); it carries an `/agent/<role>` suffix so token
  usage is attributed per role.

Roles with `env_allow` / `env_deny` still receive these; see
[configuration.md](configuration.md) for the isolation rules.
