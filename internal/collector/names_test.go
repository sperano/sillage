package collector

import (
	"slices"
	"testing"

	"github.com/sperano/sillage/internal/model"
	"github.com/sperano/sillage/internal/source/github"
)

// pastInt64 is a decimal id the name patterns admit but int64 cannot hold.
const pastInt64 = "9223372036854775808"

func TestTaskOfName(t *testing.T) {
	tests := []struct {
		name string
		id   int64
		role model.RunRole
		ok   bool
	}{
		{"vikunja-widgets-agent-opus-102", 102, model.RoleImplementation, true},
		{"vikunja-big-widgets-agent-opus-7", 7, model.RoleImplementation, true},
		{"vikunja-discuss-widgets-agent-opus-101", 101, model.RoleDiscussion, true},
		{"vikunja-fu-widgets-102-c5701", 102, model.RoleTaskFollowUp, true},
		{"vikunja-fu-widgets-102-c5701-retry2", 102, model.RoleTaskFollowUp, true},
		{"vikunja-merge-widgets-7-true", 0, "", false},
		{"vikunja-pr-open-widgets-7-opened", 0, "", false},
		{"vikunja-fu-widgets-c5701", 0, "", false},
		{"pr-followup-widgets-7-c5701", 0, "", false},
		{"vikunja-102-widgets-followup-7-cmt5701", 0, "", false},
		{"vikunja-102-widgets-followup-7", 0, "", false},
		{"wiki-fu-widgets-57-c880", 0, "", false},
		{"vikunja-102-widgets-opus", 102, model.RoleImplementation, true},
		{"vikunja-102-big-widgets-opus-retry1", 102, model.RoleImplementation, true},
		{"vikunja-7-widgets-opus-12", 7, model.RoleImplementation, true},
		{"vikunja-102-widgets-opus-discuss", 102, model.RoleDiscussion, true},
		{"vikunja-102-widgets-opus-discuss-retry2", 102, model.RoleDiscussion, true},
		{"vikunja-ops-102-widgets-opus", 102, model.RoleImplementation, true},
		{"vik-102-widgets-follow-up-cmt5701", 102, model.RoleTaskFollowUp, true},
		{"vik-102-widgets-follow-up-cmt5701-retry1", 102, model.RoleTaskFollowUp, true},
		{"vik-102-widgets-impl-opus", 102, model.RoleImplementation, true},
		{"vik-102-big-widgets-impl-opus-retry3", 102, model.RoleImplementation, true},
		{"vik-102-code-review-impl-opus", 102, model.RoleImplementation, true},
		{"vik-102-widgets-ops-opus", 102, model.RoleImplementation, true},
		{"vik-102-widgets-discuss-opus", 102, model.RoleDiscussion, true},
		{"vik-102-widgets-followup-cmt5701", 102, model.RoleTaskFollowUp, true},
		{"vik-102-widgets-followup-cmt5701-retry2", 102, model.RoleTaskFollowUp, true},
		{"vik-102-widgets-followup-7-cmt5701", 0, "", false},
		{"vik-102-widgets-followup-7-rev5701-retry1", 0, "", false},
		{"vik-102-widgets-review-challenger-7-0a1b2c3d", 0, "", false},
		{"vik-102-impl-widgets-review-challenger-7-0a1b2c3d", 0, "", false},
		{"vik-102-widgets-challenger-7-0a1b2c3d", 0, "", false},
		{"vik-102-widgets-impl-challenger-7-0a1b2c3d", 0, "", false},
		{"vik-102-widgets-conflict-7-0a1b2c3d-4e5f6a7b", 0, "", false},
		{"vik-102-widgets-impl-conflict-7-0a1b2c3d-4e5f6a7b", 0, "", false},
		{"vik-102-widgets-pr-conflict-7-0a1b2c3d-4e5f6a7b", 0, "", false},
		{"pr-widgets-followup-7-cmt5701", 0, "", false},
		{"vik-widgets-impl-opus", 0, "", false},
		{"vik-102-widgets-deploy-opus", 0, "", false},
		{"vik-" + pastInt64 + "-widgets-impl-opus", 0, "", false},
		{"vikunja-widgets-agent-opus", 0, "", false},
		{"vikunja-widgets-agent-opus-" + pastInt64, 0, "", false},
		{"vikunja-fu-widgets-" + pastInt64 + "-c5701", 0, "", false},
	}
	for _, tt := range tests {
		id, role, ok := taskOfName(tt.name)
		if id != tt.id || role != tt.role || ok != tt.ok {
			t.Errorf("taskOfName(%q) = %d, %q, %v; want %d, %q, %v", tt.name, id, role, ok, tt.id, tt.role, tt.ok)
		}
	}
}

func TestPROfName(t *testing.T) {
	tests := []struct {
		name      string
		workspace string
		number    int
		ok        bool
	}{
		{"pr-followup-widgets-7-c5701", "widgets", 7, true},
		{"pr-followup-big-widgets-12-l99", "big-widgets", 12, true},
		{"pr-followup-widgets-7-r3001", "widgets", 7, true},
		{"pr-followup-widgets-7-p3001-retry1", "widgets", 7, true},
		{"pr-followup-widgets-7-cmt3001", "widgets", 7, true},
		{"pr-followup-big-widgets-12-inl3001-retry2", "big-widgets", 12, true},
		{"pr-followup-widgets-7-rev3001", "widgets", 7, true},
		{"vikunja-102-widgets-followup-7-cmt3001", "widgets", 7, true},
		{"vikunja-102-big-widgets-followup-12-inl3001-retry2", "big-widgets", 12, true},
		{"vikunja-102-widgets-followup-7-rev3001", "widgets", 7, true},
		{"vikunja-merge-widgets-7-true", "widgets", 7, true},
		{"vikunja-merge-widgets-7-false", "widgets", 7, true},
		{"vikunja-pr-open-widgets-8-ready_for_review", "widgets", 8, true},
		{"vik-102-widgets-followup-7-cmt3001", "widgets", 7, true},
		{"vik-102-big-widgets-followup-12-inl3001-retry2", "big-widgets", 12, true},
		{"vik-102-widgets-followup-7-rev3001", "widgets", 7, true},
		{"pr-widgets-followup-7-cmt3001", "widgets", 7, true},
		{"pr-big-widgets-followup-12-rev3001-retry1", "big-widgets", 12, true},
		{"vik-102-widgets-conflict-7-0a1b2c3d-4e5f6a7b", "widgets", 7, true},
		{"vik-102-big-widgets-conflict-12-0a1b2c3d-4e5f6a7b-retry1", "big-widgets", 12, true},
		{"vik-102-widgets-pr-conflict-7-0a1b2c3d-4e5f6a7b", "widgets", 7, true},
		{"pr-widgets-conflict-7-0a1b2c3d-4e5f6a7b", "widgets", 7, true},
		{"pr-conflict-deadbeef-42", "", 0, false},
		{"pr-conflict-0a1b2c3d-7-4e5f6a7b-8c9d0e1f", "", 0, false},
		{"vik-102-widgets-conflict-7-0a1b2c3d", "", 0, false},
		{"vik-102-widgets-followup-7-c3001", "", 0, false},
		{"vik-102-widgets-followup-cmt3001", "", 0, false},
		{"vik-102-widgets-review-challenger-7-0a1b2c3d", "", 0, false},
		{"vik-102-widgets-impl-opus", "", 0, false},
		{"pr-followup-widgets-7-x1", "", 0, false},
		{"vikunja-102-widgets-followup-7-c1", "", 0, false},
		{"vikunja-widgets-agent-opus-7", "", 0, false},
	}
	for _, tt := range tests {
		ws, n, ok := prOfName(tt.name)
		if ws != tt.workspace || n != tt.number || ok != tt.ok {
			t.Errorf("prOfName(%q) = %q, %d, %v; want %q, %d, %v", tt.name, ws, n, ok, tt.workspace, tt.number, tt.ok)
		}
	}
}

func TestRoleOfName(t *testing.T) {
	tests := map[string]model.RunRole{
		"vikunja-widgets-agent-opus-1":         model.RoleImplementation,
		"vikunja-discuss-widgets-agent-opus-1": model.RoleDiscussion,
		"vikunja-fu-widgets-1-c2":              model.RoleTaskFollowUp,
		"wiki-fu-widgets-57-c880":              model.RoleUnknown,
		"pr-followup-widgets-7-c1":             model.RoleUnknown,
		"vikunja-102-widgets-followup-7-cmt1":  model.RoleUnknown,
		"vik-1-widgets-impl-opus":              model.RoleImplementation,
		"vik-1-widgets-discuss-opus":           model.RoleDiscussion,
		"vik-1-widgets-followup-cmt2":          model.RoleTaskFollowUp,
		"vik-1-widgets-followup-7-cmt2":        model.RoleUnknown,
		"":                                     model.RoleUnknown,
	}
	for name, want := range tests {
		if got := roleOfName(name); got != want {
			t.Errorf("roleOfName(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestProjectsOfName(t *testing.T) {
	projects := map[string]github.Repository{
		"widgets": testRepo, "big-widgets": testRepo, "big": testRepo, "discuss": testRepo,
	}
	tests := []struct {
		name string
		id   int64
		want []string
	}{
		{"vikunja-widgets-agent-opus-102", 102, []string{"widgets"}},
		{"vikunja-big-widgets-agent-opus-7", 7, []string{"big", "big-widgets"}},
		{"vikunja-discuss-widgets-agent-opus-101", 101, []string{"discuss", "widgets"}},
		{"vikunja-fu-widgets-102-c5701-retry2", 102, []string{"widgets"}},
		{"vikunja-widgets-agent-opus-102", 103, nil},
		{"vikunja-fu-widgets-102-c5701", 103, nil},
		{"vikunja-gadgets-agent-opus-102", 102, nil},
		{"vikunja-merge-widgets-7-true", 7, nil},
		{"pr-followup-widgets-7-c5701", 7, nil},
		{"vikunja-widgets-102", 102, nil},
		{"vikunja-widgets-agent-opus-" + pastInt64, 0, nil},
		{"vik-102-widgets-impl-opus", 102, []string{"widgets"}},
		{"vik-102-big-widgets-impl-opus", 102, []string{"big-widgets"}},
		{"vik-102-big-widgets-discuss-opus-retry1", 102, []string{"big-widgets"}},
		{"vik-102-widgets-followup-cmt5701", 102, []string{"widgets"}},
		{"vik-102-widgets-follow-up-cmt5701", 102, []string{"widgets"}},
		{"vik-102-widgets-ops-opus", 102, []string{"widgets"}},
		{"vikunja-102-big-widgets-opus", 102, []string{"big", "big-widgets"}},
		{"vikunja-102-widgets-opus-discuss", 102, []string{"widgets"}},
		{"vikunja-ops-102-widgets-opus", 102, []string{"widgets"}},
		{"vik-102-widgets-impl-opus", 103, nil},
		{"vik-102-gadgets-impl-opus", 102, nil},
		{"vik-102-widgets-followup-7-cmt5701", 102, nil},
		{"vik-102-widgets-review-challenger-7-0a1b2c3d", 102, nil},
	}
	for _, tt := range tests {
		if got := projectsOfName(tt.name, tt.id, projects); !slices.Equal(got, tt.want) {
			t.Errorf("projectsOfName(%q, %d) = %v, want %v", tt.name, tt.id, got, tt.want)
		}
	}
}
