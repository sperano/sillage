package kelos

import (
	"regexp"
	"strconv"

	"github.com/sperano/sillage/internal/model"
)

// The names, after the configured domain, of the labels the spawners put
// on Tasks. Kelos copies a Task's labels onto its TaskRecord.
const (
	labelProject = "project"
	labelVariant = "variant"
	labelRole    = "role"
	labelTask    = "task"
	// labelWorkspace names the workspace (repository) of the Tasks that
	// have no project label: PR follow-ups and bookkeeping.
	labelWorkspace = "workspace"
	// labelDiscuss, set to discussLabelValue, marks a run Gordon starts
	// for a task labelled discuss.
	labelDiscuss = "discuss"
)

// discussLabelValue is the value of the discuss label on a discuss run.
const discussLabelValue = "true"

// The values of the role label. A Task the task spawner starts has no role
// label, only a task label.
const (
	roleTaskFollowUp      = "task-followup"
	rolePRFollowUp        = "pr-followup"
	rolePRConflict        = "pr-conflict"
	rolePROpen            = "pr-open"
	roleMergeClose        = "merge-close"
	roleConflictReconcile = "conflict-reconcile"
)

// discussNames are the names of the Tasks started for a task labelled
// discuss, by form: a Task without the discuss label says so only by its
// name. The TaskSpawners' vikunja-discuss-<project>-<variant>-<task>,
// Gordon's vikunja-<task>-<project>-<variant>-discuss and its
// vik-<task>-<project>-discuss-<variant>, each maybe with -retry<n>.
var discussNames = []struct {
	// note names the form in a role's reason.
	note    string
	pattern *regexp.Regexp
}{
	{"prefix vikunja-discuss-", regexp.MustCompile(`^vikunja-discuss-`)},
	{"form vikunja-<task>-<project>-<variant>-discuss",
		regexp.MustCompile(`^vikunja-[1-9][0-9]*-[a-z0-9-]+-discuss(?:-retry[0-9]+)?$`)},
	{"form vik-<task>-<project>-discuss-<variant>", regexp.MustCompile(`^vik-[1-9][0-9]*-[a-z0-9-]+-discuss-[a-z0-9-]+$`)},
}

// discussForm returns the note of the form of discussNames that name
// has, if any.
func discussForm(name string) (string, bool) {
	for _, d := range discussNames {
		if d.pattern.MatchString(name) {
			return d.note, true
		}
	}
	return "", false
}

// roleLabels maps each role label to its run role.
var roleLabels = map[string]model.RunRole{
	roleTaskFollowUp:      model.RoleTaskFollowUp,
	rolePRFollowUp:        model.RolePRFollowUp,
	rolePRConflict:        model.RoleConflictFix,
	rolePROpen:            model.RoleAutomation,
	roleMergeClose:        model.RoleAutomation,
	roleConflictReconcile: model.RoleAutomation,
}

// roleOf derives a run's role from its labels and Task name, and says from
// what. A role label it does not know, a task label that is not a task id,
// or no label at all, is unknown, with an empty reason.
func (c Config) roleOf(labels map[string]string, taskName string) (model.RunRole, string) {
	roleKey, taskKey := c.label(labelRole), c.label(labelTask)
	if value, ok := labels[roleKey]; ok {
		if role, known := roleLabels[value]; known {
			return role, labelPath(roleKey) + " " + value
		}
		return model.RoleUnknown, ""
	}
	if _, ok := c.TaskID(labels); !ok {
		return model.RoleUnknown, ""
	}
	without := labelPath(taskKey) + " without " + roleKey
	if discussKey := c.label(labelDiscuss); labels[discussKey] == discussLabelValue {
		return model.RoleDiscussion, without + ", " + labelPath(discussKey) + " " + discussLabelValue
	}
	if note, ok := discussForm(taskName); ok {
		return model.RoleDiscussion, without + ", name " + note
	}
	return model.RoleImplementation, without
}

// TaskID returns the Vikunja task id the task label of labels holds, and
// whether it holds one.
func (c Config) TaskID(labels map[string]string) (int64, bool) {
	id, err := strconv.ParseInt(labels[c.label(labelTask)], 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// labelPath is the field path of a label.
func labelPath(key string) string { return "metadata.labels[" + key + "]" }
