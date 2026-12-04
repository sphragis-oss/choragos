# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.24.5] - 2026-12-04

Typed lines that wait for boot and get submitted, timeout clocks that survive a resume, and codex sandbox guidance.

### Added

- Troubleshooting: codex roles stopping at an approval prompt on every `work-done` or `delegate`, and the codex permission profile that opens only the deck's socket.

### Fixed

- A line whose Enter the agent read as part of a paste sat unsent in its input box (seen with codex at boot); the deck now sends Enter once more when a typed line draws no output for 3s.
- Lines queued for a role before its boot (a `delegate` right after `serve`, a timeout right after `--resume`) were typed into a TUI that was not reading yet and merged with the boot text; the queue now waits for boot, and boot lines keep the same 400ms gap as queued ones.
- After `serve --resume` a task older than its `timeout` fired at once; downtime no longer counts, and a task that had already timed out gets a full window.

## [0.24.4] - 2026-12-03

Boot waits at Codex startup dialogs.

### Fixed

- Codex startup dialogs (folder trust, update) were not seen as prompts, so the boot line was typed into them and its Enter could accept the update; they now hold the boot like any other prompt.

## [0.24.3] - 2026-12-03

Orchestrator notices that survive a prompt.

### Fixed

- Timeout and blocked-worker notices to the orchestrator were dropped when its pane showed a prompt; they now wait in the injection queue and arrive once the prompt is answered.

## [0.24.2] - 2026-12-03

A whole report after a log rotation, the timeout flag on attached clients, and a troubleshooting entry for roles held at a prompt.

### Added
- `docs/troubleshooting.md` covers a role that sits at "waiting for
  input": the claude trust dialog, permission prompts, and how
  `--allowedTools` rules match.
- Desktop: board rows carry `lost` to the frontend. The board does not
  render it yet.

### Fixed
- `choragos report` covers a run whose `events.log` rotated mid-way: it
  reads `events.log.1` when the current file holds no start marker.
- An attached client shows `timeout` on a task that outlived its limit;
  the flag was dropped on the way to the client. A resumed session still
  re-arms the timeout, as the backstop for workers the quit took.

## [0.24.1] - 2026-12-03

Two stalls found by running 0.24.0 with real claude roles: roles quitting at the trust dialog, and a queued delegation nobody heard about.

### Fixed
- The boot prompt is no longer typed into a startup dialog. In a folder
  claude does not trust yet, the injected Enter confirmed the trust
  dialog's default, "No, exit", and every claude role quit three seconds
  after `serve`. The role now waits, shown as waiting for input, until
  the dialog is answered in its pane.
- A delegation that queues behind a prompt the worker was already
  showing is reported to the orchestrator, like a prompt that appears
  mid-task. Before, only `injection held` in `events.log` said so.

## [0.24.0] - 2026-12-03

No silent drops: the deck tells the sender when it declines a command, closes a task whose worker went away, and stops typing over prompts.

### Changed
- `delegate`, `work-done` and `roster add` exit non-zero with the deck's
  reason when the deck declines them: gateway down, a target role that
  does not exist or has exited, no orchestrator to report to. The ack
  gains `"status":"refused"` and `error`; before, every command acked
  `ok` and a refusal only reached `events.log`.
- Roles get a per-role `CHORAGOS_TOKEN`. With it the deck accepts
  `delegate` and `roster add` from the start role only, and a
  `work-done --id` only from the role that owns the task. Verbs run
  without a token (a shell, a script) work as before. Sandbox wrappers
  that pass `CHORAGOS_SOCK` through should pass `CHORAGOS_TOKEN` too.
- Lines the deck types into a pane are queued per pane: they wait while
  the pane shows a permission or input prompt, and go out one at a time,
  so an injected Enter no longer answers a prompt and two notices no
  longer merge into one line.

### Fixed
- A task whose worker exits or is restarted (by hand, by auto-restart,
  or by `timeout_action = "restart"`) is closed as `lost` and reported
  to the orchestrator, instead of staying open forever and blocking
  later reloads of that role. A lost judge round gates a human.
- `events.log` rotates while the deck runs, not only on start, and role
  transcripts rotate at 20 MB.
- The task board's 200-row cap no longer evicts open delegations.

## [0.23.0] - 2026-12-02

Fewer silent stalls and fewer wasted rounds: a worker stuck on a prompt or past its timeout is reported to the orchestrator, and a retry fixes the last attempt instead of redoing it.

### Added
- `report` shows `RETRIES`, `WAITS` and `WAITED` per role, and
  `report --json` gains `retries`, `input_waits` and
  `input_waited_seconds`: check and judge retry rounds, and the times
  and the time a role sat on a permission or input prompt. The deck
  logs `input answered` when a prompt clears.

### Changed
- The orchestrator is told, once per task, when a worker blocks on a
  permission or input prompt, and when a delegation outlives its
  `timeout`. Both lines are dropped when the orchestrator itself shows
  a prompt, so they never answer it.
- Check and judge retry rounds ask for an in-place fix of the blocking
  points, and no longer respawn a `fresh` builder mid-loop.
- The judge writes `Blocking` and `Nits` lists and scores the blocking
  points only; on a re-review it is handed its previous verdict.
- A `fresh` pane boots straight into its held task instead of reading
  the idle brief first.
- Shipped templates: the `--auto` language templates allowlist the
  build, lint and test commands their coder prompt asks for, and coder
  roles carry `timeout = "45m"`.

### Fixed
- Shipped claude roles allowlist the protocol verbs, so `delegate` and
  `work-done` no longer stop at a permission prompt. (#238)
- Checkpoints snapshot when `.choragos` is gitignored. (#240)
- `doctor` warns when a claude judge cannot write its verdict. (#241)

## [0.22.0] - 2026-09-14

See the run while it runs: a Prometheus endpoint on the live deck, so the numbers `report` prints afterwards are scrapeable during the session.

### Added
- `[metrics] listen = "127.0.0.1:9464"`: the running deck serves a
  Prometheus text endpoint at `GET /metrics`, stdlib only. Role state
  (one-hot), tasks delegated, done and timed out, busy seconds,
  restarts, judge and check outcomes, merge outcomes, last judge
  score, open tasks, pending gates by kind, and, with the gateway in
  the path, tokens by direction and cost per role. Names mirror
  `report --json`; labels are role names and fixed enums only. Off
  when the key is absent; a bind failure warns and the deck runs
  without metrics; `doctor` tries the bind and warns on a
  non-loopback address; `reload` reopens a changed `listen`;
  `choragos ls` shows the bound address. `docs/design-metrics.md`
  has the contract. (#221, #222)

## [0.21.0] - 2026-09-05

The first dogfood of the check gate, and what it taught: the judge sees the check's output, gates survive a resume, and a worktree role can read its own critique.

### Added
- The judge is handed the passing check's output: its task file gains
  `The check command passed; its output: read <path>`, pointing at the
  same `.choragos/check-<task>-r<n>.log` the builder gets on a failure.
  A judge round with no check before it is unchanged. (#216)

### Fixed
- Ownership gates and judge fallback gates keep their identity across
  `serve --resume`: `wire.Gate` gains additive `own` and `loop` fields,
  so a resumed ownership gate resolves through the owner path instead
  of the judge fallback wording, and a resumed judge or check gate
  still names its task on accept. (#200, #214)
- The check output path handed to a retrying builder (and now the
  judge) is absolute, so a worktree role whose cwd is not the
  workspace can read it; it was workspace-relative before. (#216)
- The deck's own test suite no longer binds an inherited
  `CHORAGOS_SOCK`: running `go test ./...` as a `check` inside a
  choragos worktree used to take over and delete the live deck's
  control socket (found on the first dogfood run of the check gate).
  (#216)

## [0.20.0] - 2026-09-04

Trust the exit code: a deterministic check gate in front of the judge, Terraform and Helm teams that use it, and a skill that composes the guardrail stack per task.

### Added
- `check` role key: a deterministic gate in front of the judge. The
  command runs via `sh -c` in the role's worktree on every work-done,
  off the loop thread and bounded by `check_timeout` (default 10m).
  Exit 0 hands the work to `judge` or accepts it; a non-zero exit
  re-delegates with the output tail in `.choragos/check-<task>-r<n>.log`
  and burns one of `judge_rounds`; a check that cannot run or times
  out falls closed to a human gate. The worker prompt quotes the
  command so the builder runs it first. `docs/design-check-gate.md`
  has the state model. (#209)
- `init --auto` detects Terraform (`main.tf`, `versions.tf`,
  `terragrunt.hcl`, `.terraform.lock.hcl`) and Helm (`Chart.yaml` at
  the root or under `charts/<name>/`) projects. Both teams put their
  gate in the coder's `check` rather than in prose: `terraform fmt`,
  `init -backend=false` and `validate` (no credentials needed; a
  comment shows the `plan` variant), and `helm dependency update` plus
  `helm unittest --failfast` over every chart found. (#210)
- `.claude/skills/choragos-config`: a Claude Code project skill that
  composes a team for a task in three steps: the nearest `init`
  template as the base, only the risk-driven overrides (worktree and
  `owns_files`, `merge = "gate"` plus `approve`, a cross-vendor
  `judge`, `budget` and `timeout`, a `check`), then `choragos doctor`
  as the only judge of success. (#211, #212)

## [0.19.0] - 2026-08-18

See what ran: version-stamped logs and a one-command debug bundle.

### Added
- Debug-friendly logging: every run's `events.log` header now carries
  the build `version`, `mode=tui|server`, `os`, `go`, and pid; `client
  attached` lines name the frontend (`app=cli|desktop`) via a new
  optional `app` field in the attach hello; per-role transcript headers
  carry the version too. The desktop app writes its own log to
  `~/Library/Logs/Choragos/desktop.log` (5 MB rotation). (#205)
- `choragos doctor --bundle [path]`: writes a debug bundle (tar.gz)
  with the doctor output, build metadata, config, session state, and
  the event, server, and crash logs, for attaching to bug reports.
  Role transcripts stay out unless `--transcripts` is given, since
  agents can echo secrets into them. (#205)

## [0.18.1] - 2026-08-15

### Added
- Desktop: the approval modal now recognizes merge gates, with the
  buttons reading **Merge** / **Keep branch** and the viewer opening
  the diff as **View diff**; judge-fallback gates say **View report**
  for the report the button actually opens. Resolution semantics were
  already correct; the words now match the TUI. (#189, #202)

## [0.18.0] - 2026-08-15

Trust the run, all the way to the merge: per-role worktrees, an audit
trail of deck-authored commits, and the diff held at a human gate.

### Added
- Per-role git worktrees: `worktree = true` spawns a role in its own
  checkout at `.choragos/worktrees/<role>` on branch
  `choragos/<role>`, so parallel roles never trample each other. The
  branch is reused across sessions (fast-forwarded when fully merged,
  kept as is otherwise), a live checkout is never reset, a deleted
  one is pruned and recreated, and injected task, brief, handoff, and
  ownership paths become absolute for the role. Startup refuses
  loudly without git, a repository, or a commit; `choragos doctor`
  reports each role's plan; the orchestrator warns and ignores the
  key. (#189, #196)
- Deck-authored commits: every `work-done` from a worktree role lands
  the role's changes as one commit on its branch (`choragos:
  <task-id> <summary>`, gitignore respected, clean trees skipped,
  signing off so a pinentry can never hang the deck), so the branch
  is a per-task audit trail and the agent needs no git discipline.
  Judge revise rounds commit too. (#189, #197)
- Merge modes and the merge gate: `merge = "gate"` holds each
  accepted task's diff in the approval queue (the reason carries the
  diffstat, `v` pages the full diff, `y` lands a no-fast-forward
  merge commit, `n` keeps the branch), `"auto"` merges without
  asking, `"manual"` (default) leaves the branch to you. Whatever the
  mode: conflicts abort cleanly and fall closed to a gate naming the
  paths, a main tree with uncommitted tracked changes refuses the
  same way, and a diff touching another role's owned files always
  faces a human. Runs after every accepted work-done: plain, judge
  pass, accepted judge fallback, accepted ownership gate. Merge gates
  survive resume. (#189, #198)
- Pre-merge checkpoints: both merge paths snapshot the main tree
  first (`refs/choragos/checkpoints/<epoch>-<task-id>-merge`), so a
  landed merge is one `choragos rollback` away from undone. (#189,
  #199)
- `worktree-flow` init template: the defect-ledger team with the
  coder and the adversary in parallel worktrees and the coder behind
  a merge gate; a worktrees section in `docs/teams.md` and a
  guardrail row in the README. (#189, #199)

## [0.17.0] - 2026-08-14

Sessions that learn: a project memory every orchestrator boots with.

### Added
- Project memory: when a non-empty `.choragos/memory.md` exists, every
  orchestrator's boot context points at it, so decisions, gotchas, and
  conventions carry across sessions instead of being relearned. The
  file is yours: plain markdown, hand-written, hand-edited, and
  committable; delete or empty it to boot stateless. (#190, #191)
- `choragos handoff` feeds the memory automatically: the orchestrator
  is asked to append a short dated entry before writing the handoff
  document, so a deliberate session end leaves its lessons behind. The
  entry stays an enrichment; only the handoff document (or the 2
  minute limit) ends the session. (#190, #193)
- Design note for per-role git worktrees and merge gates
  (`docs/design-role-worktrees.md`): worktree-per-role isolation,
  deck-authored commits per accepted task, and a gated merge back to
  the main tree. Proposal only; nothing changes at runtime yet.
  (#189, #192)

## [0.16.0] - 2026-08-02

Deliberate endings, everywhere a session can end.

### Added
- `bye` wire event: when a session ends on purpose while a client is
  attached (handoff completion, `choragos kill`, SIGTERM), the server
  says goodbye with the reason before exiting. The attached TUI quits
  cleanly and prints `session ended: handoff complete` (with the
  resume hint) or `session ended: shutdown requested` instead of
  reporting a lost connection. Additive under proto 1. (#182, #185)
- Desktop: a **Hand off session** action next to Stop everything,
  behind the same two-click confirm. The orchestrator writes
  `.choragos/handoff-session.md`, the session stops, and the app
  returns to the picker with the handoff goodbye and the resume hint;
  plain shutdowns get the same courtesy. (#183, #186)

## [0.15.0] - 2026-08-02

Sessions that survive their own end: resume after a quit, hand off to
the next team.

### Added
- Session resume: the deck persists its state (task board, task ids,
  pending gates, roster order with tombstones, tiling layout) to
  `.choragos/session.json` on every board or gate change and on quit;
  `choragos serve --resume` (also with `--detach`) brings it back,
  respawning the roles in snapshot order and re-briefing the
  orchestrator with the mid-session recap built from the restored
  board. Corrupt or version-mismatched snapshots, a different config
  path, or a config that dropped a live role refuse loudly instead of
  guessing; roles the config added spawn appended. Agent LLM context
  stays per-agent config (for example `--continue` in `args`).
  (#178, #180)
- Session handoff: `choragos handoff [--config new-team.toml]`, or
  `prefix+H` behind a confirm overlay, asks the orchestrator to write
  `.choragos/handoff-session.md` (goal, state of the work, in-flight
  and remaining tasks), stops the session once the document lands (2
  minute limit; the document is an enrichment, not a dependency), and
  the next `serve --resume` attaches it to the new orchestrator's
  boot context after the recap. Roles the new config drops become
  tombstones instead of refusing the resume, so handing off to a
  disjoint team works; each session keeps one immutable orchestrator,
  per the team-evolution rule. (#181)
- Durable `events.log`: append across runs with a `deck starting`
  marker per run (now carrying the pid) and a 5 MB rotation to
  `events.log.1`. `choragos report` defaults to the most recent run;
  `--all` covers the whole file. (#178)
- Design note in `docs/design-session-resume-handoff.md`; resume and
  handoff guides in `docs/long-running-sessions.md`. (#175)

### Fixed
- `desktop/go.mod` had drifted behind the root module's `x/text`
  bump, breaking `make -C desktop vet` for source builds; the desktop
  CI only triggers on `desktop/**` paths, so main stayed green while
  broken. (#176)

## [0.14.0] - 2026-07-24

Write-partitioned coordination files: separation of duties for agents.

### Added
- Write ownership: `owns_files` on a role makes it the sole writer of
  workspace-relative coordination files (the QA-owns-`defects.md`
  pattern), so a coder cannot close its own bugs and the orchestrator
  cannot declare victory past an open ledger. Every role's prompts
  carry the ownership map, owned files are fingerprinted around each
  delegation, and a change by a non-owner holds that work-done at a
  human gate (judged delegations fail their loop closed); a change
  while the owner also had a task in flight only logs and warns.
  Fail-closed load validation: workspace-relative paths only, no
  `.choragos/` claims, exactly one owner per file. Design note in
  `docs/design-write-ownership.md`. (#167, #169)
- `defects-flow` init template: orchestrator + coder + QA (owns
  `defects.md`) + adversary, wired for the ownership flow. (#169)
- `choragos doctor` warns when a non-owner role's `prompt_template`
  instructs writing an owned file; read references and explicit
  prohibitions stay quiet, and the shipped templates are covered by a
  doctor regression test. (#169, #172)
- `docs/sandboxing.md`: per-role seatbelt deny recipe that turns an
  ownership claim into OS-level prevention. (#169)
- README: guardrails section (human gate, judge loop, write ownership,
  checkpoints, timeouts and budgets) and a new demo gif built around
  the ownership gate. (#170, #171)

### Changed
- Homebrew distribution migrated from the deprecated GoReleaser
  `brews` formula to a cask, keeping completions and manpages; on
  macOS the install strips the quarantine bit so the unsigned binary
  runs.
- deps: `x/ansi` 0.11.7 with the `cellbuf` 0.0.15 / `x/term` 0.2.2
  API companions; `x/text` 0.39.0 for GO-2026-5970. (#166, #168)

### Fixed
- Ownership gates render their own overlay title and hint instead of
  the judge-loop copy. (#170, #171)
- `dependency-review` CI failed on every dependency-changing PR: the
  action's OpenSSF scorecard fetch needed `api.deps.dev` and
  `api.securityscorecards.dev` in the harden-runner egress
  allowlist. (#168)

## [0.13.0] - 2026-07-19

Team evolution, cost control, and clean context per task.

### Added
- Fresh workers: `fresh = true` respawns a role before every delegation
  (judge retry rounds included), so each task starts with clean agent
  context instead of accumulating every earlier ticket. Tasks travel as
  files, so nothing is lost across the respawn. (#153, #154)
- Orchestrator handoff for fresh roles: the orchestrator is asked to
  keep a short per-role handoff in `.choragos/handoff-<role>.md`
  (decisions, files touched, gotchas), and the deck attaches it to a
  fresh role's next task automatically when it exists. (#163)
- Team evolution: on `choragos reload` the orchestrator itself can swap
  command or model, respawning with a deck-built session recap so
  nothing is lost, and the orchestrator can propose new roles with
  `choragos roster add`, applied to the config file after a human gate.
  Design note in `docs/design-team-evolution.md`. (#141, #146, #147,
  #148)
- Per-role cost budgets: `budget = "5.00"` plus `budget_action`
  (`notify` or `pause`) cap a role's session spend; needs the gateway
  metrics and a `[pricing]` table for the cost signal. `choragos
  report` gained a COST column and `--json` for machine-readable
  run summaries. (#142, #143, #150, #152)
- Per-role `base_url_env` routes a role's gateway URL into any env
  var name(s), so non-Anthropic CLIs (`OPENAI_BASE_URL`, ...) work
  behind the gateway. (#140, #145)
- Per-role `model_flag` renames or drops the `--model` argument for
  commands that do not accept it; `choragos doctor` warns when a model
  is set for a command not known to take one. (#149, #156)
- `docs/sandboxing.md`: wrapper-script recipes for running workers
  inside Docker, bubblewrap, or macOS sandbox-exec, and SECURITY.md
  now states the threat model explicitly. (#138, #139, #157)

### Changed
- `.choragos/logs` is now 0700 and everything in it (role transcripts,
  `events.log`, crash and server logs) 0600: transcripts can contain
  whatever agents print, including secrets. Existing log directories
  are tightened on the next run. (#158)
- CI/supply chain hardened: harden-runner egress moved from audit to
  block with per-job allowlists, gosec and actionlint jobs, wire
  protocol fuzz tests, OpenSSF Scorecard badge, and patch coverage is
  now a required check. (#133, #134, #136, #159, #160, #161)

### Fixed
- Every `choragos` command leaked an OSC 11 terminal reply
  (`^[]11;rgb:...`) into the shell after `serve --detach` and stalled
  up to ~5s on non-answering terminals: bubbletea v1 queries the
  terminal background at init in every linking binary. The dependency
  now points at a fork with the init-time query removed; a regression
  test asserts no query bytes are emitted. (#132, #155)
- Choragos Desktop now shows delegation timeouts on the task board
  (the timeout mark previously never reached the wire protocol) and
  "over budget" on role cards, matching the TUI. This release pairs
  with `desktop/v0.13.0`. (#164)

## [0.12.0] - 2026-07-18

### Added
- Autonomous judge loop, the machine gate beside the human `approve`
  gate: set `judge = "<role>"` (plus `judge_pass`, `judge_rounds`) on
  a role and the deck scores each delegation through the judge role
  and retries with the critique until the score passes or the round
  cap runs out. The verdict is a strict `VERDICT: <n>/10` first line
  in the judge's `work-done --report` file; any ambiguity (invalid
  verdict, judge timeout or exit, exhausted cap) fails closed into
  the human gate queue with a reason. Rounds and scores show on the
  task board in the TUI and the desktop app, `judge` events land in
  `events.log`, and `choragos doctor` warns when a role and its judge
  run the same command and model. Design note in
  `docs/design-judge-loop.md`. (#129, #130)
- Choragos Desktop: native macOS notifications when the window is in
  the background and a delegation awaits approval or an agent blocks
  waiting for input. (#125)

### Changed
- Role transcripts' contract is now documented: they record
  PTY-visible output, so full-screen agent TUIs (claude-code among
  them) leave only their last screen by design; audit those roles
  from `events.log`, `choragos report`, and the delegation report
  files. Closes the transcript-size investigation. (#91, #128)
- `docs/configuration.md` gained Slack, Discord, and ntfy recipes for
  the existing `on_gate`/`on_input`/`on_timeout` hooks. (#126)

## [0.11.2] - 2026-07-17

### Added
- Choragos Desktop, a native macOS app: attach to running sessions or
  start one from a project folder, live terminal panes, approval
  gates, task board, restart/pause per role. Ships separately as
  `desktop/vX.Y.Z` tags with the version-matched CLI bundled inside
  the `.app`; this release pairs with `desktop/v0.11.2`.
  (#113, #114, #115, #116, #117, #120, #121, #122)

### Changed
- The attach wire protocol client moved from `internal/deck` to
  `internal/wire` (`Dial`/`Replay`/`Pump`, typed busy and mismatch
  errors) so any client, TUI or GUI, speaks the same protocol.
  Behavior-neutral for the CLI. (#111)

### Fixed
- `choragos attach` only says "no session is running here" for a
  missing or dead socket (ENOENT/ECONNREFUSED); other mid-handshake
  failures now surface as themselves instead of hiding behind that
  hint. (#112)

## [0.11.1] - 2026-07-16

### Fixed
- The mouse wheel scrolls the tile under the cursor, focusing it first
  when needed, instead of always driving the focused pane's history.
  Over the sidebar or the status row it keeps scrolling the focused
  tile. (#106)

## [0.11.0] - 2026-07-15

Run visibility and runtime control, plus a standalone-first gateway
posture: choragos now works out of the box with or without Sphragis.

### Added
- `choragos report`: aggregate `.choragos/logs/events.log` (or any
  saved copy) into a per-role table of tasks handled, completions,
  busy and average task time, first/last activity, and token usage.
  With the gateway on, cumulative per-role token counters are
  snapshotted into the event log every 30s and on quit, so token burn
  survives the session; without it the column reads n/a. (#86)
- Wall-clock timeout per delegation: `timeout = "45m"` on a role arms
  a timer from delivery to work-done. The default action notifies
  (bell, board `timeout` mark, `[ui] on_timeout` hook) and keeps the
  worker running; `timeout_action = "restart"` SIGTERMs the role so
  `restart = "on-failure"` respawns it. (#100)
- Pause/resume a role with `prefix+p`: SIGSTOP/SIGCONT on the process
  group, a `paused` status in the deck and over detach/attach, no
  false waiting bell, and paused time never counts toward delegation
  timeouts. Freeze a worker, inspect the diff, resume with its
  context window intact. (#101)
- Role transcripts stream: lines are appended to
  `.choragos/logs/<role>.log` as they scroll off the live screen
  (every 15s) instead of only at pane close, with a
  `--- transcript gap ---` marker when output outran the capture
  buffer. Long sessions survive on disk, including after a crash.
  Note: agents that redraw in place without emitting scrollback
  (claude-code) still leave only what the terminal ever showed. (#91)
- Each role's sidebar card shows its model: the dominant model from
  gateway traffic when available (`claude-opus-4-8` renders as
  "Claude Opus 4.8"), else the configured `model`, else nothing. (#94)
- The terminal window title carries the workspace
  (`choragos · <dir>`), so parallel decks are distinguishable. (#95)

### Changed
- The gateway default is now soft: with `[sphragis] enabled` unset,
  no `--sphragis` flag, the binary missing from PATH, and nothing
  listening on the gateway address, the deck starts with the gateway
  off and a clear warning instead of failing closed. Explicit
  `enabled = true` keeps the strict spawn-or-fail-closed behavior,
  and `choragos doctor` distinguishes the two cases. (#92)

### Fixed
- Unmapped keys are no longer typed into panes as their names:
  control chords forward their control bytes (ctrl+a etc.),
  home/end/delete/pgup/pgdn send proper sequences, and anything else
  is dropped. (#98)

## [0.10.0] - 2026-07-15

First-user UX batch, driven by live feedback from a team demo.

### Added
- The focused tile renders the child's terminal cursor as a
  reverse-video block at the live tail, so you can see where your
  input lands. Apps that hide their cursor stay clean; unfocused
  tiles and scrolled-back views never show one. (#81)
- Scrollback sense of place: while scrolled back, the status line
  shows the position and the way back
  (`scrollback ↑15/180 · PgDn live · ctrl+b / search`) and the
  focused tile's right border carries a proportional scrollbar
  thumb. Both disappear at the live tail. (#82)
- Open briefs and reports in your own editor: `e` on a task-board
  entry opens it in `$VISUAL`/`$EDITOR` (like the gate overlay's
  `e`), and `[ui] viewer = "editor"` makes `v` open the editor
  everywhere, with the in-app pager as the fallback when no editor
  is set. (#84)
- Direct role focus: `prefix+1..9` jumps to the role by its sidebar
  card number, and a left click on a sidebar card does the same.
  Hidden roles surface on the focused tile; no more cycling
  `ctrl+o` around the team. (#79, #80)

## [0.9.0] - 2026-07-14

### Added
- Workspace checkpoints: in a git repository, every delegation
  snapshots tracked and untracked files (gitignore respected,
  choragos's own `.choragos/` state excluded) as a parentless commit
  under `refs/choragos/checkpoints/<epoch>-<task-id>`, taken before
  the task reaches the worker. The user's index, HEAD, and history
  are never touched; a snapshot failure warns and never blocks the
  delegation. New `[checkpoints]` config: `enabled` (default true)
  and `keep` (default 20, pruned at session start). `choragos doctor`
  reports whether snapshots are active.
- Rollback, from the deck and the CLI: `u` on a task board entry
  opens a confirm overlay with the checkpoint's age and the exact
  restore/delete counts; `choragos rollback <task-id>` does the same
  with no session running, and `choragos checkpoints` lists what you
  can go back to. Rollback restores files only (HEAD, branches, the
  index, the stash, and worker commits stay untouched), never touches
  ignored files, and checkpoints the current state first, so every
  rollback is undoable (`choragos rollback pre-rollback-<task-id>`).

### Fixed
- Two flaky deck tests (TestScrollbackSearch, TestServerAttachLifecycle)
  that could fail CI on slow runners; test-only changes.

## [0.8.0] - 2026-07-13

### Added
- In-app pager for briefs and reports: `v` on the approval overlay pages
  the gated delegation's brief, and on the task board `j`/`k` select a
  task and `v` pages its brief or report, all without leaving the deck.
  Markdown renders styled (glamour, auto light/dark), anything else
  falls back to plain text, files are capped at 512 KB, and
  `esc`/`q` returns to the overlay it came from with the gate intact.
- `choragos init --auto`: detects the project from its manifests
  (`go.mod`, `package.json`, `Cargo.toml`,
  `pyproject.toml`/`setup.py`/`requirements.txt`) and writes a team
  whose coder and reviewer briefs are tailored to that language
  (gofmt/go test, eslint/npm test, clippy/cargo test, ruff/pytest).
  In a multi-language repo the dominant language by source count wins
  and the others are noted in a comment; with no manifest it falls
  back to the starter template. Detection is static file inspection:
  no network, no LLM calls.

### Security
- goldmark bumped to v1.8.4, past the GO-2026-5320 XSS fix (pulled in
  as a dependency of the new markdown pager).

## [0.7.5] - 2026-07-13

### Added
- `[ui.theme]`: the deck's status colors are configurable (accent,
  working, waiting, scroll, idle, dim) as ANSI 0-255 palette indices
  or `#rrggbb` hex, so the deck matches your terminal. Omitted keys
  keep the classic palette; an invalid value warns at startup (and in
  events.log) and keeps the default. Foreground serve, headless
  server, and attached clients all render from the config the session
  was started with.

## [0.7.1] - 2026-07-13

### Fixed
- Respawning a role while a client is attached (auto-restart, `prefix+R`,
  or a reload spec change) now resets that pane on the client: the fresh
  boot output starts on a clean screen instead of appending under the
  old content. The same change fixes a real suppression bug: the
  respawned pane's ring sequence restarts from zero, so the attach-time
  snapshot sequence could silently filter out all post-respawn output
  for that role; the sequence now restarts with the pane, and chunks
  still queued from the replaced pane are dropped by identity.

## [0.7.0] - 2026-07-13

### Added
- Native detach/attach: `choragos serve --detach` runs the crew headless
  in the background, `choragos attach` brings the TUI back with screens,
  tasks, gates, and the tiling layout restored, and `prefix+d` (default)
  detaches again leaving the agents running. Attach replay is exact
  (sequence-numbered ring buffer, no duplicated or lost bytes), one
  client attaches at a time, and a client/server version mismatch is
  refused with a clear message. While detached, delegations, approval
  gates, auto-restart, and notification hooks keep working.
- Session management across projects: sessions are per working
  directory (socket under `<runtime dir>/choragos-<uid>/`), `choragos ls`
  lists them with liveness, and `choragos kill [--all]` stops them; two
  new field-less IPC verbs `ping` and `shutdown` back these and are
  documented in docs/protocol.md.
- docs/long-running-sessions.md rewritten around native detach/attach;
  tmux is now the fallback, with a note on the prefix-key collision.

### Changed
- The deck internals split into a UI-free session core and the TUI
  model (behavior-neutral refactor), which is what lets the same
  session run headless under the server or rendered under the client.

### Added
- Roles at runtime: edit the config file, then `choragos reload` (new
  IPC verb) or `prefix+C`, and the deck converges the team by role name.
  Added roles spawn and get their boot brief, removed roles stop
  gracefully and leave the sidebar and delegation targets, a changed
  `command`/`args`/`model`/`env_*` respawns that role in place, and
  prompt/approve/restart changes apply without a restart. The start
  role's process is never touched, roles with in-flight work are not
  respawned, and the orchestrator is told the roster changed.
- Edit the brief from the approval overlay: when a gated delegation
  carries a brief, `e` suspends the deck, opens the brief in
  `$VISUAL`/`$EDITOR` (fallback `vi`), and returns to the overlay; the
  gate stays pending until `y` or `n`.
- Notification hooks: `[ui] on_gate` and `[ui] on_input` run a command
  (via `sh -c`, in the background, `CHORAGOS_ROLE`/`CHORAGOS_TASK` in
  the env) when a delegation awaits approval or an agent blocks on
  input, so the deck can reach you when the terminal bell cannot. A
  failing hook is logged and otherwise ignored.
- `docs/design-session-server.md`: the design pass for runtime roles
  and detach/attach; this release ships its v0.6 stage (tombstones +
  reload), the session/UI split is staged for v0.7.

## [0.5.0] - 2026-07-12

### Added
- Human approval gates: set `approve = true` on a role and every
  delegation to it pauses in the deck. A modal overlay shows the target,
  task, and brief path; `y` injects it through the normal delivery path,
  `n` rejects and tells the orchestrator to revise. Gates queue in
  arrival order, the status line counts them, and briefs being files
  means you can edit the brief and then approve. Approvals and
  rejections land in events.log.
- Role supervision: `restart = "on-failure"` respawns a role in place
  when its process exits non-zero or dies by signal, capped by
  `restart_retries` (default 3) so a broken command cannot crash-loop.
  Clean exits and deck shutdown are respected, a manual `prefix+R`
  resets the budget, and every attempt is logged.

## [0.4.2] - 2026-07-12

### Added
- Context hygiene: the embedded `init` templates start claude worker roles
  with `--strict-mcp-config`, so delegated workers stop inheriting your
  personal MCP servers (~25k tokens per role in a reported case). A new
  "Context hygiene" section in docs/teams.md explains the `/context`
  breakdown and which flag trims what.

### Fixed
- Role logs are readable: `.choragos/logs/<role>.log` now holds the
  plain-text transcript of what the pane showed (rendered scrollback,
  written when the pane closes) instead of the raw PTY escape-sequence
  stream. Logs append across role restarts, and each session starts with
  a header carrying the role, working directory, and start time; the
  `deck starting` event records the working directory too.

## [0.4.1] - 2026-07-12

### Fixed
- Auto-focus no longer fires on every output frame: agent CLIs redraw
  spinners continuously, so the visible tile retargeted several times per
  second until a manual focus action paused auto-focus for the session.
  Focus now follows the workflow only: delegations, work-done reports, and
  a pane transitioning into waiting-for-input.

## [0.4.0] - 2026-07-11

### Added
- Brief-file delegation: `choragos delegate --brief <path>` hands a worker a
  task file (objective, acceptance criteria, references); `--task` becomes an
  optional short label. `choragos work-done --report <path>` points the
  orchestrator at a full report. The CLI validates and absolutizes both
  paths, the task board shows the attached file per entry, and the built-in
  prompts teach both flags.
- `[ui] mouse = false`: disable mouse capture entirely and restore
  terminal-native text selection; tile focus and wheel scrollback fall back
  to the keyboard bindings.
- `docs/protocol.md`: the delegate/work-done wire contract for integrators
  (socket resolution, exchange semantics, full command schema).
- `docs/teams.md`: the custom-team guide (role anatomy, per-role model
  selection as cost control, briefs, credential isolation, a worked
  pipeline example).

### Changed
- Deck renders and status-card tails are cached per pane behind a
  screen-change sequence (`Pane.Seq()`): idle panes cost nothing per frame
  instead of a full grid walk on every message.
- Scrollback replay is cached per (sequence, width): scrolling re-windows
  the parsed history for free instead of re-parsing up to 256KB of ANSI per
  frame.
- The pane history ring is a true circular buffer: one allocation per pane
  at start instead of steady GC churn on every write once full.

### Fixed
- Pane input lifecycle no longer leaks goroutines: a full inbox drops input
  with a typed error instead of spawning blocked goroutines, and closed
  panes release their writer (accumulated across role restarts).
- IPC exchanges carry deadlines on both sides, so a silent client cannot
  park deck goroutines and a wedged deck cannot hang the
  `delegate`/`work-done` CLI.
- An exact-boundary fill of the new circular buffer no longer reports an
  empty history.
- CI resolves the newest Go patch release (`check-latest`), so stdlib
  security fixes land without manual workflow bumps.

## [0.3.0] - 2026-07-03

### Added
- `choragos init --template <name>`: embedded team templates (`starter`,
  `claude-team`, `mixed-team`, `review`).
- Live token and cost display on the sidebar cards, fed by the gateway's
  `sphragis_tokens_total` metrics (sphragis >= 0.8): per-role
  `ANTHROPIC_BASE_URL` carries an `/agent/<role>` suffix for attribution,
  and an optional `[pricing]` table (USD per million tokens, longest
  model-prefix match) turns tokens into cost.

## [0.2.0] - 2026-07-03

### Added
- Tiling window manager over the role panes, tmux-style behind a configurable
  prefix (default `ctrl+b`): splits, directional focus, cycle, zoom, live
  resize, close-without-kill, sidebar toggle, help overlay (`prefix+?`).
- `[keys]` table in `.choragos.toml` (herdr-compatible values) and `[ui]`
  options: `auto_focus`, `sidebar`, `bell`.
- Role restart in place (`prefix+R`); the agent respawns at the tile size.
- Broadcast input mode (`prefix+a`): keys go to every live pane.
- Task board (`prefix+t`): delegations get ids (`T<n>`), workers echo them via
  `work-done --id`, and the board shows pending/done with durations.
- Scrollback search (`prefix+/`, `n`/`N`), mouse click-to-focus and wheel
  scrollback, terminal bell when an agent blocks waiting for input.
- Per-role environment isolation: `env_allow` (baseline plus allowlist) and
  `env_deny` (strip patterns), so credentials only reach roles that need them.
- Per-role status heuristics (`input_prompts`, `chrome_markers`) for
  non-Claude agent TUIs; boot injection is now verified on screen and retried.
- `choragos init` (commented starter config) and `choragos doctor`
  (config typos, role binaries, socket, TERM, gateway checks).
- Crash hygiene: panics restore the terminal, stop the agents, and write
  `.choragos/logs/crash.log`.
- Unknown TOML keys produce warnings instead of failing silently.
- Releases ship bash/zsh/fish completions and man pages; SECURITY.md documents
  cosign/checksum/attestation verification.
- Tracked documentation: keybindings, configuration reference,
  troubleshooting, long-running sessions; README demo GIF.
- CI: end-to-end tmux smoke test, fuzz targets, coverage upload.

### Changed
- The deck layout replaced the auto-expanding accordion: multiple role panes
  render simultaneously as tiles, and every visible tile is resized live.
- The README least-privilege claim now matches the implementation (env
  isolation is opt-in per role).

## [0.1.0] - 2026-07-02

### Added
- Initial project scaffold: modules, cobra CLI, config loading.
- Bubble Tea TUI with a status-card column and an auto-expanding accordion layout.
- PTY pane management allowing real-time injection and capture of agent activity via `vt10x`.
- IPC via UNIX socket (0600) enabling inter-agent `delegate` and `work-done` flows.
- Sphragis gateway supervisor mapping LLM traffic implicitly into a local AI Act compliance layer.
- `Orchestrator`, `Coder`, `Reviewer`, `Auditor`, and `Release` default crew setups via TOML config.

[Unreleased]: https://github.com/sphragis-oss/choragos/compare/v0.24.5...HEAD
[0.24.5]: https://github.com/sphragis-oss/choragos/compare/v0.24.4...v0.24.5
[0.24.4]: https://github.com/sphragis-oss/choragos/compare/v0.24.3...v0.24.4
[0.24.3]: https://github.com/sphragis-oss/choragos/compare/v0.24.2...v0.24.3
[0.24.2]: https://github.com/sphragis-oss/choragos/compare/v0.24.1...v0.24.2
[0.24.1]: https://github.com/sphragis-oss/choragos/compare/v0.24.0...v0.24.1
[0.24.0]: https://github.com/sphragis-oss/choragos/compare/v0.23.0...v0.24.0
[0.23.0]: https://github.com/sphragis-oss/choragos/compare/v0.22.0...v0.23.0
[0.22.0]: https://github.com/sphragis-oss/choragos/compare/v0.21.0...v0.22.0
[0.21.0]: https://github.com/sphragis-oss/choragos/compare/v0.20.0...v0.21.0
[0.20.0]: https://github.com/sphragis-oss/choragos/compare/v0.19.0...v0.20.0
[0.19.0]: https://github.com/sphragis-oss/choragos/compare/v0.18.1...v0.19.0
[0.18.1]: https://github.com/sphragis-oss/choragos/compare/v0.18.0...v0.18.1
[0.18.0]: https://github.com/sphragis-oss/choragos/compare/v0.17.0...v0.18.0
[0.17.0]: https://github.com/sphragis-oss/choragos/compare/v0.16.0...v0.17.0
[0.16.0]: https://github.com/sphragis-oss/choragos/compare/v0.15.0...v0.16.0
[0.15.0]: https://github.com/sphragis-oss/choragos/compare/v0.14.0...v0.15.0
[0.14.0]: https://github.com/sphragis-oss/choragos/compare/v0.13.0...v0.14.0
[0.13.0]: https://github.com/sphragis-oss/choragos/compare/v0.12.0...v0.13.0
[0.12.0]: https://github.com/sphragis-oss/choragos/compare/v0.11.2...v0.12.0
[0.11.2]: https://github.com/sphragis-oss/choragos/compare/v0.11.1...v0.11.2
[0.11.1]: https://github.com/sphragis-oss/choragos/compare/v0.11.0...v0.11.1
[0.11.0]: https://github.com/sphragis-oss/choragos/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/sphragis-oss/choragos/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/sphragis-oss/choragos/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/sphragis-oss/choragos/compare/v0.7.5...v0.8.0
[0.7.5]: https://github.com/sphragis-oss/choragos/compare/v0.7.1...v0.7.5
[0.7.1]: https://github.com/sphragis-oss/choragos/compare/v0.7.0...v0.7.1
[0.7.0]: https://github.com/sphragis-oss/choragos/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/sphragis-oss/choragos/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/sphragis-oss/choragos/compare/v0.4.2...v0.5.0
[0.4.2]: https://github.com/sphragis-oss/choragos/compare/v0.4.1...v0.4.2
[0.4.1]: https://github.com/sphragis-oss/choragos/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/sphragis-oss/choragos/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/sphragis-oss/choragos/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/sphragis-oss/choragos/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/sphragis-oss/choragos/releases/tag/v0.1.0
