package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xythian/ordvik/planning"
)

// The legacy layout is tested by the scripts' own tests in
// tests/contract (TestContract); these cover the planning repository.

type repo struct {
	t    *testing.T
	path string
}

func newRepo(t *testing.T, base, name, branch string) *repo {
	t.Helper()
	r := &repo{t: t, path: filepath.Join(base, name)}
	if err := os.MkdirAll(r.path, 0o755); err != nil {
		t.Fatal(err)
	}
	r.git("init", "-q", "-b", branch)
	return r
}

func (r *repo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.path
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func (r *repo) write(files map[string]string) {
	r.t.Helper()
	for rel, text := range files {
		p := filepath.Join(r.path, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
}

func (r *repo) commit(files map[string]string) {
	r.t.Helper()
	r.write(files)
	r.git("add", "-A")
	r.git("commit", "-q", "-m", "files")
}

func (r *repo) run(args ...string) (int, string) {
	r.t.Helper()
	old := dir
	dir = r.path
	defer func() { dir = old }()
	var out bytes.Buffer
	code := run(args, &out, &out)
	return code, out.String()
}

func dispatchDoc(id string, extra string, tasks int, done ...int) string {
	var b strings.Builder
	b.WriteString("---\nid: \"" + id + "\"\nbranch: feature/" + id + "\nexecutor: agent\nsource: test\n")
	if extra != "" {
		b.WriteString(extra + "\n")
	}
	b.WriteString("---\n\n# " + id + ": Title\n\n")
	for n := 1; n <= tasks; n++ {
		heading := "## Task " + string(rune('0'+n)) + ": Step"
		for _, d := range done {
			if d == n {
				heading += " — DONE"
			}
		}
		b.WriteString(heading + "\n\n")
	}
	return b.String()
}

const (
	platformProject = "project: platform\ntitle: Platform\nowns: [acme/platform]\n"
	gameProject     = `project: game
title: Game
owns: [acme/game-server]
depends_on:
  - repo: acme/platform
    paths: [game/]
`
	gamePlan = `---
plan: moo
status: active
dispatches:
  - {id: "20261025-moo-a"}
  - {id: "20261025-moo-b", after: ["20261025-moo-a", "platform/20261025-hosting:1"]}
---
`
)

func planningRepo(t *testing.T) *repo {
	r := newRepo(t, t.TempDir(), "planning", "main")
	r.commit(map[string]string{
		"planning.yml":                                   "version: 1\n",
		"projects/platform/project.yml":                  platformProject,
		"projects/game/project.yml":                      gameProject,
		"projects/game/plans/moo.md":                     gamePlan,
		"projects/platform/dispatch/20261025-hosting.md": dispatchDoc("20261025-hosting", "thread: game-hosting", 2),
		"projects/game/dispatch/20261025-moo-a.md":       dispatchDoc("20261025-moo-a", "plan: moo\nrepo: acme/game-server", 1, 1),
		"projects/game/dispatch/20261025-moo-b.md":       dispatchDoc("20261025-moo-b", "plan: moo\nrepo: acme/platform", 1),
	})
	return r
}

func states(t *testing.T, r *repo, plan string) map[string]string {
	t.Helper()
	code, out := r.run("planning", "status", plan, "--json", "--ref", "main")
	if code != 0 {
		t.Fatalf("status: %d\n%s", code, out)
	}
	var data struct {
		Project string
		Threads []struct{ ID, State, Repo, Project string }
	}
	if err := json.Unmarshal([]byte(dropNotes(out)), &data); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if data.Project != "game" {
		t.Errorf("project = %q", data.Project)
	}
	got := map[string]string{}
	for _, th := range data.Threads {
		got[th.ID] = th.State
	}
	return got
}

func TestCrossProjectWait(t *testing.T) {
	r := planningRepo(t)
	got := states(t, r, "game/moo")
	if got["20261025-moo-a"] != "started" || got["20261025-moo-b"] != "blocked" {
		t.Fatalf("states = %v", got)
	}
	// moo-a done and platform's Task 1 done: moo-b can start.
	r.commit(map[string]string{
		"projects/game/dispatch/20261025-moo-a.md":       dispatchDoc("20261025-moo-a", "plan: moo\nstatus: done", 1, 1),
		"projects/platform/dispatch/20261025-hosting.md": dispatchDoc("20261025-hosting", "thread: game-hosting", 2, 1),
	})
	got = states(t, r, "moo") // a bare slug finds the one plan of that name
	if got["20261025-moo-b"] != "ready" {
		t.Fatalf("states = %v", got)
	}
	code, out := r.run("planning", "ready", "game/moo", "--ref", "main")
	if code != 0 || strings.TrimSpace(out) != "projects/game/dispatch/20261025-moo-b.md" {
		t.Fatalf("ready: %d %q", code, out)
	}
	code, out = r.run("planning", "check", "game/moo")
	if code != 0 {
		t.Fatalf("check: %d\n%s", code, out)
	}
}

func TestCheckFindsBadCrossProjectRefsAndOwners(t *testing.T) {
	r := planningRepo(t)
	r.write(map[string]string{
		"projects/game/plans/moo.md": strings.Replace(gamePlan, "platform/20261025-hosting:1", "platform/nope:1", 1),
		"projects/other/project.yml": "project: other\nowns: [acme/platform]\ndepends_on: [acme/unowned]\n",
	})
	// check reads the working tree in the planning repository, so the
	// uncommitted edit is what it checks.
	code, out := r.run("planning", "check", "game/moo")
	if code != 1 || !strings.Contains(out, "after platform/nope:1 names no dispatch doc") {
		t.Fatalf("check plan: %d\n%s", code, out)
	}
	code, out = r.run("planning", "check")
	if code != 1 || !strings.Contains(out, "acme/platform is owned by both") ||
		!strings.Contains(out, "other depends on acme/unowned, which no project owns") {
		t.Fatalf("check: %d\n%s", code, out)
	}
}

func TestSameIDInTwoProjectsIsFine(t *testing.T) {
	r := planningRepo(t)
	r.commit(map[string]string{
		"projects/platform/dispatch/20261025-moo-a.md": dispatchDoc("20261025-moo-a", "", 1),
	})
	code, out := r.run("planning", "check")
	if code != 0 {
		t.Fatalf("check: %d\n%s", code, out)
	}
	r.commit(map[string]string{
		"projects/platform/dispatch/20261025-moo-a-copy.md": dispatchDoc("20261025-moo-a", "", 1),
	})
	code, out = r.run("planning", "check")
	if code != 1 || !strings.Contains(out, "thread platform/20261025-moo-a is claimed by 2 dispatch docs") {
		t.Fatalf("check: %d\n%s", code, out)
	}
}

func TestAsksAcrossProjectsAndRFCsFromCheckouts(t *testing.T) {
	r := planningRepo(t)
	r.commit(map[string]string{
		"projects/game/dispatch/20261025-moo-gate.md": dispatchDoc("20261025-moo-gate",
			"human_gates:\n  - \"Task 1: Approve the production rollout\"", 1),
		"projects/platform/asks/pick-dns.md": "---\nask: Pick a DNS provider\nkind: decide\nraised: 2026-10-20\n---\n",
	})
	code := newRepo(t, filepath.Dir(r.path), "platform", "master")
	code.commit(map[string]string{"docs/rfcs/0001-a.md": "# RFC 0001: A\n\n**Status**: considering\n"})
	code.git("update-ref", "refs/remotes/origin/master", "HEAD")
	t.Setenv("ORDVIK_REPOS", "")

	status, out := r.run("planning", "asks", "--json", "--ref", "main", "--today", "2026-10-25")
	if status != 0 {
		t.Fatalf("asks: %d\n%s", status, out)
	}
	var data struct {
		Asks []struct {
			ID, Project, Repo, Kind, Label string
			AgeDays                        *int `json:"age_days"`
		}
		Notes []string
	}
	if err := json.Unmarshal([]byte(out), &data); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	ids := map[string]string{}
	for _, a := range data.Asks {
		ids[a.ID] = a.Project + " " + a.Repo + " " + a.Kind
	}
	want := map[string]string{
		"dispatch:game/20261025-moo-gate:1":     "game  approve",
		"ask:platform/pick-dns":                 "platform  decide",
		"rfc:acme/platform:docs/rfcs/0001-a.md": "platform acme/platform decide",
	}
	for id, w := range want {
		if ids[id] != w {
			t.Errorf("ask %s = %q, want %q (all: %v)", id, ids[id], w, ids)
		}
	}
	// game-server has no checkout beside the planning repository.
	if len(data.Notes) != 1 || !strings.Contains(data.Notes[0], "RFCs of acme/game-server not read") {
		t.Errorf("notes = %v", data.Notes)
	}
	status, out = r.run("planning", "asks", "--ref", "main", "--today", "2026-10-25", "--project", "platform")
	if status != 0 || strings.Contains(out, "moo-gate") || !strings.Contains(out, "platform/pick-dns") {
		t.Fatalf("asks --project: %d\n%s", status, out)
	}
}

func TestLegacyThreadFieldInPlanningRepo(t *testing.T) {
	// A doc not yet renamed (thread: instead of id:) is still found by it.
	r := planningRepo(t)
	r.commit(map[string]string{
		"projects/game/dispatch/20261025-moo-a.md": strings.Replace(
			dispatchDoc("20261025-moo-a", "plan: moo", 1, 1), "id: ", "thread: ", 1),
	})
	if got := states(t, r, "game/moo"); got["20261025-moo-a"] != "started" {
		t.Fatalf("states = %v", got)
	}
}

// TestContract runs scripts/plan's and scripts/asks' own tests against
// `ordvik plan` and `ordvik asks`, the tests of `ordvik planning ask`, and
// the plugin's scripts/rfc tests.
func TestContract(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed")
	}
	if err := exec.Command("python3", "-c", "import yaml").Run(); err != nil {
		t.Skip("PyYAML is not installed")
	}
	bin := filepath.Join(t.TempDir(), "ordvik")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	for _, f := range []string{"test_plan.py", "test_asks.py", "test_ask.py", "test_rfc.py"} {
		cmd := exec.Command("python3", f)
		cmd.Dir = "../../tests/contract"
		cmd.Env = append(os.Environ(), "PLAN_CMD="+bin+" plan", "ASKS_CMD="+bin+" asks", "ORDVIK_CMD="+bin)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s: %v\n%s", f, err, out)
		}
	}
}

func TestRepoField(t *testing.T) {
	r := planningRepo(t)
	r.commit(map[string]string{
		"projects/game/dispatch/20261025-moo-a.md": dispatchDoc("20261025-moo-a",
			"plan: moo\nrepo:\n  path: ../game-server\n  url: git@github.com:acme/game-server.git", 1),
	})
	code, out := r.run("planning", "status", "game/moo", "--json", "--ref", "main")
	if code != 0 {
		t.Fatalf("status: %d\n%s", code, out)
	}
	var data struct {
		Threads []struct{ ID, Repo, Branch string }
	}
	json.Unmarshal([]byte(out), &data)
	got := map[string]string{}
	for _, th := range data.Threads {
		got[th.ID] = th.Repo + " " + th.Branch
	}
	if got["20261025-moo-a"] != "acme/game-server feature/20261025-moo-a" ||
		got["20261025-moo-b"] != "acme/platform feature/20261025-moo-b" {
		t.Fatalf("repos = %v", got)
	}
}

// dropNotes drops the note lines that status writes to stderr.
func dropNotes(out string) string {
	var kept []string
	for _, l := range strings.Split(out, "\n") {
		if !strings.HasPrefix(l, "note: ") {
			kept = append(kept, l)
		}
	}
	return strings.Join(kept, "\n")
}

// fakePRs answers PR state from a map; a PR missing from it is an error.
type fakePRs map[string]bool

func (f fakePRs) Merged(repo string, n int) (bool, error) {
	m, ok := f[fmt.Sprintf("%s#%d", repo, n)]
	if !ok {
		return false, fmt.Errorf("not reachable")
	}
	return m, nil
}

func usePRs(t *testing.T, src planning.PRSource) {
	old := prSource
	prSource = src
	t.Cleanup(func() { prSource = old })
}

func TestDoneFromMergedPRs(t *testing.T) {
	r := planningRepo(t)
	r.commit(map[string]string{
		"projects/game/dispatch/20261025-moo-b.md": dispatchDoc("20261025-moo-b",
			"plan: moo\nrepo: acme/platform\nprs:\n  - {pr: \"acme/platform#7\", done: true}", 1),
	})
	usePRs(t, fakePRs{"acme/platform#7": false})
	if got := states(t, r, "game/moo"); got["20261025-moo-b"] == "done" {
		t.Fatalf("an open PR made it done: %v", got)
	}
	usePRs(t, fakePRs{"acme/platform#7": true})
	if got := states(t, r, "game/moo"); got["20261025-moo-b"] != "done" {
		t.Fatalf("states = %v", got)
	}
	code, out := r.run("planning", "status", "game/moo", "--json", "--ref", "main", "--no-prs")
	if code != 0 || strings.Contains(out, `"state": "done"`) {
		t.Fatalf("--no-prs still read PRs: %d\n%s", code, out)
	}

	// A merged PR leaves a human gate's task, and so the dispatch, open.
	r.commit(map[string]string{
		"projects/game/dispatch/20261025-moo-b.md": dispatchDoc("20261025-moo-b",
			"plan: moo\nrepo: acme/platform\nhuman_gates:\n  - \"Task 2: Approve the rollout\"\nprs:\n  - {pr: \"acme/platform#7\", done: true}", 2),
	})
	code, out = r.run("planning", "status", "game/moo", "--ref", "main")
	if code != 0 || !strings.Contains(out, "note: game/20261025-moo-b: merged, gate open") {
		t.Fatalf("status: %d\n%s", code, out)
	}
	if got := states(t, r, "game/moo"); got["20261025-moo-b"] == "done" {
		t.Fatalf("states = %v", got)
	}

	// Tasks of a PR that is not done; an unreachable PR changes nothing.
	r.commit(map[string]string{
		"projects/game/dispatch/20261025-moo-b.md": dispatchDoc("20261025-moo-b",
			"plan: moo\nrepo: acme/platform\nprs:\n  - {pr: \"acme/platform#7\", tasks: [1]}\n  - {pr: \"acme/platform#9\", done: true}", 2),
	})
	code, out = r.run("planning", "status", "game/moo", "--ref", "main", "--json")
	if code != 0 || !strings.Contains(out, `"tasks_done": 1`) {
		t.Fatalf("status: %d\n%s", code, out)
	}
	if !strings.Contains(out, "note: PR state unknown for acme/platform") {
		t.Fatalf("no note for the unreachable PR:\n%s", out)
	}
}

func TestCheckPRsAndPublicRepos(t *testing.T) {
	r := planningRepo(t)
	r.write(map[string]string{
		"projects/platform/project.yml": "project: platform\nowns:\n  - acme/platform\n  - {repo: acme/tool, public: true}\n",
		"projects/platform/dispatch/20261025-hosting.md": dispatchDoc("20261025-hosting",
			"prs:\n  - {pr: \"acme/platform 7\"}\n  - {pr: \"acme/platform#8\", tasks: [3]}", 2),
	})
	code, out := r.run("planning", "check")
	if code != 1 || !strings.Contains(out, `pr "acme/platform 7" is not owner/name#number`) ||
		!strings.Contains(out, "acme/platform#8 names task 3, which the doc does not have") {
		t.Fatalf("check: %d\n%s", code, out)
	}
	code, out = r.run("planning", "projects", "--worktree")
	if code != 0 || !strings.Contains(out, "owns: acme/platform, acme/tool (public)") {
		t.Fatalf("projects: %d\n%s", code, out)
	}
}

func TestCheckRouting(t *testing.T) {
	r := planningRepo(t)
	r.write(map[string]string{
		"projects/platform/project.yml":                 "project: platform\nowns:\n  - acme/platform\n",
		"projects/platform/dispatch/20261028-sweep.md":  dispatchDoc("20261028-sweep", "harness: codex\nkind: batch", 1),
		"projects/platform/dispatch/20261028-survey.md": dispatchDoc("20261028-survey", "harness: gpt\nkind: chores", 1),
	})
	code, out := r.run("planning", "check")
	if code != 1 || !strings.Contains(out, `20261028-survey.md: harness "gpt" is not one of claude, codex, antigravity`) ||
		!strings.Contains(out, `20261028-survey.md: kind "chores" is not one of build, batch, review, research, triage`) ||
		strings.Contains(out, "20261028-sweep.md") {
		t.Fatalf("check: %d\n%s", code, out)
	}
}

func TestCheckFrontmatterYAML(t *testing.T) {
	r := planningRepo(t)
	r.write(map[string]string{
		"projects/platform/project.yml":                       "project: platform\nowns:\n  - acme/platform\n",
		"projects/platform/backlog/hosting.md":                "---\nitem: hosting\ntitle: Game: hosting\n---\nnotes\n",
		"projects/platform/backlog/quoted.md":                 "---\nitem: quoted\ntitle: 'Game: hosting'\n---\nnotes\n",
		"projects/platform/dispatch/archive/001-old-thing.md": "---\nid: \"001\"\nsource: review (2026-09-30): a note\n---\n# Old\n",
	})
	code, out := r.run("planning", "check")
	if code != 1 ||
		!strings.Contains(out, "projects/platform/backlog/hosting.md: frontmatter is not valid YAML") ||
		!strings.Contains(out, "projects/platform/dispatch/archive/001-old-thing.md: frontmatter is not valid YAML") ||
		strings.Contains(out, "quoted.md") {
		t.Fatalf("check: %d\n%s", code, out)
	}
}

func TestLink(t *testing.T) {
	for k, v := range map[string]string{"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.invalid",
		"GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.invalid",
		"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1"} {
		t.Setenv(k, v)
	}
	src := planningRepo(t)
	base := t.TempDir()
	remote := filepath.Join(base, "remote.git")
	if out, err := exec.Command("git", "clone", "-q", "--bare", src.path, remote).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if out, err := exec.Command("git", "clone", "-q", remote, filepath.Join(base, "planning")).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	r := &repo{t: t, path: filepath.Join(base, "planning")}

	code, out := r.run("planning", "link", "platform/20261025-hosting", "--pr", "acme/platform#12", "--task", "1")
	if code != 0 {
		t.Fatalf("link: %d\n%s", code, out)
	}
	code, out = r.run("planning", "link", "platform/20261025-hosting", "--pr", "acme/platform#14", "--done")
	if code != 0 {
		t.Fatalf("link: %d\n%s", code, out)
	}
	pushed, err := exec.Command("git", "-C", remote, "show", "main:projects/platform/dispatch/20261025-hosting.md").Output()
	if err != nil {
		t.Fatal(err)
	}
	want := "thread: game-hosting\nprs:\n  - {pr: \"acme/platform#12\", tasks: [1]}\n  - {pr: \"acme/platform#14\", done: true}\n---\n"
	if !strings.Contains(string(pushed), want) {
		t.Fatalf("pushed doc:\n%s", pushed)
	}
	if code, out = r.run("planning", "link", "platform/20261025-hosting", "--pr", "acme/platform#14", "--done"); code != 0 || !strings.Contains(out, "already links") {
		t.Fatalf("relink: %d\n%s", code, out)
	}
	if code, out = r.run("planning", "link", "platform/20261025-hosting", "--pr", "acme/platform#15", "--task", "4"); code != 1 || !strings.Contains(out, "no task 4") {
		t.Fatalf("bad task: %d\n%s", code, out)
	}
	if code, out = r.run("planning", "link", "platform/nope", "--pr", "acme/platform#15"); code != 1 || !strings.Contains(out, "no dispatch doc platform/nope") {
		t.Fatalf("unknown doc: %d\n%s", code, out)
	}
}

// A launch request and messages: written to the doc and pushed, shown by
// status --json, cleared and marked delivered by a driver, and checked.
func TestLaunchAndMessage(t *testing.T) {
	for k, v := range map[string]string{"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.invalid",
		"GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.invalid",
		"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1"} {
		t.Setenv(k, v)
	}
	src := planningRepo(t)
	src.commit(map[string]string{
		"planning.yml": "version: 1\nauto_launch: [batch]\n",
		"projects/game/dispatch/20261025-moo-h.md": dispatchDoc("20261025-moo-h", "plan: moo\nexecutor: human", 1),
	})
	base := t.TempDir()
	remote := filepath.Join(base, "remote.git")
	if out, err := exec.Command("git", "clone", "-q", "--bare", src.path, remote).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if out, err := exec.Command("git", "clone", "-q", remote, filepath.Join(base, "planning")).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	r := &repo{t: t, path: filepath.Join(base, "planning")}
	pushed := func() string {
		t.Helper()
		out, err := exec.Command("git", "-C", remote, "show", "main:projects/game/dispatch/20261025-moo-b.md").Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}

	if code, out := r.run("planning", "launch", "game/20261025-moo-b", "--harness", "codex", "--by", "conductor"); code != 0 {
		t.Fatalf("launch: %d\n%s", code, out)
	}
	if doc := pushed(); !strings.Contains(doc, `launch: {harness: "codex", requested_by: "conductor", requested_at: "`) {
		t.Fatalf("pushed doc:\n%s", doc)
	}
	if code, out := r.run("planning", "launch", "game/20261025-moo-b", "--harness", "aider"); code != 1 || !strings.Contains(out, `harness "aider"`) {
		t.Errorf("unknown harness: %d\n%s", code, out)
	}
	if code, out := r.run("planning", "launch", "game/20261025-moo-h"); code != 1 || !strings.Contains(out, "executor: human") {
		t.Errorf("a human doc: %d\n%s", code, out)
	}
	for _, text := range []string{"Rebase on main first.", `Then run "make test" & say: done?`} {
		if code, out := r.run("planning", "message", "game/20261025-moo-b", "--text", text, "--by", "ken"); code != 0 {
			t.Fatalf("message: %d\n%s", code, out)
		}
	}
	if code, out := r.run("planning", "message", "game/20261025-moo-b", "--text", "two\nlines"); code != 2 || !strings.Contains(out, "one line") {
		t.Errorf("two lines: %d\n%s", code, out)
	}
	doc := pushed()
	if !strings.Contains(doc, "messages:\n  - {id: \"m1\", text: \"Rebase on main first.\", from: \"ken\", at: \"") ||
		!strings.Contains(doc, `{id: "m2", text: "Then run \"make test\" & say: done?", from: "ken"`) {
		t.Fatalf("pushed messages:\n%s", doc)
	}

	code, out := r.run("planning", "status", "game/moo", "--json", "--offline")
	if code != 0 {
		t.Fatalf("status: %d\n%s", code, out)
	}
	var data struct {
		Threads []struct {
			ID     string
			Launch *struct {
				Harness     string `json:"harness"`
				RequestedBy string `json:"requested_by"`
			}
			Messages []struct{ ID, Text, From string }
		}
	}
	if err := json.Unmarshal([]byte(dropNotes(out)), &data); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, th := range data.Threads {
		if th.ID == "20261025-moo-b" && (th.Launch == nil || th.Launch.Harness != "codex" || th.Launch.RequestedBy != "conductor" || len(th.Messages) != 2 || th.Messages[1].Text != `Then run "make test" & say: done?`) {
			t.Errorf("status: %+v", th)
		}
	}
	if code, out := r.run("planning", "check", "--offline"); code != 0 {
		t.Errorf("check: %d\n%s", code, out)
	}

	// A driver clears the request and marks a message delivered, in place
	// (it commits them with its own record), or pushed.
	if code, out := r.run("planning", "launch", "game/20261025-moo-b", "--clear", "--in-place"); code != 0 || !strings.Contains(out, "Cleared") {
		t.Fatalf("clear in place: %d\n%s", code, out)
	}
	local, _ := os.ReadFile(filepath.Join(r.path, "projects/game/dispatch/20261025-moo-b.md"))
	if strings.Contains(string(local), "launch:") || !strings.Contains(pushed(), "launch:") {
		t.Errorf("in place should edit the working tree only:\n%s", local)
	}
	r.git("checkout", "-q", "--", ".")
	if code, out := r.run("planning", "message", "game/20261025-moo-b", "--delivered", "m1"); code != 0 {
		t.Fatalf("delivered: %d\n%s", code, out)
	}
	if code, out := r.run("planning", "message", "game/20261025-moo-b", "--delivered", "m1"); code != 0 || !strings.Contains(out, "already delivered") {
		t.Errorf("delivered twice: %d\n%s", code, out)
	}
	if code, out := r.run("planning", "message", "game/20261025-moo-b", "--delivered", "m9"); code != 1 || !strings.Contains(out, "no message m9") {
		t.Errorf("an unknown message: %d\n%s", code, out)
	}
	if code, out := r.run("planning", "launch", "game/20261025-moo-b", "--clear"); code != 0 {
		t.Fatalf("clear: %d\n%s", code, out)
	}
	doc = pushed()
	if strings.Contains(doc, "launch:") || !strings.Contains(doc, `{id: "m1", text: "Rebase on main first.", from: "ken", at: "`) || !strings.Contains(doc, `delivered_at: "`) ||
		strings.Count(doc, "delivered_at") != 1 {
		t.Errorf("after the driver:\n%s", doc)
	}

	// check: a launch on a done doc, a bad message, an unknown auto_launch kind.
	r.commit(map[string]string{
		"planning.yml": "version: 1\nauto_launch: [batch, deploy]\n",
		"projects/game/dispatch/20261025-moo-a.md": dispatchDoc("20261025-moo-a", "plan: moo\nrepo: acme/game-server\nstatus: done\nlaunch: {harness: claude}\nmessages:\n  - {id: m1}\n  - {id: m1, text: x}", 1, 1),
	})
	code, out = r.run("planning", "check")
	for _, want := range []string{"launch requested, but the doc is done", "messages[0] (m1) has no text", "messages[1]: id m1 is used twice", `auto_launch kind "deploy"`} {
		if code != 1 || !strings.Contains(out, want) {
			t.Errorf("check wants %q: %d\n%s", want, code, out)
		}
	}
}

func TestHungry(t *testing.T) {
	r := newRepo(t, t.TempDir(), "planning", "main")
	r.commit(map[string]string{
		"planning.yml":                  "version: 1\n",
		"projects/game/project.yml":     gameProject,
		"projects/platform/project.yml": platformProject,
		"projects/game/plans/moo.md": `---
plan: moo
status: active
conductor: role/conductor
dispatches:
  - {id: "20261025-moo-done"}
  - {id: "moo-sketch", title: "A stage with no doc", after: ["20261025-moo-done"]}
  - {id: "moo-later", title: "Waits on the sketch", after: ["moo-sketch"]}
  - {id: "20261025-moo-ready"}
  - {id: "20261025-moo-asked"}
  - {id: "20261025-moo-started"}
  - {id: "20261025-moo-gated"}
  - {id: "20261025-moo-abandoned"}
---
`,
		"projects/platform/plans/host.md":                "---\nplan: host\nstatus: active\ndispatches:\n  - {id: \"20261025-loose\"}\n---\n",
		"projects/game/dispatch/20261025-moo-done.md":    dispatchDoc("20261025-moo-done", "plan: moo\nstatus: done", 1, 1),
		"projects/game/dispatch/20261025-moo-ready.md":   dispatchDoc("20261025-moo-ready", "plan: moo", 2),
		"projects/game/dispatch/20261025-moo-asked.md":   dispatchDoc("20261025-moo-asked", "plan: moo\nlaunch: {requested_by: conductor, requested_at: \"2026-10-26T00:00:00Z\"}", 1),
		"projects/game/dispatch/20261025-moo-started.md": dispatchDoc("20261025-moo-started", "plan: moo", 3, 1),
		// started, but its next task is the operator's: not hungry
		"projects/game/dispatch/20261025-moo-gated.md": dispatchDoc("20261025-moo-gated", "plan: moo\nhuman_gates:\n  - \"Task 2: operator approves\"", 3, 1),
		// abandoned: never hungry, though the plan reads it as ready
		"projects/game/dispatch/20261025-moo-abandoned.md": dispatchDoc("20261025-moo-abandoned", "plan: moo\nstatus: abandoned", 1),
		// launch requested, so not rule 2, but its gate on Task 3 still waits on Tasks 1-2
		"projects/platform/dispatch/20261025-loose.md": dispatchDoc("20261025-loose", "plan: host\nlaunch: {requested_by: conductor}\nhuman_gates:\n  - \"Task 3: Do: run it on the host\"", 3),
		// the same in no plan: not a plan step
		"projects/platform/dispatch/20261025-planless.md": dispatchDoc("20261025-planless", "human_gates:\n  - \"Task 3: Do: run it\"", 3, 1),
	})
	hungry := func(today string, extra ...string) map[string]string {
		t.Helper()
		args := append([]string{"planning", "status", "--hungry", "--json", "--ref", "main", "--no-prs", "--today", today}, extra...)
		code, out := r.run(args...)
		if code != 0 {
			t.Fatalf("status --hungry: %d\n%s", code, out)
		}
		var data struct {
			Hungry []struct {
				Kind, ID, Plan, Project string
				Next                    []string
			}
		}
		if err := json.Unmarshal([]byte(dropNotes(out)), &data); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		got := map[string]string{}
		for _, s := range data.Hungry {
			got[s.Project+"/"+s.ID] = s.Kind + " " + strings.Join(s.Next, ",")
		}
		return got
	}
	// The commits are today: started and gated steps are not idle yet.
	now := time.Now().UTC().Format("2006-01-02")
	got := hungry(now)
	want := map[string]string{"game/moo-sketch": "write-doc ", "game/20261025-moo-ready": "launch "}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("today: got %v, want %v", got, want)
	}
	later := time.Now().UTC().AddDate(0, 0, 3).Format("2006-01-02")
	got = hungry(later)
	want["game/20261025-moo-started"] = "resume 2"
	want["platform/20261025-loose"] = "unreachable 1,2"
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("idle: got %v, want %v", got, want)
	}
	got = hungry(later, "--project", "platform")
	if len(got) != 1 || got["platform/20261025-loose"] == "" {
		t.Fatalf("--project platform: %v", got)
	}
	got = hungry(later, "game/moo")
	if len(got) != 3 || got["platform/20261025-loose"] != "" {
		t.Fatalf("one plan: %v", got)
	}
	code, out := r.run("planning", "status", "--hungry", "--ref", "main", "--no-prs", "--today", later)
	if code != 0 || !strings.Contains(out, "1 Write the dispatch doc (1)") || !strings.Contains(out, "next: Task 2") {
		t.Fatalf("text: %d\n%s", code, out)
	}
}
