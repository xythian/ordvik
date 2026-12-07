# ordvik

Agent toolkit for structured software development — planning model, RFC management, dispatch documents, and reporting, packaged as a Claude Code plugin.

## What is ordvik?

Ordvik packages a set of practices for AI-assisted software development as a distributable toolkit:

- **RFC management** — Lifecycle management for design proposals with a 5-phase collaborative authoring workflow
- **Dispatch documents** — Structured work definitions that break planned work into agent-executable tasks with validation
- **Development process** — One written path from goal to merged PR: when to research, write an RFC, plan and dispatch, what to ask the operator, how PRs merge (`/ordvik:process`)
- **Planning model** — Thread registry, backlog, dispatch plans with a conductor, the operator asks queue, and planning sessions
- **Reporting** — Status reports and research documents with configurable output routing

Skills work in layers: RFC management and reporting are always available. The planning layer (dispatch, threads, plans) activates when a repo adopts the planning structure. An init skill bootstraps everything.

## Installation

```bash
# Add the repo as a marketplace source
claude plugin marketplace add xythian/ordvik

# Install the plugin
claude plugin install ordvik
```

Skills are invoked as `/ordvik:rfc`, `/ordvik:dispatch`, `/ordvik:status`, etc.

### The `ordvik` CLI

The planning tools are a Go command, `ordvik planning`, over the planning
library in `planning/`. It reads dispatch docs, plans and asks
from a code repository's `docs/planning/`, or from the planning repository
with a directory per project:

```bash
go install github.com/xythian/ordvik/cmd/ordvik@latest

ordvik planning status <project>/<plan> [--json]   # threads by stage, what to do next
ordvik planning ready <project>/<plan>             # dispatch docs to launch now
ordvik planning check [<plan>]                     # validate plans, dispatch ids, projects, frontmatter YAML
ordvik planning asks [--json] [--project <p>]      # what waits on the operator
ordvik planning projects                           # projects and their repositories
ordvik planning link <project>/<id> --pr <owner/name#n> [--task <n>]... [--done]
                                                   # record a PR on its dispatch doc
ordvik planning launch <project>/<id> [--harness <h>]   # ask for a run of the doc, pushed to git
ordvik planning message <project>/<id> --text <line>    # a line for its run, at its next turn end
ordvik planning ask new --project <p> --question <q> --option "label=then"... --recommended <n>
                                                   # ask the operator to decide, pushed to git
ordvik planning ask show|wait <id>                 # read the answer back
ordvik planning ask answer <id> <n|other>          # record the operator's answer
```

`ordvik plan ...` and `ordvik asks ...` take the same arguments and print
the same output as `scripts/plan` and `scripts/asks`, whose own tests
(`tests/contract/`) run against the Go command in `go test`.

Repositories copy `scripts/plan`, `scripts/rfc`, `scripts/asks` and
`scripts/ordvik` from the plugin unchanged, so a fix is made once, here.
`ordvik scripts check` says which copies in a repository differ from the
plugin's (exit 1 if any do; `--diff` shows how), and `ordvik scripts update`
replaces them. `/ordvik:init` runs the check, and a repository's tests can:

```bash
go run github.com/xythian/ordvik/cmd/ordvik@main scripts check
```

## Skills

| Skill | Description | Layer |
|-------|-------------|-------|
| `/ordvik:init` | Bootstrap planning structure in a repo | Bootstrap |
| `/ordvik:process` | The development process from goal to merged PR | Core |
| `/ordvik:rfc` | RFC lifecycle — create, author, list, review, status updates | Core |
| `/ordvik:dispatch` | Dispatch document creation, listing, and review | Planning |
| `/ordvik:status` | Session status reports | Core |
| `/ordvik:report` | Research/topical reports | Core |
| `/ordvik:planning` | Planning sessions — review threads, triage backlog, close plans, the daily digest | Planning |
| `/ordvik:ux` | User stories per product, screenshots at phone, iPad and desktop sizes, a verdict per criterion on the PR | Core |
| `/ordvik:verify` | Review completed work for a thread or a plan | Planning |
| `/ordvik:review` | The reviewer role: review open PRs and merge, comment, hold or escalate each under its charter | Planning |
| `/ordvik:garden` | The gardener role (close what merged PRs settled, tidy, check invariants) and codebase survey templates | Planning |
| `/ordvik:conduct` | The conductor role: find plan steps nobody is doing (`ordvik planning status --hungry`), write missing dispatch docs and launch threads under its charter | Planning |
| `/ordvik:ask` | Ask the operator for a decision in one call: options, a recommendation, the answer read back from git | Planning |
| `/ordvik:asks` | Everything waiting on the operator: decide, review, do; recurring steps to automate | Planning |
| `/ordvik:research` | Conduct and record structured research — standalone docs or RFC appendices | Core |
| `/ordvik:name` | Generate names by combining stems from real languages | Utility |

## Repo Models

Ordvik supports two repo models as first-class patterns, configured via `.ordvik.yml`:

**Single-scope** — One RFC namespace, one codebase. The default for most repos.

**Multi-scope** — For monorepos where subprojects have independent RFC histories, design docs, and source paths. Each scope is a named project unit.

### Cross-Repo Dispatch

A repo can serve as a **planning hub** — hosting the backlog, thread registry, and dispatch docs — while dispatching work to **other repos**. This is common when a monorepo plans work that targets satellite repos. The dispatch doc's `repo` field declares the target, clone URL, and what reference access the agent needs back to the planning hub.

## Conventions

### Inline Markers

Documents under active editing use two marker types for asynchronous feedback:

- `COMMENT:` — Plain text, written by the user. Feedback on existing content.
- `> QUESTION:` — Blockquoted, written by the agent. Flags decisions that need user input.

Both are full-line, never inline. Both must be resolved and removed before a document is finalized. An `## Open Questions` section in the document is different — those are intentionally deferred decisions that persist in the final document.

### Convention File Discovery

Skills check for project-local convention files at well-known paths, falling back to the plugin's built-in defaults. Projects customize by creating files at the expected paths — no forking required.

## Name

From Latin *ordo* (order, arrangement) and Old Norse *vik* (inlet, harbor) — "ordered harbor," a structured place where work is organized and dispatched from.

The name follows a pattern used across the family of projects: compound words formed from stems across languages, aiming for unique, short, and evocative.

## License

Copyright 2026 Ken Fox. Licensed under the [Apache License, Version 2.0](LICENSE).
