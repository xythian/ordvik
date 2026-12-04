---
name: conduct
description: The conductor role. A conductor run makes sure every active plan has a next step someone is doing - it finds hungry plan steps (a stage with no dispatch doc, a ready dispatch nobody launched, a started one idle on agent work, a gate waiting on agent tasks), writes missing dispatch docs and launches threads under its charter. Use for a scheduled conductor run, or to list what no one is doing.
allowed_tools:
  - Read
  - Write
  - Edit
  - Glob
  - Grep
  - Bash(git *)
  - Bash(gh api *)
  - Bash(ordvik *)
  - Bash(date *)
  - Bash(./scripts/*)
  - AskUserQuestion
---

# Conducting Skill

**Where planning lives.** As in `/ordvik:garden`: `<planning>` is
`projects/<project>/` in the planning repository (`.ordvik.yml`'s
`planning:`, cloned beside the code checkout as `planning/` or at
`$ORDVIK_PLANNING`), else `docs/planning/`. In the planning repository a
change is a commit straight to its `main`.

## Parsing Invocation

| Operation | Description |
|-----------|-------------|
| `run` | A conductor run under its charter (below) |
| `hungry` (or none) | List the hungry steps and who, if anyone, owns each; change nothing |

## Conductor Run

`/ordvik:conduct run`

**The charter is the specification.** Read `roles/README.md` and
`roles/conductor.md` in the planning repository (else
`<planning>/roles/conductor.md`), and each project's override in
`projects/<project>/roles/conductor.md`, which says how a launch happens
there. Where this skill and the charter differ, the charter wins.

A run starts fresh. Its state is the planning repository: the run state
file (`roles/state/conductor.yml`: `last_run`, `main`, `launched`, the
threads it started that have not ended, and `woke`, the named conductor
threads it messaged and when) and git history. A run that finds
nothing hungry, or only owned steps, ends without a commit.

### 1. Set up

1. Fetch the planning repository with full history (`git fetch
   --unshallow origin` if `git rev-parse --is-shallow-repository` says
   `true`: idle ages come from `git log`) and confirm the git identity is
   the operator's. Never commit as an agent.
2. Read the run state. For each entry in `launched`, find its thread: an
   ended thread (done, failed, stopped) or a merged PR for the dispatch
   takes it off the list. That list is what the caps count. Drop a `woke`
   entry whose plan has no hungry step left.

### 2. Find

1. `ordvik planning status --hungry --json` (add `--project <p>` to narrow).
   It lists rules 1-4 with each step's plan, dispatch doc, next task or
   waiting gate, and `idle_days` (days since the doc, or for a write-doc
   stage the plan or its dependencies, last changed on `main`).
2. Rule 5: the run driver's published state, where the project names one
   (its `AGENTS.md` says where): a run stopped unfinished whose dispatch no
   live thread and no newer run owns.
3. Rule 6: for each plan whose `conductor:` names a thread rather than
   `role/conductor`, that thread's last activity.

### 3. Drop what has an owner or waits on someone

For each step, in this order, drop it when:

- **a live thread owns it**: a project thread working, blocked or waiting
  for review, active in the last 2 days, that names the dispatch, its
  title, its stream or the plan, or opened a PR linked to it; or a thread
  in the run state's `launched` for it. Unsure counts as owned.
- **an open PR carries it**: linked on the doc (`prs:`) or on its branch
  (`gh api 'repos/<repo>/pulls?state=open&head=<owner>:<branch>'`).
- **its branch moved** in the last 2 days (rule 3).
- **it waits on the operator**: an open ask or gate for it, or a row in
  `<planning>/stalled.md` that names the operator as the unblocker.

What remains is the run's worklist, oldest `idle_days` first.

### 4. Act

Under the charter's **Alone**:

- **Rule 1**: when the plan's text and the RFC it cites say what the stage
  is, write the dispatch doc (`/ordvik:dispatch` conventions, `status:
  active`, `plan:` set) and treat it as a rule-2 step. When they do not, the
  plan needs a decision: one ask (`ordvik planning ask new`) for the plan.
- **Rules 2, 3 and 5**, and **rule 4 only when the waiting tasks are code**
  (a gate whose waiting tasks are a doc, an audit or an operator's steps
  is left for the next run, or for an ask): launch, as the project's
  override says, up to 3 this run
  and 6 open in `launched`. Record each on the plan's entry (`launched:
  "<date> project thread (conductor)"`) and in the run state.
- **Rule 6**: message the named conductor thread once with its plan's
  hungry steps, and record it in the run state's `woke` (plan, thread,
  time). A later run that finds the plan in `woke` and the thread still
  idle does not message it again: it acts on the plan's steps itself.
- A launch held by a cap is listed for the next run.
- A plan with no movement for 7 days that nothing explains gets one ask.

Never:

- launch behind an open human gate or a register row that waits on the
  operator;
- write an RFC, or reorder, re-scope, add or drop a plan's stages;
- change a code repository;
- answer an ask on the operator's behalf;
- rewrite or force-push `main`.

### 5. Report and commit

Append the run's lines to `<planning>/status/<date>-conductor.md` (date in
the operator's time zone) under a `## HH:MM` heading, in the charter's
**Reports** lines: Launched, Docs written, Woke, Held by a cap, Owned
skipped (a count), Asked. Update `roles/state/conductor.yml`, run `ordvik
planning check`, and commit as one commit starting `conductor:` (for
example `conductor: launch 2 ready dispatches, write 1 stage's doc`). Push to
`main`, rebasing if it moved. Only then send the launch messages, so a
failed push launches nothing.

## Hungry

`/ordvik:conduct hungry`

Steps 1-3 of a run, printed: each hungry step, the rule, its age, and the
owner found (or "none"). Nothing is written.
