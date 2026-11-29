package collector

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sperano/sillage/internal/model"
	"github.com/sperano/sillage/internal/source/github"
)

// The Kelos Task names the Hollingsworth spawners and Gordon give, as
// patterns. A name is a hint, never an identity: a retry reuses it.
// Workspace and project names may hold dashes, so each pattern anchors the
// ids at the end or right after the prefix.
const (
	// k8sLabelPattern matches a workspace, project or variant name, or
	// several joined by dashes.
	k8sLabelPattern = `[a-z0-9](?:[a-z0-9-]*[a-z0-9])?`
	// idPattern matches a positive decimal id.
	idPattern = `[1-9][0-9]*`
	// taskIDPattern captures the Vikunja task id of a task's Task name.
	taskIDPattern = `(?P<task>` + idPattern + `)`
	// retrySuffix ends the name of a Task restarted after a limit.
	retrySuffix = `(?:-retry` + idPattern + `)?`
	// hex8 matches the 8 hexadecimal digits of a head or base SHA.
	hex8 = `[0-9a-f]{8}`
	// prFollowUpKindPattern matches the legacy and current request kind codes.
	prFollowUpKindPattern = `(?:[clrp]|cmt|inl|rev)`
	// currentPRFollowUpKindPattern matches Gordon's current request kind codes.
	currentPRFollowUpKindPattern = `(?:cmt|inl|rev)`
	// prRequestPattern ends a Gordon PR follow-up's name, its pull request
	// number captured: <pr>-<kind><id>[-retry<n>].
	prRequestPattern = `(` + idPattern + `)-` + currentPRFollowUpKindPattern + idPattern + retrySuffix
	// prConflictPattern ends a Gordon conflict run's name, its pull request
	// number captured: <pr>-<base8>-<head8>[-retry<n>].
	prConflictPattern = `(` + idPattern + `)-` + hex8 + `-` + hex8 + retrySuffix
)

// taskNameForm is one form of the name of a Task started for a Vikunja
// task: head, the project, a dash, then rest. The task id is in head or in
// rest, as the taskIDPattern group.
type taskNameForm struct {
	head, rest string
	role       model.RunRole
}

// taskNameForms are the forms of a task's Task names, most specific
// first: the first whose pattern matches gives the role. Gordon's, which
// lead with the task id, come before the TaskSpawners', which end with it:
// vikunja-7-widgets-opus-12 is Gordon's run of task 7 with variant opus-12
// rather than a TaskSpawner's run of task 12 in project 7-widgets.
var taskNameForms = []taskNameForm{
	// Gordon's before vik-: vikunja-<task>-<project>-<variant>[-discuss],
	// vikunja-ops-<task>-<project>-<variant> and
	// vik-<task>-<project>-follow-up-cmt<comment>.
	{`vikunja-` + taskIDPattern + `-`, k8sLabelPattern + `-discuss` + retrySuffix, model.RoleDiscussion},
	{`vikunja-` + taskIDPattern + `-`, k8sLabelPattern, model.RoleImplementation},
	{`vikunja-ops-` + taskIDPattern + `-`, k8sLabelPattern, model.RoleImplementation},
	{`vik-` + taskIDPattern + `-`, `follow-up-cmt` + idPattern + retrySuffix, model.RoleTaskFollowUp},
	// Gordon's vik-<task>-<project>-<action>-<detail>[-retry<n>].
	{`vik-` + taskIDPattern + `-`, `impl-` + k8sLabelPattern, model.RoleImplementation},
	{`vik-` + taskIDPattern + `-`, `ops-` + k8sLabelPattern, model.RoleImplementation},
	{`vik-` + taskIDPattern + `-`, `discuss-` + k8sLabelPattern, model.RoleDiscussion},
	{`vik-` + taskIDPattern + `-`, `followup-cmt` + idPattern + retrySuffix, model.RoleTaskFollowUp},
	// The TaskSpawners': vikunja-<project>-<variant>-<task>,
	// vikunja-discuss-… and vikunja-fu-<project>-<task>-c<comment>.
	{`vikunja-fu-`, taskIDPattern + `-c` + idPattern + retrySuffix, model.RoleTaskFollowUp},
	{`vikunja-discuss-`, k8sLabelPattern + `-` + taskIDPattern, model.RoleDiscussion},
	{`vikunja-`, k8sLabelPattern + `-` + taskIDPattern, model.RoleImplementation},
}

// compiledForm is a taskNameForm's patterns: the whole name, and its head
// and rest alone.
type compiledForm struct {
	name, head, rest *regexp.Regexp
	role             model.RunRole
}

var compiledForms = compileForms(taskNameForms)

func compileForms(forms []taskNameForm) []compiledForm {
	out := make([]compiledForm, len(forms))
	for i, f := range forms {
		out[i] = compiledForm{
			name: regexp.MustCompile(`^` + f.head + k8sLabelPattern + `-` + f.rest + `$`),
			head: regexp.MustCompile(`^` + f.head),
			rest: regexp.MustCompile(`^` + f.rest + `$`),
			role: f.role,
		}
	}
	return out
}

var (
	// notTaskRunNames are the names that a taskNameForm would misread as a
	// task's Task: the bookkeeping Tasks that share the vikunja- prefix and
	// end in a number of their own, and the runs started on a pull request
	// whose name leads with its task id (a follow-up, a review, a
	// conflict). They are checked first.
	notTaskRunNames = []*regexp.Regexp{
		regexp.MustCompile(`^vikunja-(?:fu|merge|pr-open)-`),
		regexp.MustCompile(`^vikunja-` + idPattern + `-` + k8sLabelPattern + `-followup-`),
		regexp.MustCompile(`^vik-` + idPattern + `-` + k8sLabelPattern + `-followup-` + prRequestPattern + `$`),
		// A review: vik-<task>-<repo>-[review-]<reviewer>-<pr>-<sha8>.
		regexp.MustCompile(`^vik-` + idPattern + `-` + k8sLabelPattern + `-` + idPattern + `-` + hex8 + retrySuffix + `$`),
		regexp.MustCompile(`^vik-` + idPattern + `-` + k8sLabelPattern + `-(?:pr-)?conflict-` + prConflictPattern + `$`),
	}
	// prRunNames: pr-followup-<workspace>-<number>-<kind><id>,
	// vikunja-<task>-<workspace>-followup-<number>-<kind><id>,
	// vik-<task>-<workspace>-followup-<number>-<kind><id>,
	// pr-<workspace>-followup-<number>-<kind><id>,
	// vik-<task>-<workspace>-[pr-]conflict-<number>-<base8>-<head8>,
	// pr-<workspace>-conflict-<number>-<base8>-<head8>,
	// vikunja-merge-<workspace>-<number>-<merged>, and
	// vikunja-pr-open-<workspace>-<number>-<action>.
	prRunNames = []*regexp.Regexp{
		regexp.MustCompile(`^pr-followup-(` + k8sLabelPattern + `)-(` + idPattern + `)-` + prFollowUpKindPattern + idPattern +
			retrySuffix + `$`),
		regexp.MustCompile(`^vikunja-` + idPattern + `-(` + k8sLabelPattern + `)-followup-` + prRequestPattern + `$`),
		regexp.MustCompile(`^vik-` + idPattern + `-(` + k8sLabelPattern + `)-followup-` + prRequestPattern + `$`),
		regexp.MustCompile(`^pr-(` + k8sLabelPattern + `)-followup-` + prRequestPattern + `$`),
		// Today's -pr-conflict- before -conflict-, which would take the
		// pr- into the workspace.
		regexp.MustCompile(`^vik-` + idPattern + `-(` + k8sLabelPattern + `)-pr-conflict-` + prConflictPattern + `$`),
		regexp.MustCompile(`^vik-` + idPattern + `-(` + k8sLabelPattern + `)-conflict-` + prConflictPattern + `$`),
		regexp.MustCompile(`^pr-(` + k8sLabelPattern + `)-conflict-` + prConflictPattern + `$`),
		regexp.MustCompile(`^vikunja-merge-(` + k8sLabelPattern + `)-(` + idPattern + `)-(?:true|false)$`),
		regexp.MustCompile(`^vikunja-pr-open-(` + k8sLabelPattern + `)-(` + idPattern + `)-[a-z_]+$`),
	}
)

// taskOfName returns the Vikunja task id a Task name names by the task
// and comment spawners' and Gordon's conventions, and the role it implies.
// The task follow-up forms, which end in their comment id, come before
// notTaskRunNames: vikunja-fu- also starts the bookkeeping Tasks' names.
func taskOfName(name string) (int64, model.RunRole, bool) {
	if id, role, ok := formOfName(name, isTaskFollowUp); ok {
		return id, role, true
	}
	for _, re := range notTaskRunNames {
		if re.MatchString(name) {
			return 0, "", false
		}
	}
	return formOfName(name, func(compiledForm) bool { return true })
}

// isTaskFollowUp reports whether f is the form of a task follow-up's name.
func isTaskFollowUp(f compiledForm) bool { return f.role == model.RoleTaskFollowUp }

// formOfName is taskOfName's result for the first of the forms that keep
// selects whose pattern name matches.
func formOfName(name string, keep func(compiledForm) bool) (int64, model.RunRole, bool) {
	for _, f := range compiledForms {
		if !keep(f) {
			continue
		}
		if m := f.name.FindStringSubmatch(name); m != nil {
			return taskOfID(m[f.name.SubexpIndex("task")], f.role)
		}
	}
	return 0, "", false
}

// taskOfID is taskOfName's result for a name naming task id with role:
// nothing when the id does not parse.
func taskOfID(id string, role model.RunRole) (int64, model.RunRole, bool) {
	n, ok := parseID(id)
	if !ok {
		return 0, "", false
	}
	return n, role, true
}

// prOfName returns the workspace and pull request number a PR
// follow-up's, conflict run's or bookkeeping Task's name names.
func prOfName(name string) (workspace string, number int, ok bool) {
	for _, re := range prRunNames {
		if m := re.FindStringSubmatch(name); m != nil {
			n, err := strconv.Atoi(m[2])
			return m[1], n, err == nil
		}
	}
	return "", 0, false
}

// roleOfName is the role a Task name implies, or unknown.
func roleOfName(name string) model.RunRole {
	if _, role, ok := taskOfName(name); ok {
		return role
	}
	return model.RoleUnknown
}

// parseID parses an id the patterns above matched; they admit only
// positive decimals, so it fails only past int64: such a name names
// nothing.
func parseID(s string) (int64, bool) {
	id, err := strconv.ParseInt(s, 10, 64)
	return id, err == nil
}

// projectsOfName returns the names among projects that a Task name of
// task id names as its project by the task and comment spawners' and
// Gordon's conventions, sorted. A project name may hold dashes, so several
// can match.
func projectsOfName(name string, id int64, projects map[string]github.Repository) []string {
	var out []string
	for p := range projects {
		if nameOfProject(name, p, id) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

// nameOfProject reports whether name is the name of a Task of task id in
// project p.
func nameOfProject(name, p string, id int64) bool {
	if n, _, ok := taskOfName(name); !ok || n != id {
		return false
	}
	for _, f := range compiledForms {
		if f.projectAndTask(name, p) == id {
			return true
		}
	}
	return false
}

// projectAndTask returns the task id name names in f's form with project
// p, or 0 when it does not have that form.
func (f compiledForm) projectAndTask(name, p string) int64 {
	head := f.head.FindStringSubmatch(name)
	if head == nil {
		return 0
	}
	tail, ok := strings.CutPrefix(name[len(head[0]):], p+"-")
	if !ok {
		return 0
	}
	rest := f.rest.FindStringSubmatch(tail)
	if rest == nil {
		return 0
	}
	id := cmp.Or(groupOf(f.head, head, "task"), groupOf(f.rest, rest, "task"))
	n, _ := parseID(id)
	return n
}

// groupOf is match's group of re named group, "" when re has none.
func groupOf(re *regexp.Regexp, match []string, group string) string {
	if i := re.SubexpIndex(group); i >= 0 {
		return match[i]
	}
	return ""
}
