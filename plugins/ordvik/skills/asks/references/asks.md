# Operator asks

**Where planning lives.** `<planning>` below is the project's planning directory: `projects/<project>/` in the planning repository when `.ordvik.yml` names one (`planning: {repo: <owner>/<planning-repo>, project: <project>}`; cloned beside the code checkout as `planning/`, or at `$ORDVIK_PLANNING`), else `docs/planning/` in the repository. In the planning repository the backlog is one file per item in `backlog/` (ordered by `priority`, then `rank`) and threads are files in `threads/`, where `docs/planning/` has `backlog.md` and `threads.md`; status reports are in `status/` (else `docs/status/`); dispatch docs carry `id:`, `thread:` and `repo:` (else the id is `thread:`); plans list `dispatches:` (else `threads:`); and a change is a commit straight to its `main` (fetch, change, `scripts/plan check`, commit, push), not a PR. `scripts/plan` and `scripts/asks` read either layout (in the planning repository they run `ordvik planning`).

Much of the work here waits on one person. An RFC needs accepting, a PR
needs merging, a tailnet grant needs adding, a restore drill needs running
in production, a decision card sits unanswered in a project thread. Each of
these is recorded somewhere, but in a dozen different places. When a lot
is in flight, the operator has no single answer to "what is waiting on me?",
and an ask buried in a thread is easy to miss.

This doc defines an **ask**, the **status tool** that collects asks from
where they already live (`scripts/asks`), the **sweep** that adds what git
cannot see, and how recurring asks turn into automation.

## Principles

1. **Read asks where they live.** A human gate belongs in its dispatch doc,
   a plan gate in its plan, an RFC decision in the RFC. The tool reads
   those. Nobody copies them into a second list that can drift.
2. **A file only for an orphan.** An ask with no doc to live in gets one
   small file of its own, so two threads adding asks never touch the same
   file.
3. **Every ask ends with an answer.** It is done, decided, rejected,
   deferred to a date, or sent to be automated. An ask never just goes
   quiet.
4. **An ask the operator keeps getting is a missing command.** A human
   gate is for what only a person can do; a list of commands to type is a
   command nobody has written yet. Kinds of steps that keep coming back
   are counted and become backlog items.

## What an ask is

An ask is something only the operator can move. It has a **kind**, which
is the verb. Production steps made of existing commands are `approve`, not
`do`: the operator approves the dry run and an agent runs it.

| Kind | Examples |
|---|---|
| `decide` | Accept or reject an RFC; answer a decision card; pass a plan gate; choose between next steps |
| `review` | Review and merge a PR; check an app on a phone or iPad; verify a production result |
| `approve` | Approve a dry run (a deploy, a migration, a converge) that an agent then runs with `--commit` where the operator's credentials are, for example a Remote Control session on their machine |
| `do` | Steps that need the operator's own hands, devices or accounts: a policy edit in a console, a credential in a password manager, a check on a phone, files only they have |

It also has **categories** for the kind of step it is: `tailnet-policy`,
`restore-drill`, `production-rollout`, `device-check`, `credentials`,
`rfc`, or any other word an ask file names. Categories are how recurring
work becomes visible.

## Where asks come from

| Source | An ask when | Read from |
|---|---|---|
| Dispatch docs | An entry in `human_gates` whose `## Task N` heading is not marked `— DONE`, in an unarchived doc that is not `done` or `superseded` | The ref (`origin/master`) |
| Plans | A gate without `passed:` that an unfinished thread waits on | The working tree |
| RFCs | Status `considering`, under any `docs/rfcs/` in the repo | The ref |
| Ask files | A file in `<planning>/asks/` with no `answered:` | The working tree |
| Open PRs | Waiting on the operator's review or merge | The sweep (GitHub) |
| Agent threads | Blocked on the operator, or holding an open decision card | The sweep |

Draft RFCs are not asks; they are still being written. The tool counts
them and lists those untouched for 60 days (`--all`), because a long-idle
draft is a triage question: revive it, park it, or reject it.

A human gate whose earlier tasks are not marked `— DONE` is listed under
"Not reachable yet", with the tasks it waits on. It is not counted as an
ask and is no candidate to automate. In `--json` it keeps state `ready`
and carries the tasks in `unmarked`, so a reader decides from those: either a
thread still owes the earlier work, or the doc is stale because the work
shipped and nobody marked the tasks or closed the dispatch. Both are a
thread's or the gardener's to fix, not the operator's.

### Ask files

An ask with no doc to live in, such as files only the operator has, a
choice recorded only in a backlog note, or a grant a thread found it needs,
gets one file in `<planning>/asks/<slug>.md`:

```yaml
---
ask: Export three CR3 and three ProRAW files for photo-import's RAW tests
kind: do                     # decide | review | do
category: files              # optional; a word or a list
from: "Claude project thread: photo-import state assessment"
unblocks: photo-import RAW support    # optional; a string or a list
raised: 2026-10-17
defer_until: 2026-10-27      # optional; hidden from the open list until then
---

Context: what is needed, why, and links to the thread, PR or doc.
```

When it is answered, add `answered:` (a date), `outcome:` (`done`,
`decided`, `rejected`, `automate` or `dropped`) and `answer:` (one line,
with a link to whatever records the result), and `git mv` it to
`<planning>/asks/archive/`. For `automate`, the answer names the
backlog item or dispatch that will build the command.

### The decision shape

A decision is asked in one shape wherever it lives, so it can be answered
with one tap: a question, two to four options, one recommended, and a few
sentences of context. Ask files, dispatch gates and plan gates all take the
same optional fields:

```yaml
ask: Ship the new parser behind a flag?
kind: decide
from: {thread: "Parser rewrite", pr: acme/app#12, head: "77b03c31", dispatch: demo/20261028-parser}
options:                     # 2 to 4
  - {label: "Behind a flag", then: "the old parser stays the default for a week"}
  - {label: "Replace now", then: "the old parser is deleted in this PR"}
recommended: 0               # the option's index, from 0
context: |
  At most 120 words: why this is asked now and what each answer changes.
```

`from.head`, with `from.pr`, is the PR head commit the ask is about (7 to
40 hex digits, quoted). An ask about code gives it, so that an answer is
never taken for a later push: an inbox should show an ask whose PR has
moved on as stale, with nothing to answer. `from` is still allowed as plain text. A dispatch gate with the shape is a
mapping whose `ask` is the gate's usual text:

```yaml
human_gates:
  - "Task 2: Production rollout"          # a plain gate, as before
  - ask: "Task 3: Ship the new parser behind a flag?"
    options:
      - {label: "Behind a flag", then: "..."}
      - {label: "Replace now", then: "..."}
    recommended: 0
```

A plan gate keeps its `id` and gains the same fields. An ask with options
is a `decide` ask unless it names another `kind`.

An ask file's decision can also be **quick**: `quick: true`, written by
`ask new --quick`. A quick decision is one the operator answers with one
tap where quick questions are asked (an inbox that posts them to chat),
because the ask holds everything needed to choose: two to four options, a
recommendation and a few lines of context, with nothing to read behind a
link. Which harness to launch on, whether to relaunch a stopped run, keep
or drop a flaky check: these are quick. A design question, a review
escalation, or anything that asks the operator to read an RFC or a
document first is not, and `ask new --quick` (and `asks check`) refuses a
quick ask that links an RFC (`RFC 0135`, `docs/rfcs/...`) or a document
(a Markdown file, a Google doc, a published artifact). Only a `decide` ask
file is quick; a gate is not.

Once answered, the ask carries `answered:` (a date), `answer:` (the chosen
option's index, or `other`), `answer_text:` (the operator's words; needed
with `other`), `answered_by:`, and `answered_via:` when the answer says
where it was given (`chat`, `dashboard`). An answered ask file also has its
`outcome:` and moves to `archive/`; an answered gate stays where it is and
leaves the open list. Its dispatch task is still marked `— DONE` when the
work is done, and a plan gate is still `passed:` by the plan's conductor.

`ordvik planning ask` writes all of this, so agents do not edit the YAML
by hand (`/ordvik:ask`):

```bash
ordvik planning ask new --project <p> --question "..." --option "label=then" --option "label=then" \
  --recommended 0 --context "..." [--from-thread ... --from-pr owner/name#n [--from-head <sha>] --from-dispatch p/id] [--quick]
ordvik planning ask new --gate <p>/<dispatch>:<task> ...     # or --gate plan:<p>/<plan>:<gate>
ordvik planning ask show <id> [--json]                       # the ask and its answer
ordvik planning ask wait <id> [--timeout 15m]                # exit 0 answered, 3 still open
ordvik planning ask answer <id> <n|other> [--text ...] [--via chat]  # record the operator's answer
```

Each command commits to the planning repository's `main` and pushes,
starting again on the new tip when another writer got there first, so an
agent needs nothing but a push to the planning repository to ask and to
read the answer. An inbox that renders asks writes answers the same way.
When `planning.yml` sets `ask_url` (with `{id}` for the ask's id), `ask new`
prints the ask's link.

Ask files come from whoever finds the ask: a thread that needs something
it cannot put in its own dispatch doc, the conductor of a plan, or the
weekly planning session. If an ask belongs to a doc, it goes in that doc.
A human gate goes in its dispatch doc, and a plan gate goes in its plan.

## The status tool

```bash
scripts/asks status --fetch        # the queue: Decide, Review, Do, then deferred and candidates to automate
scripts/asks status --json         # the same, for an agent
scripts/asks status --all          # also list RFC drafts untouched for 60+ days
scripts/asks check                 # validate ask files and the decision shape; warn about gate entries with no matching task
```

`asks status --json` carries each ask's `options`, `recommended`,
`context`, `from` and `quick` when it has them.

Within each kind, asks are ordered by how many plan threads they unblock,
then by whether their dispatch's earlier tasks are all marked done, then by
age. The age is how long ago the dispatch doc or ask file was added, or how
long an RFC at `considering` has been idle. Ages need full history, so the
tool says when the clone is shallow.

A gate names its kind: as a mapping with `kind:` (`decide`, `review`,
`approve` or `do`), or by starting with the verb (`Approve: ...`,
`Do: ...`, `Review:`, `Verify:`, `Check:`, `Decide:`, `Choose:`). New
gates should, because a dashboard can put each kind in its own lane: decisions,
go-aheads, and the operator's hands-on steps. Otherwise kinds and
categories of dispatch gates are inferred from the gate's
wording, in order: devices, a console, a password manager, network grants
and restore drills make it `do`; "accept", "confirm" and "design" make it
`decide`; "review", "check" and "verify" make it `review`; "approve",
"production", "converge", "upgrade" and "bootstrap" make it `approve`;
other action verbs make it `do`. An ask
file states its own. Run `check` with the repo's fast tests.

The tool shares its git and dispatch parsing with `scripts/plan`, and like
it needs only git and PyYAML.

## The sweep

Open PRs and agent threads are not in git, so the full queue is put
together by an agent that can see all three:

1. `scripts/asks status --fetch --json`.
2. Open PRs on the repos (GitHub): the ones waiting on the operator's
   review or merge, each with its CI state and anything else it waits on.
   A draft RFC PR is a `review` ask, because the RFC needs reading before
   it can be decided.
3. Agent threads (a Claude project's threads, or wherever agents report)
   that are blocked or review-ready: what each needs from the operator, in
   one line, with a link. An unanswered decision card is a `decide` ask.
4. Merge the three lists. An ask seen in more than one place, such as a
   dispatch gate a thread is also asking about, is listed once with both
   links.
5. Report the result grouped by kind, most unblocking first, with
   candidates to automate and stale gates at the end.

The sweep (`/ordvik:asks sweep`) runs as a step of every planning session
(`/ordvik:planning`, whose report carries its sections) and any time the
operator asks what needs them. It changes nothing by itself. Stale gates,
answered asks and new automation items are closed or added through the
planning session's PR.

## Turning recurring asks into commands

`scripts/asks status` ends with **Candidates to automate**: every category
with three or more open `do` asks. `approve` asks are not counted, because
the operator's approval is the part that should stay. Each planning session looks at that list
and, for each candidate, decides one of:

- **Automate**: add a backlog item for a command that does the step, with
  the operator approving a dry run instead of typing commands. The asks
  that prompted it point at the item.
- **Keep**: the step genuinely needs a person, such as handling a device or
  making a judgement. Say why in the planning record so it is not raised
  again every week.

## Why not more

- **No queue service.** Asks live in the docs that own them and in a small
  directory of files. The sweep needs no state of its own.
- **No GitHub API in the tool.** It runs the same in a cloud container, on
  an agent VM and on a laptop. The sweep adds PRs, because the agent running
  it has GitHub access anyway.
- **No copying gates into ask files.** A gate that is stale gets fixed in
  its dispatch doc, which is where the next reader looks.
