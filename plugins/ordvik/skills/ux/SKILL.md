---
name: ux
description: Validate and evaluate a product's user experience against its user stories. Keeps each product's stories, drives the app through them at phone, iPad and desktop sizes (or a terminal for CLI and TUI), captures screenshots with automatic checks, judges each acceptance criterion from the shots, and attaches the evidence to the PR. Also records the interface choice for a story (CLI, TUI, web/PWA, native GUI, game) and why.
allowed_tools:
  - Read
  - Write
  - Edit
  - Glob
  - Grep
  - Bash(node *)
  - Bash(git log *)
  - Bash(git diff *)
  - Bash(git status *)
  - Bash(git rev-parse *)
  - Bash(gh api *)
  - Task
  - AskUserQuestion
---

# UX Validation Skill

Tests pass and the experience is still wrong: a filter that isn't on the phone, a tap that opens instead of selecting, a button whose label vanishes when pressed. This skill makes "is the experience right?" a step with evidence, the way tests make "does it work?" one.

Three parts, each its own file:

1. **Stories**: what the experience must be, per product, as user stories with acceptance criteria a person can judge from a screenshot. `<product>/stories.yml` (format: `references/stories-format.md`).
2. **Capture**: a drive script walks each story the way a person would on each surface, and `scripts/capture.mjs` keeps screenshots, automatic checks and console errors.
3. **Judging**: a reviewer, model or human, reads the shots against each criterion and writes a verdict with the shot that decides it (`references/judging.md`). The report goes on the PR.

Choosing the interface itself (CLI or web, rich or simple) is recorded with the stories: `references/tradeoffs.md`.

## Parsing invocation

The user invokes as `/ordvik:ux <command> [args]`. Conversational asks ("check the UX of X", "screenshot the sorter on an iPad", "does this meet its stories?", "write user stories for X") are this skill too.

| Command | What it does |
|---|---|
| `stories <product>` | Write or revise a product's stories and its drive script |
| `check <product> [--story <id>] [--surface <s>] [--base-url <url>]` | Capture and judge; the default command |
| `pr <product> [<owner/repo#n>]` | `check`, then post the report on the PR |
| `choose <story or feature>` | Decide and record the interface kind for a story (`references/tradeoffs.md`) |

## Where stories live

Stories live with the product's code, so a PR that changes the experience changes its stories in the same diff.

1. `.ordvik.yml`: a scope may declare `ux: <dir>`; products are its subdirectories.
2. Otherwise `<scope source>/ux/<product>/` (multi-scope) or `ux/<product>/` (single scope).

Each product directory holds `stories.yml` and `drive.mjs`. Evidence (`ux-evidence/`) is never committed; see "Evidence" below.

## `stories`: writing stories

1. Read what exists: the product's RFC or design doc, README, any earlier stories, and the app itself (run it). Stories describe the experience the product promises, not the current code: when the app falls short, the story stays and the verdict says so.
2. Pick 4 to 8 stories that carry the product: the jobs a person opens it to do, plus one for recovering from a mistake and one for learning it. A story is one job, done end to end, by a named kind of person (`as`), with its reason (`so`).
3. Give each 3 to 5 **criteria**. Each must be judgeable from a screenshot or a transcript by someone who never saw the code: "the active filter is visible", not "filter state is stored". Name the surface when a criterion only holds on one ("without a keyboard on touch surfaces").
4. Give each story its **surfaces**: where a person really does this job. Not every story belongs on the phone.
5. Write `drive.mjs`: one function per story that drives the app the way that person would on that surface (keys on desktop, taps and swipes on touch: see `references/stories-format.md` for the helpers) and calls `shot()` wherever a criterion can be judged. Use `expect()` only for what the story can't go on without (the write landed, the view opened). Export `reset()` when stories change state, so every run starts clean.
6. Record the interface choice in `interface:` when the product has one to make or has made one (`references/tradeoffs.md`).
7. Run `check` once to prove the drive script, and show the stories to the user before relying on them: they are the product's spec for experience.

## `check`: capture and judge

1. **Capture.** From the product's repo:

   ```sh
   node "${CLAUDE_PLUGIN_ROOT}/skills/ux/scripts/capture.mjs" <dir>/stories.yml --out ux-evidence/<product> --keep-going
   ```

   It starts the product from `start:` (or uses `--base-url` for one already running), runs each story on each of its surfaces in a fresh browser context, and writes `contact.html` (every shot, story by story), `report.md` (criteria tables with empty verdicts, plus the automatic checks) and `manifest.json`. Needs Node and `python3` with PyYAML, and for web and PWA products Playwright with a Chromium: capture looks for `playwright` from the product's git top level, then the stories file's directory and the current directory, then the global `NODE_PATH` (where cloud sessions have it). On a machine without it, `npm install -D playwright && npx playwright install chromium` in the product. A drive failure is evidence too: it shoots the screen at the failure and goes on with `--keep-going`.

   Chromium emulates each device's size, scale, touch and user agent. It is not Safari: say so in the report, and leave engine-specific questions (installability, Safari gesture conflicts, real scrolling feel, speed on the device) to a person on the device.

2. **Judge.** Read every shot (the Read tool shows images) and fill `report.md` per `references/judging.md`: a verdict per criterion per surface, the deciding shot, the automatic checks triaged, and quality notes beyond the criteria. When the run is large, give each story to a subagent with its shots and the judging reference, and merge their tables; the judge never sees the code, only the stories and the shots.

3. **Fix the drive, not the verdict.** When a shot can't decide a criterion, the verdict is **not shown** and the drive script needs another `shot()`; add it and re-run that story (`--story <id>`) before reporting.

4. **Report** to the user: the verdict line (how many criteria met, partly, not met, per surface), the findings that matter most, each with its shot, and where the evidence is.

## `pr`: evidence on a pull request

Run `check` on the PR's branch, then post the report as one PR comment (`gh api repos/<owner>/<repo>/issues/<n>/comments -F body=@report.md`, the repo's footer rules apply). The comment carries the verdict tables and findings; shots go where the reviewer can open them:

- In a Claude project, copy `ux-evidence/<product>/` under the project's files and attach `contact.html` and the shots that decide "not met" verdicts to the thread's reply.
- Otherwise attach the decisive shots to the PR by hand, or publish `contact.html` where the reviewer can open it.

Never commit evidence to the product's repository: it is large, changes every run, and goes stale. A PR that changes the experience should change `stories.yml` or `drive.mjs` in the same diff, and its reviewer compares the new shots against the stories.

When a PR changes UI on a product with no stories yet, say so in the PR and offer `stories <product>`.

## Interfaces beyond the browser

| Kind | How capture works |
|---|---|
| `web`, `pwa` | Playwright, as above |
| `cli` | `term.run(cmd)` keeps the command's transcript; `shot()` saves it as text |
| `tui` | `term.tmux.start(cmd)`, `term.tmux.keys(...)`, `term.tmux.capture()`; `shot()` saves the pane |
| `gui` (native) | Not driven by `capture.mjs`. Use the platform's UI test runner (XCUITest, etc.) or computer use on the user's device to take the same named shots into `ux-evidence/<product>/<story>/<surface>/`, then judge them the same way |
| `game` | Drive with the game's own harness or scripting hook where one exists; otherwise a person plays the story and records it. Criteria are about what a player sees and can do |

The judging, the report and the PR step are the same for every kind.

## Testing the script

`node --test plugins/ordvik/skills/ux/scripts/capture.test.mjs` runs browser-free smoke tests (a cli product end to end, and the stories-file checks); CI runs them with `node --check` when the script changes.

## Rules

- Stories are the spec. A verdict is "not met" when the app falls short, even when the code does what its author meant.
- One verdict per criterion per surface, each with the shot that decides it. No verdict without a shot.
- Automatic checks are prompts, not verdicts: a 32 px button on a desktop-only control is fine; the same button as the only way to do a story's job on a phone is a finding.
- Say what emulation can't show. Device-only questions go to the user as a short list, not a verdict.
