# Building your own team

The deck runs whatever team `.choragos.toml` describes: any number of roles,
each its own agent binary, model, prompt, and environment. This page is the
guide; [configuration.md](configuration.md) is the key-by-key reference and
[protocol.md](protocol.md) the wire contract.

## Start from a template

```bash
choragos init --template starter      # commented single-agent scaffold
choragos init --template claude-team  # all-Claude 5-role crew
choragos init --template mixed-team   # Claude + Gemini mix
choragos init --template review       # review-focused team
choragos init --template defects-flow # QA owns the defect ledger (write ownership)
choragos init --auto                  # detect the project, language-specific roles
```

`--auto` looks for a project manifest (`go.mod`, `package.json`,
`Cargo.toml`, `pyproject.toml`/`setup.py`/`requirements.txt`) and writes
a team whose coder and reviewer briefs are tailored to that language
(gofmt/go test, eslint/npm test, clippy/cargo test, ruff/pytest). In a
multi-language repo the dominant language by source count wins and the
others are noted in a comment; with no manifest it falls back to the
starter template. Detection is static file inspection: no network, no
LLM calls.

Then `choragos doctor` to verify binaries resolve and the gateway is
reachable, and `choragos serve` to start.

## Anatomy of a role

```toml
[[roles]]
name = "coder"                # delegate --to coder
command = "claude"            # real binary on PATH, not a shell alias
model = "opus"                # appended as --model when set
prompt_template = """
Implement the requested change. Run the project's tests before reporting done.
"""
```

- Exactly one role sets `start = true`: the orchestrator. It receives the
  delegation protocol at boot and all `work-done` reports.
- `prompt_template` is injected at boot and prefixed to every delegated
  task, so it is the place for the role's standing orders.
- Every role runs in a PTY the deck owns; you can type into any pane
  directly at any time.

## Pick models per role, not per team

The role table is where cost control lives: pin expensive models only where
judgment quality gates the outcome, cheap ones everywhere else.

| Job | Model class | Why |
|-----|-------------|-----|
| Planning / orchestration | strongest | plan quality gates everything downstream |
| Implementation | strongest | a model upgrade beats doubling the token budget |
| Structured extraction, summaries, packaging | small | accuracy tasks, not brilliance tasks |
| Review / audit | mid, ideally another vendor | cross-model diversity catches more |

With `[pricing]` set, the sidebar cards show live cost per role, so the
matrix is measurable, not aspirational.

## Context hygiene: keep roles lean

Every role is a full agent CLI session that inherits your personal
configuration, and with several roles the leak is multiplicative: every
turn of every role carries the whole prefix. A fresh idle claude role can
start at ~40% context before any task arrives. Run `/context` inside a
pane to see the breakdown; a reported real-world case:

| Source | Tokens | Lever |
|--------|--------|-------|
| Claude Code system prompt + built-in tools | ~44k | none: the baseline every session pays |
| Personal MCP servers (39 tools) | ~25k | `args = ["--strict-mcp-config"]` |
| Global CLAUDE.md + memory imports | ~10k | prune your global config; run the deck from a clean directory |
| Custom agents + skills | ~3k | `--disable-slash-commands` for skills |
| The choragos boot brief | ~1.5k | already minimal |

The templates ship workers with `--strict-mcp-config` (with no
`--mcp-config` it loads no MCP servers at all): a delegated worker rarely
needs your personal MCP servers, and the flag alone cuts the reported case
from ~42% to ~30%. Delete it from a role that genuinely needs them; the
orchestrator keeps them by default.

`claude --bare` trims further (no auto-memory, no CLAUDE.md discovery, no
hooks) but authenticates strictly via `ANTHROPIC_API_KEY`, so it does not
work with subscription OAuth logins.

## Claude permissions: let the protocol verbs through

In its default permission mode `claude` asks before every Bash command,
including the two verbs the deck depends on: `choragos work-done` for a
worker and `choragos delegate` for the orchestrator. A worker that has
finished then sits at that prompt until a human answers it in the pane,
which defeats an unattended `check` or `judge` run. The templates
allowlist the verbs in `args`:

```toml
# orchestrator
args = ["--allowedTools", "Bash(choragos delegate *)", "Bash(choragos work-done *)"]
# a worker that edits files
args = ["--strict-mcp-config", "--permission-mode", "acceptEdits", "--allowedTools", "Bash(choragos work-done *)"]
# a read-only worker
args = ["--strict-mcp-config", "--allowedTools", "Bash(choragos work-done *)"]
```

- `--allowedTools` takes every following value up to the next flag, so
  keep it last in `args` and append further patterns after it, for
  example `"Bash(go *)"` so the coder can run the tests unprompted.
- `--permission-mode acceptEdits` accepts file edits in the workspace
  without asking; other Bash commands still prompt unless allowlisted.
  Leave it off roles that must not modify code.
- A role named as another role's `judge` writes its verdict to
  `.choragos/judge-verdict-<task>-r<n>.md`. A read-only judge needs
  that one write allowed: add `"Edit(/.choragos/judge-verdict-*)"`
  after `--allowedTools`. The pattern is anchored at the directory
  claude starts in, so it does not cover a judge with `worktree = true`.
- `--dangerously-skip-permissions` removes every prompt. Use it only
  where the role is already contained, see [sandboxing](sandboxing.md).

`choragos doctor` warns on a `claude` role whose `args` allow neither
its protocol verb nor a bypass, and on a `claude` judge that cannot
write its verdict. It reads `args` only, so a role that
allows the verb through claude's own settings files still gets the WARN.

## Long tasks travel as files

Keep `--task` for one-liners. For real work, write a brief file (objective,
acceptance criteria, references by path, out of scope) and delegate it:

```bash
choragos delegate --to coder --brief /abs/path/brief-T7.md --task "T7: auth middleware"
```

Workers reply in kind:

```bash
choragos work-done --id T7 --report /abs/path/report-T7.md --task "done, 3 files, tests green"
```

Content moves through files, control through the socket: the orchestrator's
context stays small, and every task leaves an auditable artifact.

## Approval gates: a human between plan and execution

Set `approve = true` on a role and every delegation to it pauses in the
deck: an overlay shows the target, task, and brief path, the bell rings,
and nothing reaches the worker until you press `y`. Pressing `n` rejects
and tells the orchestrator to revise its plan.

```toml
[[roles]]
name = "coder"
command = "claude"
model = "opus"
approve = true
```

Because briefs are files, amending is free: when the gated delegation
carries a brief, `e` suspends the deck and opens it in `$VISUAL`/`$EDITOR`
(fallback `vi`); fix it, quit the editor, then approve, and the worker
reads the corrected file. Gates queue in arrival order, the status line counts them,
and approvals and rejections land in `events.log`. Use it on the roles
whose mistakes are expensive (implementation, release), and leave
read-only reporters ungated.

## Judge loops: a machine between attempt and acceptance

The autonomous counterpart to `approve`, for runs nobody is watching:
`judge = "<role>"` on a builder makes the deck score every delegation
through that role and retry with the judge's critique until the score
reaches `judge_pass` (default 7) or `judge_rounds` (default 3) runs
out. Anything ambiguous, a verdict that does not parse, a judge that
times out or dies, an exhausted cap, stops the loop and waits for a
human; there is no silent pass.

```toml
[[roles]]
name = "coder"
command = "claude"
model = "opus"
judge = "reviewer"
judge_pass = 8

[[roles]]
name = "reviewer"
command = "agy"
timeout = "20m"   # a stuck judge fails closed instead of blocking the loop
```

The model policy above applies doubly here: a judge running the same
command and model as its builder tends to agree with it, so give the
judge another vendor or at least another model (`choragos doctor`
warns when they match). Every round is a full agent run and shows up
in the per-role token and cost accounting; keep `judge_rounds` low and
let the human gate absorb the hard cases.

Put a `check` in front of the judge whenever an objective oracle
exists: `check = "go test ./..."`, `helm unittest --failfast charts/x`,
`terraform plan`. The command runs in the builder's worktree on every
work-done; a non-zero exit sends the output back to the builder and
burns a round, so the judge only ever sees work that already builds
and passes. A check alone, with no judge, is the cheapest autonomous
gate there is (see `docs/design-check-gate.md`).

## Write ownership: one role holds the pen

Judges score a task; ownership guards shared state between tasks.
`owns_files = ["defects.md"]` on a role makes it the sole writer of
that file: every role's prompts carry the ownership map, and the deck
fingerprints owned files around each delegation. A change by a
non-owner holds that work-done at a human gate (a judged delegation
fails its loop closed), so a coder cannot quietly close its own bugs
and the orchestrator cannot report success past an open ledger. This
is a tripwire, not a wall; an agent can still physically write the
file, and `docs/sandboxing.md` shows the OS-level deny for when you
want real enforcement. Start from the `defects-flow` template to see
the full pattern (coder reads the ledger, QA owns it, an adversary
hunts for new entries).

## Checkpoints: undo what a worker did

Gates guard the plan before it runs; checkpoints recover the workspace
after it ran badly. In a git repository every delegation snapshots
tracked and untracked files before the task reaches the worker (no
config needed, `[checkpoints]` tunes it), and the task board offers
`u` on any entry to roll the workspace back to that moment, after a
confirm overlay that says exactly how many files it will restore and
delete. The same recovery works with no deck running:

```bash
choragos checkpoints    # what can I go back to?
choragos rollback T7    # restore the files from before T7
```

Rollback never touches history: HEAD, branches, and any commits the
worker made stay where they are, and the pre-rollback state is itself
checkpointed, so the rollback can be undone. Details in the
`[checkpoints]` section of [configuration.md](configuration.md).

## Worktrees: isolation and the merge gate

Ownership guards the coordination files; worktrees extend the idea to
the whole repository. `worktree = true` spawns a role in its own git
checkout at `.choragos/worktrees/<role>` on branch `choragos/<role>`,
so two coders (or a coder and an adversary) never trample each other,
and every accepted `work-done` lands as one commit on the role's
branch: a per-task audit trail the agent cannot avoid, since the deck
writes the commits.

`merge` decides how that branch reaches yours. The default `"manual"`
leaves it to you; `"gate"` holds each accepted task's diff in the
approval queue, where `v` pages the full diff and `y` lands it as a
no-fast-forward merge commit; `"auto"` merges without asking. In
every mode a conflict aborts cleanly and falls closed to a gate
naming the paths, a main tree with uncommitted tracked changes
refuses the same way, a diff touching another role's owned files
always faces a human, and the pre-merge state is checkpointed, so a
merge is one rollback away from undone.

```bash
choragos init --template worktree-flow
```

gives the defect-ledger team with the coder and the adversary in
parallel worktrees and the coder behind a merge gate. Key reference
in [configuration.md](configuration.md); design and deltas in
[design-role-worktrees.md](design-role-worktrees.md).

## Isolate credentials per role

A reviewer does not need your cloud keys:

```toml
[[roles]]
name = "reviewer"
command = "agy"
model = "Gemini 3.1 Pro (High)"
env_deny = ["AWS_*", "GITHUB_TOKEN"]
```

`env_allow` flips a role to an allowlist (baseline vars plus what you list);
`env_deny` strips matches in either mode and always wins.

## Taming a chatty agent TUI

Two per-role knobs feed the status heuristics:

- `input_prompts`: extra substrings that mean "blocked waiting for input",
  for agents whose confirmation prompts the built-ins miss. The card turns
  orange and the bell rings on the transition.
- `chrome_markers`: substrings marking statusline/footer noise so the
  sidebar activity preview shows real output instead of progress bars.

## A worked example: a delivery pipeline team

```toml
[[roles]]
name = "orchestrator"
command = "claude"
model = "opus"
start = true
prompt_template = "You coordinate the pipeline. Plan, delegate with briefs, never implement."

[[roles]]
name = "analyser"
command = "claude"
model = "sonnet"
prompt_template = "Turn input documents into a structured spec. Report with work-done --report."

[[roles]]
name = "coder"
command = "claude"
model = "opus"
prompt_template = "Implement each brief with its tests. Run them before reporting."

[[roles]]
name = "reviewer"
command = "agy"
model = "Gemini 3.1 Pro (High)"
env_deny = ["AWS_*"]
prompt_template = "Review diffs against the spec. Findings only; never edit."

[[roles]]
name = "packager"
command = "claude"
model = "haiku"
prompt_template = "Assemble PR descriptions and summaries from diffs and reports."
```

Roles are fixed for the lifetime of the deck; restart one in place with the
prefix key plus `R`.
