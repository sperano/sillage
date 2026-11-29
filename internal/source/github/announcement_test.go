package github

import (
	"errors"
	"testing"

	"github.com/sperano/sillage/internal/model"
	"github.com/sperano/sillage/internal/source/kelostext"
)

// testConflictTask is a conflict Task name on pull request 51.
const testConflictTask = "pr-conflict-0a1b2c3d-51-4e5f6a7b-8c9d0e1f"

func TestParseAnnouncement(t *testing.T) {
	tests := []struct {
		name string
		body string
		want announcement
	}{
		{
			name: "current follow-up",
			body: "AGENT `agent-sol` (MODEL `example-model-3`) IS ON YOUR FOLLOW-UP REQUEST. HEARD YOU LOUD AND CLEAR. " +
				"KELOS TASK `pr-followup-widgets-51-c5301`, POD `pr-followup-widgets-51-c5301-x2c4v`.\n\n" +
				"COFFEE TIME! REPORT TO FOLLOW.",
			want: announcement{Role: model.RolePRFollowUp, Start: kelostext.Start{
				Phrase: kelostext.PhraseFollowUp, Agent: "agent-sol", Model: "example-model-3",
				TaskName: "pr-followup-widgets-51-c5301", Pod: "pr-followup-widgets-51-c5301-x2c4v",
			}},
		},
		{
			name: "location table",
			body: "AGENT `agent-sol` (MODEL `example-model-3`) IS ON YOUR FOLLOW-UP REQUEST. HEARD YOU LOUD AND CLEAR.\n\n" +
				"| | |\n|---|---|\n| KELOS TASK | `pr-followup-widgets-51-c5302` |\n" +
				"| JOB UID | `00000000-0000-4000-8000-000000005302` |\n| POD | `pr-followup-widgets-51-c5302-y7u8i` |\n" +
				"| NODE | `node-a` |\n\nCOFFEE TIME! REPORT TO FOLLOW.",
			want: announcement{Role: model.RolePRFollowUp, Start: kelostext.Start{
				Phrase: kelostext.PhraseFollowUp, Agent: "agent-sol", Model: "example-model-3",
				TaskName: "pr-followup-widgets-51-c5302", Pod: "pr-followup-widgets-51-c5302-y7u8i",
			}},
		},
		{
			name: "location table, conflict, CRLF",
			body: "AGENT `agent-opus` IS RESOLVING THE PULL REQUEST'S MERGE CONFLICT. PUT CAUTION IN THE SHOTGUN SEAT.\r\n\r\n" +
				"| | |\r\n|---|---|\r\n| KELOS TASK | `" + testConflictTask + "` |\r\n\r\nCOFFEE TIME! REPORT TO FOLLOW.",
			want: announcement{Role: model.RoleConflictFix, Start: kelostext.Start{
				Phrase: kelostext.PhraseConflict, Agent: "agent-opus", TaskName: testConflictTask,
			}},
		},
		{
			name: "short follow-up, job UID, links",
			body: "HEARD YOU LOUD AND CLEAR!\n\n| | |\n|---|---|\n| MODEL | `example-model-3` |\n" +
				"| KELOS TASK | `pr-followup-widgets-51-p3701` |\n| JOB UID | `00000000-0000-4000-8000-000000003701` |\n" +
				"| NODE | `node-a` |\n\n[lucarne](https://lucarne.example.com) / [sillage](https://sillage.example.com)\n\n" +
				"COFFEE TIME! REPORT TO FOLLOW.",
			want: announcement{Role: model.RolePRFollowUp, Start: kelostext.Start{
				Phrase: kelostext.OpenerFollowUp, Model: "example-model-3", TaskName: "pr-followup-widgets-51-p3701",
			}},
		},
		{
			name: "short conflict, retry, CRLF",
			body: "PUT CAUTION IN THE SHOTGUN SEAT!\r\n\r\n| | |\r\n|---|---|\r\n| MODEL | `example-model-2[1m]` |\r\n" +
				"| KELOS TASK | `" + testConflictTask + "-retry2` |\r\n| JOB UID | `00000000-0000-4000-8000-000000003702` |\r\n" +
				"| NODE | `node-b` |\r\n\r\nCOFFEE TIME! REPORT TO FOLLOW.",
			want: announcement{Role: model.RoleConflictFix, Start: kelostext.Start{
				Phrase: kelostext.OpenerConflict, Model: "example-model-2[1m]", TaskName: testConflictTask + "-retry2",
			}},
		},
		{
			name: "current conflict, retry, CRLF",
			body: "AGENT `agent-opus` IS RESOLVING THE PULL REQUEST'S MERGE CONFLICT. PUT CAUTION IN THE SHOTGUN SEAT. " +
				"KELOS TASK `" + testConflictTask + "-retry1`.\r\n\r\nCOFFEE TIME! REPORT TO FOLLOW.",
			want: announcement{Role: model.RoleConflictFix, Start: kelostext.Start{
				Phrase: kelostext.PhraseConflict, Agent: "agent-opus", TaskName: testConflictTask + "-retry1",
			}},
		},
		{
			name: "colon, console paragraph",
			body: "THE AGENT IS ON THE FOLLOW-UP REQUEST: KELOS TASK `pr-followup-widgets-51-r3101`, POD " +
				"`pr-followup-widgets-51-r3101-abcde`.\n\nOPEN THE [KELOS CONSOLE](https://kelos.example.com). SIGN IN, " +
				"SELECT NAMESPACE `agents`, AND FIND TASK `pr-followup-widgets-51-r3101` IN RESOURCES. I'LL GET THE COFFEE.",
			want: announcement{Role: model.RolePRFollowUp, Start: kelostext.Start{
				Phrase: kelostext.PhraseFollowUpColon, Namespace: "agents",
				TaskName: "pr-followup-widgets-51-r3101", Pod: "pr-followup-widgets-51-r3101-abcde",
			}},
		},
		{
			name: "lowercase, linked Task",
			body: "Agent `agent-opus` (model `example-model-2[1m]`) has started on the follow-up request: " +
				"[Kelos Task `pr-followup-widgets-51-l5401`](https://kelos.example.com/api/resources/tasks/agents/" +
				"pr-followup-widgets-51-l5401/logs), pod `pr-followup-widgets-51-l5401-fghij`.\n\nThe link shows its " +
				"latest log lines once you are logged in to the [Kelos Console](https://kelos.example.com) (namespace `agents`).",
			want: announcement{Role: model.RolePRFollowUp, Start: kelostext.Start{
				Phrase: kelostext.PhraseFollowUpLowercase, Agent: "agent-opus", Model: "example-model-2[1m]",
				Namespace: "agents", TaskName: "pr-followup-widgets-51-l5401", Pod: "pr-followup-widgets-51-l5401-fghij",
			}},
		},
		{
			name: "lowercase conflict",
			body: "The agent has started resolving the pull request's merge conflict: Kelos Task `" + testConflictTask + "`.",
			want: announcement{Role: model.RoleConflictFix, Start: kelostext.Start{
				Phrase: kelostext.PhraseConflictLowercase, TaskName: testConflictTask,
			}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAnnouncement(tt.body, 51)
			if err != nil {
				t.Fatalf("parseAnnouncement: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseShortAnnouncementOpenerPools(t *testing.T) {
	tests := []struct {
		opener string
		role   model.RunRole
		task   string
	}{
		{kelostext.OpenerPRFollowUpStarted, model.RolePRFollowUp, "pr-followup-widgets-51-c5401"},
		{kelostext.OpenerPRFollowUpBackOnCase, model.RolePRFollowUp, "pr-followup-widgets-51-l5402"},
		{kelostext.OpenerPRFollowUpNotesIn, model.RolePRFollowUp, "pr-followup-widgets-51-r5403"},
		{kelostext.OpenerPRFollowUpAnotherRound, model.RolePRFollowUp, "pr-followup-widgets-51-p5404"},
		{kelostext.OpenerPRFollowUpStarted, model.RolePRFollowUp, "pr-followup-widgets-51-cmt5405"},
		{kelostext.OpenerPRFollowUpBackOnCase, model.RolePRFollowUp, "pr-followup-widgets-51-inl5406-retry2"},
		{kelostext.OpenerPRFollowUpNotesIn, model.RolePRFollowUp, "pr-followup-widgets-51-rev5407"},
		{kelostext.OpenerPRFollowUpAnotherRound, model.RolePRFollowUp, "vikunja-104-widgets-followup-51-cmt5408"},
		{kelostext.OpenerPRFollowUpStarted, model.RolePRFollowUp, "vikunja-104-big-widgets-followup-51-inl5409-retry3"},
		{kelostext.OpenerPRFollowUpBackOnCase, model.RolePRFollowUp, "vikunja-104-widgets-followup-51-rev5410"},
		{kelostext.OpenerPRFollowUpNotesIn, model.RolePRFollowUp, "vik-104-widgets-followup-51-cmt5411"},
		{kelostext.OpenerPRFollowUpAnotherRound, model.RolePRFollowUp, "vik-104-big-widgets-followup-51-inl5412-retry1"},
		{kelostext.OpenerPRFollowUpStarted, model.RolePRFollowUp, "vik-104-widgets-followup-51-rev5413"},
		{kelostext.OpenerPRFollowUpBackOnCase, model.RolePRFollowUp, "pr-widgets-followup-51-cmt5414"},
		{kelostext.OpenerPRFollowUpNotesIn, model.RolePRFollowUp, "pr-big-widgets-followup-51-rev5415-retry2"},
		{kelostext.OpenerConflict, model.RoleConflictFix, "vik-104-widgets-pr-conflict-51-4e5f6a7b-8c9d0e1f"},
		{kelostext.OpenerConflictCollision, model.RoleConflictFix,
			"vik-104-big-widgets-pr-conflict-51-4e5f6a7b-8c9d0e1f-retry2"},
		{kelostext.OpenerConflictRoadsCrossed, model.RoleConflictFix, "vik-104-widgets-conflict-51-4e5f6a7b-8c9d0e1f"},
		{kelostext.OpenerConflictCollision, model.RoleConflictFix,
			"vik-104-big-widgets-conflict-51-4e5f6a7b-8c9d0e1f-retry1"},
		{kelostext.OpenerConflictCatchUp, model.RoleConflictFix, "pr-widgets-conflict-51-4e5f6a7b-8c9d0e1f"},
		{kelostext.OpenerConflict, model.RoleConflictFix, testConflictTask},
		{kelostext.OpenerConflictRoadsCrossed, model.RoleConflictFix, testConflictTask + "-retry1"},
		{kelostext.OpenerConflictCollision, model.RoleConflictFix, testConflictTask + "-retry2"},
		{kelostext.OpenerConflictCatchUp, model.RoleConflictFix, testConflictTask + "-retry3"},
	}
	for _, tt := range tests {
		t.Run(tt.opener, func(t *testing.T) {
			body := tt.opener + "\n\n| | |\n|---|---|\n| MODEL | `example-model-3` |\n" +
				"| KELOS TASK | `" + tt.task + "` |\n\n<!-- kelos:start task=" + tt.task + " -->"
			got, err := parseAnnouncement(body, 51)
			want := announcement{Role: tt.role, Start: kelostext.Start{
				Phrase: tt.opener, Model: "example-model-3", TaskName: tt.task,
			}}
			if err != nil || got != want {
				t.Errorf("parseAnnouncement = %+v, %v; want %+v", got, err, want)
			}
		})
	}
}

func TestParseAnnouncementRejects(t *testing.T) {
	tests := []struct {
		name string
		body string
		want error
	}{
		{"plain comment", "Preview deployed.", kelostext.ErrNotAnnouncement},
		{"a Vikunja phrase", "THE AGENT IS ON THE CASE. THIS ONE HAS THE STUFF. KELOS TASK `pr-followup-widgets-51-c1`.",
			kelostext.ErrNotAnnouncement},
		{"another pull request", "THE AGENT IS ON YOUR FOLLOW-UP REQUEST. HEARD YOU LOUD AND CLEAR. " +
			"KELOS TASK `pr-followup-widgets-52-c1`.", kelostext.ErrUnparsedAnnouncement},
		{"a Vikunja follow-up's Task", "THE AGENT IS ON YOUR FOLLOW-UP REQUEST. HEARD YOU LOUD AND CLEAR. " +
			"KELOS TASK `vikunja-fu-widgets-51-c1`.", kelostext.ErrUnparsedAnnouncement},
		{"follow-up phrase, conflict Task", "THE AGENT IS ON YOUR FOLLOW-UP REQUEST. HEARD YOU LOUD AND CLEAR. " +
			"KELOS TASK `" + testConflictTask + "`.", kelostext.ErrUnparsedAnnouncement},
		{"short, another pull request", "HEARD YOU LOUD AND CLEAR!\n\n| | |\n|---|---|\n" +
			"| KELOS TASK | `pr-followup-widgets-52-c1` |", kelostext.ErrUnparsedAnnouncement},
		{"task-led, another pull request", "HEARD YOU LOUD AND CLEAR!\n\n| | |\n|---|---|\n" +
			"| KELOS TASK | `vikunja-104-widgets-followup-52-cmt1` |", kelostext.ErrUnparsedAnnouncement},
		{"vik task-led, another pull request", "HEARD YOU LOUD AND CLEAR!\n\n| | |\n|---|---|\n" +
			"| KELOS TASK | `vik-104-widgets-followup-52-cmt1` |", kelostext.ErrUnparsedAnnouncement},
		{"no-task fallback, another pull request", "HEARD YOU LOUD AND CLEAR!\n\n| | |\n|---|---|\n" +
			"| KELOS TASK | `pr-widgets-followup-52-cmt1` |", kelostext.ErrUnparsedAnnouncement},
		{"a Vikunja /gordon follow-up's vik Task", "HEARD YOU LOUD AND CLEAR!\n\n| | |\n|---|---|\n" +
			"| KELOS TASK | `vik-104-widgets-followup-cmt51` |", kelostext.ErrUnparsedAnnouncement},
		{"a review's vik Task", "HEARD YOU LOUD AND CLEAR!\n\n| | |\n|---|---|\n" +
			"| KELOS TASK | `vik-104-widgets-review-challenger-51-4e5f6a7b` |", kelostext.ErrUnparsedAnnouncement},
		{"task-led pr-conflict, another pull request", "PUT CAUTION IN THE SHOTGUN SEAT!\n\n| | |\n|---|---|\n" +
			"| KELOS TASK | `vik-104-widgets-pr-conflict-52-4e5f6a7b-8c9d0e1f` |", kelostext.ErrUnparsedAnnouncement},
		{"task-led pr-conflict, retry, another pull request", "PUT CAUTION IN THE SHOTGUN SEAT!\n\n| | |\n|---|---|\n" +
			"| KELOS TASK | `vik-104-widgets-pr-conflict-52-4e5f6a7b-8c9d0e1f-retry1` |", kelostext.ErrUnparsedAnnouncement},
		{"task-led pr-conflict, short hash", "PUT CAUTION IN THE SHOTGUN SEAT!\n\n| | |\n|---|---|\n" +
			"| KELOS TASK | `vik-104-widgets-pr-conflict-51-4e5f6a7b-8c9d0e1` |", kelostext.ErrUnparsedAnnouncement},
		{"vik conflict, another pull request", "PUT CAUTION IN THE SHOTGUN SEAT!\n\n| | |\n|---|---|\n" +
			"| KELOS TASK | `vik-104-widgets-conflict-52-4e5f6a7b-8c9d0e1f` |", kelostext.ErrUnparsedAnnouncement},
		{"no-task conflict, another pull request", "PUT CAUTION IN THE SHOTGUN SEAT!\n\n| | |\n|---|---|\n" +
			"| KELOS TASK | `pr-widgets-conflict-52-4e5f6a7b-8c9d0e1f` |", kelostext.ErrUnparsedAnnouncement},
		{"vik conflict, short hash", "PUT CAUTION IN THE SHOTGUN SEAT!\n\n| | |\n|---|---|\n" +
			"| KELOS TASK | `vik-104-widgets-conflict-51-4e5f6a7-8c9d0e1f` |", kelostext.ErrUnparsedAnnouncement},
		{"task-led, legacy kind", "HEARD YOU LOUD AND CLEAR!\n\n| | |\n|---|---|\n" +
			"| KELOS TASK | `vikunja-104-widgets-followup-51-c1` |", kelostext.ErrUnparsedAnnouncement},
		{"short follow-up opener, conflict Task", "HEARD YOU LOUD AND CLEAR!\n\n| | |\n|---|---|\n" +
			"| KELOS TASK | `" + testConflictTask + "` |", kelostext.ErrUnparsedAnnouncement},
		{"short conflict opener, follow-up Task", "PUT CAUTION IN THE SHOTGUN SEAT!\n\n| | |\n|---|---|\n" +
			"| KELOS TASK | `pr-followup-widgets-51-c1` |", kelostext.ErrUnparsedAnnouncement},
		{"short conflict, another pull request", "PUT CAUTION IN THE SHOTGUN SEAT!\n\n| | |\n|---|---|\n" +
			"| KELOS TASK | `pr-conflict-0a1b2c3d-52-4e5f6a7b-8c9d0e1f` |", kelostext.ErrUnparsedAnnouncement},
		{"opener then text on its line", "HEARD YOU LOUD AND CLEAR! On it.\n\n| | |\n|---|---|\n" +
			"| KELOS TASK | `pr-followup-widgets-51-c1` |", kelostext.ErrUnparsedAnnouncement},
		{"short follow-up, no table", "HEARD YOU LOUD AND CLEAR!\n\nCOFFEE TIME! REPORT TO FOLLOW.",
			kelostext.ErrUnparsedAnnouncement},
		{"short conflict, no table", "PUT CAUTION IN THE SHOTGUN SEAT!\n\nCOFFEE TIME! REPORT TO FOLLOW.",
			kelostext.ErrUnparsedAnnouncement},
		{"the Vikunja task opener", "THIS ONE HAS THE STUFF!\n\n| | |\n|---|---|\n" +
			"| KELOS TASK | `pr-followup-widgets-51-c1` |", kelostext.ErrNotAnnouncement},
		{"another Vikunja task opener", kelostext.OpenerTaskStartedBestPeople + "\n\n| | |\n|---|---|\n" +
			"| KELOS TASK | `pr-followup-widgets-51-c1` |", kelostext.ErrNotAnnouncement},
		{"quoted", "> THE AGENT IS ON YOUR FOLLOW-UP REQUEST. HEARD YOU LOUD AND CLEAR. " +
			"KELOS TASK `pr-followup-widgets-51-c1`.\n\nWhy two?", kelostext.ErrUnparsedAnnouncement},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAnnouncement(tt.body, 51)
			if !errors.Is(err, tt.want) {
				t.Errorf("parseAnnouncement = %+v, %v; want error %v", got, err, tt.want)
			}
		})
	}
}
