package planning

import (
	"fmt"
	"regexp"
	"strings"
)

// An ask can carry the shape the operator answers with one tap: a
// question, two to four options (each with what happens if it is
// chosen), the option recommended, and a few sentences of context. Ask
// files, dispatch gates and plan gates take the same optional fields:
//
//	options       [{label, then}], 2 to 4
//	recommended   the recommended option's index, from 0
//	context       why it is asked now and what each answer changes
//	from          {thread, pr, dispatch, head}: where the ask came from;
//	              head is the PR's head commit it was raised on
//	quick         true on a decide ask answered with one tap where quick
//	              questions are asked (chat): everything needed to choose
//	              is in the ask, which links no RFC or document under review
//
// and, once answered:
//
//	answered      the date
//	answer        the chosen option's index, or `other`
//	answer_text   the operator's words (required with `other`)
//	answered_by   who answered
//	answered_via  where the answer was given (chat, dashboard), when said
//
// An ask file with no options keeps its one-line `answer` text.

const (
	MinOptions      = 2
	MaxOptions      = 4
	MaxContextWords = 120
)

var fromKeys = []string{"thread", "pr", "dispatch", "head"}

// viaWord is where an answer was given: one lowercase word.
var viaWord = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// A quick ask links no RFC and no document under review: RFC 0135,
// docs/rfcs/..., a Markdown file, a Google doc or a published artifact.
var (
	rfcRef = regexp.MustCompile(`(?i)\bRFC[ -]?\d{2,4}\b|\brfcs/`)
	docRef = regexp.MustCompile(`(?i)[^\s()\[\]<>"']+\.md\b|docs\.google\.com/|claude\.ai/\S*artifact`)
)

// QuickRefusal says why texts, a quick ask's question, context and
// options, cannot be a quick ask, or "" when they can: a quick decision
// carries all the operator needs, and an RFC's design question or a
// document to read is not one.
func QuickRefusal(texts ...string) string {
	for _, t := range texts {
		if m := rfcRef.FindString(t); m != "" {
			return fmt.Sprintf("it links an RFC (%q), which is a design question, not a quick one", m)
		}
		if m := docRef.FindString(t); m != "" {
			return fmt.Sprintf("it links a document (%q), which asks the operator to read it first", m)
		}
	}
	return ""
}

// headSHA is a commit SHA, abbreviated to 7 characters or more.
var headSHA = regexp.MustCompile(`^[0-9a-f]{7,40}$`)

// AskOption is one choice of an ask.
type AskOption struct {
	Label string `json:"label"`
	Then  string `json:"then"`
}

// AskShape is an ask's options, recommendation, context and answer.
type AskShape struct {
	Options     []AskOption
	Recommended *int
	Context     string
	Answered    string
	Answer      any // the option's index (int), "other", or an old ask file's text
	AnswerText  string
	AnsweredBy  string
	AnsweredVia string
	Quick       bool
}

// parseShape reads the shape's fields from an ask file's frontmatter or a
// gate's mapping; fields that do not parse are left out (check reports
// them).
func parseShape(m map[string]any) AskShape {
	var s AskShape
	for _, o := range asList(get(m, "options")) {
		om, _ := o.(map[string]any)
		s.Options = append(s.Options, AskOption{Label: strOf(get(om, "label")), Then: strOf(get(om, "then"))})
	}
	if n, ok := get(m, "recommended").(int64); ok {
		i := int(n)
		s.Recommended = &i
	}
	s.Context = strings.TrimSpace(strOf(get(m, "context")))
	if truthy(get(m, "answered")) {
		s.Answered = pyStr(get(m, "answered"))
	}
	switch a := get(m, "answer").(type) {
	case nil:
	case int64:
		s.Answer = int(a)
	default:
		s.Answer = pyStr(a)
	}
	s.AnswerText = strings.TrimSpace(strOf(get(m, "answer_text")))
	s.AnsweredBy = strOf(get(m, "answered_by"))
	s.AnsweredVia = strOf(get(m, "answered_via"))
	s.Quick = get(m, "quick") == true
	return s
}

// strOf is a string field's value; anything else, or nothing, is "".
func strOf(v any) string {
	if v == nil {
		return ""
	}
	return pyStr(v)
}

// checkShape is the errors in the shape's fields of one ask file or gate,
// each prefixed with where.
func checkShape(m map[string]any, where string) []string {
	var errs []string
	add := func(format string, a ...any) { errs = append(errs, where+": "+fmt.Sprintf(format, a...)) }
	_, hasOptions := m["options"]
	options := asList(get(m, "options"))
	if hasOptions {
		if len(options) < MinOptions || len(options) > MaxOptions {
			add("`options` must list %d to %d options", MinOptions, MaxOptions)
		}
		for i, o := range options {
			om, ok := o.(map[string]any)
			if !ok {
				add("option %d is not a {label, then} mapping", i)
				continue
			}
			for _, k := range []string{"label", "then"} {
				if _, ok := get(om, k).(string); !ok || strings.TrimSpace(strOf(get(om, k))) == "" {
					add("option %d needs `%s`", i, k)
				}
			}
		}
	}
	if r, ok := m["recommended"]; ok {
		n, isInt := r.(int64)
		switch {
		case !hasOptions:
			add("`recommended` without `options`")
		case !isInt || n < 0 || int(n) >= len(options):
			add("`recommended` must be an option's index, 0 to %d", len(options)-1)
		}
	}
	if c, ok := m["context"]; ok {
		if _, isStr := c.(string); !isStr {
			add("`context` must be text")
		} else if n := len(strings.Fields(c.(string))); n > MaxContextWords {
			add("`context` is %d words; keep it to %d", n, MaxContextWords)
		}
	}
	switch f := get(m, "from").(type) {
	case nil, string:
	case map[string]any:
		for k, v := range f {
			if !contains(fromKeys, k) {
				add("`from` takes %s, not %s", strings.Join(fromKeys, ", "), k)
				continue
			}
			if k == "pr" {
				if _, _, ok := ParsePRRef(strOf(v)); !ok {
					add("`from.pr` %s is not owner/name#number", pyRepr(v))
				}
			}
			if k == "head" {
				if _, isStr := v.(string); !isStr || !headSHA.MatchString(strOf(v)) {
					add("`from.head` %s is not a commit SHA (7 to 40 lowercase hex digits, quoted)", pyRepr(v))
				} else if _, ok := f["pr"]; !ok {
					add("`from.head` needs `from.pr`: it is the head of that PR the ask was raised on")
				}
			}
		}
	default:
		add("`from` must be text or {thread, pr, dispatch, head}")
	}
	if q, ok := m["quick"]; ok {
		switch {
		case q != true && q != false:
			add("`quick` must be true or false")
		case q == true && !hasOptions:
			add("a `quick` ask needs `options`")
		case q == true:
			if k, ok := m["kind"]; ok && k != "decide" {
				add("`quick` is for a decide ask, not %s", pyStr(k))
			}
			texts := []string{strOf(get(m, "ask")), strOf(get(m, "context"))}
			for _, o := range options {
				om, _ := o.(map[string]any)
				texts = append(texts, strOf(get(om, "label")), strOf(get(om, "then")))
			}
			if why := QuickRefusal(texts...); why != "" {
				add("`quick`: %s", why)
			}
		}
	}
	if v, ok := m["answered_via"]; ok {
		if s, isStr := v.(string); !isStr || !viaWord.MatchString(s) {
			add("`answered_via` must be one lowercase word, such as chat")
		}
	}
	if truthy(get(m, "answered")) {
		if _, ok := asDate(get(m, "answered")); !ok {
			add("`answered` must be a date")
		}
		if hasOptions {
			switch a := get(m, "answer").(type) {
			case int64:
				if a < 0 || int(a) >= len(options) {
					add("`answer` %d is not an option's index", a)
				}
			case string:
				if a != "other" {
					add("`answer` must be an option's index or other")
				} else if strings.TrimSpace(strOf(get(m, "answer_text"))) == "" {
					add("an `other` answer needs `answer_text`")
				}
			default:
				add("an answered ask names its answer: an option's index or other")
			}
		}
	} else if _, ok := m["answer"]; ok && hasOptions {
		add("`answer` without an `answered` date")
	}
	return errs
}

// setShape copies the shape onto an ask for its JSON.
func (a *Ask) setShape(s AskShape) {
	if len(s.Options) > 0 {
		a.Options = s.Options
		a.Recommended = s.Recommended
	}
	a.Context = s.Context
	a.Quick = s.Quick
	if s.Answered != "" {
		a.Answered = &s.Answered
		a.Answer = s.Answer
		a.AnswerText = s.AnswerText
		a.AnsweredBy = s.AnsweredBy
		a.AnsweredVia = s.AnsweredVia
	}
}

// gateFields is a gate entry's text and fields: a dispatch's human_gates
// entry is a string, or a mapping whose `ask` is that string and which
// carries the shape.
func gateFields(e any) (string, map[string]any) {
	if m, ok := e.(map[string]any); ok {
		return strOf(get(m, "ask")), m
	}
	return pyStr(e), nil
}
