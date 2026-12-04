package planning

import (
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// A hungry plan step is one that nobody is doing and someone should: the
// conductor role's worklist. Rules 1-4 of the conductor charter
// (roles/conductor.md in the planning repository) are computed here from
// planning state alone; what needs more than that (a live thread, an open
// PR, a commit in a code repository) is the conductor's own check.

// HungryIdleDays is how long a started dispatch, or one whose human gate
// waits on agent tasks, goes untouched before it counts as hungry.
const HungryIdleDays = 2

// Hungry rules, as the conductor charter numbers them.
const (
	HungryWriteDoc    = "write-doc"   // 1: a stage with no dispatch doc whose after is met
	HungryLaunch      = "launch"      // 2: a ready dispatch with no launch request
	HungryResume      = "resume"      // 3: a started dispatch whose next task is agent work, idle
	HungryUnreachable = "unreachable" // 4: a human gate waiting on unmarked agent tasks, idle
)

var hungryRule = map[string]int{HungryWriteDoc: 1, HungryLaunch: 2, HungryResume: 3, HungryUnreachable: 4}

// HungryStep is one hungry plan step.
type HungryStep struct {
	Rule    int     `json:"rule"`
	Kind    string  `json:"kind"`
	Project string  `json:"project,omitempty"`
	Plan    string  `json:"plan,omitempty"`
	ID      string  `json:"id"`
	Title   string  `json:"title"`
	Doc     *string `json:"doc"`
	Repo    string  `json:"repo,omitempty"`
	// Next is the task to do next (rule 3) or the unmarked tasks a gate
	// waits on (rule 4).
	Next []string `json:"next,omitempty"`
	// Gate is the human gate's text (rule 4).
	Gate string `json:"gate,omitempty"`
	// Since is the newest planning commit that bears on the step: the
	// doc's last change, or for rule 1 the plan's or its dependencies'.
	Since    *string `json:"since"`
	IdleDays *int    `json:"idle_days"`
}

// Hungry lists the hungry steps of plans (every active plan when the
// caller passes them all), including a waiting human gate on one of their
// dispatch docs. docs carry done derived from merged PRs when the caller
// wants that; branches are the remote branches Evaluate reads.
func (v *View) Hungry(plans []*Plan, docs *Docs, branches map[string]bool, today time.Time, only string) []*HungryStep {
	repo := v.Store.Layout == LayoutRepo
	ref := v.gitRef()
	dates := map[string]time.Time{}
	for _, p := range v.Projects {
		if only != "" && p.Name != only {
			continue
		}
		for _, dir := range []string{p.DispatchDir(), p.PlansDir()} {
			for k, d := range v.Store.Git.PathDates(ref, dir, false) {
				dates[k] = d
			}
		}
	}
	rel := func(p string) string {
		if filepath.IsAbs(p) {
			if r, err := filepath.Rel(v.Store.Root, p); err == nil {
				return filepath.ToSlash(r)
			}
		}
		return p
	}
	age := func(s *HungryStep, paths ...string) {
		var newest time.Time
		for _, p := range paths {
			if d, ok := dates[rel(p)]; ok && d.After(newest) {
				newest = d
			}
		}
		if newest.IsZero() {
			return
		}
		date := isoDate(newest)
		days := int(today.Sub(newest).Hours() / 24)
		if days < 0 {
			days = 0
		}
		s.Since, s.IdleDays = &date, &days
	}
	idle := func(s *HungryStep) bool { return s.IdleDays == nil || *s.IdleDays >= HungryIdleDays }

	var out []*HungryStep
	listed := map[string]*HungryStep{} // by dispatch key
	for _, pl := range plans {
		if only != "" && pl.Project != only {
			continue
		}
		slug := pl.Slug
		threads := pl.Evaluate(docs, branches, repo)
		for i, t := range threads {
			raw := pl.Threads[i]
			key := raw.key(pl.Project)
			doc := docs.Get(key)
			if doc != nil && doc.Status != "active" && doc.Status != "" {
				continue // abandoned, or any status but active: nobody's step
			}
			s := &HungryStep{Plan: slug, ID: t.ID, Title: t.Title, Doc: t.Doc}
			if repo {
				s.Project = pl.Project
				s.Repo = t.Repo
			}
			switch t.State {
			case "write-doc":
				s.Kind = HungryWriteDoc
				paths := []string{pl.Path}
				for _, a := range t.After {
					dep, _, _ := strings.Cut(a, ":")
					if d := docs.Get(Qualify(pl.Project, dep)); d != nil && !strings.HasPrefix(a, "gate:") {
						paths = append(paths, d.Path)
					}
				}
				age(s, paths...)
			case "ready":
				if doc == nil || doc.Launch != nil {
					continue
				}
				s.Kind = HungryLaunch
				age(s, doc.Path)
			case "started":
				if doc == nil {
					continue // launched from a doc not yet on the ref: someone has it
				}
				next, ok := doc.nextTask()
				if !ok {
					continue // its next task is a human gate, or it has none left
				}
				s.Kind = HungryResume
				if next != "" {
					s.Next = []string{next}
				}
				age(s, doc.Path)
				if !idle(s) {
					continue
				}
			default:
				continue
			}
			s.Rule = hungryRule[s.Kind]
			if doc != nil {
				if prev, ok := listed[doc.Key()]; ok {
					// the same dispatch in another plan: one step, both plans
					prev.Plan += ", " + slug
					continue
				}
				listed[doc.Key()] = s
			}
			out = append(out, s)
		}
	}

	home := ""
	if !repo && len(v.Projects) > 0 {
		home = v.Projects[0].Name
	}
	for _, g := range v.dispatchGates(docs) {
		doc := g.doc
		if only != "" && doc.Project != only {
			continue
		}
		done := func(task string) bool {
			if g.marks[task] {
				return true
			}
			n, err := strconv.Atoi(task)
			return err == nil && doc.Tasks[n] // marked, or done by a merged PR
		}
		if _, seen := listed[doc.Key()]; seen || g.task == "" || done(g.task) || doc.Executor == "human" {
			continue
		}
		if doc.Status != "active" && doc.Status != "" {
			continue
		}
		if parseShape(g.fields).Answered != "" {
			continue
		}
		pl := planOf(plans, doc)
		if pl == nil {
			continue // hungry plan steps only: a dispatch in no plan is the planner's
		}
		var unmarked []string
		for n := range g.marks {
			if taskOrder(n).less(taskOrder(g.task)) && !g.gateTasks[n] && !done(n) {
				unmarked = append(unmarked, n)
			}
		}
		if len(unmarked) == 0 {
			continue
		}
		sort.Slice(unmarked, func(i, j int) bool { return taskOrder(unmarked[i]).less(taskOrder(unmarked[j])) })
		p := doc.Path
		s := &HungryStep{
			Rule: hungryRule[HungryUnreachable], Kind: HungryUnreachable,
			ID: Unqualify(home, doc.Key()), Doc: &p, Next: unmarked,
			Gate: "Task " + g.task + ": " + g.text,
		}
		if repo {
			s.ID, s.Project, s.Repo = doc.ID, doc.Project, doc.Repo
		}
		if doc.Title != nil {
			s.Title = *doc.Title
		}
		s.Plan = pl.Slug
		age(s, doc.Path)
		if !idle(s) {
			continue
		}
		out = append(out, s)
		listed[doc.Key()] = s // one gate per dispatch
	}
	if out == nil {
		out = []*HungryStep{}
	}
	return out
}

// nextTask is the first task not marked — DONE, in the doc's order. ok is
// false when that task is one a human gate names (the next step is the
// operator's) or every task is done. A doc with no tasks has next "".
func (d *Doc) nextTask() (next string, ok bool) {
	if len(d.TaskOrder) == 0 {
		return "", true
	}
	gates := d.gateTasks()
	for _, n := range d.TaskOrder {
		if d.Tasks[n] {
			continue
		}
		if gates[n] {
			return "", false
		}
		return strconv.Itoa(n), true
	}
	return "", false
}

func planOf(plans []*Plan, doc *Doc) *Plan {
	for _, pl := range plans {
		if pl.Project != doc.Project {
			continue
		}
		for _, t := range pl.Threads {
			if t.key(pl.Project) == doc.Key() {
				return pl
			}
		}
	}
	return nil
}

// HungryJSON is `status --hungry --json`.
func HungryJSON(steps []*HungryStep, ref, sha string, today time.Time) *Object {
	return NewObject().Set("ref", ref).Set("commit", sha).Set("today", isoDate(today)).
		Set("idle_days", HungryIdleDays).Set("hungry", steps)
}

var hungryHeadings = map[string]string{
	HungryWriteDoc:    "1 Write the dispatch doc",
	HungryLaunch:      "2 Launch (ready, no launch request)",
	HungryResume:      "3 Resume (started, next task is agent work, idle)",
	HungryUnreachable: "4 Unblock a gate (it waits on unmarked agent tasks, idle)",
}

// PrintHungry is `status --hungry` for people.
func PrintHungry(w io.Writer, steps []*HungryStep, ref, sha string, today time.Time, repo bool) {
	fmt.Fprintf(w, "Hungry plan steps as of %s %s (%s)\n", ref, short(sha), isoDate(today))
	if len(steps) == 0 {
		fmt.Fprintln(w, "\nNone: every active plan's next step has an owner or waits on a gate.")
		return
	}
	for _, kind := range []string{HungryWriteDoc, HungryLaunch, HungryResume, HungryUnreachable} {
		var items []*HungryStep
		for _, s := range steps {
			if s.Kind == kind {
				items = append(items, s)
			}
		}
		if len(items) == 0 {
			continue
		}
		fmt.Fprintln(w)
		fmt.Fprintf(w, "%s (%d)\n", hungryHeadings[kind], len(items))
		for _, s := range items {
			where := s.Plan
			if repo && s.Project != "" {
				if where != "" {
					where = s.Project + "/" + where
				} else {
					where = s.Project
				}
			}
			idle := ""
			if s.IdleDays != nil {
				idle = fmt.Sprintf("%dd", *s.IdleDays)
			}
			fmt.Fprintf(w, "  %s %s  %s", padLeft(idle, 4), s.ID, s.Title)
			if where != "" {
				fmt.Fprintf(w, "  [%s]", where)
			}
			fmt.Fprintln(w)
			switch kind {
			case HungryResume:
				if len(s.Next) > 0 {
					fmt.Fprintf(w, "        next: Task %s\n", s.Next[0])
				}
			case HungryUnreachable:
				fmt.Fprintf(w, "        gate %s\n        waits on Task %s\n", s.Gate, strings.Join(s.Next, ", "))
			}
			if s.Doc != nil && kind != HungryWriteDoc {
				fmt.Fprintf(w, "        %s\n", *s.Doc)
			}
		}
	}
}
