# Configuration reference

Choragos loads `.choragos.toml` from the working directory (override with
`choragos serve --config <path>`). Without a config it runs the built-in
5-role team. Generate a commented starter with `choragos init`, pick a team
template with `choragos init --template <starter|claude-team|mixed-team|review>`
(or `choragos init --auto` to detect the project and get language-specific roles),
and check a setup with `choragos doctor`.

Unknown keys are reported as warnings on startup (and in
`.choragos/logs/events.log`), so typos never fail silently.

## `[[roles]]`

One table per agent seat. Roles are fixed for the lifetime of the deck.

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `name` | string | required | Unique role name; targeted by `choragos delegate --to <name>` |
| `command` | string | required | Agent binary, resolved on PATH (shell aliases do not resolve) |
| `args` | array | `[]` | Extra argv passed to the command |
| `model` | string | `""` | Appended as `<model_flag> <value>` when set |
| `model_flag` | string | `"--model"` | Flag that passes `model` to the command; set for CLIs that name it differently (e.g. `"-m"`), or `""` for commands that take no model flag (`doctor` warns when `model` is set on an unknown CLI without it) |
| `prompt_template` | string | `""` | Role brief injected at boot and prefixed to delegated tasks |
| `start` | bool | `false` | Marks the orchestrator: receives the delegation protocol and `work-done` reports; exactly one role should set it |
| `input_prompts` | array | `[]` | Extra markers (substring, case-insensitive) that mean "blocked waiting for input", added to the built-ins |
| `chrome_markers` | array | `[]` | Extra markers for TUI chrome lines to drop from the sidebar activity preview |
| `env_allow` | array | `[]` | Switch the role to an env allowlist: baseline vars (`PATH`, `HOME`, `TERM`, `SHELL`, `LANG`, `LC_*`, `XDG_*`, ...) plus these names or `PREFIX_*` patterns |
| `env_deny` | array | `[]` | Strip matching vars (exact or `PREFIX_*`) in either mode; wins over `env_allow` |
| `base_url_env` | array | `["ANTHROPIC_BASE_URL"]` | Env var name(s) that receive this role's gateway URL when the gateway is on; set for non-Anthropic CLIs, e.g. `["OPENAI_BASE_URL"]` |
| `fresh` | bool | `false` | Respawn the role before every delegation, so each task starts with clean agent context; the task waits for the fresh pane's boot, and nothing is lost because tasks travel as files. Check and judge retry rounds keep the pane, so the builder fixes its own attempt in place. Workers only (warned and ignored on the start role). The orchestrator is told to keep a handoff in `.choragos/handoff-<role>.md`; when that file exists it is attached to each task, so decisions and gotchas survive the respawn |
| `worktree` | bool | `false` | Spawn the role in its own git worktree at `.choragos/worktrees/<role>` on branch `choragos/<role>`, so parallel roles never trample each other. The branch is reused across sessions (fast-forwarded to `HEAD` when fully merged, kept as is otherwise) and a live checkout is never reset; injected task and brief paths become absolute for the role. Every `work-done` lands the role's changes as one commit on its branch (`choragos: <task-id> <summary>`, gitignore respected, clean trees skipped), so the branch is a per-task audit trail and the agent needs no git discipline. Requires git and a repository with at least one commit, refused loudly at startup otherwise. Workers only (warned and ignored on the start role). See [design-role-worktrees.md](design-role-worktrees.md) |
| `merge` | string | `"manual"` | How a worktree role's branch lands after accepted work (needs `worktree = true`). `"manual"`: choragos never merges, the branch is yours. `"gate"`: the diff is held at a gate, `v` pages it, `y` merges (`choragos: merge <role> (<task-id>)`, no fast-forward), `n` keeps the branch. `"auto"`: merges at accepted work-done without a gate. Whatever the mode: conflicts abort cleanly and fall closed to a gate naming the paths, a main tree with uncommitted tracked changes refuses the same way, and a diff touching a file some other role owns always faces a human |
| `restart` | string | `""` | `"on-failure"` respawns the role in place when its process exits non-zero (or dies by signal); clean exits and deck shutdown are respected |
| `restart_retries` | int | `3` | Auto-restart budget per role, so a broken command cannot crash-loop; a manual `prefix+R` resets it |
| `timeout` | string | `""` | Wall-clock limit per delegation to this role (Go duration, e.g. `"45m"`); empty disables. The timer starts when the task is delivered (after any approval gate) and clears on the matching work-done |
| `timeout_action` | string | `"notify"` | What a timeout does: `notify` (bell, board `timeout` mark, `on_timeout` hook, one line to the orchestrator; the worker keeps running) or `restart` (SIGTERM the role; auto-restart takes over with `restart = "on-failure"`) |
| `budget` | string | `""` | Session cost cap in USD (e.g. `"5.00"`); needs the gateway and a `[pricing]` table for a cost signal, inert without them. Fires once per session; a reload that raises the cap re-arms it |
| `budget_action` | string | `"notify"` | What a breach does: `notify` (bell, `over budget` on the card, `on_budget` hook, a notice to the orchestrator) or `pause` (all of that plus SIGSTOP via the pause path; resume with `prefix+p`) |
| `approve` | bool | `false` | Human gate: delegations to this role pause in the deck until the user approves (`y`) or rejects (`n`); `v` pages the attached brief in-app, `e` opens it in `$VISUAL`/`$EDITOR`, and a rejection is reported back to the orchestrator |
| `check` | string | `""` | Deterministic gate: shell command (`sh -c`) run on every work-done in the role's worktree (or the workspace when `worktree = false`). Exit 0 passes the work on to `judge` or accepts it; non-zero exit re-delegates the task with the output tail as the critique, burning one of `judge_rounds`; a check that cannot run or times out falls closed to a human gate. The worker's task prompt quotes the command so it can run it first. Empty disables; see `docs/design-check-gate.md` |
| `check_timeout` | string | `"10m"` | Wall-clock limit for one run of `check` (Go duration); the process group is killed and the task falls to a human gate |
| `judge` | string | `""` | Machine gate: name of the role that scores this role's completed work. Each delegation loops builder -> judge -> builder until the judge's score reaches `judge_pass` or `judge_rounds` runs out; any ambiguity (unparseable verdict, judge timeout, judge exit, cap) falls closed to a human gate. Empty disables the loop entirely |
| `judge_pass` | int | `7` | Minimum judge score (1-10) that passes |
| `judge_rounds` | int | `3` | Maximum builder rounds (check failures and judge failures both count) before the loop stops and asks a human |
| `owns_files` | array | `[]` | This role is the sole writer of these workspace-relative files (e.g. `["defects.md"]`). Every role's prompts state the ownership map, and owned files are fingerprinted around each delegation: a change by a non-owner holds that work-done at a human gate (judged delegations fail their loop closed); a change while the owner also had a task in flight only logs and warns, since attribution is ambiguous. Detection, not prevention: an agent can still physically write the file (see `docs/sandboxing.md` for the OS-level wall). Paths must stay inside the workspace, `.choragos/` cannot be claimed, and a file has exactly one owner (load error otherwise) |

Judge loop example: the coder's work is scored by the reviewer and
retried with the critique until it earns an 8, at most three rounds.
`approve` composes: the human approves the first delivery, retries run
without re-approval, and every non-pass outcome comes back as a human
gate (accept the last result or reject). The judge writes its verdict
to a file whose first line must be exactly `VERDICT: <n>/10` (the
injected judge prompt spells this out) and reports it with
`work-done --report`; the deck never parses the judge's terminal. Set
a `timeout` on the judged role's judge so a stuck judge fails closed
instead of waiting forever, and see `docs/design-judge-loop.md` for
the full state model.

```toml
[[roles]]
name = "coder"
command = "claude"
judge = "reviewer"
judge_pass = 8

[[roles]]
name = "reviewer"
command = "agy"     # cross-vendor judging; choragos doctor warns on same-vendor pairs
timeout = "20m"
```

Check gate example: the coder's work must pass the test suite before
the judge spends any tokens on it. The check runs in the coder's
worktree, a failing run comes back to the coder as
`.choragos/check-<task>-r<n>.log`, and the same `judge_rounds` budget
caps both kinds of retry. `check` works without `judge` too: exit 0
accepts the work outright.

```toml
[[roles]]
name = "coder"
command = "claude"
worktree = true
check = "go build ./... && go test ./..."
check_timeout = "5m"
judge = "reviewer"
```

Write-ownership example: QA is the sole writer of the defect ledger, so
the coder cannot close its own bugs and the orchestrator cannot declare
victory while defects stay open. See `docs/design-write-ownership.md`
for the contract and `defects-flow` in the init templates for a full team.

```toml
[[roles]]
name = "qa"
command = "claude"
owns_files = ["defects.md"]
```

Environment isolation example: a reviewer that never sees cloud credentials.

```toml
[[roles]]
name = "reviewer"
command = "claude"
model = "sonnet"
env_deny = ["AWS_*", "GITHUB_TOKEN"]
```

`CHORAGOS_SOCK` (control socket) and `CHORAGOS_TOKEN` (the role's sender
token) are always injected by choragos itself. When
the gateway is enabled, each role also gets its agent URL in the env var(s)
named by `base_url_env` (default `ANTHROPIC_BASE_URL`), so non-Anthropic CLIs
can be pointed at the same gateway:

```toml
[[roles]]
name = "reviewer"
command = "codex"
base_url_env = ["OPENAI_BASE_URL"]

[[roles]]
name = "researcher"
command = "gemini"
base_url_env = ["GOOGLE_GEMINI_BASE_URL"]
```

With the gateway off nothing is injected, exactly as before.

## `[sphragis]`

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `enabled` | bool | `true` | Route agent LLM traffic through the Sphragis gateway |
| `addr` | string | `127.0.0.1:8787` | Gateway listen address |
| `command` | string | `sphragis` | Gateway binary to start or attach to |
| `fail_closed` | bool | `true` | Refuse delegation while the gateway is down |

`ctrl+g` toggles enforcement live; `--sphragis=false` disables it for a run.

The `enabled` default is soft: when you never set it (no config key, no
`--sphragis` flag) and the `command` binary is not in PATH with nothing
listening on `addr`, the deck starts with the gateway off and logs a
warning instead of failing closed. Set `enabled = true` explicitly to
require the gateway and keep the fail-closed guarantee.

When the gateway is on, each role's `ANTHROPIC_BASE_URL` carries an
`/agent/<role>` suffix so the gateway attributes token usage per role
(sphragis >= 0.8). The sidebar cards then show live token counts, and cost
when `[pricing]` is set. Counters reset when the gateway restarts.

## `[pricing]`

Optional. One table per model-name prefix (longest prefix wins), in USD per
million tokens; directions you omit cost 0. With no `[pricing]` the cards
show token counts only.

```toml
[pricing."claude-sonnet-5"]
input = 3.0
output = 15.0
cache_read = 0.3
cache_creation = 3.75
```

## `[keys]`

The prefix chord plus one key per action. Values are bubbletea key names
(`ctrl+a`, `v`, `-`, `tab`, `shift+tab`); a `prefix+` prefix and `minus` are
accepted for herdr-style values. Single-character bindings are
case-sensitive (`R` means shift+r). Defaults:

```toml
[keys]
prefix = "ctrl+b"
split_vertical = "v"
split_horizontal = "-"
close_pane = "x"
focus_pane_left = "h"
focus_pane_down = "j"
focus_pane_up = "k"
focus_pane_right = "l"
cycle_pane_next = "tab"
cycle_pane_previous = "shift+tab"
zoom = "z"
resize_mode = "r"
toggle_sidebar = "b"
restart_role = "R"
reload = "C"
detach = "d"
broadcast = "a"
task_board = "t"
search = "/"
help = "?"
```

See [keybindings.md](keybindings.md) for what each action does.

## `[ui]`

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `auto_focus` | bool | `true` | Focus the agent that receives a delegation, reports back, or blocks waiting for input (never on raw output); any manual focus action pauses it |
| `sidebar` | bool | `true` | Start with the status-card sidebar visible |
| `bell` | bool | `true` | Ring the terminal bell when an agent transitions to waiting-for-input |
| `mouse` | bool | `true` | Capture the mouse for tile focus and wheel scrollback; set `false` to restore terminal-native text selection (no Shift+drag needed) |
| `on_gate` | string | `""` | Command run via `sh -c` (background, non-blocking) when a delegation joins the approval queue; `CHORAGOS_ROLE` and `CHORAGOS_TASK` are in its env |
| `on_input` | string | `""` | Command run via `sh -c` (background, non-blocking) when an agent transitions to waiting-for-input; `CHORAGOS_ROLE` is in its env |
| `on_timeout` | string | `""` | Command run via `sh -c` (background, non-blocking) when a delegation outlives its role's `timeout`; `CHORAGOS_ROLE` and `CHORAGOS_TASK` are in its env |
| `on_budget` | string | `""` | Command run the same way when a role crosses its `budget`; `CHORAGOS_TASK` carries `$<cost> of $<budget>` |
| `viewer` | string | `"pager"` | How `v` opens briefs/reports: `"pager"` renders in-app, `"editor"` opens `$VISUAL`/`$EDITOR` (pager when both are unset). The board and gate `e` always open the editor |

### `[ui.theme]`

Overrides the deck's status colors so it matches your terminal. Values
are ANSI 0-255 palette indices or `#rrggbb` hex; keys you omit keep the
default, and an invalid value warns at startup and keeps the default.

| Key | Default | Colors |
|-----|---------|--------|
| `accent` | `45` (cyan) | Focused tile border, overlay titles, prefix indicator |
| `working` | `42` (green) | Working status dot, gateway-up label, done tasks |
| `waiting` | `214` (orange) | Waiting-for-input status, approval overlay, resize/broadcast indicators |
| `scroll` | `213` (magenta) | Scrollback and search indicators |
| `idle` | `244` (grey) | Idle status dot |
| `dim` | `240` (dark grey) | Unfocused tile borders, exited roles, gateway-off label |

```toml
[ui.theme]
accent = "#7aa2f7"
waiting = "179"
```

Notification hooks reach you when the terminal bell cannot (another
window, another room). A failing hook is logged to `events.log` and
otherwise ignored. macOS example with
[terminal-notifier](https://github.com/julienXX/terminal-notifier):

```toml
[ui]
on_gate  = "terminal-notifier -title choragos -message \"$CHORAGOS_ROLE: delegation awaiting approval\""
on_input = "terminal-notifier -title choragos -message \"$CHORAGOS_ROLE is waiting for input\""
```

The same hooks cover team channels and headless servers; no extra
config surface needed. Hooks inherit the `choragos serve` environment,
so export webhook URLs there instead of committing them to the config
file. TOML literal strings (single quotes) keep the shell quoting sane:

```toml
[ui]
# Slack incoming webhook
on_gate = 'curl -sf -X POST -H "Content-type: application/json" --data "{\"text\":\"choragos: $CHORAGOS_ROLE awaits approval: $CHORAGOS_TASK\"}" "$SLACK_WEBHOOK_URL"'

# Discord webhook
on_timeout = 'curl -sf -X POST -H "Content-type: application/json" --data "{\"content\":\"choragos: $CHORAGOS_ROLE timed out on: $CHORAGOS_TASK\"}" "$DISCORD_WEBHOOK_URL"'

# ntfy.sh push to your phone
on_input = 'curl -sf -d "$CHORAGOS_ROLE is waiting for input" "ntfy.sh/$NTFY_TOPIC"'
```

A `$CHORAGOS_TASK` containing double quotes will break the naive JSON
above; pipe through `jq -Rn` if your tasks carry punctuation. Choragos
Desktop needs none of this: it posts native macOS notifications for
gates and waiting agents on its own.

## `[checkpoints]`

Per-delegation workspace snapshots (git repositories only; see
[design-checkpoints.md](design-checkpoints.md)). Every delegation
snapshots tracked and untracked files (gitignore respected) as a
parentless commit under `refs/choragos/checkpoints/<epoch>-<task-id>`,
before the task reaches the worker. The user's index, HEAD, and
history are never touched. In a non-git directory the deck warns at
startup and runs unprotected.

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `enabled` | bool | `true` | Snapshot the workspace on every delegation |
| `keep` | int | `20` | Newest checkpoints retained; older ones are pruned at session start |

Recovery is post-hoc, from the CLI (no session needed):

```bash
choragos checkpoints              # list: task id, age, target role
choragos rollback T3              # restore files to the state before T3 ran
choragos checkpoints prune        # apply the retention policy now
```

`rollback` restores files (deleting ones the task created) but never
moves HEAD, branches, the index, the stash, or commits a worker made;
ignored files are never touched. It checkpoints the current state
first, so `choragos rollback pre-rollback-T3` undoes it.

## `[roster]`

Orchestrator-driven roster proposals: the orchestrator can ask for a
role the team lacks with `choragos roster add --name <role> --command
<cli> [--arg ...] [--model <model>] [--prompt-template "..."]`.

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `propose` | bool | `true` | Allow the orchestrator to propose roster additions; off removes the ability from its boot context and refuses the verb |
| `approve` | bool | `true` | Pause every proposal at a human gate (`y` applies, `n` rejects with a notice back to the orchestrator); `false` auto-applies, for unattended runs |

An applied proposal is appended to the config file as a `[[roles]]`
block with a marker comment, then the normal reload convergence spawns
it: the file stays the single source of truth, and a later `prefix+C`
cannot silently retire the new role. Proposals are refused on the
built-in config (no file to extend). Add-only by design: removing a
role stays a human decision (edit the file, reload). Every proposal,
approval, rejection, and refusal lands in `events.log`.

## `[metrics]`

A Prometheus text endpoint served by the running deck (see
[design-metrics.md](design-metrics.md)): role state, task and gate
counters, judge and check outcomes, restarts, and, with the gateway in
the path, token burn and cost per role. Names mirror `report --json`,
so a dashboard on the live numbers reconciles with the post-run
report. Labels are role names and fixed enums only; task text, ids
and paths never leave the process.

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `listen` | string | off | `host:port` for `GET /metrics`; port `0` picks a free one (the bound address shows in `choragos ls` and `events.log`) |

```toml
[metrics]
listen = "127.0.0.1:9464"
```

There is no auth or TLS: bind to loopback and let a local Prometheus,
Grafana Alloy, OTel Collector, or Datadog agent scrape it. A port that
cannot be bound warns in `events.log` and the deck runs without
metrics; `choragos doctor` tries the bind up front. Token and cost
series are absent, never zero, when the gateway or the `[pricing]`
table is off. Counters restart at zero on `serve --resume`; the report
remains the cross-restart view.

## Reloading the config at runtime

Edit the config file, then `choragos reload` (or `prefix+C` in the deck):
the deck re-reads the file it was started with and converges the team on
it by role name. Added roles spawn and get their boot brief; removed roles
are stopped gracefully and disappear from the sidebar and delegation
targets; a changed `command`/`args`/`model`/`model_flag`/`env_*` respawns that role
with the new spec; changed `prompt_template`/`approve`/`restart*` apply
without a restart, on the next task.

The start role (the orchestrator) swaps spec too: it respawns with the
new `command`/`model` and its fresh boot context carries a session recap
(in-flight task ids, pending gates, completed count) built from deck
state, so nothing is lost server-side. To let the agent itself resume
its conversation, add its resume flag (e.g. `--continue`) to `args` in
the same edit. Removing the orchestrator or moving `start = true` is
never applied: the orchestrator always exists.

Guardrails, all reported in `events.log`:

- The orchestrator is not respawned while approval gates are pending
  (their verdicts must land in the process that asked); rerun the
  reload once they resolve.
- A worker with a pending approval gate or an unresolved delegation is
  not respawned; rerun the reload once its work resolves. Removing such
  a role outright is honored (that is an explicit decision).
- Running on the built-in team (no config file) there is nothing to
  re-read, so reload is refused.
- `[keys]`, `[ui]`, and `[sphragis]` changes need a deck restart; only
  `[[roles]]` and `[metrics]` converge live (a changed `listen` reopens
  the endpoint, a removed table closes it).
